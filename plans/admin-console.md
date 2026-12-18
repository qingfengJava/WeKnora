# WeKnora 统一管理后台（Admin Console）建设计划

- 分支：`feat/admin-console`（基于 main @ 6027c0d17）
- 状态：设计稿 v2（已通过对抗性评审并修订），待确认后按步骤执行
- 目标读者：任何冷启动接手的执行者（每步含自包含上下文简报）

## 1. 背景与目标

WeKnora 定位企业级知识管理框架，现有 UI 是**业务工作台视角**：知识库/智能体/技能列表都按当前空间（tenant）过滤；平台超管能力（用户/配额/模型目录/队列/安全）收敛在设置弹窗的 section 里（`/platform/settings?section=system-global`），**没有跨租户的资源清单、绑定治理与统一审计视图**。

目标：新增独立的顶级「管理后台」区域（仅 `is_system_admin` 可见），提供：

1. **总览**：平台规模、存储用量、队列健康、近期事件。
2. **资源治理**：跨租户的知识库 / 智能体 / 技能清单（归属空间、创建者、状态、内置/定制来源），可筛选、可下钻。
3. **绑定治理**：KB ↔ 智能体绑定反查（含 `mode=all` 隐式绑定与**内置 agent 注册表**）、失效绑定检测、KB 暴露面视图（直接共享 + 经共享 agent 间接暴露）。
4. **审计中心**：跨租户审计查询；补齐 `agent.*` / `tenant_skill.*` 审计动作（含异步状态迁移）。
5. **租户治理**：按租户的资源用量统计（KB 数、文档数、存储、技能就绪数）。

### 非目标（v1 明确不做）

- 不做跨租户的**内容写操作**（改他人 KB/agent 配置、强制解绑、冻结资源）——留待 phase 2 单独设计。
- 不重构现有系统设置/队列/模型目录页面，管理后台以导航链接复用它们。
- 不新增数据库表/迁移（v1 全部为只读聚合查询 + 审计字符串常量）；绑定索引表作为规模化后的优化备选。
- 不改动任何业务 API 的租户隔离与 RBAC 行为。
- **绑定语义边界**：v1 的"绑定"= agent config 级静态 scope。MCP endpoint 绑定（`types/mcp_endpoint.go` L34-36）、embed channel 绑定（`types/embed_channel.go` L105-112）、请求级 KB 选择（`types/qa_request.go` L178）声明为 out-of-scope，列入 phase 2 候选。

## 2. 现状锚点（已核实，执行时可直接引用）

根目录 = 本仓库根。后端 Go（Gin + GORM + uber dig），前端 Vue3 + Pinia。

| 主题 | 锚点 |
|---|---|
| 超管路由组 | `internal/router/routes_auth_tenant.go` L320-406 `RegisterSystemAdminRoutes`，L328 整组挂 `g.SystemAdmin()`（`RequireSystemAdmin`，`middleware/rbac.go` L167） |
| 超管 handler | `internal/handler/system.go`；审计 helper `emitAdminAudit` L250-283（L270 硬编码 `TenantID: 0` = system scope；L282 `_ = Log` best-effort 先例） |
| 跨租户查询先例 | `internal/application/service/document_progress.go` L164-168：service 直持 `*gorm.DB`，JOIN tenants **无 tenant 过滤**；L98-103 `jsonText()` 按 `db.Name()=="sqlite"` 分支；L209-215 RepeatableRead 只读事务 |
| repository 模式 | 接口 `internal/types/interfaces/*.go`；实现 `internal/application/repository/*.go`；注入 `internal/container/container.go`（dig）；JSON 双方言查询先例 `repository/model_usage.go` L90-116 |
| 智能体绑定存储 | `custom_agents.config` JSON 列（PG JSONB / SQLite TEXT），复合主键 `(id, tenant_id)`；`types/custom_agent.go` L238-240 `KBSelectionMode`(all/selected/none)+`KnowledgeBases`；L223-225 技能同构；L241-244 `RetrieveKBOnlyWhenMentioned`（门控不取消绑定） |
| **内置 agent 注册表** | 不在 DB：`types/custom_agent.go` L694-697 启动加载 `config/builtin_agents.yaml`（快速问答 L35 / 智能推理 L75 / WeKnora 助手 L304 均 `kb_selection_mode: all`）；`service/custom_agent.go` L215-236 ListAgents 对未定制内置 agent 走 registry 回退，首次定制才落库（`updateBuiltinAgent` L397-422，语义=created） |
| 技能注册表 | 表 `tenant_skills`（`types/tenant_skill.go`）：`status`(installing/ready/failed/removing)、`enabled`、`sandbox_config_id`；写路径分散约 20 个 service 文件（`tenant_skill_install.go`/`_remove.go`/`_reaper.go`/`_admin.go`）；**异步迁移**：install 完成回调置 ready（install L690-692/L1443）、reaper cron 置 failed/ready（reaper L117-143/L219-234，容器启动 container.go L2297-2303） |
| 文档表 | 表名 `knowledges`（**不是 documents**），含 `tenant_id`、`knowledge_base_id`、`parse_status`、`file_size` |
| 存储用量 | `tenants.storage_used`，维护点 `repository/tenant.go` L164-179 `AdjustStorageUsed`（事务+悲观锁） |
| 审计 | `interfaces.AuditLogService.Log/LogDenied/List`（dig 构造器注入，container.go L274 已 Provide）；表 `audit_logs`（`types/audit_log.go` L230-250，append-only，id 游标）；平台审计 `handler/audit_log.go` L245 `List(ctx, 0, q)`；repo `repository/audit_log.go` L56-57 强制 `tenant_id = ?`，limit 上限 100 |
| 审计动作常量 | `types/audit_log.go` L163-169 有 `kb.*`；**无 agent.* / skill.*** |
| agent 写入口 | service 四个：Create / Update（含 builtin 首次定制分支 L269-271）/ Delete / **Copy（L475-527 绕过 Create 直接 repo.CreateAgent L517）**；handler 写操作全走 service（`handler/custom_agent.go` L297/735/816） |
| 共享暴露两路 | 直接：`kb_shares`（sqlite init L617）；间接：`agent_shares` × 源租户 agent KB scope（`types/shared_agent_access.go` L49-60 要求 kb.TenantID==agent.TenantID；`service/agent_share_scope.go` L19-24 组织成员获读权限，**mode=all 覆盖未来新建 KB**） |
| 前端守卫 | `router/index.ts` L401-406 `meta.requiresSystemAdmin` + `stores/auth.ts` L126-128 `isSystemAdmin`；现有 system 路由 L204-226 全是 redirect 壳 |
| 超管入口 | `components/UserMenu.vue` L124 `v-if="authStore.isSystemAdmin"` |
| 设置页组织 | `views/system/SystemSettings.vue` L412-467：sectionTabs + `?panel=` 同步 + v-show tabpanel |
| 迁移编号 | PG `migrations/versioned/` 最大 000142；SQLite `migrations/sqlite/` 最大 000055。**v1 不需要新迁移** |
| 测试模板 | 集成：`handler/system_user_list_test.go` L22-47（sqlite memory + 真实 repo/service + gin httptest）；纯单测：`system_admin_audit_test.go`（嵌入接口伪实现，未实现方法 panic）；手工构造 service 的测试需同步改签名：`handler/custom_agent_patch_test.go`、`custom_agent_avatar_test.go` |
| 脱敏先例 | `handler/organization.go` L1353-1374 共享 KB 清单剥离源租户 vector_store 等敏感信息 |

## 3. 总体设计

### 3.1 形态与权限

- 前端新增顶级路由区域 `/admin`（独立 `AdminLayout.vue` + 左侧模块导航），全部路由 `meta.requiresSystemAdmin: true`；入口加在 `UserMenu.vue`。业务工作台 UI 零改动。
- 后端新接口全部挂现有 `RegisterSystemAdminRoutes` 组（`/system/admin/...`），复用 `RequireSystemAdmin`，不新增权限概念。
- v1 全部只读。响应 DTO 白名单字段：不返回模型凭据、存储密钥、vector_store 连接串。

### 3.2 模块与 API 草案

| 模块 | API（均 `/system/admin` 前缀，GET） | 说明 |
|---|---|---|
| 资源清单 | `/resources/knowledge-bases`、`/resources/agents`、`/resources/skills` | 跨租户分页；过滤 tenant_id/keyword/status；agent 清单**合并内置注册表**（source=builtin/customized） |
| 绑定治理 | `/resources/knowledge-bases/:id/bindings`、`/resources/agents/:id/bindings` | KB→引用 agent（显式+隐式+内置）与暴露面（直接共享/经 agent 间接）；agent→KB 有效性（ok/missing/unshared）+ mention 门控徽章 + 技能就绪 |
| 统计 | `/stats/overview`、`/stats/tenants` | 平台总量；按租户 GROUP BY 用量 |
| 审计中心 | `/audit`（新，跨租户，可选 tenant_id 过滤） | 现有 `/system/admin/audit-log` 保持 system-scope 不变 |
| 设置/队列/模型 | 无新 API | 导航链接到现有 `/platform/settings?section=...` |

### 3.3 关键决策

- **D1 跨租户读走 document_progress 先例**：新建 `AdminResourceService`/`AdminStatsService`/`AdminBindingService`（直持 `*gorm.DB`，原生 JOIN + 无 tenant 过滤 + RepeatableRead 只读事务），不污染业务 repository 租户语义；JSON 方言照 `model_usage.go`/`jsonText()` 双方言手法。
- **D2 绑定语义与反查算法**（评审修订）：
  - 定义：绑定 = agent config 级静态 scope；MCP/embed/请求级选择 out-of-scope（见非目标）。
  - KB→agents 反查 = 三路 UNION：① `selected` 且 JSON 包含该 KB 的 DB agent；② 该 KB 所属租户内 `mode=all` 的 DB agent；③ **该租户内置注册表中 mode=all/selected 含该 KB 的内置 agent**（DB 定制记录优先覆盖 registry）。
  - `RetrieveKBOnlyWhenMentioned=true` 的绑定标注"仅@提及时检索"徽章（绑定存在但休眠）。
  - 失效检测：selected 中 KB 不存在 → missing；跨租户且无有效 kb_shares → unshared。
  - KB 暴露面 = 直接 `kb_shares` + **间接 `agent_shares` × 源租户 agent KB scope**（复用 SharedAgentIncludesKB 语义；mode=all 标注"覆盖未来新建 KB"）。
  - v1 即时计算不建索引表；规模化后再加 `agent_kb_bindings` 派生表（写路径事务维护+回填）。
- **D3 审计补齐**（评审修订）：
  - 常量：`agent.created/updated/deleted/copied`、`tenant_skill.installed/removed/status_changed`。
  - agent 埋点覆盖**四个写入口**：Create / Update（builtin 首次定制记 `agent.created`）/ Delete / Copy。注入方式：service 构造器加 `AuditLogService` 参数（dig 自动装配），同步修改手工构造的测试。
  - 技能埋点覆盖同步写路径 + **异步迁移**（install 完成回调、reaper cron）；异步路径 actor 约定：`actor_role=system`、details 记触发源（install_callback/reaper）；无用户上下文不伪造 actor。
  - **审计写入 best-effort**（`_ = Log`，照 system.go L282 先例），审计失败不得阻断业务写/安装/回收——列入不变量。
  - 跨租户查询：repo 新增 `ListPlatform`（可选 tenant 过滤），不复用 `List(ctx,0,..)` 的 system-scope 语义。
- **D4 前端复用不重构**：`/admin` 只放新模块；设置/队列/模型目录链接跳现有页面；三 tab 切换借鉴 SystemSettings sectionTabs 模式。
- **D5 治理写操作 phase 2**：强制解除共享、冻结资源、MCP/embed 绑定治理等跨租户写/扩展语义，独立设计评审后再做。
- **D6 零迁移**：v1 无 schema 变更。
- **D7 接线串行**（评审修订）：`routes_auth_tenant.go`/`router.go`/`container.go` 为共享接线文件，**后端步骤串行合入**（S2→S4→S6a→S6b→S8）；前端步骤可与其它模块后端并行。S2 一次性把 admin handler 组接线骨架搭好，后续步骤只加路由行与 Provide 行。

### 3.4 不变量（每步完成后必须保持）

1. 业务 API 的租户隔离、RBAC、API Key 默认拒绝行为不变（现有测试全绿）。
2. 非超管访问 `/admin` 前端弹回、后端 403。
3. 管理后台响应不含凭据/连接串类敏感字段。
4. 所有新增后端路由都在 `SystemAdmin()` 组内。
5. 审计写入 best-effort，不阻断任何业务写路径。
6. `go build ./...` 与前端 build 通过。

## 4. 分步实施（每步 ≈ 一个 PR）

依赖图：S1 → S2 → {S3, S4, S8}；S4 → {S5, S6a}；S6a → S6b → S7。
并行窗口：S3/S5/S7 前端可与无关后端步骤并行；后端按 D7 串行。

### S1 管理后台骨架（前端）
- 上下文：`router/index.ts` 守卫 L401-406、`UserMenu.vue` L124、`stores/auth.ts` L126-128。
- 任务：`/admin` 路由树 + `AdminLayout.vue`（导航：总览/资源治理/绑定治理/审计中心/租户治理/平台设置链接）+ 占位页；全部 requiresSystemAdmin；UserMenu 加入口；旧 system redirect 保留。
- 验证：前端 build；超管可见可进；普通用户直连被弹回。
- 退出标准：骨架可导航、占位不报错。回滚：revert 前端提交。

### S2 跨租户资源清单 API + 接线骨架（后端）
- 上下文：D1/D7；handler 模板 system.go；测试模板 system_user_list_test.go；内置 registry 合并参照 `service/custom_agent.go` L215-236。
- 任务：`AdminResourceService` 三清单（KB/agent/skill；agent **合并内置注册表**并标 source=builtin/customized，DB 定制覆盖 registry；JOIN tenants/users 回填名称；脱敏）；handler `admin_resource.go`；**一次性扩展 RegisterSystemAdminRoutes 接线骨架**（admin handler 组参数预留）+ container Provide；sqlite-memory 集成测试（非超管 403、分页、tenant 过滤、内置 agent 出现）。
- 验证：`go build ./...`；`go test ./internal/handler/ -run AdminResource`。
- 退出标准：三清单可用、含未定制内置 agent、有测试。回滚：revert。

### S3 资源治理页面（前端）
- 上下文：S2 接口；tab 模式 SystemSettings.vue L412-467；api 惯例 frontend/src/api/。
- 任务：`views/admin/AdminResources.vue` 三 tab 表格（筛选/分页/创建者/状态/内置徽章）+ 只读详情抽屉；`api/admin/resources.ts`。
- 验证：前端 build；手工核对清单与空间内列表一致（**含内置 agent**）。
- 退出标准：超管跨空间浏览三类资源且与业务侧口径一致。回滚：revert。

### S4 绑定治理 API（后端）
- 上下文：D2 全部语义；`repository/model_usage.go` L90-116 JSON 双方言；`service/agent_share_scope.go`、`types/shared_agent_access.go` L49-60；builtin registry。
- 任务：KB→agents 三路 UNION 反查；agent→KBs 有效性（missing/unshared）+ mention 徽章；KB 暴露面两路（kb_shares 直接 + agent_shares 间接，间接标注 mode=all 覆盖未来 KB）；handler+路由行+测试（覆盖 all/selected/none、**未定制内置 agent**、共享 KB、悬空绑定、间接暴露用例）。
- 验证：`go test ./internal/handler/ -run AdminBinding`。
- 退出标准：反查/失效/暴露面三类用例全绿。回滚：revert。

### S5 绑定治理页面（前端）
- 上下文：S4 接口；S3 骨架。
- 任务：`AdminBindings.vue`：KB 视角（引用 agent + 暴露面两路分组）、agent 视角（KB 有效性徽章、mention 徽章、技能就绪徽章）；S3 抽屉跳转。
- 验证：前端 build；手工构造悬空绑定与间接共享可见标记。
- 退出标准：绑定与暴露面双向可查。回滚：revert。

### S6a agent 审计 + 跨租户审计 API（后端）
- 上下文：D3；`types/audit_log.go` 常量区；service/custom_agent.go 四写入口（Create/Update 含 builtin 分支/Delete/Copy L475-527）；构造器注入 + 同步改 custom_agent_patch_test.go / custom_agent_avatar_test.go；repo/audit_log.go L56-79。
- 任务：常量 agent.*；四入口埋点（builtin 首次定制=created）；`ListPlatform` + `/system/admin/audit` handler+路由行；测试（capturingAuditService 断言四入口；跨租户过滤/游标）。
- 验证：`go test ./internal/handler/ ./internal/application/service/ -run 'AdminAudit|AgentAudit'`。
- 退出标准：四入口均产生审计行；跨租户审计可查。回滚：revert。

### S6b 技能审计（同步+异步）（后端）
- 上下文：D3 异步约定；tenant_skill_install.go（完成回调 L690-692/L1443）、tenant_skill_remove.go、tenant_skill_reaper.go（L117-143/L219-234）、tenant_skill_admin.go。
- 任务：常量 tenant_skill.*；同步写路径 + install 完成回调 + reaper 迁移埋点；异步 actor_role=system + details 触发源；best-effort 不阻断安装/回收（测试断言审计失败时安装仍成功）。
- 验证：`go test ./internal/application/service/ -run TenantSkillAudit`。
- 退出标准：ready/failed 异步迁移有审计行且 actor 约定正确。回滚：revert。

### S7 审计中心页面（前端）
- 上下文：S6a/S6b 接口；参照 views/system/SystemAuditLog.vue。
- 任务：`AdminAudit.vue`：租户/动作/结果/时间过滤 + 游标分页 + 详情展开（system actor 展示触发源）。
- 验证：前端 build；手工改 agent、装/卸技能后可见流水。
- 退出标准：全平台操作流水可查。回滚：revert。

### S8 统计 API + 总览/租户治理页面（前后端）
- 上下文：knowledges/knowledge_bases/custom_agents/tenant_skills/tenants 表；storage_used 为权威用量；内置 agent 计数口径与 S2 一致。
- 任务：`AdminStatsService`（overview + 按租户 GROUP BY）；handler+路由行+测试；`AdminDashboard.vue`（卡片+租户用量表+队列健康链接）。
- 验证：`go test ./internal/handler/ -run AdminStats`；前端 build；手工核对租户 KB 数。
- 退出标准：总览与租户用量可用且口径一致。回滚：revert。

### S9（phase 2，另行设计）治理写操作与语义扩展
- 候选：强制解除共享、冻结/解冻资源、MCP endpoint / embed channel / 请求级绑定治理、绑定索引表优化。前置：独立权限与审计设计评审。本计划不展开。

## 5. 风险与对策

- **内置 agent 遗漏**（评审 MAJOR-2a）：清单与反查统一走"registry 合并 + DB 覆盖"口径（S2/S4 测试显式覆盖未定制内置 agent）。
- **间接暴露遗漏**（MAJOR-2b）：暴露面强制两路查询，间接路标注 mode=all 的未来覆盖语义。
- **异步审计 actor 语义**（MAJOR-3b）：system actor + 触发源字段；best-effort 不变量兜底。
- **JSON 方言差异**：PG/SQLite 双实现照 model_usage.go 先例；sqlite-memory 集成测试为主。
- **大表聚合性能**：分页 + limit 上限（照 audit repo 100 惯例）；只读事务；规模化后再索引表/物化。
- **敏感信息泄漏**：DTO 白名单 + 对照共享 KB 脱敏先例评审。
- **共享接线文件冲突**（MAJOR-4）：D7 后端串行合入，S2 搭骨架后续只加行。

## 6. 验收清单（v1 完成定义）

- [ ] 超管从 UserMenu 进入 `/admin`，六模块导航可用；普通用户前后端均被拒。
- [ ] 跨租户 KB/agent/skill 清单含归属/创建者/内置来源，与业务侧口径一致（含未定制内置 agent）。
- [ ] KB 反查覆盖显式+隐式+内置三路；悬空/未共享有标记；mention 门控有徽章。
- [ ] KB 暴露面含直接共享与经共享 agent 间接暴露两路。
- [ ] agent 四写入口、技能同步+异步迁移均产生审计（异步 system actor+触发源）；跨租户审计中心可查。
- [ ] 总览与按租户用量统计与空间内数据一致。
- [ ] 业务侧现有测试全绿；无 schema 变更；无凭据泄漏；审计失败不阻断业务。