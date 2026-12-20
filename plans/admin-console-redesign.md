# 管理后台重构设计（admin-console-redesign）

> 承接：`plans/admin-console.md`（S1–S8）、`plans/admin-console-phase2.md`（S9–S14）、`plans/admin-console-phase3.md`（S15–S20），本文从 S21 起编号。
> 状态：设计 + 全量实现（本分支）。术语沿用既有计划：**空间 = 租户（tenants）**、**部门 = 飞书部门协作组织（`organizations.department_id`）**、**平台 RBAC = `platform_*` 表 + `admin.*` 权限点**、**dept-share**。
> 目标：把 `/admin` 从「审计与治理」型后台重构为**企业视角的统一管理台**——页面与前台设置同源同风格，叠加平台管理视角（默认配置下发 + 锁定、按部门盘点与开放、资源关联治理）。

---

## 1. 现状盘点与差距

### 1.1 现有后台（重构前）

| 位置 | 现状 |
| --- | --- |
| 壳层/菜单 | `frontend/src/views/admin/AdminLayout.vue`：四组 `platform / identity / governance / system`，菜单按 `adminAccess` 权限点过滤 |
| 路由 | `frontend/src/router/index.ts`（`/admin` 独立顶级路由，13 个子页面） |
| 接口 | `frontend/src/api/admin/index.ts`；后端 `routes_platform_admin.go`（`/api/v1/admin` 权限点守卫）+ `routes_admin_console.go`（`/api/v1/system/admin` 仅 `is_system_admin`，治理写操作集中于此） |
| 服务 | `internal/application/service/admin_{resource,binding,stats,usage,audit,kb_governance,agent_governance,models,dept_orgs}.go` |
| 权限点 | 迁移 `000143` 种子 16 个 `admin.*` + `000146` 追加 `admin.model.read/write`；`routes_platform_admin.go` 的 `PermAdmin*` 常量仅 12 个，**缺少 `admin.model.write` / `admin.resource.write` / `admin.tenant.write` / `admin.setting.write`**（必须对齐项，已补齐） |
| 能力 | 已有：跨租户知识库/智能体治理清单与详情、部门授权 dept-share、绑定反查与修复、模型中心开放开关、租户冻结/配额/分类、审计中心、T+1 用量聚合；**缺失**：技能治理写、平台默认配置下发与锁定、能力中心统一入口、概览效率指标与口径 |

### 1.2 前台可平移的页面（`/platform`）

- 壳层：`views/platform/index.vue`；设置总入口 `views/settings/Settings.vue`（分组：账户 / 空间 / 模型与运行时 / 集成 / 数据与扩展 / 系统管理）。
- 管理类页面：`ModelSettings`、`MemoryWorkspaceSettings`、`AssistantSettings`、`EnvVarSettings`、`CredentialVaultSettings`、`SandboxSettings`、`TenantInfo`、`TenantMembers`、`DefaultSettings`、`ChatHistorySettings`、`IMChannelPanel`、`AgentEmbedChannelPanel`、`ApiIntegrationSettings`、`McpServerIntegrationSettings`、`SkillSettings`、`KnowledgeBaseList`、`AgentList` 等。

### 1.3 核心缺口

1. **无平台默认配置下发与锁定**：`tenants.*config` 只有租户自身值，平台无法声明“此配置由平台下发且业务不可改”。
2. **技能只有只读盘点**：`tenant_skill_catalog` / `tenant_skills` 为租户强绑定，无平台技能治理写、无技能→部门开放、无技能→智能体显式绑定管理。
3. **前后台页面割裂**：后台 13 页各写一套，未复用前台设置能力与视觉语言。
4. **概览缺少效率口径**：只有规模/用量计数，没有 Token 效率等可解释指标与指标定义。

---

## 2. 新信息架构与菜单（S21）

### 2.1 五组一级菜单

| 一级分组 | 二级页面 | 路由 | 权限点 | 管理端职责 |
| --- | --- | --- | --- | --- |
| **概览** | 概览 | `/admin/overview` | `admin.overview.read` | 规模 KPI + 用量 KPI + **效率指标（Token 效率）** + 部门 TOP5 + 异常 + 指标定义抽屉 |
| **能力中心** | 知识库 | `/admin/knowledge-bases` | `admin.resource.read` | 跨空间按部门盘点知识库、归属与开放部门、关联智能体 |
| | 智能体 | `/admin/agents` | `admin.resource.read` | 平台开放/部门共享/业务自建筛选、知识库与技能绑定 |
| | 技能 | `/admin/skills` | `admin.skill.read` | 技能目录盘点、启停、开放给部门、绑定到智能体、缺失依赖检测 |
| | 模型 | `/admin/models` | `admin.model.read` | 平台模型目录与开放/关闭（沿用模型中心） |
| **平台配置** | 配置与锁定 | `/admin/policies` | `admin.policy.read` | 平台默认配置下发、字段级锁定、目标空间生效预览 |
| **身份与组织** | 用户 | `/admin/users` | `admin.user.read` | 开账号、启停、分配平台角色 |
| | 角色权限 | `/admin/roles` | `admin.rbac.read` | 平台角色/权限点/成员 |
| | 部门与组织 | `/admin/departments` | `admin.feishu.read` | 部门协作组织盘点（成员数、KB/智能体/技能授权数） |
| | 飞书接入 | `/admin/feishu` | `admin.feishu.read` | 飞书通讯录/SSO 配置与同步 |
| | 空间管理 | `/admin/tenants` | `admin.tenant.read` | 空间分类、配额、冻结/恢复、维护者 |
| **审计与治理** | 绑定治理 | `/admin/bindings` | `admin.binding.read` | 知识库↔智能体反查与失效修复 |
| | 渠道治理 | `/admin/channels` | `admin.binding.read` | 跨空间 embed/MCP 暴露面启停 |
| | 审计中心 | `/admin/audit` | `admin.audit.read` | 跨空间审计查询与导出 |
| | 运行与诊断 | `/admin/settings` | `admin.setting.read` | 平台全局设置（`system-global`）等运行环境配置 |

### 2.2 旧 → 新映射

| 旧菜单（分组） | 新位置 | 处置 |
| --- | --- | --- |
| 总览（platform） | 概览 | 保留 + 扩充效率指标与指标口径 |
| 知识库治理（governance） | 能力中心 / 知识库 | 保留，升为能力中心 |
| 智能体治理（governance） | 能力中心 / 智能体 | 保留，升为能力中心 |
| 模型中心（governance） | 能力中心 / 模型 | 保留，归入能力中心 |
| —— | 能力中心 / 技能 | **新增**（技能治理页） |
| —— | 平台配置 / 配置与锁定 | **新增**（平台默认配置下发 + 锁定） |
| 用户、角色、飞书（identity） | 身份与组织 / 同左 | 保留并归组 |
| 租户治理（governance） | 身份与组织 / 空间管理 | 保留，归入身份与组织 |
| —— | 身份与组织 / 部门与组织 | **新增**（部门协作组织盘点页） |
| 绑定治理、渠道治理、审计中心（governance） | 审计与治理 / 同左 | 保留降级 |
| 平台设置（system） | 审计与治理 / 运行与诊断 | 保留降级；不再单设「系统管理」 |

**为何不设「系统管理」**：开账号/角色/组织/SSO 归「身份与组织」；平台级功能配置归「平台配置」；只剩平台全局设置、队列与版本诊断等零星运维项，归「审计与治理 > 运行与诊断」即可，避免出现只有 2~3 个页面的一级分组；运维能力变多后再独立成组。

**命名说明**：原「资源与开放」更名为「**能力中心**」——同时覆盖知识库、智能体、技能、模型四类 AI 能力资产，与「平台配置」语义不冲突；备选名「AI 能力」「能力中枢」。

### 2.3 视觉与布局

- 沿用 `AdminLayout` 左侧分组手风琴导航 + 顶栏（标题、角色标签、账号、刷新）+ 内容容器；沿用 `theme.css` 品牌绿 `#07c05f` 与 TDesign 组件。
- 页面统一「页头（标题/副标题/操作）→ KPI 行 → 筛选/搜索工具条 → 实体卡片网格（与前台 `KnowledgeBaseList.vue`/`AgentList.vue`/`SkillSettings.vue` 对齐：首字母/图标徽标 + 标题/版本/分类标签 + 两行描述 + 部门/状态标签 + 底部统计 + 悬浮更多菜单）→ 抽屉/对话框」结构；能力资产页不再使用表格。
- 卡片网格与通用卡片样式统一收敛在 `admin.css`（`.admin-card-grid`、`.admin-entity-card*`、`.admin-menu-list`、`.admin-empty-state`），各页仅保留自身差异样式。
- 锁定语义：锁型徽标 + 浅灰底 + 来源提示（平台下发 / 部门下发 / 锁定字段列表）。

---

## 3. 管理视角与组件复用（S21）

- 后台沿用独立壳层 `/admin`，页面在视觉与信息组织上对齐前台设置（同 TDesign 组件、同 CSS 变量）；新增页面以“管理端视角”为第一职责：先盘点、再开放/锁定、最后才编辑。
- 复用边界：
  - 直接复用前台组件：`views/system/SystemSettings.vue`（运行与诊断页）。
  - 复用前台信息架构与字段定义：`views/settings/Settings.vue` 的分组与 section 语义（记忆与助手、沙箱与密钥、IM 与嵌入、API 与 MCP、数据与扩展）映射为平台配置策略的 `config_key`。
- 安全边界：后台只调用 `/api/v1/admin/*`（权限点守卫）与 `/api/v1/system/admin/*`（超管），**不把前台租户接口交给后台代调**；所有写操作记入平台审计（reason 必填或记录操作者）。
- 只读/可写矩阵：`admin.*.read` 只能看列表与详情；`admin.policy.write`、`admin.skill.write`、`admin.model.write`、`admin.tenant.write` 等才展示写操作按钮；后端每条路由独立校验权限点，前端隐藏只是体验优化。

---

## 4. 能力中心（S21）

### 4.1 知识库
- 按空间归属（`tenants.category`）与部门授权（`kb_shares` → `organizations.department_id`）盘点；行内显示开放部门标签与关联智能体数；详情抽屉展示反向绑定（`GetKBBindings`）与 30 天趋势。
- 部门开放沿用 `GrantKBToDepartment`（写入 `kb_shares`，有效权限仍为 `min(share.permission, tenant_org_role, tenant_role_cap)`）。

### 4.2 智能体
- 三类来源筛选：平台开放（内置/平台空间）/ 部门共享（`agent_shares`）/ 业务自建；详情展示 KB 范围、技能范围、模型与共享。
- 新增**知识库绑定管理**：按 `(tenant_id, agent_id)` 修改 `custom_agents.config` 的 `kb_selection_mode` / `knowledge_bases`，并记录审计。

### 4.3 技能（新增）
- 盘点 `tenant_skill_catalog`（技能定义）与 `tenant_skills`（沙箱安装投影）：按空间/部门/关键词筛选，展示：技能名、版本、所属空间与分类、安装状态、启用状态、使用它的智能体数、缺失引用数。
- 治理写：
  - 启停安装记录（`tenant_skills.enabled`）；
  - 技能开放给部门：新表 `skill_shares`（`tenant_id, skill_name, organization_id, permission`），沿用部门组织口径；
  - 技能绑定到智能体：修改 `custom_agents.config.selected_skills`（`skills_selection_mode` 置为 `selected`），绑定前校验技能存在（目录或安装记录）。
- 缺失依赖检测：智能体 `selected_skills` 在同一空间内找不到对应技能 → 标记 `missing`，可一键解绑。

### 4.4 模型
- 沿用模型中心：平台内置模型开放/关闭（`models.platform_enabled`）、平台模型接入与编辑；归入能力中心。

---

## 5. 平台默认配置下发与锁定（S21）

### 5.1 可下发配置键

| config_key | 对应前台能力 | 说明 |
| --- | --- | --- |
| `memory` | 长期记忆（`tenants.memory_config`） | 开关、萃取策略等字段 |
| `assistant` | 助手（`tenants.assistant_config`） | 显示名、最高权限等级 |
| `defaults` | 空间默认模型（`tenants.default_settings`） | 各用途默认模型槽位 |
| `sandbox` | 沙箱配置 | 默认沙箱策略 |
| `im` | IM 集成 | 渠道默认策略 |
| `embed` | 网页嵌入 | 嵌入能力默认策略 |
| `api` | API 管理 | API 能力默认策略 |
| `model` | 模型 | 可用模型范围 |
| `skill` | 技能 | 可用技能范围 |

### 5.2 数据模型

新表 `platform_config_policies`（PG `migrations/versioned/000148_admin_management.up.sql` / SQLite `migrations/sqlite/000062_admin_management.up.sql`）：

- `id` 主键；`config_key`；`scope_type`（`platform` / `department` / `tenant`）；`scope_id`（platform 为空串，department 为部门 ID，tenant 为空间 ID）；
- `value` JSONB/TEXT：下发默认值；`locked_fields` JSONB/TEXT：锁定字段数组（空数组 = 仅下发默认、业务可覆盖；`["*"]` = 整块锁定）；
- `enabled`、`updated_by`、`created_at`、`updated_at`；唯一键 `(config_key, scope_type, scope_id)`。

### 5.3 生效优先级与冲突规则

1. 合并顺序（低 → 高）：`platform` → 匹配当前空间所属部门的 `department` 策略（`organization_tenant_members` → `organizations.department_id`）→ 本空间 `tenant` 策略。
2. 被锁定的字段取**最高优先级来源**的值且不可被业务修改；未锁定字段以业务侧配置为准。
3. 锁定来源随生效结果返回（`sources`），供后台与业务侧提示。

### 5.4 业务不可改的强制

- 读侧：`GET /api/v1/tenant/config-locks` 返回当前空间的锁定键与字段清单，前台设置页据此置灰/提示。
- 写侧：`/api/v1/tenants/kv/:key` 的 PUT 走配置锁中间件——按策略解析锁定字段，与请求体对比，修改锁定字段直接返回 409（`config 受平台策略锁定`），锁定字段在服务端强制不可改。

---

## 6. 概览效率指标与口径（S21）

新增 `GET /api/v1/admin/overview/efficiency?days=30`，数据来源为既有 `resource_usage_daily`（`resource_kind='model'`）与 `sessions`，不新增采集：

| 指标 | 公式 | 数据来源 | 刷新 |
| --- | --- | --- | --- |
| 会话数 | Σ`session_count` | `resource_usage_daily(model)` | T+1 |
| 模型回复数 | Σ`message_count` | `resource_usage_daily(model)` | T+1 |
| Token 消耗 | Σ`token_count` | `resource_usage_daily(model)` | T+1 |
| 每会话平均 Token | Token / 会话数 | 同上 | T+1 |
| 每千 Token 有效回复 | 回复数 × 1000 / Token | 同上 | T+1 |
| 回复/会话比 | 回复数 / 会话数 | 同上 | T+1 |
| 部门横比 | 按部门聚合会话/回复/Token | 用量表 → 成员 → 部门组织 | T+1 |
| 30 天趋势 | 按日序列 | 用量表 | T+1 |

算不出的指标（如缓存命中率、首 Token 延迟）在文档与 UI 中标注「需新增采集」，本版不展示。

---

## 7. 权限点、接口与路由（S21）

### 7.1 权限点（补齐 + 新增）

- 补齐 Go 常量：`admin.resource.write`、`admin.tenant.write`、`admin.model.write`、`admin.setting.read/write`、`admin.binding.write`；
- 新增：`admin.policy.read`、`admin.policy.write`、`admin.skill.read`、`admin.skill.write`（迁移 `000148` 种子写入，并授予 `platform_super_admin`；`platform_operator` 获得 `admin.policy.read` / `admin.skill.read/write`；`platform_auditor` 获得 `admin.policy.read` / `admin.skill.read`）。

### 7.2 接口（`/api/v1/admin`，权限点守卫）

- `GET /overview/efficiency`（`admin.overview.read`）
- `GET /policies`、`PUT /policies`、`DELETE /policies/:id`（`admin.policy.read` / `admin.policy.write`）
- `GET /tenants/:id/effective-config`（`admin.policy.read`）
- `GET /skills`、`POST /skills/.../dept-share`、`POST /skills/.../toggle`、`POST /skills/bind-agent`、`POST /skills/revoke-share`（`admin.skill.read` / `admin.skill.write`）
- `POST /agents/kb-binding`（`admin.resource.write`，绑定/解绑知识库到智能体）
- `GET /departments`（`admin.feishu.read` 的部门组织盘点别名，复用 dept-orgs）

### 7.3 租户侧

- `GET /api/v1/tenant/config-locks`：返回当前空间锁定的配置键与字段。

### 7.4 收敛与兼容

- 既有 `/system/admin/*` 治理写路由保留双轨兼容；新增治理写统一挂 `/api/v1/admin` 权限点；后续再迁移存量写接口。需要超管上下文旁路的 shared 写入（KB/智能体 dept-share）继续保留在 `/system/admin`，前端 admin API 保持封装不变。

---

## 8. 数据模型变更评估

| 变更 | PG | SQLite | 说明 |
| --- | --- | --- | --- |
| `platform_config_policies` 新表 | `000148` up/down | `000062` up/down | 幂等 `IF NOT EXISTS`；唯一索引 |
| `skill_shares` 新表 | `000148` up/down | `000062` up/down | 技能 → 部门组织授权；软删 |
| 权限点种子 | `000148` | `000062` | `ON CONFLICT DO NOTHING` 幂等 |

不改 `knowledge_bases` / `custom_agents` 结构：知识库与智能体仍归属空间；后台开放走既有 dept-share 链；技能→智能体绑定复用 `custom_agents.config` JSON，不改表结构。

---

## 9. 分期路线、验收与风险

- **一期（本次已实现）**：五组菜单重构、能力中心（知识库/智能体/技能/模型）、平台配置下发与锁定（读侧提示 + 写侧强制）、概览效率指标与口径、身份与组织（含部门页）、审计与治理降级。
- **二期**：把平台配置下发扩展到前台设置页的逐项锁定 UI（记忆/助手/默认模型等页面逐字段置灰）；技能目录平台模板化（平台创建技能 → 租户一键安装）。
- **三期**：存量治理写从 `/system/admin` 全部收敛到 `/api/v1/admin`；实时指标与延迟类指标采集（首 Token 延迟、缓存命中率）。

验收标准：
- `go build ./cmd/server`、`go test ./internal/...`（相关包）通过；`npm run type-check`、`npm run build`、`npm run check-i18n` 通过。
- 后台五组菜单按权限点显隐；无权限用户访问被兜底。
- 平台下发 `memory.enabled=true` 并锁定后，业务侧调用 `PUT /api/v1/tenants/kv/memory-config` 修改 `enabled` 返回 409；未锁定字段可正常修改。
- 技能可启停并在智能体上绑定/解绑；缺失依赖可识别。

风险：
- 跨租户盘点需避免 N+1：列表补全统一走批量查询（沿用现有 `enrich*` 模式）。
- 配置锁中间件需兼容 JSON 字段名（snake_case）与空数组语义；无法解析的请求体不拦截，交由下游校验。
- 部门口径依赖飞书同步的部门组织；无部门组织时部门维度为空，不影响主流程。

待确认清单：
- 前台设置页逐字段锁定 UI 是否下期做（本版仅接口 + 后台管理页）。
- 技能平台模板是否下期做。
- 是否需要把配额/用量收敛到概览二级页。

---

## 10. 本次实施清单（S21）

| 层次 | 文件 |
| --- | --- |
| 迁移（PG） | `migrations/versioned/000148_admin_management.up.sql` / `.down.sql` |
| 迁移（SQLite） | `migrations/sqlite/000062_admin_management.up.sql` / `.down.sql` |
| 类型 | `internal/types/platform_policy.go` |
| 服务 | `internal/application/service/config_policy.go`、`admin_management.go`、`config_policy_test.go` |
| 中间件 | `internal/middleware/config_policy.go`（`/tenants/kv/:key` 配置锁校验） |
| 接口 | `internal/handler/admin_management.go` |
| 路由/权限 | `internal/router/routes_platform_admin.go`（补齐常量 + 新路由）、`routes_auth_tenant.go`、`router.go` |
| 容器 | `internal/container/container.go`（注册 `NewConfigPolicyChecker`） |
| 前端 API | `frontend/src/api/admin/index.ts` |
| 前端壳层/路由 | `frontend/src/views/admin/AdminLayout.vue`、`frontend/src/router/index.ts` |
| 前端页面 | `AdminOverview.vue`（效率指标 + 指标定义）、`AdminSkills.vue`、`AdminPolicies.vue`、`AdminDepartments.vue` |
| 文案 | `frontend/src/i18n/locales/*/admin.ts`（6 语言同步） |
| 文档 | `docs/swagger.json`、`docs/swagger.yaml`（重新生成） |

验证：前端 `npm run type-check`、`npm run build-only`、`npm run check-i18n` 通过；后端 `go build`（改动包）、`go vet` 通过（完整链接因本机 mingw 缺少 `librstrtmgr` / `__stack_chk_fail` 环境依赖未执行，非代码问题）。
