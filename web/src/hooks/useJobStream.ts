import { useEffect, useRef } from "react"
import { getStoredAPIKey } from "@/lib/api"

export interface JobProgressSnapshot {
  id: number
  status: string
  total_cost_usd: number
  last_error?: string | null
  articles: {
    id: number
    status: string
    title?: string | null
  }[]
  last_event?: {
    id: number
    event_type: string
    message: string
    created_at: string
  } | null
}

/**
 * Subscribes to /api/v1/jobs/{id}/stream with exponential-backoff reconnection
 * and passes parsed event.data snapshots directly to the caller without issuing
 * redundant REST polling calls on every 2-second SSE tick.
 */
export function useJobStream(
  jobID: number | null,
  enabled: boolean,
  onSnapshot: (snapshot: JobProgressSnapshot) => void
) {
  const callbackRef = useRef(onSnapshot)
  callbackRef.current = onSnapshot

  useEffect(() => {
    if (!jobID || !enabled) return

    let closed = false
    let es: EventSource | null = null
    let retryTimer: number | null = null
    let attempt = 0
    const maxAttempts = 8

    const connect = () => {
      if (closed) return
      const key = getStoredAPIKey()
      const url = key
        ? `/api/v1/jobs/${jobID}/stream?api_key=${encodeURIComponent(key)}`
        : `/api/v1/jobs/${jobID}/stream`

      es = new EventSource(url)

      es.addEventListener("progress", (ev) => {
        attempt = 0
        try {
          const data = JSON.parse((ev as MessageEvent).data) as JobProgressSnapshot
          callbackRef.current(data)
          if (["done", "failed", "cancelled"].includes(data.status)) {
            closed = true
            es?.close()
          }
        } catch {
          // ignore malformed SSE frame
        }
      })

      es.onerror = () => {
        es?.close()
        es = null
        if (closed || attempt >= maxAttempts) return
        const delay = Math.min(15000, 1000 * Math.pow(2, attempt))
        attempt += 1
        retryTimer = window.setTimeout(connect, delay)
      }
    }

    connect()

    return () => {
      closed = true
      if (retryTimer !== null) window.clearTimeout(retryTimer)
      es?.close()
    }
  }, [jobID, enabled])
}
