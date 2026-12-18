# 梦幻 X 来源归因与实付报表验收说明

## 2.5.10 移植范围

本功能来自事项 124 的 2.4.55 验收补丁，移植基线为 Kedaya 2.5.10
（`a01e3137a179890f4640a7a7fa48a222ae6ed4b1`）。2.5.10 的邮件注册和 OAuth
注册共用 `internal/service/user_sql.go` 的 `insertUserSQL`。只有请求携带经验证的
同意凭据时，才在现有用户 INSERT 的同一条 SQL 中写入五个来源列。认证来源仍由
`users.signup_source` 记录。原生 SQL 测试夹具同时覆盖 SQLite 与 PostgreSQL 的列定义。

下文标有“2.4.55 历史验收”的结果、迁移数量及日志均属 2026-12-15 的独立验收。
2.5.10 的集成测试、迁移清单和回退验证须以新版本的实际执行记录为准。

## 数据与入口

仅新增一份迁移
`backend/migrations/496_user_acquisition_attribution.sql`，在 `users` 上增加五个
可空列：

- `acquisition_source`
- `acquisition_medium`
- `acquisition_campaign`
- `acquisition_content`
- `acquisition_first_seen_at`

迁移不回填、不改旧行。缺失值保持 `NULL`，报表含义为未知。只有新建用户且请求
带有有效同意凭据时才写入；已有用户登录、OAuth 绑定已有账号、重复回调、重试、
邀请码、返佣、优惠、订单和余额路径不写这五列。

支持的链接固定为：

`https://menghuan.si/?utm_source=x&utm_medium=social&utm_campaign=menghuan_202612&utm_content=profile`

`utm_content=pinned` 单独归入 `pinned`；缺少 `utm_content` 归入 `unmarked`。
其他站点、参数、取值和超长输入都忽略。服务端再次校验主机、可选 `Origin`、
固定参数、长度、签名和窗口。

## 同意、拒绝与撤回

待确认的首触标记只留在当前页面的 JavaScript 内存中，不写
`localStorage`、`sessionStorage` 或 cookie。确认前刷新整页会丢失该标记；再次
进入符合条件的活动页面会重新显示一次简短选择条。

首次符合条件的页面显示一个明确的“允许统计 / 不允许”选择，说明用途、窗口和
拒绝不影响登录、注册、第三方登录及支付。选择允许前不持久化来源；后端确认后
才设置 `HttpOnly`、`Secure`、`SameSite=Lax`、`Path=/api/v1` 的
`mh_acquisition` cookie，有效期为首次符合条件访问后配置的窗口。

拒绝和撤回会清除 `mh_acquisition`，写入一年有效的签名关闭凭据
`mh_acquisition_optout`。服务端在认证写入前优先检查关闭凭据：即使浏览器里还
残留一份旧同意 cookie，也不会用于新用户归因。隐私页 `/legal/privacy` 提供
“关闭来源统计”入口，不新增公开报表。

`DNT: 1`、`Sec-GPC: 1` 和浏览器 GPC/DNT 信号会同时在前端及服务端阻止采集、
确认和认证写入。`acquisition.enabled=false` 时前端不发提示、不写 cookie，服务端
也不读取旧 cookie。普通登录协议不承担来源用途同意：
`LoginView.vue` 和 `RegisterView.vue` 不再因登录协议调用来源确认。

2.4.55 历史验收覆盖邮件注册入口、OAuth 新用户、已有未归因用户登录、同一浏览器切换
账号、重复回调、拒绝后重进、隐私页撤回后重放旧 cookie、DNT、GPC、关闭配置、
未确认旧 cookie、无参数及其他活动参数。每个新建用户都只写入一次；已有账号保持
原值。

## 拟定同意文案与上线默认值

上线拟用简短中文文案：

> 是否允许本站为统计 X 引流效果，在注册时保存本次来源及首次访问时间？关联仅在
> 首次访问后 30 天内有效，报表只展示汇总数据。拒绝不影响登录、注册、第三方登录
> 或支付。

操作按钮为“允许统计”和“不允许”。拟定口径为首次符合条件的站内访问起 30 天，
可按上线前决定调整为 1 至 90 天。该文案、30 天和启用动作均待用户一次确认；
当前仓库默认仍为 `acquisition.enabled: false`。

## 配置与运维开关

`deploy/config.example.yaml` 中的配置为：

```yaml
acquisition:
  enabled: false
  window_days: 30
  allowed_hosts:
    - menghuan.si
```

关闭采集时，将部署配置的 `acquisition.enabled` 设为 `false` 并重启 Web 进程。
已有的 `users` 五列、历史归因和报表保持不变；浏览器旧 cookie 不再生效，新用户
五列保持 `NULL`。无需为此执行 SQL 或修改认证、订单、余额配置。

上线准备顺序如下，本次均未执行：

1. 备份数据库并保留当前镜像、配置和回退版本。
2. 构建带 SPA 的发布二进制，确认归因迁移 490 只有五列可空新增。
3. 先运行最终二进制的 `-check-migrations`，核对完整待执行迁移清单；再由运维在
   发布窗口运行 `-migrate-only`。应用进程继续使用
   `DATABASE_MIGRATION_MODE=validate`。
4. 先以 `enabled: false` 部署新二进制并做健康检查。确认文案和窗口后，仅把该开关
   改为 `true` 并重启。
5. 用只读 SQL 查询核对汇总，不在网页增加报表入口。

## 只读聚合报表

查询文件为 `deploy/sql/menghuan-x-attribution-report.sql`。使用只读角色并显式
设置只读事务：

```sh
PGOPTIONS='-c default_transaction_read_only=on' \
psql "$READ_ONLY_DATABASE_URL" \
  -v start_at='2026-12-01 00:00:00+08' \
  -v end_at='2027-01-01 00:00:00+08' \
  -X -q -A -t -F '|' -P null=NULL \
  -f deploy/sql/menghuan-x-attribution-report.sql
```

时间范围为 `[start_at, end_at)`，日期按 `Asia/Shanghai`。输出只有分组计数与金额，
不含用户、订单、收据、邮箱、URL、IP、UA 或第三方交易号。`report_section` 含义：

- `registrations`：所选注册时间内的归因新用户，按北京日和
  `profile/pinned/unmarked` 分组。
- `payment_users`：当日发生成功实付的全局去重人数 `paid_users`，以及其中全历史
  首次成功实付者 `first_successful_payers`。人数行不按币种拆开，同一人在同一天
  跨币种或跨链付款只计一次。
- `payments`：按行中的结算类别、币种、链、代币、支付方式和提供方分别列出成功
  订单数、首单数、首单实付 `first_order_gross_paid`、总成功实付
  `total_gross_paid`。金额列只在同一行桶内相加，不跨币种、链或代币求和。
- `refunds`：按实际成功退款时间另列退款次数与折回 `pay_amount` 口径的
  `confirmed_refund_amount`，不改写历史日毛实付。
- `anomalies`：待履约、履约失败、缺付款凭据、缺时间、时间倒置、付款早于注册、
  重复收据及退款凭据异常单列，不计入成功实付和首单人数。

主指标只接受同时满足以下条件的成功付款事实：`paid_at` 与 `completed_at` 存在，
`completed_at >= paid_at`，`paid_at >= users.created_at`，`pay_amount > 0`，
且有非空付款凭据 `payment_trade_no`。当前状态后来变成退款状态不会抹掉这一历史
成功事实。首单按该用户全历史有效成功事实的 `(paid_at, completed_at, id)` 排序，
因此所选区间外更早的首单会让区间内付款只计入总实付，不重复计入首充人数。

重复收据按用户、提供方、实例、商户、交易号和链/代币字段归并；最早成功事实作为
收据代表，其余计入异常。退款按 `REFUND_SUCCESS*` 审计记录的实际成功时间处理，
同一 `attemptID` 去重并按订单金额封顶；只有没有任何成功审计的旧结算才回退到
已有 `refund_at` 的 `refund_amount`。请求中、待处理、失败退款不计。

支付宝和微信人民币归为 `CNY`，并通过支付方式与提供方分桶。其他法币读取订单
快照中的三位币种。链上付款读取现有快照的链/代币；EPUSDT 创建新订单时保留现有的
`merchant_id` 和 `currency`，补充小写 `network`、大写 `token`，不读配置密钥，不改变结账、回调、
履约或金额。历史 EPUSDT 单缺少链或代币时留在 `unknown` 行。未知法币和缺失链
事实不推测为已知桶。

## 2.4.55 历史验收（2026-12-15）

原验收基线为 `7d6dcb1b16e04870c09e966b36bf2f7103525e38`，原补丁 SHA-256 为
`149fc02dd844edb8bc0a54347c07a1b04aa75a21b8d7db37fc829b5ca7c96113`。
该轮 PostgreSQL 从 525 条迁移增加到 526 条，旧版可在 `validate` 模式启动，
保留五列和合成来源行。2.5.10 已重新分配归因迁移号为 490。

历史日志位于 `/tmp/mh-migration-baseline-apply.log`、
`/tmp/mh-migration-final-precheck.log`、`/tmp/mh-migration-final-apply.log`、
`/tmp/mh-baseline-validate-start.log`。

### 2.4.55 历史验收证据

浏览器脚本为 `deploy/tests/menghuan-x-attribution-e2e.mjs`，只连接隔离 HTTPS
代理、隔离 PostgreSQL/Redis、独立无头 Chrome 和本地模拟 OAuth。脚本不启动真实
付款或访问 X。实测主矩阵 10 项通过：允许后邮件注册、首充报表、OAuth 新用户及
回调重放、旧标记下切换账号、拒绝、撤回后重放旧 cookie、DNT、GPC、未确认旧 cookie、
无参数及其他活动参数。关闭配置模式另测 1 项通过，旧有效同意 cookie 被忽略且新
用户保持未知。

合成报表脚本为 `deploy/sql/test-menghuan-x-attribution-report.sh`，在只读事务下
对 PostgreSQL 17 运行 32 条聚合结果断言，覆盖北京日界、全历史首单、跨币种全局
去重、并列首单、重复收据、履约失败、待履约、仅状态、退款审计去重、旧退款回退、
多链多代币及未知桶。迁移脚本
`deploy/sql/test-menghuan-x-acquisition-migration.sh` 覆盖重复执行、可空五列、
旧行保持未知及旧/新写入兼容。

最终全量测试命令、计数、失败根因与日志路径见下一节。

### 2.4.55 历史验收全量测试（2026-12-15）

以下结果均来自 2.4.55 的验收补丁。前端命令在 `frontend/` 执行，使用
`npx --yes pnpm@9.15.5`，未改依赖清单；后端命令在 `backend/` 执行。Go 计数为
`go test -json` 的测试事件数，包含子测试；包结果另行列出。

| 套件 | 实际命令 | 结果 | 日志 |
| --- | --- | --- | --- |
| 前端静态与开发测试 | `run lint:check`、`run typecheck`、`run test:manifest`、`exec vue-tsc -p dev/tsconfig.json --noEmit`、`exec vitest run --config dev/vitest.config.ts` | lint 0 error（3 条既有/测试未使用变量 warning）、类型检查通过、manifest 3/3、开发 Vitest 3 文件 58/58 | `/tmp/mh-frontend-lint.log`、`/tmp/mh-frontend-typecheck.log`、`/tmp/mh-frontend-manifest.log`、`/tmp/mh-frontend-dev-vitest.log` |
| 前端全量单测 | `exec vitest run --minWorkers=1 --maxWorkers=2 --pool=forks` | 705 文件、6,915 项全部通过，0 跳过 | `/tmp/mh-frontend-vitest-full.log` |
| 前端构建与嵌入 | `run build`、`run verify:embed`、`node --test deploy/spa/verify-spa-bundle.test.mjs`、`node deploy/spa/verify-spa-bundle.mjs frontend backend/internal/web/dist` | 构建通过，566 文件 manifest；SPA 契约测试 7/7，产物契约通过。未提交工作树的 `dirty=true` 属预期 | `/tmp/mh-frontend-build.log`、`/tmp/mh-frontend-verify-embed.log`、`/tmp/mh-final-spa-contract-test.log`、`/tmp/mh-final-spa-contract.log` |
| 后端默认全包 | `go test -json ./... -count=1` | 28,460 通过、0 失败、45 跳过；99 个包含测试的包通过，63 个无测试包跳过 | `/tmp/mh-go-default-final.json.log` |
| 后端 unit 全包 | `go test -tags=unit -json ./... -count=1` | 48,465 通过、0 失败、69 跳过 | `/tmp/mh-go-unit.json.log` |
| 后端 integration 全包 | `go test -tags=integration -json ./... -count=1` | 29,363 通过、0 失败、98 跳过 | `/tmp/mh-go-integration-final.json.log` |
| 后端嵌入与完整构建 | `go test -tags=embed ./internal/web`、`make build` | 通过，生成含最终 SPA 的 `backend/bin/server` | `/tmp/mh-go-embed-web.log`、`/tmp/mh-backend-embed-build.log` |
| 仓库 E2E（本地隔离） | `BASE_URL=http://127.0.0.1:18080 go test -tags=e2e -v -timeout=300s ./internal/integration/...` | 用户注册、登录、获取当前用户均通过；顶层共 10 个跳过，其中 9 个是需真实网关密钥或 Antigravity 专用模式的用例，1 个是 `TestAPIKeyLifecycle` | `/tmp/mh-go-e2e-final.log` |
| 合成 SQL | `deploy/sql/test-menghuan-x-acquisition-migration.sh`、`deploy/sql/test-menghuan-x-attribution-report.sh` | 迁移幂等/五列可空/旧行未知通过；报表 32 条聚合行断言通过 | `/tmp/mh-final-migration-script.log`、`/tmp/mh-final-report-script.log` |

`golangci-lint v2.13.0` 在本机默认 Go 1.27.4 下先遇到标准库 export data
版本不兼容；按 CI 的 Go 1.26.11 重建后，单次全仓运行到 30 分钟超时退出码 4，
超时前输出 `0 issues`，原始日志保留。复用该工具链和缓存，将 `go list ./...`
得到的 162 个包按 16 个一组（末组 2 个）分为 11 批完整重跑；全部批次退出码 0、
均为 `0 issues`，覆盖 162/162 且无重复，因此本轮没有新增或既有 lint 问题需要
区分。每批实际执行
`GOTOOLCHAIN=go1.26.11 /tmp/mh-tools126/golangci-lint run --timeout=10m <该批包路径>`。
批次汇总、每个包的归属和各批日志分别在
`/tmp/mh-lint-batches-summary.txt`、`/tmp/mh-go-packages-rel.txt`、
`/tmp/mh-lint-batch-aa.log` 至 `/tmp/mh-lint-batch-ak.log`。同版本另对本次改动
涉及的六个 Go 包单跑：
`./internal/acquisition ./internal/config ./internal/handler ./internal/repository ./internal/server/routes ./internal/service`
耗时 2.3 秒，退出码 0、`0 issues`。早期证据：
`/tmp/mh-golangci-final.log`、`/tmp/mh-golangci-final126.log`、
`/tmp/mh-golangci-changed126.log`。

首次默认全包有 1 个本改动测试断言仍期待旧 token 前缀 `v1`，实际实现为页面内存
标记 `p1`；修正断言为 `p1` 后定向通过并完成上表最终全包。首次 integration 全包有
1 组失败（父/子各记一次）：`internal/requestcapture` 的
`TestSmallRetentionPostgresStore/ClearRejectsOldQueuedCopies`。同环境干净基线单跑
及基线 `-count=5` 均通过；当前版 `-count=5` 也通过，显式隔离库单跑 1 顶层/8 子测试
通过；最终 integration 全包通过。该用例为时序不稳定，未改无关模块。日志：
`/tmp/mh-go-default.json.log`、`/tmp/mh-go-integration.json.log`、
`/tmp/mh-requestcapture-rerun-current.log`、`/tmp/mh-requestcapture-rerun-baseline.log`、
`/tmp/mh-requestcapture-rerun-current-5.log`、`/tmp/mh-opt-capture-pg.log`。

### 2.4.55 历史验收跳过项核对与补测

三次全包原始跳过数为 default 45、unit 69、integration 98。逐项原因和测试名保存在
`/tmp/mh-skip-audit.txt`。需要数据库或 Redis 的用例使用本机临时 PostgreSQL 17.12
与 Redis：按组建立独立库（`mh_opt_*`、`schedulable_timer_fixture`、
`sub2_tickets_test`），rollup 与 traffic 库先用最终二进制完成全量迁移；加密支付
组另起 `127.0.0.1:15439` 的临时实例。所有命令均带 `-count=1 -v`，日志中的 DSN
已去掉凭据。

| 组 | 原始跳过 default/unit/integration | 补跑入口 | 补测结果 | 日志 |
| --- | --- | --- | --- | --- |
| 账户定时器 PostgreSQL | 0 / 0 / 34 | `ACCOUNT_TIMER_TEST_DSN=…/schedulable_timer_fixture`，`go test -tags=integration ./internal/accounttimer -run '^TestIntegration'` | 21 顶层、36（含子测试）全部通过 | `/tmp/mh-opt-accounttimer.log` |
| 工单 PostgreSQL | 9 / 9 / 9 | `TICKET_TEST_DATABASE_URL=…/mh_opt_tickets`，`go test ./internal/repository -run '^TestTicketPostgres'` | 9/9 通过 | `/tmp/mh-opt-ticket-pg.log` |
| 加密支付与 sweeper | 0 / 0 / 16 | `CRYPTO_SWEEP_TEST_DSN=…127.0.0.1:15439/postgres`，`go test -tags=integration ./internal/cryptopay ./internal/cryptopay/sweeper -run '^TestPostgres'` | cryptopay 7 顶层/13 项通过；sweeper 8/8 通过 | `/tmp/mh-opt-cryptopay.log`、`/tmp/mh-opt-crypto-sweeper.log` |
| Prompt 审计 PostgreSQL 与 Redis | 6 / 6 / 6；3 / 3 / 3 | `PROMPT_AUDIT_TEST_POSTGRES_DSN=…/mh_opt_prompt`、`PROMPT_AUDIT_TEST_REDIS_ADDR=127.0.0.1:56379`，`go test ./internal/securityaudit -run '^(TestPromptAudit\|TestRedisPayloadStore\|TestPromptRuntime)'` | 16 顶层、31 项全部通过 | `/tmp/mh-opt-prompt-audit.log` |
| Rollup 差分与自愈 | 6 / 6 / 6 | `ROLLUP_DIFF_TEST_POSTGRES_DSN=…/mh_opt_rollup`，六项 `*Postgres` 用例 | 6 顶层、28 项全部通过 | `/tmp/mh-opt-rollup.log` |
| Traffic PostgreSQL | 4 / 4 / 4 | `TRAFFIC_TEST_POSTGRES_DSN=…/mh_opt_traffic`，`go test ./internal/repository -run '^TestTrafficPostgres'` | 4 顶层、8 项全部通过 | `/tmp/mh-opt-traffic.log` |
| Scoped Admin unit | 0 / 16 / 0 | `SCOPED_ADMIN_TEST_DSN=…`，repository `-run '^TestScopedAdmin'` 加 `TestAccountProxySelectionLargePoolAndTransactionalLeastUsed`，service `-run '^TestScopedAdmin'` | repository 14 顶层/29 项；service 18 顶层/42 项，全部通过 | `/tmp/mh-opt-scoped-repo.log`、`/tmp/mh-opt-account-proxy-selection.log`、`/tmp/mh-opt-scoped-service.log` |
| 支付并发限额 | 0 / 0 / 1 | `PAYMENT_ORDER_TEST_DSN=…/mh_opt_payment`，`go test -tags=integration ./internal/service -run '^TestPostgresCreateOrderPendingLimitIsSerializedPerUser$'` | 1/1 通过 | `/tmp/mh-opt-payment.log` |
| Auth pending 空引用回归 | 0 / 1 / 1 | `SUB2API_TEST_POSTGRES_DSN=…/mh_opt_auth_pending`，对应 `*_ClearsLegacyNullSessionReferencePostgres` | 1/1 通过 | `/tmp/mh-opt-auth-pending.log` |
| 连接追踪批写 | 1 / 1 / 1 | `CONNECTION_TRACE_TEST_POSTGRES_DSN=…/mh_opt_conn_trace`，`go test ./internal/repository -run '^TestConnectionTracePostgresBatchInsert$'` | 1 顶层、6 项通过 | `/tmp/mh-opt-conn-trace.log` |
| 请求捕获持续负载 | 1 / 1 / 1 | `CAPTURE_LOAD_TEST=1 go test ./internal/requestcapture -run '^TestCapture200LongStreams$'` | 1/1 通过 | `/tmp/mh-opt-capture-load.log` |
| 工单统计 PostgreSQL 验收 | 2 / 2 / 2 | 隔离容器内 PostgreSQL 监听自身 `127.0.0.1:55432`，Linux arm64 repository 测试二进制经 `docker exec` 在同一网络命名空间运行 `-test.run '^TestTicketRequesterStatsLocalPG'` | 2 顶层、18（含子测试）全部通过；两项日志都打印 `isolated endpoint=127.0.0.1:55432 database=sub2_tickets_test role=tickets_test search_path=pg_temp` | `/tmp/mh-ticketstats-localpg-pass.log`、`/tmp/mh-ticketstats-localpg-server.log` |

工单统计复验使用 `--network none` 的临时 `postgres:17-alpine` 容器，以
`postgres -p 55432 -c listen_addresses=127.0.0.1` 启动，并用合成角色
`tickets_test` 与同名数据库；先用
`GOTOOLCHAIN=go1.26.11 CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go test -c ./internal/repository`
编译测试二进制，再以 `docker exec -w /workspace/backend/internal/repository`
在容器网络命名空间内执行。先前宿主经 Docker 端口映射的两次失败及原因保留在
`/tmp/mh-opt-ticket-stats.log`；本次成功证据为
`/tmp/mh-ticketstats-localpg-pass.log`。

`TestAPIKeyLifecycle` 的原始请求只发 `name`，没有 `group_id`，所以在实例已有分组时
按产品规则返回 HTTP 400 `API_KEY_GROUP_REQUIRED` 并跳过。本地 E2E 库加入一个合成
公开分组后，携带 `group_id` 的手工补测完成了注册、登录和创建 Key，返回 200 且
响应含 Key；仅验证了创建，未覆盖 Key 的使用、更新、删除完整生命周期。不带
`group_id` 仍返回同样的 400。证据：`/tmp/mh-go-e2e-final.log`、
`/tmp/mh-opt-apikey-http.log`。原用例字段缺失未改动。

补测后剩余跳过均为外部依赖、显式排除项或非断言运行：需要真实付费/外部 API 的
DeepSeek、TypeSafe、OpenAI、MIHOMO 官方内核下载、TLS 外部指纹 capture/网络、Linux
xAI 抓包样本、插件进程 fixture，以及无真实网关 API Key/Antigravity 的 E2E 网关组；
RPC 耗时报告、登录耗时报告、管理路由分类 dump、DingTalk 禁用哨兵和 fake kernel
helper 是测量或哨兵入口；E2E 的 `TestAPIKeyLifecycle` 仅保留创建键的手工覆盖。
上述未覆盖项均未访问生产或外部真实账户。

## 仍需上线前决定

1. 确认简短同意文案、首次访问后 30 天窗口，以及上线时把 `enabled` 从 `false`
   切为 `true`。
2. 确认保留五个可空列的应用回退策略；删除列属于另行审批的数据销毁操作。
3. 确认两条 X 固定链接的发布动作。本次没有改动 X 内容。

## 尚未覆盖与数据缺失口径

- 生产历史用户不会回填；没有有效归因列的行始终按未知处理。
- 历史 EPUSDT 单没有链/代币快照，保留在 unknown 桶。新快照只对上线后创建的订单
  生效，不从可变配置猜测旧单。
- 没有付款币种快照的其他法币、没有付款凭据的完成状态单、只有状态没有付款事实
  的单都单列异常，不纳入成功实付。
- 同一订单同时存在旧累计退款字段和新的成功退款审计时，审计作为明确成功凭据；
  旧字段超出审计总额的差额进入退款证据异常，不重复计入退款金额。
- 清除浏览器 cookie、换浏览器/设备、确认前整页刷新后未再确认，或在未加载站点
  前端脚本的直接 API 注册，都保持未知。
- 外部 OAuth Broker 若在自己的系统先建主站用户，主站没有新用户插入事件时不归因。
- 本地环境未连接生产支付渠道，未做真实支付宝、微信、EPUSDT 或链上付款；使用现有
  状态机语义、快照与合成订单验证。
