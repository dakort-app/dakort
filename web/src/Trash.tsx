import { Fragment, useEffect, useState } from 'react'
import { api, HTTPError } from './api'
import type { TrashEntry } from './api'
import { AgentIcon, ChangesIcon, CloseIcon, FileIcon, FolderIcon } from './icons'
import { scrolledEdge } from './a11y'
import { baseName } from './route'
import { refreshLists } from './store'
import { Button } from '@/components/ui/button'
import { sheetBack, sheetPanel } from '@/lib/dialog'

// The Trash panel: everything Dakort has deleted in the last 30 days
// (sessions, files and folders from the file tree, what a discard took
// in Changes), newest first, each with Restore. Each delete's Undo goes
// after 10 s; this is where the rest of the 30 days is (2026-12-06: a
// folder deleted with no question, and only a folder on disk to dig in
// after the Undo had gone). Opened from the activity bar's trash, or the
// phone drawer's foot.
export function Trash({ onClose }: { onClose: () => void }) {
  const [list, setList] = useState<TrashEntry[] | null>(null)
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState('')
  const [done, setDone] = useState<Record<string, true>>({})
  const [failed, setFailed] = useState<Record<string, string>>({})
  const load = () =>
    api
      .trash()
      .then(setList)
      .catch((e) => setErr(e instanceof HTTPError ? e.message : String(e)))
  useEffect(() => {
    load()
  }, [])

  const restore = async (t: TrashEntry) => {
    setBusy(t.name)
    setFailed(({ [t.name]: _, ...rest }) => rest)
    try {
      await api.restore(t)
      setDone((d) => ({ ...d, [t.name]: true }))
      if (t.kind === 'session') void refreshLists()
    } catch (e) {
      const m = e instanceof HTTPError ? e.message : e instanceof TypeError ? 'Dakort could not be reached' : String(e)
      setFailed((f) => ({ ...f, [t.name]: m.charAt(0).toUpperCase() + m.slice(1).replace(/\.?$/, '.') }))
    } finally {
      setBusy('')
    }
  }

  let body
  if (!list) {
    body = err ? (
      <div className="history-empty">
        <div className="form-err" role="alert">
          Could not read the trash.
          <div className="form-err-why">{err}</div>
        </div>
        <Button variant="outline" size="sm" onClick={() => (setErr(''), load())}>
          Try again
        </Button>
      </div>
    ) : (
      <p className="history-empty faint">Loading…</p>
    )
  } else if (!list.length) {
    body = (
      <p className="history-empty faint">
        The trash is empty. What you delete in Dakort stays here for 30 days.
      </p>
    )
  } else {
    body = (
      <ul className="list scroll">
        {byDay(list).map(([day, rows]) => (
          <Fragment key={day}>
            <li className="list-head" role="presentation">
              {day}
            </li>
            {rows.map((t) => (
              <li key={t.name} className="item" data-trash-entry={t.name}>
                <Lead t={t} />
                <div className="item-main">
                  <div className="item-title ellipsis" dir="auto">
                    {title(t)}
                  </div>
                  <div className="faint small ellipsis">{detail(t)}</div>
                  {failed[t.name] && (
                    <div className="error small" role="alert">
                      {failed[t.name]}
                    </div>
                  )}
                </div>
                {done[t.name] ? (
                  <span className="faint small self-center" role="status">
                    Restored
                  </span>
                ) : (
                  <Button variant="outline" size="xs" className="self-center" disabled={!!busy} onClick={() => restore(t)}>
                    {busy === t.name ? 'Restoring…' : 'Restore'}
                  </Button>
                )}
              </li>
            ))}
          </Fragment>
        ))}
      </ul>
    )
  }

  return (
    <div className={sheetBack()} onClick={onClose}>
      <div className={sheetPanel({ className: 'history trash' })} role="dialog" aria-label="Trash" ref={scrolledEdge} onClick={(e) => e.stopPropagation()}>
        <header className="bar">
          <b>Trash</b>
          <span className="grow" />
          <Button variant="ghost" size="icon-sm" className="text-muted-foreground hover:text-foreground" onClick={onClose} aria-label="Close">
            <CloseIcon />
          </Button>
        </header>
        {body}
      </div>
    </div>
  )
}

function Lead({ t }: { t: TrashEntry }) {
  if (t.kind === 'session') return <AgentIcon provider={t.provider} />
  if (t.kind === 'folder') return <FolderIcon />
  if (t.kind === 'changes') return <ChangesIcon />
  return <FileIcon path={t.paths?.[0] ?? ''} />
}

function title(t: TrashEntry): string {
  if (t.kind === 'session') return t.title || 'Untitled session'
  const first = t.paths?.[0] ?? ''
  if (t.kind === 'changes') {
    const more = (t.paths?.length ?? 1) - 1
    return 'Changes to ' + baseName(first) + (more ? ` and ${more} more` : '')
  }
  return baseName(first)
}

// What it was, where it was, and how long it stays.
function detail(t: TrashEntry): string {
  const kind = { session: 'Session', file: 'File', folder: 'Folder', changes: 'Discarded changes' }[t.kind]
  const where = t.root ? baseName(t.root) + (dirOf(t.paths?.[0]) ? '/' + dirOf(t.paths?.[0]) : '') : ''
  const left = Math.max(0, Math.ceil((Date.parse(t.expires) - Date.now()) / 86_400_000))
  // The clock time under Today and Yesterday, the date under Earlier.
  const d = new Date(Date.parse(t.deleted))
  const at = Date.now() - d.getTime() < 2 * 86_400_000 ? d.toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' }) : d.toLocaleDateString(undefined, { month: 'short', day: 'numeric' })
  return [kind, where, 'deleted ' + at, left === 1 ? 'gone tomorrow' : `gone in ${left} days`].filter(Boolean).join(' · ')
}

const dirOf = (p?: string) => (p && p.includes('/') ? p.slice(0, p.lastIndexOf('/')) : '')

// byDay groups entries (newest first) under Today, Yesterday and Earlier.
function byDay(list: TrashEntry[]): [string, TrashEntry[]][] {
  const start = new Date()
  start.setHours(0, 0, 0, 0)
  const today = start.getTime()
  const groups: [string, TrashEntry[]][] = [
    ['Today', []],
    ['Yesterday', []],
    ['Earlier', []],
  ]
  for (const t of list) {
    const at = Date.parse(t.deleted) || 0
    groups[at >= today ? 0 : at >= today - 86_400_000 ? 1 : 2][1].push(t)
  }
  return groups.filter(([, l]) => l.length)
}
