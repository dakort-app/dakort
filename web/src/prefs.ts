import { useSyncExternalStore } from 'react'

// Choices kept on this device, beside the theme (theme.ts).
// foldWork: a reply's working (its notes between calls, the calls, the
// thinking) folds into one line over the answer, the line naming the
// latest thing done; off, the working shows as it went.

const foldKey = 'dakort.foldWork'
const listeners = new Set<() => void>()

export const isFoldWork = () => localStorage.getItem(foldKey) === 'on'

export function setFoldWork(on: boolean) {
  localStorage.setItem(foldKey, on ? 'on' : 'off')
  listeners.forEach((f) => f())
}

const subscribe = (f: () => void) => {
  listeners.add(f)
  // Another tab of the app changed it.
  const storage = (e: StorageEvent) => e.key === foldKey && f()
  window.addEventListener('storage', storage)
  return () => {
    listeners.delete(f)
    window.removeEventListener('storage', storage)
  }
}

export const useFoldWork = () => useSyncExternalStore(subscribe, isFoldWork)
