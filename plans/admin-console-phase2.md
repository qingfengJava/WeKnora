# 统一管理后台 Phase 2 设计稿（v1 已确认）

> 前置：`plans/admin-console.md`（v1，S1-S8 已实现并验证，2026-12-11）。
> 本稿对应 v1 的 S9「治理写操作与语义扩展」。
> 状态：**已确认**（2026-12-14 用户对第 8 节 Q1-Q4 全部选择推荐口径），可按 S9-S14 实施。

## 1. 目标与非目标

### 目标（治理写操作，全部系统超管专属）

1. **租户冻结/解冻**：`tenants.status` 落地强制点（当前该列存在但无任何 enforcement）。
2. **租户配额调整**：单租户 `storage_quota` 列级写入（现有只有全量 BulkSet）。
3. **强制解除共享**：跨租户撤销 KB share / agent share（含间接暴露面），带影响预览。
4. **绑定修复**：清理 agent config 中失效引用（missing KB ID / missing skill name），dry-run + apply。
5. **渠道治理**：MCP endpoint / embed channel 跨租户清单 + 紧急停用/启用。
6. **审计导出**：当前筛选结果 CSV 流式导出（上限 1 万行），导出行为本身入审计。

### 非目标（明确不做）

- 跨租户 KB/文档**迁移**（数据面：chunks/embeddings/文件/share 级联，风险与工作量不成比例）→ phase 3 候选。
- 改他人 KB 内容、agent prompt/模型配置等**内容写**（治理 ≠ 代运营）。
- 请求级 KB 选择治理（`qa_request.go` 的瞬态选择，无持久化对象可治理）→ 声明 out-of-scope。
- 绑定索引表（规模化触发后再做）→ phase 3。
- 通知基础设施（站内信/邮件）：现状无此设施，不为本 phase 新建 → 见 Q3。
- 数据库迁移：本 phase 全部能力可用现有列达成（`status`、`enabled`、`storage_quota` 均已存在）。

## 2. 现状锚点（已核实，file:line 可直接引用）

| 锚点 | 位置 | 结论 |
| --- | --- | --- |
| 租户状态列 | `types/tenant.go` L93-94 | `Status` 默认 'active'；**全仓库无 enforcement**（middleware 只查 member.Status） |
| 租户更新 | `service/tenant.go` L161；`repository/tenant.go` L121-127 | 整行 Updates（Omit ChatHistoryConfig）→ 并发设置写会被覆盖，治理写必须列级 |
| 配额全量写 | `interfaces/tenant.go` L33-35 `BulkSetStorageQuota` | 单租户列级写需新增 repo 方法（照 BulkSet 先例） |
| 共享撤销权限 | `service/kbshare.go` L236-263 `canManageShare` | 要求 callerTenant==sourceTenant 且 tenant-admin，或 org-admin 成员；**超管非源租户成员会被拒** |
| KB 撤销审计 | `service/kbshare.go` L206-208 | 已有 `kb.share_removed` 埋点 |
| agent 撤销审计 | `service/agent_share.go` L284-300 | **无审计埋点**（v1 遗漏点，本 phase 补齐） |
| 会话鉴权租户解析 | `middleware/auth.go` L399-408、L802-808 | freeze 强制点 1 |
| API key 鉴权 | `middleware/auth.go` L411+ `authenticateAPIKeyRequest` | freeze 强制点 2 |
| embed 鉴权 | `middleware/embed_auth.go`（含 fakeTenantService 测试） | freeze 强制点 3 |
| MCP 鉴权 | `repository/mcp_endpoint.go` L38 `GetByTokenHash` 调用方（service/mcp_endpoint.go） | freeze 强制点 4 |
| agent 写服务 | `service/custom_agent.go` UpdateAgent（v1 已埋 `agent.updated`） | 修复复用此入口，审计自动留痕 |
| MCP/embed 实体 | `types/mcp_endpoint.go` L21-36；`types/embed_channel.go` L13-29 | 均有 `Enabled` 列与 tenant 索引；token 均 hash/隐藏 |
| 超管路由骨架 | `router/routes_admin_console.go`（v1） | 新路由只加行；`RequireSystemAdmin` 复用 |
| 审计常量 | `types/audit_log.go`（v1 已加 agent.*/skill.*） | 本 phase 追加治理常量 |

## 3. 决策

- **D1 写面最小**：只做第 1 节六类治理写；所有写路由挂 `/system/admin/*` + `RequireSystemAdmin`。
- **D2 强制理由 + 影响预览**：写请求 body 必带 `reason`（非空，入审计 details）；前端确认对话框先展示影响面（复用 v1 bindings/usage API），冻结与撤销需二次确认。
- **D3 审计不变量延续**：best-effort（`_ = Log`），审计失败不阻断治理写；新增常量：`tenant.suspended` / `tenant.resumed` / `tenant.quota_changed` / `share.revoked_kb` / `share.revoked_agent` / `agent.binding_repaired` / `mcp.endpoint_disabled` / `mcp.endpoint_enabled` / `embed.channel_disabled` / `embed.channel_enabled` / `audit.exported`。agent share 撤销在 **service 内**补埋点（业务路径同受益）。
- **D4 冻结语义（Q1 已确认：读+写全拒）**：冻结租户的**所有租户级业务请求**（读+写）在四个鉴权强制点返回 403 `tenant_suspended`；豁免：登录/自身 auth、租户列表/切换（允许离开）、`/system/admin/*`、平台设置读。API key / embed / MCP 同拒。**已入队异步任务继续执行**（worker 不做租户状态检查）——接受为已知限制，列 phase 3。
- **D5 超管撤销共享**：`canManageShare` 增加显式分支 `types.IsSystemAdminFromContext(ctx) → true`。该 flag 仅由 `RequireSystemAdmin` 中间件设置，业务路径不可能携带；配套测试断言非超管 ctx 行为不变。admin handler 层另记 `share.revoked_*`（含 source_tenant/org/reason）。
- **D6 修复只剪失效引用**：dry-run 返回 diff（将移除的 KB ID / skill name 列表）；apply 复用 `UpdateAgent`（ctx 注入目标租户，超管已授权），**不改 KBSelectionMode/SkillsSelectionMode**（mode=all 的"覆盖未来 KB"语义不动）。admin 层记 `agent.binding_repaired` + diff。
- **D7 渠道停用不粘滞（Q4 已确认：租户可自助恢复）**：停用=列级 `Enabled=false`；租户 owner 仍可通过现有业务更新路径自行重新启用（应急止血 vs 业务自助的平衡）；需要粘滞封禁时用 D4 冻结租户。零迁移。
- **D8 配额列级写**：新增 repo `SetTenantQuota(ctx, id, bytes)`（照 BulkSet 先例）；允许低于已用量——现有上传配额检查自然阻断新增上传，属预期语义，不做额外校验。
- **D9 导出**：GET `/system/admin/audit-log/export` 复用 ListAuditLogs 筛选，CSV 流式、硬上限 10000 行、截断时响应头 `X-Export-Truncated: true`；记 `audit.exported`（含筛选与行数）。
- **D10 接线串行**：延续 v1 D7——`routes_admin_console.go`/`container.go` 共享接线文件后端步骤串行（S9→S10→S11→S12→S13→S14）；前端随各步骤并行。
- **D11 零迁移**：本 phase 不新增表/列/迁移文件。

## 4. 不变量（每步完成后必须保持）

1. 业务 API 的租户隔离与 RBAC 对**非超管**行为零变化（D5 分支仅超管 ctx 命中）。
2. 审计 best-effort，不阻断任何写。
3. 治理写全部列级更新，禁止整行 Updates 覆盖并发设置写。
4. 冻结可逆、修复可重跑（幂等：重复冻结 409、重复撤销 404、无失效引用时 apply 为 no-op 成功）。
5. 清单/导出 DTO 白名单：不含 token、prompt、密钥（延续 v1）。
6. v1 全部测试保持绿。

## 5. 步骤（每步含任务/验证/退出标准/回滚）

### S9 租户冻结/解冻 + 四强制点
- 任务：repo `SetTenantStatus`；admin service/handler `POST /system/admin/tenants/:id/suspend|resume`（reason 必填）；`middleware` 新增 `ensureTenantActive`  helper 接入 auth.go 两处、embed_auth、MCP 鉴权；审计常量；前端租户页冻结/解冻按钮+确认框（S10 一并做 UI 亦可，本步先 API+测试）。
- 验证：`go test ./internal/middleware/ ./internal/handler/ -run 'TenantSuspend|AdminTenant'`；四路径各一条 403 用例 + 豁免用例 + 非超管行为不变用例。
- 退出标准：冻结租户在会话/API key/embed/MCP 四路径均 403，豁免面正确，审计留痕。回滚：revert。

### S10 单租户配额 + 租户治理 UI
- 任务：repo `SetTenantQuota`；`PUT /system/admin/tenants/:id/quota`；前端 AdminTenants.vue 行操作（冻结/解冻/配额对话框，reason 必填，影响预览=当前用量）。
- 验证：handler 测试（配额列级写不碰其它列）；前端 build；预览环境手工核对。
- 退出标准：配额调整生效且并发设置写不被覆盖。回滚：revert。

### S11 强制解除共享 + agent share 审计补齐
- 任务：`canManageShare` 超管分支；`DELETE /system/admin/shares/kb/:share_id`、`/shares/agent/:share_id`（reason）；agent_share.go RemoveShare 补埋点；前端 AdminBindings.vue 直接/间接暴露表行操作「强制解除」（影响预览=该组织成员将失去访问）。
- 验证：service 测试（超管 ctx 可撤、普通 ctx 不变、404 幂等）；handler 路由测试；审计断言。
- 退出标准：跨租户撤销可用且双路径审计齐备。回滚：revert。

### S12 绑定修复 dry-run/apply
- 任务：`GET /system/admin/bindings/agents/:id/repair-preview`、`POST .../repair`（reason）；service 计算 missing 集合→构造剪枝后 config→UpdateAgent；前端资源页 agent 详情「修复失效绑定」按钮+diff 预览。
- 验证：service 测试（mode 不变、只剪 missing、no-op 幂等、审计 diff）；前端 build。
- 退出标准：预览与 apply 一致，mode=all 语义不受影响。回滚：revert。

### S13 渠道治理（MCP/embed）
- 任务：`GET /system/admin/channels/mcp|embed`（白名单 DTO：id/name/tenant/enabled/scope 计数，**不含 token**）；`PUT /system/admin/channels/mcp/:id/enabled`、embed 同（reason）；前端新 tab「渠道治理」。
- 验证：handler 测试（DTO 无 token 字段、列级 Enabled 写、审计）；前端 build + i18n 六语。
- 退出标准：跨租户清单与停启用可用，token 零泄露。回滚：revert。

### S14 审计导出 + 总回归
- 任务：export handler（CSV 流、上限、截断头、审计）；前端审计页导出按钮；全量回归（handler/router/service/middleware + 前端 build/type-check/check-i18n）；预览环境刷新验证。
- 退出标准：v1+v2 全测试绿；预览六模块+写操作演示通过。回滚：revert。

依赖图：S9→S10→S11→S12→S13→S14（后端接线串行）；各步前端仅依赖本步 API。

## 6. 风险与对策

| 风险 | 对策 |
| --- | --- |
| 冻结遗漏鉴权路径导致"冻不住" | S9 四强制点清单化测试；phase 3 复核 worker/自动化路径 |
| 超管 bypass 扩大业务 guard 面 | flag 仅中间件设置 + 非超管回归测试（不变量 1） |
| 整行更新覆盖并发设置 | 列级 repo 方法 + 测试断言其它列不变 |
| 撤销共享影响组织成员而无通知 | Q3 决策；默认审计留痕+影响预览事前告知操作者 |
| 渠道停用被租户自助恢复 | D7 明示不粘滞；粘滞需求走冻结 |
| 修复误改 scope 语义 | D6 只剪 missing；dry-run diff 人工确认 |
| 导出泄露敏感 details | details 契约已脱敏（v1）；上限+审计+白名单列 |

## 7. 对抗性自审（已纳入设计的发现）

- F1 `canManageShare` 拒绝超管（kbshare.go L244-262）→ D5。
- F2 整行 UpdateTenant 覆盖并发写（repository/tenant.go L121-127）→ D8/不变量 3。
- F3 只 guard 会话路径会经 API key/embed/MCP 泄漏冻结 → D4 四强制点。
- F4 agent share RemoveShare 无审计（agent_share.go L284-300）→ S11 补齐。
- F5 渠道 Enabled 可被业务路径恢复 → D7/Q4 显式决策，不假装粘滞。
- F6 mode=all 覆盖未来 KB，修复若改 mode 会扩大/缩小暴露面 → D6 禁改 mode。
- F7 冻结后已入队异步任务继续跑 → D4 已知限制，phase 3 候选 worker 侧检查。
- F8 配额低于已用量阻断上传是现有检查的自然结果 → D8 明示，不新增校验分支。

## 8. 业务口径确认记录（2026-12-14 用户确认，全部选推荐）

- **Q1 冻结语义 = 读+写全拒**：四鉴权强制点 403 `tenant_suspended`；豁免登录/自身 auth、租户列表/切换、`/system/admin/*`、平台设置读。已入队异步任务继续执行为已知限制（F7）。
- **Q2 修复范围 = 只剪失效引用**：不改 KBSelectionMode/SkillsSelectionMode；mode=all 覆盖未来 KB 语义不变（D6）。
- **Q3 撤销通知 = 不通知+审计**：操作前影响预览告知操作者；撤销审计含 reason/org/source tenant（D2/D3）。不建通知设施。
- **Q4 渠道恢复 = 租户可自助恢复**：停用仅列级 Enabled=false；粘滞封禁走租户冻结（D7）。零迁移。

无遗留待确认假设。实施时若发现与上述口径冲突的现状行为，先回本稿修订再动代码。

## 9. Phase 3  backlog

跨租户 KB 迁移、绑定索引表、worker 侧冻结检查、通知基础设施、治理操作审批流（双人复核）。