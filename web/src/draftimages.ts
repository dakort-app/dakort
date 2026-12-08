import type { Attachment } from './images'

// A draft's images, kept in IndexedDB so a reload keeps them (they are too
// big for localStorage). Only the shrunk copy that is sent is kept; the
// thumbnail's address is made again from it on the way back.
type Kept = { mediaType: string; data: string; size: number }

let opened: Promise<IDBDatabase> | null = null
const db = () =>
  (opened ??= new Promise((res, rej) => {
    const r = indexedDB.open('dakort-drafts', 1)
    r.onupgradeneeded = () => r.result.createObjectStore('images')
    r.onsuccess = () => res(r.result)
    r.onerror = () => rej(r.error)
  }))

function run<T>(mode: IDBTransactionMode, act: (s: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  return db().then(
    (d) =>
      new Promise<T>((res, rej) => {
        const req = act(d.transaction('images', mode).objectStore('images'))
        req.onsuccess = () => res(req.result)
        req.onerror = () => rej(req.error)
      }),
  )
}

export function saveDraftImages(key: string, list: Attachment[]): Promise<unknown> {
  const kept: Kept[] = list.filter((a) => a.data).map(({ mediaType, data, size }) => ({ mediaType, data, size }))
  return (kept.length ? run('readwrite', (s) => s.put(kept, key)) : run('readwrite', (s) => s.delete(key))).catch(() => {})
}

export async function loadDraftImages(key: string): Promise<Attachment[]> {
  const kept = await run<Kept[] | undefined>('readonly', (s) => s.get(key)).catch(() => undefined)
  return (kept ?? []).map((k) => {
    const bytes = Uint8Array.from(atob(k.data), (c) => c.charCodeAt(0))
    return { ...k, url: URL.createObjectURL(new Blob([bytes], { type: k.mediaType })) }
  })
}
