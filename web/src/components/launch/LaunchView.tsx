import { useEffect, useState } from "react"
import {
  Check,
  ChevronDown,
  Play,
  Plus,
  RotateCcw,
  SlidersHorizontal,
} from "lucide-react"
import {
  api,
  GenerationPreset,
  GlobalStats,
  JobLLMOverride,
  ModelContextItem,
} from "@/lib/api"
import { Button } from "@/components/ui/button"
import { NumberStepper } from "@/components/ui/glass-controls"
import { AdvancedSettings } from "@/components/launch/AdvancedSettings"
import { cn } from "@/lib/utils"

function pluralArticles(n: number): string {
  const mod100 = n % 100
  const mod10 = n % 10
  if (mod100 >= 11 && mod100 <= 14) return "статей"
  if (mod10 === 1) return "статья"
  if (mod10 >= 2 && mod10 <= 4) return "статьи"
  return "статей"
}

const CATEGORY_LABELS: Record<ModelContextItem["category"], string> = {
  brand_voice: "Редполитика",
  facts: "Факты",
  products: "Продукты",
  restrictions: "Запреты",
  custom: "Другое",
}

interface LaunchViewProps {
  stats: GlobalStats | null
  presets: GenerationPreset[]
  contexts: ModelContextItem[]
  onPresetsChanged: () => void
  onJobCreated: (jobID: number, undoSeconds: number, host: string) => void
  onOpenContextsTab: () => void
}

export function LaunchView({
  stats,
  presets,
  contexts,
  onPresetsChanged,
  onJobCreated,
  onOpenContextsTab,
}: LaunchViewProps) {
  const [url, setUrl] = useState("")
  const [articlesCount, setArticlesCount] = useState(3)
  const [requirements, setRequirements] = useState("")
  const [customSeedsRaw, setCustomSeedsRaw] = useState("")
  const [showAdvanced, setShowAdvanced] = useState(false)

  const [selectedPresetID, setSelectedPresetID] = useState<number | null>(null)
  const [provider, setProvider] = useState("")
  const [model, setModel] = useState("")
  const [cheapModel, setCheapModel] = useState("")
  const [temperature, setTemperature] = useState("0.6")
  const [tone, setTone] = useState("")
  const [minWords, setMinWords] = useState("500")
  const [maxWords, setMaxWords] = useState("1500")
  const [enableLLMJudge, setEnableLLMJudge] = useState(true)

  const [selectedContextIDs, setSelectedContextIDs] = useState<number[]>([])
  const [requireApproval, setRequireApproval] = useState(false)
  const [undoDelay, setUndoDelay] = useState(5)

  const [savingPreset, setSavingPreset] = useState(false)
  const [newPresetName, setNewPresetName] = useState("")
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [presetMessage, setPresetMessage] = useState<string | null>(null)
  const [initializedPreset, setInitializedPreset] = useState(false)

  useEffect(() => {
    if (!initializedPreset && presets.length > 0) {
      const def = presets.find((p) => p.is_default) || presets[0]
      applyPreset(def)
      setInitializedPreset(true)
    }
  }, [presets, initializedPreset])

  function applyPreset(p: GenerationPreset) {
    setSelectedPresetID(p.id)
    setProvider(p.llm_provider || "")
    setModel(p.llm_model || "")
    setCheapModel(p.llm_cheap_model || "")
    setTemperature(p.temperature != null ? String(p.temperature) : "0.6")
    setTone(p.tone || "")
    setMinWords(p.min_words ? String(p.min_words) : "500")
    setMaxWords(p.max_words ? String(p.max_words) : "1500")
    setEnableLLMJudge(p.enable_llm_judge)
  }

  function resetConfig() {
    setSelectedPresetID(null)
    setProvider("")
    setModel("")
    setCheapModel("")
    setTemperature("0.6")
    setTone("")
    setMinWords("500")
    setMaxWords("1500")
    setEnableLLMJudge(true)
    setSelectedContextIDs([])
    setRequireApproval(false)
    setRequirements("")
    setCustomSeedsRaw("")
    setUndoDelay(5)
  }

  function toggleContext(id: number) {
    setSelectedContextIDs((prev) =>
      prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]
    )
  }

  async function handleSavePreset() {
    if (!newPresetName.trim()) return
    setError(null)
    try {
      const created = await api.createPreset({
        name: newPresetName.trim(),
        description: `Пользовательский шаблон (${provider || "default"})`,
        llm_provider: provider || null,
        llm_model: model || null,
        llm_cheap_model: cheapModel || null,
        temperature: parseFloat(temperature) || 0.6,
        tone: tone || null,
        min_words: parseInt(minWords, 10) || 500,
        max_words: parseInt(maxWords, 10) || 1500,
        enable_llm_judge: enableLLMJudge,
      })
      setNewPresetName("")
      setSavingPreset(false)
      setSelectedPresetID(created.id)
      setPresetMessage(`Шаблон «${created.name}» сохранён`)
      window.setTimeout(() => setPresetMessage(null), 3000)
      onPresetsChanged()
    } catch (err) {
      setError(err instanceof Error ? err.message : "Ошибка сохранения шаблона")
    }
  }

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    if (!url.trim()) {
      setError("Введите URL сайта (например, https://example.ru)")
      return
    }

    setSubmitting(true)
    setError(null)

    try {
      const override: JobLLMOverride = {
        enable_llm_judge: enableLLMJudge,
      }
      if (provider) override.provider = provider
      if (model.trim()) override.model = model.trim()
      if (cheapModel.trim()) override.cheap_model = cheapModel.trim()
      const parsedTemp = parseFloat(temperature)
      if (!Number.isNaN(parsedTemp) && parsedTemp > 0) override.temperature = parsedTemp
      if (tone.trim()) override.tone = tone.trim()
      const minW = parseInt(minWords, 10)
      const maxW = parseInt(maxWords, 10)
      if (!Number.isNaN(minW) && minW > 0) override.min_words = minW
      if (!Number.isNaN(maxW) && maxW > 0) override.max_words = maxW

      const customSeeds = customSeedsRaw
        .split(/[\n,]/)
        .map((s) => s.trim())
        .filter(Boolean)

      const idemKey = `ui-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`
      const res = await api.createJob(
        {
          url: url.trim(),
          articles_count: articlesCount,
          requirements: requirements.trim() || null,
          preset_id: selectedPresetID,
          context_ids: selectedContextIDs,
          llm_override: override,
          require_approval: requireApproval,
          custom_seeds: customSeeds.length > 0 ? customSeeds : undefined,
          delay_seconds: undoDelay,
        },
        idemKey
      )

      onJobCreated(res.id, undoDelay, url.trim())
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось создать задание")
    } finally {
      setSubmitting(false)
    }
  }

  const effectiveProvider = provider || stats?.default_provider || "openai"
  const effectiveModel =
    model.trim() ||
    stats?.providers.find((p) => p.id === effectiveProvider)?.model ||
    ""
  const isFreeOrLocal =
    effectiveProvider === "ollama" ||
    effectiveProvider === "mock" ||
    effectiveModel.endsWith(":free")
  const estimatedCost = isFreeOrLocal ? 0 : articlesCount * 0.03

  const customOverridesCount =
    (provider ? 1 : 0) +
    (model.trim() ? 1 : 0) +
    (cheapModel.trim() ? 1 : 0) +
    (tone.trim() ? 1 : 0) +
    (requirements.trim() ? 1 : 0) +
    (customSeedsRaw.trim() ? 1 : 0) +
    (requireApproval ? 1 : 0) +
    (!enableLLMJudge ? 1 : 0) +
    (undoDelay !== 5 ? 1 : 0)

  const activePreset = presets.find((p) => p.id === selectedPresetID)

  return (
    <div className="w-full space-y-3.5">
      {/* Primary Launch Card */}
      <section className="surface rounded-[24px] p-4 sm:p-5">
        <div className="mb-3 flex flex-wrap items-baseline justify-between gap-2">
          <h2 className="text-[15px] font-semibold text-[var(--text-primary)]">
            Новое задание на генерацию
          </h2>
          <p className="text-xs text-[var(--text-muted)]">
            Парсинг сайта → Wordstat → дедупликация тем → статьи с QC-проверкой
          </p>
        </div>

        <form onSubmit={handleSubmit} className="space-y-3">
          <div className="flex flex-col gap-2.5 sm:flex-row sm:items-stretch">
            <div className="min-w-0 flex-1">
              <label htmlFor="launch-url" className="sr-only">
                URL сайта
              </label>
              <input
                id="launch-url"
                type="text"
                value={url}
                onChange={(e) => setUrl(e.target.value)}
                placeholder="https://example.ru"
                autoComplete="url"
                className="field h-10 w-full rounded-full px-4 font-mono text-sm"
              />
            </div>

            <NumberStepper
              value={articlesCount}
              onChange={setArticlesCount}
              min={1}
              max={20}
              step={1}
              size="lg"
              formatSuffix={pluralArticles}
              ariaLabel="Количество статей"
              className="sm:w-[158px]"
            />

            <Button
              type="submit"
              variant="primary"
              size="lg"
              disabled={submitting}
              className="sm:px-6"
            >
              <Play className="h-3.5 w-3.5 fill-current" />
              <span>{submitting ? "Запуск..." : "Запустить генерацию"}</span>
            </Button>
          </div>

          {error && (
            <div
              role="alert"
              style={{
                backgroundColor: "var(--danger-soft)",
                borderColor: "var(--danger-border)",
                color: "var(--danger-text)",
              }}
              className="rounded-2xl border px-4 py-2.5 text-xs"
            >
              {error}
            </div>
          )}

          {/* Subtle meta summary line */}
          <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-[var(--text-muted)]">
            <span>
              Оценка:{" "}
              <span className="font-mono font-medium text-[var(--text-primary)]">
                ${estimatedCost.toFixed(2)}
              </span>
            </span>
            <span>
              Лимит задания:{" "}
              <span className="font-mono text-[var(--text-secondary)]">
                ${(stats?.job_budget_usd ?? 2).toFixed(2)}
              </span>
            </span>
            <span>
              Объём:{" "}
              <span className="font-mono text-[var(--text-secondary)]">
                {minWords}–{maxWords} слов
              </span>
            </span>
            <span>
              Провайдер:{" "}
              <span className="font-mono text-[var(--text-secondary)]">
                {effectiveProvider}
              </span>
            </span>
          </div>
        </form>
      </section>

      {/* Compact 2-column grid (natural heights, no side voids) */}
      <div className="grid items-start gap-3.5 lg:grid-cols-12">
        <div className="space-y-3.5 lg:col-span-7">
          {/* Presets Section */}
          <section className="surface rounded-[24px] p-4 sm:p-5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h3 className="text-sm font-semibold text-[var(--text-primary)]">
                  Шаблон настроек
                </h3>
                {activePreset?.description && (
                  <p className="mt-0.5 text-xs text-[var(--text-muted)]">
                    {activePreset.description}
                  </p>
                )}
              </div>

              <div className="flex flex-wrap items-center gap-1.5">
                {presetMessage && (
                  <span
                    className="text-xs font-medium"
                    style={{ color: "var(--success-text)" }}
                  >
                    {presetMessage}
                  </span>
                )}
                {savingPreset ? (
                  <div className="flex items-center gap-1.5">
                    <input
                      type="text"
                      value={newPresetName}
                      onChange={(e) => setNewPresetName(e.target.value)}
                      onKeyDown={(e) => {
                        if (e.key === "Enter") {
                          e.preventDefault()
                          handleSavePreset()
                        } else if (e.key === "Escape") {
                          setSavingPreset(false)
                        }
                      }}
                      placeholder="Название шаблона..."
                      className="field h-8 w-44 rounded-full px-3 text-xs"
                      autoFocus
                    />
                    <Button size="sm" variant="primary" onClick={handleSavePreset}>
                      <Check className="h-3.5 w-3.5" />
                      <span>Сохранить</span>
                    </Button>
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => setSavingPreset(false)}
                    >
                      Отмена
                    </Button>
                  </div>
                ) : (
                  <Button size="sm" variant="outline" onClick={() => setSavingPreset(true)}>
                    <Plus className="h-3.5 w-3.5" />
                    <span>Сохранить шаблон</span>
                  </Button>
                )}
                <Button size="sm" variant="ghost" onClick={resetConfig}>
                  <RotateCcw className="h-3.5 w-3.5" />
                  <span>Сбросить</span>
                </Button>
              </div>
            </div>

            <div className="mt-3 flex flex-wrap gap-2">
              {presets.map((p) => {
                const active = selectedPresetID === p.id
                return (
                  <button
                    key={p.id}
                    type="button"
                    onClick={() => applyPreset(p)}
                    className={cn(
                      "liquid-sheen cursor-pointer rounded-full px-3.5 py-1.5 text-xs font-medium [&>*]:relative [&>*]:z-10",
                      active
                        ? "liquid-glass-accent2"
                        : "liquid-glass-clear liquid-glass-interactive text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                    )}
                  >
                    <span>{p.name}</span>
                  </button>
                )
              })}
              {presets.length === 0 && (
                <span className="text-xs text-[var(--text-muted)]">
                  Шаблонов пока нет — используются настройки сервера по умолчанию.
                </span>
              )}
            </div>
          </section>

          {/* Collapsible Advanced Settings */}
          <section className="surface rounded-[24px] px-4 py-3.5 sm:px-5">
            <button
              type="button"
              onClick={() => setShowAdvanced((v) => !v)}
              aria-expanded={showAdvanced}
              className="flex w-full cursor-pointer items-center justify-between gap-2 text-left"
            >
              <span className="flex items-center gap-2 text-sm font-semibold text-[var(--text-primary)]">
                <SlidersHorizontal
                  className="h-4 w-4"
                  style={{
                    color:
                      customOverridesCount > 0
                        ? "var(--accent-2-text)"
                        : "var(--text-muted)",
                  }}
                />
                <span>Расширенные настройки</span>
                {customOverridesCount > 0 && (
                  <span
                    className="rounded-full border px-2 py-0.5 font-mono text-[11px] font-medium"
                    style={{
                      backgroundColor: "var(--accent-2-soft)",
                      borderColor: "var(--accent-2-border)",
                      color: "var(--accent-2-text)",
                    }}
                  >
                    {customOverridesCount}
                  </span>
                )}
              </span>
              <ChevronDown
                className={cn(
                  "h-4 w-4 text-[var(--text-muted)] transition-transform duration-150",
                  showAdvanced && "rotate-180"
                )}
              />
            </button>

            {showAdvanced && (
              <div className="mt-4">
                <AdvancedSettings
                  stats={stats}
                  provider={provider}
                  onProviderChange={setProvider}
                  model={model}
                  onModelChange={setModel}
                  cheapModel={cheapModel}
                  onCheapModelChange={setCheapModel}
                  temperature={temperature}
                  onTemperatureChange={setTemperature}
                  tone={tone}
                  onToneChange={setTone}
                  minWords={minWords}
                  onMinWordsChange={setMinWords}
                  maxWords={maxWords}
                  onMaxWordsChange={setMaxWords}
                  enableLLMJudge={enableLLMJudge}
                  onEnableLLMJudgeChange={setEnableLLMJudge}
                  requirements={requirements}
                  onRequirementsChange={setRequirements}
                  customSeedsRaw={customSeedsRaw}
                  onCustomSeedsRawChange={setCustomSeedsRaw}
                  requireApproval={requireApproval}
                  onRequireApprovalChange={setRequireApproval}
                  undoDelay={undoDelay}
                  onUndoDelayChange={setUndoDelay}
                />
              </div>
            )}
          </section>
        </div>

        {/* Brand Contexts Section */}
        <section className="surface rounded-[24px] p-4 sm:p-5 lg:col-span-5">
          <div className="flex items-center justify-between gap-2">
            <div>
              <h3 className="text-sm font-semibold text-[var(--text-primary)]">
                Контекст бренда
                {selectedContextIDs.length > 0 && (
                  <span
                    className="ml-2 rounded-full border px-2 py-0.5 font-mono text-[11px] font-medium"
                    style={{
                      backgroundColor: "var(--accent-2-soft)",
                      borderColor: "var(--accent-2-border)",
                      color: "var(--accent-2-text)",
                    }}
                  >
                    {selectedContextIDs.length}
                  </span>
                )}
              </h3>
              <p className="mt-0.5 text-xs text-[var(--text-muted)]">
                Факты компании, редполитика и ограничения.
              </p>
            </div>
            <Button size="sm" variant="ghost" onClick={onOpenContextsTab}>
              <span>Управлять →</span>
            </Button>
          </div>

          {contexts.length === 0 ? (
            <div className="mt-3 flex flex-wrap items-center justify-between gap-2.5 rounded-2xl border border-dashed border-[var(--border-strong)] px-3.5 py-2.5 text-xs text-[var(--text-secondary)]">
              <span>Контекстов пока нет.</span>
              <Button size="sm" variant="outline" onClick={onOpenContextsTab}>
                <Plus className="h-3.5 w-3.5" />
                <span>Добавить</span>
              </Button>
            </div>
          ) : (
            <div className="mt-3 grid gap-2 sm:grid-cols-2 lg:grid-cols-1 xl:grid-cols-2">
              {contexts.map((ctx) => {
                const checked = selectedContextIDs.includes(ctx.id)
                return (
                  <button
                    key={ctx.id}
                    type="button"
                    onClick={() => toggleContext(ctx.id)}
                    aria-pressed={checked}
                    className={cn(
                      "flex cursor-pointer items-start justify-between gap-2.5 rounded-2xl border p-3 text-left transition-colors",
                      checked
                        ? "border-[var(--accent-2-border)] bg-[var(--accent-2-soft)]"
                        : "border-[var(--border-default)] bg-[var(--bg-subtle)] hover:border-[var(--border-strong)]"
                    )}
                  >
                    <div className="min-w-0">
                      <div className="truncate text-xs font-medium text-[var(--text-primary)]">
                        {ctx.name}
                      </div>
                      <div className="mt-0.5 line-clamp-1 text-[11px] text-[var(--text-muted)]">
                        {ctx.content}
                      </div>
                    </div>
                    <span className="shrink-0 rounded-full border border-[var(--border-default)] bg-[var(--bg-surface)] px-2 py-0.5 text-[10px] text-[var(--text-secondary)]">
                      {CATEGORY_LABELS[ctx.category] || ctx.category}
                    </span>
                  </button>
                )
              })}
            </div>
          )}
        </section>
      </div>
    </div>
  )
}
