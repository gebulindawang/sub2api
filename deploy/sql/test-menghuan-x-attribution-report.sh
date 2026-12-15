#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
report_sql="${script_dir}/menghuan-x-attribution-report.sql"
image="${POSTGRES_TEST_IMAGE:-postgres:17-alpine}"
container="mh-attribution-report-test-$$"
start_at="2026-12-01 00:00:00+08"
end_at="2027-01-01 00:00:00+08"

cleanup() {
  docker rm -f "${container}" >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker run --rm -d \
  --name "${container}" \
  -e POSTGRES_PASSWORD=test \
  -e POSTGRES_DB=report_test \
  "${image}" >/dev/null

# The entrypoint's temporary init server only accepts Unix socket connections.
for _ in $(seq 1 60); do
  if docker exec "${container}" pg_isready -h 127.0.0.1 -U postgres -d report_test >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
docker exec "${container}" pg_isready -h 127.0.0.1 -U postgres -d report_test >/dev/null

docker exec -i "${container}" \
  psql -X -q -v ON_ERROR_STOP=1 -U postgres -d report_test <<'SQL'
CREATE TABLE users (
    id bigint PRIMARY KEY,
    created_at timestamptz NOT NULL,
    acquisition_source varchar(16),
    acquisition_medium varchar(16),
    acquisition_campaign varchar(32),
    acquisition_content varchar(16),
    acquisition_first_seen_at timestamptz
);

CREATE TABLE payment_orders (
    id bigint PRIMARY KEY,
    user_id bigint NOT NULL,
    subsite_id bigint,
    amount numeric(20,3) NOT NULL,
    pay_amount numeric(20,3) NOT NULL,
    refund_amount numeric(20,3) NOT NULL DEFAULT 0,
    status text NOT NULL,
    payment_type text NOT NULL,
    provider_key text,
    provider_instance_id varchar(64),
    payment_trade_no text NOT NULL DEFAULT '',
    out_trade_no text NOT NULL DEFAULT '',
    provider_snapshot jsonb,
    paid_at timestamptz,
    completed_at timestamptz,
    refund_at timestamptz,
    created_at timestamptz NOT NULL
);

CREATE TABLE payment_audit_logs (
    id bigserial PRIMARY KEY,
    order_id text NOT NULL,
    action text NOT NULL,
    detail text NOT NULL,
    created_at timestamptz NOT NULL
);

INSERT INTO users (
    id, created_at, acquisition_source, acquisition_medium, acquisition_campaign,
    acquisition_content, acquisition_first_seen_at
) VALUES
    (1, '2026-12-01 00:00:00+08', 'x', 'social', 'menghuan_202612', 'profile',  '2026-11-30 23:00:00+08'),
    (2, '2026-11-20 12:00:00+08', 'x', 'social', 'menghuan_202612', 'pinned',   '2026-11-20 10:00:00+08'),
    (3, '2026-12-03 10:00:00+08', 'x', 'social', 'menghuan_202612', 'profile',  '2026-12-03 09:00:00+08'),
    (4, '2026-12-03 10:00:00+08', 'x', 'social', 'menghuan_202612', 'pinned',   '2026-12-03 09:00:00+08'),
    (5, '2026-12-03 10:00:00+08', 'x', 'social', 'menghuan_202612', 'unmarked', '2026-12-03 09:00:00+08'),
    (6, '2026-12-03 09:00:00+08', 'x', 'social', 'menghuan_202612', 'profile',  '2026-12-03 10:00:00+08'),
    (7, '2026-12-03 10:00:00+08', NULL, NULL, NULL, NULL, NULL),
    -- Midnight in Beijing, the same registration day and content as user 3.
    (8, '2026-12-02 16:00:00+00', 'x', 'social', 'menghuan_202612', 'profile', '2026-12-02 15:59:00+00');

INSERT INTO payment_orders (
    id, user_id, subsite_id, amount, pay_amount, refund_amount, status,
    payment_type, provider_key, payment_trade_no, out_trade_no, provider_snapshot,
    paid_at, completed_at, refund_at, created_at
) VALUES
    (1001, 1, NULL, 100, 98, 0, 'COMPLETED', 'alipay', 'alipay', 'TIE-A', 'o1001', '{}', '2026-12-01 00:00:00+08', '2026-12-01 00:00:05+08', NULL, '2026-12-01 00:00:00+08'),
    (1002, 1, NULL, 40, 40, 0, 'COMPLETED', 'wxpay', 'wxpay', 'TIE-B', 'o1002', '{}', '2026-12-01 00:00:00+08', '2026-12-01 00:00:05+08', NULL, '2026-12-01 00:00:00+08'),
    (1003, 1, NULL, 20, 20, 0, 'COMPLETED', 'stripe', 'stripe', 'USD-1', 'o1003', '{"currency":"usd"}', '2026-12-01 01:00:00+08', '2026-12-01 01:00:05+08', NULL, '2026-12-01 01:00:00+08'),
    (1004, 1, NULL, 50, 50, 10, 'PARTIALLY_REFUNDED', 'alipay', 'alipay', 'REFUND-1', 'o1004', '{}', '2026-12-01 02:00:00+08', '2026-12-01 02:00:05+08', '2026-12-02 10:00:00+08', '2026-12-01 02:00:00+08'),
    (1101, 2, NULL, 50, 50, 0, 'COMPLETED', 'alipay', 'alipay', 'OLD-1', 'o1101', '{}', '2026-11-20 20:00:00+08', '2026-11-20 20:00:05+08', NULL, '2026-11-20 20:00:00+08'),
    (1102, 2, NULL, 60, 80, 20, 'PARTIALLY_REFUNDED', 'alipay', 'alipay', 'OLD-2', 'o1102', '{}', '2026-12-02 10:00:00+08', '2026-12-02 10:00:05+08', '2026-12-04 12:00:00+08', '2026-12-02 10:00:00+08'),
    (1103, 2, NULL, 10, 10, 0, 'COMPLETED', 'stripe', 'stripe', 'OLD-USD', 'o1103', '{"currency":"USD"}', '2026-12-02 11:00:00+08', '2026-12-02 11:00:05+08', NULL, '2026-12-02 11:00:00+08'),
    (1201, 3, NULL, 25, 25, 0, 'FAILED', 'alipay', 'alipay', 'FAILED-PAY', 'o1201', '{}', '2026-12-03 10:30:00+08', NULL, NULL, '2026-12-03 10:29:00+08'),
    (1202, 3, NULL, 30, 29.5, 0, 'COMPLETED', 'alipay', 'alipay', 'FIRST-A', 'o1202', '{}', '2026-12-03 11:00:00+08', '2026-12-03 11:00:05+08', NULL, '2026-12-03 10:59:00+08'),
    (1203, 3, NULL, 30, 30, 0, 'COMPLETED', 'alipay', 'alipay', 'FIRST-B', 'o1203', '{}', '2026-12-03 11:00:00+08', '2026-12-03 11:00:05+08', NULL, '2026-12-03 10:59:00+08'),
    (1204, 3, NULL, 30, 30, 0, 'COMPLETED', 'alipay', 'alipay', '', 'o1204', '{}', NULL, NULL, NULL, '2026-12-03 12:00:00+08'),
    (1205, 3, NULL, 25, 25, 0, 'PENDING', 'alipay', 'alipay', '', 'o1205', '{}', NULL, NULL, NULL, '2026-12-03 12:30:00+08'),
    (1206, 3, NULL, 40, 40, 40, 'REFUNDED', 'alipay', 'alipay', 'LEGACY-REFUND', 'o1206', '{}', '2026-12-03 15:00:00+08', '2026-12-03 15:00:05+08', '2026-12-04 09:00:00+08', '2026-12-03 14:59:00+08'),
    (1207, 3, NULL, 15, 15, 0, 'REFUND_REQUESTED', 'alipay', 'alipay', 'REFUND-REQUEST', 'o1207', '{}', '2026-12-03 16:00:00+08', '2026-12-03 16:00:05+08', NULL, '2026-12-03 15:59:00+08'),
    (1299, 3, NULL, 5, 5, 0, 'COMPLETED', 'alipay', 'alipay', 'NEXT-PERIOD', 'o1299', '{}', '2027-01-01 00:00:00+08', '2027-01-01 00:00:05+08', NULL, '2026-12-31 23:59:00+08'),
    (1301, 4, NULL, 10, 10, 0, 'PENDING', 'epusdt', 'epusdt', '', 'o1301', '{"provider_key":"epusdt","provider_instance_id":"ep-1","merchant_id":"m-1","currency":"CNY","network":"TRON","token":"USDT"}', NULL, NULL, NULL, '2026-12-05 09:00:00+08'),
    (1302, 4, NULL, 12, 12, 0, 'COMPLETED', 'epusdt', 'epusdt', 'EP-1', 'o1302', '{"provider_key":"epusdt","provider_instance_id":"ep-1","merchant_id":"m-1","currency":"CNY","network":"TRON","token":"USDT"}', '2026-12-05 10:00:00+08', '2026-12-05 10:00:05+08', NULL, '2026-12-05 09:59:00+08'),
    (1303, 4, NULL, 12, 12, 0, 'COMPLETED', 'epusdt', 'epusdt', 'EP-1', 'o1303', '{"provider_key":"epusdt","provider_instance_id":"ep-1","merchant_id":"m-1","currency":"CNY","network":"TRON","token":"USDT"}', '2026-12-05 10:01:00+08', '2026-12-05 10:01:05+08', NULL, '2026-12-05 10:00:30+08'),
    (1304, 4, NULL, 4, 4, 0, 'COMPLETED', 'epusdt', 'epusdt', 'EP-2', 'o1304', '{"provider_key":"epusdt","provider_instance_id":"ep-1","currency":"CNY","network":"SOLANA","token":"TokenA"}', '2026-12-05 11:00:00+08', '2026-12-05 11:00:05+08', NULL, '2026-12-05 10:59:00+08'),
    (1305, 4, NULL, 2, 2, 0, 'COMPLETED', 'epusdt', 'epusdt', 'EP-3', 'o1305', '{"provider_key":"epusdt","provider_instance_id":"ep-1","currency":"CNY","network":"solana","token":"tokena"}', '2026-12-05 11:10:00+08', '2026-12-05 11:10:05+08', NULL, '2026-12-05 11:09:00+08'),
    (1401, 5, NULL, 8, 8, 0, 'COMPLETED', 'crypto', 'crypto', 'ETH-1', 'o1401', '{"provider_key":"crypto","chain":"ethereum","token":"native"}', '2026-12-06 01:00:00+08', '2026-12-06 01:00:05+08', NULL, '2026-12-06 00:59:00+08'),
    (1402, 5, NULL, 6, 6, 0, 'COMPLETED', 'crypto', 'crypto', 'CRYPTO-UNKNOWN', 'o1402', '{"provider_key":"crypto"}', '2026-12-06 02:00:00+08', '2026-12-06 02:00:05+08', NULL, '2026-12-06 01:59:00+08'),
    (1403, 5, NULL, 11, 11, 0, 'COMPLETED', 'card', 'stripe', 'EUR-1', 'o1403', '{"currency":"eur"}', '2026-12-06 03:00:00+08', '2026-12-06 03:00:05+08', NULL, '2026-12-06 02:59:00+08'),
    (1404, 5, NULL, 9, 9, 0, 'COMPLETED', 'card', 'stripe', 'UNKNOWN-CUR', 'o1404', '{}', '2026-12-06 04:00:00+08', '2026-12-06 04:00:05+08', NULL, '2026-12-06 03:59:00+08'),
    (1405, 5, NULL, 7, 7, 0, 'COMPLETED', 'card', 'stripe', 'EUR-2', 'o1405', '{"currency":"EUR"}', '2026-12-06 05:00:00+08', '2026-12-06 05:00:05+08', NULL, '2026-12-06 04:59:00+08'),
    (1406, 5, NULL, 13, 13, 0, 'COMPLETED', 'card', 'stripe', 'BEFORE-USER', 'o1406', '{"currency":"USD"}', '2026-12-02 20:00:00+08', '2026-12-03 10:05:00+08', NULL, '2026-12-02 19:59:00+08'),
    (1407, 5, NULL, 14, 14, 0, 'COMPLETED', 'card', 'stripe', 'TIME-ORDER', 'o1407', '{"currency":"EUR"}', '2026-12-06 05:10:00+08', '2026-12-06 05:00:00+08', NULL, '2026-12-06 04:59:00+08'),
    (1408, 5, NULL, 16, 16, 0, 'COMPLETED', 'card', 'stripe', '', 'o1408', '{"currency":"EUR"}', '2026-12-06 06:00:00+08', '2026-12-06 06:00:05+08', NULL, '2026-12-06 05:59:00+08'),
    (1409, 5, NULL, 17, 17, 0, 'PAID', 'card', 'stripe', 'NO-COMPLETE', 'o1409', '{"currency":"EUR"}', '2026-12-06 07:00:00+08', NULL, NULL, '2026-12-06 06:59:00+08'),
    (1501, 6, NULL, 99, 99, 0, 'COMPLETED', 'alipay', 'alipay', 'BAD-ATTR', 'o1501', '{}', '2026-12-06 08:00:00+08', '2026-12-06 08:00:05+08', NULL, '2026-12-06 07:59:00+08'),
    (1502, 7, NULL, 88, 88, 0, 'COMPLETED', 'alipay', 'alipay', 'NO-ATTR', 'o1502', '{}', '2026-12-06 09:00:00+08', '2026-12-06 09:00:05+08', NULL, '2026-12-06 08:59:00+08');

INSERT INTO payment_orders (
    id, user_id, amount, pay_amount, refund_amount, status, payment_type, provider_key,
    payment_trade_no, provider_instance_id, provider_snapshot, paid_at, completed_at, refund_at, created_at
) VALUES
    -- Missing and blank snapshot IDs fall back to distinct legacy instances.
    -- Snapshots on 1603 and 1604 match 1601 and 1602 even though the order columns differ.
    (1601, 8, 10, 10, 0, 'COMPLETED', 'alipay', 'alipay', 'LEGACY-INST', ' 11 ', NULL,
     '2026-12-07 09:00+08', '2026-12-07 09:01+08', NULL, '2026-12-07 08:59+08'),
    (1602, 8, 20, 20, 0, 'COMPLETED', 'alipay', 'alipay', 'LEGACY-INST', '22', '{"provider_instance_id":" "}',
     '2026-12-07 10:00+08', '2026-12-07 10:01+08', NULL, '2026-12-07 09:59+08'),
    (1603, 8, 30, 30, 0, 'COMPLETED', 'alipay', 'alipay', 'LEGACY-INST', '33', '{"provider_instance_id":"11"}',
     '2026-12-08 11:00+08', '2026-12-08 11:01+08', NULL, '2026-12-08 10:59+08'),
    (1604, 8, 40, 40, 0, 'COMPLETED', 'alipay', 'alipay', 'LEGACY-INST', '44', '{"provider_instance_id":"22"}',
     '2026-12-08 12:00+08', '2026-12-08 12:01+08', NULL, '2026-12-08 11:59+08'),
    -- One receipt string across four users: audited, legacy, audited in installments, missing evidence.
    (1701, 3, 10, 10, 10, 'REFUNDED', 'alipay', 'alipay', 'SHARED', '44', NULL,
     '2026-12-09 09:00+08', '2026-12-09 09:01+08', '2026-12-10 12:00+08', '2026-12-09 08:59+08'),
    (1702, 4, 10, 10, 10, 'REFUNDED', 'alipay', 'alipay', 'SHARED', '44', NULL,
     '2026-12-09 10:00+08', '2026-12-09 10:01+08', '2026-12-11 12:00+08', '2026-12-09 09:59+08'),
    (1703, 5, 10, 10, 10, 'REFUNDED', 'alipay', 'alipay', 'SHARED', '44', NULL,
     '2026-12-09 11:00+08', '2026-12-09 11:01+08', '2026-12-13 12:00+08', '2026-12-09 10:59+08'),
    (1704, 8, 10, 10, 10, 'REFUNDED', 'alipay', 'alipay', 'SHARED', '44', NULL,
     '2026-12-09 12:00+08', '2026-12-09 12:01+08', NULL, '2026-12-09 11:59+08');

INSERT INTO payment_audit_logs (order_id, action, detail, created_at) VALUES
    ('1004', 'REFUND_SUCCESS', '{"attemptID":"r1","refundAmount":10,"cumulativeRefundAmount":10}', '2026-12-02 10:00:00+08'),
    ('1004', 'REFUND_SUCCESS_duplicate', '{"attemptID":"r1","refundAmount":10,"cumulativeRefundAmount":10}', '2026-12-02 10:05:00+08'),
    ('1102', 'REFUND_SUCCESS', '{"attemptID":"r1","refundAmount":12,"cumulativeRefundAmount":12}', '2026-12-03 09:00:00+08'),
    ('1102', 'REFUND_SUCCESS_duplicate', '{"attemptID":"r1","refundAmount":12,"cumulativeRefundAmount":12}', '2026-12-03 09:01:00+08'),
    ('1102', 'REFUND_SUCCESS_retry', '{"attemptID":"r2","refundAmount":8,"cumulativeRefundAmount":20}', '2026-12-04 12:00:00+08'),
    ('1102', 'REFUND_SUCCESS_retry_duplicate', '{"attemptID":"r2","refundAmount":8,"cumulativeRefundAmount":20}', '2026-12-04 12:02:00+08'),
    ('1201', 'REFUND_FAILED', '{"refundAmount":25}', '2026-12-04 15:00:00+08'),
    ('1207', 'REFUND_PENDING', '{"refundAmount":15}', '2026-12-04 16:00:00+08'),
    ('1701', 'REFUND_SUCCESS', '{"attemptID":"r1","refundAmount":10}', '2026-12-10 12:00+08'),
    ('1703', 'REFUND_SUCCESS', '{"attemptID":"r1","refundAmount":7}', '2026-12-12 12:00+08'),
    ('1703', 'REFUND_SUCCESS_retry', '{"attemptID":"r2","refundAmount":5}', '2026-12-13 12:00+08');
SQL

report_output="$(
  docker exec -i \
    -e PGOPTIONS='-c default_transaction_read_only=on' \
    "${container}" \
    psql -X -q -A -t -F '|' -P null=NULL \
    -v ON_ERROR_STOP=1 \
    -v "start_at=${start_at}" \
    -v "end_at=${end_at}" \
    -U postgres -d report_test \
    < "${report_sql}"
)"

project() {
  local section="$1"
  local fields="$2"
  printf '%s\n' "${report_output}" |
    awk -F '|' -v section="${section}" -v fields="${fields}" '
      BEGIN { count = split(fields, wanted, ",") }
      $1 == section {
        for (i = 1; i <= count; i++) {
          if (i > 1) printf "|"
          printf "%s", $wanted[i]
        }
        printf "\n"
      }
    '
}

assert_rows() {
  local name="$1"
  local actual="$2"
  local expected="$3"
  if [[ "${actual}" != "${expected}" ]]; then
    printf '%s\n' "Synthetic ${name} assertions failed." >&2
    diff -u <(printf '%s\n' "${expected}") <(printf '%s\n' "${actual}") >&2 || true
    exit 1
  fi
}

assert_rows "registration" "$(
  project registrations "1,2,3,12"
)" "$(cat <<'ROWS'
registrations|2026-12-01|profile|1
registrations|2026-12-03|pinned|1
registrations|2026-12-03|profile|2
registrations|2026-12-03|unmarked|1
ROWS
)"

assert_rows "payment user" "$(
  project payment_users "1,2,3,13,14"
)" "$(cat <<'ROWS'
payment_users|2026-12-01|profile|1|1
payment_users|2026-12-02|pinned|1|0
payment_users|2026-12-03|profile|1|1
payment_users|2026-12-05|pinned|1|1
payment_users|2026-12-06|unmarked|1|1
payment_users|2026-12-07|profile|1|1
payment_users|2026-12-09|pinned|1|0
payment_users|2026-12-09|profile|2|0
payment_users|2026-12-09|unmarked|1|0
ROWS
)"

assert_rows "current-period payment" "$(
  project payments "1,2,3,4,5,6,7,8,9,15,16,19,20"
)" "$(cat <<'ROWS'
payments|2026-12-01|profile|fiat|CNY|NULL|NULL|alipay|alipay|2|1|98.000|148.000
payments|2026-12-01|profile|fiat|CNY|NULL|NULL|wxpay|wxpay|1|0|0.000|40.000
payments|2026-12-01|profile|fiat|USD|NULL|NULL|stripe|stripe|1|0|0.000|20.000
payments|2026-12-02|pinned|fiat|CNY|NULL|NULL|alipay|alipay|1|0|0.000|80.000
payments|2026-12-02|pinned|fiat|USD|NULL|NULL|stripe|stripe|1|0|0.000|10.000
payments|2026-12-03|profile|fiat|CNY|NULL|NULL|alipay|alipay|4|1|29.500|114.500
payments|2026-12-05|pinned|chain|CNY|solana|TOKENA|epusdt|epusdt|2|0|0.000|6.000
payments|2026-12-05|pinned|chain|CNY|tron|USDT|epusdt|epusdt|1|1|12.000|12.000
payments|2026-12-06|unmarked|chain|NULL|ethereum|NATIVE|crypto|crypto|1|1|8.000|8.000
payments|2026-12-06|unmarked|chain|NULL|unknown|unknown|crypto|crypto|1|0|0.000|6.000
payments|2026-12-06|unmarked|fiat|EUR|NULL|NULL|card|stripe|2|0|0.000|18.000
payments|2026-12-06|unmarked|unknown|NULL|NULL|NULL|card|stripe|1|0|0.000|9.000
payments|2026-12-07|profile|fiat|CNY|NULL|NULL|alipay|alipay|2|1|10.000|30.000
payments|2026-12-09|pinned|fiat|CNY|NULL|NULL|alipay|alipay|1|0|0.000|10.000
payments|2026-12-09|profile|fiat|CNY|NULL|NULL|alipay|alipay|2|0|0.000|20.000
payments|2026-12-09|unmarked|fiat|CNY|NULL|NULL|alipay|alipay|1|0|0.000|10.000
ROWS
)"

assert_rows "refund" "$(
  project refunds "1,2,3,4,5,6,7,8,9,18,21"
)" "$(cat <<'ROWS'
refunds|2026-12-02|profile|fiat|CNY|NULL|NULL|alipay|alipay|1|10.000
refunds|2026-12-03|pinned|fiat|CNY|NULL|NULL|alipay|alipay|1|16.000
refunds|2026-12-04|pinned|fiat|CNY|NULL|NULL|alipay|alipay|1|10.667
refunds|2026-12-04|profile|fiat|CNY|NULL|NULL|alipay|alipay|1|40.000
refunds|2026-12-10|profile|fiat|CNY|NULL|NULL|alipay|alipay|1|10.000
refunds|2026-12-11|pinned|fiat|CNY|NULL|NULL|alipay|alipay|1|10.000
refunds|2026-12-12|unmarked|fiat|CNY|NULL|NULL|alipay|alipay|1|7.000
refunds|2026-12-13|unmarked|fiat|CNY|NULL|NULL|alipay|alipay|1|3.000
ROWS
)"

assert_rows "anomaly" "$(
  project anomalies "1,2,3,4,5,6,7,8,9,10,11,17,22"
)" "$(cat <<'ROWS'
anomalies|2026-12-02|unmarked|fiat|USD|NULL|NULL|card|stripe|COMPLETED|payment_before_registration|1|13.000
anomalies|2026-12-03|profile|fiat|CNY|NULL|NULL|alipay|alipay|COMPLETED|success_status_without_payment_fact|1|30.000
anomalies|2026-12-03|profile|fiat|CNY|NULL|NULL|alipay|alipay|FAILED|paid_not_completed|1|25.000
anomalies|2026-12-05|pinned|chain|CNY|tron|USDT|epusdt|epusdt|COMPLETED|duplicate_receipt_collapsed|1|12.000
anomalies|2026-12-06|unmarked|fiat|EUR|NULL|NULL|card|stripe|COMPLETED|completion_before_payment|1|14.000
anomalies|2026-12-06|unmarked|fiat|EUR|NULL|NULL|card|stripe|COMPLETED|missing_payment_credential|1|16.000
anomalies|2026-12-06|unmarked|fiat|EUR|NULL|NULL|card|stripe|PAID|paid_not_completed|1|17.000
anomalies|2026-12-08|profile|fiat|CNY|NULL|NULL|alipay|alipay|COMPLETED|duplicate_receipt_collapsed|2|70.000
anomalies|2026-12-09|profile|fiat|CNY|NULL|NULL|alipay|alipay|REFUNDED|refund_amount_without_success_time|1|10.000
ROWS
)"

row_count="$(printf '%s\n' "${report_output}" | sed '/^$/d' | wc -l | tr -d ' ')"
printf '%s\n' "Synthetic acquisition/payment/refund assertions passed: ${row_count} aggregate rows."
