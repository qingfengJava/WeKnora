# 统一管理后台 Phase 3 设计稿（企业供给侧治理：模型 / 知识库 / 智能体 / 空间）

> 前置：`plans/admin-console.md`（v1，S1-S8 已实现）、`plans/admin-console-phase2.md`（S9-S14 已确认待实施）。
> 本稿在 phase 2 治理写操作地基之上，把后台从「只读清单」升级为「企业供给侧统一治理」。
> 状态：**已确认**（2026-12-18 用户对第 9 节 Q1-Q5 全部选择推荐口径 A），按 S15-S20 实施，前置 phase2 S9-S14。
> 本次调用：ui-style-forge（族 clean-corporate + 品牌中式红变体）+ blueprint（步骤范式）。

## 0. 用户诉求原文提炼（2026-12-17）

1. 超管在后台有**统一模型管理**：企业决定给所有用户开放哪些模型；前台可用默认配置，也可自接模型。
2. **知识库统一治理**：技术部统一创建维护面向部门（客服/运营/技术…）的知识库；界面要能看到「授权给哪些部门、哪些智能体在用、使用频次」，**不要只是一个列表**；个人自建知识库后台可见、可见归属人、**不轻易动**；共享空间数量与归属也要可见。
3. **智能体统一治理**：技术部统一创建维护面向部门的智能体；后台可见技能、绑定知识库、规则规范；个人智能体只读可见。
4. **工作空间治理**：每人个人空间、用户自建共享空间，后台统一可见可治理。

## 1. 目标与非目标

### 目标

1. **空间分类与企业空间**：tenants 增加 `category`（personal/shared/enterprise）；后台可创建企业公共空间并指派技术部维护者；个人/共享空间只读盘点 + 沿用 phase 2 冻结/配额。
2. **部门协作组织自动 provisioning**：飞书部门镜像 → 自动维护「部门组织」（organizations.department_id）及其成员（员工个人空间），复用现有 kb_shares/agent_shares 三维权限 cap 做部门授权，**不新建鉴权强制链**。
3. **模型中心**：平台模型目录管理（复用 builtin + catalog overlay 语义）+ 模型「开放/关闭」开关（models.platform_enabled）+ 个人接入模型只读盘点（凭据恒掩码）。
4. **使用频次统计**：日粒度聚合表 + asynq 定时任务，KB/智能体/模型三维度会话数、消息数、引用数、token 数；治理页与总览消费聚合数据。
5. **知识库治理页**（取代资源治理 KB tab）：归属分类 + 部门授权视图 + 智能体绑定反查 + 使用趋势 + 企业库部门授权写操作；个人/共享库只读。
6. **智能体治理页**（取代资源治理 agent/skill tab）：企业智能体目录（含内置注册表合并）+ 规则规范/绑定/技能详情 + 部门授权 + 个人智能体与技能盘点只读。
7. **空间治理页**（升级租户治理）：三分类 tab + 企业空间创建/维护者指派 + 成员/资源/存储/使用盘点。
8. **总览升级**：使用类 KPI + 部门使用 TOP。

### 非目标（明确不做）

- 后台代写个人/共享空间内容（治理 ≠ 代运营，延续 phase 2）。
- 按部门粒度开放模型（先做全局开放/关闭；部门粒度入 backlog）。
- 跨租户 KB 迁移、绑定索引表、worker 侧冻结检查、通知设施、审批流（沿用 phase 2 backlog）。
- 实时统计（T+1 日聚合；实时大表扫描性能风险，见 Q5）。
- 改动工作台内容操作入口：企业库/企业智能体的**内容维护仍在工作台**（企业空间维护者身份），后台只做管理面（授权/治理/盘点/统计）+「进入维护」跳转。

## 2. 现状锚点（已核实 2026-12-17，file:line 可引用）

| 锚点 | 位置 | 结论 |
| --- | --- | --- |
| 模型全局可见 | `internal/application/repository/model.go:31,47` | `(tenant_id=? OR is_builtin=true)`，**不看 status**；开放开关必须进该分支 |
| 模型三层目录 | `config/builtin_models.yaml` + `models.managed_by` + `model_catalog_configs`（000031）+ `frontend/src/views/system/ModelCatalog.vue` | 目录 overlay 已存在（内置→部署→控制台→显式四层），模型中心复用不重建 |
| 模型删除守卫 | `internal/types/model.go:78-91` ModelUsageDetails | KB/Agent/记忆引用计数现成，开放关闭页可复用做影响预览 |
| KB 共享 | `migrations/sqlite/000000_init.up.sql:617-632` kb_shares | organization_id **NOT NULL** → 部门授权必须经组织，不能直连部门 |
| 共享权限 cap | `internal/application/service/kbshare.go:27-74` | effective=min(share,org 角色,租户角色 cap)；ShareKnowledgeBase 另校验「源租户拥有 KB + 调用者租户在目标 org 为 editor+」（:86-108）→ 超管授权需平台分支 |
| 超管 bypass 先例 | phase2 D5（canManageShare 增 IsSystemAdminFromContext 分支） | 本稿把同一 flag 分支扩展到 Share 入口，仅超管 ctx 命中 |
| 部门镜像 | 000056 `feishu_departments`(parent_id+path/depth) / `feishu_employees`(department_ids JSON、local_user_id、missing_at) | 部门组织 provisioning 的数据源现成 |
| 组织成员 | 000000:602-615 organization_tenant_members | 成员是**租户**不是用户 → 员工个人空间入 org 即全员可见共享资源 |
| 空间无分类 | `internal/types/tenant.go:86-133` | 无 type/category；个人空间=Register 自动建（service/user.go:141-232），共享=POST /tenants |
| 智能体绑定 | `internal/types/custom_agent.go:223-240` | KB 按 ID、技能按 name，全在 config JSON；反查现成 `service/admin_binding.go` |
| 内置智能体 | `config/builtin_agents.yaml` + `service/custom_agent.go:196-246` | 虚拟行合并；复合主键 (id,tenant_id)，admin 接口必带 tenant_id |
| 统计缺口 | `service/admin_stats.go:43-151` | 仅资源 COUNT；sessions 带 tenant/kb(单值)/agent；messages 无 tenant/kb，需 JOIN；多 KB 归属靠 knowledge_references JSON |
| 权限点种子 | 000056:134-155 + `router/routes_platform_admin.go:12-24` | 16 点；resource.write/binding.write/tenant.write 已种未用；改点必须三处同步（种子/Go 常量/菜单） |
| 审计 | `service/audit_log.go:48` Log best-effort | 新增治理常量延续不阻断语义 |

## 3. 决策

- **D1 归属不另建标记列**：KB/智能体的「企业/个人/共享」归属**派生自所在空间 category**，不在 knowledge_bases/custom_agents 加归属列。企业资源住企业空间；个人资源住个人空间；共享空间资源视同个人侧（只读盘点）。
- **D2 企业资源之家 = 企业公共空间**（Q1 推荐）：超管创建 1 个（或多个）category=enterprise 空间，指派技术部维护者为 owner/admin；部门可见性靠授权而非「每部门一空间」。延续 2026-12-14 已确认口径「空间跟人绑定、共享靠授权」。
- **D3 部门授权复用 shares**（Q2 推荐）：organizations 增 `department_id`（可空、唯一）标记部门组织；同步任务按飞书部门自动建 org、按员工部门归属自动维护其**个人空间**的 org 成员（viewer）；部门授权 = 超管 ctx 调 ShareKnowledgeBase/agent 共享入口写 kb_shares/agent_shares。零新鉴权链，三维 cap 原样生效。
- **D4 部门组织成员全托管**：部门 org 设 searchable=false、无邀请码、require_approval=false，UI 不开放手动加入；同步任务对「department_id 非空的 org」做成员全量比对（增/删），离职员工个人空间随 missing_at 移除。非部门 org 行为零变化。
- **D5 模型开放开关**：models 增 `platform_enabled` boolean 默认 true；repo 内置可见分支改 `(is_builtin=true AND platform_enabled=true)`。**关闭只影响新选择，存量引用继续可用**（与 phase2 D7 渠道不粘滞同哲学）；关闭前 UI 展示 ModelUsageDetails 引用数做影响预览。YAML loader UPSERT 必须 Omit/保留 platform_enabled（陷阱 F5）。
- **D6 模型中心写面**：平台模型增改复用 model service（ctx 租户=10000，SystemAdmin 守卫现成 routes_infra.go）；开放/关闭走列级 repo 方法；个人模型仅 GET 盘点，DTO 白名单不含 parameters/凭据。catalog overlay 管理保留在工作台 ModelCatalog.vue，模型中心页放「目录配置」跳转，不重建。
- **D7 统计 T+1**：新表 `resource_usage_daily`，asynq 每日任务聚合前一日（复用飞书同步的调度接线模式）；首跑回填近 30 天。KB 多绑定归属解析 `messages.knowledge_references`（按实际 JSON/JSONB 列型解析）；单 KB 会话另计 sessions.knowledge_base_id。列表页 30 天指标用**一次 GROUP BY** 批量取，禁 N+1。
- **D8 后台写边界**：企业空间内资源允许后台写「授权/治理」类操作；**个人/共享空间一切内容写禁止**（handler 层 category 校验，fail-closed）。内容维护跳转工作台（超管以企业空间维护者身份）。
- **D9 权限点**：新增 `admin.model.read` / `admin.model.write` 两点（write 仅种给 platform_super_admin）；KB/智能体治理写复用已种未用的 `admin.resource.write`；空间写复用 `admin.tenant.write`。三处同步（迁移种子、Go 常量、前端菜单）。
- **D10 接线串行**：延续 v1 D7/phase2 D10——router/container 共享接线文件后端串行 S15→S20；前端随各步并行。
- **D11 审计常量**：`space.category_changed` / `space.enterprise_created` / `space.maintainer_assigned` / `dept_org.provisioned` / `dept_org.members_synced` / `kb.dept_granted` / `kb.dept_revoked` / `agent.dept_granted` / `agent.dept_revoked` / `model.opened` / `model.closed` / `model.platform_created` / `model.platform_updated` / `usage.backfilled`。best-effort 延续。
- **D12 菜单收敛**：资源治理页（AdminResources）KB/agent/skill 三 tab 全部迁出后**下线**，路由重定向到知识库治理；绑定治理保留。

## 4. 不变量（每步完成后必须保持）

1. 非超管业务行为零变化（平台分支仅 IsSystemAdminFromContext 命中；模型关闭是显式平台策略，属预期变化）。
2. 个人/共享空间资源后台只读（D8），写入口 category 校验 fail-closed。
3. 治理写全部列级更新，禁整行 Updates（延续 phase2 不变量 3）。
4. 审计 best-effort 不阻断；DTO 白名单不含凭据/token（prompt 摘要仅超管详情可见，属业务内容非密钥）。
5. 部门 org 同步不触碰非部门 org；内置注册表合并口径所有清单/计数一致。
6. v1+v2 全部测试保持绿；i18n 六语同步。

## 5. 信息架构与页面设计（ui-style-forge 落地）

### 5.1 菜单（沿用四级手风琴壳层，仅治理组扩充）

- 平台：平台总览（升级）
- 身份与权限：用户与组织 / 角色与权限 / 飞书通讯录
- 治理与审计：**模型中心（新）/ 知识库治理（升级）/ 智能体治理（新）/ 空间治理（升级）** / 绑定治理 / 审计中心
- 系统：平台设置

### 5.2 族与版式（N2 四项）

- **族 id**：`clean-corporate` + 品牌中式红变体（基线第 7 节：主色 #C8161D、底 #F5F7FA、卡片白 12px 圆角 shadow-2）。排除近似族：`soft-glass`（毛玻璃不适合 B 端长会话）、`industrial-console`（状态灯运维风与「克制可信」诉求不符）。
- **§6 布局骨架数字**：版心 1440（主区，侧栏 240 不计入）；12 列 gutter 16；KPI **4 等分**；图表 8 + 侧栏 4；间距节奏 卡片间 16 / 内 padding 20 / 组内 4-8（疏密比 ≥4）；骨架顺序 侧栏 240→顶栏 56→页标题+主操作→KPI 4→（图表 8+侧 4）→筛选条→明细表→分页；**F 型动线**；断点 ≤1024 抽屉（项目基线覆盖族 64px 折叠）、≤768 表格转卡片列表。
- **§8 Don't 落地**：卡片无边框；单主色（红）面积 ≤8%；表格仅横线无竖线；空态 64px 灰阶线性图标+一句说明+主按钮；危险操作文字链+二次确认；正文 ≥14px。
- **微交互（5 个，五项齐全；时长沿用族 override：状态 120ms / 入驻 180ms / 面板 320ms，缓动 cubic-bezier(.4,0,.2,1)）**：
  1. `number-roll`：触发=KPI 数据到达；状态=旧值→目标值滚动；时长 180ms；缓动族 ease；降级=reduce 直接终值。
  2. `skeleton-shimmer`：触发=列表/抽屉首载；状态=骨架→数据淡入；时长 180ms；族 ease；降级=静态灰块不扫光。
  3. `switch-slide`：触发=模型开放开关点击；状态=滑块位移+色态迁移；时长 120ms；族 ease；降级=瞬时切换；失败回弹+toast。
  4. `list-stagger`：触发=表格页数据替换；状态=行逐项淡入（间隔 ≤30ms，总 ≤180ms）；族 ease；降级=整表直出；切筛选保留旧数据不清空。
  5. `toast-slide`：触发=治理写成功/失败；状态=顶部滑入→停留 2.4s→滑出；面板 320ms；族 ease；降级=直出直隐。
- **对比度门禁**：新页全部复用 admin.css 既有令牌（白字/红底 5.85:1、次级 #5B6B7E 5.08:1 等已审），不引入新 hex；本轮无 HTML 产物，audit-contrast.py 待实施出页后跑（覆盖率 ≥95% 要求写入步骤验证）。

### 5.3 各页结构（F 型：标题→KPI→表→抽屉）

**模型中心 AdminModels**
- KPI 4：平台模型数 / 已开放数 / 个人接入数 / 30 天调用次数。
- Tabs：平台模型 / 个人接入盘点。
- 平台表列：名称 / 类型（KnowledgeQA/Embedding/Rerank/VLLM/ASR 中文标签）/ 来源厂商 / 开放开关 / 引用数（KB+智能体，ModelUsageDetails）/ 托管层（yaml/控制台）/ 操作（编辑、开放关闭二次确认+影响预览）。
- 个人表列：归属人 / 所在空间 / 名称 / 类型 / 来源 / 接入时间；**无凭据列、无操作列**。
- 主操作：接入平台模型（弹窗复用 ModelEditorDialog 语义）；右上「目录配置」跳工作台 ModelCatalog。

**知识库治理 AdminKnowledgeBases**
- KPI 4：企业知识库 / 个人知识库 / 文档总数 / 30 天被引用次数。
- 筛选条：归属（全部/企业/个人/共享）下拉、授权部门下拉、空间下拉、名称搜索（外键筛选一律下拉，20-frontend）。
- 表列：名称 / 归属标签（企业红浅底/个人灰/共享蓝灰）/ 所属空间 / 归属人 / 授权部门（tag 组，超 3 折 +N）/ 绑定智能体数 / 文档数 / 30 天引用 / 更新时间 / 操作。
- 操作：企业行=「部门授权」「进入维护」（跳工作台企业空间）；个人/共享行=仅「详情」。
- 详情抽屉（面板 320ms）：基本信息 → 授权部门列表（权限+撤销，复用 phase2 S11 影响预览）→ 绑定智能体反查列表 → 使用趋势（近 30 天引用/会话折线，chart 8 宽）→ 文档数/存储。
- 部门授权弹窗：部门下拉（飞书镜像）+ 权限（viewer/editor）+ 影响预览（该部门人数）+ reason 必填。

**智能体治理 AdminAgents**
- Tabs：企业智能体 / 个人智能体 / 技能盘点。
- KPI 4：企业智能体 / 个人智能体 / 已装技能 / 30 天会话数。
- 企业表列：名称 / 所属空间 / 授权部门 tag 组 / 绑定 KB 数 / 技能数 / 对话模型 / 30 天会话 / 操作（部门授权、进入维护、修复失效绑定=phase2 S12）。
- 详情抽屉：规则规范（系统提示词摘要+配置白名单：模型绑定/KB 选择 mode/技能 mode）→ 绑定 KB 列表 → 技能列表（含安装状态）→ 授权部门 → 使用趋势。
- 个人/技能 tab 只读盘点（归属人/空间/状态）。

**空间治理 AdminTenants（升级）**
- Tabs：个人空间 / 共享空间 / 企业空间；KPI 4 随 tab 联动（空间数/成员数/存储已用/30 天会话）。
- 表列：名称 / 归属人(owner) / 成员数 / KB 数 / 智能体数 / 存储已用/配额 / 30 天会话 / 状态 / 操作。
- 企业 tab 主操作：创建企业空间、指派维护者（弹窗选飞书员工，写 tenant_members owner/admin）；个人/共享行操作仅 phase2 冻结/配额 + 详情，**无内容写**。

**平台总览 AdminOverview（升级）**：KPI 增 30 天会话/消息/token；增「部门使用 TOP5」横向条形（chart 8）+ 待办/异常侧 4（失效绑定数、离职未停用数等现成指标）。

## 6. 数据增量（迁移 1 个文件，PG versioned 同步）

1. `tenants` + `category varchar(16) NOT NULL DEFAULT 'personal'`。回填启发式：成员数=1 且 owner 为注册创建者 → personal，其余 shared；**启发式不可靠处由空间治理页「改分类」列级写纠正**（审计 space.category_changed）。Register 写 personal、POST /tenants 写 shared、企业创建写 enterprise。
2. `organizations` + `department_id varchar(64)` 可空 + 唯一索引（部分索引 WHERE department_id IS NOT NULL）。
3. `models` + `platform_enabled boolean NOT NULL DEFAULT true`；YAML loader Omit 该列。
4. 新表 `resource_usage_daily(stat_date date, resource_kind varchar(8), resource_id varchar(64), tenant_id bigint, session_count int, message_count int, reference_count int, token_count bigint, PRIMARY KEY(stat_date,resource_kind,resource_id,tenant_id))` + kind 索引。
5. 权限点种子 +2（admin.model.read/write），角色绑定：super_admin 全量；operator/auditor 仅 model.read。

## 7. 步骤（blueprint 范式：每步自包含 brief/任务/验证/退出/回滚；后端接线串行）

### S15 空间分类与企业空间
- brief：tenants 无分类（types/tenant.go:86-133）；Register=user.go:141-232；成员=tenant_members；memberService.EnsureOwner 现成。
- 任务：迁移①+回填；Register/POST 打 category；admin `POST /admin/tenants/enterprise`、`PUT /admin/tenants/:id/maintainers`、`PUT /admin/tenants/:id/category`（列级、reason、审计）；AdminTenants 三 tab UI + 创建/指派弹窗。
- 验证：gobuild 容器 go build + handler 测试（category 写不碰其它列、个人空间写禁止）；vue-tsc + vite build（node:22 临时 config）；预览手工。
- 退出：三分类盘点可用，企业空间可建可指派；回滚 revert。

### S16 部门组织 provisioning
- brief：feishu_departments/employees 现成；organizations 成员是租户；同步任务接线现成（feishu sync）。
- 任务：迁移②；同步任务扩展：部门 org 增改 + 成员全量比对（仅 department_id org）；admin `GET /admin/dept-orgs`（盘点：部门/成员数/授权资源数）；飞书页增「部门协作组织」只读 tab。
- 验证：service 测试（非部门 org 零变化、离职移除、手动 org 不触碰）；同步跑一轮预览核对。
- 退出：部门 org 与员工个人空间成员随同步自动一致；回滚 revert。

### S17 模型中心
- brief：repo model.go:31,47 分支；model service SystemAdmin 守卫现成；ModelUsageDetails 现成；loader UPSERT 陷阱 F5。
- 任务：迁移③+loader Omit；repo 列级 SetPlatformEnabled；admin `GET /admin/models`（平台+个人两清单，白名单）、`POST/PUT /admin/models`（复用 model service ctx=10000）、`PUT /admin/models/:id/open`；权限点⑤三处同步；AdminModels 页 + 菜单。
- 验证：repo 测试（关闭后普通租户 ListModels 不含、存量 GetByID 引用仍可用）；loader 测试（platform_enabled 不被重置）；handler DTO 无凭据；前端门禁。
- 退出：开放/关闭端到端生效且影响预览正确；回滚 revert。

### S18 使用聚合
- brief：sessions 带 tenant/kb 单值/agent；messages 无 tenant/kb 需 JOIN；knowledge_references 解析多 KB；asynq 调度先例=飞书同步。
- 任务：迁移④；聚合 repo（一次 GROUP BY 多维度）；asynq 每日任务 + 首跑回填 30 天；admin `GET /admin/stats/usage`（kind/resource/days 趋势）、overview 扩展 30 天总量。
- 验证：聚合 SQL 单测（JOIN 口径、JSON 解析、空日零行）；任务幂等（同日重跑 upsert）；回填审计。
- 退出：趋势接口出数且列表批量取数无 N+1；回滚 revert。

### S19 知识库治理
- brief：kb_shares org NOT NULL；ShareKnowledgeBase 双校验需平台分支（扩 phase2 D5 flag 到 Share 入口）；admin_binding 反查现成；category 派生归属。
- 任务：share service 平台分支（仅超管 ctx，配套非超管回归）；admin `GET /admin/knowledge-bases`（归属/部门 tag/绑定数/30 天引用，批量聚合）、`GET /admin/knowledge-bases/:id`（抽屉全量）、`POST /admin/knowledge-bases/:id/dept-share`、撤销复用 S11；handler category 校验（个人/共享拒写）；AdminKnowledgeBases 页 + 抽屉 + 授权弹窗；Resources KB tab 移除。
- 验证：service 测试（超管可授、普通 ctx 不变、个人库拒写 403、幂等重复授权=更新权限）；审计断言；前端门禁 + audit-contrast 覆盖率 ≥95%。
- 退出：部门授权端到端（员工个人空间可见共享 KB）；回滚 revert。

### S20 智能体治理 + 总览 + 收敛回归
- brief：内置注册表合并口径 admin_resource.go:183-257；复合主键必带 tenant_id；agent_shares 同 kb 路径。
- 任务：admin `GET /admin/agents`（合并注册表+归属+部门+绑定计数+30 天会话）、详情、dept-share/撤销；AdminAgents 页（三 tab）+ 抽屉；AdminOverview 使用 KPI + 部门 TOP5；AdminResources 下线重定向；i18n 六语；全量回归（go test 全量 + vue-tsc + check-i18n + vite build + layout-audit 20 条 + audit-contrast）。
- 退出：v1+v2+v3 全绿；预览六治理页演示通过；回滚 revert。

依赖图：phase2 S9-S14 → S15 → S16 → S19 → S20；S17 独立可并行于 S15/S16（不同接线段仍串行合入）；S18 → S19/S20。前端各步仅依赖本步 API。

## 8. 风险与对抗性自审

| # | 发现 | 对策 |
| --- | --- | --- |
| F1 | tenants 无分类，存量个人/共享不可精确区分 | 启发式回填 + 后台改分类纠正 + 审计；新写入严格打标 |
| F2 | kb_shares.organization_id NOT NULL | 部门授权必须经部门 org（D3），不幻想直连部门 |
| F3 | ShareKnowledgeBase 校验源租户所有权+org editor，超管非成员会被拒 | phase2 D5 flag 分支扩展到 Share 入口；非超管回归测试 |
| F4 | 内置模型可见查询不看 status，开关「关不住」 | platform_enabled 进 repo 分支（D5）+ 测试断言 |
| F5 | YAML loader UPSERT 可能重置 platform_enabled | loader Omit 该列 + 测试 |
| F6 | messages 无 tenant/kb，多 KB 归属单值列不足 | JOIN sessions + knowledge_references 解析（D7），口径写入测试 |
| F7 | 内置智能体虚拟行+复合主键 | 清单/计数统一合并口径，admin 接口必带 tenant_id |
| F8 | 部门 org 成员全量比对可能误删手动成员 | 部门 org 全托管（D4：无邀请码/不可搜索/UI 不开放手动加入） |
| F9 | 模型关闭影响存量引用 | 显式决策：只影响新选择，存量继续可用；关闭前引用数预览 |
| F10 | 权限点三处不同步 | D9 三处同步清单化，router 测试断言常量=种子 |
| F11 | 授权写绕过三维 cap 放大权限 | 复用 shares 原路径，cap 原样；平台分支只豁免「调用者身份」不豁免 cap 计算 |
| F12 | 列表部门 tag/绑定数 N+1 | 一次 GROUP BY + 批量 JSON 解析（S18/S19 验证项） |

## 9. 业务口径确认记录（2026-12-18 用户确认，全部选推荐 A）

- **Q1 企业资源之家**：A（推荐）企业公共空间 1 个，技术部维护，部门靠授权可见——复用共享 UX，员工在个人空间即用；B 每部门一空间、成员自动进——空间数膨胀、跨部门复用需二次共享；C 不建企业空间、给存量 KB 打归属标——无统一维护入口，技术部维护散落在个人空间。影响：tenants 语义与迁移回填。
- **Q2 部门授权机制**：A（推荐）部门组织自动同步 + 复用 kb_shares/agent_shares——零新鉴权链、三维 cap 现成；B 新建部门授权表 + 改核心访问解析——直白但动核心鉴权，回归面大。影响：organizations 加列 vs 新表+核心改动。
- **Q3 模型开放粒度**：A（推荐）先全局开放/关闭，关闭只影响新选择、存量引用继续可用；B 按部门开放——需模型-部门关联与查询分支，入 backlog。影响：models 加 1 列 vs 加策略表。
- **Q4 个人/共享资源后台边界**：A（推荐）只读盘点 + 冻结/配额治理，内容维护一律工作台；B 后台可代编辑——违背治理≠代运营，审计与并发风险大。影响：handler 写边界。
- **Q5 统计口径**：A（推荐）T+1 日聚合 + 首跑回填 30 天，KB 多绑定按 knowledge_references 归因；B 实时查询——messages 大表每次扫描，性能风险。影响：新聚合表+定时任务 vs 无新表但慢。

确认后按 S15-S20 实施；实施中发现与口径冲突的现状行为，先回本稿修订再动代码。

## 10. Backlog（不在本 phase）

按部门开放模型、跨租户 KB 迁移、绑定索引表、worker 侧冻结检查、通知设施、治理审批流、实时统计、企业空间多空间模板。