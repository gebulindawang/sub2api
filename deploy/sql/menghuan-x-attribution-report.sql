-- Menghuan X first-touch acquisition report (aggregate rows only).
--
-- Read-only usage:
--   psql "$DATABASE_URL" \
--     -v start_at='2026-12-01 00:00:00+08' \
--     -v end_at='2027-01-01 00:00:00+08' \
--     -f deploy/sql/menghuan-x-attribution-report.sql
--
-- The range is [start_at, end_at), and every reporting day is Asia/Shanghai.
-- No output row contains a user, order, receipt, email, URL, IP, user agent,
-- or provider transaction identifier.
--
-- Core rules:
--   * Attribution is the strict first-touch cohort. Registration day is
--     users.created_at. Missing and historical unknown acquisition stays NULL
--     and is not included in an attributed cohort.
--   * A successful payment fact requires paid_at, completed_at, positive
--     pay_amount, a provider payment_trade_no credential, completed_at >=
--     paid_at, and paid_at >= the user's registration time. Current refund
--     status does not erase this fact. Payment day is paid_at in Beijing time.
--   * First payment is chosen over complete history for each user using
--     (paid_at, completed_at, id). Failed fulfillment, pending fulfillment,
--     status-only rows, and rows with incomplete payment evidence never reserve
--     first-payment status.
--   * Duplicate receipts are collapsed per user by provider identity,
--     instance, merchant, trade number, chain, and token. The earliest valid
--     success fact is canonical. Duplicate rows are counted separately in the
--     anomalies section and excluded from paid amounts.
--   * Successful refunds are reported on the actual success timestamp from
--     PAYMENT_AUDIT_LOGS, or refund_at when an older settled refund has no
--     success audit. Requests, pending attempts, and failed attempts are not
--     refunds. Audit duplicates are collapsed by attemptID (or action), and
--     incremental amounts are capped by the order amount. Refunds never change
--     a historical day's gross paid amount.
--   * paid_users and first_successful_payers exist only in payment_users rows.
--     Currency/chain/token rows contain order and amount measures, so one
--     person paying in several currencies cannot inflate a person count.
--   * Alipay and WeChat are CNY. Other rows use a snapshotted three-letter
--     currency. On-chain rows retain their chain and token (and currency when
--     the provider supplied one); missing facts stay in UNKNOWN rows and are
--     never added to a known currency or chain/token.
--   * Main-site orders only (subsite_id IS NULL).

\set ON_ERROR_STOP on

BEGIN READ ONLY;
SET LOCAL statement_timeout = '120s';

WITH params AS (
    SELECT :'start_at'::timestamptz AS start_at,
           :'end_at'::timestamptz AS end_at
),
attributed_users AS (
    SELECT u.id,
           u.created_at,
           u.acquisition_content
    FROM users AS u
    WHERE u.acquisition_source = 'x'
      AND u.acquisition_medium = 'social'
      AND u.acquisition_campaign = 'menghuan_202612'
      AND u.acquisition_content IN ('profile', 'pinned', 'unmarked')
      AND u.acquisition_first_seen_at IS NOT NULL
      AND u.acquisition_first_seen_at <= u.created_at
),
registration_rows AS (
    SELECT 'registrations'::text AS report_section,
           to_char(u.created_at AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM-DD') AS beijing_day,
           u.acquisition_content,
           1::bigint AS registrations
    FROM attributed_users AS u
    CROSS JOIN params AS p
    WHERE u.created_at >= p.start_at
      AND u.created_at < p.end_at
),
normalized_orders AS (
    SELECT o.id,
           o.user_id,
           u.created_at AS user_created_at,
           u.acquisition_content,
           o.amount,
           o.pay_amount,
           o.refund_amount,
           o.paid_at,
           o.completed_at,
           o.refund_at,
           o.created_at,
           UPPER(BTRIM(COALESCE(o.status, ''))) AS order_status,
           LOWER(BTRIM(COALESCE(o.payment_type, ''))) AS payment_method,
           COALESCE(
               NULLIF(LOWER(BTRIM(o.provider_key)), ''),
               NULLIF(LOWER(BTRIM(o.provider_snapshot ->> 'provider_key')), ''),
               NULLIF(LOWER(BTRIM(o.payment_type)), ''),
               'unknown'
           ) AS provider_key,
           NULLIF(BTRIM(o.payment_trade_no), '') AS payment_trade_no,
           NULLIF(BTRIM(o.provider_snapshot ->> 'provider_instance_id'), '') AS provider_instance_id,
           NULLIF(BTRIM(o.provider_snapshot ->> 'merchant_id'), '') AS merchant_id,
           NULLIF(UPPER(BTRIM(o.provider_snapshot ->> 'currency')), '') AS snapshot_currency,
           NULLIF(LOWER(BTRIM(COALESCE(
               NULLIF(o.provider_snapshot ->> 'chain', ''),
               NULLIF(o.provider_snapshot ->> 'network', '')
           ))), '') AS chain_value,
           NULLIF(UPPER(BTRIM(o.provider_snapshot ->> 'token')), '') AS token_value
    FROM payment_orders AS o
    JOIN attributed_users AS u ON u.id = o.user_id
    WHERE o.subsite_id IS NULL
),
classified_orders AS (
    SELECT o.*,
           (
               o.payment_method IN ('crypto', 'epusdt')
               OR o.provider_key IN ('crypto', 'epusdt')
               OR o.chain_value IS NOT NULL
               OR o.token_value IS NOT NULL
           ) AS is_chain,
           CASE
               WHEN o.payment_method LIKE 'alipay%' OR o.provider_key = 'alipay' THEN 'CNY'
               WHEN o.payment_method LIKE 'wxpay%' OR o.provider_key IN ('wxpay', 'wechat') THEN 'CNY'
               WHEN COALESCE(o.snapshot_currency, '') ~ '^[A-Z]{3}$' THEN o.snapshot_currency
               ELSE NULL
           END AS amount_currency,
           CASE
               WHEN COALESCE(o.payment_trade_no, '') <> ''
                   THEN CONCAT_WS(
                       '|',
                       o.provider_key,
                       COALESCE(o.provider_instance_id, ''),
                       COALESCE(o.merchant_id, ''),
                       o.payment_trade_no,
                       COALESCE(o.chain_value, ''),
                       COALESCE(o.token_value, '')
                   )
               ELSE NULL
           END AS receipt_identity
    FROM normalized_orders AS o
),
classified_buckets AS (
    SELECT o.*,
           CASE
               WHEN o.is_chain THEN 'chain'
               WHEN o.amount_currency IS NOT NULL THEN 'fiat'
               ELSE 'unknown'
           END AS settlement_kind,
           CASE WHEN o.is_chain THEN COALESCE(o.chain_value, 'unknown') ELSE NULL END AS chain,
           CASE WHEN o.is_chain THEN COALESCE(o.token_value, 'unknown') ELSE NULL END AS token,
           COALESCE(NULLIF(o.payment_method, ''), 'unknown') AS bucket_method,
           COALESCE(NULLIF(o.provider_key, ''), 'unknown') AS bucket_provider
    FROM classified_orders AS o
),
order_classification AS (
    SELECT o.*,
           (
               o.paid_at IS NOT NULL
               AND o.completed_at IS NOT NULL
               AND o.completed_at >= o.paid_at
               AND o.paid_at >= o.user_created_at
               AND COALESCE(o.pay_amount, 0) > 0
               AND o.receipt_identity IS NOT NULL
           ) AS is_success_fact
    FROM classified_buckets AS o
),
classified_facts AS (
    SELECT f.*,
           CASE
               WHEN f.is_success_fact THEN NULL
               WHEN f.paid_at IS NOT NULL AND f.paid_at < f.user_created_at
                   THEN 'payment_before_registration'
               WHEN f.paid_at IS NOT NULL AND f.completed_at IS NOT NULL AND f.completed_at < f.paid_at
                   THEN 'completion_before_payment'
               WHEN f.paid_at IS NOT NULL AND COALESCE(f.pay_amount, 0) <= 0
                   THEN 'missing_pay_amount'
               WHEN f.paid_at IS NOT NULL AND f.receipt_identity IS NULL
                   THEN 'missing_payment_credential'
               WHEN f.paid_at IS NOT NULL AND f.completed_at IS NULL
                   THEN 'paid_not_completed'
               WHEN f.paid_at IS NULL AND f.completed_at IS NOT NULL
                   THEN 'missing_paid_time'
               WHEN f.paid_at IS NULL
                    AND f.order_status IN (
                        'COMPLETED', 'REFUND_REQUESTED', 'REFUNDING', 'REFUND_PENDING',
                        'PARTIALLY_REFUNDED', 'REFUNDED', 'REFUND_FAILED'
                    )
                   THEN 'success_status_without_payment_fact'
               WHEN f.paid_at IS NULL AND f.order_status IN ('PAID', 'RECHARGING')
                   THEN 'paid_status_without_payment_fact'
               WHEN f.receipt_identity IS NOT NULL OR f.completed_at IS NOT NULL
                   THEN 'incomplete_payment_evidence'
               ELSE NULL
           END AS anomaly_reason,
           CASE
               WHEN f.paid_at IS NOT NULL THEN f.paid_at
               WHEN f.completed_at IS NOT NULL THEN f.completed_at
               WHEN f.receipt_identity IS NOT NULL OR f.order_status IN (
                   'PAID', 'RECHARGING', 'COMPLETED', 'REFUND_REQUESTED', 'REFUNDING',
                   'REFUND_PENDING', 'PARTIALLY_REFUNDED', 'REFUNDED', 'REFUND_FAILED'
               ) THEN f.created_at
               ELSE NULL
           END AS anomaly_at
    FROM order_classification AS f
),
valid_success_facts AS (
    SELECT f.*
    FROM classified_facts AS f
    WHERE f.is_success_fact
),
ranked_receipts AS (
    SELECT f.*,
           row_number() OVER (
               PARTITION BY f.user_id, f.receipt_identity
               ORDER BY f.paid_at, f.completed_at, f.id
           ) AS receipt_rank
    FROM valid_success_facts AS f
),
canonical_success AS (
    SELECT r.*
    FROM ranked_receipts AS r
    WHERE r.receipt_rank = 1
),
ranked_first_payments AS (
    SELECT s.*,
           row_number() OVER (
               PARTITION BY s.user_id
               ORDER BY s.paid_at, s.completed_at, s.id
           ) AS first_rank
    FROM canonical_success AS s
),
payment_users AS (
    SELECT 'payment_users'::text AS report_section,
           to_char(s.paid_at AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM-DD') AS beijing_day,
           s.acquisition_content,
           count(DISTINCT s.user_id)::bigint AS paid_users,
           count(DISTINCT s.user_id) FILTER (WHERE s.first_rank = 1)::bigint AS first_successful_payers
    FROM ranked_first_payments AS s
    CROSS JOIN params AS p
    WHERE s.paid_at >= p.start_at
      AND s.paid_at < p.end_at
    GROUP BY 1, 2, 3
),
payment_rows AS (
    SELECT 'payments'::text AS report_section,
           to_char(s.paid_at AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM-DD') AS beijing_day,
           s.acquisition_content,
           s.settlement_kind,
           s.amount_currency AS currency,
           s.chain,
           s.token,
           s.bucket_method AS payment_method,
           s.bucket_provider AS provider_key,
           count(*)::bigint AS successful_orders,
           count(*) FILTER (WHERE s.first_rank = 1)::bigint AS first_successful_orders,
           ROUND(COALESCE(SUM(s.pay_amount) FILTER (WHERE s.first_rank = 1), 0), 3) AS first_order_gross_paid,
           ROUND(COALESCE(SUM(s.pay_amount), 0), 3) AS total_gross_paid
    FROM ranked_first_payments AS s
    CROSS JOIN params AS p
    WHERE s.paid_at >= p.start_at
      AND s.paid_at < p.end_at
    GROUP BY 1, 2, 3, 4, 5, 6, 7, 8, 9
),
refund_audit_events AS (
    SELECT c.receipt_identity,
           c.id AS canonical_order_id,
           c.user_id,
           c.acquisition_content,
           c.amount AS order_amount,
           c.pay_amount,
           c.settlement_kind,
           c.amount_currency AS currency,
           c.chain,
           c.token,
           c.bucket_method AS payment_method,
           c.bucket_provider AS provider_key,
           CASE
               WHEN NULLIF((regexp_match(
                   a.detail,
                   '"attemptID"[[:space:]]*:[[:space:]]*"([^"]+)"'
               ))[1], '') IS NOT NULL
                   THEN 'attempt:' || (regexp_match(
                       a.detail,
                       '"attemptID"[[:space:]]*:[[:space:]]*"([^"]+)"'
                   ))[1]
               ELSE 'action:' || a.action
           END AS refund_unit,
           COALESCE(
               (regexp_match(
                   a.detail,
                   '"refundAmount"[[:space:]]*:[[:space:]]*([0-9]+([.][0-9]+)?([eE][+-]?[0-9]+)?)'
               ))[1]::numeric,
               0
           ) AS refund_units,
           a.created_at AS occurred_at
    FROM valid_success_facts AS s
    JOIN canonical_success AS c
      ON c.user_id = s.user_id
     AND c.receipt_identity = s.receipt_identity
    JOIN payment_audit_logs AS a ON a.order_id = s.id::text
    WHERE a.action = 'REFUND_SUCCESS'
       OR a.action LIKE 'REFUND_SUCCESS\_%' ESCAPE '\'
),
deduplicated_refund_audits AS (
    SELECT e.receipt_identity,
           e.canonical_order_id,
           e.user_id,
           e.acquisition_content,
           e.order_amount,
           e.pay_amount,
           e.settlement_kind,
           e.currency,
           e.chain,
           e.token,
           e.payment_method,
           e.provider_key,
           e.refund_unit,
           MAX(e.refund_units) AS refund_units,
           MIN(e.occurred_at) AS occurred_at
    FROM refund_audit_events AS e
    GROUP BY 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13
),
audit_refund_totals AS (
    SELECT receipt_identity,
           SUM(GREATEST(refund_units, 0)) AS audit_refund_units
    FROM deduplicated_refund_audits
    GROUP BY receipt_identity
),
orders_with_audit_refunds AS (
    SELECT DISTINCT receipt_identity
    FROM deduplicated_refund_audits
    WHERE refund_units > 0
),
legacy_refund_events AS (
    SELECT c.receipt_identity,
           c.id AS canonical_order_id,
           c.user_id,
           c.acquisition_content,
           c.amount AS order_amount,
           c.pay_amount,
           c.settlement_kind,
           c.amount_currency AS currency,
           c.chain,
           c.token,
           c.bucket_method AS payment_method,
           c.bucket_provider AS provider_key,
           'legacy:settled'::text AS refund_unit,
           GREATEST(c.refund_amount, 0) AS refund_units,
           c.refund_at AS occurred_at
    FROM canonical_success AS c
    LEFT JOIN orders_with_audit_refunds AS a ON a.receipt_identity = c.receipt_identity
    WHERE a.receipt_identity IS NULL
      AND c.refund_at IS NOT NULL
      AND COALESCE(c.refund_amount, 0) > 0
      AND c.order_status IN (
          'REFUND_REQUESTED', 'REFUNDING', 'REFUND_PENDING',
          'PARTIALLY_REFUNDED', 'REFUNDED', 'REFUND_FAILED'
      )
),
refund_units_all AS (
    SELECT * FROM deduplicated_refund_audits
    UNION ALL
    SELECT * FROM legacy_refund_events
),
bounded_refund_events AS (
    SELECT e.*,
           LEAST(
               GREATEST(COALESCE(e.order_amount, 0), 0),
               SUM(GREATEST(e.refund_units, 0)) OVER (
                   PARTITION BY e.receipt_identity
                   ORDER BY e.occurred_at, e.refund_unit
                   ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW
               )
           ) -
           LEAST(
               GREATEST(COALESCE(e.order_amount, 0), 0),
               COALESCE(
                   SUM(GREATEST(e.refund_units, 0)) OVER (
                       PARTITION BY e.receipt_identity
                       ORDER BY e.occurred_at, e.refund_unit
                       ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING
                   ),
                   0
               )
           ) AS effective_refund_units
    FROM refund_units_all AS e
),
valued_refund_events AS (
    SELECT e.*,
           CASE
               WHEN e.order_amount > 0
                   THEN ROUND(e.pay_amount * e.effective_refund_units / e.order_amount, 3)
               ELSE 0::numeric
           END AS refunded_paid_amount
    FROM bounded_refund_events AS e
),
refund_evidence_anomalies AS (
    SELECT c.*,
           CASE
               WHEN c.order_status IN ('REFUNDED', 'PARTIALLY_REFUNDED')
                    AND COALESCE(c.refund_amount, 0) > 0
                    AND c.refund_at IS NULL
                    AND COALESCE(t.audit_refund_units, 0) <= 0
                   THEN 'refund_amount_without_success_time'
               WHEN c.order_status IN ('REFUNDED', 'PARTIALLY_REFUNDED')
                    AND COALESCE(c.refund_amount, 0) <= 0
                    AND COALESCE(t.audit_refund_units, 0) <= 0
                   THEN 'refund_status_without_settled_refund_evidence'
               WHEN c.refund_at IS NOT NULL
                    AND COALESCE(c.refund_amount, 0) > COALESCE(t.audit_refund_units, 0)
                    AND COALESCE(t.audit_refund_units, 0) > 0
                   THEN 'refund_amount_exceeds_confirmed_success_events'
               ELSE NULL
           END AS refund_evidence_reason
    FROM canonical_success AS c
    LEFT JOIN audit_refund_totals AS t ON t.receipt_identity = c.receipt_identity
    WHERE c.order_status IN ('REFUNDED', 'PARTIALLY_REFUNDED')
),
refund_rows AS (
    SELECT 'refunds'::text AS report_section,
           to_char(e.occurred_at AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM-DD') AS beijing_day,
           e.acquisition_content,
           e.settlement_kind,
           e.currency,
           e.chain,
           e.token,
           e.payment_method,
           e.provider_key,
           count(*)::bigint AS successful_refund_events,
           ROUND(COALESCE(SUM(e.refunded_paid_amount), 0), 3) AS confirmed_refund_amount
    FROM valued_refund_events AS e
    CROSS JOIN params AS p
    WHERE e.effective_refund_units > 0
      AND e.occurred_at >= p.start_at
      AND e.occurred_at < p.end_at
    GROUP BY 1, 2, 3, 4, 5, 6, 7, 8, 9
),
anomaly_rows AS (
    SELECT 'anomalies'::text AS report_section,
           to_char(f.anomaly_at AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM-DD') AS beijing_day,
           f.acquisition_content,
           f.settlement_kind,
           f.amount_currency AS currency,
           f.chain,
           f.token,
           f.bucket_method AS payment_method,
           f.bucket_provider AS provider_key,
           f.order_status,
           f.anomaly_reason,
           count(*)::bigint AS anomaly_orders,
           ROUND(COALESCE(SUM(CASE WHEN f.pay_amount > 0 THEN f.pay_amount ELSE 0 END), 0), 3) AS recorded_pay_amount
    FROM classified_facts AS f
    CROSS JOIN params AS p
    WHERE f.anomaly_reason IS NOT NULL
      AND f.anomaly_at IS NOT NULL
      AND f.anomaly_at >= p.start_at
      AND f.anomaly_at < p.end_at
    GROUP BY 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11
),
duplicate_receipt_rows AS (
    SELECT 'anomalies'::text AS report_section,
           to_char(r.paid_at AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM-DD') AS beijing_day,
           r.acquisition_content,
           r.settlement_kind,
           r.amount_currency AS currency,
           r.chain,
           r.token,
           r.bucket_method AS payment_method,
           r.bucket_provider AS provider_key,
           r.order_status,
           'duplicate_receipt_collapsed'::text AS anomaly_reason,
           count(*)::bigint AS anomaly_orders,
           ROUND(COALESCE(SUM(r.pay_amount), 0), 3) AS recorded_pay_amount
    FROM ranked_receipts AS r
    CROSS JOIN params AS p
    WHERE r.receipt_rank > 1
      AND r.paid_at >= p.start_at
      AND r.paid_at < p.end_at
    GROUP BY 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11
),
refund_evidence_rows AS (
    SELECT 'anomalies'::text AS report_section,
           to_char(
               COALESCE(a.refund_at, a.completed_at) AT TIME ZONE 'Asia/Shanghai',
               'YYYY-MM-DD'
           ) AS beijing_day,
           a.acquisition_content,
           a.settlement_kind,
           a.amount_currency AS currency,
           a.chain,
           a.token,
           a.bucket_method AS payment_method,
           a.bucket_provider AS provider_key,
           a.order_status,
           a.refund_evidence_reason AS anomaly_reason,
           count(*)::bigint AS anomaly_orders,
           ROUND(COALESCE(SUM(CASE WHEN a.pay_amount > 0 THEN a.pay_amount ELSE 0 END), 0), 3) AS recorded_pay_amount
    FROM refund_evidence_anomalies AS a
    CROSS JOIN params AS p
    WHERE a.refund_evidence_reason IS NOT NULL
      AND COALESCE(a.refund_at, a.completed_at) >= p.start_at
      AND COALESCE(a.refund_at, a.completed_at) < p.end_at
    GROUP BY 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11
),
all_rows AS (
    SELECT 'registrations'::text AS report_section,
           r.beijing_day,
           r.acquisition_content,
           NULL::text AS settlement_kind,
           NULL::text AS currency,
           NULL::text AS chain,
           NULL::text AS token,
           NULL::text AS payment_method,
           NULL::text AS provider_key,
           NULL::text AS order_status,
           NULL::text AS anomaly_reason,
           r.registrations,
           NULL::bigint AS paid_users,
           NULL::bigint AS first_successful_payers,
           NULL::bigint AS successful_orders,
           NULL::bigint AS first_successful_orders,
           NULL::bigint AS anomaly_orders,
           NULL::bigint AS successful_refund_events,
           NULL::numeric AS first_order_gross_paid,
           NULL::numeric AS total_gross_paid,
           NULL::numeric AS confirmed_refund_amount,
           NULL::numeric AS recorded_pay_amount
    FROM registration_rows AS r
    UNION ALL
    SELECT u.report_section,
           u.beijing_day,
           u.acquisition_content,
           NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL,
           NULL::bigint,
           u.paid_users,
           u.first_successful_payers,
           NULL::bigint, NULL::bigint, NULL::bigint, NULL::bigint,
           NULL::numeric, NULL::numeric, NULL::numeric, NULL::numeric
    FROM payment_users AS u
    UNION ALL
    SELECT p.report_section,
           p.beijing_day,
           p.acquisition_content,
           p.settlement_kind,
           p.currency,
           p.chain,
           p.token,
           p.payment_method,
           p.provider_key,
           NULL::text,
           NULL::text,
           NULL::bigint, NULL::bigint, NULL::bigint,
           p.successful_orders,
           p.first_successful_orders,
           NULL::bigint, NULL::bigint,
           p.first_order_gross_paid,
           p.total_gross_paid,
           NULL::numeric,
           NULL::numeric
    FROM payment_rows AS p
    UNION ALL
    SELECT f.report_section,
           f.beijing_day,
           f.acquisition_content,
           f.settlement_kind,
           f.currency,
           f.chain,
           f.token,
           f.payment_method,
           f.provider_key,
           NULL::text,
           NULL::text,
           NULL::bigint, NULL::bigint, NULL::bigint, NULL::bigint,
           NULL::bigint, NULL::bigint,
           f.successful_refund_events,
           NULL::numeric, NULL::numeric,
           f.confirmed_refund_amount,
           NULL::numeric
    FROM refund_rows AS f
    UNION ALL
    SELECT a.report_section,
           a.beijing_day,
           a.acquisition_content,
           a.settlement_kind,
           a.currency,
           a.chain,
           a.token,
           a.payment_method,
           a.provider_key,
           a.order_status,
           a.anomaly_reason,
           NULL::bigint, NULL::bigint, NULL::bigint, NULL::bigint, NULL::bigint,
           a.anomaly_orders,
           NULL::bigint,
           NULL::numeric, NULL::numeric, NULL::numeric,
           a.recorded_pay_amount
    FROM anomaly_rows AS a
    UNION ALL
    SELECT d.report_section,
           d.beijing_day,
           d.acquisition_content,
           d.settlement_kind,
           d.currency,
           d.chain,
           d.token,
           d.payment_method,
           d.provider_key,
           d.order_status,
           d.anomaly_reason,
           NULL::bigint, NULL::bigint, NULL::bigint, NULL::bigint, NULL::bigint,
           d.anomaly_orders,
           NULL::bigint,
           NULL::numeric, NULL::numeric, NULL::numeric,
           d.recorded_pay_amount
    FROM duplicate_receipt_rows AS d
    UNION ALL
    SELECT r.report_section,
           r.beijing_day,
           r.acquisition_content,
           r.settlement_kind,
           r.currency,
           r.chain,
           r.token,
           r.payment_method,
           r.provider_key,
           r.order_status,
           r.anomaly_reason,
           NULL::bigint, NULL::bigint, NULL::bigint, NULL::bigint, NULL::bigint,
           r.anomaly_orders,
           NULL::bigint,
           NULL::numeric, NULL::numeric, NULL::numeric,
           r.recorded_pay_amount
    FROM refund_evidence_rows AS r
)
SELECT *
FROM all_rows
ORDER BY
    CASE report_section
        WHEN 'registrations' THEN 1
        WHEN 'payment_users' THEN 2
        WHEN 'payments' THEN 3
        WHEN 'refunds' THEN 4
        ELSE 5
    END,
    beijing_day,
    acquisition_content,
    settlement_kind,
    currency,
    chain,
    token,
    payment_method,
    provider_key,
    order_status,
    anomaly_reason;
