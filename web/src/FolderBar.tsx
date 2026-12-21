import { Fragment, useEffect, useRef, useState, type PointerEvent, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { Slot } from 'radix-ui'
import { sheetBack, sheetPanel } from '@/lib/dialog'
import { activate, scrolledEdge } from './a11y'
import { ask } from './ask'
import { api, HTTPError, postJSON } from './api'
import { cliLabel, cliSays, refreshConfig, releasesURL, useConfig, type CLI, type CLIUpdate } from './config'
import { StreamDot } from './Home'
import { Mark } from './mark'
import { ChevronDownIcon, CloseIcon, CopyIcon, DevicesIcon, FoldWorkIcon, Icon, MoonIcon, PencilIcon, PlusIcon, ProjectIcon, SettingsIcon, SidebarIcon, SoundIcon, TerminalIcon, TrashIcon, UpdateIcon } from './icons'
import { copyText } from './clip'
import { keepInView } from './PopMenu'
import { busy, tasksTitle, working } from './live'
import { folderKey, followMoves, inProjectOrder, isUnread, projectOrder, sameFolder, setProjectOrder } from './local'
import { OpenFolder } from './OpenFolder'
import { ago, baseName, folderHash } from './route'
import { refreshLists, useStore } from './store'
import { isDark, setDark } from './theme'
import { ErrorMark } from './ToolView'
import type { Folder, LeftoverRef } from './types'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { menuItem, menuLabel, menuSeparator, menuShortcut, menuSurface } from '@/lib/menu'
import { SwitchLook } from '@/lib/switch'
import { setFoldWork, useFoldWork } from './prefs'
import { chime, pickSound, setDoneSound, setSoundVolume, sounds, useDoneSound, usePickedSound, useSoundVolume, type SoundName } from './sound'
import { DropdownMenu, DropdownMenuContent, DropdownMenuRadioGroup, DropdownMenuRadioItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { toastClass } from '@/lib/toast'

// The open folders: switching, opening and closing them all happen here,
// there is no folder page and no top bar. They are a list at the top of
// the explorer (on a phone, its drawer); with the explorer hidden nothing
// takes their place but a dot on the explorer's button when another folder
// has activity. Each carries a dot: working (a turn running) or finished
// and not yet seen. Sorted by name, so rows do not jump around as sessions
// get activity.

// Rows the explorer's list shows before "+N more": the current folder and
// the most recently active others. Three unless the bar under the list was
// dragged, kept per browser: one person wanted four, another three.
const rowsKey = 'dakort.projectRows'
const visitsKey = 'dakort.projectVisits'
const clampRows = (n: number) => Math.min(12, Math.max(2, Math.round(n) || 3))
const foldedKey = 'dakort.foldersFolded'

function useFolders(current: string) {
  const folders = useStore((s) => s.folders)
  const sessions = useStore((s) => s.sessions)
  const live = useStore((s) => s.status)
  const [picking, setPicking] = useState(false)
  const [order, setOrder] = useState(projectOrder)

  const open = inProjectOrder(
    folders.filter((f) => (f.open && !f.missing) || f.path === current),
    order,
    baseName,
  )

  // A row dragged with the mouse moves the project up or down the list,
  // as a tab moves along its strip: past 6 px it is a drag, a line marks
  // the gap it would land in (only where letting go would move it), and
  // the click that ends it opens nothing. Plain pointer events, as the
  // tabs'. A touch screen keeps its swipe for scrolling.
  const [drag, setDrag] = useState<{ path: string; line: { path: string; after: boolean } | null } | null>(null)
  const dragged = useRef(false)
  const dragRow = (e: PointerEvent<HTMLDivElement>, f: Folder) => {
    dragged.current = false
    if (e.pointerType !== 'mouse' || e.button !== 0 || (e.target as HTMLElement).closest('button, input')) return
    const y0 = e.clientY
    const rows = [...(e.currentTarget.parentElement?.querySelectorAll<HTMLElement>(':scope > .folder-row[data-folder]') ?? [])].map((r) => {
      const b = r.getBoundingClientRect()
      return { path: r.dataset.folder!, mid: b.top + b.height / 2 }
    })
    const me = rows.findIndex((r) => r.path === f.path)
    if (me < 0 || rows.length < 2) return
    let gap = me
    const still = () => gap === me || gap === me + 1
    const move = (ev: globalThis.PointerEvent) => {
      if (!dragged.current && Math.abs(ev.clientY - y0) < 6) return
      if (!dragged.current) document.documentElement.classList.add('tab-dragging') // no text selection on the way
      dragged.current = true
      gap = rows.filter((r) => r.mid < ev.clientY).length
      const line = still() ? null : gap < rows.length ? { path: rows[gap].path, after: false } : { path: rows[rows.length - 1].path, after: true }
      setDrag((d) => (d && d.line?.path === line?.path && d.line?.after === line?.after ? d : { path: f.path, line }))
    }
    const up = () => {
      removeEventListener('pointermove', move)
      removeEventListener('pointerup', up)
      removeEventListener('pointercancel', up)
      setDrag(null)
      if (!dragged.current) return
      document.documentElement.classList.remove('tab-dragging')
      getSelection()?.removeAllRanges()
      if (still()) return
      // Into the whole list, the projects folded under "N more" included:
      // before the row it was let go above, else after the last one shown.
      const rest = open.filter((o) => o.path !== f.path)
      const at = gap < rows.length ? rest.findIndex((o) => o.path === rows[gap].path) : rest.findIndex((o) => o.path === rows[rows.length - 1].path) + 1
      rest.splice(at, 0, f)
      const keys = rest.map((o) => folderKey(o.path))
      setProjectOrder(keys)
      setOrder(keys)
    }
    addEventListener('pointermove', move)
    addEventListener('pointerup', up)
    addEventListener('pointercancel', up)
  }
  const state = (f: Folder) => {
    const mine = sessions.filter((s) => sameFolder(s.folder, f.path))
    if (mine.some((s) => live.turns[s.id]?.permissions.length)) return 'needs'
    if (mine.some((s) => working(live, s.id))) return 'run'
    if (f.path !== current && mine.some((s) => isUnread(s) && failed(live.ended[s.id]))) return 'fail'
    if (f.path !== current && mine.some(isUnread)) return 'unread'
    if (mine.some((s) => busy(live, s.id))) return 'tasks'
    return ''
  }
  // The row's state goes in its trailing slot, the one column every
  // project row and the file tree's change letters share (VS Code's
  // decorations); the folder mark stays in the lead, so every row starts
  // the same. The close × takes the slot under the pointer.
  const mark = (f: Folder) => {
    const st = state(f)
    return st ? <span className={'dot ' + st} role="img" aria-label={titles[st as Activity]} /> : null
  }
  const lead = <span className="lead"><ProjectIcon /></span>
  const go = (f: Folder) => {
    if (f.path !== current) location.hash = folderHash(f.path)
  }
  // Closing only takes a folder off the list (on every device); it comes
  // back by itself when one of its sessions has new activity. Closing the
  // current one moves to a neighbour, or home when it was the last. It
  // asks first, from the × and the row's menu alike (2026-12-07).
  const close = async (f: Folder) => {
    if (!(await ask({ title: `Close ${baseName(f.path)}?`, text: 'It leaves the list on every device and comes back when one of its sessions has new activity. Nothing on disk changes.', action: 'Close' }))) return
    const i = open.indexOf(f)
    const next = open[i + 1] ?? open[i - 1]
    if (f.path === current && next) location.hash = folderHash(next.path)
    try {
      await api.closeFolder(f.path)
    } finally {
      // home only once the list says closed, or it would come straight back
      await refreshLists()
      if (f.path === current && !next) location.hash = '#/'
    }
  }
  // Renaming the folder itself, on disk; its sessions follow (move.go).
  // Double-click or right-click on a laptop, a long press on a phone, as
  // with tabs.
  const [renaming, setRenaming] = useState('')
  // A refusal names the processes a turn left running in the folder, if
  // that is what blocks it, each with a Stop that ends it and tries again.
  const [renameError, setRenameError] = useState<{ path: string; name: string; msg: string; leftovers?: LeftoverRef[] } | null>(null)
  const press = useRef(0)
  const startRename = (f: Folder) => {
    setRenameError(null)
    setRowMenu(null)
    setRenaming(f.path)
  }
  // A row's menu (right-click, or a long press on a phone): the whole
  // path on top, then Rename, Copy path and Close. A phone has no hover to
  // show the path, and a long press used to rename at once.
  const [rowMenu, setRowMenu] = useState<{ f: Folder; at: DOMRect } | null>(null)
  const [copied, setCopied] = useState('')
  useEffect(() => {
    if (!rowMenu) return
    const off = (e: Event) => !(e.target as HTMLElement).closest?.('.row-menu') && setRowMenu(null)
    const esc = (e: KeyboardEvent) => e.key === 'Escape' && setRowMenu(null)
    addEventListener('pointerdown', off, true)
    addEventListener('keydown', esc)
    return () => {
      removeEventListener('pointerdown', off, true)
      removeEventListener('keydown', esc)
    }
  }, [rowMenu])
  useEffect(() => {
    if (!copied) return
    const t = window.setTimeout(() => setCopied(''), 2500)
    return () => clearTimeout(t)
  }, [copied])
  const rename = async (f: Folder, name: string) => {
    setRenaming('')
    if (!name.trim() || name.trim() === baseName(f.path)) return
    try {
      const { path } = await api.renameFolder(f.path, name)
      followMoves([{ from: f.path, to: path }])
      if (f.path === current) location.replace(folderHash(path))
    } catch (e) {
      const leftovers = e instanceof HTTPError && Array.isArray(e.body.leftovers) ? (e.body.leftovers as LeftoverRef[]) : undefined
      setRenameError({ path: f.path, name, msg: e instanceof Error ? e.message : String(e), leftovers })
    }
    await refreshLists()
  }
  const stopAndRetry = async (f: Folder, p: LeftoverRef, name: string) => {
    try {
      await postJSON(`/api/sessions/${p.session}/leftovers/${p.pid}/stop`, {})
    } catch (e) {
      setRenameError({ path: f.path, name, msg: e instanceof Error ? e.message : String(e) })
      return
    }
    setRenameError(null)
    await rename(f, name)
  }
  const row = (f: Folder, after?: () => void) => (
    <Fragment key={f.path}>
    <div
      className={cn(
        'folder-row',
        'rounded-md text-sm hover:bg-sidebar-accent hover:text-sidebar-accent-foreground',
        f.path === current && 'on bg-sidebar-accent font-medium text-sidebar-accent-foreground',
        drag?.path === f.path && 'dragged',
        drag?.line?.path === f.path && (drag.line.after ? 'drop-after' : 'drop-before'),
      )}
      data-folder={f.path}
      onPointerDown={(e) => dragRow(e, f)}
      role="button"
      tabIndex={0}
      aria-current={f.path === current || undefined}
      onKeyDown={(e) => {
        if (e.target !== e.currentTarget) return
        if (e.key === 'F2') return startRename(f)
        activate(() => (after?.(), go(f)))(e)
      }}
      onClick={() => {
        if (renaming === f.path || dragged.current) return
        after?.()
        go(f)
      }}
      onDoubleClick={() => startRename(f)}
      onContextMenu={(e) => {
        e.preventDefault()
        clearTimeout(press.current)
        setRowMenu({ f, at: e.currentTarget.getBoundingClientRect() })
      }}
      onTouchStart={(e) => {
        const el = e.currentTarget
        press.current = window.setTimeout(() => renaming !== f.path && setRowMenu({ f, at: el.getBoundingClientRect() }), 500)
      }}
      onTouchEnd={() => clearTimeout(press.current)}
      onTouchMove={() => clearTimeout(press.current)}
      aria-keyshortcuts="F2"
    >
      {lead}
      {renaming === f.path ? (
        <input
          className="tab-rename grow"
          autoFocus
          defaultValue={baseName(f.path)}
          aria-label="New folder name"
          onFocus={(e) => e.currentTarget.select()}
          onClick={(e) => e.stopPropagation()}
          onKeyDown={(e) => {
            if (e.key === 'Enter') rename(f, e.currentTarget.value)
            if (e.key === 'Escape') setRenaming('')
          }}
          onBlur={() => setRenaming('')}
        />
      ) : (
        <span className="ellipsis grow">{baseName(f.path)}</span>
      )}
      {/* Under the pointer on a laptop; always there, quietly, on a touch
          screen, which has no hover to bring it out. */}
      <span className="row-end">
        {mark(f)}
        <button
          className="folder-x"
          aria-label={'Close project ' + baseName(f.path)}
          title="Close"
          onClick={(e) => {
            e.stopPropagation()
            after?.()
            close(f)
          }}
        >
          <CloseIcon sm />
        </button>
      </span>
    </div>
    {renameError?.path === f.path && (
      <div className="folder-error small" role="alert">
        <div className="row">
          <ErrorMark />
          <span className="grow">
            <span className="folder-error-title">Could not rename the folder.</span> {renameError.msg}
          </span>
          <button className="folder-x" aria-label="Dismiss" onClick={() => setRenameError(null)}>
            <CloseIcon sm />
          </button>
        </div>
        {renameError.leftovers?.map((p) => (
          <div key={p.session + p.pid} className="row leftover">
            <span className="ellipsis grow">
              {p.name}
              {p.title ? <span className="faint"> · {p.title}</span> : null}
            </span>
            <Button variant="outline" size="xs" onClick={() => stopAndRetry(f, p, renameError.name)}>
              Stop
            </Button>
          </div>
        ))}
      </div>
    )}
    </Fragment>
  )
  const menu = rowMenu && (
    <div
      className={cn('tab-menu row-menu', menuSurface, 'fixed z-30 flex min-w-48 flex-col slide-in-from-top-2')}
      role="menu"
      aria-label={baseName(rowMenu.f.path)}
      ref={keepInView}
      style={{ left: Math.max(8, Math.min(rowMenu.at.left, innerWidth - 268)), top: rowMenu.at.bottom + 4, width: Math.min(260, innerWidth - 16) }}
    >
      <div className={cn('menu-title', menuLabel)}>{rowMenu.f.path}</div>
      <button className={menuItem} role="menuitem" onClick={() => startRename(rowMenu.f)}>
        <PencilIcon />
        <span className="grow">Rename</span>
        <kbd className={menuShortcut}>F2</kbd>
      </button>
      <button
        className={menuItem}
        role="menuitem"
        onClick={() => {
          const path = rowMenu.f.path
          setRowMenu(null)
          copyText(path).then((ok) => setCopied(ok ? 'Copied the path' : 'Copy failed'))
        }}
      >
        <CopyIcon />
        Copy path
      </button>
      <div role="separator" className={menuSeparator} />
      <button className={menuItem} role="menuitem" onClick={() => (setRowMenu(null), close(rowMenu.f))}>
        <CloseIcon />
        Close project
      </button>
    </div>
  )
  const sheet = (
    <>
      {picking && <OpenFolder onClose={() => setPicking(false)} />}
      {menu}
      {copied && (
        <div className={toastClass} role="status">
          {copied}
        </div>
      )}
    </>
  )
  return { open, state, row, sheet, pick: () => setPicking(true) }
}

// FolderList is the sidebar's "Projects" section: a header (hide first,
// where the show button sits once hidden, so the toggle does not move;
// the label folds the list; + opens another project) over the rows. Other
// devices and the theme are labelled rows at the sidebar's foot
// (DrawerFoot), on a laptop as on a phone, not bare icons here.
export function FolderList({ current }: { current: string }) {
  const { open, state, row, sheet, pick } = useFolders(current)
  const [folded, setFolded] = useState(() => localStorage.getItem(foldedKey) === '1')
  const [all, setAll] = useState(false)
  // The projects opened, latest first, kept across reloads.
  const [visits, setVisits] = useState<string[]>(() => {
    try {
      return JSON.parse(localStorage.getItem(visitsKey) ?? '[]')
    } catch {
      return []
    }
  })
  useEffect(() => {
    if (!current) return
    setVisits((v) => {
      if (v[0] === current) return v
      const next = [current, ...v.filter((p) => p !== current)].slice(0, 50)
      localStorage.setItem(visitsKey, JSON.stringify(next))
      return next
    })
  }, [current])
  const fold = () => {
    setFolded(!folded)
    localStorage.setItem(foldedKey, folded ? '0' : '1')
  }
  const [maxRows, setMaxRows] = useState(() => clampRows(Number(localStorage.getItem(rowsKey))))
  const keepRows = (n: number) => {
    setMaxRows(n)
    localStorage.setItem(rowsKey, String(n))
  }
  // A row's height, and the most rows worth asking for: no more than there
  // are projects (past that a drag moves nothing and must be undone in
  // vain), nor than fit in the list's height with the "N more" row (past
  // that the list scrolls and takes the bar out of sight).
  const measure = (bar: HTMLElement) => {
    const list = bar.parentElement
    const one = list?.querySelector<HTMLElement>(':scope > .folder-row')
    const step = one ? one.offsetHeight + parseFloat(getComputedStyle(one).marginTop) : 30
    let top = Math.min(12, Math.max(3, open.length - 1)) // all show from length - 1
    if (list) {
      const mh = getComputedStyle(list).maxHeight
      const room = mh.endsWith('%') ? (parseFloat(mh) / 100) * (list.parentElement?.clientHeight ?? 0) : parseFloat(mh)
      const rows = list.querySelectorAll(':scope > .folder-row').length
      if (room > 0) top = Math.min(top, rows - 1 + Math.floor((room - list.scrollHeight) / step))
    }
    return { step, top: Math.max(2, top) }
  }
  // The bar under the rows: dragged, a row's height adds or takes a row.
  const dragRows = (e: PointerEvent<HTMLDivElement>) => {
    e.preventDefault() // or the drag selects text on its way
    const el = e.currentTarget
    const { step, top } = measure(el)
    const y0 = e.clientY
    const from = Math.min(maxRows, top)
    let n = from
    el.setPointerCapture(e.pointerId)
    el.onpointermove = (m) => {
      n = Math.min(top, clampRows(from + (m.clientY - y0) / step))
      setMaxRows(n)
    }
    el.onpointerup = el.onpointercancel = () => {
      el.onpointermove = el.onpointerup = el.onpointercancel = null
      keepRows(n)
    }
  }

  // Folded, the list shows exactly maxRows projects: the one open and the
  // ones opened most lately (then by latest activity), so picking a row
  // in sight never swaps another out, and the count does not change with
  // the selection or with which projects are working (a project working
  // out of sight pulses on the "N more" row). The rows themselves stay in
  // the list's order (by name until a row is dragged). A "1 more" row
  // would take the space of the folder it hides, so fold only when at
  // least two would be hidden.
  let shown = open
  if (!all && open.length > maxRows + 1) {
    const seen = (f: Folder) => (f.path === current ? -1 : visits.indexOf(f.path) < 0 ? visits.length : visits.indexOf(f.path))
    const keep = [...open]
      .sort((a, b) => seen(a) - seen(b) || (b.updated ?? '').localeCompare(a.updated ?? ''))
      .slice(0, maxRows)
    shown = open.filter((f) => keep.includes(f))
  }
  const hidden = open.filter((f) => !shown.includes(f))

  return (
    <div className={cn('folder-list', all && 'all', folded && 'folded')}>
      {/* A section header after VS Code's: the disclosure flush left, the
          title, and its action on the right, shown under the pointer. */}
      <div className="side-head">
        <button className="fold" onClick={fold} aria-expanded={!folded}>
          <Icon name="chevron-right" sm className={'fold-caret' + (folded ? '' : ' open')} />
          <span className="explorer-title">Projects</span>
        </button>
        <StreamDot />
        <span className="grow" />
        <span className="side-actions">
          <Button variant="ghost" size="icon-xs" className="text-muted-foreground hover:text-foreground" onClick={pick} aria-label="Open project" title="Open project">
            <PlusIcon />
          </Button>
        </span>
      </div>
      {!folded && (
        <>
          {shown.map((f) => row(f))}
          {hidden.length > 0 && (
            <div className={cn('folder-row more text-muted-foreground', 'rounded-md text-sm hover:bg-sidebar-accent hover:text-sidebar-accent-foreground')} role="button" tabIndex={0} onKeyDown={activate(() => setAll(true))} onClick={() => setAll(true)}>
              <span className="lead" />
              <span className="grow">{hidden.length} more…</span>
              <span className="row-end">{hidden.some((f) => state(f)) && <ActivityDot st={others(hidden, '', state)} />}</span>
            </div>
          )}
          {all && open.length > maxRows + 1 && (
            <div className={cn('folder-row more text-muted-foreground', 'rounded-md text-sm hover:bg-sidebar-accent hover:text-sidebar-accent-foreground')} role="button" tabIndex={0} onKeyDown={activate(() => setAll(false))} onClick={() => setAll(false)}>
              <span className="lead" />
              Fewer
            </div>
          )}
        </>
      )}
      <VersionLine />
      {/* On the line over Files: the gap above it is the handle. */}
      {!folded && !all && (
        <div
          className="rows-splitter"
          role="separator"
          aria-orientation="horizontal"
          aria-label="Projects shown"
          aria-valuenow={maxRows}
          aria-valuemin={2}
          aria-valuemax={12}
          tabIndex={0}
          title="Drag to show more or fewer projects"
          onPointerDown={dragRows}
          onKeyDown={(e) => {
            const d = e.key === 'ArrowDown' ? 1 : e.key === 'ArrowUp' ? -1 : 0
            if (!d) return
            e.preventDefault()
            const { top } = measure(e.currentTarget)
            keepRows(Math.min(top, clampRows(Math.min(maxRows, top) + d)))
          }}
        />
      )}
      {sheet}
    </div>
  )
}

// Brand is the sidebar's top line: Dakort's mark and name, quiet, as
// Linear, Cursor and Zed head theirs. On the tab bar's line. In the
// narrow layout's sheet it carries the hide button at its right: the
// sheet covers the tab bar's, and with a mouse nobody guesses that the
// dimmed page closes it (a laptop window under 900 px wide).
export function Brand({ onHide }: { onHide?: () => void }) {
  return (
    <div className="brand">
      <Mark />
      <span className="brand-name" aria-hidden="true">
        Dakort
      </span>
      {onHide && (
        <Button variant="ghost" size="icon-sm" className="brand-hide text-muted-foreground hover:text-foreground" onClick={onHide} aria-label="Hide the sidebar" title="Hide">
          <SidebarIcon />
        </Button>
      )}
    </div>
  )
}

// DrawerFoot is the phone drawer's foot: the terminal (the header's room
// goes to the tab's title there) and the settings menu. On a laptop the
// sidebar has no foot, so the file tree keeps the whole height, and the
// settings are a gear at the tab bar's end (Cursor's, VS Code's Manage).
export function DrawerFoot({ onDevices, onTerminal, onTrash }: { onDevices: () => void; onTerminal: () => void; onTrash: () => void }) {
  const row = cn('foot-row', 'rounded-md text-sm hover:bg-sidebar-accent hover:text-sidebar-accent-foreground')
  return (
    <div className="drawer-foot">
      <button className={row} onClick={onTerminal}>
        <span className="lead">
          <TerminalIcon />
        </span>
        <span className="grow">Terminal</span>
      </button>
      <button className={row} onClick={onTrash}>
        <span className="lead">
          <TrashIcon />
        </span>
        <span className="grow">Trash</span>
      </button>
      <SettingsMenu onDevices={onDevices} side="top">
        <button className={row}>
          <span className="lead">
            <SettingsIcon />
          </span>
          <span className="grow">Settings</span>
        </button>
      </SettingsMenu>
    </div>
  )
}

// UpdateRow runs a CLI's own update on the computer now (`claude update`,
// `codex update`), the same run the service makes once a day (the CLIs
// update themselves only when started in a terminal), and says what came
// of it under its name: the version, or the step to take when it could
// not.
function UpdateRow({ name }: { name: CLI['name'] }) {
  const cfg = useConfig()
  const [going, setGoing] = useState(false)
  const [mine, setMine] = useState<CLIUpdate | null>(null)
  if (!cfg.clis?.some((c) => c.name === name && c.found)) return null
  const upd = mine ?? cfg.cliUpdates?.[name]
  const says = going ? 'Updating…' : upd ? cliSays(upd) : ''
  const run = async () => {
    if (going) return
    setGoing(true)
    try {
      setMine(await postJSON<CLIUpdate>(`/api/cli/${name}/update`, {}))
    } catch (err) {
      setMine({ at: new Date().toISOString(), state: 'failed', said: err instanceof Error ? err.message : String(err), command: `${name} update` })
    } finally {
      setGoing(false)
      refreshConfig(Date.now(), true) // the foot's line, and a new version's models
    }
  }
  return (
    <li className={`item update-cli update-${name}`} role="button" tabIndex={0} aria-busy={going} onClick={run} onKeyDown={activate(run)}>
      <UpdateIcon />
      <div className="item-main">
        <div className="item-title">Update {cliLabel(name)}</div>
        {says && <div className={!going && upd?.state === 'failed' ? 'small error' : 'faint small ellipsis'}>{says}</div>}
      </div>
    </li>
  )
}

// SettingsMenu opens Settings from what it wraps (the sidebar's foot, the
// activity bar): a sheet as Open project and Trash are, with the theme,
// Fold the work, Other devices and the CLIs' updates, and under them the
// versions, quiet (Dakort's, and each CLI's from its last update, its tip
// what that update said: an install that cannot update itself stays
// behind otherwise, unseen).
export function SettingsMenu({ onDevices, children }: { onDevices: () => void; children: ReactNode; side?: 'top' | 'bottom' | 'right' }) {
  const [open, setOpen] = useState(false)
  const [dark, setDarkState] = useState(isDark)
  const foldWork = useFoldWork()
  const build = useStore((s) => s.build)
  const upd = useConfig().cliUpdates
  const close = () => setOpen(false)
  const flipDark = () => (setDark(!dark), setDarkState(!dark))
  const flipFold = () => setFoldWork(!foldWork)
  const doneSound = useDoneSound()
  const flipSound = () => setDoneSound(!doneSound)
  const sound = usePickedSound()
  const volume = useSoundVolume()
  const devices = () => (close(), onDevices())
  return (
    <>
      <Slot.Root aria-haspopup="dialog" aria-expanded={open} onClick={() => setOpen(true)}>
        {children}
      </Slot.Root>
      {open &&
        createPortal(
          <div className={sheetBack()} onClick={close}>
            <div className={sheetPanel({ className: 'settings-sheet min-[900px]:max-w-md' })} role="dialog" aria-label="Settings" ref={scrolledEdge} onClick={(e) => e.stopPropagation()}>
              <header className="bar">
                <b>Settings</b>
                <span className="grow" />
                <Button variant="ghost" size="icon-sm" className="text-muted-foreground hover:text-foreground" onClick={close} aria-label="Close">
                  <CloseIcon />
                </Button>
              </header>
              <ul className="list scroll">
                <li className="item" role="switch" aria-checked={dark} tabIndex={0} onClick={flipDark} onKeyDown={activate(flipDark)}>
                  <MoonIcon />
                  <div className="item-main">Dark mode</div>
                  <SwitchLook on={dark} />
                </li>
                <li className="item" role="switch" aria-checked={foldWork} tabIndex={0} onClick={flipFold} onKeyDown={activate(flipFold)}>
                  <FoldWorkIcon />
                  <div className="item-main">
                    <div className="item-title">Fold the work</div>
                    <div className="faint small">A reply's steps fold into one line over its answer</div>
                  </div>
                  <SwitchLook on={foldWork} />
                </li>
                <li className="item" role="switch" aria-checked={doneSound} tabIndex={0} onClick={flipSound} onKeyDown={activate(flipSound)}>
                  <SoundIcon />
                  <div className="item-main">
                    <div className="item-title">Sound when done</div>
                    <div className="faint small">A soft chime when a session finishes a reply</div>
                  </div>
                  <SwitchLook on={doneSound} />
                </li>
                {/* Which sound and how loud, under the switch while it is
                    on; each is heard as it is picked or let go. */}
                {doneSound && (
                  <li className="item static sound-pick">
                    <span className="sound-pick-gap" aria-hidden />
                    <DropdownMenu modal={false}>
                      <DropdownMenuTrigger asChild>
                        <Button variant="outline" size="sm" className="h-7 min-w-32 justify-between gap-1 px-2.5 font-normal" aria-label={'Sound: ' + sounds[sound].label}>
                          {sounds[sound].label}
                          <ChevronDownIcon sm />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="start" className="min-w-36">
                        <DropdownMenuRadioGroup value={sound} onValueChange={(v) => pickSound(v as SoundName)}>
                          {(Object.keys(sounds) as SoundName[]).map((n) => (
                            <DropdownMenuRadioItem key={n} value={n}>
                              {sounds[n].label}
                            </DropdownMenuRadioItem>
                          ))}
                        </DropdownMenuRadioGroup>
                      </DropdownMenuContent>
                    </DropdownMenu>
                    <input
                      type="range"
                      className="sound-volume grow"
                      min={0.1}
                      max={1}
                      step={0.05}
                      value={volume}
                      aria-label="Volume"
                      onChange={(e) => setSoundVolume(Number(e.currentTarget.value))}
                      onPointerUp={() => chime()}
                      onKeyUp={(e) => e.key.startsWith('Arrow') && chime()}
                    />
                  </li>
                )}
                <li className="item" role="button" tabIndex={0} onClick={devices} onKeyDown={activate(devices)}>
                  <DevicesIcon />
                  <div className="item-main">Other devices</div>
                  <Icon name="chevron-right" sm className="faint" />
                </li>
                <UpdateRow name="claude" />
                <UpdateRow name="codex" />
              </ul>
              {build && (
                <div className="sheet-foot">
                  <span className="sheet-version faint small">
                    <a href={releasesURL} target="_blank" rel="noopener noreferrer">
                      Dakort {build}
                    </a>
                    {(['claude', 'codex'] as const).map((name) => {
                      const u = upd?.[name]
                      if (!u) return null
                      const failed = u.state === 'failed'
                      const checked = `(checked ${ago(u.at) === 'now' ? 'just now' : ago(u.at) + ' ago'})`
                      return (
                        <span key={name} className={cn('cli-version', failed && 'failed')} title={[u.state === 'updated' && u.was ? `Updated from ${u.was} to ${u.version}` : u.said, checked, u.state === 'managed' ? cliSays(u) : ''].filter(Boolean).join(' ')}>
                          {' · '}
                          {failed ? `${cliLabel(name)} ${cliSays(u).replace(/^D/, 'd')}` : `${cliLabel(name)} ${u.version ?? ''}`.trim()}
                        </span>
                      )
                    })}
                  </span>
                </div>
              )}
            </div>
          </div>,
          document.body,
        )}
    </>
  )
}

// tipPath is a path as a tip shows it: a line may break after a slash
// and never at a hyphen (a hyphen at a line's end reads as the
// typesetter's, and is dropped when the path is retyped).
export const tipPath = (p: string) => p.replace(/-/g, '\u2011').replace(/([\\/])/g, '$1\u200b')

// A failed last turn: an error, or a result that says it did not finish.
export function failed(e?: { result?: { ok: boolean }; error?: string }): boolean {
  return !!e && (!!e.error || e.result?.ok === false)
}

// VersionLine, under the folder list, shows only for a server that
// leaves updates to the person (dakort setup -auto-update=false), once
// it has heard of a newer release (a release event, or the snapshot):
// the tag and the line to run on the computer. A server that updates
// itself says nothing here; the version is in the Open project sheet and
// on the PROJECTS header's tooltip. Under the list, so every device sees
// it and it never covers the work.
function VersionLine() {
  const latest = useStore((s) => s.latest)
  const auto = useConfig().autoUpdate
  if (!latest || auto) return null
  return (
    <div className="notice info release">
      Dakort{' '}
      <a href={releasesURL} target="_blank" rel="noopener noreferrer">
        {latest}
      </a>{' '}
      is out. On the computer: <code>dakort update</code>
    </div>
  )
}

// What the other open folders are doing: 'run' when a turn runs in one
// (it wins: it is what "is it still working?" asks), 'unread' when one
// has finished work not yet seen, 'tasks' when only background tasks run
// in one, else ''.
type Activity = '' | 'needs' | 'run' | 'fail' | 'unread' | 'tasks'
const titles: Record<Activity, string> = { '': '', needs: 'Needs you: a permission to answer', run: 'Working', fail: 'Failed, not seen', unread: 'Finished, not seen', tasks: tasksTitle }
function others(open: Folder[], current: string, state: (f: Folder) => string): Activity {
  const rest = open.filter((f) => f.path !== current).map(state)
  return rest.includes('needs') ? 'needs' : rest.includes('run') ? 'run' : rest.includes('fail') ? 'fail' : rest.includes('unread') ? 'unread' : rest.includes('tasks') ? 'tasks' : ''
}

// The dot for the other folders, where they are out of sight: pulsing while
// one works, a ring while only background tasks run, still once one has
// finished.
export function ActivityDot({ st }: { st: Activity }) {
  if (!st) return null
  return <span className={'dot ' + st} role="img" aria-label={titles[st] + ' (another project)'} />
}

// With the explorer hidden, a dot on its button says the same.
export function useOtherActivity(current: string): Activity {
  const { open, state } = useFolders(current)
  return others(open, current, state)
}
