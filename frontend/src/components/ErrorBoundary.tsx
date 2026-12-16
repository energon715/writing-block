import React from "react"
import { AlertTriangle, RotateCcw } from "lucide-react"

interface State {
  hasError: boolean
  message: string
}

export class ErrorBoundary extends React.Component<
  { children: React.ReactNode },
  State
> {
  state: State = { hasError: false, message: "" }

  static getDerivedStateFromError(error: Error): State {
    return { hasError: true, message: error.message || "Непредвиденная ошибка" }
  }

  render() {
    if (!this.state.hasError) return this.props.children

    return (
      <div className="flex min-h-screen items-center justify-center p-6">
        <div className="surface max-w-md rounded-[24px] p-6 text-center">
          <AlertTriangle
            className="mx-auto mb-3 h-6 w-6"
            style={{ color: "var(--danger-text)" }}
          />
          <h2 className="text-base font-semibold">Ошибка отображения интерфейса</h2>
          <p className="mt-1.5 font-mono text-xs text-[var(--text-secondary)]">
            {this.state.message}
          </p>
          <button
            type="button"
            onClick={() => window.location.reload()}
            className="liquid-glass-primary liquid-sheen mt-4 inline-flex h-9 cursor-pointer items-center gap-2 rounded-full px-4 text-xs font-medium [&>*]:relative [&>*]:z-10"
          >
            <RotateCcw className="h-3.5 w-3.5" />
            <span>Перезагрузить</span>
          </button>
        </div>
      </div>
    )
  }
}
