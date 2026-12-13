import { useState, useEffect, useCallback } from "react"
import { Undo2, X } from "lucide-react"
import {
  api,
  GenerationPreset,
  GlobalStats,
  JobSummary,
  ModelContextItem,
} from "@/lib/api"
import { GlassFilter, LiquidButton } from "@/components/ui/button"
import { AmbientGlow } from "@/components/UnbloBrand"
import { PortalEntry } from "@/components/PortalEntry"
import { AppTab, Topbar } from "@/components/Topbar"
import { LaunchView } from "@/components/LaunchView"
import { CoreView } from "@/components/CoreView"
import { ArticleView } from "@/components/ArticleView"
import { JournalView } from "@/components/JournalView"
import { ContextsView } from "@/components/ContextsView"
import { cn } from "@/lib/utils"

interface UndoToastState {
  jobID: number
  host: string
  remaining: number
}

const PORTAL_ENTERED_KEY = "unblo_portal_entered"

export default function App() {
  const forcePortal =
    typeof window !== "undefined" &&
    new URLSearchParams(window.location.search).get("portal") === "1"

  const alreadyEntered =
    !forcePortal &&
    typeof window !== "undefined" &&
    sessionStorage.getItem(PORTAL_ENTERED_KEY) === "1"

  const [showPortal, setShowPortal] = useState(!alreadyEntered)
  const [appRevealed, setAppRevealed] = useState(alreadyEntered)

  const [activeTab, setActiveTab] = useState<AppTab>("launch")
  const [apiOnline, setApiOnline] = useState(false)
  const [stats, setStats] = useState<GlobalStats | null>(null)
  const [jobs, setJobs] = useState<JobSummary[]>([])
  const [presets, setPresets] = useState<GenerationPreset[]>([])
  const [contexts, setContexts] = useState<ModelContextItem[]>([])

  const [selectedJobID, setSelectedJobID] = useState<number | null>(null)
  const [selectedArticleID, setSelectedArticleID] = useState<number | null>(null)
  const [undoToast, setUndoToast] = useState<UndoToastState | null>(null)

  const refreshCoreData = useCallback(async () => {
    try {
      await api.health()
      setApiOnline(true)
    } catch {
      setApiOnline(false)
      return
    }

    try {
      const [s, j, p, c] = await Promise.all([
        api.stats(),
        api.listJobs({ archived: "active", limit: 30 }),
        api.listPresets(),
        api.listContexts(),
      ])
      setStats(s)
      setJobs(j.jobs || [])
      setPresets(p.presets || [])
      setContexts(c.contexts || [])
    } catch {
      // ignore if API key not yet configured
    }
  }, [])

  useEffect(() => {
    refreshCoreData()
    const timer = setInterval(refreshCoreData, 5000)
    return () => clearInterval(timer)
  }, [refreshCoreData])

  // Undo toast countdown timer
  useEffect(() => {
    if (!undoToast) return
    if (undoToast.remaining <= 0) {
      setUndoToast(null)
      return
    }
    const t = setTimeout(() => {
      setUndoToast((prev) =>
        prev ? { ...prev, remaining: prev.remaining - 1 } : null
      )
    }, 1000)
    return () => clearTimeout(t)
  }, [undoToast])

  function handleJobCreated(jobID: number, undoSeconds: number, host: string) {
    setSelectedJobID(jobID)
    setActiveTab("core")
    refreshCoreData()
    if (undoSeconds > 0) {
      setUndoToast({ jobID, host, remaining: undoSeconds })
    }
  }

  async function handleUndoLaunch() {
    if (!undoToast) return
    try {
      await api.cancelJob(undoToast.jobID)
      setUndoToast(null)
      refreshCoreData()
    } catch {
      setUndoToast(null)
    }
  }

  async function handleArchiveCompleted() {
    try {
      await api.archiveCompletedJobs()
      await refreshCoreData()
    } catch {
      // ignore
    }
  }

  return (
    <div className="relative min-h-screen bg-[#170D21] text-[#F8F4FC] lg:h-screen lg:overflow-hidden">
      <GlassFilter />

      {/* Fullscreen Dots Portal Entry -> Soft crossfade into Working Admin */}
      <PortalEntry
        visible={showPortal}
        onEnterComplete={() => {
          sessionStorage.setItem(PORTAL_ENTERED_KEY, "1")
          if (window.location.search.includes("portal=1")) {
            window.history.replaceState({}, "", window.location.pathname)
          }
          setShowPortal(false)
          setAppRevealed(true)
        }}
      />

      {/* Real Working Admin Panel with gentle, GPU-light reveal */}
      <div
        aria-hidden={!appRevealed}
        className={cn(
          "relative flex min-h-screen flex-col will-change-[opacity,transform] transition-[opacity,transform] duration-[520ms] ease-[cubic-bezier(0.22,1,0.36,1)] lg:h-screen lg:overflow-hidden",
          appRevealed
            ? "translate-y-0 scale-100 opacity-100"
            : "pointer-events-none translate-y-2 scale-[0.985] opacity-0"
        )}
      >
        <AmbientGlow />

        <Topbar
          activeTab={activeTab}
          onTabChange={setActiveTab}
          onOpenPortal={() => {
            sessionStorage.removeItem(PORTAL_ENTERED_KEY)
            setAppRevealed(false)
            setShowPortal(true)
          }}
          onArchiveCompleted={handleArchiveCompleted}
          apiOnline={apiOnline}
          stats={stats}
          jobs={jobs}
          onSelectJob={(id) => {
            setSelectedJobID(id)
            setActiveTab("core")
          }}
        />

        <main className="min-h-0 flex-1 overflow-y-auto lg:overflow-hidden">
          {activeTab === "launch" && (
            <LaunchView
              stats={stats}
              presets={presets}
              contexts={contexts}
              onPresetsChanged={refreshCoreData}
              onJobCreated={handleJobCreated}
              onOpenContextsTab={() => setActiveTab("contexts")}
            />
          )}

          {activeTab === "core" && (
            <CoreView
              jobs={jobs}
              selectedJobID={selectedJobID}
              onSelectJob={(id) => setSelectedJobID(id)}
              onOpenArticle={(articleID) => {
                setSelectedArticleID(articleID)
                setActiveTab("article")
              }}
              onOpenJournal={() => setActiveTab("journal")}
              onArchiveCompleted={handleArchiveCompleted}
              onRefreshJobs={refreshCoreData}
            />
          )}

          {activeTab === "article" && (
            <ArticleView
              articleID={selectedArticleID}
              onBackToCore={() => setActiveTab("core")}
              onRefreshJobs={refreshCoreData}
            />
          )}

          {activeTab === "journal" && (
            <JournalView
              onOpenArticle={(articleID) => {
                setSelectedArticleID(articleID)
                setActiveTab("article")
              }}
              onSelectJob={(jobID) => {
                setSelectedJobID(jobID)
                setActiveTab("core")
              }}
              onRefreshActiveJobs={refreshCoreData}
            />
          )}

          {activeTab === "contexts" && (
            <ContextsView
              contexts={contexts}
              presets={presets}
              onRefresh={refreshCoreData}
            />
          )}
        </main>

        {/* Non-annoying 5-second Undo Toast after creating a job */}
        {undoToast && (
          <div className="glass-popover fixed right-5 bottom-5 z-50 flex items-center gap-3 rounded-2xl px-4 py-3">
            <div className="text-xs">
              <div className="font-semibold text-white">
                Задание #{undoToast.jobID} поставлено в очередь
              </div>
              <div className="font-mono text-[11px] text-[#C7B6D6]">
                {undoToast.host} · старт через {undoToast.remaining}с
              </div>
            </div>
            <LiquidButton size="sm" variant="destructive" onClick={handleUndoLaunch}>
              <Undo2 className="h-3.5 w-3.5" />
              <span>Отменить</span>
            </LiquidButton>
            <button
              type="button"
              onClick={() => setUndoToast(null)}
              className="cursor-pointer rounded-lg p-1 text-[#BFAED0] hover:text-white"
            >
              <X className="h-4 w-4" />
            </button>
          </div>
        )}
      </div>
    </div>
  )
}
