import { useCallback, useRef, useState } from 'react'

const TOAST_LIFETIME_MS = 7000

const styles = {
  success: 'border-emerald-200 bg-emerald-50 text-emerald-900',
  error: 'border-red-200 bg-red-50 text-red-900',
  alert: 'border-red-300 bg-white text-slate-900 ring-2 ring-red-200',
  info: 'border-slate-200 bg-white text-slate-900',
}

/** State for a stack of self-dismissing toasts. */
export function useToasts() {
  const [toasts, setToasts] = useState([])
  const nextId = useRef(1)

  const dismissToast = useCallback((id) => {
    setToasts((current) => current.filter((toast) => toast.id !== id))
  }, [])

  const pushToast = useCallback(
    (toast) => {
      const id = nextId.current++
      // Keep at most five on screen so a burst of alerts cannot cover the page.
      setToasts((current) => [...current.slice(-4), { id, type: 'info', ...toast }])
      setTimeout(() => dismissToast(id), TOAST_LIFETIME_MS)
    },
    [dismissToast],
  )

  return { toasts, pushToast, dismissToast }
}

export function Toasts({ toasts, onDismiss }) {
  return (
    <div aria-live="polite" className="pointer-events-none fixed right-3 top-16 z-50 flex w-80 max-w-[calc(100vw-1.5rem)] flex-col gap-2">
      {toasts.map((toast) => (
        <div key={toast.id} className={`toast pointer-events-auto rounded-lg border p-3 shadow-lg ${styles[toast.type]}`}>
          <div className="flex items-start justify-between gap-3">
            <div className="min-w-0">
              <p className="text-sm font-semibold">{toast.title}</p>
              {toast.message && <p className="mt-0.5 break-words text-sm opacity-80">{toast.message}</p>}
            </div>
            <button
              type="button"
              onClick={() => onDismiss(toast.id)}
              aria-label="Dismiss"
              className="-mr-1 -mt-1 rounded p-1 text-lg leading-none opacity-50 hover:opacity-100"
            >
              ×
            </button>
          </div>
        </div>
      ))}
    </div>
  )
}
