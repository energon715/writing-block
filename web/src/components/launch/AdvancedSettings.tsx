import { GlobalStats } from "@/lib/api"
import { NumberStepper, Select } from "@/components/ui/glass-controls"
import { cn } from "@/lib/utils"

interface AdvancedSettingsProps {
  stats: GlobalStats | null
  provider: string
  onProviderChange: (v: string) => void
  model: string
  onModelChange: (v: string) => void
  cheapModel: string
  onCheapModelChange: (v: string) => void
  temperature: string
  onTemperatureChange: (v: string) => void
  tone: string
  onToneChange: (v: string) => void
  minWords: string
  onMinWordsChange: (v: string) => void
  maxWords: string
  onMaxWordsChange: (v: string) => void
  enableLLMJudge: boolean
  onEnableLLMJudgeChange: (v: boolean) => void
  requirements: string
  onRequirementsChange: (v: string) => void
  customSeedsRaw: string
  onCustomSeedsRawChange: (v: string) => void
  requireApproval: boolean
  onRequireApprovalChange: (v: boolean) => void
  undoDelay: number
  onUndoDelayChange: (v: number) => void
}

export function AdvancedSettings({
  stats,
  provider,
  onProviderChange,
  model,
  onModelChange,
  cheapModel,
  onCheapModelChange,
  temperature,
  onTemperatureChange,
  tone,
  onToneChange,
  minWords,
  onMinWordsChange,
  maxWords,
  onMaxWordsChange,
  enableLLMJudge,
  onEnableLLMJudgeChange,
  requirements,
  onRequirementsChange,
  customSeedsRaw,
  onCustomSeedsRawChange,
  requireApproval,
  onRequireApprovalChange,
  undoDelay,
  onUndoDelayChange,
}: AdvancedSettingsProps) {
  return (
    <div className="space-y-5 border-t border-[var(--border-default)] pt-5">
      {/* Row 1: LLM provider & models */}
      <div className="space-y-3">
        <div className="text-xs font-semibold text-[var(--text-primary)]">
          Модель и параметры LLM
        </div>

        <div className="grid gap-3 sm:grid-cols-2">
          <div>
            <label className="mb-1 block text-xs text-[var(--text-secondary)]">
              Провайдер
            </label>
            <Select
              value={provider}
              onChange={onProviderChange}
              ariaLabel="LLM-провайдер"
              options={[
                {
                  value: "",
                  label: `По умолчанию (${stats?.default_provider || "server"})`,
                  hint: "Основной с автоматическим fallback",
                },
                {
                  value: "openai",
                  label: "OpenRouter / OpenAI API",
                  hint: "Внешняя облачная модель",
                },
                {
                  value: "ollama",
                  label: "Ollama (локальная, $0)",
                  hint: "Запуск на локальном сервере",
                },
                {
                  value: "codex_cli",
                  label: "Codex CLI",
                  hint: "Через локальный бинарник codex",
                },
                {
                  value: "mock",
                  label: "Mock (тест, $0)",
                  hint: "Без траты токенов и API-ключей",
                },
              ]}
            />
          </div>

          <div>
            <label className="mb-1 block text-xs text-[var(--text-secondary)]">
              Основная модель
            </label>
            <input
              type="text"
              value={model}
              onChange={(e) => onModelChange(e.target.value)}
              placeholder="Авто (модель по умолчанию)"
              className="field h-9 w-full rounded-lg px-3 font-mono text-xs"
            />
          </div>

          <div>
            <label className="mb-1 block text-xs text-[var(--text-secondary)]">
              Дешёвая модель (вспомогательные шаги)
            </label>
            <input
              type="text"
              value={cheapModel}
              onChange={(e) => onCheapModelChange(e.target.value)}
              placeholder="Авто"
              className="field h-9 w-full rounded-lg px-3 font-mono text-xs"
            />
          </div>

          <div>
            <label className="mb-1 block text-xs text-[var(--text-secondary)]">
              Temperature
            </label>
            <NumberStepper
              value={(() => {
                const n = Number.parseFloat(temperature)
                return Number.isNaN(n) ? 0.6 : n
              })()}
              onChange={(v) => onTemperatureChange(v.toFixed(1))}
              min={0}
              max={1.5}
              step={0.1}
              decimals={1}
              ariaLabel="Temperature"
            />
          </div>
        </div>
      </div>

      {/* Row 2: Content & SEO volume */}
      <div className="space-y-3 border-t border-[var(--border-default)] pt-4">
        <div className="text-xs font-semibold text-[var(--text-primary)]">
          Стиль и объём текста
        </div>

        <div className="grid gap-3 sm:grid-cols-12">
          <div className="sm:col-span-6">
            <label className="mb-1 block text-xs text-[var(--text-secondary)]">
              Тон и подача
            </label>
            <input
              type="text"
              value={tone}
              onChange={(e) => onToneChange(e.target.value)}
              placeholder="Экспертный, дружелюбный, без канцеляризмов"
              className="field h-9 w-full rounded-lg px-3 text-xs"
            />
          </div>

          <div className="sm:col-span-3">
            <label className="mb-1 block text-xs text-[var(--text-secondary)]">
              Мин. слов
            </label>
            <NumberStepper
              value={parseInt(minWords, 10) || 500}
              onChange={(v) => onMinWordsChange(String(v))}
              min={200}
              max={4000}
              step={100}
              ariaLabel="Минимум слов"
            />
          </div>

          <div className="sm:col-span-3">
            <label className="mb-1 block text-xs text-[var(--text-secondary)]">
              Макс. слов
            </label>
            <NumberStepper
              value={parseInt(maxWords, 10) || 1500}
              onChange={(v) => onMaxWordsChange(String(v))}
              min={300}
              max={5000}
              step={100}
              ariaLabel="Максимум слов"
            />
          </div>
        </div>

        <div className="grid gap-3 sm:grid-cols-2">
          <div>
            <label className="mb-1 block text-xs text-[var(--text-secondary)]">
              Дополнительные требования
            </label>
            <textarea
              rows={3}
              value={requirements}
              onChange={(e) => onRequirementsChange(e.target.value)}
              placeholder="Например: добавляй таблицы сравнения и практические примеры"
              className="field w-full rounded-lg p-2.5 text-xs leading-relaxed"
            />
          </div>

          <div>
            <label className="mb-1 block text-xs text-[var(--text-secondary)]">
              Свои затравки (seeds) для Wordstat
            </label>
            <textarea
              rows={3}
              value={customSeedsRaw}
              onChange={(e) => onCustomSeedsRawChange(e.target.value)}
              placeholder="Через запятую или с новой строки (опционально)"
              className="field w-full rounded-lg p-2.5 font-mono text-xs leading-relaxed"
            />
          </div>
        </div>
      </div>

      {/* Row 3: Pipeline controls */}
      <div className="space-y-3 border-t border-[var(--border-default)] pt-4">
        <div className="text-xs font-semibold text-[var(--text-primary)]">
          Контроль и запуск
        </div>

        <div className="grid gap-3 sm:grid-cols-2">
          <div className="surface-subtle flex items-center justify-between gap-3 rounded-lg px-3 py-2.5">
            <div>
              <div className="text-xs font-medium text-[var(--text-primary)]">
                Проверка LLM-судьёй (QC+)
              </div>
              <div className="text-[11px] text-[var(--text-muted)]">
                Оценка качества и следование брифу после написания
              </div>
            </div>
            <button
              type="button"
              role="switch"
              aria-checked={enableLLMJudge}
              aria-label="Проверка LLM-судьёй"
              onClick={() => onEnableLLMJudgeChange(!enableLLMJudge)}
              className={cn(
                "relative inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full transition-colors",
                enableLLMJudge ? "bg-[var(--accent)]" : "bg-[var(--border-strong)]"
              )}
            >
              <span
                className={cn(
                  "inline-block h-3.5 w-3.5 transform rounded-full bg-white transition-transform",
                  enableLLMJudge ? "translate-x-[18px]" : "translate-x-[3px]"
                )}
              />
            </button>
          </div>

          <div className="surface-subtle flex items-center justify-between gap-3 rounded-lg px-3 py-2.5">
            <div>
              <div className="text-xs font-medium text-[var(--text-primary)]">
                Пауза для подтверждения тем
              </div>
              <div className="text-[11px] text-[var(--text-muted)]">
                Остановиться после кластеризации до генерации текстов
              </div>
            </div>
            <button
              type="button"
              role="switch"
              aria-checked={requireApproval}
              aria-label="Пауза для подтверждения тем"
              onClick={() => onRequireApprovalChange(!requireApproval)}
              className={cn(
                "relative inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full transition-colors",
                requireApproval ? "bg-[var(--accent)]" : "bg-[var(--border-strong)]"
              )}
            >
              <span
                className={cn(
                  "inline-block h-3.5 w-3.5 transform rounded-full bg-white transition-transform",
                  requireApproval ? "translate-x-[18px]" : "translate-x-[3px]"
                )}
              />
            </button>
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3 pt-1 text-xs text-[var(--text-secondary)]">
          <div className="flex items-center gap-2">
            <span>Окно отмены после старта:</span>
            <Select
              value={String(undoDelay)}
              onChange={(v) => onUndoDelayChange(Number(v))}
              compact
              direction="up"
              className="w-[170px]"
              ariaLabel="Окно отмены"
              options={[
                { value: "0", label: "0 сек (сразу)" },
                { value: "5", label: "5 сек (рекомендуется)" },
                { value: "10", label: "10 сек" },
              ]}
            />
          </div>

          <div className="flex flex-wrap items-center gap-3 font-mono text-[11px] text-[var(--text-muted)]">
            <span>
              Ключи:{" "}
              {stats?.keywords_source === "wordstat" ? "Wordstat Live" : "Mock"}
            </span>
            <span>·</span>
            <span>
              Webhook: {stats?.webhook_enabled ? "активен" : "выдача через API"}
            </span>
          </div>
        </div>
      </div>
    </div>
  )
}
