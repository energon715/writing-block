export interface ProviderInfo {
  id: string
  name: string
  base_url?: string
  model?: string
  cheap_model?: string
  configured: boolean
}

export interface GlobalStats {
  total_jobs: number
  active_jobs: number
  done_jobs: number
  completed_articles: number
  total_cost_usd: number
  daily_cost_usd: number
  daily_budget_usd: number
  job_budget_usd: number
  max_active_jobs: number
  default_provider: string
  fallback_providers: string[] | null
  keywords_source: string
  webhook_enabled: boolean
  providers: ProviderInfo[]
}

export interface JobSummary {
  id: number
  site_id: number
  site_host: string
  site_url: string
  status: string
  articles_count: number
  completed_articles: number
  require_approval: boolean
  preset_id?: number | null
  total_cost_usd: number
  last_error?: string | null
  archived_at?: string | null
  created_at: string
  updated_at: string
}

export interface JournalArticleItem {
  id: number
  job_id: number
  cluster_id: number
  site_host: string
  cluster_name: string
  status: string
  title?: string | null
  meta_title?: string | null
  meta_description?: string | null
  qc_report?: QCReport | null
  attempts: number
  last_error?: string | null
  is_archived: boolean
  created_at: string
  updated_at: string
}

export interface JobLLMOverride {
  provider?: string
  model?: string
  cheap_model?: string
  temperature?: number
  tone?: string
  target_audience?: string
  min_words?: number
  max_words?: number
  enable_llm_judge?: boolean
  extra_instructions?: string
  restrictions?: string
}

export interface JobDetail {
  id: number
  site_id: number
  status: string
  articles_count: number
  requirements?: string | null
  last_error?: string | null
  total_cost_usd: number
  require_approval: boolean
  preset_id?: number | null
  llm_config?: JobLLMOverride | null
  custom_seeds?: string[] | null
  context_ids?: number[]
  start_after: string
  cancelled_at?: string | null
  created_at: string
  updated_at: string
}

export interface ArticleSummary {
  id: number
  job_id: number
  cluster_id: number
  status: string
  title?: string | null
  meta_title?: string | null
  meta_description?: string | null
  attempts: number
  last_error?: string | null
  created_at: string
  updated_at: string
}

export interface ArticleBrief {
  main_keyword?: string
  secondary_keywords?: string[]
  intent?: string
  target_audience?: string
  tone?: string
  h1?: string
  h2_sections?: string[]
  min_words?: number
  max_words?: number
  site_facts?: string[]
  restrictions?: string[]
  extra_notes?: string
}

export interface QCReport {
  passed: boolean
  all_issues?: string[] | null
  programmatic: {
    passed: boolean
    word_count: number
    h1_count: number
    h2_count: number
    meta_title_len: number
    meta_description_len: number
    keyword_density: number
    issues?: string[] | null
  }
  judge?: {
    score: number
    passed: boolean
    issues?: string[] | null
    summary: string
  } | null
}

export interface ArticleDetail extends ArticleSummary {
  body?: string | null
  brief?: ArticleBrief | null
  qc_report?: QCReport | null
}

export interface ArticleVersion {
  id: number
  article_id: number
  version_num: number
  title?: string | null
  meta_title?: string | null
  meta_description?: string | null
  body?: string | null
  brief?: ArticleBrief | null
  qc_report?: QCReport | null
  reason: string
  created_at: string
}

export interface ClusterItem {
  id: number
  name: string
  intent?: string | null
  score: number
}

export interface KeywordItem {
  id: number
  cluster_id?: number | null
  phrase: string
  shows: number
  freq_group?: string | null
  score: number
  is_main: boolean
  is_excluded: boolean
}

export interface JobEventItem {
  id: number
  job_id: number
  article_id?: number | null
  event_type: string
  message: string
  metadata?: Record<string, unknown> | null
  created_at: string
}

export interface LLMCallItem {
  id: number
  article_id?: number | null
  step: string
  provider: string
  model: string
  prompt_tokens: number
  completion_tokens: number
  cost_usd: number
  duration_ms: number
  error?: string | null
  created_at: string
}

export interface GenerationPreset {
  id: number
  name: string
  description?: string | null
  is_default: boolean
  llm_provider?: string | null
  llm_model?: string | null
  llm_cheap_model?: string | null
  temperature?: number | null
  tone?: string | null
  target_audience?: string | null
  min_words?: number | null
  max_words?: number | null
  enable_llm_judge: boolean
  extra_instructions?: string | null
  restrictions?: string | null
  created_at: string
  updated_at: string
}

export interface ModelContextItem {
  id: number
  site_id?: number | null
  name: string
  category: "brand_voice" | "facts" | "products" | "restrictions" | "custom"
  content: string
  created_at: string
  updated_at: string
}

export function getStoredAPIKey(): string {
  return localStorage.getItem("unblo_api_key") || ""
}

export function setStoredAPIKey(key: string) {
  if (key.trim()) {
    localStorage.setItem("unblo_api_key", key.trim())
  } else {
    localStorage.removeItem("unblo_api_key")
  }
}

async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers)
  if (!headers.has("Content-Type") && init?.body) {
    headers.set("Content-Type", "application/json")
  }
  const key = getStoredAPIKey()
  if (key) {
    headers.set("X-API-Key", key)
  }

  const res = await fetch(path, { ...init, headers })
  if (res.status === 204) {
    return undefined as T
  }
  const text = await res.text()
  let parsed: unknown = null
  if (text) {
    try {
      parsed = JSON.parse(text)
    } catch {
      parsed = { error: text }
    }
  }
  if (!res.ok) {
    const msg =
      (parsed as { error?: string } | null)?.error ||
      `HTTP ${res.status} ${res.statusText}`
    throw new Error(msg)
  }
  return parsed as T
}

export const api = {
  health: () => apiFetch<{ status: string }>("/health"),
  stats: () => apiFetch<GlobalStats>("/api/v1/stats"),

  listJobs: (opts?: {
    status?: string
    archived?: "active" | "archived" | "all"
    q?: string
    limit?: number
    offset?: number
  }) => {
    const qs = new URLSearchParams({
      limit: String(opts?.limit ?? 30),
      offset: String(opts?.offset ?? 0),
      archived: opts?.archived ?? "active",
    })
    if (opts?.status) qs.set("status", opts.status)
    if (opts?.q) qs.set("q", opts.q)
    return apiFetch<{ jobs: JobSummary[]; total: number; limit: number; offset: number }>(
      `/api/v1/jobs?${qs.toString()}`
    )
  },

  archiveCompletedJobs: () =>
    apiFetch<{ archived_count: number; archived_ids: number[] }>(
      "/api/v1/jobs/archive-completed",
      { method: "POST" }
    ),
  archiveJob: (id: number) =>
    apiFetch<{ id: number; archived_at: string }>(`/api/v1/jobs/${id}/archive`, {
      method: "POST",
    }),
  unarchiveJob: (id: number) =>
    apiFetch<{ id: number; archived_at: null }>(`/api/v1/jobs/${id}/unarchive`, {
      method: "POST",
    }),
  deleteJob: (id: number) =>
    apiFetch<void>(`/api/v1/jobs/${id}`, { method: "DELETE" }),

  listArticlesJournal: (opts?: {
    status?: string
    archived?: "active" | "archived" | "all"
    q?: string
    limit?: number
    offset?: number
  }) => {
    const qs = new URLSearchParams({
      limit: String(opts?.limit ?? 20),
      offset: String(opts?.offset ?? 0),
      archived: opts?.archived ?? "all",
    })
    if (opts?.status) qs.set("status", opts.status)
    if (opts?.q) qs.set("q", opts.q)
    return apiFetch<{
      articles: JournalArticleItem[]
      total: number
      limit: number
      offset: number
    }>(`/api/v1/articles?${qs.toString()}`)
  },

  createJob: (
    payload: {
      url: string
      articles_count: number
      requirements?: string | null
      preset_id?: number | null
      context_ids?: number[]
      llm_override?: JobLLMOverride | null
      require_approval?: boolean
      custom_seeds?: string[]
      delay_seconds?: number
    },
    idempotencyKey?: string
  ) =>
    apiFetch<{
      id: number
      status: string
      estimated_cost_usd: number
      start_after: string
      deduplicated?: boolean
    }>("/api/v1/jobs", {
      method: "POST",
      headers: idempotencyKey ? { "Idempotency-Key": idempotencyKey } : undefined,
      body: JSON.stringify(payload),
    }),

  getJob: (id: number) => apiFetch<JobDetail>(`/api/v1/jobs/${id}`),
  cancelJob: (id: number) =>
    apiFetch<{ id: number; status: string }>(`/api/v1/jobs/${id}/cancel`, {
      method: "POST",
    }),
  retryJob: (id: number) =>
    apiFetch<{ id: number; status: string }>(`/api/v1/jobs/${id}/retry`, {
      method: "POST",
    }),
  approveJob: (id: number, articleIDs?: number[]) =>
    apiFetch<{ id: number; status: string }>(`/api/v1/jobs/${id}/approve`, {
      method: "POST",
      body: JSON.stringify({ article_ids: articleIDs || [] }),
    }),
  listJobArticles: (id: number) =>
    apiFetch<{ articles: ArticleSummary[] }>(`/api/v1/jobs/${id}/articles`),
  listJobKeywords: (id: number) =>
    apiFetch<{ clusters: ClusterItem[]; keywords: KeywordItem[] }>(
      `/api/v1/jobs/${id}/keywords`
    ),
  listJobEvents: (id: number) =>
    apiFetch<{ events: JobEventItem[] }>(`/api/v1/jobs/${id}/events`),
  listJobLLMCalls: (id: number) =>
    apiFetch<{ llm_calls: LLMCallItem[] }>(`/api/v1/jobs/${id}/llm-calls`),

  getArticle: (id: number) => apiFetch<ArticleDetail>(`/api/v1/articles/${id}`),
  listArticleVersions: (id: number) =>
    apiFetch<{ versions: ArticleVersion[] }>(`/api/v1/articles/${id}/versions`),
  restoreArticleVersion: (id: number, version: number) =>
    apiFetch<ArticleDetail>(`/api/v1/articles/${id}/restore/${version}`, {
      method: "POST",
    }),
  regenerateArticle: (id: number, feedback: string) =>
    apiFetch<{ id: number; job_id: number; status: string }>(
      `/api/v1/articles/${id}/regenerate`,
      {
        method: "POST",
        body: JSON.stringify({ feedback }),
      }
    ),

  listPresets: () =>
    apiFetch<{ presets: GenerationPreset[] }>("/api/v1/presets"),
  createPreset: (payload: Partial<GenerationPreset>) =>
    apiFetch<GenerationPreset>("/api/v1/presets", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  deletePreset: (id: number) =>
    apiFetch<void>(`/api/v1/presets/${id}`, { method: "DELETE" }),

  listContexts: () =>
    apiFetch<{ contexts: ModelContextItem[] }>("/api/v1/contexts"),
  createContext: (payload: {
    name: string
    category: ModelContextItem["category"]
    content: string
    site_id?: number | null
  }) =>
    apiFetch<ModelContextItem>("/api/v1/contexts", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  updateContext: (
    id: number,
    payload: {
      name: string
      category: ModelContextItem["category"]
      content: string
      site_id?: number | null
    }
  ) =>
    apiFetch<ModelContextItem>(`/api/v1/contexts/${id}`, {
      method: "PUT",
      body: JSON.stringify(payload),
    }),
  deleteContext: (id: number) =>
    apiFetch<void>(`/api/v1/contexts/${id}`, { method: "DELETE" }),
}
