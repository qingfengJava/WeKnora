import { del, get, post, put } from '@/utils/request'

/**
 * S22-S27 workspace governance API.
 *
 * Backend governance endpoints answer with { success: true, data } so every
 * helper below unwraps `data` and callers receive plain payloads.
 */

async function getGov<T = any>(url: string, config?: any): Promise<T> {
  const res = await get<{ success: boolean; data: T }>(url, config)
  return res?.data as T
}

async function postGov<T = any>(url: string, payload: any = {}): Promise<T> {
  const res = await post<{ success: boolean; data: T }>(url, payload)
  return res?.data as T
}

async function putGov<T = any>(url: string, payload: any = {}): Promise<T> {
  const res = await put<{ success: boolean; data: T }>(url, payload)
  return res?.data as T
}

async function delGov<T = any>(url: string): Promise<T> {
  const res = await del<{ success: boolean; data: T }>(url)
  return res?.data as T
}

// ---------- S22: platform skill catalog ----------

export interface GovPlatformSkill {
  id: string
  name: string
  version: string
  category: string
  description: string
  instructions?: string
  bundle_ref?: string
  bundle_sha256?: string
  enabled: boolean
  created_by?: string
  created_at?: string
  updated_at?: string
  // Only present on the space-side listing.
  adopted?: boolean
  tenant_catalog_id?: string
}

export interface GovPlatformSkillInput {
  name?: string
  version?: string
  category?: string
  description?: string
  instructions?: string
  bundle_ref?: string
  bundle_sha256?: string
  source_catalog_id?: string
}

export function listPlatformSkillCatalog(keyword = ''): Promise<GovPlatformSkill[]> {
  return getGov<GovPlatformSkill[]>('/api/v1/admin/skill-catalog', { params: keyword ? { keyword } : {} })
}

export function createPlatformSkillCatalog(payload: GovPlatformSkillInput): Promise<GovPlatformSkill> {
  return postGov<GovPlatformSkill>('/api/v1/admin/skill-catalog', payload)
}

export function updatePlatformSkillCatalog(id: string, payload: GovPlatformSkillInput): Promise<GovPlatformSkill> {
  return putGov<GovPlatformSkill>(`/api/v1/admin/skill-catalog/${id}`, payload)
}

export function deletePlatformSkillCatalog(id: string): Promise<any> {
  return delGov(`/api/v1/admin/skill-catalog/${id}`)
}

export function setPlatformSkillCatalogStatus(id: string, enabled: boolean, reason = ''): Promise<GovPlatformSkill> {
  return putGov<GovPlatformSkill>(`/api/v1/admin/skill-catalog/${id}/status`, { enabled, reason })
}

export function listSpacePlatformSkills(): Promise<GovPlatformSkill[]> {
  return getGov<GovPlatformSkill[]>('/api/v1/skills/platform-catalog')
}

export function adoptPlatformSkill(id: string): Promise<any> {
  return postGov(`/api/v1/skills/catalog/platform/${id}/adopt`, {})
}

// ---------- S25: message feedback (space side) ----------

export interface GovFeedbackPayload {
  rating: 'up' | 'down'
  reason_code?: string
  comment?: string
}

export function submitMessageFeedback(messageId: string, payload: GovFeedbackPayload): Promise<any> {
  return postGov(`/api/v1/messages/${messageId}/feedback`, payload)
}

export function deleteMessageFeedback(messageId: string): Promise<any> {
  return delGov(`/api/v1/messages/${messageId}/feedback`)
}

// ---------- S24: workspace detail & artifact tabs ----------

export interface GovQualityBrief {
  retrieval_requests: number
  hit_rate: number
  no_citation_rate: number
  fallback_rate: number
  downvote_rate: number
  effective_rate: number
  tokens_per_effective: number
}

export interface GovWorkspaceDetail {
  tenant_id: number
  name: string
  description: string
  status: string
  category: string
  storage_used_bytes: number
  storage_quota: number
  created_at: string
  member_count: number
  kb_count: number
  knowledge_count: number
  agent_count: number
  skill_count: number
  custom_model_count: number
  session_count: number
  message_count: number
  token_count: number
  quality?: GovQualityBrief
  risk_flags: string[]
  last_active_at?: string
}

export interface WorkspaceArtifactPage {
  tab: string
  items: Record<string, any>[]
  total: number
  page: number
  page_size: number
}

export function getWorkspaceDetail(id: string | number): Promise<GovWorkspaceDetail> {
  return getGov<GovWorkspaceDetail>(`/api/v1/admin/tenants/${id}/detail`)
}

export function listWorkspaceArtifacts(
  id: string | number,
  tab: string,
  params: { page?: number; page_size?: number; keyword?: string } = {},
): Promise<WorkspaceArtifactPage> {
  return getGov<WorkspaceArtifactPage>(`/api/v1/admin/tenants/${id}/artifacts`, {
    params: { tab, ...params },
  })
}

// ---------- S25: quality observability ----------

export interface GovQualityMetricRow {
  [key: string]: any
}

export interface GovQualityOverview {
  days: number
  group_by: string
  kpi: Record<string, any>
  trend: Record<string, any>[]
  groups: Record<string, any>[]
  definitions: { key: string; name: string; formula: string; source: string; refresh: string }[]
}

export interface GovTracePage {
  items: Record<string, any>[]
  total: number
  page: number
  page_size: number
}

export interface GovFeedbackSummary {
  days: number
  total: number
  up: number
  down: number
  up_rate: number
  down_rate: number
  reasons: { reason_code: string; count: number }[]
  groups: Record<string, any>[]
}

export function getQualityOverview(params: { days?: number; group_by?: string } = {}): Promise<GovQualityOverview> {
  return getGov<GovQualityOverview>('/api/v1/admin/quality/overview', { params })
}

export function listQualityTraces(params: Record<string, any> = {}): Promise<GovTracePage> {
  return getGov<GovTracePage>('/api/v1/admin/quality/traces', { params })
}

export function getQualityTrace(id: string): Promise<{ trace: Record<string, any>; feedback: Record<string, any>[] }> {
  return getGov(`/api/v1/admin/quality/traces/${id}`)
}

export function getQualityFeedbackSummary(days = 30): Promise<GovFeedbackSummary> {
  return getGov<GovFeedbackSummary>('/api/v1/admin/quality/feedback/summary', { params: { days } })
}

export function listQualityFollowups(days = 30): Promise<Record<string, any>[]> {
  return getGov<Record<string, any>[]>('/api/v1/admin/quality/followups', { params: { days } })
}

// ---------- S26: persistent evaluation ----------

export interface GovEvalDataset {
  id: string
  tenant_id: number
  name: string
  description: string
  version: number
  case_count: number
  created_by?: string
  created_at?: string
  updated_at?: string
}

export interface GovEvalCase {
  id: string
  dataset_id: string
  query: string
  expected_answer?: string
  golden_chunk_ids?: string[]
  golden_kb_ids?: string[]
  tags?: string[]
  source?: string
  created_at?: string
}

export function listEvalDatasets(): Promise<GovEvalDataset[]> {
  return getGov<GovEvalDataset[]>('/api/v1/admin/evaluation/datasets')
}

export function createEvalDataset(payload: { name: string; description?: string }): Promise<GovEvalDataset> {
  return postGov<GovEvalDataset>('/api/v1/admin/evaluation/datasets', payload)
}

export function updateEvalDataset(id: string, payload: { name?: string; description?: string }): Promise<GovEvalDataset> {
  return putGov<GovEvalDataset>(`/api/v1/admin/evaluation/datasets/${id}`, payload)
}

export function deleteEvalDataset(id: string): Promise<any> {
  return delGov(`/api/v1/admin/evaluation/datasets/${id}`)
}

export function listEvalCases(
  datasetId: string,
  params: { page?: number; page_size?: number } = {},
): Promise<{ items: GovEvalCase[]; total: number; page: number; page_size: number }> {
  return getGov(`/api/v1/admin/evaluation/datasets/${datasetId}/cases`, { params })
}

export function createEvalCase(datasetId: string, payload: Record<string, any>): Promise<GovEvalCase> {
  return postGov<GovEvalCase>(`/api/v1/admin/evaluation/datasets/${datasetId}/cases`, payload)
}

export function deleteEvalCase(caseId: string): Promise<any> {
  return delGov(`/api/v1/admin/evaluation/cases/${caseId}`)
}

export function createEvalTask(payload: Record<string, any>): Promise<Record<string, any>> {
  return postGov('/api/v1/admin/evaluation/tasks', payload)
}

export function listEvalTasks(params: { page?: number; page_size?: number } = {}): Promise<GovTracePage> {
  return getGov<GovTracePage>('/api/v1/admin/evaluation/tasks', { params })
}

export function getEvalTask(id: string): Promise<{ task: Record<string, any>; results: Record<string, any>[] }> {
  return getGov(`/api/v1/admin/evaluation/tasks/${id}`)
}

export function cancelEvalTask(id: string): Promise<any> {
  return postGov(`/api/v1/admin/evaluation/tasks/${id}/cancel`, {})
}

export function compareEvalTasks(verifyId: string, baselineId: string): Promise<Record<string, any>> {
  return getGov(`/api/v1/admin/evaluation/tasks/${verifyId}/compare`, { params: { baseline: baselineId } })
}

// ---------- S27: quality issues ----------

export function listQualityIssues(params: Record<string, any> = {}): Promise<GovTracePage> {
  return getGov<GovTracePage>('/api/v1/admin/quality/issues', { params })
}

export function createQualityIssue(payload: Record<string, any>): Promise<Record<string, any>> {
  return postGov('/api/v1/admin/quality/issues', payload)
}

export function getQualityIssue(id: string): Promise<{ issue: Record<string, any>; actions: Record<string, any>[] }> {
  return getGov(`/api/v1/admin/quality/issues/${id}`)
}

export function updateQualityIssue(id: string, payload: Record<string, any>): Promise<Record<string, any>> {
  return putGov(`/api/v1/admin/quality/issues/${id}`, payload)
}

export function addQualityIssueAction(id: string, payload: Record<string, any>): Promise<Record<string, any>> {
  return postGov(`/api/v1/admin/quality/issues/${id}/actions`, payload)
}

export function verifyQualityIssue(id: string, payload: Record<string, any>): Promise<Record<string, any>> {
  return postGov(`/api/v1/admin/quality/issues/${id}/verify`, payload)
}
