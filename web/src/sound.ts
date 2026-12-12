import { useSyncExternalStore } from 'react'

// A short chime when a session finishes a turn, so a reply that lands
// while you are in another app or another tab is heard, not only seen in
// the tab's icon. On by default, switched off in Settings, kept on this
// device (as prefs.ts).
//
// One chime per finish, however many Dakort tabs are open: each tab waits
// a moment by how near it is to you (the tab showing that session in
// front of you first, then a focused tab, a visible one, a hidden one),
// and the first to claim the finish (claim below) rings; the others stay
// quiet. The tab showing the session, focused and
// in front, claims it without a sound: you are already watching.

const key = 'dakort.doneSound'
const pickKey = 'dakort.doneSound.pick'
const volKey = 'dakort.doneSound.volume'
const markKey = 'dakort.doneSound.last'
const listeners = new Set<() => void>()
const changed = () => listeners.forEach((f) => f())

export const isDoneSound = () => localStorage.getItem(key) !== 'off'

export function setDoneSound(on: boolean) {
  localStorage.setItem(key, on ? 'on' : 'off')
  changed()
  if (on) chime() // switched on with a press, so the browser lets it play
}

// Which sound and how loud, picked in Settings, each heard as it is picked.
export const pickedSound = (): SoundName => {
  const v = localStorage.getItem(pickKey)
  return v && v in sounds ? (v as SoundName) : 'marimba'
}
export function pickSound(name: SoundName) {
  localStorage.setItem(pickKey, name)
  changed()
  chime()
}
export const soundVolume = () => {
  const v = Number(localStorage.getItem(volKey))
  return v > 0 && v <= 1 ? v : 0.6
}
export function setSoundVolume(v: number) {
  localStorage.setItem(volKey, String(v))
  changed()
}

const subscribe = (f: () => void) => {
  listeners.add(f)
  const storage = (e: StorageEvent) => e.key?.startsWith(key) && f()
  window.addEventListener('storage', storage)
  return () => {
    listeners.delete(f)
    window.removeEventListener('storage', storage)
  }
}

export const useDoneSound = () => useSyncExternalStore(subscribe, isDoneSound)
export const usePickedSound = () => useSyncExternalStore(subscribe, pickedSound)
export const useSoundVolume = () => useSyncExternalStore(subscribe, soundVolume)

// Chrome lets a page make a sound only after a press on it, so the audio
// is made (or woken) on the first press or key, and a tab never pressed
// since it loaded stays silent and leaves the chime to another.
let ctx: AudioContext | null = null
function wake() {
  try {
    ctx ??= new AudioContext()
    if (ctx.state === 'suspended') void ctx.resume()
  } catch {
    // no audio here
  }
}
addEventListener('pointerdown', wake, { capture: true, passive: true })
addEventListener('keydown', wake, { capture: true })
const canPlay = () => ctx?.state === 'running'

// The sounds, all made here with Web Audio (no files): struck notes built
// from a few partials, each fading at its own rate, and one plucked
// string. Picked by ear from a page of candidates (2026-12-11) after the
// first, two sine notes rising, sounded too like a chat app's.
type Partial = [ratio: number, level: number, decay: number]
function strike(c: AudioContext, out: AudioNode, t: number, hz: number, partials: Partial[]) {
  for (const [r, lvl, d] of partials) {
    const o = c.createOscillator()
    const g = c.createGain()
    o.frequency.value = hz * r
    g.gain.setValueAtTime(0.0001, t)
    g.gain.exponentialRampToValueAtTime(lvl, t + 0.004)
    g.gain.exponentialRampToValueAtTime(0.0001, t + d)
    o.connect(g).connect(out)
    o.start(t)
    o.stop(t + d + 0.05)
  }
}

// A string plucked (Karplus-Strong): a burst of noise through a delay
// tuned to the note, each pass softening it.
function pluck(c: AudioContext, out: AudioNode, t: number, hz: number) {
  const n = Math.round(c.sampleRate * 0.9)
  const buf = c.createBuffer(1, n, c.sampleRate)
  const d = buf.getChannelData(0)
  const p = Math.round(c.sampleRate / hz)
  for (let i = 0; i < p; i++) d[i] = Math.random() * 2 - 1
  for (let i = p; i < n; i++) d[i] = 0.497 * (d[i - p] + d[i - p + 1])
  const s = c.createBufferSource()
  const g = c.createGain()
  s.buffer = buf
  g.gain.value = 0.55
  s.connect(g).connect(out)
  s.start(t)
}

type Play = (c: AudioContext, out: AudioNode, t: number) => void
export const sounds = {
  marimba: {
    label: 'Marimba',
    play: ((c, o, t) => [783.99, 987.77, 1174.66].forEach((hz, i) => strike(c, o, t + i * 0.09, hz, [[1, 0.5, 0.35], [4, 0.12, 0.08], [10, 0.03, 0.03]]))) as Play,
  },
  bell: {
    label: 'Glass bell',
    play: ((c, o, t) => strike(c, o, t, 1046.5, [[1, 0.45, 1.4], [2.76, 0.18, 0.7], [5.4, 0.08, 0.35], [8.93, 0.03, 0.18]])) as Play,
  },
  kalimba: {
    label: 'Kalimba',
    play: ((c, o, t) => [1318.5, 987.77].forEach((hz, i) => strike(c, o, t + i * 0.14, hz, [[1, 0.5, 0.6], [5.4, 0.1, 0.06], [2, 0.06, 0.2]]))) as Play,
  },
  string: {
    label: 'Plucked string',
    play: ((c, o, t) => (pluck(c, o, t, 440), pluck(c, o, t + 0.07, 659.25))) as Play,
  },
  chord: {
    label: 'Soft chord',
    play: ((c, o, t) =>
      [523.25, 659.25, 783.99].forEach((hz) => {
        const x = c.createOscillator()
        const g = c.createGain()
        x.type = 'triangle'
        x.frequency.value = hz
        g.gain.setValueAtTime(0.0001, t)
        g.gain.exponentialRampToValueAtTime(0.16, t + 0.08)
        g.gain.exponentialRampToValueAtTime(0.0001, t + 0.9)
        x.connect(g).connect(o)
        x.start(t)
        x.stop(t + 1)
      })) as Play,
  },
}
export type SoundName = keyof typeof sounds

export function chime() {
  wake()
  const c = ctx
  if (!c) return
  const out = c.createGain()
  out.gain.value = soundVolume()
  out.connect(c.destination)
  sounds[pickedSound()].play(c, out, c.currentTime + 0.02)
}

// Whether a finish at `now` is still unclaimed, given the mark: one chime
// a second at most, so turns ending together ring once. The fallback for
// a page without Web Locks (plain http on a tailnet address): two tabs
// reading the mark at the same moment can both ring there.
export const unclaimed = (mark: string | null, now: number) => !mark || now - Number(mark) > 1000

// The claim itself: a browser-wide lock held for a second, taken by the
// first tab and skipped by the rest. A mark in localStorage alone let two
// tabs ring together (each read it before the other's write arrived).
function claim(then: () => void) {
  if (navigator.locks) {
    void navigator.locks.request('dakort.doneSound', { ifAvailable: true }, async (lock) => {
      if (!lock) return
      then()
      await new Promise((r) => setTimeout(r, 1000))
    })
    return
  }
  if (!unclaimed(localStorage.getItem(markKey), Date.now())) return
  localStorage.setItem(markKey, String(Date.now()))
  then()
}

// doneSound is called by every tab when a session's turn finishes.
// watching: this tab shows that session, focused and in front.
export function doneSound(watching: boolean) {
  if (!isDoneSound()) return
  const wait = watching ? 0 : document.hasFocus() ? 30 : document.visibilityState === 'visible' ? 80 : 150 + Math.random() * 50
  setTimeout(() => {
    if (!watching && !canPlay()) return
    claim(() => !watching && chime())
  }, wait)
}
