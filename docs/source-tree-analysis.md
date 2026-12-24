# wicket-pg 源码树分析

> 面向读者的任务：一眼看清每个目录干什么、入口在哪、改动落到哪个文件。

## 一、目录总览

```
wicket-pg/
├── store/                       # ★ 适配器实现（核心交付物）
│   ├── base.go                  #   共享基座 baseStore（pool/logger/codec）
│   ├── codec.go                 #   payloadCodec：版本容器 JSON 编解码
│   ├── errors.go                #   mapDuplicateErr / mapReadErr：SQLSTATE→哨兵
│   ├── authorization_code.go    #   AuthorizationCodeStore（授权码）
│   ├── refresh_token.go         #   RefreshTokenStore（刷新令牌，版本守卫）
│   ├── reference_token.go       #   ReferenceTokenStore（引用令牌）
│   ├── user_consent.go          #   UserConsentStore（用户同意，复合键 upsert）
│   ├── persisted_grant.go       #   PersistedGrantStore（持久化 grant，多维过滤）
│   ├── device_flow.go           #   DeviceFlowStore（设备流，双码）
│   ├── backchannel_authentication_request.go  # BackchannelAuthenticationRequestStore（CIBA）
│   ├── pushed_authorization_request.go        # PushedAuthorizationRequestStore（PAR，可选端口，原子取出）
│   ├── client_registration.go   #   ClientRegistrationStore（DCR + ClientOriginLookup，墓碑同行，revision 守卫）
│   ├── session.go               #   SessionStore（会话，text[] 原子追加）
│   ├── key_records.go           #   KeyRecordStore（密钥记录，部分唯一索引）
│   ├── stored_key.go / retrying_pool.go / failure_log.go  # 句柄摘要 / 40001 重发 / 失败日志
│   └── *_test.go                #   单测（基座/编解码/错误映射/ConformsTo/按条件移除 scoped_removal_test.go/PAR 与 DCR nil 守卫）
├── migrations/                  # ★ 迁移入口
│   ├── migrations.go            #   Up / Down（go:embed *.sql，幂等记账）
│   ├── 000001_init.up.sql       #   初始 schema：9 业务表 + 记账表 + 13 索引
│   ├── 000001_init.down.sql
│   ├── 000002_device_flow_user_code.up.sql   # 设备流 user_code 列 + 唯一索引
│   ├── 000002_device_flow_user_code.down.sql
│   ├── 000003_session_subject_id.up.sql      # 会话 subject_id 列 + 索引
│   ├── 000003_session_subject_id.down.sql
│   ├── 000004_scoped_removal_columns.up.sql  # 按条件移除定位列（7 列）+ 8 索引 + 存量回填
│   ├── 000004_scoped_removal_columns.down.sql
│   ├── 000005_pushed_authorization_requests.up.sql  # PAR 表 + retention_expiration 回收索引
│   ├── 000005_pushed_authorization_requests.down.sql
│   ├── 000006_client_registrations.up.sql    # DCR 表 + allowed_cors_origins GIN 索引
│   ├── 000006_client_registrations.down.sql
│   ├── 000007_version_guards_session_renewed.up.sql  # 设备流 / CIBA version 列 + sessions.renewed 列（回填）
│   ├── 000007_version_guards_session_renewed.down.sql
│   ├── 000008_hashed_bearer_handles.up.sql   # 五张表的句柄改存 SHA-256 摘要（不可逆）
│   ├── 000008_hashed_bearer_handles.down.sql
│   └── *_audit_test.go          #   时钟审计 / schema 记录三方一致审计
├── tests/
│   ├── lineage/                 # ★ 血缘门禁（CI 第一个 job）
│   │   ├── lineage_test.go      #   三项门禁（版权头/零标注/中性提交）
│   │   └── discrimination_test.go # 判别力探针（故意制造违规验证门禁会红）
│   ├── conformance/             # ★ 契约套件接入点（CI conformance job）
│   │   ├── factory.go           #   隔离 schema 工厂（每次全新空 store）
│   │   ├── grant_fixtures_test.go  # 九个 grant 族套件入口（含 PAR、DCR）
│   │   ├── session_fixture_test.go # session 套件入口
│   │   ├── keymgmt_fixture_test.go # keymgmt 套件入口
│   │   └── *_test.go            #   套件外的补充断言（独立拷贝语义等）
│   └── e2e/                     #   真实 PostgreSQL e2e（28 个文件，124 个测试函数）
│       ├── migrations_e2e_test.go        # 迁移生命周期/幂等/回滚/search_path
│       ├── schema_record_e2e_test.go     # schema 契约列级断言
│       ├── wicket_host_e2e_test.go       # 真实 wicket 宿主走签发、刷新、内省、撤销
│       ├── handles_at_rest_e2e_test.go   # 句柄落库形态与 000008 存量换算
│       ├── isolation_e2e_test.go         # 更高默认隔离级别下的并发结果
│       ├── ci_job_e2e_test.go            # CI 配置静态契约（yaml 解析）
│       ├── readme_quickstart_e2e_test.go # README 快速开始示例可编译性
│       ├── scoped_removal_*_e2e_test.go  # 000004 定位列写值/回填与按条件移除效果
│       ├── version_guards_session_renewed_e2e_test.go  # 000007 存量行升级（版本列 / renewed 回填）与续期不重写 payload
│       ├── online_refresh_removal_e2e_test.go # 在线刷新令牌按 session 移除（缺键遗留行、NUL scope、更新后判定、坏 payload 回滚）
│       └── {store}_e2e_test.go           # 各 store 语义 e2e
├── internal/lineage/            # 预留（空）
├── docs/                        # 本知识库（index 见 index.md）
├── .github/workflows/ci.yml     # CI：lineage-gates → build、conformance
├── .github/workflows/release.yml # 推送 vX.Y.Z tag 时按 CHANGELOG 段落创建 GitHub Release
├── go.mod / go.sum
├── LICENSE                      # MIT
├── PROVENANCE.md                # 独立创作声明
└── README.md                    # 用户快速开始
```

## 二、关键目录职责与入口

| 路径 | 职责 | 入口点 |
|---|---|---|
| `store/` | 十一个 store 适配器，共享基座 | `NewXxxStore(pool, logger)` 十一个构造器 |
| `migrations/` | schema DDL + 幂等迁移 | `migrations.Up(ctx, pool)` / `Down(ctx, pool)` |
| `tests/lineage/` | 血缘门禁（零第三方依赖） | `go test ./tests/lineage/...` |
| `tests/conformance/` | 契约套件接入（需真实 PG） | `go test ./tests/conformance/...` |
| `tests/e2e/` | 语义/配置 e2e（需真实 PG） | `go test ./tests/e2e/...` |
| `internal/lineage/` | 预留实现落点 | — |

## 三、文件组织规律

- **每 store 一个文件**，命名 `snake_case` 即表名转写；构造器形态全仓统一。
- **测试就近放置**：单测放同包（`store/`、`migrations/` 内 `*_test.go`），需要真实数据库的放 `tests/` 下外部测试包（`package xxx_test` 或 `package e2e_test`）。
- **门禁自证**：`discrimination_test.go` 故意构造违规（缺版权头、带上游标注）验证门禁判别力，本身也是门禁的一部分。
- **迁移与 store 三方一致**：`migrations/schema_record_audit_test.go` 审计「设计记录 ↔ 迁移 SQL ↔ store 源码」一致；`clock_audit_test.go` 审计 SQL 无时钟函数。

## 四、测试总量与分布（187 个测试函数，按 `^func Test` 计）

| 包 | 数量 |
|---|---|
| `store/` 单测 | 29 |
| `migrations/` 审计 | 5 |
| `tests/conformance/` | 23（含 11 个套件入口 + 补充断言） |
| `tests/e2e/` | 124 |
| `tests/lineage/` | 6（3 门禁 + 3 探针） |

## 五、构建与测试命令

```bash
GOWORK=off go build ./...            # 构建
GOWORK=off go test ./...             # 全量单测（e2e/conformance 无库则跳过）
GOWORK=off go test ./tests/lineage/...     # 血缘门禁（无需数据库）
WICKET_PG_TEST_DATABASE_URL=... GOWORK=off go test ./tests/conformance/...  # 契约套件（需 PG 15）
WICKET_PG_TEST_DATABASE_URL=... GOWORK=off go test ./tests/e2e/...          # e2e（需 PG 15）
```
