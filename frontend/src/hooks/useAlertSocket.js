import { useEffect, useRef, useState } from 'react'
import { ALERTS_WS_URL } from '../api.js'

const MAX_RETRY_DELAY_MS = 15000

/**
 * Keeps a WebSocket open to the backend's alert stream and calls onAlert for
 * every alert received. Reconnects automatically with exponential backoff.
 *
 * Returns the connection status: 'connecting' | 'open' | 'closed'.
 */
export function useAlertSocket(onAlert) {
  const [status, setStatus] = useState('connecting')

  // Always call the latest callback without reconnecting when it changes.
  const onAlertRef = useRef(onAlert)
  useEffect(() => {
    onAlertRef.current = onAlert
  }, [onAlert])

  useEffect(() => {
    let socket = null
    let retryTimer = null
    let attempts = 0
    let stopped = false

    const connect = () => {
      setStatus('connecting')
      socket = new WebSocket(ALERTS_WS_URL)

      socket.onopen = () => {
        attempts = 0
        setStatus('open')
      }
      socket.onmessage = (event) => {
        try {
          onAlertRef.current?.(JSON.parse(event.data))
        } catch {
          console.warn('Ignoring a malformed alert message')
        }
      }
      socket.onclose = () => {
        if (stopped) return
        setStatus('closed')
        const delay = Math.min(1000 * 2 ** attempts, MAX_RETRY_DELAY_MS)
        attempts += 1
        retryTimer = setTimeout(connect, delay)
      }
      // onclose always follows onerror, so reconnecting is handled there.
      socket.onerror = () => socket.close()
    }

    connect()
    return () => {
      stopped = true
      clearTimeout(retryTimer)
      socket?.close()
    }
  }, [])

  return status
}
