import {
  BookMarked,
  ExternalLink,
  FileText,
  Layers,
  Moon,
  Play,
  Sun,
  X,
} from "lucide-react"
import { GlobalStats } from "@/lib/api"
import { AppRoute } from "@/lib/router"
import { Theme } from "@/hooks/useTheme"
import { UnbloMark } from "@/components/UnbloBrand"
import { cn } from "@/lib/utils"

interface SidebarProps {
  route: AppRoute
  onNavigate: (route: AppRoute) => void
  activeJobsCount: number
  apiOnline: boolean
  stats: GlobalStats | null
  theme: Theme
  onToggleTheme: () => void
  mobileOpen: boolean
  onCloseMobile: () => void
}

export function Sidebar({
  route,
  onNavigate,
  activeJobsCount,
  apiOnline,
  stats,
  theme,
  onToggleTheme,
  mobileOpen,
  onCloseMobile,
}: SidebarProps) {
  const navItems: {
    id: "launch" | "jobs" | "journal" | "contexts"
    label: string
    icon: typeof Play
    badge?: number
    target: AppRoute
  }[] = [
    { id: "launch", label: "Запуск", icon: Play, target: { page: "launch" } },
    {
      id: "jobs",
      label: "Ядро и очередь",
      icon: Layers,
      badge: activeJobsCount > 0 ? activeJobsCount : undefined,
      target: { page: "jobs", jobID: null },
    },
    { id: "journal", label: "Статьи и журнал", icon: FileText, target: { page: "journal" } },
    {
      id: "contexts",
      label: "Контексты и шаблоны",
      icon: BookMarked,
      target: { page: "contexts" },
    },
  ]

  const activePage = route.page === "article" ? "journal" : route.page
  const modelLabel = stats
    ? `${stats.default_provider} · ${
        stats.providers.find((p) => p.id === stats.default_provider)?.model || "auto"
      }`
    : "—"

  const go = (target: AppRoute) => {
    onNavigate(target)
    onCloseMobile()
  }

  const content = (
    <div className="flex h-full flex-col justify-between bg-[var(--bg-surface)]">
      <div className="flex min-h-0 flex-1 flex-col">
        {/* Brand */}
        <div className="flex h-[52px] shrink-0 items-center justify-between border-b border-[var(--border-default)] px-3.5">
          <button
            type="button"
            onClick={() => go({ page: "launch" })}
            className="flex cursor-pointer items-center gap-2.5 text-left"
          >
            <UnbloMark size={24} />
            <span className="text-sm font-semibold tracking-tight text-[var(--text-primary)]">
              Unblo
            </span>
          </button>
          <button
            type="button"
            onClick={onCloseMobile}
            aria-label="Закрыть меню"
            className="flex h-7 w-7 cursor-pointer items-center justify-center rounded-full text-[var(--text-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--text-primary)] lg:hidden"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        {/* Navigation */}
        <nav className="flex-1 space-y-1 overflow-y-auto p-2" aria-label="Основная навигация">
          {navItems.map((item) => {
            const Icon = item.icon
            const active = activePage === item.id
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => go(item.target)}
                className={cn(
                  "flex w-full cursor-pointer items-center justify-between gap-2 rounded-2xl px-3.5 py-2 text-left text-[13px] font-medium transition-colors",
                  active
                    ? "border border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--text-primary)]"
                    : "border border-transparent text-[var(--text-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--text-primary)]"
                )}
              >
                <span className="flex min-w-0 items-center gap-2.5">
                  <Icon
                    className="h-4 w-4 shrink-0"
                    style={{ color: active ? "var(--accent)" : "var(--text-muted)" }}
                  />
                  <span className="truncate">{item.label}</span>
                </span>
                {item.badge !== undefined && (
                  <span
                    className="inline-flex h-5 min-w-5 shrink-0 items-center justify-center rounded-full px-1.5 font-mono text-[11px] font-semibold text-white"
                    style={{ backgroundColor: "var(--accent)" }}
                  >
                    {item.badge}
                  </span>
                )}
              </button>
            )
          })}
        </nav>
      </div>

      {/* System Status Footer */}
      <div className="space-y-2 border-t border-[var(--border-default)] p-3 text-xs">
        <div className="surface-subtle rounded-2xl px-3 py-2.5">
          <div className="flex items-center justify-between gap-2">
            <span className="inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap font-medium text-[var(--text-primary)]">
              <span
                className="h-2 w-2 shrink-0 rounded-full"
                style={{
                  backgroundColor: apiOnline ? "var(--success)" : "var(--danger)",
                }}
              />
              <span>API · {apiOnline ? "Online" : "Offline"}</span>
            </span>
            {stats && (
              <span className="shrink-0 whitespace-nowrap font-mono text-[11px] text-[var(--text-muted)]">
                ${stats.daily_cost_usd.toFixed(2)}/${stats.daily_budget_usd.toFixed(0)}
              </span>
            )}
          </div>
          <div
            title={modelLabel}
            className="mt-1 truncate font-mono text-[11px] text-[var(--text-muted)]"
          >
            {modelLabel}
          </div>
        </div>

        <div className="flex items-center justify-between gap-1.5">
          <a
            href="/swagger/"
            target="_blank"
            rel="noreferrer"
            className="liquid-glass liquid-glass-interactive liquid-sheen inline-flex h-8 flex-1 items-center justify-center gap-1.5 whitespace-nowrap rounded-full px-2.5 text-[11px] font-medium text-[var(--text-primary)] [&>*]:relative [&>*]:z-10"
          >
            <span>Swagger</span>
            <ExternalLink className="h-3 w-3 shrink-0" />
          </a>
          <button
            type="button"
            onClick={onToggleTheme}
            aria-label="Переключить тему"
            className="liquid-glass liquid-glass-interactive liquid-sheen inline-flex h-8 flex-1 cursor-pointer items-center justify-center gap-1.5 whitespace-nowrap rounded-full px-2.5 text-[11px] font-medium text-[var(--text-primary)] [&>*]:relative [&>*]:z-10"
          >
            {theme === "dark" ? (
              <>
                <Sun className="h-3.5 w-3.5 shrink-0" />
                <span>Светлая</span>
              </>
            ) : (
              <>
                <Moon className="h-3.5 w-3.5 shrink-0" />
                <span>Тёмная</span>
              </>
            )}
          </button>
        </div>
      </div>
    </div>
  )

  return (
    <>
      {/* Desktop pinned floating sidebar */}
      <aside className="fixed top-3 bottom-3 left-3 z-40 hidden w-[228px] lg:block">
        <div className="surface h-full overflow-hidden rounded-[24px]">{content}</div>
      </aside>

      {/* Mobile drawer */}
      {mobileOpen && (
        <div className="fixed inset-0 z-50 flex lg:hidden">
          <div
            className="fixed inset-0 bg-black/55 backdrop-blur-xs"
            onClick={onCloseMobile}
            aria-hidden="true"
          />
          <aside className="relative z-10 h-full w-[264px] overflow-hidden rounded-r-[26px] border-r border-[var(--border-default)] bg-[var(--bg-surface-solid)] shadow-2xl">
            {content}
          </aside>
        </div>
      )}
    </>
  )
}
