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

interface ContextsViewProps {
  contexts: ModelContextItem[]
  presets: GenerationPreset[]
  onRefresh: () => void
}

const CATEGORIES: { id: ModelContextItem["category"]; label: string }[] = [
  { id: "brand_voice", label: "Редполитика / Тон (brand_voice)" },
  { id: "facts", label: "Факты и УТП компании (facts)" },
  { id: "products", label: "Услуги, товары и цены (products)" },
  { id: "restrictions", label: "Запреты и оговорки (restrictions)" },
  { id: "custom", label: "Произвольный контекст (custom)" },
]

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
    <div className="mx-auto w-full max-w-[1392px] space-y-6 px-4 pb-16 pt-5">
      {msg && (
        <div className="rounded-2xl border border-[#F8C630]/45 bg-[#F8C630]/12 px-4 py-3 text-xs text-[#FFF3C4]">
          {msg}
        </div>
      )}

      <div className="grid gap-6 lg:grid-cols-12">
        {/* Left: Add Brand / Model Context */}
        <section className="glass-island rounded-3xl p-6 lg:col-span-5">
          <div className="mb-4 flex items-center gap-3">
            <div className="flex h-10 w-10 items-center justify-center rounded-2xl border border-[#E54F6D]/40 bg-[#E54F6D]/15 text-[#FF9DB0]">
              <BookMarked className="h-5 w-5" />
            </div>
            <div>
              <h2 className="text-base font-bold text-white">Новый контекст для модели</h2>
              <p className="text-xs text-[#BFAED0]">
                Подмешивается в бриф, статью и проверку LLM-судьи
              </p>
            </div>
          </div>

          <form onSubmit={handleCreateContext} className="space-y-3.5">
            <div>
              <label className="mb-1 block text-xs font-medium text-[#C7B6D6]">
                Название
              </label>
              <input
                type="text"
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="Например: Прайс и гарантии клиники Смайл-Дент"
                className="glass-field h-10 w-full rounded-xl px-3.5 text-xs text-white placeholder:text-[#7E6B94]"
              />
            </div>

            <div>
              <label className="mb-1 block text-xs font-medium text-[#C7B6D6]">
                Категория
              </label>
              <select
                value={category}
                onChange={(e) =>
                  setCategory(e.target.value as ModelContextItem["category"])
                }
                className="glass-field h-10 w-full cursor-pointer rounded-xl px-3 text-xs text-white"
              >
                {CATEGORIES.map((c) => (
                  <option key={c.id} value={c.id} className="bg-[#1C1028]">
                    {c.label}
                  </option>
                ))}
              </select>
            </div>

            <div>
              <label className="mb-1 block text-xs font-medium text-[#C7B6D6]">
                Содержимое контекста
              </label>
              <textarea
                rows={6}
                value={content}
                onChange={(e) => setContent(e.target.value)}
                placeholder="Укажите проверенные факты, цены, стиль обращения («вы»), обязательные дисклеймеры или запрещённые формулировки..."
                className="glass-field w-full rounded-xl p-3.5 text-xs leading-relaxed text-white placeholder:text-[#7E6B94]"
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

          {/* Optional API Key Box for secured deployments */}
          <div className="mt-6 border-t border-white/10 pt-5">
            <div className="mb-2 flex items-center gap-2 text-xs font-semibold text-[#E9DFF2]">
              <KeyRound className="h-3.5 w-3.5 text-[#F8C630]" />
              <span>API-ключ сервиса (если включён API_KEY в .env)</span>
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

        {/* Right: Existing Contexts + Saved Presets */}
        <div className="space-y-6 lg:col-span-7">
          <section className="glass-island rounded-3xl p-6">
            <h3 className="mb-4 text-base font-bold text-white">
              Сохранённые контексты ({contexts.length})
            </h3>
            {contexts.length === 0 ? (
              <div className="rounded-2xl border border-white/10 bg-[#180E22]/60 p-8 text-center text-xs text-[#BFAED0]">
                Контекстов пока нет. Создайте первый слева — он сразу появится в форме запуска.
              </div>
            ) : (
              <div className="space-y-3">
                {contexts.map((c) => (
                  <div
                    key={c.id}
                    className="rounded-2xl border border-white/10 bg-[#180E22]/80 p-4"
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div>
                        <div className="flex items-center gap-2">
                          <span className="text-sm font-semibold text-white">{c.name}</span>
                          <span className="rounded-full bg-[#371949] px-2 py-0.5 font-mono text-[10px] text-[#F8C630]">
                            {c.category}
                          </span>
                        </div>
                        <p className="mt-2 whitespace-pre-wrap text-xs leading-relaxed text-[#C7B6D6]">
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
                ))}
              </div>
            )}
          </section>

          <section className="glass-island rounded-3xl p-6">
            <div className="mb-4 flex items-center gap-2">
              <Layers className="h-4 w-4 text-[#F8C630]" />
              <h3 className="text-base font-bold text-white">
                Шаблоны настроек ({presets.length})
              </h3>
            </div>
            <div className="space-y-2.5">
              {presets.map((p) => (
                <div
                  key={p.id}
                  className="flex items-start justify-between gap-3 rounded-2xl border border-white/10 bg-[#180E22]/80 p-4"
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
                      <p className="mt-1 text-xs text-[#BFAED0]">{p.description}</p>
                    )}
                    <div className="mt-2 font-mono text-[11px] text-[#8E7AA3]">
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
