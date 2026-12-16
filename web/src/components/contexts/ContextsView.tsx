import { useState } from "react"
import { Check, KeyRound, Pencil, Plus, Trash2, X } from "lucide-react"
import {
  api,
  GenerationPreset,
  getStoredAPIKey,
  ModelContextItem,
  setStoredAPIKey,
} from "@/lib/api"
import { Button } from "@/components/ui/button"
import { Select } from "@/components/ui/glass-controls"

interface ContextsViewProps {
  contexts: ModelContextItem[]
  presets: GenerationPreset[]
  onRefresh: () => void
}

const CATEGORY_OPTIONS = [
  { value: "brand_voice", label: "Редполитика / Тон", hint: "Стиль и обращение" },
  { value: "facts", label: "Факты и УТП", hint: "Проверенные данные компании" },
  { value: "products", label: "Услуги и цены", hint: "Каталог, тарифы, условия" },
  { value: "restrictions", label: "Запреты и оговорки", hint: "Дисклеймеры и табу" },
  { value: "custom", label: "Произвольный", hint: "Любой дополнительный текст" },
]

const CATEGORY_LABEL: Record<string, string> = {
  brand_voice: "Редполитика",
  facts: "Факты",
  products: "Услуги и цены",
  restrictions: "Запреты",
  custom: "Другое",
}

export function ContextsView({ contexts, presets, onRefresh }: ContextsViewProps) {
  const [editingID, setEditingID] = useState<number | null>(null)
  const [name, setName] = useState("")
  const [category, setCategory] = useState<ModelContextItem["category"]>("facts")
  const [content, setContent] = useState("")
  const [busy, setBusy] = useState(false)
  const [msg, setMsg] = useState<{ text: string; tone: "ok" | "err" } | null>(null)

  const [apiKeyInput, setApiKeyInput] = useState(getStoredAPIKey())
  const [keySaved, setKeySaved] = useState(false)

  function flash(text: string, tone: "ok" | "err" = "ok") {
    setMsg({ text, tone })
    window.setTimeout(() => setMsg(null), 3500)
  }

  function startEdit(ctx: ModelContextItem) {
    setEditingID(ctx.id)
    setName(ctx.name)
    setCategory(ctx.category)
    setContent(ctx.content)
  }

  function cancelEdit() {
    setEditingID(null)
    setName("")
    setCategory("facts")
    setContent("")
  }

  async function handleSaveContext(e: React.FormEvent) {
    e.preventDefault()
    if (!name.trim() || !content.trim()) return
    setBusy(true)
    try {
      const payload = {
        name: name.trim(),
        category,
        content: content.trim(),
      }
      if (editingID !== null) {
        await api.updateContext(editingID, payload)
        flash("Контекст обновлён")
      } else {
        await api.createContext(payload)
        flash("Контекст добавлен — доступен на экране «Запуск»")
      }
      cancelEdit()
      onRefresh()
    } catch (err) {
      flash(err instanceof Error ? err.message : "Ошибка сохранения контекста", "err")
    } finally {
      setBusy(false)
    }
  }

  async function handleDeleteContext(id: number) {
    try {
      await api.deleteContext(id)
      if (editingID === id) cancelEdit()
      onRefresh()
    } catch (err) {
      flash(err instanceof Error ? err.message : "Ошибка удаления", "err")
    }
  }

  async function handleDeletePreset(id: number) {
    try {
      await api.deletePreset(id)
      onRefresh()
    } catch (err) {
      flash(err instanceof Error ? err.message : "Ошибка удаления шаблона", "err")
    }
  }

  function handleSaveAPIKey() {
    setStoredAPIKey(apiKeyInput)
    setKeySaved(true)
    window.setTimeout(() => setKeySaved(false), 2500)
    onRefresh()
  }

  return (
    <div className="w-full space-y-3">
      {msg && (
        <div
          style={
            msg.tone === "ok"
              ? {
                  backgroundColor: "var(--success-soft)",
                  borderColor: "var(--success-border)",
                  color: "var(--success-text)",
                }
              : {
                  backgroundColor: "var(--danger-soft)",
                  borderColor: "var(--danger-border)",
                  color: "var(--danger-text)",
                }
          }
          className="rounded-2xl border px-4 py-2.5 text-xs"
        >
          {msg.text}
        </div>
      )}

      <div className="grid items-start gap-3.5 lg:grid-cols-12">
        {/* Left: Create/Edit context + API key */}
        <div className="space-y-3 lg:sticky lg:top-[72px] lg:col-span-5 xl:col-span-4">
          <section className="surface rounded-[24px] p-4 sm:p-5">
            <div className="mb-4 flex items-center justify-between gap-2">
              <div>
                <h2 className="text-sm font-semibold text-[var(--text-primary)]">
                  {editingID !== null ? "Редактировать контекст" : "Новый контекст"}
                </h2>
                <p className="mt-0.5 text-xs text-[var(--text-muted)]">
                  Передаётся в бриф, генерацию статьи и проверку LLM-судьи.
                </p>
              </div>
              {editingID !== null && (
                <Button size="sm" variant="ghost" onClick={cancelEdit}>
                  <X className="h-3.5 w-3.5" />
                  <span>Отмена</span>
                </Button>
              )}
            </div>

            <form onSubmit={handleSaveContext} className="space-y-3">
              <div>
                <label className="mb-1.5 block text-xs text-[var(--text-secondary)]">
                  Название
                </label>
                <input
                  type="text"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="Например: Факты и тарифы продукта"
                  className="field h-9 w-full rounded-full px-3.5 text-xs"
                />
              </div>

              <div>
                <label className="mb-1.5 block text-xs text-[var(--text-secondary)]">
                  Категория
                </label>
                <Select
                  value={category}
                  onChange={(v) => setCategory(v as ModelContextItem["category"])}
                  ariaLabel="Категория контекста"
                  options={CATEGORY_OPTIONS}
                />
              </div>

              <div>
                <label className="mb-1.5 block text-xs text-[var(--text-secondary)]">
                  Содержимое
                </label>
                <textarea
                  rows={5}
                  value={content}
                  onChange={(e) => setContent(e.target.value)}
                  placeholder="Укажите проверенные факты, цены, стиль обращения, обязательные оговорки или запрещённые формулировки..."
                  className="field w-full rounded-2xl p-3 text-xs leading-relaxed"
                />
              </div>

              <Button
                type="submit"
                variant="primary"
                size="md"
                disabled={busy || !name.trim() || !content.trim()}
                className="w-full"
              >
                {editingID !== null ? (
                  <>
                    <Check className="h-3.5 w-3.5" />
                    <span>Сохранить изменения</span>
                  </>
                ) : (
                  <>
                    <Plus className="h-3.5 w-3.5" />
                    <span>Сохранить контекст</span>
                  </>
                )}
              </Button>
            </form>
          </section>

          <section className="surface rounded-[24px] p-5">
            <div className="mb-2 flex items-center gap-2 text-xs font-semibold text-[var(--text-primary)]">
              <KeyRound className="h-3.5 w-3.5 text-[var(--text-muted)]" />
              <span>Ключ доступа к API (X-API-Key)</span>
            </div>
            <p className="mb-3 text-xs text-[var(--text-muted)]">
              Укажите токен, если сервер защищён авторизацией. Хранится локально в
              браузере.
            </p>
            <div className="flex gap-2">
              <input
                type="password"
                value={apiKeyInput}
                onChange={(e) => setApiKeyInput(e.target.value)}
                placeholder="Опционально"
                className="field h-9 flex-1 rounded-full px-3.5 font-mono text-xs"
              />
              <Button size="md" variant="secondary" onClick={handleSaveAPIKey}>
                {keySaved ? (
                  <>
                    <Check
                      className="h-3.5 w-3.5"
                      style={{ color: "var(--success-text)" }}
                    />
                    <span>Сохранено</span>
                  </>
                ) : (
                  <span>Сохранить</span>
                )}
              </Button>
            </div>
          </section>
        </div>

        {/* Right: Existing contexts + presets */}
        <div className="space-y-3 lg:col-span-7 xl:col-span-8">
          <section className="surface rounded-[24px] p-4 sm:p-5">
            <h3 className="mb-3 text-sm font-semibold text-[var(--text-primary)]">
              Сохранённые контексты ({contexts.length})
            </h3>
            {contexts.length === 0 ? (
              <div className="surface-subtle rounded-2xl px-4 py-8 text-center text-xs text-[var(--text-muted)]">
                Контекстов пока нет. Создайте первый слева — он сразу появится в форме
                запуска.
              </div>
            ) : (
              <div className="space-y-2.5">
                {contexts.map((c) => (
                  <div key={c.id} className="surface-subtle rounded-2xl p-4">
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="text-xs font-semibold text-[var(--text-primary)]">
                            {c.name}
                          </span>
                          <span
                            className="rounded-full border px-2 py-0.5 text-[10px] font-medium"
                            style={{
                              backgroundColor: "var(--accent-2-soft)",
                              borderColor: "var(--accent-2-border)",
                              color: "var(--accent-2-text)",
                            }}
                          >
                            {CATEGORY_LABEL[c.category] || c.category}
                          </span>
                        </div>
                        <p className="mt-1.5 whitespace-pre-wrap text-xs leading-relaxed text-[var(--text-secondary)]">
                          {c.content}
                        </p>
                      </div>
                      <div className="flex shrink-0 items-center gap-1">
                        <Button
                          size="icon"
                          variant="ghost"
                          onClick={() => startEdit(c)}
                          title="Редактировать"
                          aria-label={`Редактировать ${c.name}`}
                        >
                          <Pencil className="h-3.5 w-3.5" />
                        </Button>
                        <Button
                          size="icon"
                          variant="ghost"
                          onClick={() => handleDeleteContext(c.id)}
                          title="Удалить"
                          aria-label={`Удалить ${c.name}`}
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </Button>
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </section>

          <section className="surface rounded-[24px] p-5">
            <h3 className="mb-3 text-sm font-semibold text-[var(--text-primary)]">
              Шаблоны настроек ({presets.length})
            </h3>
            {presets.length === 0 ? (
              <div className="surface-subtle rounded-2xl px-4 py-8 text-center text-xs text-[var(--text-muted)]">
                Шаблонов пока нет. Сохраните набор параметров на экране «Запуск».
              </div>
            ) : (
              <div className="space-y-2.5">
                {presets.map((p) => (
                  <div
                    key={p.id}
                    className="surface-subtle flex items-start justify-between gap-3 rounded-2xl p-4"
                  >
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-xs font-semibold text-[var(--text-primary)]">
                          {p.name}
                        </span>
                        {p.is_default && (
                          <span
                            className="rounded-full border px-2 py-0.5 font-mono text-[10px]"
                            style={{
                              backgroundColor: "var(--accent-soft)",
                              borderColor: "var(--accent-border)",
                              color: "var(--accent)",
                            }}
                          >
                            по умолчанию
                          </span>
                        )}
                        {p.llm_provider && (
                          <span className="rounded-full border border-[var(--border-default)] bg-[var(--bg-surface)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
                            {p.llm_provider}
                          </span>
                        )}
                      </div>
                      {p.description && (
                        <p className="mt-1 text-xs text-[var(--text-secondary)]">
                          {p.description}
                        </p>
                      )}
                      <div className="mt-1.5 font-mono text-[11px] text-[var(--text-muted)]">
                        {p.min_words || 500}–{p.max_words || 1500} слов · LLM-судья:{" "}
                        {p.enable_llm_judge ? "вкл" : "выкл"}
                        {p.llm_model ? ` · ${p.llm_model}` : ""}
                      </div>
                    </div>
                    <Button
                      size="icon"
                      variant="ghost"
                      onClick={() => handleDeletePreset(p.id)}
                      title="Удалить шаблон"
                      aria-label={`Удалить шаблон ${p.name}`}
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </Button>
                  </div>
                ))}
              </div>
            )}
          </section>
        </div>
      </div>
    </div>
  )
}
