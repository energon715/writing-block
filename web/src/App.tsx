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
import { ContextsView } from "@/components/ContextsView"
import { cn } from "@/lib/utils"

interface UndoToastState {
  jobID: number
  host: string
  remaining: number
}

export default function App() {
  const [showPortal, setShowPortal] = useState(true)
  const [appRevealed, setAppRevealed] = useState(false)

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
        api.listJobs(undefined, 30),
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

  return (
    <div className="relative min-h-screen bg-[#170D21] text-[#F8F4FC]">
      <GlassFilter />

      {/* Fullscreen Dots Portal Entry -> Warp transition into Working Admin */}
      <PortalEntry
        visible={showPortal}
        onEnterComplete={() => {
          setShowPortal(false)
          setAppRevealed(true)
        }}
      />

      {/* Real Working Admin Panel with smooth scale+blur reveal */}
      <div
        aria-hidden={!appRevealed}
        className={cn(
          "relative min-h-screen transition-all duration-[750ms] ease-[cubic-bezier(0.22,1,0.36,1)]",
          appRevealed
            ? "scale-100 opacity-100 blur-0"
            : "pointer-events-none scale-[0.96] opacity-0 blur-[10px]"
        )}
      >
        <AmbientGlow />

        <Topbar
          activeTab={activeTab}
          onTabChange={setActiveTab}
          onOpenPortal={() => {
            setAppRevealed(false)
            setShowPortal(true)
          }}
          apiOnline={apiOnline}
          stats={stats}
          jobs={jobs}
          onSelectJob={(id) => {
            setSelectedJobID(id)
            setActiveTab("core")
          }}
        />

        <main>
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
