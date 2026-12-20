# 前后台全局功能规划与技术方案（平台 / 空间 / 个人三层治理）

> 承接：`plans/admin-console.md`（S1–S8）、`plans/admin-console-phase2.md`（S9–S14）、`plans/admin-console-phase3.md`（S15–S20）、`plans/admin-console-redesign.md`（S21 已实现）。本文从 **S22** 起编号。
> 状态：规划与设计稿（仅文档，未改代码）。实施前以本文第 8 章「待确认假设清单」逐项确认为准。
> 术语（沿用项目基线）：**空间 / Workspace = 租户（`tenants`）**；**平台 = 平台管理员 / 技术部（`/admin`、`admin.*` 权限点）**；**平台开放** = 平台统一维护并下发给空间可见/可用的能力；**平台配置策略** = `platform_config_policies` 的平台/部门/空间三级下发与字段锁定；**dept-share** = 面向部门组织的共享授权。
> 定位：本文同时服务两类读者——前半部分是**企业管理者可读的管理蓝图**（功能全景、治理边界、操作路径、闭环流程），第 6 章起是**执行者可落地的技术方案**（数据模型、接口、权限点、页面、分期）。

---

## 0. 管理者摘要（一页看懂）

**结论先行：不是「把功能全开放出去，每个人各用各的」，而是「技术部统一管底座与能力供给，空间管理员在平台开放与锁定的边界内自治，个人只保留偏好与私有凭据」。**

| 层 | 谁在管 | 管什么 | 不管什么 |
| --- | --- | --- | --- |
| 平台层（技术部 / 平台管理员） | `/admin` 平台 RBAC | 基础设施与运行时（向量库、存储、解析引擎、沙箱运行时）、模型目录与凭据、平台技能目录、能力开放范围与默认值下发、字段锁定、配额与状态、身份与组织、全局审计、**检索质量治理与评估** | 不替空间写业务内容（知识库文档、智能体提示词） |
| 空间层（Workspace，空间 Owner/Admin） | 空间设置（`/platform` 设置弹窗） | 知识库、文档、智能体、空间成员、空间默认模型槽位、检索与记忆等运行策略（受锁）、**接入自定义模型 / 自定义技能**、发布渠道（IM/嵌入/API/MCP，受开关与配额） | 不能改平台开放能力的定义与凭据；不能改被锁定字段；不能使用平台已关闭的能力 |
| 个人层（普通成员） | 账户设置 | 个人偏好（通用、助手偏好）、我的记忆、个人环境变量/沙箱密钥、个人凭据 | 不能看/改空间级与平台级配置；个人凭据空间管理员不可见明文 |

**四项核心设计：**

1. **能力归属与开放等级（第 2 章）**：每个功能都归入唯一的归属层级与开放等级——`L0 平台统一（空间不可见）`、`L1 平台开放只读（空间可见不可编辑）`、`L2 平台默认/下发 + 空间可覆盖（字段可锁）`、`L3 仅个人`；知识库/智能体/会话/空间成员等属于 `W 空间自有资产`（平台不配置、只盘点治理）。**模型、技能**属于「L1 开放只读 + 允许空间接入自定义（受开关控制）」，正好回答「平台开放的不能编辑、但能接自己的」。
2. **前台按三层重构（第 3 章）**：设置导航分为「个人 / 空间 / 平台能力（只读）/ 平台服务状态」；模型、技能列表内分「平台开放（只读、带来源锁标）」与「空间自定义（可增删改）」两组，底部提供「添加自定义」；基础设施类（向量库、存储、解析引擎、Ollama 服务、WeKnora Cloud 接入）从空间可编辑收归平台统一配置，空间中不再出现编辑入口。推荐**方案 A（设置内只读分组）**，并为方案 B（独立能力目录）预留数据模型。
3. **后台管理视角（第 4 章）**：把现有「空间管理（仅列表）」升级为「**空间列表 + 空间详情**」。列表一行看清每个 Workspace 的分类/状态/配额/成员数/产物计数/质量与用量摘要/风险标记；详情分 Tab 汇总该空间全部产物（知识库、文档、智能体、技能、模型、会话、产物件、成员、用量、质量、策略生效、审计）。所有计数用一次 GROUP BY 批量聚合，避免逐空间 COUNT 造成 N+1（计划中「无 N+1」「无循环查库」的硬约束）。
4. **知识库检索质量治理与自进化闭环（第 5 章）**：以「**采集 → 诊断 → 处置 → 验证**」四段闭环落地。采集检索明细、回答引用、用户反馈、Token/耗时（现状这些只在 Langfuse/日志或内存里，需落库）；诊断区分 **知识缺口**（知识库没有）与 **检索失败**（知识库有但没检索出来），并识别「同一问题反复追问仍未解决」「答了但无引用」「点踩」「模型兜底话术」等低质信号；处置形成质量问题工单（补录/重切文档、调分块与检索阈值、换模型、修知识库），评估数据集与批量评估结果**落库**并支持版本回归对比，策略调整经评估验证后下发/锁定，形成自进化闭环；同时以「有效回答率、问题解决率、每有效回答 Token」等口径衡量 **Token 质量效率**。

**分期总览（S22–S27，详见第 7 章）：**

| 期 | 主题 | 结果 |
| --- | --- | --- |
| S22 | 能力归属与开放锁定底座 | 矩阵落为配置键与策略；模型/技能开放范围与自定义开关；配置锁扩展与来源返回 |
| S23 | 前台三层重构与只读呈现 | 设置导航重构；模型/技能平台开放只读分组 + 自定义接入；逐字段锁定置灰 |
| S24 | 后台 Workspace 列表与详情产物全景 | 空间列表增强 + 空间详情聚合（分 Tab）+ 风险摘要 |
| S25 | 检索质量采集与质量报表 | 检索明细、反馈、引用标记落库；质量指标与报表、失败样本 |
| S26 | 评估落库与版本回归 | 数据集、评估任务/结果持久化、批量评估、对比与回归 |
| S27 | 质量问题工单与策略验证闭环 | 工单流转、处置动作、评估验证、策略下发/锁定与回滚、自进化 |

---

## 1. 现状盘点与差距（对照已核实锚点）

盘点方法：以当前工作区代码为准，逐项给出「已有 / 部分已有 / 缺失」与证据。路径均相对仓库根；行号取自当前工作区。

### 1.1 前台设置现状

前台所有管理功能集中在设置弹窗 `frontend/src/views/settings/Settings.vue`（`navGroups` 见 `:411-461`），按角色过滤（`canSeeSection` 见 `:347-362`，最小角色表 `frontend/src/config/settingsAccess.ts:10-39`）。

| 分组 | 页面（section key） | 归类 | 后端接口组（已核实） | 现状问题 |
| --- | --- | --- | --- | --- |
| 个人（account） | `general`、`userprofile`、`assistant`、`mymemory`、`envvars`、`credentialvault` | 个人 / 混合 | 通用偏好；`api/auth`；`/api/v1/tenants/kv/assistant-config`；`/api/v1/memory/*`；`api/env-vars`；`api/credentialVault` | 个人与「助手空间配置」混在同一页面（`assistant` 内含空间名称与权限上限，见 `settingsAccess.ts:35-36` 注释） |
| 空间（workspace） | `tenant`、`members`、`defaults`、`chathistory`、`memory` | 空间 | `api/tenant`、`api/tenant/members`；`kv/default-settings`；`kv/chat-history-config`；`kv/memory-config` | 空间配置项未标注哪些受平台锁定 |
| 模型与运行时（models_runtime） | `models`、`ollama`、`weknoracloud` | 空间 + 实例级混放 | `/api/v1/models*`；`/api/v1/initialization/ollama/*`；`api/model` | 平台开放模型与空间自定义模型在列表里未区分「平台开放/自定义」；Ollama 服务、WeKnora Cloud 接入属于实例/平台级，却放在空间设置里可编辑 |
| 发布集成（integrations） | `integration-<tab>`（IM / 网页嵌入 / API / MCP Server） | 空间发布渠道 | `api/` 集成模块 | 渠道暴露面由平台治理（`/admin/channels`），但前台缺少「平台是否允许/配额」提示 |
| 数据与扩展（data_extensions） | `vectorstore`、`parser`、`storage`、`sandbox`、`websearch` | 混合：基础设施 + 空间策略 | `api/vector-store`；`kv/parser-engine-config`；`api/storage-backend` + `kv/storage-engine-config`；sandbox 系列；`kv/web-search-config` + `api/web-search-provider` | 向量库、存储、解析引擎是**基础设施选型**，让每个空间自行选择与「技术部统一管理」诉求冲突；且空间 Admin 可改（`settingsAccess.ts:16-20`） |
| 系统管理（system_administration） | `system-global`、`model-catalog`、`runtime-queues`、`platform-api-keys`、`system-audit-log` | 仅超管（系统级） | `/api/v1/system/admin/*` 等 | 超管能力残留在前台设置弹窗，与 `/admin` 后台入口重复，存在两套入口 |
| 平台（platform） | `system` | 只读版本信息 | `api/system` | 只读，可保留 |

补充：`skills`、`mcp`、`browserconnection` 存在于角色表但不在 `navItems` 主列表（入口从工具箱/集成走）；`RetrievalSettings.vue`（`kv/retrieval-config`）存在但不在主列表。这些入口归属需要在重构时一并收敛。

### 1.2 后台（`/admin`）现状

| 模块 | 现有页面（`frontend/src/views/admin/`） | 接口（`internal/router/routes_platform_admin.go` 与 `routes_admin_console.go`） | 结论 |
| --- | --- | --- | --- |
| 壳层与权限 | `AdminLayout.vue`（`navItems[].permission` 在 `:138-158`）；`router/index.ts:234-321` | `GET /api/v1/admin/access`（`routes_platform_admin.go:69`） | 已有；子路由 meta 不带权限点，深链鉴权只靠后端 403 |
| 概览 | `AdminOverview.vue`（KPI + 趋势 + 部门横比，`:108-151`） | `GET /admin/overview`、`/stats/usage`、`/overview/efficiency`（`admin_management.go:38-49` → `service/admin_management.go:273` `GetOverviewEfficiency`） | 已有规模/用量/效率；**无质量类 KPI**（命中率、无引用率、未解决追问率） |
| 能力中心 | `AdminKnowledgeBases.vue`、`AdminAgents.vue`、`AdminSkills.vue`、`AdminModels.vue` | `/admin/knowledge-bases`、`/admin/agents`、`/admin/skills`（toggle/dept-share/agent-binding）、`/admin/models`（open 开关 `:108-111`）、`/admin/resources/*`、`/admin/bindings/*` | 已有；模型开放（`models.platform_enabled`）与部门共享已有；**缺平台技能目录实体**（`tenant_skill_catalog` 无 platform/scope 字段） |
| 平台配置 | `AdminPolicies.vue` | `GET/PUT /admin/policies`、`DELETE /admin/policies/:id`、`GET /admin/tenants/:id/effective-config|config-locks` | 后端已有；可锁块实际只有 3 个（`config_policy.go:64-74`：`memory-config / assistant-config / default-settings`），与 `AdminConfigKeys` 声明的 9 个（`types/platform_policy.go:20-22`）不一致；前台无置灰 UI |
| 身份与组织 | `AdminUsers.vue`、`AdminRoles.vue`、`AdminDepartments.vue`、`AdminFeishu.vue`、`AdminTenants.vue` | `/admin/users|roles|feishu|dept-orgs|tenants`；`/system/admin/tenants/:id/{suspend,resume,quota,category,maintainers}`（`routes_admin_console.go:41-47`） | 已有；**`AdminTenants.vue` 只有列表**（`AdminTenantUsage` 含 `kb_count/knowledge_count/agent_count/skill_count/storage_*`，`service/admin_stats.go:39-50`），**无单空间详情接口与页面** |
| 审计与治理 | `AdminBindings.vue`、`AdminChannels.vue`、`AdminAudit.vue`、`AdminSettings.vue` | `/admin/audit-log`、`/audit-log/export`、`/bindings/*`；`/system/admin/channels/*`、`/shares/*`、`/bindings/agents/:id/repair` | 已有；治理写仍部分走 `/system/admin`（双轨） |

权限点：`PermAdmin*` 共 22 个常量（`routes_platform_admin.go:12-35`）；`admin.resource.write`、`admin.binding.write`、`admin.tenant.write`、`admin.setting.write` 已定义常量但 `/admin` 路由组内尚未挂载写路由（双轨遗留，`:133-135`）。

### 1.3 治理底座现状（逐项判定）

| 底座 | 结论 | 证据 | 差距 |
| --- | --- | --- | --- |
| 配置策略与锁定 | **后端已有，前台 UI 缺失** | `platform_config_policies`（`migrations/versioned/000148_admin_management.up.sql:3-21`，SQLite `000062:3-18`）；`service/config_policy.go`（`resolveTenantPolicy:135`、`ConfigPolicyChecker:231`、`LockedConfigFieldsForUpdate:242`）；中间件 `middleware/config_policy.go:25-58` 命中返回 409；`GET /api/v1/tenant/config-locks`（`routes_platform_admin.go:141`，`handler/admin_management.go:191-206`） | ① 可锁块仅 3/9；② `TenantConfigLocks` 只有 `locks/values`，无锁定来源（平台/部门/空间）与策略说明；③ 前台零调用 `config-locks`，无置灰实现 |
| 模型开放 | **部分已有** | `models.platform_enabled`（`migrations/versioned/000146_model_center.up.sql:5-7`，`types/model.go:247`；注释：关闭后从空间选择器消失但已引用继续服务）；仓库过滤 `repository/model.go:30-32, 46-48`（`tenant_id = ? OR (is_builtin = true AND platform_enabled = true)`）；开放开关 `PUT /admin/models/:id/open` → `service/admin_models.go:157-172`；空间可新增自定义模型 `POST /api/v1/models`（`routes_infra.go:30`，`service/model.go:101`），内置模型仅超管可改/删（`service/model.go:343-357, 403-411`） | ① `dto.ModelResponse`（`handler/dto/model.go:179-196`）只暴露 `tenant_id/is_builtin`，不暴露 `platform_enabled`/来源，前端无法区分「平台开放」与「自定义」；② `ModelSettings.vue` 只有 `is_builtin` 锁标（`:8-21, 107-108, 589, 598, 614`），无「平台开放/平台未开放」分组与说明；③ 缺「空间是否允许自定义模型」的平台开关 |
| 技能开放 | **部分已有** | 工作区技能定义 `tenant_skill_catalog`（`migrations/versioned/000090_skill_catalog.up.sql:5-23`，无 platform/scope 字段）；安装实例 `tenant_skills`（`000086`、`000089`、`000104`）；部门授权 `skill_shares`（`000148:23-40`，SQLite `000062:20-35`）；后台 `GET /admin/skills`、`POST /admin/skills/toggle|dept-share|agent-binding`（`admin_management.go:234-362`）；前台 `GET /api/v1/skills`、`/skills/catalog*`（`routes_agent.go:85-97`，`SkillSettings.vue:402-411, 453-476`） | ① **无平台级技能目录**（平台无法上架技能供空间一键安装）；② 前台技能列表不区分平台开放/空间自建；③ 缺「空间是否允许自建技能」的平台开关；④ 缺缺失依赖检测与「平台下架后已安装技能」的处理策略 |
| 模型/技能空间侧自定义 | **已有基础，缺治理开关** | 模型 `POST /api/v1/models`（Admin+）；技能 `POST /api/v1/skills/catalog`（`routes_agent.go:85-97`） | 平台无法按空间/部门关闭「自定义接入」；没有把自定义模型/技能挂到平台统一盘点里的「来源」标注 |
| 空间列表与产物 | **部分已有** | `GET /admin/tenants` → `ListTenantUsage`（`service/admin_stats.go:222-270`，`AdminTenantUsage` 含 5 类计数 `:39-50`）；`GET /admin/knowledge-bases|agents|skills?tenant_id=`；`GET /admin/tenants/:id/effective-config|config-locks` | 无 `GET /admin/tenants/:id` 单空间详情/产物聚合接口；无空间详情页；列表缺成员数、会话数、质量摘要、风险标记 |
| 检索链路可观测 | **部分已有（数据在内存/Langfuse/日志，不在库）** | 管线内存 `PipelineState`（`types/chat_manage.go:200-242`：`RewriteQuery/Intent/SearchResult/RerankResult/RerankDiagnostics/Truncation`）；检索 span 输出 `tracing/langfuse/retrieval_obs.go:25-63, 141-170`（`chunk_id/score/vector_score/match_type`）；重排 span `chat_pipeline/rerank.go:102-116, 196-237`；阶段耗时 `service/session_knowledge_qa.go:699-763` 只写日志；落库的只有 `messages.knowledge_references`（`types/message.go:485`）与 `messages.usage`（`types/message.go:526`） | ① 无检索命中明细表（chunk、分数、rerank 前后、topK、耗时）；② 无「是否引用/引用数」字段（仅有请求级开关 `CitationEnabled`，`chat_manage.go:58`）；③ 无检索耗时落库（仅有 `agent_duration_ms`）；④ 无法在数据库里回答「知识库有没有、检索有没有命中」 |
| 用户反馈 | **缺失** | 全仓无 feedback/thumbs/rating 表、接口、前端；回答气泡仅复制按钮（`frontend/src/views/chat/components/botmsg.vue:85-87, 474`）；最接近的埋点是建议问题 `message_suggestion_events`（`migrations/versioned/000067_question_suggestions.up.sql:52-61`） | 无点赞/点踩/原因/备注，无法区分「知识问题」与「回答质量问题」 |
| 离线评估 | **部分已有（极简）** | `service/evaluation.go:59-100` 内存 map 存储；指标 `types/evaluation.go:55-80`（Retrieval: Precision/Recall/NDCG3/NDCG10/MRR/MAP；Generation: BLEU/ROUGE）；数据集 `service/dataset.go:54-75` 固定读 `./dataset/samples/*.parquet`，无表；路由 `routes_infra.go:95-101`（`POST/GET /api/v1/evaluation`，Admin+）；**无前端页面、无版本对比、重启即丢** | 需持久化（数据集、任务、结果）、支持同一评估集跨参数/模型版本回归对比、后台页面 |
| 用量与效率 | **已有（T+1）** | `resource_usage_daily`（`migrations/versioned/000147_resource_usage_daily.up.sql:4-14`：`stat_date/resource_kind/resource_id/tenant_id/session_count/message_count/reference_count/token_count`）；`service/admin_usage.go:52-215` `AggregateUsage`（幂等 delete-insert）、`:218-235` 回填 30 天；`GetOverviewEfficiency`（`service/admin_management.go:273-285`，口径声明 T+1） | 只有「量」与「Token 平均」，**缺与质量结合的效率口径**（有效回答率、问题解决率、每有效回答 Token）；缺实时/延迟类指标（首 Token 延迟需新增采集） |
| 迁移与语言约定 | 已有 | PG 最大 `000148_admin_management`、SQLite 最大 `000062_admin_management`；i18n 6 语言（`zh-CN/zh-TW/en-US/ja-JP/ko-KR/ru-RU`）；后台页面 17 个 | 新表需双库成对迁移（PG `000149+` / SQLite `000063+` 草案占位）；新文案需 6 语言同步 |

### 1.4 核心差距清单（按治理优先级）

| 编号 | 差距 | 影响 | 归属分期 |
| --- | --- | --- | --- |
| G1 | 功能没有统一的「归属层级 + 开放等级」定义，基础设施类（向量库/存储/解析引擎/Ollama 服务）仍由空间自行配置 | 技术部无法统一管控成本、安全与稳定性；空间管理员心智负担大 | S22/S23 |
| G2 | 模型开放只做在后端过滤，前台不区分「平台开放与自定义」，也不展示「平台已关闭」 | 空间管理员误以为能改平台模型，或不知道为何模型消失 | S23 |
| G3 | 无平台技能目录，空间自建/开放不可区分，平台无法上架/下架与限制自建 | 技能无法统一供给与治理；平台上无法「开放技能」 | S22/S23 |
| G4 | 配置策略可锁块 3/9 且前台无置灰、无来源提示 | 「平台下发与锁定」能力只有后端口径，业务侧看不到、改不掉却无提示 | S22/S23 |
| G5 | 后台无空间详情与产物聚合视图 | 管理者看不到「一个 Workspace 里到底有什么、用得好不好」 | S24 |
| G6 | 检索明细、引用标记、用户反馈不落库 | 无法度量与治理检索准确性 | S25 |
| G7 | 评估为内存版、固定样本、无页面、无对比 | 调整策略/模型后无法证明变好还是变坏，不能形成闭环 | S26 |
| G8 | 无质量问题工单与自进化闭环（诊断→处置→验证） | 低质问题只能靠人工零散发现，不能沉淀为改进 | S27 |
| G9 | 质量与 Token 未结合；无法识别「反复追问同一个问题仍解决不了」 | 成本花出去但问题没解决，管理者看不到 | S25/S27 |
| G10 | 双轨入口与权限：系统管理残留前台；4 个 write 权限点未挂 `/admin` 路由；`/admin` 子路由 meta 无权限点 | 入口混乱、鉴权体验与审计口径不统一 | S22（权限与入口收敛） |

---

## 2. 三层治理模型与全功能能力归属

### 2.1 三层治理模型与权限边界

```mermaid
flowchart TB
    P["平台层（技术部 / 平台管理员）<br/>/admin · 平台 RBAC"]
    W["空间层（Workspace / 租户）<br/>空间 Owner / Admin / Contributor / Viewer"]
    U["个人层（成员）<br/>账户设置"]
    P -->|"统一管理：基础设施 / 模型目录与凭据 / 平台技能目录 / 开放范围 / 策略下发与锁定 / 配额状态 / 审计 / 质量治理"| W
    P -->|"只读治理视图：空间列表与详情、产物、质量、用量"| W
    W -->|"开放能力只读使用 + 自定义接入（受开关） + 空间资产与成员自治"| U
    U -->|"个人信息、偏好、私有凭据"| U
```

权限边界三条硬规则（每期验收都要保持）：

1. **定义权在平台**：平台开放能力（模型定义与凭据、平台技能目录、能力开放范围、平台下发策略）只有平台层可写；空间层只读、不能改定义与凭据。
2. **锁定优先**：被平台策略锁定的字段，空间侧不可见编辑入口（置灰 + 锁标 + 来源），服务端强制拦截（409），不存在前端绕过。
3. **数据隔离**：空间自有资产（知识库、文档、智能体、会话、空间凭据）按 `tenant_id` 隔离；跨空间只读聚合走服务直持 `*gorm.DB` 只读事务 + 批量聚合（沿用 `admin_*.go` / `document_progress.go` 先例），不破坏业务 repository 的租户语义；响应不含凭据、连接串。

### 2.2 开放等级定义

> 开放等级只用于「供给型能力」（配置项、目录项、开关、基础设施），**空间自有资产**单独记为 `W`，不参与开放等级判定。

| 等级 | 定义 | 空间可见性 | 空间可改 | 可被锁定/下发 | 典型项 |
| --- | --- | --- | --- | --- | --- |
| `L0` 平台统一（platform_only） | 由平台/技术部统一配置，空间不可管理与编辑；空间中最多只读展示「由平台统一提供」 | 不可见或仅状态只读 | 否 | 不需要（本身即平台配置） | 向量库引擎、存储后端、解析引擎、Ollama 服务地址、WeKnora Cloud 接入凭据、平台 API Key、系统运行时/队列、平台身份（SSO/飞书）、平台 RBAC |
| `L1` 平台开放只读（platform_open_readonly） | 平台维护定义与凭据，按范围开放给空间使用；空间可见、可选择、可引用，**不可编辑/删除/改凭据** | 可见（仅已开放范围） | 否（只读） | 平台可随时开放/关闭范围 | 平台模型（`models.platform_enabled = true`）、平台技能目录项（新增）、平台 MCP 服务目录（可选）、平台数据源连接器模板 |
| `L2` 平台默认 + 空间覆盖（platform_default_workspace_override） | 平台下发默认值与允许范围，空间在自己范围内可改；字段可被锁定（整块 `["*"]` 或逐字段） | 可见 | 是（未锁定字段） | 是 | 空间默认模型槽位（`defaults`）、长期记忆（`memory-config`）、助手空间配置（`assistant-config`）、消息保留（`chat-history-config`）、联网搜索（`web-search-config`）、检索参数（`retrieval-config`）、沙箱配置、发布渠道开关与配额、是否允许空间自定义模型/技能 |
| `L3` 仅个人（personal_only） | 仅个人可见与可改，空间管理员不可见（凭据只回显掩码） | 仅本人可见 | 本人可改（受空间开关约束） | 否 | 通用偏好（`general`）、助手个人偏好、我的记忆（`mymemory`）、个人环境变量/沙箱密钥（`envvars`） |
| `W` 空间自有资产（workspace_owned） | 归属空间，空间可自主增删改；平台不代改配置，只做跨空间盘点、治理（停用/解绑/共享撤销）与审计 | 空间内可见（可共享/部门授权） | 是（空间内按角色） | 否（平台可治理，不代改内容） | 知识库（含文档、分块、标签、Wiki）、智能体（含自建/定制的内置智能体）、会话与消息产物、空间成员与邀请、KB/智能体共享、空间凭据仓、空间自建模型、空间自建技能与安装实例、空间发布渠道（IM/网页嵌入/API/MCP Server） |

**「平台开放 + 自定义接入」的判定规则**（回答用户「开放的不能编辑、但能接自己的」）：

- 平台开放目录项（`L1`）：在空间侧列表中以「平台开放」分组呈现，只读（无编辑/删除/改凭据入口），带来源锁标。
- 空间自定义接入：模型新增、技能新增属于「空间自建资源」（`W`），但**能否自定义由平台策略开关决定**（`L2` 配置键 `model.allow_custom` / `skill.allow_custom`，可默认开启）；平台可对某些空间关闭自定义，或限定允许的接入类型（如仅允许 HTTP 类型模型）。
- 平台关闭/下架：模型 `platform_enabled=false` 后从空间选择器消失，但已有引用继续服务（沿用 `000146` 迁移注释语义）；平台下架技能后，已安装实例按策略处理（待确认：保留已安装但禁止新安装，或强制禁用，见第 8 章）。

### 2.3 全功能能力归属与开放矩阵

> 矩阵每一行同时决定：前台可见性/可编辑性（第 3 章）、后台治理动作与菜单（第 4 章）、配置键与后续实现（第 6 章）。「现锚点」列出的 section 指 `Settings.vue` 的 section key / 页面。

| # | 能力域 | 现锚点（前台 section / 后台菜单 / 表） | 归属 | 开放等级 | 空间可改 | 平台治理动作 | 目标配置键 / 资源 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | 模型目录与平台模型 | `models`（`ModelSettings.vue`）；后台 `AdminModels.vue`；`models.platform_enabled`；`model_catalog_configs` | 平台定义，空间使用 | `L1` | 否（只读） | 模型中心新建/编辑/凭据/开放关闭（`PUT /admin/models/:id/open`）；按空间/部门控制可见范围（扩展） | `models`；`model` 策略块（开放范围、`allow_custom`） |
| 2 | 空间自定义模型 | `models`（添加模型，`POST /api/v1/models`） | 空间 | `W`（受 `L2` 开关约束） | 是（仅自建项） | 盘点自定义模型来源、设置是否允许自定义、审计；不可改其凭据 | `models`（`tenant_id != 0` 且非内置）；`model.allow_custom` |
| 3 | 模型默认槽位 | `defaults`（`kv/default-settings`） | 平台下发 + 空间覆盖 | `L2` | 是（未锁定字段） | 下发默认模型、锁定槽位、校验候选必须在开放范围 ∪ 空间自定义内 | `default-settings`（`defaults` 块） |
| 4 | 平台技能目录 | 无（缺）；后台 `AdminSkills.vue`（只盘点租户技能） | 平台定义，空间安装使用 | `L1` | 否（只读） | 新增平台技能目录：上架/下架/版本/开放范围；下架后已安装实例策略（待确认） | 新表平台技能目录（草案） |
| 5 | 空间自建技能与安装实例 | `skills`（`SkillSettings.vue`）；`tenant_skill_catalog`、`tenant_skills` | 空间 | `W`（受 `L2` 开关约束） | 是 | 盘点、启停（`tenant_skills.enabled`）、dept-share（`skill_shares`）、绑定智能体、缺失依赖检测 | `tenant_skill_catalog`、`tenant_skills`；`skill.allow_custom` |
| 6 | 知识库与文档 | 前台知识库页；`knowledges`、`chunks` | 空间 | `W` | 是 | 跨空间盘点、详情、共享治理（dept-share）、渠道暴露面、只读统计 | `knowledge_bases`（KB 级设置：解析/分块/图谱） |
| 7 | 智能体 | 前台智能体页；`custom_agents`（含内置注册表 `config/builtin_agents.yaml`） | 空间（内置为平台资产、首次定制落库） | `W`（内置属平台提供） | 是 | 跨空间盘点、KB/技能绑定治理、dept-share、失效绑定修复 | `custom_agents` |
| 8 | 长期记忆 | `memory`（空间开关，`kv/memory-config`）；`mymemory`（个人） | 空间开关 + 个人数据 | `L2`（空间）/ `L3`（个人） | 空间开关；个人内容本人 | 下发默认开关与萃取策略、锁定；个人记忆空间管理员不可见 | `memory-config`（`memory` 块）；`memory_*` 表 |
| 9 | 助手（个人偏好 + 空间配置） | `assistant`（`AssistantSettings.vue`，`kv/assistant-config`） | 个人 + 空间 | `L3` / `L2` | 个人偏好本人；空间名称/权限上限空间 Owner/Admin | 下发并锁定空间助手配置 | `assistant-config`（`assistant` 块） |
| 10 | 联网搜索 | `websearch`（`kv/web-search-config`，provider `web_search_providers`） | 平台模板 + 空间配置 | `L2`（provider 白名单与密钥由平台侧约束） | 是（开关/密钥，加密） | 启停与配额、provider 白名单、凭据脱敏审计 | `web-search-config`；`web_search_providers` |
| 11 | 检索参数（阈值/分块/重排） | `RetrievalSettings.vue`（`kv/retrieval-config`）、KB 级设置 | 平台默认 + 空间覆盖 | `L2` | 是（未锁定字段） | 下发默认检索策略（向量/关键词阈值、TopK、rerank 阈值）、按空间锁定、结合质量闭环调整（第 5 章） | `retrieval-config`（新增到可锁块） |
| 12 | MCP 服务（对外调用外部工具） | `mcp`（`McpSettings.vue`）；`mcp_services` | 平台目录 + 空间自建 | `L1`（平台目录，可选）/ `W`（空间自建，受开关） | 空间自建可增删改 | 平台开放 MCP 目录、禁用外部 MCP、凭据审批与审计（`mcp_tool_approvals`） | `mcp_services`；扩展 `mcp` 策略块 |
| 13 | 发布集成：IM / 网页嵌入 / API / MCP Server | 发布集成分组；`im_channels`、`embed_channels`、`tenant_api_keys`、`mcpserver`；后台 `AdminChannels.vue` | 空间（平台开关与治理） | `W`（受 `L2` 渠道开关/配额） | 是 | 渠道治理（启停、暴露面）、API Key 能力白名单、配额、审计 | `im_channels`、`embed_channels`、`tenant_api_keys`；扩展 `im/embed/api/mcp` 策略块 |
| 14 | 凭据保险库（空间凭据） | `credentialvault`（`CredentialVaultSettings.vue`）；`credential_vault_items` | 空间 | `W` | 是（空间 Admin） | 盘点数量/引用范围（脱敏）、不返回明文；审计 | `credential_vault_items`（AES-256-GCM 加密） |
| 15 | 个人环境变量 / 沙箱密钥 | `envvars`（`EnvVarSettings.vue`）；`tenant_user_env_vars` | 个人 | `L3` | 本人 | 空间可设定是否允许个人配置（可选）；平台不查看明文 | `tenant_user_env_vars` |
| 16 | 向量库引擎 | `vectorstore`（`VectorStoreSettings.vue`）；`vector_stores` | 平台（唯一） | `L0` | **否（收归平台）** | 平台统一选择/配置；空间侧只读展示「由平台统一提供」；过渡期由策略锁定关闭空间编辑 | 平台全局配置（`system_settings` / `vector_stores` 平台侧） |
| 17 | 存储后端 | `storage`（`StorageBackendSettings.vue`）；`storage_backends` | 平台（唯一定义与凭据） | `L0` | 否（收归平台） | 平台统一配置存储与命名空间隔离；空间只读；过渡期策略锁定 | `storage_backends`（平台侧） |
| 18 | 解析引擎 | `parser`（`ParserEngineSettings.vue`，`kv/parser-engine-config`）；docreader | 平台（引擎选择） | `L0`（引擎/服务地址）/ `W`（KB 级分块策略） | 引擎不可改；KB 分块策略可配 | 平台统一引擎与解析服务；下行审计 | 平台全局配置；KB 级设置保留 |
| 19 | 沙箱运行时与策略 | `sandbox`（`SandboxSettings.vue`）；`tenant_sandbox_configs` | 平台运行时 + 空间策略 | `L0` 运行时镜像/资源池；`L2` 空间沙箱策略 | 策略字段可改（未锁） | 镜像/资源池/配额由平台管；空间策略下发锁定 | `tenant_sandbox_configs`；`sandbox` 策略块 |
| 20 | Ollama 服务 | `ollama`（`OllamaSettings.vue`，`/api/v1/initialization/ollama/*`） | 实例 / 平台 | `L0`（服务地址与探测） | 否（收归平台）；空间可把 Ollama 作为「自定义模型」接入（若平台允许） | 平台配置 Ollama 端点；开放哪些模型供空间用；空间自定义模型可指向已授权端点 | 平台全局配置；`models`（自定义来源） |
| 21 | WeKnora Cloud 接入 | `weknoracloud`（`WeKnoraCloudSettings.vue`） | 平台 | `L0` | 否（收归平台） | 平台接入凭据（加密、掩码）；控制是否向空间开放 | 平台全局配置 |
| 22 | 空间信息与成员 | `tenant`、`members`（`TenantInfo.vue`、`TenantMembers.vue`） | 空间 | `W`（平台治理状态/配额/分类/维护者） | 空间 Owner/Admin | 分类、配额、冻结/恢复、维护者、平台角色；成员数统计 | `tenants`、`tenant_members`、`tenant_invitations` |
| 23 | 用户与账户 | `general`、`userprofile`；后台 `AdminUsers.vue`、`AdminRoles.vue` | 平台统一身份 | `L0`（身份）/ `L3`（个人信息） | 个人信息本人 | 开账号、启停、平台角色分配 | `users`、`platform_*` |
| 24 | 平台身份与组织（飞书 / SSO / 部门） | 后台 `AdminFeishu.vue`、`AdminDepartments.vue`；`feishu_*`、`organizations`、`user_identities` | 平台 | `L0` | 否（仅后台） | 飞书通讯录/SSO 配置与同步、部门协作组织 | `feishu_*`、`organizations` |
| 25 | 平台 RBAC / 平台 Key / 系统设置 / 队列 / 审计 | 前台 `system-global`、`model-catalog`、`runtime-queues`、`platform-api-keys`、`system-audit-log`（应全部收敛到 `/admin`） | 平台 | `L0` | 否（**从空间设置移除**） | 后台统一维护与审计导出 | `platform_*`、`system_settings`、`audit_logs` |
| 26 | 消息管理 / 保留策略 | `chathistory`（`kv/chat-history-config`） | 平台默认 + 空间覆盖 | `L2` | 是（未锁） | 下发保留天数等并锁定；同时为质量治理提供数据保留边界（待确认） | `chat-history-config` |
| 27 | 质量观测 / 评估 / 工单 / 策略治理 | 无（缺） | 平台 | `L0`（治理视图） | 否（空间可只读看本空间质量，见待确认） | 检索质量报表、坏样本、评估集、评估任务、工单、策略调整与回滚 | 第 6 章新表草案 |
| 28 | 自动化与通知 | `automations`、`notifications`（对应前台/API 既有能力） | 空间 | `W` | 是 | 跨空间盘点与审计（可选纳入列表） | `automations`、`notifications` |

> 说明：现有 `AdminConfigKeys`（`types/platform_policy.go:20-22`）已声明 9 个块：`memory, assistant, defaults, sandbox, im, embed, api, model, skill`；矩阵在此基础上新增 `retrieval`、`chathistory`、`websearch` 块（草案），并把 `model/skill` 块从「范围声明」升级为可执行策略（开放范围 + 自定义开关）。`kvKeyConfigKey`（`service/config_policy.go:64-74`）需同步从 3 个块扩展到全部可锁块。

### 2.4 空间可接入的自定义能力清单

| 自定义类型 | 是否允许由平台控制 | 空间侧入口 | 落库/加密 | 备注 |
| --- | --- | --- | --- | --- |
| 自定义模型（OpenAI 兼容 / Ollama 端点 / 其他已支持厂商） | 是（`model.allow_custom`，可限定类型与端点白名单） | 模型管理 →「添加自定义模型」 | `models`，API Key 走凭据加密、回显掩码 | 与平台模型同列表但分「平台开放 / 空间自定义」；只读平台模型不可改其凭据 |
| 自定义技能（上传/新建技能包） | 是（`skill.allow_custom`） | 技能 →「新建/上传技能」 | `tenant_skill_catalog` + 沙箱安装 `tenant_skills` | 安装需 Admin+（`settingsAccess.ts:21-23` 注释：安装会向沙箱镜像写入 root shell） |
| 自定义 MCP 服务（stdio/SSE/Streamable HTTP） | 是（`mcp.allow_custom` + 域名白名单/审批） | MCP 设置 | `mcp_services`，令牌加密 | 工具审批 `mcp_tool_approvals` 保留 |
| 自定义凭据（空间凭据保险库） | 否（空间自治，但受权限与审计约束） | 凭据保险库 | `credential_vault_items`（AES-256-GCM） | 平台仅见数量/引用范围，不可见明文 |
| 个人环境变量/密钥 | 空间可选控制（是否允许个人配置） | 沙箱密钥 / 我的环境变量 | `tenant_user_env_vars` | 个人级，管理员不可见明文 |
| 发布渠道（IM / 网页嵌入 / API / MCP Server） | 是（渠道开关 + 配额，`im/embed/api/mcp` 策略块） | 发布集成 | `im_channels`、`embed_channels`、`tenant_api_keys` | 平台渠道治理/暴露面审计保留 |
| 知识库级扩展（分块、解析策略、图谱、共享） | 空间自治（平台可默认/锁定检索参数） | 知识库设置（页面内） | `knowledge_bases`、`kb_shares` | 平台只做盘点与共享治理 |
| 数据源（连接器由平台提供，空间填自己的连接与凭据） | 连接器白名单平台管；连接配置空间管 | 数据源设置 | `data_sources`、`sync_logs` | 连接凭据加密 |

### 2.5 企业落地答案：为什么不是「全开放」

| 若全开放给每个人自用 | 后果 | 本方案的处理 |
| --- | --- | --- |
| 每个空间自己配向量库/存储/解析引擎/模型供应商 | 成本失控、数据边界不清、升级与运维碎片化、安全合规无法兜底 | 基础设施与模型凭据收归平台（`L0`/`L1`），空间只做「选择使用」与「在允许范围内接自己的模型/技能」 |
| 每段知识自己建、质量没人管 | 答案不准没人发现，同一问题反复问、Token 重复消耗 | 平台建立检索质量观测、评估与工单闭环（第 5 章）；空间只负责内容治理 |
| 配置随意改，标准无法统一 | 新员工不知道用哪个模型、哪个检索参数是公司标准 | `L2` 平台下发默认值 + 字段锁定，空间可覆盖非锁定项 |
| 权限都在空间里 | 跨部门协作与审计无法穿透，离职/调岗无法统一处理 | 平台统一身份（`L0`）+ 空间成员自治 + 平台审计与渠道治理 |

**一句话：平台「管供给、管标准、管质量、管安全」；空间「管自己的知识与使用」；个人「管自己的偏好与密钥」。**

---

## 3. 前台功能规划与用户操作路径

### 3.1 前台信息架构重构（三层 + 只读能力）

目标：让空间管理员一眼分清「平台给的（只读）」「我能配的（可锁）」「我自己的资产（可改）」「平台统一运维的（只读）」。

| 新分组 | 包含 section | 层级/开放等级 | 与现结构差异 |
| --- | --- | --- | --- |
| **个人** | 通用偏好 `general`、账户 `userprofile`、助手（个人偏好部分）`assistant`、我的记忆 `mymemory`、沙箱密钥/我的环境变量 `envvars` | `L3` | 「助手」页面内的空间配置拆出到空间分组（或页内分区，标注空间配置由管理员维护） |
| **空间** | 空间信息 `tenant`、成员管理 `members` | `W` | 不变 |
| **空间能力** | 模型管理 `models`、技能 `skills`、MCP `mcp`、联网搜索 `websearch` | `L1 + W`（受 `L2` 开关） | 每个页面内分「平台开放（只读）」与「空间自定义」两组；缺开关时显示「平台未开放自定义」提示 |
| **空间运行策略** | 默认配置 `defaults`、检索配置（新增入口）`retrieval`、消息管理 `chathistory`、长期记忆 `memory`、沙箱 `sandbox`、凭据保险库 `credentialvault` | `L2` / `W` | 字段级锁定置灰 + 锁标 + 来源提示；页面顶部显示「由平台下发」横幅（有下发时） |
| **发布集成** | IM、网页嵌入、API 集成、MCP Server（`integration-*`） | `W`（受 `L2` 渠道开关/配额） | 渠道被平台关闭时禁用入口并提示原因 |
| **平台服务（只读）** | 向量库、存储、解析引擎、Ollama、WeKnora Cloud、版本信息 `system` | `L0` | **只读状态卡**：「由平台统一提供」+ 当前引擎名称/健康状态；不再提供编辑/凭据表单；过渡期用策略锁定原 section（读 `config-locks`） |
| **（移除）系统管理** | `system-global`、`model-catalog`、`runtime-queues`、`platform-api-keys`、`system-audit-log` | `L0` | 从空间设置弹窗移除，统一由 `/admin` 进入；若保留跳转，仅显示「前往管理后台」按钮（需 `is_system_admin` 或对应 `admin.*` 权限） |

> 备注：`skills`、`mcp`、`browserconnection`、`RetrievalSettings` 等当前不在 `navItems` 主列表的入口，在 S23 一并收口到上表对应分组，避免「存在但找不到」。

### 3.2 平台开放能力的呈现：两方案对比与推荐

| 维度 | 方案 A：设置内只读分组（推荐，一期） | 方案 B：独立能力目录/能力市场（二期演进） |
| --- | --- | --- |
| 形态 | 在「模型管理 / 技能 / MCP」页面内分「平台开放（只读）」与「空间自定义」两组；平台项带锁标与来源标签；下方/右上提供「添加自定义」；顶部可加一条「平台已开放 N 项」只读汇总 | 设置新增「能力目录」页，聚合平台开放的模型、技能、MCP、连接器模板；空间点击「启用/添加到空间」生成启用记录；启用后与自定义项同列表管理 |
| 用户认知成本 | 低：不改用户现有路径（仍在设置里管理） | 中：需要理解「目录」与「我的能力」两个位置，以及「启用」状态 |
| 与现有结构适配 | 高：复用 `Settings.vue` 分组；复用 `is_builtin` 锁标与卡片样式（`ModelSettings.vue:8-21, 107-108`）；后端改动集中在 DTO 增加来源字段与开放范围过滤 | 中：需新增目录页、启用关系（空间-目录项）、列表合并与排序 |
| 改造量 | 小：模型/技能/配置锁 3 个页面 + DTO 字段 + 开关接口 | 大：新表（启用关系）、新接口、新权限、6 语言文案、跨空间目录治理 |
| 锁定/来源提示 | 天然一致：与 `config-locks` 同源提示 | 需另做「未启用/已启用/平台已下架」状态提示 |
| 能力数量增长适应性 | 适合开放项数量较少（每类 < 20 项，待确认） | 适合能力多、跨部门运营、要做上架审批/推荐/评分时 |
| 风险 | 平台下架后已引用项的兼容提示需设计（已有 `platform_enabled` 语义可复用） | 目录与租户安装链路（技能已存在 `tenant_skill_catalog` + 安装）关系复杂，易造成双份状态 |
| 推荐结论 | **一期采用 A**；数据模型按 B 预留（见第 6 章：模型/技能表增加 `source`、开放范围字段；技能表区分平台目录项与空间项） | **二期再评估**：当某类开放能力 > 20 项、或需部门级差异化目录时，将 A 的只读汇总升级为独立目录页（两者共享同一数据源，不推倒重来） |

**落地形态（方案 A）示意：**

```text
模型管理
┌─────────────────────────────────────────────────────────────┐
│ 平台开放（3）[只读]          空间自定义（2）[+ 添加自定义模型] │
│ ┌──────────────┐ ┌──────────────┐  ┌──────────────┐         │
│ │ 平台 · GPT-4o │ │ 平台 · BGE-M3│  │ 我们自己的 vLLM│        │
│ │ 锁 · 平台提供  │ │ 锁 · 平台提供 │  │ 可编辑/删除   │          │
│ └──────────────┘ └──────────────┘  └──────────────┘         │
│ 平台开放模型不可编辑与改凭据；可在「默认配置」中选用             │
└─────────────────────────────────────────────────────────────┘
```

### 3.3 模型能力的空间侧呈现与操作（规则细化）

1. **列表分组与来源**：模型接口返回增加 `source`（`platform` / `workspace`）与 `platform_enabled`（`dto.ModelResponse`，草案见 6.2）；空间侧把 `is_builtin=true && platform_enabled=true` 归「平台开放」；`tenant_id=当前空间且非内置` 归「空间自定义」；平台已关闭（`platform_enabled=false`）**不在新建/选择列表出现**，但若已有默认槽位/会话引用，仍可展示为「历史引用（已下架）」只读提示。
2. **平台开放项只读**：无编辑、删除、改凭据、测试连接按钮（或仅「测试可用性」只读探测，待确认）；卡片显示来源标签与锁标；悬浮提示「由平台统一提供，不可修改」。
3. **自定义模型接入**：右上「添加自定义模型」→ 表单（名称、模型类型：对话/Embedding/ReRank/视觉/语音、接入类型、Base URL/端点、模型名、API Key、维度等类型相关字段）→ 保存前「测试连接」→ API Key 加密存储、接口回显掩码；表单内提示「自定义模型由本空间维护，平台仅做审计与用量统计」。
4. **平台开关未开放自定义**：隐藏「添加自定义模型」按钮并提示「当前空间未开放自定义模型接入，请联系平台管理员」；后端写接口同步校验返回 403（文案带策略来源）。
5. **默认槽位候选**：`defaults` 页面的模型下拉候选 = 平台开放模型 ∪ 本空间自定义模型；已被平台锁定的槽位只读 + 锁标；若原默认模型被平台关闭→ 提示「原默认模型已下架，请重新选择」（不自动改，避免静默变更，待确认）。

### 3.4 技能能力的空间侧呈现与操作（规则细化）

1. **列表分组**：技能页分「平台开放技能（只读目录）」与「空间自定义技能（可新建/上传/删除/安装）」；平台开放项显示版本、分类、简介、依赖提示，操作仅有「安装 / 启用 / 卸载（不删目录）」。
2. **安装与启用**：安装写入 `tenant_skills`（既有链路 `POST /api/v1/skills/catalog/:id/install` 语义扩展或新增平台目录安装接口）；安装需空间 Admin+；启用/禁用改 `tenant_skills.enabled`；与后台 `POST /admin/skills/toggle` 的治理视图一致。
3. **自建技能**：若 `skill.allow_custom=false`，隐藏新建/上传入口并说明原因；自建项归属空间，计入平台「技能盘点」的来源列。
4. **平台下架技能**：已安装实例默认「保留已安装、禁止新安装、后台标记已下架」；是否强制禁用列为待确认（第 8 章）。
5. **缺失依赖**：智能体 `selected_skills` 在本空间找不到可用技能时显示「缺失依赖」，提供一键解绑（沿用后台能力，前台可只读提示）。

### 3.5 被锁定项的交互规则（统一处理）

锁定数据来自 `GET /api/v1/tenant/config-locks`（现状返回 `locks map[string][]string` + `values map[string]map[string]any`，`handler/admin_management.go:191-206`）。草案扩展：每个块增加 `sources`（平台/部门/空间策略）与 `reason`（可选），见 6.2。

| 场景 | 前台表现 | 后端兜底 |
| --- | --- | --- |
| 块内部分字段锁定 | 字段置灰 + 锁图标 + 提示「由平台统一配置，不可修改」；悬浮显示来源；其余字段正常可改 | `PUT /api/v1/tenants/kv/:key` 经 `RequireUnlockedTenantConfig` 命中锁定字段返回 409（`middleware/config_policy.go:25-58`） |
| 整块锁定（`["*"]`） | 整页只读 + 顶部横幅「本页配置由平台统一管理」；隐藏保存按钮 | 同上，任意修改返回 409 |
| 平台下发默认值（未锁定） | 输入框预填下发值，显示标签「平台默认」；可修改并覆盖 | 未锁定字段允许写 |
| 前端状态过期（策略刚改） | 保存遇 409：解析 `locked_fields`，刷新 `config-locks`，标红受影响字段并提示 | 409 响应带 `locked_fields` |
| 平台已关闭能力（模型/技能/渠道） | 入口禁用 + 说明原因（来自策略/能力状态） | 写接口校验返回 403/409，具体错误码见 6.2 |

**前端实现约定（S23）：** 新增 `frontend/src/composables/useTenantConfigLocks.ts`（进入设置弹窗或空间切换时拉取一次并缓存到 Pinia store，如 `stores/tenantConfigLocks.ts`），暴露 `isFieldLocked(key, field)`、`isBlockLocked(key)`、`sourceOf(key, field)`、`refresh()`；各设置组件只消费，不各自请求；`config-locks` 接口对所有已登录空间成员可读（现状即如此），无权限成员只读展示也可接受。

### 3.6 用户操作路径（分角色）

**A. 空间 Owner / Admin（空间管理员）**

1. 进入设置 → 「空间」：完善空间信息、邀请/调整成员角色（Owner/Admin/Contributor/Viewer）。
2. 进入「空间能力 → 模型管理」：先看「平台开放」只读列表（知道平台给了哪些模型）；平台开放了自定义时点「添加自定义模型」→ 填写端点与密钥 → 测试连接 → 保存（密钥加密，回显掩码）。
3. 进入「空间运行策略 → 默认配置」：为对话/Embedding/重排等槽位选择默认模型（候选仅来自平台开放 ∪ 空间自定义；被锁槽位置灰并显示「平台统一」）。
4. 进入「技能」：浏览平台开放技能目录 → 安装/启用；如有权限则新建/上传自定义技能；把技能绑定到智能体（或在智能体编辑页选择）。
5. 进入「发布集成」：按需开启 IM / 网页嵌入 / API / MCP Server；平台关闭的渠道入口禁用并提示。
6. 需要接自己的工具时进入「MCP」：添加自定义 MCP 服务（受平台开关/白名单约束）。
7. 日常在「知识库 / 智能体」页面维护空间自有资产（不在设置弹窗内，路径不变）。

**B. 普通成员（Viewer / Contributor）**

1. 只看个人分组：通用偏好、账户信息、助手偏好、我的记忆、个人环境变量/沙箱密钥。
2. 在空间能力页只读查看「平台开放」清单与空间可用的模型/技能（不显示添加/编辑按钮，取决于角色门槛；`settingsAccess.ts` 保持现状：`models` 最低 `viewer`，写操作在页面内按 Admin+ 控制）。
3. 空间级配置页（如 `tenant`、`defaults`）只读或不可见（按 `SETTINGS_SECTION_MIN_ROLE` 现状：`viewer` 可看但不可改，写入口隐藏）。

**C. 平台管理员（`/admin`）**

1. 「能力中心 → 模型」：维护模型目录、凭据（加密）、开放/关闭范围（可细化到空间/部门，草案）。
2. 「能力中心 → 技能」：维护平台技能目录（上架/下架/版本/开放范围）；盘点空间自建技能、启停、dept-share、绑定智能体。
3. 「平台配置 → 配置与锁定」：为 `memory/assistant/defaults/retrieval/chathistory/websearch/sandbox/im/embed/api/model/skill` 等块下发默认值、锁定字段、开关「允许空间自定义模型/技能」。
4. 「空间管理 → 空间列表 / 详情」：看每个 Workspace 的产物与健康度，进入详情排查。
5. 「检索质量与治理」：看质量报表、失败样本、工单、评估集与评估任务，执行策略调整与回归验证（第 5 章）。
6. 「审计与治理」：审计查询/导出、绑定治理、渠道治理。

### 3.7 前台页面改造清单（S23 视角）

| 页面/模块 | 改造点 |
| --- | --- |
| `Settings.vue` | 重排 `navGroups`（个人/空间/空间能力/空间运行策略/发布集成/平台服务只读）；移除系统管理组（或改为跳转 `/admin`）；把 `skills/mcp/retrieval` 纳入主列表；新增 `platformService` 只读分区标识 |
| `stores/tenantConfigLocks.ts`（新）+ `useTenantConfigLocks` | 统一拉取 `GET /api/v1/tenant/config-locks`，提供锁定/来源/刷新 |
| `ModelSettings.vue` | 「平台开放」与「空间自定义」分组；平台项只读锁标与来源；「添加自定义模型」受 `model.allow_custom` 控制；平台已关闭项的历史引用提示 |
| `SkillSettings.vue` | 平台技能目录只读分组 + 安装/启用；空间自定义分组；自建受 `skill.allow_custom` 控制 |
| `DefaultSettings.vue` / `MemoryWorkspaceSettings.vue` / `AssistantSettings.vue` / `ChatHistorySettings.vue` / `WebSearchSettings.vue` / `SandboxSettings.vue` | 字段级锁定置灰 + 来源提示 + 整块锁定横幅；下拉候选过滤为可用模型 |
| `VectorStoreSettings.vue` / `StorageBackendSettings.vue` / `ParserEngineSettings.vue` / `OllamaSettings.vue` / `WeKnoraCloudSettings.vue` | 改为「平台服务状态（只读）」展示（编辑能力移入 `/admin` 的对应页或保留超管入口）；过渡期由策略锁定 |
| `views/integrations/*` | 渠道开关/配额禁用态与提示；平台开关读取 |
| i18n | 新增文案 6 语言同步（`npm run check-i18n`） |

---

## 4. 后台管理视角（技术部/平台管理员怎么维护）

### 4.1 后台信息架构调整（在现有五组菜单上扩展）

| 一级分组 | 页面 | 路由 | 权限点（草案） | 职责 | 相对现状 |
| --- | --- | --- | --- | --- | --- |
| **概览** | 概览 | `/admin/overview` | `admin.overview.read` | 规模 KPI + 用量/效率 + **质量 KPI 摘要**（命中率、无引用率、点踩率、未解决追问率）+ 部门 TOP + 指标口径 | 已有，扩展质量摘要 |
| **空间与产物**（新一级分组） | 空间列表 | `/admin/tenants` | `admin.workspace.read`（或 `admin.tenant.read`，待确认） | 每个 Workspace 一行/一卡：分类、状态、配额、成员数、产物计数、用量、质量摘要、风险标记、最近活跃 | 由「身份与组织 > 空间管理」升级而来 |
| | 空间详情 | `/admin/tenants/:id` | `admin.workspace.read` | 10 个 Tab 汇总空间全部产物、策略生效、质量与审计（见 4.3） | **新增** |
| **能力中心** | 知识库 | `/admin/knowledge-bases` | `admin.resource.read` | 跨空间盘点、部门共享、绑定、下钻 | 已有 |
| | 智能体 | `/admin/agents` | `admin.resource.read` | 跨空间盘点、KB/技能绑定治理 | 已有 |
| | 技能（盘点与治理） | `/admin/skills` | `admin.skill.read`（写 `admin.skill.write`） | 空间技能盘点、启停、dept-share、绑定、缺失依赖 | 已有，增加「来源（平台/空间）」列 |
| | 平台技能目录（新增） | `/admin/skill-catalog` 或 `AdminSkills` 内 Tab | `admin.skill.read/write` | 上架/下架/版本/开放范围（全平台/部门/空间，待确认） | **新增** |
| | 模型 | `/admin/models` | `admin.model.read`（写 `admin.model.write`） | 模型目录、凭据（加密/掩码）、开放/关闭、开放范围（扩展） | 已有，扩展范围 |
| | MCP 目录（可选） | `/admin/mcp-catalog` 或后台配置 | `admin.skill.read/write` 或 `admin.setting.*`（待确认） | 平台开放 MCP 服务目录、禁用外部 MCP | 二期可选 |
| **质量与评估**（新一级分组） | 质量概览 | `/admin/quality` | `admin.quality.read` | 质量 KPI、趋势、按空间/部门/知识库/模型维度归因、指标口径 | **新增** |
| | 失败样本 | `/admin/quality/samples` | `admin.quality.read` | 检索失败/知识缺口/低质回答/反复追问/点踩样本列表与详情 | **新增** |
| | 用户反馈 | `/admin/quality/feedback` | `admin.quality.read` | 反馈原因分布、按空间/KB/模型聚合、样本 | **新增** |
| | 评估数据集 | `/admin/evaluation/datasets` | `admin.eval.read/write` | 数据集/用例维护（含从反馈与工单回流） | **新增** |
| | 评估任务 | `/admin/evaluation/tasks` | `admin.eval.read/write` | 批量评估、结果、**版本/参数回归对比** | **新增** |
| | 问题工单 | `/admin/quality/issues` | `admin.quality.read/write` | 质量问题工单流转、处置动作、验证结论 | **新增** |
| **平台配置** | 配置与锁定 | `/admin/policies` | `admin.policy.read/write` | 下发默认值 + 字段锁定（扩展到全量可锁块）+ 自定义能力开关（`model/skill/mcp.allow_custom`）+ 渠道开关/配额 | 已有，扩展块与开关 |
| | 检索策略（可并入配置与锁定） | `/admin/policies?block=retrieval` | `admin.policy.read/write` | 检索参数默认值/锁定；与质量闭环联动（草稿→评估→发布，待确认） | **新增块** |
| **身份与组织** | 用户 / 角色权限 / 部门与组织 / 飞书接入 | `/admin/users`、`/admin/roles`、`/admin/departments`、`/admin/feishu` | `admin.user.*`、`admin.rbac.*`、`admin.feishu.*` | 平台身份、RBAC、部门、SSO | 已有；「空间管理」迁至「空间与产物」 |
| **审计与治理** | 绑定治理 / 渠道治理 / 审计中心 / 运行与诊断 | `/admin/bindings`、`/admin/channels`、`/admin/audit`、`/admin/settings` | `admin.binding.read`、`admin.audit.read`、`admin.setting.read` | 绑定反查修复、跨空间渠道启停、审计查询导出、平台全局运行设置 | 已有；新增治理动作审计（能力开放、策略下发、工单处置等） |

**收敛要求（S22）：**

- 把 `/api/v1/system/admin/*` 中仍有治理语义的写接口（租户冻结/恢复/配额/分类/维护者、共享撤销、绑定修复、渠道启停、模型/技能治理写）以 `/api/v1/admin/*` 权限点路由承接，`/system/admin` 保留双轨兼容一个周期后再摘除；同步把已定义未挂载的 `admin.resource.write`、`admin.binding.write`、`admin.tenant.write`、`admin.setting.write` 落地。
- `/admin` 子路由的 `meta` 增加 `permission`（与 `AdminLayout.vue` 的 `navItems[].permission` 同源），前端路由守卫按权限点兜底；后端仍逐条路由校验。
- 前台设置弹窗的「系统管理」组移除（或保留跳转 `/admin` 的入口），消除双入口。

### 4.2 Workspace 列表（升级 `AdminTenants.vue`）

**管理问题：**「我每个用户/每个部门有自己的 Workspace，我在后台能不能一眼看到每个 Workspace 的情况？里面到底有哪些产物？」

**列表字段（卡片/表格）：**

| 字段 | 说明 | 数据来源（现状 / 草案） |
| --- | --- | --- |
| 空间名称 / ID / 分类 / 状态 | 既有 | `tenants`（`AdminTenantUsage` 已有 `tenant_id/name/status/category`，`service/admin_stats.go:39-50`） |
| 维护者 | 既有字段（`/system/admin/tenants/:id/maintainers`） | `tenants` / 维护者表 |
| 成员数 | 草案扩展 | `tenant_members` 批量 COUNT |
| 知识库 / 文档 / 智能体 / 技能 数量 | 已有前 4 项（`kb_count/knowledge_count/agent_count/skill_count`） | 既有 `ListTenantUsage` 批量聚合（`admin_stats.go:222-270`） |
| 模型数（平台引用 + 空间自定义） | 草案扩展 | `models` 按 `tenant_id` 批量 COUNT（自定义数）+ 引用平台模型数（可由会话/默认配置统计） |
| 周期会话数 / Token | 草案扩展 | `resource_usage_daily` 按 `tenant_id` 聚合（`resource_kind` 汇总，或 `sessions`/`messages` 周期计数） |
| 存储用量 / 配额 | 已有 | `tenants.storage_used` / `storage_quota` |
| 质量摘要 | 命中率、无引用回答率、点踩率、未解决反复追问率（近 N 天） | 第 6 章质量聚合（S25 后可用）；S25 前显示「待采集」 |
| 风险标记 | 如：配额 ≥ 80%、质量下滑（周环比超阈值）、仍引用平台已下架模型、存在失效技能/绑定、无维护者、冻结异常等 | 规则计算（草案，阈值待确认），以后端聚合返回 `risk_flags[]` |
| 最近活跃时间 | 最近会话/消息时间 | `sessions`/`messages` 批量 MAX |

**交互：** 关键词搜索（名称/ID/维护者）、筛选（分类/状态/风险类型/是否有自定义模型/是否开启自定义开关）、排序（用量、成员数、风险数、最近活跃）、分页；行操作：查看详情、冻结/恢复、配额、分类、维护者；顶部聚合条：空间总数、活跃空间数、有风险空间数、自定义模型总数。

**性能要求（硬约束）：** 列表所有计数在一次请求内用**按 `tenant_id` 的批量 GROUP BY**（或一次聚合查询）取齐，禁止对每个空间循环 COUNT / 查库（避免 N+1；与计划「无 N+1、无循环查库」一致）；质量摘要走预聚合的日表/质量聚合表，不在列表接口实时扫明细表；分页与索引覆盖 `tenant_id`。

### 4.3 Workspace 详情页（新增 `AdminTenantDetail.vue`，`/admin/tenants/:id`）

**页头：** 空间名称、ID、分类标签、状态标签、维护者、配额使用率、风险标签；操作：冻结/恢复、配额设置、分类调整、维护者设置、审计快捷跳转（不提供「以空间身份登录/impersonation」，待确认）。

**Tab 结构（10 个）：**

| Tab | 内容 | 复用/来源 |
| --- | --- | --- |
| 1 概览 | KPI（成员、KB、文档、智能体、技能、自定义模型、周期会话、Token、存储/配额）；质量摘要（命中率、无引用率、点踩率、未解决追问率）；用量趋势（既有 efficiency 趋势）；生效策略摘要（下发/锁定来源）；风险项清单（可点击跳对应 Tab） | 聚合接口 + `GetAdminEfficiency`（按 tenant 过滤需扩展）+ `effective-config` |
| 2 知识库 | 该空间 KB 列表（名称、文档数、分块数、处理失败数、共享对象、关联智能体数、质量摘要）；点击下钻 KB 详情/绑定/趋势 | 复用 `admin_kb_governance` / `AdminKnowledgeBases.vue` 的详情能力（加 `tenant_id` 过滤） |
| 3 智能体 | 内置/自建、KB 绑定、技能绑定、共享状态、缺失绑定 | 复用 `admin_agent_governance` / 绑定治理服务 |
| 4 技能 | 平台开放引用、空间自建、安装实例与启停、缺失依赖、dept-share | 扩展 `ListAdminSkillGovernance` 返回来源列 |
| 5 模型 | 默认槽位（`defaults` 生效值）、引用的平台模型（是否已关闭）、空间自定义模型（数量/类型，**不显示密钥**）、平台开关状态（是否允许自定义） | `effective-config` + `models` 脱敏查询 |
| 6 会话与产物 | 周期会话/消息数、消息产物件（`message_artifacts`）统计与最近列表（元信息：文件名/类型/大小/时间）、引用总数（`reference_count`） | `resource_usage_daily`、`sessions`、`messages`、`message_artifacts`；**内容可见性按待确认 Q7 脱敏/受限** |
| 7 成员与角色 | 成员列表、空间角色、邀请状态、最近加入 | `tenant_members`、`tenant_invitations`（脱敏，不返回密码等） |
| 8 用量与配额 | 按日 Token/会话/消息/引用趋势、按资源（KB/智能体/模型）Top 榜、存储用量与配额水位 | `resource_usage_daily`（按 tenant + resource_kind 聚合）、`GetUsageTrend` 扩展 tenant 过滤 |
| 9 质量与问题 | 该空间质量 KPI、低质样本、反馈分布、工单列表、评估任务（若允许空间评估） | 第 6 章新表；S25–S27 就绪 |
| 10 策略与审计 | 平台对该空间的生效策略与锁定来源、最近治理动作/审计（分类、配额、冻结、共享、策略下发、工单处置） | `effective-config` + `audit_logs`（按 tenant 过滤） |

**接口草案（避免一次性大包）：**

- `GET /api/v1/admin/tenants/:id`：基础信息 + 产物计数 + 质量摘要 + 风险标记 + 生效策略摘要（1 次请求，内部批量聚合）。
- `GET /api/v1/admin/tenants/:id/artifacts?tab=<knowledge_bases|agents|skills|models|sessions|artifacts|members|usage|quality|policies|audit>&page=&page_size=&keyword=&time_range=`：各 Tab 分页数据；Tab 内批量补全展示字段（如 KB 关联智能体数、创建者名称），禁止逐行查库。
- `GET /api/v1/admin/tenants/:id/tab-counts`（可选）：各 Tab 数量徽标；可与概要接口合并。
- 治理写（冻结/恢复/配额/分类/维护者/共享撤销/绑定修复/渠道启停）延续既有能力，路径收敛到 `/api/v1/admin/tenants/:id/*`（草案）或兼容 `/system/admin/tenants/:id/*`，见 6.3。

### 4.4 能力开放、下发与锁定：后台维护 SOP

| 管理场景 | 后台操作（页面 → 动作） | 生效位置 | 审计动作 |
| --- | --- | --- | --- |
| 上架一个平台模型供所有空间使用 | 能力中心 → 模型 → 新建模型（填厂商/端点/凭据，凭据加密、回显掩码）→ 保存 → 开放（`platform_enabled=true`） | 空间「模型管理 → 平台开放」立即可见、只读、可选用 | `admin.model.created` / `admin.model.opened`（既有 `AuditActionModelClosed` 等补齐 open/create/update） |
| 下架一个平台模型 | 模型 → 关闭开放（`platform_enabled=false`） | 空间选择器不再出现；已有引用继续服务（`000146` 语义）；空间已设默认槽位保留并提示「已下架，请重选」 | `admin.model.closed`（已有） |
| 限制某空间/部门不允许自定义模型 | 平台配置 → 选 `model` 块 → scope=tenant/department → `value={"allow_custom": false}`（或 `allowed_types` 白名单） | 空间「添加自定义模型」入口隐藏并提示；后端写接口拒绝（403） | `admin.policy.upserted` |
| 开放平台技能 | 能力中心 → 技能 → 平台技能目录 → 新建/上传技能 → 启用并指定开放范围（一期全平台，部门/空间待确认） | 空间「技能 → 平台开放」可见 → 可安装/启用 | `admin.skill_catalog.published`（新） |
| 下发空间默认模型并锁定 | 平台配置 → `defaults` 块 → 选 scope（platform/department/tenant）→ 填默认槽位 → `locked_fields=["chat_model_id"]` → 生效预览（`effective-config`） | 空间「默认配置」对应槽位置灰 + 锁标 + 来源提示；改锁定字段返回 409 | `admin.policy.upserted` |
| 下发检索策略 | 平台配置 → `retrieval` 块（新增）→ 填阈值/TopK/rerank 阈值 → 锁定字段 | 空间检索配置页/知识库默认参数只读对应字段；检索链路按生效值执行 | `admin.policy.upserted` / 质量闭环中的 `retrieval_policy.applied`（草案） |
| 冻结/恢复空间 | 空间与产物 → 空间列表行操作 / 详情页头 | 空间成员被阻断访问（既有逻辑）；列表状态与风险更新 | `tenant.suspended/resumed`（既有） |
| 撤销跨空间共享 / 修复失效绑定 | 审计与治理 → 绑定治理 / 共享撤销 | 立即生效，关联空间可见范围收紧 | 既有审计动作 |
| 处置检索质量问题 | 质量与评估 → 工单 → 认领 → 选处置动作（补知识/重切/调参/换模型）→ 关联评估任务验证 → 关闭 | 空间侧检索回答质量改善；策略变更回到 4.4 的下发 | `quality.issue.*`（新，草案） |

**流程要点：**

- 所有写操作必须带 `reason`（审计）与操作者；平台 RBAC 只读权限角色（如 `platform_auditor`）可见不可写。
- 策略下发优先「先预览（`effective-config`）→ 再保存」，并清晰显示「来源 + 优先级」：平台 → 部门 → 空间（`resolveTenantPolicy`，`service/config_policy.go:135`）。
- 锁定键与字段清单只增不减地通过 `config-locks` 暴露；前台不缓存跨会话（进入设置或空间切换时刷新）。

### 4.5 身份、组织与审计（保持并收敛）

- 平台身份与组织维持现状：用户（`AdminUsers.vue`）、平台角色权限（`AdminRoles.vue`）、部门与组织（`AdminDepartments.vue`）、飞书接入（`AdminFeishu.vue`）；空间相关的状态/配额/分类/维护者迁移到「空间与产物」分组，列表与详情复用同一批写接口。
- 审计动作补齐（草案）：能力开放/关闭（模型、技能目录）、策略下发/删除、自定义开关变更、空间冻结/恢复/配额/分类/维护者、质量工单创建/认领/处置/验证、评估任务创建/取消、检索策略发布/回滚；异步与系统动作记录 `actor_role=system`（沿用既有约定）。
- 审计导出保持 `/admin/audit-log/export`；不记录凭据明文。

---

## 5. 知识库检索准确性治理与自进化闭环

### 5.1 治理目标与原则

**管理者关心的三件事，对应三条设计主线：**

1. **准不准**：答案是否基于知识库（有引用、引用对）？检索有没有把知识库里的内容找出来？——需要可观测的检索明细、引用与用户反馈（第 5.2–5.4）。
2. **错了怎么办**：区分「知识库里没有（知识缺口，去补知识）」与「知识库里有但没检索出来（检索失败，去调检索/分块/模型）」；每个问题有人认领、有处置、有验证（第 5.6–5.9）。
3. **值不值**：Token 是否花在有效回答上？同一问题被反复问多次仍解决不了，既是质量问题也是成本浪费——需要把质量与 Token 结合衡量（第 5.10）。

**设计原则：**

- **先观测后治理**：没有落库的检索明细与反馈，不做拍脑袋调参。先建最小可用的采集与报表（S25），再做工单与评估闭环（S26–S27）。
- **不改主链路口径**：质量采集在回答/检索完成后异步批量写入，best-effort（失败不影响用户回答，不阻塞 SSE），沿用审计日志 best-effort 先例；写入失败有计数与告警（日志）。
- **二分类先于算法**：所有低质样本先归为「知识缺口 / 检索失败 / 内容过时 / 分块不当 / 模型生成问题 / 配置问题」之一，避免把知识缺口误当检索问题调参。
- **可验证才发布**：任何影响检索/模型的策略调整（阈值、TopK、rerank、槽位模型）原则上先在评估集回归验证（S26 起），通过阈值再通过 `platform_config_policies` 下发，未改善可回滚。
- **隐私与保留**：质量样本涉及会话内容，后台可见范围、脱敏与保留期按待确认项执行（第 8 章 Q7）。

### 5.2 质量信号体系（四层）

| 层 | 信号 | 采集方式 | 现状 |
| --- | --- | --- | --- |
| 检索层 | 是否命中（候选数 > 0）、召回候选数、向量/关键词命中分布、rerank 前后分数、rerank 后保留数/阈值淘汰数、TopK 截断（`Truncation{Stage, Candidates}`）、检索耗时、生效参数（topK/阈值） | 在 `chat_pipeline` 检索/重排/合并后从 `PipelineState` 提取，回答完成后写 `retrieval_traces` | 现有仅内存 `PipelineState`（`types/chat_manage.go:200-242`）+ Langfuse span（`tracing/langfuse/retrieval_obs.go`）+ 日志；**需落库（S25）** |
| 回答层 | 是否兜底回答（`messages.is_fallback`）、是否带引用（`knowledge_references` 非空）、引用数、引用是否指向真实分块、Token（`messages.usage`）、回答耗时（`agent_duration_ms`） | 回答消息落库时已有大部分；引用是否被正文使用需新增引用标记（草案：从最终回答文本/引用 handle 映射到分块，记为 `cited`） | 部分已有（`message.go:485, 520, 526`）；「是否引用正文」缺失，需 S25 在 trace 中关联 |
| 用户层 | 点赞/点踩、点踩原因码（无帮助 / 答非所问 / 知识过时 / 没找到答案 / 引用不对 / 其他）、备注；同一问题反复追问；用户重问后仍无满意回答 | 新增 `message_feedback` 表与消息操作区按钮；反复追问由定时聚合任务按相似 query 与时间窗识别 | **缺失（S25）** |
| 知识层 | 评估集召回指标（Precision/Recall/NDCG/MRR/MAP）、生成指标（BLEU/ROUGE，既有 `types/evaluation.go:55-80`）、知识缺口/过时样本、文档处理失败与分块异常 | 评估数据集与任务落库（S26）；文档处理失败可复用 `knowledge_processing_spans` 与知识状态 | 评估为内存版（`service/evaluation.go:59-100`）；**需持久化与页面** |

### 5.3 指标口径（公式、来源、现状）

统一按日聚合（T+1，沿用 `resource_usage_daily` 调度与幂等重算模式，`service/admin_usage.go:52-215`），质量日聚合表 `quality_metrics_daily` 由定时任务计算（S25 草案）。

| 指标 | 公式（草案） | 维度 | 数据来源 | 现状 |
| --- | --- | --- | --- | --- |
| 检索命中率 | 有候选命中的检索次数 / 检索总次数 | 空间/部门/KB/模型/日 | `retrieval_traces` | 新增采集 |
| 无引用回答率 | 无引用的助手回答数 / 助手回答总数（排除兜底？见 Q10） | 同上 | `retrieval_traces.has_citation` 或 `messages.knowledge_references` | 可由 `messages` 计算，但需与检索关联 |
| 兜底回答率 | `is_fallback=true` 回答数 / 助手回答数 | 同上 | `messages.is_fallback` | 已有字段，缺聚合 |
| 空召回率 | 候选数为 0 的检索次数 / 检索总次数 | 同上 | `retrieval_traces.hit_count=0` | 新增采集（可从 `messages.is_fallback` 近似，不精确） |
| TopK 截断率 | 发生截断的检索次数 / 检索次数 | 同上 | `retrieval_traces.truncated`（来自 `PipelineState.Truncation`） | 新增采集 |
| 重排淘汰率 / 保留数 | （召回数 − rerank 后保留数）/ 召回数 | 同上 | `retrieval_traces.rank` / `rerank_score` | 新增采集 |
| 点踩率 | 点踩数 / 反馈总数（或 / 助手回答数，见 Q8） | 同上 | `message_feedback` | 新增采集 |
| 点赞率 | 点赞数 / 反馈总数 | 同上 | `message_feedback` | 新增采集 |
| 反复追问率 | 被判定为「未解决反复追问」的 query 数 / 去重 query 数（或 / 会话数） | 空间/KB/模型/用户 | `retrieval_traces` + `message_feedback` 聚合（定时任务） | 新增 |
| 问题解决率 | 无低质信号且未反复追问的会话数 / 总会话数（定义见 Q10） | 空间/部门 | 质量聚合 | 新增 |
| 有效回答率 | 有引用且非兜底且未被点踩的回答数 / 助手回答数（草案） | 同上 | 质量聚合 | 新增 |
| 每有效回答 Token | Token 总消耗 / 有效回答数 | 空间/部门/模型 | `resource_usage_daily` + 质量聚合 | 现有总量，质量分母新增 |
| 未解决追问 Token 占比 | 判为未解决反复追问的会话 Token / 总 Token | 空间 | 质量 + 用量聚合 | 新增 |
| 检索耗时 P50 / P95 | 检索阶段耗时分位 | 空间/KB | `retrieval_traces.retrieval_duration_ms` | 新增采集（现仅在 span/日志） |
| 首 Token 延迟 | 请求到首个流式 token 的耗时 | 空间/模型 | 需新增采集 | 缺失（沿用 S21 文档口径：标注「需新增采集」，一期不做） |
| 模型侧现有指标 | 会话数、回复数、Token、每会话 Token、每千 Token 回复、每会话回复数 | 空间/部门/日 | `GetOverviewEfficiency`（`service/admin_management.go:273-285`） | 已有 |

**展示约定：** 每一项指标在后台「质量概览」的指标定义抽屉中给口径与数据来源（沿用 `AdminOverview.vue` 已有的指标定义抽屉交互）；数据未采集的指标显示「待采集」而不是显示 0。

### 5.4 「知识缺口」与「检索失败」判定

| 判定 | 典型信号 | 判定依据 | 处置方向 |
| --- | --- | --- | --- |
| 知识缺口（KB 没有） | 空召回（`hit_count=0`）且经确认知识库无相关内容；评估集用例标记「无答案」；用户点踩原因「没找到答案」且关键词在 KB 中无命中；同类问题被反复追问 | 检索无候选 + 人工/评估确认 | 补录/更新知识库文档；标记为知识缺口；加入评估集（期望答案=无/转人工） |
| 检索失败（KB 有但没找出来） | 评估集存在 golden 分块但未进入 rerank 后 TopK；用户点踩「没找到答案」但 KB 存在关键词/语义相关文档；同一问题换一种问法能命中、原问法未命中（query 改写/分词/阈值问题） | 评估集 + 人工抽查 + 对比不同 query 的 trace | 调整分块（过大/过小、父子分块）、检索参数（阈值/TopK/rerank 阈值）、Embedding/ReRank 模型、查询改写策略、补充同义词/标签 |
| 内容过时 / 冲突 | 引用命中了文档但答案与最新文档不一致；点踩原因「知识过时」；多版本文档同时被召回 | 点踩原因 + 人工确认 | 更新/下线旧文档，重解析 |
| 分块不当 | 候选分块命中但片段残缺（表格被截断、答案跨分块）、父子分块未合并 | trace 详情查看 chunk 文本 + 人工确认 | 调整 KB 分块策略/重新解析 |
| 模型生成问题 | 检索命中且分块正确，但回答跑题/未按引用作答 | trace + 回答对比；rerank 后候选正确但 `has_citation=false` 或答非所问 | 切换/升级模型、调整系统提示词、检查 `CitationEnabled` |
| 配置问题 | 同空间内某些会话参数明显异常（TopK=1、阈值过高、rerank 未生效）；模型槽位指向已下架模型 | trace 参数对比 + `effective-config` | 修正空间配置或平台下发策略（回到 4.4） |

**自动归因（草案，供工单初判，最终以人工确认为准）：** 依据 trace 字段做规则归类——`hit_count=0` → 候选知识缺口；`hit_count>0 && rerank_kept=0` → 阈值/rerank 失败候选；`rerank_kept>0 && !has_citation` → 模型生成或引用问题；`feedback.reason=knowledge_outdated` → 内容过时。规则误判由运营在工单中改正并回流评估集。

### 5.5 数据采集设计（S25）

**采集点（不改变现有对话/检索输出语义）：**

1. **检索 trace**：在 `chat_pipeline` 的检索（`search`）→ 重排（`rerank`）→ 过滤（`filter_top_k`）完成后，由管线 context 收集 `PipelineState` 关键字段；在 `session_knowledge_qa.go` 回答消息落库后（或流式结束回调）**异步**写入 `retrieval_traces` 一行（含候选精简 JSON）；Agent 路径同样在工具检索完成后产出（`search_knowledge` 工具与 `knowledgebase_search.go` 接入）。
2. **是否引用标记**：从最终回答的引用信息（`knowledge_references`，`message.go:485`）与候选分块做匹配，标记 `cited`；若引用 handle 已映射 chunk id，可直接填充 `cited_chunk_ids`。草案默认在 trace 层记录，不改 `messages` 表结构（若后续需要按消息查询引用数，可在 `messages` 增加 `citation_count` 冗余列，待确认）。
3. **用户反馈**：在回答气泡操作区（`frontend/src/views/chat/components/botmsg.vue:85-87` 旁）增加赞/踩 + 原因码（点踩时弹选择）+ 可选备注；调用 `POST /api/v1/messages/:id/feedback`；同一用户同一消息幂等 upsert（`UNIQUE(message_id, user_id)`）；只允许对会话所属空间内、本人可见的消息反馈（服务端校验所属与会话归属）。
4. **反复追问聚合**：定时任务（复用 scheduler/asynq，按小时或每日）扫描 `sessions`/`messages`：同空间内对 query 归一化后相似度高（阈值 Q9）且时间窗内重复的消息序列，结合期间 `is_fallback`/无引用/点踩信号，产出 `followup` 候选（写入 `quality_metrics_daily` 计数或 `quality_samples` 视图；样本详情可从 trace 反查）。
5. **写入隔离**：采集写入失败只记日志/指标，不返回用户错误；异步队列异常不影响 SSE；上线初期允许开关（平台配置项 `quality.collect_enabled`，落库，非 ENV）与采样率（Q7）。

**采集字段最小集（`retrieval_traces` 草案）：** 见 6.2 表结构。

### 5.6 诊断与报表（后台「质量与评估」页面）

| 页面 | 内容 | 交互 |
| --- | --- | --- |
| 质量概览 `/admin/quality` | 顶部 KPI：检索命中率、空召回率、无引用回答率、兜底率、点踩率、反复追问率、有效回答率、每有效回答 Token；趋势（按日）；对比（环比/同比，待确认）；归因表：按空间 / 部门 / 知识库 / 模型 的指标排行（支持升序找最差）；指标定义抽屉 | 时间范围（7/30/90 天）、维度切换、行点击下钻到失败样本并带上过滤条件 |
| 失败样本 `/admin/quality/samples` | 信号筛选（检索失败/知识缺口/无引用/兜底/点踩/反复追问/低分 rerank）、空间/知识库/模型/时间筛选；列表：query、信号标签、空间、KB、是否命中、是否引用、反馈、Token、时间；详情抽屉：query 与改写、生效参数、候选分块与分数（rerank 前后、cited）、回答摘要/引用、反馈、trace_id（可跳 Langfuse，若启用）、操作按钮「建工单 / 加入评估集 / 标记为已处理」 | 分页、批量选样本「加入评估集」「建工单」；详情中明文内容按权限与脱敏策略（Q7） |
| 用户反馈 `/admin/quality/feedback` | 反馈总量/点赞率/点踩率；点踩原因码分布（饼图/条形）；按空间/KB/模型维度；负面反馈样本列表（同详情） | 筛选、导出（脱敏后 CSV/Excel）、下钻 |
| 问题工单 `/admin/quality/issues` | 工单列表（状态、类型、严重级、空间、KB、来源信号、负责人、更新时间）；看板/列表切换（可选）；工单详情：关联样本（trace/message/feedback）、处置动作时间线、关联评估任务与验证结论 | 创建、认领、指派、处置、验证、关闭/重开 |
| 评估数据集 `/admin/evaluation/datasets` | 数据集列表（用例数、版本、更新时间）；用例表（query、期望答案、golden 分块/文档、标签、来源：人工/反馈回流/工单） | 新建/编辑/删除、导入导出（CSV/JSON，沿用 `dataset/samples/*.parquet` 作为演示种子可导入，具体格式 Q11） |
| 评估任务 `/admin/evaluation/tasks` | 任务列表（数据集版本、空间/KB、模型、rerank 模型、检索参数、状态、指标汇总、耗时）；任务详情（用例级结果、指标分布）；**对比**（同数据集两个任务：模型 A vs B、参数调整前后，高亮指标 delta 与胜负用例） | 发起任务、取消、查看结果、选两个任务对比、一键复制为策略变更单（S27） |

**导出与性能：** 概览/排行走 `quality_metrics_daily` 预聚合（按 `stat_date + tenant_id` 等索引）；失败样本走明细表分页 + 索引（`tenant_id, created_at`、`signal` 物化列或过滤条件）；避免在列表接口对明细做全表聚合；批量补全名称（租户/知识库/模型）走一次批量查询。

### 5.7 质量问题工单与处置（S27）

**状态机（草案）：**

```mermaid
stateDiagram-v2
    [*] --> open: 系统规则生成候选 / 人工创建 / 反馈触发
    open --> triaged: 确认类型与归因（知识缺口 / 检索失败 / 内容过时 / 分块 / 模型 / 配置）
    triaged --> fixing: 认领并执行处置动作
    fixing --> verifying: 关联评估任务（回归验证中）
    fixing --> resolved: 无需评估的简单处置（如补录文档后可人工确认，待确认）
    verifying --> resolved: 评估达到改善阈值
    verifying --> fixing: 未改善，调整处置
    resolved --> closed: 确认并归档
    open --> rejected: 非问题 / 重复
    resolved --> open: 问题复现重开
```

**工单字段（`quality_issues` 草案）：** `id, tenant_id, kb_id, type(knowledge_gap|retrieval_failure|content_outdated|chunking|model_quality|config_issue), severity(low|medium|high), status, source_signal, query, sample_refs JSON（message_id/session_id/trace_id/feedback_id）, title, description, assignee, resolution, resolved_by, resolved_at, created_by, timestamps, deleted_at`。

**处置动作类型（`quality_issue_actions.action_type`）：**

| 动作 | 落地方式 | 是否需评估验证 |
| --- | --- | --- |
| `add_or_update_kb_content` | 空间侧补录/更新文档（工单记录文档 ID/操作）；平台侧不代改内容 | 简单补录可人工确认；批量或高风险建议评估 |
| `reparse_document` / `rechunk_kb` | 空间 KB 重新解析/调整分块（沿用既有 KB 设置） | 是（通过评估集召回指标验证） |
| `adjust_retrieval_policy` | 生成策略变更单（检索参数/阈值/TopK/rerank 阈值）→ 评估验证 → 走 `platform_config_policies` 下发/锁定 | 是（强制） |
| `switch_model` | 调整空间默认模型槽位或平台开放模型（模型更换） | 是（生成对比任务） |
| `fix_query_strategy` | 查询改写/标签/同义词/知识标签补齐（若现有能力可配） | 是 |
| `ignore` / `accepted_gap` | 确认为知识缺口且暂不补录（如业务暂不覆盖），记录原因 | 否 |
| `revalidate_only` | 复测验证问题是否仍存在 | 否 |

每个动作记录 `detail JSON`、操作者、关联 `policy_id`（若涉及策略）与 `evaluation_task_id`（若涉及评估）、`result_summary`；工单关闭时写审计。

### 5.8 评估闭环（S26：把现有评估升级为可回归的资产）

**现状：** `service/evaluation.go` 内存存储、固定读取 `./dataset/samples/*.parquet`、无表、无前端、无对比；指标结构已有（`types/evaluation.go:55-80`：Retrieval Precision/Recall/NDCG3/NDCG10/MRR/MAP；Generation BLEU1/2/4、ROUGE1/2/L）。路由 `POST/GET /api/v1/evaluation`（Admin+，`routes_infra.go:95-101`）。

**升级设计：**

1. **数据集与用例落库**：`evaluation_datasets`（平台级，`tenant_id=0`；是否允许空间级数据集见 Q11）+ `evaluation_cases`（query、期望答案、golden chunk/document ID、golden KB、标签、来源：manual/feedback/issue）。版本：`version` 递增（数据集内容变更即新版本），或新增用例时版本自增（待确认）。
2. **任务异步执行**：`evaluation_tasks` 落库（状态/进度/参数/指标汇总），沿用现有异步执行形态但持久化；任务参数包含：数据集版本、目标空间 KB（隔离测试环境，见下）、对话模型、Embedding 模型、ReRank 模型、检索参数（topK/阈值/rerank 阈值）。
3. **结果落库**：`evaluation_case_results` 保存用例级检索命中与指标、生成指标、耗时；支持重跑与分页查看。
4. **回归对比**：`GET /admin/evaluation/tasks/:id/compare?baseline=<task_id>` 输出：指标汇总 delta（Recall/NDCG/MRR/MAP/BLEU/ROUGE）、按用例胜负、退化用例列表；UI 并排展示。用于「调参前 vs 调参后」「模型 A vs 模型 B」。
5. **隔离与安全**：现有评估会创建临时 KB 并清理（`evaluation.go:337-356` 语义），需确认评估对目标 KB 是否只读/隔离副本（Q11）；评估任务涉及模型调用 Token 成本，需配额/并发限制与任务审计；评估只能在平台后台进行（Admin+）。
6. **与质量治理衔接**：失败样本/点踩/工单可「加入评估集」成为用例（`source=feedback/issue`）；工单 `verifying` 触发的评估任务自动与基线对比；数据集版本与任务结果成为策略发布的依据。

### 5.9 策略调整与自进化闭环（S27）

```mermaid
flowchart LR
    A["线上问答 / 检索 / 反馈"] --> B["质量采集<br/>retrieval_traces · message_feedback · quality_metrics_daily"]
    B --> C["诊断与识别<br/>低质/无引用/兜底/反复追问/点踩"]
    C --> D["问题工单<br/>归因: 知识缺口 / 检索失败 / 过时 / 分块 / 模型 / 配置"]
    D --> E["处置<br/>补知识 · 重切分块 · 调检索参数 · 换模型"]
    E --> F["评估验证<br/>数据集 + 批量评估 + 版本回归对比"]
    F -->|"改善达标"| G["策略下发/锁定<br/>platform_config_policies · 空间生效"]
    F -->|"未改善"| E
    G --> A
    D --> H["样本回流评估集<br/>source=feedback/issue"]
    H --> F
    G --> I["审计与周期报告<br/>质量趋势 · Token 效率"]
```

**自进化四层含义（按落地难度递进）：**

1. **样本自动回流**：低质样本、反复追问、点踩 → 一键加入评估集（人工确认，避免脏样本污染）；评估集成为「已被证明的坑」的沉淀。
2. **策略变量化**：检索参数/模型槽位/分块默认以配置与策略形式存在（`retrieval` 块等），调整走「变更单 → 评估 → 发布 → 空间生效」，而不是改代码。
3. **变更可验证、可回滚**：策略变更单（`quality_policy_changes` 草案）记录 before/after、基线任务与验证任务；发布后可回滚；工单与变更双向关联；每次发布写审计。
4. **周期复盘**：按周/月生成质量与成本报告（空间/部门排行、改善/退化空间、Top 失败 query、知识缺口清单），驱动下一轮补知识与调参；必要时把「反复追问 Top 问题」自动生成工单候选（可选，待确认）。

**边界：** 一期不做自动改策略（避免误调）；所有发布均需人工确认（管理员/质量运营）；自动归因仅作初判。

### 5.10 Token 与质量结合的效率衡量

- 在现有 `GetOverviewEfficiency`（`service/admin_management.go:273-285`）基础上新增质量分母指标：**有效回答率**、**问题解决率**、**每有效回答 Token**、**未解决追问 Token 占比**（口径见 5.3，最终口径 Q10 确认）。
- 解释力示例（管理者视角）：某空间 Token 环比 +40% 但有效回答率下降、反复追问率上升 → 不是业务增长，而是检索/配置或知识缺口导致「重复消耗」，应触发质量排查与工单；反之 Token 增长而每有效回答 Token 下降、解决率提升 → 健康增长。
- 成本监控（草案，待确认）：按空间/部门设置 Token 月配额或告警阈值（`resource_usage_daily` 已具备按日 Token 聚合基础）；超限只告警还是限流待定，不在一期实现。

---

## 6. 技术方案（数据模型、接口、权限、页面草案）

> 本章全部为**草案级设计**：表名、字段名、接口路径、权限点字符串在实施前以第 8 章待确认项评审为准。所有锚点均与当前代码对齐；新增项标注「草案」。

### 6.1 设计约束（沿用项目基线与红线）

1. **分层**：`router → handler → application/service → application/repository`；跨租户只读聚合由 service 直持 `*gorm.DB` 只读事务（沿用 `admin_*.go`、`document_progress.go` 先例），批量查询 + 内存组装，禁止 N+1 / 循环查库 / Stream 内查库；不破坏业务 repository 的租户语义。
2. **迁移（模式 B）**：每条新表/字段同时写 PG（`migrations/versioned/`）与 SQLite（`migrations/sqlite/`）成对 `.up.sql` / `.down.sql`；当前 PG 最大 `000148_admin_management`、SQLite 最大 `000062_admin_management`，后续草案编号从 PG `000149+`、SQLite `000063+` 起（每期可拆多个迁移，具体编号实施时确定）；幂等 `IF NOT EXISTS`；主键/时间戳 `created_at/updated_at`（UTC）/逻辑删除 `deleted_at`（append-only 表除外）；索引覆盖查询；JSON 字段 PG `JSONB` / SQLite `TEXT`，查询沿用 `jsonText()` 双方言手法。
3. **配置落库**：策略、开关（自定义能力、质量采集开关等）全部落 `platform_config_policies` 或 `system_settings`，禁止 ENV 化；敏感值（模型凭据、反馈备注中的敏感信息）加密或脱敏，接口回显掩码。
4. **审计 best-effort**：治理写/工单处置/策略发布写 `audit_logs`，失败不阻断业务（`_ = Log` 先例）；异步动作 `actor_role=system`，无用户上下文不伪造 actor。
5. **响应脱敏**：后台/空间接口不返回模型 API Key、存储凭据、向量库连接串；质量样本中的用户消息内容按权限与脱敏策略返回（Q7）。
6. **契约同步**：新增/修改接口写 Swaggo 注解并执行 `make docs` 与 `make docs-check`；前端 `npm run type-check`、`npm run build`、`npm run check-i18n`（6 语言同步）。

### 6.2 数据模型草案

#### A. 现有表扩展（尽量小）

| 表 | 变更 | 说明 |
| --- | --- | --- |
| `platform_config_policies` | 复用，不新增列；扩展允许的 `config_key` 与 `value` 语义（应用层校验） | 新增 `retrieval`、`chathistory`、`websearch` 块（`AdminConfigKeys` 与 `kvKeyConfigKey` 同步扩展，后者从 3 块扩展到全部可锁块）；`model/skill/mcp` 的 `value` 增加 `allow_custom`、`allowed_types` 等开关字段（JSON 内约定，不建新列） |
| `models` | 复用 `platform_enabled`、`is_builtin`、`tenant_id`；不新增列（若做部门/空间级开放范围，见新表 `platform_capability_grants`） | 空间侧 DTO 增加 `source`、`platform_enabled`（计算字段） |
| `tenant_skill_catalog` / `tenant_skills` | 不改结构；若采用平台技能目录表，空间安装实例沿用 `tenant_skills`（可加 `source_catalog_id` 草案列，或由目录 installation 查询反推） | 见下方 `platform_skill_catalog` 方案与 Q1 |
| `messages` | 不强制变更（trace 表关联 `message_id`）；可选冗余 `citation_count INT DEFAULT 0` | 待确认；优先不改主表 |
| `datasets` 相关 | 新增表（见 B），不复用内存 `EvaluationTask` 类型 | 兼容 `types/evaluation.go` 指标结构 |
| 权限点种子表 `platform_permissions` | 插入新权限点（`ON CONFLICT DO NOTHING`）并授予平台角色 | 迁移成对 |

#### B. 新表草案（PG `000149+` / SQLite `000063+` 分段占位）

**1. `retrieval_traces`（S25，检索质量明细，append-only）**

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | 字符串/UUID | 主键 |
| `tenant_id` | BIGINT/INT | 空间 ID（索引） |
| `session_id` / `message_id` | 字符串，可空 | 关联会话与助手消息（IM/Agent/MCP 路径可能为空） |
| `request_id` | 字符串 | 关联请求日志 |
| `user_id` | 字符串，可空 | 提问用户 |
| `agent_id` / `model_id` / `rerank_model_id` / `embedding_model_id` | 字符串，可空 | 链路模型快照 |
| `query` / `rewrite_query` | TEXT | 原始 query 与改写 query |
| `intent` | 字符串，可空 | 来自管线 |
| `kb_ids` | JSON/TEXT | 检索范围 |
| `params` | JSON/TEXT | topK、vector/keyword/rerank 阈值、citation_enabled 等生效参数 |
| `hit_count` | INT | 候选命中数 |
| `candidates` | JSON/TEXT | topK 精简：`[{chunk_id, knowledge_id, vector_score, keyword_score, rerank_score, rank, cited}]` |
| `cited_chunk_ids` | JSON/TEXT | 被引用分块 ID |
| `truncated` | JSON/TEXT | 来自 `PipelineState.Truncation`（stage/candidates） |
| `has_citation` / `is_fallback` | BOOL | 回答是否带引用 / 是否兜底 |
| `prompt_tokens` / `completion_tokens` | INT | 来自 `messages.usage` |
| `retrieval_duration_ms` / `rerank_duration_ms` / `total_duration_ms` | INT | 阶段耗时（可用现值 + 新增采集） |
| `trace_id` | 字符串，可空 | Langfuse trace id（若启用） |
| `created_at` | timestamptz/TEXT | 索引 `(tenant_id, created_at)`、`(session_id)`、`(message_id)` |

> 存储权衡：候选只存 topK 精简 JSON，明细不单独建大表；保留期与采样见 Q7；必要时应按月分区或按保留期清理（实施期评估）。

**2. `message_feedback`（S25）**

`id, tenant_id, session_id, message_id, user_id, rating ENUM(up|down), reason_code, comment, created_at, updated_at`；唯一索引 `(message_id, user_id)`；索引 `(tenant_id, created_at)`、`(message_id)`。`reason_code` 枚举草案：`no_help`、`off_topic`、`outdated`、`not_found`、`wrong_citation`、`other`。

**3. `quality_metrics_daily`（S25，T+1 质量聚合，供概览/列表/排行）**

维度：`stat_date, tenant_id, kb_id, model_id`（`kb_id/model_id` 可为空=空间汇总；部门维度通过 `tenant_id → organization_tenant_members → organizations.department_id` 查询时关联，或另存 `department_id` 列，待确认 Q12）；指标列：`retrieval_requests, hit_requests, no_citation_answers, fallback_answers, feedback_up, feedback_down, followup_requests, effective_answers, total_tokens, unresolved_followup_tokens, retrieval_duration_ms_sum` 等；主键 `(stat_date, tenant_id, kb_id, model_id)`；由定时任务幂等重算（沿用 `AggregateUsage` delete-then-insert 模式）。**索引：(stat_date, tenant_id)**。

**4. `evaluation_datasets` / `evaluation_cases`（S26）**

- `evaluation_datasets`：`id, tenant_id(0=平台), name, description, version, case_count, created_by, created_at, updated_at, deleted_at`。
- `evaluation_cases`：`id, dataset_id, tenant_id, query, expected_answer, golden_chunk_ids JSON/TEXT, golden_kb_ids JSON/TEXT, tags JSON/TEXT, source ENUM(manual|feedback|issue), source_ref, created_by, created_at, updated_at, deleted_at`；索引 `(dataset_id)`、`(tenant_id)`。

**5. `evaluation_tasks` / `evaluation_case_results`（S26）**

- `evaluation_tasks`：`id, tenant_id, dataset_id, dataset_version, target_kb_ids JSON/TEXT, chat_model_id, embedding_model_id, rerank_model_id, retrieval_params JSON/TEXT, status, total, finished, metrics JSON/TEXT, error_message, created_by, started_at, finished_at, created_at`；索引 `(created_at)`、`(status)`。
- `evaluation_case_results`：`id, task_id, case_id, query, retrieved JSON/TEXT, metrics JSON/TEXT（precision/recall/ndcg3/ndcg10/mrr/map/bleu/rouge）, has_citation, latency_ms, created_at`；索引 `(task_id)`。

**6. `quality_issues` / `quality_issue_actions`（S27）**

- `quality_issues`：见 5.7 字段；状态 `open|triaged|fixing|verifying|resolved|closed|rejected`；索引 `(tenant_id, status)`、`(kb_id)`、`(created_at)`。
- `quality_issue_actions`：`id, issue_id, tenant_id, action_type, detail JSON/TEXT, policy_change_id, evaluation_task_id, result_summary, created_by, created_at`；索引 `(issue_id)`。

**7. `quality_policy_changes`（S27，策略变更单，待确认 Q14）**

`id, tenant_id(0=平台), config_key, scope_type, scope_id, before_value JSON/TEXT, after_value JSON/TEXT, baseline_task_id, verify_task_id, status ENUM(draft|verifying|passed|rejected|applied|rolled_back), applied_policy_id, rollback_of, created_by, created_at, applied_at`；索引 `(status)`、`(config_key, scope_id)`。**若确认一期不做变更单流程，则替代为直接写 `platform_config_policies` 并由审计记录前后值。**

**8. `platform_skill_catalog`（S22，平台技能目录，方案推荐独立表，Q1）**

`id, name, version, description, instructions, bundle_ref, bundle_sha256, enabled, installed_hint, created_by, created_at, updated_at, deleted_at`；唯一 `(name, version)`。开放范围一期为全平台（`enabled=true`）；如需部门/空间级见 `platform_capability_grants`。空间安装写 `tenant_skills`（建议加 `source_catalog_id` 草案列或由 `tenant_skill_catalog.source_ref` 关联）。

**9. `platform_capability_grants`（S22 可选，仅当确认需要部门/空间级开放范围，Q2）**

`id, capability_type ENUM(model|skill|mcp), capability_id, scope_type ENUM(department|tenant), scope_id, granted_by, created_at, deleted_at`；唯一 `(capability_type, capability_id, scope_type, scope_id)`。为空/无记录语义=全平台开放（与 `platform_enabled` 配合）。

#### C. 迁移分期草案（编号占位，实施时确定）

| 期 | PG（versioned） | SQLite | 内容 |
| --- | --- | --- | --- |
| S22 | `000149_capability_open_policy` | `000063_capability_open_policy` | 新权限点种子；`platform_skill_catalog`（+可选 `platform_capability_grants`）；`tenant_skills` 可选来源列 |
| S25 | `000150_quality_observability` | `000064_quality_observability` | `retrieval_traces`、`message_feedback`、`quality_metrics_daily` |
| S26 | `000151_evaluation_persistence` | `000065_evaluation_persistence` | `evaluation_datasets`、`evaluation_cases`、`evaluation_tasks`、`evaluation_case_results` |
| S27 | `000152_quality_issues` | `000066_quality_issues` | `quality_issues`、`quality_issue_actions`、`quality_policy_changes`；新权限点种子 |

### 6.3 接口清单草案

> 前缀：后台 `/api/v1/admin`（平台权限点守卫）；空间 `/api/v1/tenant`、`/api/v1/models`、`/api/v1/skills`、`/api/v1/messages`；超管旧接口 `/api/v1/system/admin` 保留双轨兼容。所有列表接口支持分页、筛选与批量补全名称。

**S22 能力开放与策略**

| 方法 & 路径 | 权限点 | 说明 |
| --- | --- | --- |
| `GET /api/v1/admin/skill-catalog` | `admin.skill.read` | 平台技能目录列表（筛选/分页） |
| `POST /api/v1/admin/skill-catalog`、`PUT /api/v1/admin/skill-catalog/:id`、`DELETE /api/v1/admin/skill-catalog/:id` | `admin.skill.write` | 新建/编辑/删除（软删或停用）平台技能目录项 |
| `PUT /api/v1/admin/skill-catalog/:id/status` | `admin.skill.write` | 上架/下架 |
| `GET /api/v1/admin/skills` | `admin.skill.read` | 扩展返回 `source`（platform/workspace）、`catalog_id`、`enabled` |
| `PUT /api/v1/admin/policies`、`DELETE /api/v1/admin/policies/:id` | `admin.policy.write` | 扩展支持 `retrieval/chathistory/websearch` 块、`model/skill/mcp` 块内的 `allow_custom` 等值 |
| `GET /api/v1/admin/tenants/:id/effective-config` | `admin.policy.read` | 返回生效值与来源（已有 `sources` 字段可复用/扩展） |
| `GET /api/v1/tenant/config-locks` | 任意空间成员（现状） | 扩展返回每块 `sources`、`features`（如 `model_custom_allowed`、`skill_custom_allowed`）与 `values` |
| `PUT /api/v1/tenants/kv/:key` | 空间 Admin（既有） | 锁定中间件 `kvKeyConfigKey` 扩展覆盖全部可锁块；`retrieval-config` 等接入 |
| `GET /api/v1/models` 等空间模型接口 | 空间成员/Admin | `ModelResponse` 增加 `source`、`platform_enabled`（不返回凭据） |
| `POST /api/v1/models`（自定义模型） | 空间 Admin（既有） | 增加平台策略校验：`model.allow_custom=false` → 403（携带策略原因） |
| `GET /api/v1/skills`（或 `GET /api/v1/skills/catalog`） | 空间成员/Admin | 返回平台开放技能与空间技能来源区分；`POST /api/v1/skills/platform/:id/install`（草案）安装平台技能；`POST /api/v1/skills/catalog` 受 `skill.allow_custom` 校验 |
| 治理写收敛（草案）：`POST /api/v1/admin/tenants/:id/{suspend,resume,quota,category,maintainers}`、`DELETE /api/v1/admin/shares/:kind/:id`、`POST /api/v1/admin/bindings/agents/:id/repair`、`POST /api/v1/admin/channels/:kind/:id/toggle` | `admin.tenant.write` / `admin.binding.write` | 承接 `/system/admin` 既有能力；`/system/admin` 保留兼容 |
| 模型开放范围（可选，Q2）：`PUT /api/v1/admin/models/:id/open` 扩展 body `{enabled, scope_type, scope_ids}` | `admin.model.write` | 一期仅 `enabled`（全平台）；扩展时写 `platform_capability_grants` |

**S23 前台（以复用/读取为主，无新增后端接口，除 config-locks 扩展与模型/技能来源字段）**

- 新增 `frontend/src/stores/tenantConfigLocks.ts` + `frontend/src/composables/useTenantConfigLocks.ts`（见 3.5）。
- `Settings.vue` 导航重构、各设置组件按锁定/来源/开关渲染；移除系统管理组。

**S24 空间列表与详情**

| 方法 & 路径 | 权限点 | 说明 |
| --- | --- | --- |
| `GET /api/v1/admin/tenants` | `admin.workspace.read`（或 `admin.tenant.read`，Q13） | 扩展返回：`member_count`、`model_custom_count`、`session_count`、`token_count`（周期）、`quality_summary`、`risk_flags[]`、`last_active_at`、`custom_allowed`；批量聚合 |
| `GET /api/v1/admin/tenants/:id` | `admin.workspace.read` | 概要聚合：基础信息 + 产物计数 + 质量摘要 + 风险 + 生效策略摘要 |
| `GET /api/v1/admin/tenants/:id/artifacts` | `admin.workspace.read` | `tab` 参数分页：`knowledge_bases|agents|skills|models|sessions|artifacts|members|usage|quality|policies|audit`；各 Tab 批量补全展示字段；不返回凭据 |

**S25 质量采集与报表**

| 方法 & 路径 | 权限点 | 说明 |
| --- | --- | --- |
| `POST /api/v1/messages/:id/feedback` | 空间成员（本人） | 点赞/点踩 + `reason_code` + `comment`；幂等 upsert（按 `message_id + user_id`）；校验消息可见性 |
| `DELETE /api/v1/messages/:id/feedback` | 空间成员（本人） | 撤销自己的反馈（可选） |
| `GET /api/v1/admin/quality/overview` | `admin.quality.read` | `days`、`group_by=tenant|department|kb|model`；KPI + 趋势 + 排行；数据来自 `quality_metrics_daily` |
| `GET /api/v1/admin/quality/traces` | `admin.quality.read` | 过滤：`tenant_id`、`kb_id`、`model_id`、`signal`（`no_hit|no_citation|fallback|topk_truncated|low_rerank|followup|downvote`）、`start/end`、`page/page_size` |
| `GET /api/v1/admin/quality/traces/:id` | `admin.quality.read` | 详情：query/改写/参数/候选分块与分数/引用/回答摘要/反馈/trace_id |
| `GET /api/v1/admin/quality/feedback/summary` | `admin.quality.read` | 原因分布、按维度聚合 |
| `GET /api/v1/admin/quality/followups` | `admin.quality.read` | 反复追问聚合列表（或并入 traces 的 `signal=followup`） |
| `GET /api/v1/tenant/quality/overview`（可选，Q13） | 空间 Admin/成员只读 | 空间只读看本空间质量摘要与样本（脱敏；是否开放待确认） |

**S26 评估**

| 方法 & 路径 | 权限点 | 说明 |
| --- | --- | --- |
| `GET/POST /api/v1/admin/evaluation/datasets`、`GET/PUT/DELETE /api/v1/admin/evaluation/datasets/:id` | `admin.eval.read/write` | 数据集 CRUD（含版本） |
| `GET/POST /api/v1/admin/evaluation/datasets/:id/cases`、`DELETE /api/v1/admin/evaluation/cases/:id` | `admin.eval.read/write` | 用例 CRUD；支持从 trace/工单带入预填 |
| `POST /api/v1/admin/evaluation/tasks`、`GET /api/v1/admin/evaluation/tasks`、`GET /api/v1/admin/evaluation/tasks/:id`、`POST /api/v1/admin/evaluation/tasks/:id/cancel` | `admin.eval.read/write` | 发起/查询/取消批量评估；异步执行并落库 |
| `GET /api/v1/admin/evaluation/tasks/:id/compare?baseline=<task_id>` | `admin.eval.read` | 与基线任务对比：指标 delta、按用例胜负、退化用例列表 |
| `POST/GET /api/v1/evaluation`（既有） | 空间 Admin+（既有） | 保留兼容，内部切换到持久化评估实现（或逐步废弃，待确认） |

**S27 工单与策略验证**

| 方法 & 路径 | 权限点 | 说明 |
| --- | --- | --- |
| `GET/POST /api/v1/admin/quality/issues`、`GET/PUT /api/v1/admin/quality/issues/:id` | `admin.quality.read/write` | 工单列表/创建/详情/更新（认领、指派、状态、归因类型） |
| `POST /api/v1/admin/quality/issues/:id/actions` | `admin.quality.write` | 记录处置动作（补知识/重切/调参/换模型/忽略），可关联策略变更单与评估任务 |
| `POST /api/v1/admin/quality/issues/:id/verify` | `admin.quality.write` | 发起/关联评估任务验证，回写工单验证结论与状态 |
| `POST /api/v1/admin/quality/policy-changes`、`GET /api/v1/admin/quality/policy-changes`、`POST /api/v1/admin/quality/policy-changes/:id/{verify,apply,rollback}` | `admin.policy.write`（或 `admin.quality.write`，Q13） | 策略变更单：草稿 → 评估验证 → 发布（写入 `platform_config_policies` / 生效）→ 回滚；写审计（若 Q14 不做变更单则废弃） |

### 6.4 权限点草案与路由收敛

| 权限点（草案） | 用途 | 授予角色（草案） |
| --- | --- | --- |
| `admin.workspace.read` | 空间列表/详情/产物聚合（含成员、用量、质量摘要） | `platform_super_admin`、`platform_operator`、`platform_auditor` |
| `admin.quality.read` | 质量概览、失败样本、反馈、工单只读 | 同上 + `platform_auditor` |
| `admin.quality.write` | 工单、处置动作、验证 | `platform_super_admin`、`platform_operator` |
| `admin.eval.read` | 评估数据集/任务只读 | 同上三角色 |
| `admin.eval.write` | 数据集/用例/评估任务写 | `platform_super_admin`、`platform_operator` |

- 复用既有权限点：`admin.model.write`（模型目录/开放/凭据）、`admin.skill.write`（平台技能目录、空间技能治理）、`admin.policy.write`（策略下发/锁定/变更单发布）、`admin.tenant.write`（空间治理写）、`admin.binding.write`（共享撤销/绑定修复/渠道启停）、`admin.setting.write`、`admin.audit.read`、`admin.resource.read`。
- `PermAdmin*` 常量与 `platform_permissions` 种子迁移逐字一致（既有硬约束）；新权限点写入 S22/S27 迁移种子，`ON CONFLICT DO NOTHING` 幂等。
- `/admin` 子路由 `meta` 增加 `permission` 字段并与 `AdminLayout.vue` `navItems[].permission` 同源；前端无权限隐藏 + 路由守卫跳转首个可达项；后端仍逐条路由校验。
- 空间侧：`POST /api/v1/messages/:id/feedback` 为普通成员可用（按会话可见性校验）；`GET /api/v1/tenant/quality/*` 若开放则需空间 Admin+（Q13）。

### 6.5 后台页面与路由清单

| 路由 | 页面文件（`frontend/src/views/admin/`） | 状态 | 说明 |
| --- | --- | --- | --- |
| `/admin/overview` | `AdminOverview.vue` | 扩展 | 质量 KPI 摘要卡（S25 后） |
| `/admin/tenants` | `AdminTenants.vue` | 升级 | 列表字段扩展、筛选/风险/质量摘要 |
| `/admin/tenants/:id` | `AdminTenantDetail.vue`（新） | **新增 (S24)** | 10 Tab 详情，Tab 组件按需拆分到 `views/admin/components/tenant/` |
| `/admin/skills`、`/admin/skill-catalog` | `AdminSkills.vue` + Tab / `AdminSkillCatalog.vue`（新） | 扩展/新增 (S22) | 平台技能目录上架/下架/范围 |
| `/admin/models` | `AdminModels.vue` | 扩展 (S22) | 开放状态/范围/来源 |
| `/admin/policies` | `AdminPolicies.vue` | 扩展 (S22) | 全量可锁块、`allow_custom` 开关、检索策略块、生效预览 |
| `/admin/quality` | `AdminQualityOverview.vue`（新） | **新增 (S25)** | 概览 KPI/趋势/归因/指标定义抽屉 |
| `/admin/quality/samples` | `AdminQualitySamples.vue`（新） | **新增 (S25)** | 失败样本列表与详情抽屉 |
| `/admin/quality/feedback` | `AdminQualityFeedback.vue`（新） | **新增 (S25)** | 反馈分布与样本 |
| `/admin/evaluation/datasets`、`/admin/evaluation/tasks` | `AdminEvalDatasets.vue`、`AdminEvalTasks.vue`（新） | **新增 (S26)** | 数据集/用例 CRUD、任务、对比视图 |
| `/admin/quality/issues` | `AdminQualityIssues.vue`（新） | **新增 (S27)** | 工单列表/详情/处置/验证 |
| 其余既有页面 | `AdminLayout.vue` 等 | 调整菜单 | 新增一级分组「空间与产物」「质量与评估」；「空间管理」迁出「身份与组织」 |

### 6.6 前端 API、i18n 与测试

- API：在 `frontend/src/api/admin/index.ts` 延续追加或按域拆分 `api/admin/quality.ts`、`api/admin/evaluation.ts`、`api/admin/workspace.ts`（与既有 `api/admin/index.ts` 导出一致）；空间侧模型/技能接口扩展响应类型；消息反馈接口放入 `api/chat` 或 `api/message` 对应模块（按现有代码组织）。
- i18n：`frontend/src/i18n/locales/{zh-CN,zh-TW,en-US,ja-JP,ko-KR,ru-RU}/admin.ts` 及 settings/chat 相关文件新增文案；执行 `npm run check-i18n`。
- 测试：后端沿用 `go-sqlmock`/SQLite 内存库集成测试模板（`handler/system_user_list_test.go` 模式）覆盖权限点 403、租户隔离、批量聚合正确性、反馈幂等、评估对比计算、策略锁 409；前端 `tsx --test` 覆盖锁定 composable、来源分组、菜单权限过滤。

### 6.7 不变量

1. 既有业务 API 租户隔离、RBAC、API Key 默认拒绝行为不变（现有测试全绿）。
2. 平台开放与锁定由服务端强制；前端隐藏只是体验优化。
3. 管理后台与质量样本响应不含凭据/连接串；质量样本按 Q7 脱敏。
4. 采样/质量采集 best-effort，不阻断回答与 SSE；不阻塞检索主链路（异步）。
5. 新增路由均在 `/api/v1/admin` 权限点组或既有空间权限组内；`/system/admin` 双轨兼容期内行为不变。
6. 索引与批量查询：列表接口无 N+1、无循环查库；明细大表查询必须分页。

---

## 7. 分期实施路线（S22 起）

### 7.1 总览

| 期 | 主题 | 依赖 | 核心交付 | 迁移（草案编号） |
| --- | --- | --- | --- | --- |
| S22 | 能力归属与开放锁定底座 | 无 | 平台技能目录、来源字段、自定义开关、策略块扩展、`config-locks` 扩展、权限点种子、`/admin` 写路由收敛 | PG `000149` / SQLite `000063` |
| S23 | 前台三层重构与只读呈现 | S22 接口 | 设置导航重构、平台开放只读分组、自定义入口、逐字段锁定置灰、平台服务只读、移除系统管理组 | 无 |
| S24 | 后台 Workspace 列表与详情产物全景 | S22（权限点） | 空间列表增强、空间详情 10 Tab、产物聚合接口、菜单新增「空间与产物」 | 无（只读聚合；索引视需要可加） |
| S25 | 检索质量采集与质量报表 | S24（空间维度） | 检索 trace、反馈、引用标记落库；质量日聚合；质量概览/失败样本/反馈页；回答气泡反馈按钮；采集开关 | PG `000150` / SQLite `000064` |
| S26 | 评估落库与版本回归 | S25（样本回流） | 数据集/用例/任务/结果落库；批量评估；版本对比；后台页面；旧接口兼容 | PG `000151` / SQLite `000065` |
| S27 | 质量问题工单与策略验证闭环 | S25/S26 | 工单、处置动作、验证、策略变更单（Q14）、发布/回滚、审计、质量趋势与效率口径 | PG `000152` / SQLite `000066` |
| S28（可选） | 能力目录（方案 B）与增强 | S22/S27 | 独立能力目录/市场、部门/空间级开放范围（`grants`）、MCP 平台目录、首 Token 延迟采集、通知与 SLA、自动归因增强 | 待评估 |

> 并行度：S22 后端与 S23 前端可部分并行（S23 依赖 S22 的 DTO 与 `config-locks` 扩展定稿）；S24 可与 S25 后端并行（S25 采集不依赖 S24 页面，仅复用空间维度）；S26 前端依赖 S26 后端接口；S27 依赖 S25/S26 数据与页面。
> 每期不引入未确认依赖；单期改动面以「最小可交付 + 可回滚」为原则；执行顺序遵循后端接线文件（`router`、`container`）串行合入的既有约定。

### 7.2 S22 能力归属与开放锁定底座

**范围：**

1. 数据：平台技能目录表（推荐独立表 `platform_skill_catalog`，Q1）；S22 迁移种子新权限点（`admin.workspace.read`、`admin.quality.read/write`、`admin.eval.read/write`，字符串与 `PermAdmin*` 常量逐字一致）；如 Q2 确认需部门/空间级范围则建 `platform_capability_grants`。
2. 后端：
   - 平台技能目录 CRUD + 上架/下架；空间侧平台技能列表/安装；
   - `GET /api/v1/models` 等响应增加 `source`、`platform_enabled`；平台模型开放范围（若 Q2 做）；
   - 自定义开关：`model/skill/mcp` 策略块 `allow_custom`（及可选 `allowed_types`），空间写接口校验（403 + 原因）；
   - 策略块扩展：`AdminConfigKeys` 与 `kvKeyConfigKey` 支持 `retrieval`、`chathistory`、`websearch`（Q6）；`config-locks` 返回 `sources` 与 `features`；
   - `/api/v1/admin` 承接既有治理写（`admin.tenant.write`/`admin.binding.write`/`admin.resource.write`/`admin.setting.write`），`/system/admin` 保留兼容；
   - 模型/技能目录治理写审计动作补齐；`/admin` 路由组权限点校验全覆盖。
3. 前端（后台）：`AdminPolicies.vue`（新增块、开关、来源预览）、`AdminModels.vue`（开放状态/范围）、`AdminSkills.vue`（来源列）+ 平台技能目录页/Tab、`/admin` 路由 `meta.permission` 与守卫、菜单调整（新增「空间与产物」「质量与评估」分组占位可由 S24/S25 填充）。
4. 门禁：迁移双库成对校验、Swagger 同步（`make docs`/`docs-check`）、Go 测试、前端测试与构建、i18n 校验。

**验收标准：**

- 平台技能上架（启用）后，空间侧技能页可见并可安装，且无编辑/删除/改定义入口；下架后不可新安装（已安装实例行为按 Q4 实现）。
- 空间开启自定义（默认）时可新建自定义模型/技能；`allow_custom=false` 时前端隐藏入口且后端写接口返回 403 并带原因。
- 平台对 `retrieval-config` 字段锁定后，空间 `PUT /api/v1/tenants/kv/retrieval-config` 修改该字段返回 409；`GET /api/v1/tenant/config-locks` 返回该块的 `sources` 与 `features`。
- `/admin` 治理写（冻结/配额/分类/共享撤销/绑定修复/渠道启停）按新权限点校验 403/200；`/system/admin` 兼容旧测试全绿。
- 既有测试（RBAC/租户隔离/API Key）全绿；新测试覆盖权限点、开关、来源字段。

**回滚：** 回滚迁移 down + 接口开关可隐藏新入口；`/system/admin` 双轨保证即使回滚 `/admin` 路由也不阻断运营。

### 7.3 S23 前台三层重构与只读呈现

**范围（纯前端为主 + 少量后端读取）：**

1. `Settings.vue`：按 3.1 重排 `navGroups`（个人 / 空间 / 空间能力 / 空间运行策略 / 发布集成 / 平台服务只读），移除系统管理组（仅超管可显示跳转 `/admin` 入口），补齐 `skills/mcp/retrieval` 主入口；`settingsAccess.ts` 最小角色表同步更新（基础设施只读页为 viewer）。
2. 新增 `stores/tenantConfigLocks.ts` + `composables/useTenantConfigLocks.ts`：进入设置/切换空间拉取一次；提供锁定/来源/特性开关；409 刷新。
3. `ModelSettings.vue`：平台开放（只读、来源锁标）与空间自定义分组；自定义入口按 `model.allow_custom`；平台已下架项历史引用提示；默认槽位候选过滤（与 `DefaultSettings.vue` 联动）。
4. `SkillSettings.vue`：平台开放技能目录分组 + 安装/启用；空间自定义分组；自建受 `skill.allow_custom`；缺失依赖提示。
5. 各空间运行策略页（默认配置、记忆、助手空间配置、消息管理、联网搜索、沙箱、检索配置）：锁定字段置灰 + 锁标 + 来源提示 + 整块锁定横幅；平台下发默认值预填与「平台默认」标签。
6. 平台服务只读页（向量库/存储/解析引擎/Ollama/WeKnora Cloud）：替换编辑表单为只读状态卡（「由平台统一提供」）；过渡期用策略锁定兼容旧数据。
7. 发布集成页：渠道被平台关闭/配额耗尽时的禁用与提示。
8. i18n 6 语言同步。

**验收标准：**

- 空间 Admin 视角：平台开放模型在模型页只读且无编辑/删除/凭据按钮；自定义模型可增删改；锁字段与整块锁定表现与 `config-locks` 一致；保存被锁字段收到 409 时刷新并标红提示。
- 普通成员：仅个人设置可写；平台服务只读页可看不可改；无权限 section 仍走 `role-denied` 兜底。
- 平台服务只读页不再出现向量库/存储/解析引擎/Ollama/WeKnora Cloud 的可编辑入口（或仅超管可见跳转）。
- 前端门禁通过：`npm test`、`npm run type-check`、`npm run build`、`npm run check-i18n`；新增锁定 composable 与分组测试。

**回滚：** 前端特性开关（按发布版本回滚）或 Git revert；不改数据库。

### 7.4 S24 后台 Workspace 列表与详情产物全景

**范围：**

1. 后端：
   - `GET /api/v1/admin/tenants` 扩展字段 + 批量聚合（成员数、自定义模型数、周期会话/Token、质量摘要（S25 前返回「未采集」标记）、风险标记、最近活跃、自定义开关状态）；
   - `GET /api/v1/admin/tenants/:id` 概要聚合；
   - `GET /api/v1/admin/tenants/:id/artifacts?tab=...` 分 Tab 分页接口（10 Tab，见 4.3）；各 Tab 批量补全名称，禁止逐行查库；
   - 复用既有治理写（冻结/恢复/配额/分类/维护者、共享撤销、绑定修复、渠道启停），必要时迁至 `/admin`。
2. 前端：`AdminTenants.vue` 升级（筛选/排序/风险标记/质量摘要占位/行操作）；新增 `AdminTenantDetail.vue` + 子组件（按 Tab 拆分）；路由 `/admin/tenants/:id`；菜单分组调整落地；i18n。
3. 门禁与测试：SQLite 内存库集成测试覆盖权限 403、列表批量聚合字段、详情 Tab 分页、响应脱敏（无凭据/密钥）。

**验收标准：**

- 空间列表一次请求返回全部计数与摘要（测试断言无 N+1：查询次数固定，不随空间数增长）；列表可按分类/状态/风险筛选与排序。
- 详情页 10 个 Tab 均可打开并分页；知识库/智能体/技能/模型/成员/用量/审计数据与既有治理页一致；不返回任何凭据、连接串、API Key。
- 无 `admin.workspace.read`（或约定权限）的用户访问返回 403 且前端不展示菜单入口。
- 质量 Tab 在 S25 未上线前显示「质量数据待采集」空状态，不报错。

**回滚：** 新页面与接口可单独 revert；旧 `/admin/tenants` 字段仅新增不删除，不影响旧前端。

### 7.5 S25 检索质量采集与质量报表

**范围：**

1. 迁移：`retrieval_traces`、`message_feedback`、`quality_metrics_daily`（PG `000150` / SQLite `000064` 草案）。
2. 后端采集：
   - `chat_pipeline`（检索/重排/过滤完成后）收集 trace 字段（使用 `PipelineState` 与 `RetrievalTruncation`，`types/chat_manage.go:200-242`）；在 `session_knowledge_qa.go` / Agent 路径回答完成后**异步 best-effort**写入；IM/MCP 路径能采集则采集（缺失字段允许为空，Q7）。
   - 引用标记：从 `messages.knowledge_references` 与候选分块映射 `cited_chunk_ids` / `has_citation`。
   - 反馈接口 `POST/DELETE /api/v1/messages/:id/feedback`（幂等、可见性校验、原因码枚举）。
   - 质量日聚合任务（复用 scheduler，幂等重算 `quality_metrics_daily`，含反复追问聚合，阈值 Q9）。
   - 采集开关（落库配置，默认开启，Q7）。
3. 后端接口：`/admin/quality/overview`、`/traces`、`/traces/:id`、`/feedback/summary`、`/followups`（可并入 traces）；空间侧只读接口按 Q13。
4. 前端：
   - 回答气泡操作区加赞/踩 + 原因码 + 备注（`botmsg.vue:85-87` 旁；反馈状态回显、可修改/撤销）；
   - 后台 `AdminQualityOverview.vue`、`AdminQualitySamples.vue`、`AdminQualityFeedback.vue`；`AdminOverview.vue` 增加质量 KPI 摘要；`AdminTenantDetail.vue` 质量 Tab 接入真实数据；指标定义抽屉。
5. 测试：trace 写入字段完整性、采集失败不阻断回答（注入错误测试）、反馈幂等、聚合幂等与口径、权限与脱敏。

**验收标准：**

- 一次 RAG 问答应在 `retrieval_traces` 落一行（含 query、生效参数、候选分块与分数、是否引用、Token、耗时、关联 message/session）；`message_feedback` 可 upsert 一条反馈。
- 后台质量概览可按日展示命中率、空召回率、无引用率、兜底率、点踩率、反复追问率，并可按空间/部门/KB/模型归因；失败样本可按信号筛选与打开详情；指标定义可查看「口径 + 数据来源」。
- 采集写入失败时回答仍正常完成（日志有失败计数），不阻塞 SSE。
- 撤回/删除消息或空间删除后，相关反馈与样本按保留策略处理（Q7）。

**回滚：** 迁移 down 可删表；采集开关关闭即可停止写入；反馈按钮前端可回滚隐藏。

### 7.6 S26 评估落库与版本回归

**范围：**

1. 迁移：`evaluation_datasets`、`evaluation_cases`、`evaluation_tasks`、`evaluation_case_results`（PG `000151` / SQLite `000065` 草案）。
2. 后端：
   - 评估服务改为持久化（保留既有指标计算逻辑与指标结构 `types/evaluation.go:55-80`）；任务状态/进度落库；异步执行 + 取消；
   - 数据集/用例 CRUD（版本递增策略；支持从 trace/工单预填；导入既有 `dataset/samples` 作为种子）；
   - 对比接口：同数据集两任务指标 delta、用例胜负、退化列表；
   - 旧 `POST/GET /api/v1/evaluation` 兼容（内部走持久化实现或标记废弃策略，Q11）；
   - 评估执行隔离与配额（Q11）：目标 KB 只读/副本、并发与 Token 限制。
3. 前端：`AdminEvalDatasets.vue`（数据集/用例表格 + 编辑抽屉 + 从样本带入）、`AdminEvalTasks.vue`（任务列表、详情、指标对比可视化）；菜单与权限。
4. 测试：持久化重启不丢、对比指标计算正确（构造已知数据断言）、任务取消、权限点。

**验收标准：**

- 评估任务创建后异步执行并落库，服务重启后任务与结果仍可查；取消后状态为 cancelled。
- 同一数据集两个任务（不同模型或不同检索参数）可对比，输出每个指标的 delta、获胜/退化用例清单。
- 失败样本/工单可「加入评估集」生成用例（`source=feedback|issue`）。
- 权限：仅 `admin.eval.read/write` 可访问；响应不含凭据；评估 Token/并发有上限配置（落库）。

**回滚：** 迁移 down；旧评估路径保留则回滚不影响既有能力。

### 7.7 S27 质量问题工单与策略验证闭环

**范围：**

1. 迁移：`quality_issues`、`quality_issue_actions`、`quality_policy_changes`（Q14 确认后；PG `000152` / SQLite `000066` 草案）。
2. 后端：
   - 工单 CRUD、状态机、认领/指派、处置动作记录、验证（关联评估任务并回写结论）；
   - 自动候选生成（规则：低质/反复追问/点踩聚合成候选，供人工建单；可配置关闭）；
   - 策略变更单：草稿 → 验证（评估任务）→ 发布（写 `platform_config_policies`）→ 回滚；写审计动作；
   - 效率口径扩展：`GetOverviewEfficiency` / 质量聚合增加有效回答率、问题解决率、每有效回答 Token、未解决追问 Token 占比（口径 Q10）；
   - 通知（可选）：空间管理员收到工单通知（`notifications`），Q12；
   - 周期报告接口/导出（可选）。
3. 前端：`AdminQualityIssues.vue`（列表、看板可选、详情：关联样本、动作时间线、验证结果）、策略变更单入口（可从评估对比页/工单发起）、质量概览增加「改善/退化」标记；菜单与权限。
4. 测试：状态机流转、权限、策略发布对空间生效（`effective-config`/`config-locks` 变化）、回滚恢复原值、审计动作记录、评估验证回写。

**验收标准：**

- 从失败样本建工单 → 归因 → 认领 → 处置（如调整检索阈值生成变更单）→ 发起评估验证 → 改善达标 → 发布策略 → 空间侧 `config-locks`/生效值变化 → 工单关闭，全链路可走通并有审计记录。
- 验证未达标时工单回到 `fixing`，可再次调整；策略发布后可回滚到原值。
- 概览可看到质量 KPI 与「每有效回答 Token」「问题解决率」，且指标定义与数据来源可查。
- 所有门禁通过；空间业务接口隔离行为不变。

**回滚：** 迁移 down；策略变更单未发布不影响现有策略；已发布策略可按变更单回滚（审计留痕）。

### 7.8 S28（可选，不在本次承诺范围）

- 独立能力目录（方案 B）：把各空间设置内的只读汇总升级为目录页 + 启用关系；部门/空间级开放范围（`platform_capability_grants` 生效）；MCP 平台目录。
- 质量运营增强：首 Token 延迟采集、实时指标（非 T+1）、自动归因增强、工单 SLA 与通知渠道（飞书/邮件）、服务端异常告警。
- 成本治理：Token 配额告警/限流。

---

## 8. 风险、性能与待确认假设

### 8.1 风险与缓解

| 风险 | 影响 | 缓解 |
| --- | --- | --- |
| 质量明细表膨胀（`retrieval_traces`） | 存储与查询压力 | 候选仅存 topK 精简 JSON；按 Q7 设置保留期（如 90/180 天）与采样率；索引 `(tenant_id, created_at)`；必要时按时间清理/分区（实施期评估） |
| 采集影响回答主链路 | 延迟、SSE 中断 | 异步批量写入、best-effort 失败不阻断；失败计数日志；采集开关可随时关闭 |
| 评估成本（模型调用 Token/费用） | 评估任务成本不可控 | 评估任务上限/并发限制/时间窗；单用例 Token 记录；仅在平台后台发起；Q11 明确预算与隔离方式 |
| 跨租户聚合性能 | 空间列表/详情慢 | 批量 GROUP BY + 预聚合表 + 索引；禁止 N+1；分页；明细大表不做列表实时聚合 |
| 自动归因/反复追问误判 | 工单噪音、误调参 | 阈值可配（Q9）；自动归因仅作初判；工单必须人工确认；样本回流评估集人工把关 |
| 平台锁定过严影响空间效率 | 空间管理员无法调整导致体验下降 | 只锁需要统一的字段；提供来源与原因；变更可申请/回滚；默认未锁定字段可覆盖 |
| 权限/脱敏疏漏 | 越权看到其他空间内容或凭据 | 新接口逐条权限点校验；后台/质量样本返回脱敏字段；沿用并扩展安全测试（`internal/router/*security*_test.go`、`*_scope_test.go`） |
| 迁移双库不一致 | PG/SQLite 行为分叉 | 成对 up/down；双方言测试（SQLite 内存库集成 + PG 迁移校验）；`jsonText()` 先例 |
| 基础设施收归平台的兼容性 | 既有空间配置失效、空间管理困惑 | S23 过渡期保留原 section 的只读展示 + 策略锁定；后台提供对应维护入口；迁移说明文档与发布说明同步 |
| 双轨路由收敛回归 | 旧调用方（脚本/旧前端）失效 | `/system/admin` 兼容期保留；契约测试覆盖；前端灰度切 `/admin` |

### 8.2 性能与容量要点

- 列表/概览一律走批量聚合与预聚合表（`quality_metrics_daily`、`resource_usage_daily`）；明细（traces/issues/cases）分页并限制 `page_size` 上限。
- 索引草案：`retrieval_traces(tenant_id, created_at)`、`(session_id)`、`(message_id)`；`message_feedback(message_id, user_id)` 唯一、`(tenant_id, created_at)`；`quality_metrics_daily(stat_date, tenant_id)`；`quality_issues(tenant_id, status)`、`(created_at)`；`evaluation_case_results(task_id)`。
- 异步任务（聚合、评估、工单候选）走既有 Asynq/内存队列调度模式（Lite 模式兼容需评估），幂等重算（delete-then-insert 先例）。
- 质量聚合与用量聚合类似，默认 T+1；需要「近 24 小时实时」作为后续可选（S28）。

### 8.3 安全与隐私要点

- 凭据：模型 API Key、存储/向量库/搜索引擎密钥加密存储（复用 `internal/application/service/credential` 或加密字段），接口只回显掩码；后台/质量接口不返回连接串。
- 质量样本：会话 query/回答内容属于用户数据；后台权限点控制 + 字段脱敏（如用户标识脱敏、内容按 Q7 决定明文/摘要）；导出功能需要单独权限或脱敏导出（Q7）。
- 审计：能力开放/关闭、策略下发/锁定/发布/回滚、空间冻结/恢复、工单处置、评估任务创建全部写 `audit_logs`（best-effort，actor 真实，异步用 system）。
- 反馈接口防滥用：校验消息所属空间与用户可见性；同一消息同一用户唯一；可选限流（沿用中间件限流模式）。

### 8.4 待确认假设清单（实施前逐项确认）

| 编号 | 待确认问题 | 草案默认值（如未确认按此） | 影响 |
| --- | --- | --- | --- |
| Q1 | 平台技能目录采用独立新表 `platform_skill_catalog`，还是扩展 `tenant_skill_catalog` 增加 scope？ | 独立新表（推荐：不污染租户表语义，安装关系沿用 `tenant_skills`） | 迁移与安装链路 |
| Q2 | 能力开放范围一期是否只做全平台开关，还是需要部门/空间级（`platform_capability_grants`）？ | 一期全平台（`platform_enabled` / `enabled`）；部门/空间级放 S28 | 数据表与后台 UI |
| Q3 | 空间自定义模型/技能开关默认值（开启/关闭）与允许类型白名单？ | 默认开启；一期不做类型白名单（仅校验策略 `allow_custom`） | 前台入口与后端校验 |
| Q4 | 平台下架技能后，已安装空间实例如何处理？ | 保留已安装可用、禁止新安装、后台标记「已下架」；不强制禁用 | 技能治理与空间体验 |
| Q5 | 向量库/存储/解析引擎/Ollama/WeKnora Cloud 收归平台的过渡策略：直接移除空间编辑 vs 仅策略锁定？ | 先策略锁定 + 只读展示（S23），后台保留维护入口；条件成熟再移除旧编辑组件 | S23 改动量 |
| Q6 | 可锁块是否包含 `retrieval` / `chathistory` / `websearch`？`kvKeyConfigKey` 是否同步扩展？ | 包含三块并扩展；`platform_config_policies` 结构不变 | 策略/锁中间件 |
| Q7 | 质量数据保留期、采样率、后台样本中会话内容的可见性与脱敏、采集开关默认值、导出权限 | 保留 180 天、采样 100%（可配置）、仅质量权限角色可见、用户标识脱敏、采集默认开 | 存储容量与隐私合规 |
| Q8 | 用户反馈形态（赞/踩 + 原因码 + 备注？）与点踩率分母（反馈总数 vs 回答数） | 赞/踩 + 6 个原因码 + 可选备注；点踩率 = 点踩数 / 助手回答总数（并同时展示 / 反馈总数） | 采集与指标口径 |
| Q9 | 「反复追问」时间窗、相似度阈值、次数阈值、跨会话/跨用户是否计入 | 时间窗 7 天、同空间同 KB、归一化后相似度 ≥ 0.85 或完全相同、≥ 2 次且期间有低质信号；跨用户计入候选 | 诊断准确度 |
| Q10 | 「有效回答」「问题解决率」定义 | 有效回答 = 有引用且非兜底且未被点踩；解决会话 = 无低质信号且无反复追问 | 效率指标口径 |
| Q11 | 评估数据集是否仅平台级；评估是否在隔离副本 KB 上执行；成本上限；旧 `/api/v1/evaluation` 兼容或废弃 | 平台级数据集；沿用现有评估临时 KB 隔离思路（实施时确认）；任务并发/Token 上限可配；旧路径保留兼容一个周期 | S26 设计与成本 |
| Q12 | 质量聚合是否存 `department_id` 列（或查询时关联部门组织）；空间管理员是否收到工单通知（站内/飞书） | 查询时关联（避免冗余口径漂移）；通知二期可选 | 聚合与通知 |
| Q13 | 权限点拆分：新增 5 个（`admin.workspace.read/quality.read/quality.write/eval.read/eval.write`）是否接受；`admin.workspace.read` 是否复用 `admin.tenant.read`；空间侧是否可只读看本空间质量 | 采用新增 5 个；空间侧只读质量接口 S27 后再评估 | RBAC 种子与页面显隐 |
| Q14 | 策略变更单（草稿→验证→发布→回滚）是否一期（S27）做，还是先直接改 `platform_config_policies` 并记审计？ | S27 做轻量变更单（`quality_policy_changes`）与回滚；若延期则回退为直接写 + 审计前后值 | S27 范围 |
| Q15 | 后台一级分组新增「空间与产物」「质量与评估」是否接受；「空间管理」迁出「身份与组织」后旧链接是否重定向 | 接受新增；旧路由 `/admin/tenants` 保留，旧分组入口重定向；`/admin/tenants/:id` 新增 | 菜单与路由兼容 |
| Q16 | 明确非目标：空间 impersonation（管理员以空间身份操作）、自动调参/自动发布、实时指标（非 T+1）、首 Token 延迟、Token 限流 | 均不在 S22–S27 范围；impersonation 不做（只读聚合 + 审计）；其余列入 S28 候选 | 范围控制 |

### 8.5 与既有计划的关系与落地方式

- 本文承接 `plans/admin-console-redesign.md`（S21）的既有成果：复用 `platform_config_policies`、`skill_shares`、`effective-config`、`config-locks`、`GetOverviewEfficiency`、`AdminLayout.vue` 导航与既有管理页；不重复建设已有能力（模型 `platform_enabled`、技能盘点/启停/dept-share、策略预览、审计）。
- 本文文档落点：`plans/workspace-governance-blueprint.md`；实施前建议在 `.codebuddy/project-baseline.md` 附录 D「文档索引」登记本文（可选，需另行确认）。
- 建议评审顺序：先确认第 8.4 节 Q1–Q16（尤其 Q1/Q2/Q5/Q7/Q9/Q10/Q14）→ 确认 S22/S23 范围 → 按第 7 章分期执行，每期结束更新文档状态与验收记录。
- 本次交付不含任何业务代码、迁移、i18n 或基线改动；文档通过评审后再进入 S22 实施。

