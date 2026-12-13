import { useState, useEffect } from "react"
import {
  Play,
  SlidersHorizontal,
  Sparkles,
  Hash,
  BookMarked,
  Plus,
  RotateCcw,
  Check,
  ShieldCheck,
  Clock,
  Cpu,
  X,
} from "lucide-react"
import {
  api,
  GenerationPreset,
  GlobalStats,
  JobLLMOverride,
  ModelContextItem,
} from "@/lib/api"
import { LiquidButton } from "@/components/ui/button"
import { GlassNumberStepper, GlassSelect } from "@/components/ui/glass-controls"
import { GLOSSARY, InfoLabel, InfoTooltip } from "@/components/ui/info-tooltip"
import { UnbloMark } from "@/components/UnbloBrand"
import { cn } from "@/lib/utils"

function pluralArticles(n: number): string {
  const mod100 = n % 100
  const mod10 = n % 10
  if (mod100 >= 11 && mod100 <= 14) return "статей"
  if (mod10 === 1) return "статья"
  if (mod10 >= 2 && mod10 <= 4) return "статьи"
  return "статей"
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

  // Preset & per-job LLM / SEO overrides
  const [selectedPresetID, setSelectedPresetID] = useState<number | null>(null)
  const [provider, setProvider] = useState("")
  const [model, setModel] = useState("")
  const [cheapModel, setCheapModel] = useState("")
  const [temperature, setTemperature] = useState("0.6")
  const [tone, setTone] = useState("")
  const [minWords, setMinWords] = useState("500")
  const [maxWords, setMaxWords] = useState("1500")
  const [enableLLMJudge, setEnableLLMJudge] = useState(true)

  // Contexts, Approval & Undo delay
  const [selectedContextIDs, setSelectedContextIDs] = useState<number[]>([])
  const [requireApproval, setRequireApproval] = useState(false)
  const [undoDelay, setUndoDelay] = useState(5)

  // Save Preset inline modal
  const [savingPreset, setSavingPreset] = useState(false)
  const [newPresetName, setNewPresetName] = useState("")

  // Submit state
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [presetMessage, setPresetMessage] = useState<string | null>(null)

  useEffect(() => {
    if (selectedPresetID === null && presets.length > 0) {
      const def = presets.find((p) => p.is_default) || presets[0]
      applyPreset(def)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [presets])

  useEffect(() => {
    if (!showAdvanced) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setShowAdvanced(false)
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [showAdvanced])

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
      setTimeout(() => setPresetMessage(null), 3000)
      onPresetsChanged()
    } catch (err) {
      setError(err instanceof Error ? err.message : "Ошибка сохранения шаблона")
    }
  }

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    if (!url.trim()) {
      setError("Введите URL сайта (например, https://smile-dent.ru)")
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
  const isFreeOrLocal = effectiveProvider === "ollama" || effectiveProvider === "mock"
  const estimatedCost = isFreeOrLocal ? 0 : articlesCount * 0.03
  const activeAdvancedCount =
    (requirements.trim() ? 1 : 0) +
    (customSeedsRaw.trim() ? 1 : 0) +
    (requireApproval ? 1 : 0) +
    (undoDelay !== 5 ? 1 : 0)

  return (
    <div className="mx-auto flex w-full max-w-[1440px] flex-col gap-3 px-4 py-3 lg:h-full lg:overflow-hidden">
      {/* COMPACT HERO LAUNCH ISLAND (fits single viewport without page scroll) */}
      <section className="glass-island relative shrink-0 overflow-visible rounded-[24px] px-5 py-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-3">
            <UnbloMark size={40} />
            <div>
              <h1 className="text-lg font-extrabold tracking-tight text-white md:text-xl">
                Запустите конвейер SEO-статей
              </h1>
              <p className="text-xs text-[#BFAED0]">
                Краулинг → Яндекс.Вордстат → pgvector-дедупликация → Бриф → Статья →{" "}
                <InfoLabel
                  label="QC-проверка"
                  title={GLOSSARY.qc.title}
                  description={GLOSSARY.qc.description}
                  badge={GLOSSARY.qc.badge}
                  details={[...GLOSSARY.qc.details]}
                  side="bottom"
                  className="text-[#F8C630]"
                />
              </p>
            </div>
          </div>

          {/* Live Meta Pills with Hover Info */}
          <div className="flex flex-wrap items-center gap-2 font-mono text-[11px] text-[#C7B6D6]">
            <InfoTooltip
              title="Ориентировочная стоимость"
              badge={effectiveProvider}
              description="Примерная оценка затрат LLM на генерацию брифов, текстов и QC-проверку. Для Ollama, Mock и :free моделей стоимость $0.00."
              details={[
                { label: "Статей", value: String(articlesCount), accent: "gold" },
                { label: "Провайдер", value: effectiveProvider, accent: "violet" },
              ]}
              side="bottom"
            >
              <span className="cursor-help rounded-full border border-white/10 bg-[#180E22]/85 px-2.5 py-1">
                Оценка:{" "}
                <strong className="text-[#F8C630]">${estimatedCost.toFixed(2)}</strong>
              </span>
            </InfoTooltip>

            <InfoTooltip
              title={GLOSSARY.jobBudget.title}
              badge={GLOSSARY.jobBudget.badge}
              description={GLOSSARY.jobBudget.description}
              side="bottom"
            >
              <span className="cursor-help rounded-full border border-white/10 bg-[#180E22]/85 px-2.5 py-1">
                Лимит:{" "}
                <strong className="text-[#E9DFF2]">
                  ${(stats?.job_budget_usd ?? 2).toFixed(2)}
                </strong>
              </span>
            </InfoTooltip>

            <InfoTooltip
              title={GLOSSARY.brandContext.title}
              badge={`${selectedContextIDs.length} выбр.`}
              description={GLOSSARY.brandContext.description}
              side="bottom"
            >
              <span className="cursor-help rounded-full border border-white/10 bg-[#180E22]/85 px-2.5 py-1">
                Контекстов:{" "}
                <strong className="text-[#E9DFF2]">{selectedContextIDs.length}</strong>
              </span>
            </InfoTooltip>

            <button
              type="button"
              onClick={() => setShowAdvanced(true)}
              className={cn(
                "inline-flex cursor-pointer items-center gap-1.5 rounded-full border px-3 py-1 font-sans text-[11px] font-medium transition",
                activeAdvancedCount > 0 || showAdvanced
                  ? "border-[#F8C630]/60 bg-[#F8C630]/18 text-[#F8C630]"
                  : "border-[#F8C630]/35 bg-[#F8C630]/10 text-[#F8C630] hover:bg-[#F8C630]/20"
              )}
            >
              <SlidersHorizontal className="h-3 w-3" />
              <span>Доп. опции</span>
              {activeAdvancedCount > 0 && (
                <span className="inline-flex h-4 min-w-4 items-center justify-center rounded-full bg-[#F8C630] px-1 font-mono text-[10px] font-bold text-[#170D21]">
                  {activeAdvancedCount}
                </span>
              )}
            </button>
          </div>
        </div>

        {/* Main Launch Form Row */}
        <form onSubmit={handleSubmit} className="mt-3.5 space-y-2.5">
          <div className="flex flex-col gap-2.5 md:flex-row md:items-center">
            <div className="glass-field flex flex-1 items-center gap-2 rounded-2xl px-4 py-2">
              <input
                type="text"
                value={url}
                onChange={(e) => setUrl(e.target.value)}
                placeholder="https://smile-dent.ru"
                className="w-full bg-transparent font-mono text-sm text-white placeholder:text-[#8E7AA3] focus:outline-none"
              />
              <InfoTooltip
                title="Адрес целевого сайта"
                badge="Краулер"
                description="Unblo проверит robots.txt и sitemap.xml, проанализирует страницы сайта (с SSRF-защитой) и подберёт темы, которых ещё нет на сайте."
                side="bottom"
              >
                <span className="cursor-help rounded-md bg-[#371949] px-2 py-0.5 font-mono text-[10px] font-semibold text-[#C7B6D6]">
                  URL
                </span>
              </InfoTooltip>
            </div>

            <GlassNumberStepper
              value={articlesCount}
              onChange={setArticlesCount}
              min={1}
              max={20}
              step={1}
              size="lg"
              accent="gold"
              formatSuffix={pluralArticles}
              ariaLabel="Количество статей"
              className="md:w-[162px]"
            />

            <LiquidButton
              type="submit"
              variant="coral"
              size="xl"
              disabled={submitting}
              className="h-[46px] min-w-[220px] rounded-2xl"
            >
              <Play className="h-4 w-4 fill-current" />
              <span>{submitting ? "Запускаем..." : "Запустить генерацию"}</span>
            </LiquidButton>
          </div>

          {error && (
            <div className="rounded-xl border border-[#E54F6D]/50 bg-[#E54F6D]/15 px-3.5 py-2 text-left text-xs text-[#FFB3C1]">
              {error}
            </div>
          )}
        </form>
      </section>

      {/* PRESETS STRIP (single compact line with tooltips on every preset) */}
      <section className="glass-island flex shrink-0 flex-wrap items-center justify-between gap-2.5 rounded-2xl px-4 py-2.5">
        <div className="flex flex-wrap items-center gap-2">
          <InfoLabel
            label="Шаблоны:"
            title="Шаблоны настроек (Presets)"
            badge="1 клик"
            description="Сохранённые наборы параметров (провайдер, модель, temperature, объём слов, LLM-судья). Наведите на любой шаблон, чтобы увидеть его состав."
            className="mr-0.5 text-xs font-medium text-[#BFAED0]"
          />
          {presets.map((p) => {
            const active = selectedPresetID === p.id
            return (
              <InfoTooltip
                key={p.id}
                title={p.name}
                badge={p.llm_provider || "default"}
                description={
                  p.description || "Пресет параметров генерации и контроля качества."
                }
                details={[
                  {
                    label: "Объём",
                    value: `${p.min_words || 500}–${p.max_words || 1500} слов`,
                    accent: "gold",
                  },
                  {
                    label: "Temperature",
                    value: String(p.temperature ?? 0.6),
                    accent: "violet",
                  },
                  {
                    label: "LLM-судья (QC+)",
                    value: p.enable_llm_judge ? "Включён" : "Выключен",
                    accent: p.enable_llm_judge ? "emerald" : "coral",
                  },
                ]}
                side="top"
              >
                <button
                  type="button"
                  onClick={() => applyPreset(p)}
                  className={cn(
                    "inline-flex cursor-pointer items-center gap-2 rounded-full border px-3 py-1 text-xs font-medium transition-all",
                    active
                      ? "border-[#F8C630]/60 bg-[#724E91]/55 text-white shadow-[0_0_16px_rgba(114,78,145,0.45)]"
                      : "border-white/10 bg-[#180E22]/75 text-[#C7B6D6] hover:border-white/25 hover:text-white"
                  )}
                >
                  <span
                    className={cn(
                      "h-1.5 w-1.5 rounded-full",
                      active ? "bg-[#F8C630]" : "bg-[#E54F6D]"
                    )}
                  />
                  <span>{p.name}</span>
                </button>
              </InfoTooltip>
            )
          })}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {presetMessage && (
            <span className="rounded-full bg-emerald-500/20 px-2.5 py-1 text-[11px] text-emerald-300">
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
                  }
                }}
                placeholder="Название шаблона..."
                className="glass-field h-8 rounded-full px-3 text-xs text-white placeholder:text-[#8E7AA3]"
              />
              <LiquidButton size="sm" variant="gold" onClick={handleSavePreset}>
                <Check className="h-3.5 w-3.5" />
                <span>Сохранить</span>
              </LiquidButton>
              <LiquidButton
                size="sm"
                variant="ghost"
                onClick={() => setSavingPreset(false)}
              >
                Отмена
              </LiquidButton>
            </div>
          ) : (
            <LiquidButton
              size="sm"
              variant="gold"
              onClick={() => setSavingPreset(true)}
            >
              <Plus className="h-3.5 w-3.5" />
              <span>Сохранить шаблон</span>
            </LiquidButton>
          )}

          <button
            type="button"
            onClick={resetConfig}
            className="inline-flex cursor-pointer items-center gap-1 rounded-xl border border-white/10 bg-[#180E22]/70 px-2.5 py-1.5 text-xs text-[#C7B6D6] transition hover:border-white/25 hover:text-white"
          >
            <RotateCcw className="h-3 w-3" />
            <span>Сбросить</span>
          </button>
        </div>
      </section>

      {/* 3 GLASS CONFIGURATION CARDS (fill remaining height cleanly, zero page scroll) */}
      <section className="grid min-h-0 flex-1 gap-3.5 lg:grid-cols-3">
        {/* Card 1: LLM Providers */}
        <div className="glass-island flex min-h-0 flex-col justify-between rounded-[24px] p-4.5">
          <div className="space-y-3">
            <div className="flex items-center gap-2.5">
              <div className="flex h-8 w-8 items-center justify-center rounded-xl border border-[#F8C630]/35 bg-[#F8C630]/15 text-[#F8C630]">
                <Cpu className="h-4 w-4" />
              </div>
              <div>
                <h3 className="text-sm font-bold text-white">LLM-провайдеры</h3>
                <p className="text-[11px] text-[#BFAED0]">
                  Нейросеть на текущее задание
                </p>
              </div>
            </div>

            <div className="space-y-2.5">
              <div>
                <div className="mb-1 flex items-center text-[11px] font-medium text-[#C7B6D6]">
                  <InfoLabel
                    label="Провайдер"
                    title="Выбор LLM-провайдера"
                    badge="Router"
                    description="Можно переопределить нейросеть точечно на это задание: облачный OpenRouter/OpenAI, бесплатная локальная Ollama, Codex CLI или мгновенный Mock."
                  />
                </div>
                <GlassSelect
                  value={provider}
                  onChange={setProvider}
                  options={[
                    {
                      value: "",
                      label: `По умолчанию (${stats?.default_provider || "server"})`,
                      hint: "Основной + автоматический Fallback",
                      dotColor: "#F8C630",
                    },
                    {
                      value: "openai",
                      label: "OpenRouter / OpenAI API",
                      hint: "Внешняя облачная модель",
                      dotColor: "#E54F6D",
                    },
                    {
                      value: "ollama",
                      label: "Ollama (локальная, $0)",
                      hint: "Запуск на локальном сервере",
                      dotColor: "#9B72CF",
                    },
                    {
                      value: "codex_cli",
                      label: "Codex CLI",
                      hint: "Через локальный бинарник codex",
                      dotColor: "#7E6BFF",
                    },
                    {
                      value: "mock",
                      label: "Mock (быстрый тест)",
                      hint: "Без траты токенов и API-ключей",
                      dotColor: "#C7B6D6",
                    },
                  ]}
                />
              </div>

              <div>
                <div className="mb-1 flex items-center text-[11px] font-medium text-[#C7B6D6]">
                  <InfoLabel
                    label="Основная модель"
                    title="Основная модель генерации"
                    badge="Бриф · Статья · QC"
                    description="Имя модели у выбранного провайдера (например meta/muse-ember-1.1:free или qwen2.5:7b). Оставьте пустым — сервис использует модель по умолчанию."
                  />
                </div>
                <input
                  type="text"
                  value={model}
                  onChange={(e) => setModel(e.target.value)}
                  placeholder="Авто (модель по умолчанию)"
                  className="glass-field h-9 w-full rounded-xl px-3 font-mono text-xs text-white placeholder:text-[#7E6B94]"
                />
              </div>

              <div className="grid grid-cols-2 gap-2.5">
                <div>
                  <div className="mb-1 flex items-center text-[11px] font-medium text-[#C7B6D6]">
                    <InfoLabel
                      label="Дешёвая модель"
                      title={GLOSSARY.cheapModel.title}
                      badge={GLOSSARY.cheapModel.badge}
                      description={GLOSSARY.cheapModel.description}
                    />
                  </div>
                  <input
                    type="text"
                    value={cheapModel}
                    onChange={(e) => setCheapModel(e.target.value)}
                    placeholder="auto"
                    className="glass-field h-9 w-full rounded-xl px-3 font-mono text-xs text-white placeholder:text-[#7E6B94]"
                  />
                </div>
                <div>
                  <div className="mb-1 flex items-center text-[11px] font-medium text-[#C7B6D6]">
                    <InfoLabel
                      label="Temperature"
                      title={GLOSSARY.temperature.title}
                      badge={GLOSSARY.temperature.badge}
                      description={GLOSSARY.temperature.description}
                    />
                  </div>
                  <GlassNumberStepper
                    value={parseFloat(temperature) || 0.6}
                    onChange={(v) => setTemperature(v.toFixed(1))}
                    min={0}
                    max={1.5}
                    step={0.1}
                    decimals={1}
                    accent="gold"
                    ariaLabel="Temperature"
                  />
                </div>
              </div>
            </div>
          </div>

          <div className="mt-3 flex items-center justify-between rounded-xl border border-white/10 bg-[#170D21]/75 px-3 py-2">
            <InfoLabel
              label="Проверка LLM-судьёй (QC+)"
              title={GLOSSARY.llmJudge.title}
              badge={GLOSSARY.llmJudge.badge}
              description={GLOSSARY.llmJudge.description}
              className="text-xs text-[#E9DFF2]"
            />
            <button
              type="button"
              role="switch"
              aria-checked={enableLLMJudge}
              onClick={() => setEnableLLMJudge((v) => !v)}
              className={cn(
                "relative inline-flex h-5 w-10 cursor-pointer items-center rounded-full transition-colors",
                enableLLMJudge ? "bg-[#F8C630]" : "bg-white/15"
              )}
            >
              <span
                className={cn(
                  "inline-block h-3.5 w-3.5 transform rounded-full bg-[#170D21] transition-transform",
                  enableLLMJudge ? "translate-x-5.5" : "translate-x-1"
                )}
              />
            </button>
          </div>
        </div>

        {/* Card 2: Semantics & Content Style */}
        <div className="glass-island flex min-h-0 flex-col justify-between rounded-[24px] p-4.5">
          <div className="space-y-3">
            <div className="flex items-center gap-2.5">
              <div className="flex h-8 w-8 items-center justify-center rounded-xl border border-[#7E6BFF]/40 bg-[#7E6BFF]/15 text-[#B4A7FF]">
                <Hash className="h-4 w-4" />
              </div>
              <div>
                <h3 className="text-sm font-bold text-white">Семантика и стиль</h3>
                <p className="text-[11px] text-[#BFAED0]">
                  Яндекс.Вордстат, объём и тон
                </p>
              </div>
            </div>

            <div className="space-y-2.5">
              <div className="flex items-center justify-between rounded-xl border border-white/10 bg-[#170D21]/75 px-3 py-2">
                <InfoLabel
                  label="Источник ключей"
                  title={GLOSSARY.wordstat.title}
                  badge={GLOSSARY.wordstat.badge}
                  description={GLOSSARY.wordstat.description}
                  className="text-xs text-[#C7B6D6]"
                />
                <span className="font-mono text-[11px] font-semibold text-[#F8C630]">
                  {stats?.keywords_source === "wordstat"
                    ? "Яндекс.Вордстат (Live)"
                    : "Mock-фикстуры"}
                </span>
              </div>

              <div>
                <div className="mb-1 flex items-center text-[11px] font-medium text-[#C7B6D6]">
                  <InfoLabel
                    label="Тон и подача статьи"
                    title="Тон текста (Tone of Voice)"
                    badge="Стиль"
                    description="Передаётся в бриф и промпт генерации. Задаёт интонацию (экспертная, дружелюбная, официальная, без воды и канцеляризмов)."
                  />
                </div>
                <input
                  type="text"
                  value={tone}
                  onChange={(e) => setTone(e.target.value)}
                  placeholder="Экспертный, дружелюбный, без канцеляризмов"
                  className="glass-field h-9 w-full rounded-xl px-3 text-xs text-white placeholder:text-[#7E6B94]"
                />
              </div>

              <div className="grid grid-cols-2 gap-2.5">
                <div>
                  <div className="mb-1 flex items-center text-[11px] font-medium text-[#C7B6D6]">
                    <InfoLabel
                      label="Мин. слов"
                      title="Минимальный объём статьи"
                      badge="SEO-контроль"
                      description="Нижний порог объёма текста. Проверяется программным QC (goldmark); при сильном недоборе статья пойдёт на перегенерацию."
                    />
                  </div>
                  <GlassNumberStepper
                    value={parseInt(minWords, 10) || 500}
                    onChange={(v) => setMinWords(String(v))}
                    min={200}
                    max={4000}
                    step={100}
                    ariaLabel="Минимум слов"
                  />
                </div>
                <div>
                  <div className="mb-1 flex items-center text-[11px] font-medium text-[#C7B6D6]">
                    <InfoLabel
                      label="Макс. слов"
                      title="Максимальный объём статьи"
                      badge="SEO-контроль"
                      description="Верхний ориентир объёма, который передаётся в бриф, чтобы модель не растягивала текст лишней «водой»."
                    />
                  </div>
                  <GlassNumberStepper
                    value={parseInt(maxWords, 10) || 1500}
                    onChange={(v) => setMaxWords(String(v))}
                    min={300}
                    max={5000}
                    step={100}
                    ariaLabel="Максимум слов"
                  />
                </div>
              </div>
            </div>
          </div>

          <div className="mt-3 flex items-center justify-between rounded-xl border border-white/10 bg-[#170D21]/75 px-3 py-2 font-mono text-[11px] text-[#C7B6D6]">
            <InfoLabel
              label="Дневной лимит"
              title={GLOSSARY.dailyBudget.title}
              badge={GLOSSARY.dailyBudget.badge}
              description={GLOSSARY.dailyBudget.description}
              className="font-sans text-xs text-[#C7B6D6]"
            />
            <span className="text-[#F8C630]">
              ${(stats?.daily_cost_usd ?? 0).toFixed(3)} / $
              {(stats?.daily_budget_usd ?? 10).toFixed(2)}
            </span>
          </div>
        </div>

        {/* Card 3: Brand Contexts & Publishing */}
        <div className="glass-island flex min-h-0 flex-col justify-between rounded-[24px] p-4.5">
          <div className="flex min-h-0 flex-1 flex-col gap-3">
            <div className="flex shrink-0 items-center justify-between">
              <div className="flex items-center gap-2.5">
                <div className="flex h-8 w-8 items-center justify-center rounded-xl border border-[#E54F6D]/40 bg-[#E54F6D]/15 text-[#FF9DB0]">
                  <BookMarked className="h-4 w-4" />
                </div>
                <div>
                  <InfoLabel
                    label={<span className="text-sm font-bold text-white">Контекст модели</span>}
                    title={GLOSSARY.brandContext.title}
                    badge={GLOSSARY.brandContext.badge}
                    description={GLOSSARY.brandContext.description}
                  />
                  <p className="text-[11px] text-[#BFAED0]">
                    Факты бренда, редполитика, запреты
                  </p>
                </div>
              </div>

              <button
                type="button"
                onClick={onOpenContextsTab}
                className="cursor-pointer rounded-lg border border-white/10 bg-white/[0.05] px-2.5 py-1 text-[11px] font-medium text-[#E9DFF2] hover:bg-white/[0.12]"
              >
                Управлять →
              </button>
            </div>

            {contexts.length === 0 ? (
              <div className="flex flex-1 flex-col items-center justify-center rounded-2xl border border-dashed border-white/15 bg-[#170D21]/60 p-4 text-center">
                <Sparkles className="mb-1.5 h-5 w-5 text-[#F8C630]" />
                <p className="max-w-[260px] text-xs leading-relaxed text-[#C7B6D6]">
                  Добавьте редполитику, прайс-лист или оговорки бренда, чтобы модель
                  опиралась на факты без галлюцинаций.
                </p>
                <LiquidButton
                  size="sm"
                  variant="outline"
                  onClick={onOpenContextsTab}
                  className="mt-2.5"
                >
                  <Plus className="h-3.5 w-3.5" />
                  <span>Добавить контекст</span>
                </LiquidButton>
              </div>
            ) : (
              <div className="min-h-0 flex-1 space-y-2 overflow-y-auto pr-1">
                {contexts.map((ctx) => {
                  const checked = selectedContextIDs.includes(ctx.id)
                  return (
                    <InfoTooltip
                      key={ctx.id}
                      title={ctx.name}
                      badge={ctx.category}
                      description={ctx.content.slice(0, 220) + (ctx.content.length > 220 ? "…" : "")}
                      className="w-full"
                    >
                      <button
                        type="button"
                        onClick={() => toggleContext(ctx.id)}
                        className={cn(
                          "flex w-full cursor-pointer items-start justify-between gap-2 rounded-xl border p-2.5 text-left transition",
                          checked
                            ? "border-[#E54F6D]/60 bg-[#E54F6D]/15 text-white"
                            : "border-white/10 bg-[#170D21]/70 text-[#C7B6D6] hover:border-white/25"
                        )}
                      >
                        <div className="min-w-0">
                          <div className="truncate text-xs font-semibold">
                            {ctx.name}
                          </div>
                          <div className="mt-0.5 line-clamp-1 text-[11px] text-[#BFAED0]">
                            {ctx.content}
                          </div>
                        </div>
                        <span className="shrink-0 rounded-md bg-white/10 px-1.5 py-0.5 font-mono text-[10px] text-[#F8C630]">
                          {ctx.category}
                        </span>
                      </button>
                    </InfoTooltip>
                  )
                })}
              </div>
            )}
          </div>

          <div className="mt-3 flex shrink-0 items-center justify-between rounded-xl border border-white/10 bg-[#170D21]/75 px-3 py-2 text-xs">
            <InfoLabel
              label="Webhook-публикация"
              title={GLOSSARY.webhook.title}
              badge={GLOSSARY.webhook.badge}
              description={GLOSSARY.webhook.description}
              className="text-xs text-[#C7B6D6]"
            />
            <span
              className={cn(
                "font-mono text-[11px] font-semibold",
                stats?.webhook_enabled ? "text-emerald-300" : "text-[#BFAED0]"
              )}
            >
              {stats?.webhook_enabled ? "Активен" : "Выдача через API"}
            </span>
          </div>
        </div>
      </section>

      {/* ADVANCED OPTIONS GLASS MODAL (keeps page height fixed at 1 viewport!) */}
      {showAdvanced && (
        <div
          onClick={() => setShowAdvanced(false)}
          className="fixed inset-0 z-50 flex items-center justify-center bg-[#0B0512]/70 p-4 backdrop-blur-sm"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="glass-popover w-full max-w-[760px] rounded-3xl p-6"
          >
            <div className="mb-4 flex items-center justify-between">
              <div className="flex items-center gap-2.5">
                <SlidersHorizontal className="h-4 w-4 text-[#F8C630]" />
                <h3 className="text-base font-bold text-white">
                  Дополнительные опции запуска
                </h3>
              </div>
              <button
                type="button"
                onClick={() => setShowAdvanced(false)}
                className="flex h-8 w-8 cursor-pointer items-center justify-center rounded-xl bg-white/[0.06] text-[#C7B6D6] hover:bg-white/[0.12] hover:text-white"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="grid gap-4 md:grid-cols-2">
              <div className="space-y-2">
                <label className="block text-xs font-semibold text-[#E9DFF2]">
                  Дополнительные требования к статьям
                </label>
                <textarea
                  rows={4}
                  value={requirements}
                  onChange={(e) => setRequirements(e.target.value)}
                  placeholder="Например: пиши живым языком для пациентов, добавляй таблицы сравнения, избегай сложных терминов"
                  className="glass-field w-full rounded-xl p-3 text-xs text-white placeholder:text-[#8E7AA3]"
                />
              </div>

              <div className="space-y-2">
                <div className="text-xs font-semibold text-[#E9DFF2]">
                  <InfoLabel
                    label="Свои затравки / Seeds (опционально)"
                    title={GLOSSARY.seeds.title}
                    badge={GLOSSARY.seeds.badge}
                    description={GLOSSARY.seeds.description}
                  />
                </div>
                <textarea
                  rows={4}
                  value={customSeedsRaw}
                  onChange={(e) => setCustomSeedsRaw(e.target.value)}
                  placeholder="имплантация зубов, уход за имплантами, протезирование зубов (через запятую или с новой строки)"
                  className="glass-field w-full rounded-xl p-3 font-mono text-xs text-white placeholder:text-[#8E7AA3]"
                />
              </div>
            </div>

            <div className="mt-4 flex flex-wrap items-center justify-between gap-4 border-t border-white/10 pt-4">
              <label className="flex cursor-pointer items-center gap-2.5 text-xs text-[#E9DFF2]">
                <input
                  type="checkbox"
                  checked={requireApproval}
                  onChange={(e) => setRequireApproval(e.target.checked)}
                  className="h-4 w-4 accent-[#F8C630]"
                />
                <ShieldCheck className="h-4 w-4 text-[#F8C630]" />
                <InfoLabel
                  label="Пауза после кластеризации (подтверждение тем)"
                  title={GLOSSARY.approval.title}
                  badge={GLOSSARY.approval.badge}
                  description={GLOSSARY.approval.description}
                />
              </label>

              <div className="flex items-center gap-2 text-xs text-[#C7B6D6]">
                <Clock className="h-3.5 w-3.5 text-[#E54F6D]" />
                <InfoLabel
                  label="Окно отмены:"
                  title={GLOSSARY.undo.title}
                  badge={GLOSSARY.undo.badge}
                  description={GLOSSARY.undo.description}
                />
                <GlassSelect
                  value={String(undoDelay)}
                  onChange={(v) => setUndoDelay(Number(v))}
                  compact
                  align="right"
                  direction="up"
                  className="w-[175px]"
                  options={[
                    { value: "0", label: "0 сек (сразу)", dotColor: "#8E7AA3" },
                    { value: "5", label: "5 сек (рекомендуется)", dotColor: "#F8C630" },
                    { value: "10", label: "10 сек", dotColor: "#E54F6D" },
                  ]}
                />
              </div>
            </div>

            <div className="mt-5 flex justify-end">
              <LiquidButton
                size="sm"
                variant="gold"
                onClick={() => setShowAdvanced(false)}
              >
                <Check className="h-3.5 w-3.5" />
                <span>Готово</span>
              </LiquidButton>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
