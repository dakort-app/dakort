import type { Folder, Move, Page, Session } from './types'

// AuthError is a 401: the cookie is missing or the token changed.
export class AuthError extends Error {
  constructor() {
    super('not logged in')
  }
}

export class HTTPError extends Error {
  status: number
  body: Record<string, unknown>
  constructor(status: number, body: Record<string, unknown>, text: string) {
    super(typeof body.error === 'string' ? body.error : text || `HTTP ${status}`)
    this.status = status
    this.body = body
  }
}

async function check(r: Response): Promise<Response> {
  if (r.status === 401) throw new AuthError()
  if (!r.ok) {
    const text = await r.text()
    let body: Record<string, unknown> = {}
    try {
      body = JSON.parse(text)
    } catch {
      // a plain-text error
    }
    throw new HTTPError(r.status, body, text.trim())
  }
  return r
}

export async function getJSON<T>(url: string): Promise<T> {
  return (await check(await fetch(url, { cache: 'no-store' }))).json()
}

// postJSON sends a JSON body; the server refuses any other content type.
export async function postJSON<T>(url: string, body: unknown, signal?: AbortSignal): Promise<T> {
  const r = await fetch(url, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body ?? {}),
    signal,
  })
  return (await check(r)).json()
}

export const api = {
  sessions: () => getJSON<Session[]>('/api/sessions'),
  folders: () => getJSON<Folder[]>('/api/folders'),
  openFolder: (path: string) => postJSON<{ path: string }>('/api/folders/open', { path }),
  closeFolder: (path: string) => postJSON('/api/folders/close', { path }),
  renameFolder: (path: string, name: string) => postJSON<{ path: string }>('/api/folders/rename', { path, name }),
  moves: () => getJSON<Move[]>('/api/folders/moves'),
  // The folder's open tabs, shared by every device; ids null until some
  // device has set them.
  tabs: (folder: string) => getJSON<{ ids: string[] | null }>('/api/tabs?folder=' + encodeURIComponent(folder)),
  setTabs: (folder: string, ids: string[]) => postJSON('/api/tabs', { folder, ids }),
  mkdir: (path: string, name: string) => postJSON<{ path: string }>('/api/browse/mkdir', { path, name }),
  // A file put into the folder (upload.go); the reply is where it landed,
  // which differs from its name when that name was taken.
  upload: async (root: string, file: File, dir = '') => {
    const q = new URLSearchParams({ root, dir, name: file.name })
    const r = await fetch('/api/files/upload?' + q, {
      method: 'POST',
      headers: { 'Content-Type': 'application/octet-stream' },
      body: file,
    })
    return (await (await check(r)).json()) as { path: string }
  },
  tail: (id: string, before?: number, n?: number) => {
    const q = new URLSearchParams()
    if (before !== undefined) q.set('before', String(before))
    if (n !== undefined) q.set('n', String(n))
    return getJSON<Page>(`/api/sessions/${id}/rows?${q}`)
  },
  // A session's subagents (the other agent, asked through Dakort's tool),
  // by the call that started each.
  subagents: (id: string) => getJSON<{ session: string; provider: string; tool?: string }[]>(`/api/sessions/${id}/subagents`),
  after: (id: string, off: number) => getJSON<Page>(`/api/sessions/${id}/rows?after=${off}`),
  // A CLI's sign-in run by the server (SignIn.tsx): start it, follow it,
  // hand Claude the pasted code.
  signIn: (cli: string) => postJSON<SignInState>('/api/signin', { cli }),
  signInState: (cli: string) => getJSON<SignInState>('/api/signin?cli=' + cli),
  signInCode: (cli: string, code: string) => postJSON<SignInState>('/api/signin/code', { cli, code }),
  // The Other devices panel (Devices.tsx): where this computer is reached
  // from, and the password those devices use (chosen on the computer only).
  devices: () => getJSON<DevicesState>('/api/devices'),
  setPassword: (password: string) => postJSON('/api/password', { password }),
  endOtherLogins: () => postJSON('/api/logins/end-others', {}),
  // Whether each CLI is installed and signed in (server/cliauth.go).
  cliAuth: (fresh = false) => getJSON<CliAuth[]>('/api/clis/auth' + (fresh ? '?fresh=1' : '')),
  // A one-time link at one of this computer's addresses, with its QR code
  // (SVG): opened once within 10 minutes it logs that device in.
  pair: (url: string) => postJSON<Pairing>('/api/devices/pair', { url }),
  // The Trash panel (Trash.tsx): what the app's trash holds, and putting
  // one back by the endpoint of its kind.
  trash: () => getJSON<TrashEntry[]>('/api/trash'),
  restore: (t: TrashEntry) =>
    t.kind === 'session'
      ? postJSON(`/api/trash/${t.name}/restore`, {})
      : postJSON(t.kind === 'changes' ? '/api/git/restore' : '/api/files/restore', { trash: t.name }),
}

export type TrashEntry = {
  name: string
  kind: 'session' | 'file' | 'folder' | 'changes'
  title?: string
  provider?: string
  root?: string
  paths?: string[]
  deleted: string
  expires: string
}

export type Pairing = { link: string; qr: string; expires: string }

export type DevicesState = {
  tailscale: 'up' | 'down' | 'none'
  why?: string // down: what Tailscale said
  addrs: { url: string; kind: 'tailnet' | 'https' | 'exposed' }[]
  localUrl: string // this computer's own address, where the password is chosen
  passwordSet: boolean
  local: boolean // this page is on the computer itself
}

export type SignInState = {
  cli: string
  state: 'starting' | 'waiting' | 'done' | 'failed'
  url?: string
  code?: string // Codex: the one-time code to type on its page
  pasteCode?: boolean // Claude: its page hands back a code to paste
  error?: string
}

export const assetURL = (name: string) => `/api/assets/${name}`

export type CliAuth = { name: 'claude' | 'codex'; found: boolean; signedIn?: boolean }
