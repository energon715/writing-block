import { Suspense, lazy, useCallback, useEffect, useState } from "react"
import {
  BookMarked,
  FileText,
  Layers,
  Menu,
  Play,
  Undo2,
  X,
} from "lucide-react"
import {
  api,
  GenerationPreset,
  GlobalStats,
  JobSummary,
  ModelContextItem,
} from "@/lib/api"
import { AppRoute, parseRoute, routeToPath } from "@/lib/router"
import { useTheme } from "@/hooks/useTheme"
import { Button } from "@/components/ui/button"
import { UnbloMark, isActiveStatus } from "@/components/UnbloBrand"
import { Sidebar } from "@/components/layout/Sidebar"
import { QueuePopover } from "@/components/layout/QueuePopover"
import { CornerGlow } from "@/components/layout/CornerGlow"
import { LaunchView } from "@/components/launch/LaunchView"

const CoreView = lazy(() =>
  import("@/components/core/CoreView").then((m) => ({ default: m.CoreView }))
)
const ArticleView = lazy(() =>
  import("@/components/article/ArticleView").then((m) => ({ default: m.ArticleView }))
)
const JournalView = lazy(() =>
  import("@/components/journal/JournalView").then((m) => ({ default: m.JournalView }))
)
const ContextsView = lazy(() =>
  import("@/components/contexts/ContextsView").then((m) => ({
    default: m.ContextsView,
  }))
)

interface UndoToastState {
  jobID: number
  host: string
  remaining: number
}

const POLL_INTERVAL_MS = 15000

function pageMeta(route: AppRoute): {
  heading: string
  badge?: string
  docTitle: string
  icon: typeof Play
} {
  switch (route.page) {
    case "launch":
      return { heading: "Запуск", docTitle: "Unblo", icon: Play }
    case "jobs":
      return route.jobID
        ? {
            heading: "Задание",
            badge: `#${route.jobID}`,
            docTitle: `Unblo — Задание #${route.jobID}`,
            icon: Layers,
          }
        : {
            heading: "Ядро и очередь",
            docTitle: "Unblo — Ядро и очередь",
            icon: Layers,
          }
    case "journal":
      return {
        heading: "Статьи и журнал",
        docTitle: "Unblo — Журнал",
        icon: FileText,
      }
    case "article":
      return {
        heading: "Статья",
        badge: `#${route.articleID}`,
        docTitle: `Unblo — Статья #${route.articleID}`,
        icon: FileText,
      }
    case "contexts":
      return {
        heading: "Контексты и шаблоны",
        docTitle: "Unblo — Контексты",
        icon: BookMarked,
      }
  }
}

export default function App() {
  const { theme, toggleTheme } = useTheme()
  const [route, setRoute] = useState<AppRoute>(() =>
    typeof window !== "undefined"
      ? parseRoute(window.location.pathname)
      : { page: "launch" }
  )
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false)

  const [apiOnline, setApiOnline] = useState(false)
  const [stats, setStats] = useState<GlobalStats | null>(null)
  const [jobs, setJobs] = useState<JobSummary[]>([])
  const [presets, setPresets] = useState<GenerationPreset[]>([])
  const [contexts, setContexts] = useState<ModelContextItem[]>([])
  const [undoToast, setUndoToast] = useState<UndoToastState | null>(null)

  const navigate = useCallback((next: AppRoute, replace = false) => {
    const path = routeToPath(next)
    if (typeof window !== "undefined" && window.location.pathname !== path) {
      if (replace) {
        window.history.replaceState({}, "", path)
      } else {
        window.history.pushState({}, "", path)
      }
    }
    setRoute(next)
  }, [])

  useEffect(() => {
    const onPopState = () => {
      setRoute(parseRoute(window.location.pathname))
    }
    window.addEventListener("popstate", onPopState)
    return () => window.removeEventListener("popstate", onPopState)
  }, [])

  const { heading, badge, docTitle, icon: PageIcon } = pageMeta(route)
  useEffect(() => {
    document.title = docTitle
  }, [docTitle])

  const refreshLiveState = useCallback(async () => {
    try {
      await api.health()
      setApiOnline(true)
    } catch {
      setApiOnline(false)
      return
    }
    try {
      const [s, j] = await Promise.all([
        api.stats(),
        api.listJobs({ archived: "active", limit: 30 }),
      ])
      setStats(s)
      setJobs(j.jobs || [])
    } catch {
      // ignore if API key is not configured yet
    }
  }, [])

  const refreshConfigData = useCallback(async () => {
    try {
      const [p, c] = await Promise.all([api.listPresets(), api.listContexts()])
      setPresets(p.presets || [])
      setContexts(c.contexts || [])
    } catch {
      // ignore if API key is not configured yet
    }
  }, [])

  const refreshAll = useCallback(async () => {
    await Promise.all([refreshLiveState(), refreshConfigData()])
  }, [refreshLiveState, refreshConfigData])

  // Visibility-aware 15-second background polling (pauses on hidden tabs and
  // refreshes immediately when the user returns to the tab).
  useEffect(() => {
    refreshAll()

    let timer: number | null = null
    const start = () => {
      if (timer !== null) return
      timer = window.setInterval(refreshLiveState, POLL_INTERVAL_MS)
    }
    const stop = () => {
      if (timer === null) return
      window.clearInterval(timer)
      timer = null
    }

    if (document.visibilityState !== "hidden") {
      start()
    }

    const onVisibility = () => {
      if (document.visibilityState === "hidden") {
        stop()
      } else {
        refreshAll()
        start()
      }
    }
    document.addEventListener("visibilitychange", onVisibility)
    return () => {
      stop()
      document.removeEventListener("visibilitychange", onVisibility)
    }
  }, [refreshAll, refreshLiveState])

  useEffect(() => {
    if (!undoToast) return
    if (undoToast.remaining <= 0) {
      setUndoToast(null)
      return
    }
    const t = window.setTimeout(() => {
      setUndoToast((prev) =>
        prev ? { ...prev, remaining: prev.remaining - 1 } : null
      )
    }, 1000)
    return () => window.clearTimeout(t)
  }, [undoToast])

  function handleJobCreated(jobID: number, undoSeconds: number, host: string) {
    navigate({ page: "jobs", jobID })
    refreshLiveState()
    if (undoSeconds > 0) {
      setUndoToast({ jobID, host, remaining: undoSeconds })
    }
  }

  async function handleUndoLaunch() {
    if (!undoToast) return
    try {
      await api.cancelJob(undoToast.jobID)
    } finally {
      setUndoToast(null)
      refreshLiveState()
    }
  }

  async function handleArchiveCompleted() {
    try {
      await api.archiveCompletedJobs()
      await refreshLiveState()
    } catch {
      // ignore
    }
  }

  const activeJobsCount = jobs.filter((j) => isActiveStatus(j.status)).length

  return (
    <div className="relative isolate flex min-h-screen bg-[var(--bg-canvas)] text-[var(--text-primary)]">
      <CornerGlow />

      <Sidebar
        route={route}
        onNavigate={navigate}
        activeJobsCount={activeJobsCount}
        apiOnline={apiOnline}
        stats={stats}
        theme={theme}
        onToggleTheme={toggleTheme}
        mobileOpen={mobileMenuOpen}
        onCloseMobile={() => setMobileMenuOpen(false)}
      />

      <div className="relative z-10 flex min-w-0 flex-1 flex-col lg:pl-[240px]">
        {/* Floating liquid-glass header pills over a seamless top fade */}
        <header className="app-header-fade pointer-events-none sticky top-0 z-30 flex h-[68px] shrink-0 items-center justify-between gap-3 px-4 pt-1 sm:px-5">
          <div className="pointer-events-auto flex min-w-0 items-center gap-2">
            <button
              type="button"
              onClick={() => setMobileMenuOpen(true)}
              aria-label="Открыть меню"
              className="liquid-glass liquid-glass-interactive liquid-sheen flex h-10 w-10 shrink-0 cursor-pointer items-center justify-center rounded-full text-[var(--text-primary)] lg:hidden"
            >
              <Menu className="h-4 w-4" />
            </button>

            <div
              className={
                badge
                  ? "liquid-glass liquid-sheen flex h-10 min-w-0 items-center gap-2 rounded-full pr-2 pl-2"
                  : "liquid-glass liquid-sheen flex h-10 min-w-0 items-center gap-2 rounded-full pr-4 pl-2"
              }
            >
              <UnbloMark size={22} className="lg:hidden" />
              <span
                className="hidden h-6 w-6 shrink-0 items-center justify-center rounded-full lg:inline-flex"
                style={{
                  backgroundColor: "var(--accent-soft)",
                  color: "var(--accent)",
                }}
              >
                <PageIcon className="h-3.5 w-3.5" />
              </span>
              <h1 className="truncate text-[13px] font-semibold text-[var(--text-primary)]">
                {heading}
              </h1>
              {badge && (
                <span
                  className="shrink-0 rounded-full border px-2 py-0.5 font-mono text-[11px] font-medium"
                  style={{
                    backgroundColor: "var(--accent-2-soft)",
                    borderColor: "var(--accent-2-border)",
                    color: "var(--accent-2-text)",
                  }}
                >
                  {badge}
                </span>
              )}
            </div>
          </div>

          <div className="pointer-events-auto shrink-0">
            <QueuePopover
              jobs={jobs}
              onSelectJob={(jobID) => navigate({ page: "jobs", jobID })}
              onOpenJournal={() => navigate({ page: "journal" })}
              onArchiveCompleted={handleArchiveCompleted}
            />
          </div>
        </header>

        <main className="flex-1 px-4 pt-1 pb-5 sm:px-5">
          <Suspense
            fallback={
              <div className="py-16 text-center text-xs text-[var(--text-muted)]">
                Загрузка раздела...
              </div>
            }
          >
            {route.page === "launch" && (
              <LaunchView
                stats={stats}
                presets={presets}
                contexts={contexts}
                onPresetsChanged={refreshConfigData}
                onJobCreated={handleJobCreated}
                onOpenContextsTab={() => navigate({ page: "contexts" })}
              />
            )}

            {route.page === "jobs" && (
              <CoreView
                jobs={jobs}
                selectedJobID={route.jobID}
                onSelectJob={(jobID) => navigate({ page: "jobs", jobID })}
                onOpenArticle={(articleID) => navigate({ page: "article", articleID })}
                onOpenJournal={() => navigate({ page: "journal" })}
                onArchiveCompleted={handleArchiveCompleted}
                onRefreshJobs={refreshLiveState}
              />
            )}

            {route.page === "article" && (
              <ArticleView
                articleID={route.articleID}
                onBackToJob={(jobID) => navigate({ page: "jobs", jobID })}
                onBackToJournal={() => navigate({ page: "journal" })}
                onRefreshJobs={refreshLiveState}
              />
            )}

            {route.page === "journal" && (
              <JournalView
                onOpenArticle={(articleID) => navigate({ page: "article", articleID })}
                onSelectJob={(jobID) => navigate({ page: "jobs", jobID })}
                onRefreshActiveJobs={refreshLiveState}
              />
            )}

            {route.page === "contexts" && (
              <ContextsView
                contexts={contexts}
                presets={presets}
                onRefresh={refreshAll}
              />
            )}
          </Suspense>
        </main>
      </div>

      {/* Non-annoying 5-second Undo Toast after creating a job */}
      {undoToast && (
        <div
          style={{ transformOrigin: "bottom right" }}
          className="glass-popover animate-glass-pop fixed right-4 bottom-4 z-50 flex items-center gap-3 rounded-[24px] px-4 py-3 sm:right-5 sm:bottom-5"
        >
          <div className="text-xs">
            <div className="font-semibold text-[var(--text-primary)]">
              Задание #{undoToast.jobID} в очереди
            </div>
            <div className="font-mono text-[11px] text-[var(--text-muted)]">
              {undoToast.host} · старт через {undoToast.remaining}с
            </div>
          </div>
          <Button size="sm" variant="destructive" onClick={handleUndoLaunch}>
            <Undo2 className="h-3.5 w-3.5" />
            <span>Отменить</span>
          </Button>
          <button
            type="button"
            onClick={() => setUndoToast(null)}
            aria-label="Скрыть уведомление"
            className="cursor-pointer rounded-md p-1 text-[var(--text-muted)] hover:text-[var(--text-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      )}
    </div>
  )
}
