import { del, get, getDown, post, put } from '@/utils/request'
import type { ModelConfig } from '@/api/model'

/** 管理后台（平台超管）跨租户治理 API。v1 全部只读。 */
export interface AdminPage<T> {
  items: T[]
  total: number
  page: number
  page_size: number
}

export interface AdminResourceQuery {
  tenant_id?: number
  keyword?: string
  page?: number
  page_size?: number
}

export interface AdminKBItem {
  id: string
  name: string
  type: string
  tenant_id: number
  tenant_name: string
  creator_id: string
  creator_name: string
  knowledge_count: number
  created_at: string
  updated_at: string
}

export interface AdminAgentItem {
  id: string
  name: string
  tenant_id: number
  tenant_name: string
  creator_id: string
  creator_name: string
  source: 'builtin' | 'customized' | 'custom'
  is_builtin: boolean
  agent_mode: string
  kb_selection_mode: string
  kb_count: number
  skill_count: number
  sandbox_config_id: string
  created_at: string
  updated_at: string
}

export interface AdminSkillItem {
  id: string
  name: string
  version: string
  tenant_id: number
  tenant_name: string
  sandbox_config_id: string
  status: string
  enabled: boolean
  created_at: string
  updated_at: string
}

export interface AdminAgentRef {
  agent_id: string
  agent_name: string
  tenant_id: number
  tenant_name: string
  source: string
  binding: 'explicit' | 'implicit'
  mention_only: boolean
}

export interface AdminOrgShare {
  share_id: string
  organization_id: string
  organization_name: string
  permission: string
  shared_by_user_id: string
}

export interface AdminIndirectExposure {
  agent_id: string
  agent_name: string
  organization_id: string
  organization_name: string
  covers_future_kb: boolean
}

export interface AdminKBBindings {
  id: string
  name: string
  tenant_id: number
  tenant_name: string
  referencing_agents: AdminAgentRef[]
  direct_shares: AdminOrgShare[]
  indirect_exposure: AdminIndirectExposure[]
}

export interface AdminScopedKB {
  id: string
  name: string
  tenant_id: number
  status: 'ok' | 'missing'
}

export interface AdminScopedSkill {
  name: string
  version: string
  status: string
  enabled: boolean
  missing: boolean
}

export interface AdminAgentBindings {
  agent_id: string
  agent_name: string
  tenant_id: number
  tenant_name: string
  source: string
  kb_selection_mode: string
  knowledge_bases: AdminScopedKB[]
  skills: AdminScopedSkill[]
  shares: AdminOrgShare[]
}

const base = '/api/v1/admin/resources'

export function listAdminKnowledgeBases(q: AdminResourceQuery): Promise<AdminPage<AdminKBItem>> {
  return get<AdminPage<AdminKBItem>>(`${base}/knowledge-bases`, { params: q })
}

export function listAdminAgents(q: AdminResourceQuery): Promise<AdminPage<AdminAgentItem>> {
  return get<AdminPage<AdminAgentItem>>(`${base}/agents`, { params: q })
}

export function listAdminSkills(q: AdminResourceQuery): Promise<AdminPage<AdminSkillItem>> {
  return get<AdminPage<AdminSkillItem>>(`${base}/skills`, { params: q })
}

export interface AdminAuditItem {
  id: number
  tenant_id: number
  tenant_name: string
  actor_user_id: string
  actor_name: string
  action: string
  scope_type: string
  target_type: string
  target_id: string
  outcome: string
  details?: Record<string, unknown>
  created_at: string
}

export interface AdminAuditQuery extends AdminResourceQuery {
  action?: string
  outcome?: string
  actor?: string
  from?: string
  to?: string
}

export interface AdminOverview {
  tenant_count: number
  user_count: number
  kb_count: number
  agent_count: number
  skill_count: number
  storage_used_bytes: number
  /** 近 30 天会话数（源表精确计数） */
  usage_sessions_30d: number
  /** 近 30 天模型回复数（T+1 聚合） */
  usage_messages_30d: number
  /** 近 30 天 token 消耗（T+1 聚合） */
  usage_tokens_30d: number
  /** 部门使用 TOP5（近 30 天智能体会话） */
  dept_usage_top5: AdminDeptUsageRank[]
  /** 失效绑定智能体数（异常侧栏） */
  invalid_binding_count: number
  /** 离职未停用账号数（异常侧栏） */
  resigned_active_count: number
}

/** 部门使用排行条。 */
export interface AdminDeptUsageRank {
  department_id: string
  name: string
  session_count: number
}

export interface AdminTenantUsage {
  tenant_id: number
  name: string
  status: string
  category: 'personal' | 'shared' | 'enterprise'
  kb_count: number
  knowledge_count: number
  agent_count: number
  skill_count: number
  storage_used_bytes: number
  storage_quota: number
  member_count?: number
  custom_model_count?: number
  session_count?: number
  token_count?: number
  quality?: {
    retrieval_requests: number
    hit_rate: number
    no_citation_rate: number
    fallback_rate: number
    downvote_rate: number
    effective_rate: number
    tokens_per_effective: number
  }
  risk_flags?: string[]
  last_active_at?: string | null
}

/** 冻结空间：四条鉴权路径（会话/API key/embed/MCP）全部拒绝。超管专属。 */
export function suspendAdminTenant(tenantId: number, reason: string): Promise<void> {
  return post<{ success: boolean }>(`/api/v1/system/admin/tenants/${tenantId}/suspend`, {
    reason,
  }).then(() => undefined)
}

/** 解冻空间。超管专属。 */
export function resumeAdminTenant(tenantId: number, reason: string): Promise<void> {
  return post<{ success: boolean }>(`/api/v1/system/admin/tenants/${tenantId}/resume`, {
    reason,
  }).then(() => undefined)
}

/** 单空间配额调整（字节），列级写入。超管专属。 */
export function setAdminTenantQuota(
  tenantId: number,
  quotaBytes: number,
  reason: string,
): Promise<void> {
  return put<{ success: boolean }>(`/api/v1/system/admin/tenants/${tenantId}/quota`, {
    quota_bytes: quotaBytes,
    reason,
  }).then(() => undefined)
}

/** 创建企业公共空间（超管专属）。 */
export function createAdminEnterpriseSpace(name: string, reason: string): Promise<void> {
  return post<{ success: boolean }>('/api/v1/system/admin/tenants/enterprise', { name, reason }).then(
    () => undefined,
  )
}

/** 指派企业空间维护者（owner/admin 名册替换）。超管专属。 */
export function setAdminTenantMaintainers(
  tenantId: number,
  userIds: string[],
  reason: string,
): Promise<void> {
  return put<{ success: boolean }>(`/api/v1/system/admin/tenants/${tenantId}/maintainers`, {
    user_ids: userIds,
    reason,
  }).then(() => undefined)
}

/** 纠正空间治理分类（回填启发式修正）。超管专属。 */
export function setAdminTenantCategory(
  tenantId: number,
  category: string,
  reason: string,
): Promise<void> {
  return put<{ success: boolean }>(`/api/v1/system/admin/tenants/${tenantId}/category`, {
    category,
    reason,
  }).then(() => undefined)
}

export function listAdminAuditLog(q: AdminAuditQuery): Promise<AdminPage<AdminAuditItem>> {
  return get<AdminPage<AdminAuditItem>>('/api/v1/admin/audit-log', { params: q })
}

/** 审计中心 CSV 导出（UTF-8 BOM），沿用当前筛选条件。 */
export function exportAdminAuditLog(q: {
  tenant_id?: number
  action?: string
  outcome?: string
  from?: string
  to?: string
}): Promise<Blob> {
  const qs = new URLSearchParams()
  if (q.tenant_id) qs.set('tenant_id', String(q.tenant_id))
  if (q.action) qs.set('action', q.action)
  if (q.outcome) qs.set('outcome', q.outcome)
  if (q.from) qs.set('from', q.from)
  if (q.to) qs.set('to', q.to)
  return getDown(`/api/v1/admin/audit-log/export?${qs.toString()}`)
}

export function getAdminOverview(): Promise<AdminOverview> {
  return get<AdminOverview>('/api/v1/admin/overview')
}

export function listAdminTenantUsage(q: AdminResourceQuery): Promise<AdminPage<AdminTenantUsage>> {
  return get<AdminPage<AdminTenantUsage>>('/api/v1/admin/tenants', { params: q })
}

/** 资源类型：知识库 / 智能体 / 模型（使用统计维度）。 */
export type AdminUsageKind = 'kb' | 'agent' | 'model'

/** 单日使用计数（T+1 聚合，stat_date 为统计日）。 */
export interface AdminUsagePoint {
  date: string
  session_count: number
  message_count: number
  reference_count: number
  token_count: number
}

export interface AdminUsageTrend {
  kind: AdminUsageKind
  resource_id: string
  days: number
  points: AdminUsagePoint[]
}

/** 单个资源的近 N 天使用趋势（默认 30 天，上限 90 天）。
 * 智能体趋势必须带 tenantId（内置 id 跨空间重复）。 */
export function getAdminUsageTrend(
  kind: AdminUsageKind,
  resourceId: string,
  days = 30,
  tenantId?: number,
): Promise<AdminUsageTrend> {
  return get<AdminUsageTrend>('/api/v1/admin/stats/usage', {
    params: { kind, resource_id: resourceId, days, tenant_id: tenantId },
  })
}

/** 窗口内使用计数合计（列表行内嵌）。 */
export interface AdminUsageTotals {
  session_count: number
  message_count: number
  reference_count: number
  token_count: number
}

/** 知识库/智能体上的一条部门授权（share_id 供强制撤销）。 */
export interface AdminDeptGrantTag {
  share_id: string
  organization_id: string
  department_id: string
  name: string
  permission: string
}

/** 知识库治理行：归属 + 部门授权 + 绑定数 + 30 天使用。 */
export interface AdminKBGovernanceItem {
  id: string
  name: string
  type: string
  description: string
  tenant_id: number
  tenant_name: string
  category: 'personal' | 'shared' | 'enterprise'
  creator_id: string
  creator_name: string
  knowledge_count: number
  agent_count: number
  departments: AdminDeptGrantTag[]
  usage_30d: AdminUsageTotals
  created_at: string
  updated_at: string
}

/** 治理页 KPI（全局口径，不随筛选变化）。 */
export interface AdminKBGovernanceSummary {
  enterprise_count: number
  personal_count: number
  shared_count: number
  knowledge_count: number
  reference_count_30d: number
}

export interface AdminKBGovernancePage {
  items: AdminKBGovernanceItem[]
  total: number
  page: number
  page_size: number
  summary: AdminKBGovernanceSummary
}

/** 抽屉全量：治理行 + 绑定反查 + 使用趋势。 */
export interface AdminKBDetail {
  item: AdminKBGovernanceItem
  bindings: AdminKBBindings
  usage_trend: AdminUsagePoint[]
}

export interface AdminKBGovernanceQuery {
  tenant_id?: number
  keyword?: string
  category?: 'personal' | 'shared' | 'enterprise'
  department_id?: string
  page?: number
  page_size?: number
}

/** 知识库治理清单（归属/部门/空间/名称四维筛选）。 */
export function listAdminKBGovernance(q: AdminKBGovernanceQuery): Promise<AdminKBGovernancePage> {
  return get<AdminKBGovernancePage>('/api/v1/admin/knowledge-bases', { params: q })
}

/** 知识库治理抽屉详情。 */
export function getAdminKBDetail(id: string): Promise<AdminKBDetail> {
  return get<AdminKBDetail>(`/api/v1/admin/knowledge-bases/${id}`)
}

/** 企业知识库授权给部门组织（超管专属；重复授权=更新权限）。 */
export function grantAdminKBDeptShare(
  kbId: string,
  organizationId: string,
  permission: 'viewer' | 'editor',
  reason: string,
): Promise<void> {
  return post<{ success: boolean }>(`/api/v1/system/admin/knowledge-bases/${kbId}/dept-share`, {
    organization_id: organizationId,
    permission,
    reason,
  }).then(() => undefined)
}

/** 智能体治理行：归属 + 部门授权 + 配置摘要 + 30 天使用。 */
export interface AdminAgentGovernanceItem {
  id: string
  name: string
  description: string
  avatar: string
  tenant_id: number
  tenant_name: string
  category: 'personal' | 'shared' | 'enterprise'
  creator_id: string
  creator_name: string
  source: 'builtin' | 'customized' | 'custom'
  is_builtin: boolean
  agent_mode: string
  kb_selection_mode: string
  kb_count: number
  skill_count: number
  model_id: string
  model_name: string
  departments: AdminDeptGrantTag[]
  usage_30d: AdminUsageTotals
  created_at: string
  updated_at: string
}

export interface AdminAgentGovernanceSummary {
  enterprise_count: number
  personal_count: number
  skill_count: number
  session_count_30d: number
}

export interface AdminAgentGovernancePage {
  items: AdminAgentGovernanceItem[]
  total: number
  page: number
  page_size: number
  summary: AdminAgentGovernanceSummary
}

/** 智能体抽屉：治理行 + 正向绑定 + 使用趋势 + 系统提示词。 */
export interface AdminAgentDetail {
  item: AdminAgentGovernanceItem
  bindings: AdminAgentBindings
  usage_trend: AdminUsagePoint[]
  system_prompt: string
}

export interface AdminAgentGovernanceQuery {
  tenant_id?: number
  keyword?: string
  category?: 'personal' | 'shared' | 'enterprise'
  department_id?: string
  page?: number
  page_size?: number
}

/** 智能体治理清单（内置合并口径与列表一致）。 */
export function listAdminAgentGovernance(q: AdminAgentGovernanceQuery): Promise<AdminAgentGovernancePage> {
  return get<AdminAgentGovernancePage>('/api/v1/admin/agents', { params: q })
}

/** 智能体治理抽屉详情（复合主键必须带 tenant_id）。 */
export function getAdminAgentDetail(agentId: string, tenantId: number): Promise<AdminAgentDetail> {
  return get<AdminAgentDetail>(`/api/v1/admin/agents/${agentId}`, { params: { tenant_id: tenantId } })
}

/** 企业智能体授权给部门组织（只读共享；超管专属）。 */
export function grantAdminAgentDeptShare(
  agentId: string,
  tenantId: number,
  organizationId: string,
  reason: string,
): Promise<void> {
  return post<{ success: boolean }>(
    `/api/v1/system/admin/agents/${agentId}/dept-share`,
    { organization_id: organizationId, reason },
    { params: { tenant_id: tenantId } },
  ).then(() => undefined)
}

/** 恢复内置智能体为平台默认配置（删除目标空间定制记录；理由必填，记审计）。 */
export function resetAdminAgentToDefault(
  agentId: string,
  tenantId: number,
  reason: string,
): Promise<void> {
  return post<{ success: boolean }>(
    `/api/v1/admin/agents/${agentId}/reset`,
    { reason },
    { params: { tenant_id: tenantId } },
  ).then(() => undefined)
}

export function getAdminKBBindings(id: string): Promise<AdminKBBindings> {
  return get<AdminKBBindings>(`/api/v1/admin/bindings/knowledge-bases/${id}`)
}

export function getAdminAgentBindings(id: string, tenantId: number): Promise<AdminAgentBindings> {
  return get<AdminAgentBindings>(`/api/v1/admin/bindings/agents/${id}`, {
    params: { tenant_id: tenantId },
  })
}

export interface AdminModelItem {
  id: string
  name: string
  display_name: string
  type: string
  source: string
  description: string
  parameters: ModelConfig['parameters']
  credentials?: Record<string, { configured: boolean }>
  is_builtin: boolean
  managed_by: string
  platform_enabled: boolean
  status: string
  tenant_id: number
  tenant_name?: string
  created_at: string
  updated_at: string
}

export interface AdminModelsInventory {
  platform: AdminModelItem[]
  personal: AdminModelItem[]
}

/** 模型中心盘点：平台目录 + 个人接入（凭据恒掩码）。 */
export function listAdminModels(): Promise<AdminModelsInventory> {
  return get<AdminModelsInventory>('/api/v1/admin/models')
}

/** 开放/关闭平台模型（仅影响新选择）。 */
export function toggleAdminModelOpen(id: string, enabled: boolean, reason: string): Promise<void> {
  return put<{ success: boolean }>(`/api/v1/admin/models/${id}/open`, { enabled, reason }).then(
    () => undefined,
  )
}

export interface AdminPlatformModelPayload {
  name: string
  display_name?: string
  type: ModelConfig['type']
  source: ModelConfig['source']
  description?: string
  parameters: ModelConfig['parameters']
}

/** 接入平台模型（管理视角统一接入）。 */
export function createAdminPlatformModel(model: AdminPlatformModelPayload): Promise<void> {
  return post<{ success: boolean }>('/api/v1/admin/models', { model }).then(() => undefined)
}

/** 编辑平台模型共享配置（管理视角统一维护）。 */
export function updateAdminPlatformModel(id: string, model: AdminPlatformModelPayload): Promise<void> {
  return put<{ success: boolean }>(`/api/v1/admin/models/${id}`, { model }).then(() => undefined)
}

export interface AdminDeptOrg {
  organization_id: string
  name: string
  department_id: string
  department_path: string
  member_count: number
  kb_share_count: number
  agent_share_count: number
}

/** 部门协作组织盘点（飞书同步自动 provisioning）。 */
export function listAdminDeptOrgs(): Promise<AdminDeptOrg[]> {
  return get<AdminDeptOrg[]>('/api/v1/admin/dept-orgs')
}

export interface AdminChannelItem {
  id: string
  kind: 'embed' | 'mcp'
  tenant_id: number
  tenant_name: string
  name: string
  enabled: boolean
  agent_id?: string
  token_hint?: string
  tool_count?: number
  created_at: string
}

export interface AdminChannels {
  embed: AdminChannelItem[]
  mcp: AdminChannelItem[]
}

/** 跨空间 embed/MCP 暴露面盘点。 */
export function listAdminChannels(): Promise<AdminChannels> {
  return get<AdminChannels>('/api/v1/system/admin/channels')
}

/** 启停单个渠道（超管专属，理由必填）。 */
export function toggleAdminChannel(
  kind: 'embed' | 'mcp',
  id: string,
  enabled: boolean,
  reason: string,
): Promise<void> {
  return post<{ success: boolean }>(`/api/v1/system/admin/channels/${kind}/${id}/toggle`, {
    enabled,
    reason,
  }).then(() => undefined)
}

export interface AdminBindingRepair {
  agent_id: string
  tenant_id: number
  dry_run: boolean
  removed_kb_ids: string[]
  removed_skill_names: string[]
}

/** 修复失效绑定：dryRun=true 仅预览；apply 需理由。超管专属。 */
export function repairAdminAgentBindings(
  agentId: string,
  tenantId: number,
  dryRun: boolean,
  reason?: string,
): Promise<AdminBindingRepair> {
  return post<AdminBindingRepair>(
    `/api/v1/system/admin/bindings/agents/${agentId}/repair`,
    reason ? { reason } : {},
    { params: { tenant_id: tenantId, dry_run: dryRun } },
  )
}

/** 强制解除知识库跨空间共享（超管专属，理由必填）。 */
export function revokeAdminKBShare(shareId: string, reason: string): Promise<void> {
  return del<{ success: boolean }>(`/api/v1/system/admin/shares/kb/${shareId}`, { reason }).then(
    () => undefined,
  )
}

/** 强制解除智能体跨空间共享（超管专属，理由必填）。 */
export function revokeAdminAgentShare(shareId: string, reason: string): Promise<void> {
  return del<{ success: boolean }>(`/api/v1/system/admin/shares/agent/${shareId}`, { reason }).then(
    () => undefined,
  )
}

// ---------------------------------------------------------------------------
// 平台权限（RBAC）
// ---------------------------------------------------------------------------

/** 当前登录人的平台角色与权限点快照；用于后台菜单过滤。 */
export interface PlatformAccess {
  is_system_admin: boolean
  roles: string[]
  permissions: string[]
}

export interface PlatformPermission {
  code: string
  name: string
  category: string
  category_name?: string
  category_group?: string
  description: string
}

export interface PlatformRole {
  id: string
  code: string
  name: string
  description: string
  is_builtin: boolean
  permissions: string[]
  user_count: number
}

export interface PlatformUserRow {
  user_id: string
  username: string
  email: string
  is_active: boolean
  is_system_admin: boolean
  employee_no: string
  roles: string[]
}

export interface PlatformUserPage {
  items: PlatformUserRow[]
  total: number
  page: number
  page_size: number
}

/** 后端统一返回 { success, data }；这里只取 data。 */
async function unwrap<T>(promise: Promise<{ success: boolean; data: T }>): Promise<T> {
  const resp = await promise
  return resp.data
}

export function getPlatformAccess(): Promise<PlatformAccess> {
  return unwrap(get<{ success: boolean; data: PlatformAccess }>('/api/v1/admin/access'))
}

export function listPlatformPermissions(): Promise<PlatformPermission[]> {
  return unwrap(get<{ success: boolean; data: PlatformPermission[] }>('/api/v1/admin/permissions'))
}

export function listPlatformRoles(): Promise<PlatformRole[]> {
  return unwrap(get<{ success: boolean; data: PlatformRole[] }>('/api/v1/admin/roles'))
}

export function createPlatformRole(payload: {
  code?: string
  name: string
  description: string
  permissions: string[]
}): Promise<PlatformRole> {
  return unwrap(post<{ success: boolean; data: PlatformRole }>('/api/v1/admin/roles', payload))
}

export function updatePlatformRole(
  code: string,
  payload: { name: string; description: string; permissions: string[] },
): Promise<PlatformRole> {
  return unwrap(put<{ success: boolean; data: PlatformRole }>(`/api/v1/admin/roles/${code}`, payload))
}

export function listPlatformUsers(q: {
  keyword?: string
  page?: number
  page_size?: number
}): Promise<PlatformUserPage> {
  return unwrap(get<{ success: boolean; data: PlatformUserPage }>('/api/v1/admin/users', { params: q }))
}

export function setPlatformUserRoles(userId: string, roleCodes: string[]): Promise<void> {
  return post<{ success: boolean }>('/api/v1/admin/users/roles', {
    user_id: userId,
    role_codes: roleCodes,
  }).then(() => undefined)
}

/** 启用/禁用本地账号；禁用后该账号的会话立即失效。 */
export function setPlatformUserStatus(
  userId: string,
  isActive: boolean,
): Promise<{ user_id: string; is_active: boolean }> {
  return unwrap(
    post<{ success: boolean; data: { user_id: string; is_active: boolean } }>(
      '/api/v1/admin/users/status',
      { user_id: userId, is_active: isActive },
    ),
  )
}

// ---------------------------------------------------------------------------
// 飞书接入
// ---------------------------------------------------------------------------

export interface FeishuConfig {
  app_id: string
  app_secret: string
  app_secret_configured: boolean
  region: 'feishu' | 'lark'
  login_enabled: boolean
  provider_display_name: string
  sync_enabled: boolean
  sync_schedule: string
  auto_provision: boolean
  auto_disable: boolean
}

export interface FeishuSyncRun {
  id: string
  trigger: string
  status: string
  operator_id: string
  department_count: number
  employee_count: number
  created_count: number
  updated_count: number
  disabled_count: number
  skipped_count: number
  error_message: string
  started_at: string
  finished_at?: string
}

export interface FeishuSyncStatus {
  configured: boolean
  enabled: boolean
  schedule: string
  region: string
  auto_provision: boolean
  auto_disable: boolean
  running: boolean
  last_run?: FeishuSyncRun
  department_size: number
  employee_size: number
  missing_size: number
}

export interface FeishuDepartment {
  department_id: string
  parent_id: string
  name: string
  path: string
  depth: number
  member_count: number
}

export interface FeishuEmployee {
  id: string
  open_id: string
  employee_no: string
  name: string
  email: string
  mobile: string
  department_ids: string[]
  job_title: string
  is_activated: boolean
  is_resigned: boolean
  local_user_id: string
  local_is_active?: boolean
  local_roles?: string[]
  missing_at?: string
}

export interface FeishuOverview {
  departments: FeishuDepartment[]
  employees: FeishuEmployee[]
  total: number
  page: number
  page_size: number
}

export function getFeishuConfig(): Promise<FeishuConfig> {
  return unwrap(get<{ success: boolean; data: FeishuConfig }>('/api/v1/admin/feishu/config'))
}

export function updateFeishuConfig(payload: Partial<FeishuConfig>): Promise<void> {
  return put<{ success: boolean }>('/api/v1/admin/feishu/config', payload).then(() => undefined)
}

export function getFeishuStatus(): Promise<FeishuSyncStatus> {
  return unwrap(get<{ success: boolean; data: FeishuSyncStatus }>('/api/v1/admin/feishu/status'))
}

export function listFeishuRuns(limit = 20): Promise<FeishuSyncRun[]> {
  return unwrap(
    get<{ success: boolean; data: FeishuSyncRun[] }>('/api/v1/admin/feishu/runs', {
      params: { limit },
    }),
  )
}

export function getFeishuOverview(q: {
  keyword?: string
  department_id?: string
  only_missing?: boolean
  page?: number
  page_size?: number
}): Promise<FeishuOverview> {
  return unwrap(
    get<{ success: boolean; data: FeishuOverview }>('/api/v1/admin/feishu/overview', { params: q }),
  )
}

export function triggerFeishuSync(): Promise<FeishuSyncRun> {
  return unwrap(
    post<{ success: boolean; data: FeishuSyncRun }>('/api/v1/admin/feishu/sync'),
  )
}

/** 删除自定义角色（内置角色后端会拒绝）。 */
export function removePlatformRole(code: string): Promise<void> {
  return del<{ success: boolean }>(`/api/v1/admin/roles/${code}`).then(() => undefined)
}

export interface PlatformDepartmentRef {
  id: string
  name: string
}

/** 角色视角成员行：本地账号 + 通讯录投影 + 全部平台角色。 */
export interface PlatformRoleMember {
  user_id: string
  username: string
  email: string
  is_active: boolean
  is_system_admin: boolean
  employee_no: string
  name: string
  departments: PlatformDepartmentRef[]
  roles: string[]
}

/** 用户页「分配角色」弹窗的目标用户投影。 */
export interface RoleAssignUser {
  user_id: string
  username: string
  email: string
  name?: string
  roles: string[]
}

export interface PlatformRoleMemberPage {
  items: PlatformRoleMember[]
  total: number
  page: number
  page_size: number
}

/** 按角色分页查成员（角色页主从布局的成员页签）。 */
export function listPlatformRoleMembers(
  code: string,
  q: { keyword?: string; department_id?: string; page?: number; page_size?: number },
): Promise<PlatformRoleMemberPage> {
  return unwrap(
    get<{ success: boolean; data: PlatformRoleMemberPage }>(`/api/v1/admin/roles/${code}/users`, {
      params: q,
    }),
  )
}

/** 批量把角色授予本地账号（部门仅为筛选辅助，不做持久绑定）。 */
export function addPlatformRoleMembers(code: string, userIds: string[]): Promise<void> {
  return post<{ success: boolean }>(`/api/v1/admin/roles/${code}/users`, {
    user_ids: userIds,
  }).then(() => undefined)
}

/** 批量移出角色成员；末位超管且无系统管理员兜底时后端拒绝。 */
export function removePlatformRoleMembers(code: string, userIds: string[]): Promise<void> {
  return post<{ success: boolean }>(`/api/v1/admin/roles/${code}/users/remove`, {
    user_ids: userIds,
  }).then(() => undefined)
}

// ---------------------------------------------------------------------------
// S21 概览效率指标
// ---------------------------------------------------------------------------

export interface AdminEfficiencyDefinition {
  key: string
  name: string
  formula: string
  source: string
  refresh: string
}

export interface AdminEfficiencyPoint {
  date: string
  sessions: number
  messages: number
  tokens: number
}

export interface AdminEfficiencyDepartment {
  department_id: string
  name: string
  sessions: number
  messages: number
  tokens: number
  tokens_per_session: number
}

export interface AdminEfficiency {
  days: number
  sessions: number
  messages: number
  tokens: number
  tokens_per_session: number
  replies_per_k_tokens: number
  messages_per_session: number
  trend: AdminEfficiencyPoint[]
  departments: AdminEfficiencyDepartment[]
  definitions: AdminEfficiencyDefinition[]
}

/** 概览效率指标（Token 效率、趋势、部门横比、指标口径）。 */
export function getAdminEfficiency(days = 30): Promise<AdminEfficiency> {
  return get<AdminEfficiency>('/api/v1/admin/overview/efficiency', { params: { days } })
}

// ---------------------------------------------------------------------------
// S21 技能治理
// ---------------------------------------------------------------------------

export interface AdminSkillAgentRef {
  agent_id: string
  agent_name: string
  tenant_id: number
  missing: boolean
}

export interface AdminSkillGovernanceItem {
  catalog_id: string
  skill_name: string
  version: string
  description: string
  tenant_id: number
  tenant_name: string
  category: 'personal' | 'shared' | 'enterprise'
  installed: boolean
  installed_count: number
  enabled: boolean
  agent_count: number
  missing: boolean
  missing_count: number
  agent_refs: AdminSkillAgentRef[]
  departments: AdminDeptGrantTag[]
  created_at: string
  updated_at: string
}

export interface AdminSkillGovernanceSummary {
  catalog_count: number
  installed_count: number
  tenant_count: number
  agent_bound: number
  missing_count: number
}

export interface AdminSkillGovernancePage {
  items: AdminSkillGovernanceItem[]
  total: number
  page: number
  page_size: number
  summary: AdminSkillGovernanceSummary
}

export interface AdminSkillGovernanceQuery {
  tenant_id?: number
  keyword?: string
  category?: 'personal' | 'shared' | 'enterprise'
  department_id?: string
  page?: number
  page_size?: number
}

/** 技能治理清单（目录 + 安装 + 智能体使用 + 部门授权）。 */
export function listAdminSkillGovernance(q: AdminSkillGovernanceQuery): Promise<AdminSkillGovernancePage> {
  return get<AdminSkillGovernancePage>('/api/v1/admin/skills', { params: q })
}

/** 启停某空间下的技能安装记录（理由必填）。 */
export function toggleAdminSkill(payload: {
  tenant_id: number
  skill_name: string
  enabled: boolean
  reason: string
}): Promise<void> {
  return post<{ success: boolean }>('/api/v1/admin/skills/toggle', payload).then(() => undefined)
}

/** 技能开放给部门组织（重复授权=更新权限）。 */
export function grantAdminSkillDeptShare(payload: {
  tenant_id: number
  skill_name: string
  organization_id: string
  permission: 'viewer' | 'editor'
  reason: string
}): Promise<void> {
  return post<{ success: boolean }>('/api/v1/admin/skills/dept-share', payload).then(() => undefined)
}

/** 撤销技能部门授权。 */
export function revokeAdminSkillShare(shareId: string, reason: string): Promise<void> {
  return del<{ success: boolean }>(`/api/v1/admin/skills/shares/${shareId}`, { reason }).then(() => undefined)
}

/** 绑定/解绑技能到智能体。 */
export function bindAdminSkillAgent(payload: {
  tenant_id: number
  agent_id: string
  skill_name: string
  bound: boolean
  reason: string
}): Promise<void> {
  return post<{ success: boolean }>('/api/v1/admin/skills/agent-binding', payload).then(() => undefined)
}

/** 绑定/解绑知识库到智能体。 */
export function bindAdminAgentKB(payload: {
  tenant_id: number
  agent_id: string
  knowledge_base_id: string
  bound: boolean
  reason: string
}): Promise<void> {
  return post<{ success: boolean }>('/api/v1/admin/agents/kb-binding', payload).then(() => undefined)
}