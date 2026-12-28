# wicket-pg 项目文档索引

> 本文档是 wicket-pg 的知识库入口：AI agent 与维护者都从这里开始。生成于 2026-08-08 全量文档更新。

## 项目速览

- **类型:** Go 库（独立单包项目，monolith）
- **语言:** Go 1.27
- **模块:** `github.com/gonewx/wicket-pg`
- **架构:** 端口与适配器（六边形）——wicket 定义端口与契约套件，本仓是平级适配器仓
- **数据库:** PostgreSQL 15+（`pgx/v5` 原生驱动，不经 `database/sql`）
- **状态:** 实现完成，已适配 wicket v0.30.0（套件 7.1.0；最新迁移为 000008）。v0.7.0（2026-12-27 发布，发布说明见 `CHANGELOG.md` 的 `[0.7.0]` 段）：要求 wicket v0.30.0，适配器与 schema 同 v0.6.0，无新迁移。v0.6.0（2026-12-26 发布，发布说明见 `CHANGELOG.md` 的 `[0.6.0]` 段）：要求 wicket v0.27.0，新增按用户移除的 10 个方法与迁移 000008。v0.5.0（2026-11-27 已发布，发布说明见 `CHANGELOG.md` 的 `[0.5.0]` 段）：要求 wicket v0.15.0，新增迁移 000007（设备流 / CIBA 请求的 `version` 列、会话的 `renewed` 列），设备流与 CIBA 更新改为版本守卫并新增 `DeviceFlowStore.TakeByDeviceCode`，会话新增原子的 `RenewSession` / `TouchSession`；本仓没有面向 wicket v0.13.0 / v0.14.0（套件 5.0.0）的发布。v0.4.0（2026-11-22 已发布，发布说明见 `CHANGELOG.md` 的 `[0.4.0]` 段）要求 wicket v0.10.0，补齐 `RefreshTokenStore.RemoveOnlineRefreshTokensBySession`（登出时撤销会话的在线刷新令牌），不新增 store 与迁移。v0.3.0（2026-11-22 已发布，wicket v0.8.0）新增 PAR store（`PushedAuthorizationRequestStore`）与迁移 000005（Story 5.1）、DCR store（`ClientRegistrationStore`，同时实现 `ClientOriginLookup`）与迁移 000006（Story 5.2），发布说明见 `CHANGELOG.md` 的 `[0.3.0]` 段；开启 DCR 前须用 `RegisterClient` 预置既有客户端（见部署指南第五节）。此前已发布 v0.2.1（2026-11-21，更正 v0.2.0 升级说明中的刷新令牌回收建议，不改代码与 schema）、v0.2.0（2026-11-21，面向 wicket v0.8.0；发布说明见 `CHANGELOG.md`）与 v0.1.0 / v0.1.1 / v0.1.2 / v0.1.3（与 wicket v0.1.x 组合时用 v0.1.3）

### 快速参考

| 项 | 值 |
|---|---|
| 推荐版本 | `v0.7.0`（2026-12-27 发布；要求 wicket v0.30.0；从 v0.6.0 升级无新迁移）；宿主仍在 wicket v0.27.0 至 v0.29.0 时用 `v0.6.0`（2026-12-26 发布；要求 wicket v0.27.0；从 v0.5.0 升级须先停掉 v0.5.0 实例，再 `Up` 应用 000008，并调用 `SetHandleStorage`，`ConformsTo()` 变为 7.1.0）；宿主仍在 wicket v0.15.0 至 v0.17.0 时用 `v0.5.0`（已于 2026-11-27 发布；要求 wicket v0.15.0；从 v0.4.x 升级须先停掉 v0.4.x 写入方，再 `go get` 后 `Up` 应用 000007，`ConformsTo()` 变为 6.0.0）；宿主仍在 wicket v0.10.0 至 v0.12.0 时用 `v0.4.0`（已于 2026-11-22 发布；要求 wicket v0.10.0；从 v0.3.x 升级只需 `go get`，无新迁移、无回填，`ConformsTo()` 变为 4.0.0）；宿主仍在 wicket v0.8.0 时用 `v0.3.0`（已于 2026-11-22 发布；新增 PAR / DCR store，要求 wicket v0.8.0；从 v0.2.x 升级只需 `go get` 后 `Up` 应用 000005 / 000006，无需回填；从 v0.1.x 升级须先停旧写入方再 `Up` 应用 000004，v0.1.x 签发的刷新令牌回填前不得对其调用 `RemoveExpired`，见部署指南第六节）；与 wicket v0.1.x 组合时用 `v0.1.3`（v0.1.x 线最新发布；v0.1.0 因分发层分裂不推荐引用） |
| 关键依赖 | `github.com/gonewx/wicket v0.30.0`（三套件 `SuiteVersion` 7.1.0，十一个 `ConformsTo()` 均返回 7.1.0）、`github.com/jackc/pgx/v5 v5.13.0`、`gopkg.in/yaml.v3 v3.0.1`（仅测试） |
| 入口点 | `store.NewXxxStore(pool, logger)` × 11、`migrations.Up/Down(ctx, pool)` |
| 测试总量 | 189 个测试函数（门禁 + 单测 + 审计 + 契约套件 + e2e，按 `^func Test` 计） |
| 门禁 | 三项血缘门禁（原创作权 / 零血缘标注 / 中性提交信息） |

## 生成的文档

- [项目概览](./project-overview.md) — 目的、状态、技术栈、仓库结构
- [架构文档](./architecture.md) — 端口与适配器设计、store 基座、错误映射、schema 哲学
- [源码树分析](./source-tree-analysis.md) — 带注释的目录结构与职责
- [数据模型](./data-models.md) — 12 张表 / 25 个索引的职责总览与迁移策略
- [开发指南](./development-guide.md) — 环境搭建、构建、测试命令
- [部署与 CI 指南](./deployment-guide.md) — CI 三 job 管线、发布流程、从 v0.1.x 升级
- [贡献指南](./contribution-guide.md) — 血缘门禁、提交约定、代码规范
- [API 契约](./api-contracts.md) — 十一个 store 构造器与方法的完整签名、迁移入口、错误哨兵

## 既有文档

- [Schema 设计记录](./schema-design-record.md) — 逐表逐索引指名对应端口方法（维护 schema 必读）
- [初始化与交接记录](./HANDOFF.md) — 骨架期交接说明（历史文档，已由当前文档集取代）
- [README](../README.md) — 用户快速开始（安装 / 迁移 / 注入）
- [PROVENANCE](../PROVENANCE.md) — 独立创作声明（零上游血缘）

## 设计期产物（只读参考）

- [架构脊柱](_bmad-output 侧) — `_bmad-output/planning-artifacts/architecture/architecture-wicket-pg-2026-08-07/ARCHITECTURE-SPINE.md`
- [正式契约 SPEC](_bmad-output 侧) — `_bmad-output/specs/spec-pg-storage-adapter/SPEC.md`（含 port-contract / schema-design / conventions / lineage-gates / preconditions 五个 companion）
- [PRD](_bmad-output 侧) — `_bmad-output/planning-artifacts/prds/prd-wicket-pg-2026-08-07/prd.md`

## 快速开始（简述）

```bash
# 本仓开发：任何 go 命令必须 GOWORK=off（外部 go.work 不含本模块）
GOWORK=off go build ./...
GOWORK=off go test ./tests/lineage/...

# 宿主接入：见 README.md 或 development-guide.md
GOWORK=off go get github.com/gonewx/wicket-pg@v0.7.0
```

对 AI agent：**写任何代码前先读 `_bmad-output/project-context.md`**（26 条本仓特有规则）与 [贡献指南](./contribution-guide.md)（门禁红线）。最常踩的三个坑：词表必须字符串拼接、文件头版权行、凭据禁止落日志。

---

_由 bmad-document-project 工作流生成 · 深扫（deep）级别 · 2026-08-08_
