import { useState } from "react"
import { Plus, Trash2, BookMarked, KeyRound, Check, Layers } from "lucide-react"
import {
  api,
  GenerationPreset,
  getStoredAPIKey,
  ModelContextItem,
  setStoredAPIKey,
} from "@/lib/api"
import { LiquidButton } from "@/components/ui/button"
import { GlassSelect } from "@/components/ui/glass-controls"
import { GLOSSARY, InfoLabel } from "@/components/ui/info-tooltip"

interface ContextsViewProps {
  contexts: ModelContextItem[]
  presets: GenerationPreset[]
  onRefresh: () => void
}

export function ContextsView({ contexts, presets, onRefresh }: ContextsViewProps) {
  const [name, setName] = useState("")
  const [category, setCategory] = useState<ModelContextItem["category"]>("facts")
  const [content, setContent] = useState("")
  const [busy, setBusy] = useState(false)
  const [msg, setMsg] = useState<string | null>(null)

  const [apiKeyInput, setApiKeyInput] = useState(getStoredAPIKey())
  const [keySaved, setKeySaved] = useState(false)

  async function handleCreateContext(e: React.FormEvent) {
    e.preventDefault()
    if (!name.trim() || !content.trim()) return
    setBusy(true)
    try {
      await api.createContext({
        name: name.trim(),
        category,
        content: content.trim(),
      })
      setName("")
      setContent("")
      setMsg("Контекст добавлен — теперь его можно выбирать при запуске генерации")
      onRefresh()
    } catch (err) {
      setMsg(err instanceof Error ? err.message : "Ошибка создания контекста")
    } finally {
      setBusy(false)
      setTimeout(() => setMsg(null), 3500)
    }
  }

  async function handleDeleteContext(id: number) {
    try {
      await api.deleteContext(id)
      onRefresh()
    } catch (err) {
      setMsg(err instanceof Error ? err.message : "Ошибка удаления")
    }
  }

  async function handleDeletePreset(id: number) {
    try {
      await api.deletePreset(id)
      onRefresh()
    } catch (err) {
      setMsg(err instanceof Error ? err.message : "Ошибка удаления шаблона")
    }
  }

  function handleSaveAPIKey() {
    setStoredAPIKey(apiKeyInput)
    setKeySaved(true)
    setTimeout(() => setKeySaved(false), 2500)
    onRefresh()
  }

  return (
    <div className="mx-auto flex w-full max-w-[1440px] flex-col gap-3 px-4 py-3 lg:h-full lg:overflow-hidden">
      {msg && (
        <div className="shrink-0 rounded-2xl border border-[#F8C630]/45 bg-[#F8C630]/12 px-4 py-2.5 text-xs text-[#FFF3C4]">
          {msg}
        </div>
      )}

      <div className="grid min-h-0 flex-1 gap-4 lg:grid-cols-12">
        {/* Left: Add Brand / Model Context */}
        <section className="glass-island flex min-h-0 flex-col justify-between overflow-y-auto rounded-2xl p-5 lg:col-span-5">
          <div>
            <div className="mb-3.5 flex items-center gap-3">
              <div className="flex h-9 w-9 items-center justify-center rounded-xl border border-[#E54F6D]/40 bg-[#E54F6D]/15 text-[#FF9DB0]">
                <BookMarked className="h-4 w-4" />
              </div>
              <div>
                <InfoLabel
                  label={<span className="text-base font-bold text-white">Новый контекст для модели</span>}
                  title={GLOSSARY.brandContext.title}
                  badge={GLOSSARY.brandContext.badge}
                  description={GLOSSARY.brandContext.description}
                />
                <p className="text-xs text-[#BFAED0]">
                  Подмешивается в бриф, статью и проверку LLM-судьи
                </p>
              </div>
            </div>

            <form onSubmit={handleCreateContext} className="space-y-3">
              <div>
                <label className="mb-1 block text-xs font-medium text-[#C7B6D6]">
                  Название
                </label>
                <input
                  type="text"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="Например: Прайс и гарантии клиники Смайл-Дент"
                  className="glass-field h-9 w-full rounded-xl px-3.5 text-xs text-white placeholder:text-[#7E6B94]"
                />
              </div>

              <div>
                <label className="mb-1 block text-xs font-medium text-[#C7B6D6]">
                  Категория
                </label>
                <GlassSelect
                  value={category}
                  onChange={(v) => setCategory(v as ModelContextItem["category"])}
                  compact
                  options={[
                    { value: "brand_voice", label: "Редполитика / Тон", hint: "brand_voice", dotColor: "#F8C630" },
                    { value: "facts", label: "Факты и УТП компании", hint: "facts", dotColor: "#7E6BFF" },
                    { value: "products", label: "Услуги, товары и цены", hint: "products", dotColor: "#9B72CF" },
                    { value: "restrictions", label: "Запреты и оговорки", hint: "restrictions", dotColor: "#E54F6D" },
                    { value: "custom", label: "Произвольный контекст", hint: "custom", dotColor: "#C7B6D6" },
                  ]}
                />
              </div>

              <div>
                <label className="mb-1 block text-xs font-medium text-[#C7B6D6]">
                  Содержимое контекста
                </label>
                <textarea
                  rows={5}
                  value={content}
                  onChange={(e) => setContent(e.target.value)}
                  placeholder="Укажите проверенные факты, цены, стиль обращения («вы»), обязательные дисклеймеры или запрещённые формулировки..."
                  className="glass-field w-full rounded-xl p-3 text-xs leading-relaxed text-white placeholder:text-[#7E6B94]"
                />
              </div>

              <LiquidButton
                type="submit"
                variant="coral"
                size="lg"
                disabled={busy}
                className="w-full"
              >
                <Plus className="h-4 w-4" />
                <span>Сохранить контекст</span>
              </LiquidButton>
            </form>
          </div>

          {/* Optional API Key Box for secured deployments */}
          <div className="mt-4 border-t border-white/10 pt-4">
            <div className="mb-2 flex items-center gap-2 text-xs font-semibold text-[#E9DFF2]">
              <KeyRound className="h-3.5 w-3.5 text-[#F8C630]" />
              <InfoLabel
                label="Ключ доступа к API (X-API-Key)"
                title="Авторизация по ключу доступа"
                badge="Безопасность"
                description="Если на сервере включена защита по API-ключу, укажите ваш токен здесь — браузер будет автоматически передавать X-API-Key в запросах и SSE."
              />
            </div>
            <div className="flex gap-2">
              <input
                type="password"
                value={apiKeyInput}
                onChange={(e) => setApiKeyInput(e.target.value)}
                placeholder="X-API-Key (опционально)"
                className="glass-field h-9 flex-1 rounded-xl px-3 font-mono text-xs text-white"
              />
              <LiquidButton size="sm" variant="gold" onClick={handleSaveAPIKey}>
                {keySaved ? <Check className="h-3.5 w-3.5" /> : "Сохранить"}
              </LiquidButton>
            </div>
          </div>
        </section>

        {/* Right: Existing Contexts + Saved Presets (split equally with internal scroll) */}
        <div className="flex min-h-0 flex-col gap-3.5 lg:col-span-7">
          <section className="glass-island flex min-h-0 flex-1 flex-col rounded-2xl p-4.5">
            <h3 className="mb-3 shrink-0 text-sm font-bold text-white">
              Сохранённые контексты ({contexts.length})
            </h3>
            <div className="min-h-0 flex-1 space-y-2.5 overflow-y-auto pr-1">
              {contexts.length === 0 ? (
                <div className="rounded-2xl border border-white/10 bg-[#180E22]/60 p-6 text-center text-xs text-[#BFAED0]">
                  Контекстов пока нет. Создайте первый слева — он сразу появится в форме запуска.
                </div>
              ) : (
                contexts.map((c) => (
                  <div
                    key={c.id}
                    className="rounded-2xl border border-white/10 bg-[#180E22]/80 p-3.5"
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div>
                        <div className="flex items-center gap-2">
                          <span className="text-sm font-semibold text-white">{c.name}</span>
                          <span className="rounded-full bg-[#371949] px-2 py-0.5 font-mono text-[10px] text-[#F8C630]">
                            {c.category}
                          </span>
                        </div>
                        <p className="mt-1.5 whitespace-pre-wrap text-xs leading-relaxed text-[#C7B6D6]">
                          {c.content}
                        </p>
                      </div>
                      <button
                        type="button"
                        onClick={() => handleDeleteContext(c.id)}
                        title="Удалить контекст"
                        className="cursor-pointer rounded-lg p-1.5 text-[#8E7AA3] hover:bg-[#E54F6D]/15 hover:text-[#FF9DB0]"
                      >
                        <Trash2 className="h-4 w-4" />
                      </button>
                    </div>
                  </div>
                ))
              )}
            </div>
          </section>

          <section className="glass-island flex min-h-0 flex-1 flex-col rounded-2xl p-4.5">
            <div className="mb-3 flex shrink-0 items-center gap-2">
              <Layers className="h-4 w-4 text-[#F8C630]" />
              <h3 className="text-sm font-bold text-white">
                Шаблоны настроек ({presets.length})
              </h3>
            </div>
            <div className="min-h-0 flex-1 space-y-2 overflow-y-auto pr-1">
              {presets.map((p) => (
                <div
                  key={p.id}
                  className="flex items-start justify-between gap-3 rounded-2xl border border-white/10 bg-[#180E22]/80 p-3.5"
                >
                  <div>
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-sm font-semibold text-white">{p.name}</span>
                      {p.is_default && (
                        <span className="rounded-full bg-[#F8C630]/20 px-2 py-0.5 font-mono text-[10px] text-[#F8C630]">
                          default
                        </span>
                      )}
                      {p.llm_provider && (
                        <span className="rounded-full bg-[#724E91]/35 px-2 py-0.5 font-mono text-[10px] text-[#E9DFF2]">
                          {p.llm_provider}
                        </span>
                      )}
                    </div>
                    {p.description && (
                      <p className="mt-0.5 text-xs text-[#BFAED0]">{p.description}</p>
                    )}
                    <div className="mt-1.5 font-mono text-[11px] text-[#8E7AA3]">
                      {p.min_words || 500}–{p.max_words || 1500} слов · QC-судья:{" "}
                      {p.enable_llm_judge ? "вкл" : "выкл"}
                    </div>
                  </div>
                  <button
                    type="button"
                    onClick={() => handleDeletePreset(p.id)}
                    title="Удалить шаблон"
                    className="cursor-pointer rounded-lg p-1.5 text-[#8E7AA3] hover:bg-[#E54F6D]/15 hover:text-[#FF9DB0]"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                </div>
              ))}
            </div>
          </section>
        </div>
      </div>
    </div>
  )
}
