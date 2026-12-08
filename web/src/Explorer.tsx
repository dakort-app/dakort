import { useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { getJSON, HTTPError, postJSON } from './api'
import { copyText } from './clip'
import { fileURL, useLocal } from './FileView'
import { CopyIcon, FileIcon, FolderIcon, Icon, PencilIcon, SplitIcon, TrashIcon } from './icons'
import { keepInView } from './PopMenu'
import { filesChanged, useStore } from './store'
import { ChevronIcon } from './viewicons'
import { markOf, markTitle, useGit } from './git'
import { Button } from '@/components/ui/button'
import { menuItem, menuItemDestructive, menuSeparator, menuShortcut, menuSurface } from '@/lib/menu'
import { toastClass } from '@/lib/toast'
import { cn } from '@/lib/utils'

// The folder's files, one level fetched per expand, like VS Code's
// explorer. Expanded folders are listed again after every turn, since
// Claude may have added or removed files, and after an upload from here. Folders come first either way;
// by date, each group is newest first (a folder's time changes when a file
// is added or removed in it, not when one inside is edited). A right-click
// (a long press on a phone, the menu key) opens an IDE's menu at the
// pointer: open, new file or folder, reveal in Finder, copy the path,
// rename in place, delete with Undo (below).

type Entry = { name: string; dir?: boolean; size: number; mtime?: string }

// What the tree showed, by project. On a phone the drawer closes when a
// file opens and the explorer goes with it, so coming back started at the
// top with every folder shut.
const kept = new Map<string, { open: Set<string>; lists: Record<string, Entry[]>; scroll: number }>()

const time = (e: Entry) => Date.parse(e.mtime ?? '') || 0
const newestFirst = (l: Entry[]) => [...l].sort((a, b) => +!!b.dir - +!!a.dir || time(b) - time(a))

type Props = {
  root: string
  onOpen: (path: string) => void
  onOpenBeside?: (path: string) => void
  // A file or folder renamed here: its open tabs follow it (Workspace).
  onMoved?: (from: string, to: string) => void
  active?: string
  byName?: boolean
  collapse?: number
}

const mac = /Mac|iPhone|iPad/.test(navigator.platform)
const revealLabel = mac ? 'Reveal in Finder' : /Win/.test(navigator.platform) ? 'Reveal in File Explorer' : 'Open containing folder'
const parentOf = (p: string) => (p.includes('/') ? p.slice(0, p.lastIndexOf('/')) : '')
const join = (dir: string, name: string) => (dir ? dir + '/' + name : name)

type Menu = { p: string; dir: boolean; x: number; y: number; key?: boolean }
type Edit = { kind: 'rename'; p: string; dir: boolean } | { kind: 'new'; parent: string; dir: boolean }

export function Explorer({ root, onOpen, onOpenBeside, onMoved, active, byName, collapse = 0 }: Props) {
  const [open, setOpen] = useState<Set<string>>(() => kept.get(root)?.open ?? new Set(['']))
  // Collapse all (the header's action): only the top level stays open.
  const collapsed = useRef(collapse)
  useEffect(() => {
    if (collapse === collapsed.current) return
    collapsed.current = collapse
    setOpen(new Set(['']))
  }, [collapse])
  const [lists, setLists] = useState<Record<string, Entry[]>>(() => kept.get(root)?.lists ?? {})
  const box = useRef<HTMLDivElement>(null)
  const scroll = useRef(kept.get(root)?.scroll ?? 0)
  useEffect(() => {
    kept.set(root, { open, lists, scroll: scroll.current })
  }, [root, open, lists])
  useLayoutEffect(() => {
    if (box.current) box.current.scrollTop = scroll.current
  }, [])
  const [err, setErr] = useState<{ dir: string; why: string } | null>(null)
  const ended = useStore((s) => s.live.ended)
  const changed = useStore((s) => s.files)

  const load = async (dir: string) => {
    try {
      const l = await getJSON<Entry[]>(fileURL('list', root, dir))
      setLists((cur) => ({ ...cur, [dir]: l }))
      setErr(null)
    } catch (e) {
      if (dir && e instanceof HTTPError && e.status === 404) {
        // An expanded folder was moved or deleted since (by Claude, say):
        // forget it and what was open under it; the parent's list no
        // longer shows it.
        const gone = (p: string) => p === dir || p.startsWith(dir + '/')
        setOpen((cur) => new Set([...cur].filter((p) => !gone(p))))
        setLists((cur) => Object.fromEntries(Object.entries(cur).filter(([p]) => !gone(p))))
        return
      }
      setErr({ dir, why: String(e instanceof Error ? e.message : e) })
    }
  }

  useEffect(() => {
    open.forEach((d) => load(d))
  }, [root, ended, changed])

  const toggle = (dir: string) => {
    const next = new Set(open)
    if (next.has(dir)) next.delete(dir)
    else {
      next.add(dir)
      if (!lists[dir]) load(dir)
    }
    setOpen(next)
  }

  // Deleting (from the menu, or Delete on a row): the file or folder goes
  // to the server's trash (filetrash.go) at once, and Undo stays offered
  // for a while, so there is no question first.
  const [undo, setUndo] = useState<{ trash: string; path: string } | null>(null)
  const [delErr, setDelErr] = useState('')
  const errPath = useRef('')
  // The focus lands on a row (the one named, once the list has it), or
  // on the first row: never on the page, after the toast it was in goes.
  const focusRow = (p: string, tries = 10) =>
    requestAnimationFrame(() => {
      const row = document.querySelector<HTMLElement>(`.tree-row[data-path="${CSS.escape(p)}"]`)
      if (row) return row.focus({ preventScroll: true })
      if (tries > 0) return void setTimeout(() => focusRow(p, tries - 1), 60)
      document.querySelector<HTMLElement>('.tree-row')?.focus({ preventScroll: true })
    })
  const dismissErr = () => {
    setDelErr('')
    focusRow(errPath.current, 0)
  }
  const press = useRef(0)
  const pressed = useRef(false) // a long press opened the menu; the tap that ends it opens nothing
  // Undo goes after 10 s, but not while it has the focus (it was moved
  // there from Delete): then it waits until the focus leaves.
  useEffect(() => {
    if (!undo) return
    let t = 0
    const tick = () => {
      if (document.activeElement?.closest('.explorer .toast')) t = window.setTimeout(tick, 1000)
      else setUndo(null)
    }
    t = window.setTimeout(tick, 10_000)
    return () => clearTimeout(t)
  }, [undo])
  const remove = async (path: string) => {
    setDelErr('')
    try {
      const r = await postJSON<{ trash: string }>(fileURL('delete', root, path), {})
      setUndo({ trash: r.trash, path })
      filesChanged()
    } catch (e) {
      errPath.current = path
      setDelErr(`Could not delete ${path}: ` + (e instanceof Error ? e.message : e))
    }
  }
  const restore = async () => {
    if (!undo) return
    setUndo(null)
    try {
      await postJSON('/api/files/restore', { trash: undo.trash })
      filesChanged()
      focusRow(undo.path) // back in the list, where Undo was
    } catch (e) {
      errPath.current = undo.path
      setDelErr(`Could not put ${undo.path} back: ` + (e instanceof Error ? e.message : e))
    }
  }

  // The menu, at the pointer (or under the row, from the keyboard or a
  // long press). It closes on a press outside, Escape, or a scroll.
  const [menu, setMenu] = useState<Menu | null>(null)
  const menuBox = useRef<HTMLDivElement>(null)
  const local = useLocal()
  const [copied, setCopied] = useState('')
  useEffect(() => {
    if (!copied) return
    const t = window.setTimeout(() => setCopied(''), 1500)
    return () => clearTimeout(t)
  }, [copied])
  const openMenu = (p: string, dir: boolean, x: number, y: number, key = false) => {
    clearTimeout(press.current)
    setMenu({ p, dir, x, y, key })
  }
  const menuAt = (p: string, dir: boolean, el: Element, key = false) => {
    const r = el.getBoundingClientRect()
    openMenu(p, dir, r.left + 24, r.bottom + 2, key)
  }
  const closeMenu = (back = false) => {
    const p = menu?.p
    setMenu(null)
    if (back && p) focusRow(p, 0)
  }
  useEffect(() => {
    if (!menu) return
    if (menu.key) menuBox.current?.querySelector<HTMLElement>('[role="menuitem"]')?.focus()
    const off = (e: Event) => !menuBox.current?.contains(e.target as Node) && setMenu(null)
    const esc = (e: globalThis.KeyboardEvent) => e.key === 'Escape' && closeMenu(true)
    const gone = () => setMenu(null)
    addEventListener('pointerdown', off, true)
    addEventListener('keydown', esc)
    addEventListener('resize', gone)
    box.current?.addEventListener('scroll', gone)
    const b = box.current
    return () => {
      removeEventListener('pointerdown', off, true)
      removeEventListener('keydown', esc)
      removeEventListener('resize', gone)
      b?.removeEventListener('scroll', gone)
    }
  }, [menu])
  const menuKeys = (e: KeyboardEvent) => {
    const items = Array.from(menuBox.current?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [])
    const i = items.indexOf(document.activeElement as HTMLElement)
    const go = (n: number) => (e.preventDefault(), items[(n + items.length) % items.length]?.focus())
    if (e.key === 'ArrowDown') go(i + 1)
    else if (e.key === 'ArrowUp') go(i < 0 ? -1 : i - 1)
    else if (e.key === 'Home') go(0)
    else if (e.key === 'End') go(-1)
    else if (e.key === 'Tab') closeMenu(true)
  }
  const sep = root.includes('\\') && !root.includes('/') ? '\\' : '/'
  const absPath = (p: string) => (p ? root.replace(/[\\/]+$/, '') + sep + p.split('/').join(sep) : root)
  const copy = (text: string) => copyText(text).then((ok) => setCopied(ok ? 'Copied the path' : 'Copy failed'))
  const revealIt = async (p: string) => {
    try {
      await postJSON(fileURL('reveal', root, p), {})
    } catch (e) {
      errPath.current = p
      setDelErr(`Could not reveal ${p || 'the folder'}: ` + (e instanceof Error ? e.message : e))
    }
  }

  // Rename and new file or folder: a field in the tree, as VS Code does.
  // Enter (or leaving the field) keeps the name, Escape drops it.
  const [edit, setEdit] = useState<Edit | null>(null)
  const startNew = (parent: string, dir: boolean) => {
    if (parent && !open.has(parent)) toggle(parent)
    setEdit({ kind: 'new', parent, dir })
  }
  const failed = (what: string, p: string, e: unknown) => {
    errPath.current = p
    setDelErr(`Could not ${what}: ` + (e instanceof Error ? e.message : e))
  }
  const commit = async (name: string) => {
    const ed = edit
    setEdit(null)
    name = name.trim().replace(/^\/+|\/+$/g, '')
    if (!ed || !name) return ed?.kind === 'rename' && focusRow(ed.p, 0)
    if (ed.kind === 'rename') {
      const to = join(parentOf(ed.p), name)
      if (to === ed.p) return focusRow(ed.p, 0)
      try {
        await postJSON(fileURL('rename', root, ed.p), { to })
        // Open folders under it are open under the new name.
        if (ed.dir) setOpen((cur) => new Set([...cur].map((d) => (d === ed.p || d.startsWith(ed.p + '/') ? to + d.slice(ed.p.length) : d))))
        await Promise.all([load(parentOf(ed.p)), load(parentOf(to))])
        filesChanged()
        onMoved?.(ed.p, to)
        focusRow(to)
      } catch (e) {
        failed(`rename ${ed.p}`, ed.p, e)
      }
      return
    }
    const path = join(ed.parent, name)
    try {
      await postJSON(fileURL('create', root, path), { dir: ed.dir })
      await load(ed.parent)
      filesChanged()
      if (!ed.dir) onOpen(path)
      focusRow(path)
    } catch (e) {
      failed(`make ${path}`, ed.parent, e)
    }
  }
  const field = (initial: string, dir: boolean) => (
    <input
      className="tree-input"
      defaultValue={initial}
      autoFocus
      aria-label={edit?.kind === 'new' ? (edit.dir ? 'New folder name' : 'New file name') : 'New name'}
      spellCheck={false}
      onFocus={(e) => {
        // The name without its extension is selected, as Finder does.
        const dot = dir ? -1 : initial.lastIndexOf('.')
        e.currentTarget.setSelectionRange(0, dot > 0 ? dot : initial.length)
      }}
      onClick={(e) => e.stopPropagation()}
      onKeyDown={(e) => {
        e.stopPropagation()
        if (e.key === 'Enter') commit(e.currentTarget.value)
        else if (e.key === 'Escape') {
          const ed = edit
          setEdit(null)
          if (ed) focusRow(ed.kind === 'rename' ? ed.p : ed.parent, 0)
        }
      }}
      onBlur={(e) => edit && commit(e.currentTarget.value)}
    />
  )
  const newRow = (dir: string, depth: number) =>
    edit?.kind === 'new' && edit.parent === dir ? (
      <div key={'new:' + dir} className="tree-row editing" style={{ ['--depth' as string]: depth }} role="none">
        <span className="tree-caret" />
        {edit.dir ? <FolderIcon /> : <FileIcon path="" size={16} />}
        {field('', edit.dir)}
      </div>
    ) : null

  // Changed files in git's colours, as VS Code shows them; a folder with
  // a change inside gets a dot.
  const git = useGit(root)
  const marks: Record<string, string> = {}
  const branchOf: Record<string, string> = Object.fromEntries((git?.repos ?? []).filter((r) => r.path && r.branch).map((r) => [r.path, r.branch!]))
  if (git?.repo && git.files.length)
    for (const [dir, l] of Object.entries(lists))
      for (const e of l) {
        const p = dir ? dir + '/' + e.name : e.name
        const m = markOf(git, p, !!e.dir)
        if (m) marks[p] = m
      }

  const rows = (dir: string, depth: number): ReactNode[] => [
    newRow(dir, depth),
    ...(byName ? (lists[dir] ?? []) : newestFirst(lists[dir] ?? [])).flatMap((e) => {
      const p = dir ? dir + '/' + e.name : e.name
      const renaming = edit?.kind === 'rename' && edit.p === p
      const row = (
        <div
          key={p}
          className={cn('tree-row', 'rounded-md text-sm hover:bg-sidebar-accent hover:text-sidebar-accent-foreground', p === active && 'current bg-sidebar-accent font-medium text-sidebar-accent-foreground', menu?.p === p && 'menu-on')}
          style={{ ['--depth' as string]: depth }}
          onClick={() => {
            if (pressed.current) return void (pressed.current = false)
            if (renaming) return
            if (e.dir) toggle(p)
            else onOpen(p)
          }}
          onContextMenu={(ev) => {
            ev.preventDefault()
            ev.stopPropagation()
            if (!renaming) openMenu(p, !!e.dir, ev.clientX, ev.clientY)
          }}
          onTouchStart={(ev) => {
            pressed.current = false
            const el = ev.currentTarget
            press.current = window.setTimeout(() => ((pressed.current = true), menuAt(p, !!e.dir, el)), 550)
          }}
          onTouchEnd={() => clearTimeout(press.current)}
          onTouchMove={() => clearTimeout(press.current)}
          onKeyDown={(ev) => {
            // The menu key or Shift+F10 opens the menu; F2 renames; Delete
            // (⌘⌫ on a Mac) deletes, with Undo.
            if (ev.key === 'ContextMenu' || (ev.key === 'F10' && ev.shiftKey)) {
              ev.preventDefault()
              return menuAt(p, !!e.dir, ev.currentTarget, true)
            }
            if (ev.key === 'F2') {
              ev.preventDefault()
              return setEdit({ kind: 'rename', p, dir: !!e.dir })
            }
            if (ev.key === 'Delete' || (mac && ev.metaKey && ev.key === 'Backspace')) {
              ev.preventDefault()
              return void remove(p)
            }
            if (ev.key !== 'Enter' && ev.key !== ' ') return
            ev.preventDefault()
            if (e.dir) toggle(p)
            else onOpen(p)
          }}
          data-path={p}
          role="treeitem"
          tabIndex={0}
          aria-level={depth + 1}
          aria-expanded={e.dir ? open.has(p) : undefined}
          aria-selected={p === active}
        >
          <span className={'tree-caret' + (e.dir && open.has(p) ? ' open' : '')}>{e.dir && <ChevronIcon sm />}</span>
          {e.dir ? <FolderIcon /> : <FileIcon path={e.name} size={16} />}
          {renaming ? (
            field(e.name, !!e.dir)
          ) : (
            <span className={'ellipsis' + (marks[p] ? ' git-' + marks[p] : '')}>
              {e.name}
              {e.dir && branchOf[p] && <span className="tree-branch"> {branchOf[p]}</span>}
            </span>
          )}
          {!renaming && marks[p] && (
            <span className={'git-mark git-' + marks[p] + (e.dir ? ' git-dir' : '')} role="img" aria-label={e.dir ? 'Changes inside' : markTitle[marks[p]]}>
              {e.dir ? '' : marks[p]}
            </span>
          )}
        </div>
      )
      if (!e.dir || !open.has(p)) return [row]
      // An open folder with nothing in it says so, rather than looking
      // like one that failed or is still loading.
      const empty = lists[p] && !lists[p].length && (
        <div key={p + '/'} className="tree-empty" style={{ ['--depth' as string]: depth + 1 }} role="none">
          <span className="tree-caret" />
          Empty
        </div>
      )
      return [row, ...rows(p, depth + 1), empty]
    }),
  ]

  const m = menu
  const item = (label: string, icon: ReactNode, act: () => void, keys?: string, danger?: boolean) => (
    <button
      type="button"
      className={cn(menuItem, danger && menuItemDestructive)}
      role="menuitem"
      tabIndex={-1}
      onClick={() => {
        setMenu(null)
        act()
      }}
    >
      {icon}
      <span className="grow">{label}</span>
      {keys && <kbd className={menuShortcut}>{keys}</kbd>}
    </button>
  )
  const line = (k: string) => <div key={k} role="separator" className={menuSeparator} />
  const menuView =
    m &&
    createPortal(
      <div
        ref={(el) => {
          menuBox.current = el
          keepInView(el)
        }}
        className={cn('tab-menu tree-menu', menuSurface, 'fixed z-30 flex min-w-56 flex-col')}
        role="menu"
        aria-label={m.p || 'Project folder'}
        style={{ left: Math.round(m.x), top: Math.round(m.y) }}
        onKeyDown={menuKeys}
        onContextMenu={(e) => e.preventDefault()}
      >
        {!m.dir && item('Open', <Icon name="file" />, () => onOpen(m.p))}
        {!m.dir && onOpenBeside && item('Open to the side', <SplitIcon />, () => onOpenBeside(m.p))}
        {m.dir && item('New file…', <Icon name="file-plus" />, () => startNew(m.p, false))}
        {m.dir && item('New folder…', <Icon name="folder-plus" />, () => startNew(m.p, true))}
        {line('a')}
        {local && item(revealLabel, <Icon name="folder-open" />, () => revealIt(m.p))}
        {item('Copy path', <CopyIcon />, () => copy(absPath(m.p)))}
        {m.p && item('Copy relative path', <CopyIcon />, () => copy(m.p))}
        {m.p && line('b')}
        {m.p && item('Rename…', <PencilIcon />, () => setEdit({ kind: 'rename', p: m.p, dir: m.dir }), 'F2')}
        {m.p && item('Delete', <TrashIcon />, () => remove(m.p), mac ? '⌘⌫' : 'Del', true)}
      </div>,
      document.body,
    )

  return (
    <div
      className="explorer"
      role="tree"
      aria-label="Files"
      ref={box}
      onContextMenu={(e) => {
        // Blank space below the rows: the project folder's own menu.
        if ((e.target as HTMLElement).closest('.tree-row, .tree-menu, input')) return
        e.preventDefault()
        openMenu('', true, e.clientX, e.clientY)
      }}
      onScroll={(e) => {
        scroll.current = e.currentTarget.scrollTop
        const k = kept.get(root)
        if (k) k.scroll = scroll.current
      }}
    >
      {err && (
        // The app's own sentence first, the server's reason under it.
        <div className="explorer-err" role="alert">
          <Icon name="circle-x" sm className="mark-x" />
          <span className="explorer-err-text">
            <b>Couldn't read {err.dir ? err.dir : 'the folder'}.</b>
            <span className="explorer-err-why">{err.why}</span>
          </span>
          <Button variant="outline" size="xs" onClick={() => open.forEach((d) => load(d))}>
            Retry
          </Button>
        </div>
      )}
      {rows('', 0)}
      {lists[''] && !lists[''].length && <div className="faint small pad">No files.</div>}
      {menuView}
      {undo && (
        <div className={toastClass} role="status">
          <span className="ellipsis">Deleted {undo.path}</span>
          {/* The focus moves here from the Delete just pressed. */}
          <Button variant="outline" size="xs" onClick={restore} autoFocus>
            Undo
          </Button>
        </div>
      )}
      {!undo && copied && (
        <div className={toastClass} role="status">
          <span className="ellipsis">{copied}</span>
        </div>
      )}
      {!undo && !copied && delErr && (
        <div className={toastClass} role="alert">
          <span className="toast-msg" title={delErr}>
            {delErr}
          </span>
          <button className="tab-x light" aria-label="Dismiss" onClick={dismissErr} autoFocus>
            <Icon name="x" sm />
          </button>
        </div>
      )}
    </div>
  )
}
