import { useEffect, useRef, useState, useSyncExternalStore } from 'react'
import { getJSON, HTTPError, postJSON } from './api'
import { CloseIcon, MicIcon } from './icons'
import { scrolledEdge } from './a11y'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { sheetBack, sheetPanel } from '@/lib/dialog'
import { cn } from '@/lib/utils'

// Dictation (dictate.go): the composer's mic records here, the server
// sends the recording to the person's speech-to-text service with their
// own key, and the text lands in the box. The browser gives a page the
// microphone only on a secure page (https, or this computer's own
// 127.0.0.1 or localhost), so on a phone over the tailnet's plain http
// the button does not show, and the keyboard's own mic stays as it was.

export type DictationState = { service: Service; url: string; model: string; keySet: boolean; local: boolean }
type Service = 'groq' | 'openai' | 'custom'

const services: Record<Service, { label: string; keyPage?: string; note: string }> = {
  groq: { label: 'Groq', keyPage: 'https://console.groq.com/keys', note: 'Fast and cheap, with a free tier.' },
  openai: { label: 'OpenAI', keyPage: 'https://platform.openai.com/api-keys', note: 'Needs prepaid credit on the account.' },
  custom: { label: 'Other', note: 'Any service that takes OpenAI’s transcription request, such as a Whisper server on this computer.' },
}

// One copy of the state for every composer, refreshed when the panel saves.
let state: DictationState | null = null
let asked = false
const subs = new Set<() => void>()
const tell = () => subs.forEach((f) => f())
const load = () =>
  getJSON<DictationState>('/api/dictation').then(
    (s) => ((state = s), tell()),
    () => {},
  )
function useDictation() {
  return useSyncExternalStore(
    (f) => {
      subs.add(f)
      if (!asked) ((asked = true), load())
      return () => subs.delete(f)
    },
    () => state,
  )
}

const canRecord = () => typeof window !== 'undefined' && window.isSecureContext && !!navigator.mediaDevices?.getUserMedia && typeof MediaRecorder !== 'undefined'
const ready = (s: DictationState | null) => !!s && (s.keySet || s.service === 'custom')

// The recording's type: webm (Chrome, Edge, Firefox) or mp4 (Safari).
const pickType = () => ['audio/webm;codecs=opus', 'audio/webm', 'audio/mp4', 'audio/ogg'].find((t) => MediaRecorder.isTypeSupported(t)) ?? ''

const maxSeconds = 5 * 60

// MicButton: click to start, click again to stop; the text comes back in
// a second or two and goes to onText. A clip under half a second is
// dropped: Whisper makes up words from silence.
export function MicButton({ onText, onError }: { onText: (t: string) => void; onError: (msg: string) => void }) {
  const st = useDictation()
  const [phase, setPhase] = useState<'idle' | 'rec' | 'send'>('idle')
  const rec = useRef<MediaRecorder | null>(null)
  const started = useRef(0)
  const limit = useRef(0)
  // Set while the microphone is being asked for (a permission prompt can
  // take a while): a second click then must not start a second recorder,
  // which nothing could stop.
  const starting = useRef(false)
  // The composer went away (another session opened) mid-recording: stop,
  // and send nothing, since the text would have nowhere to go.
  const gone = useRef(false)
  useEffect(
    () => () => {
      gone.current = true
      clearTimeout(limit.current)
      const r = rec.current
      if (r?.state === 'recording') r.stop()
      else r?.stream.getTracks().forEach((t) => t.stop())
    },
    [],
  )
  if (!canRecord() || !ready(st)) return null

  const start = async () => {
    if (starting.current || rec.current) return
    starting.current = true
    let stream: MediaStream
    try {
      stream = await navigator.mediaDevices.getUserMedia({ audio: true })
    } catch {
      onError('The browser did not allow the microphone. Allow it in the address bar’s site settings and try again.')
      return
    } finally {
      starting.current = false
    }
    if (gone.current) {
      stream.getTracks().forEach((t) => t.stop())
      return
    }
    const type = pickType()
    const r = new MediaRecorder(stream, type ? { mimeType: type } : undefined)
    const parts: Blob[] = []
    r.ondataavailable = (e) => e.data.size && parts.push(e.data)
    r.onstop = async () => {
      clearTimeout(limit.current)
      stream.getTracks().forEach((t) => t.stop())
      rec.current = null
      if (gone.current) return
      if (Date.now() - started.current < 500 || !parts.length) {
        setPhase('idle')
        return
      }
      setPhase('send')
      const blob = new Blob(parts, { type: (r.mimeType || type || 'audio/webm').split(';')[0] })
      try {
        const res = await fetch('/api/dictate', { method: 'POST', headers: { 'Content-Type': blob.type }, body: blob })
        const b = await res.json().catch(() => ({}))
        if (!res.ok) throw new Error(b.error || `HTTP ${res.status}`)
        if (b.text) onText(b.text)
      } catch (e) {
        const m = e instanceof Error ? e.message : String(e)
        onError('Dictation failed: ' + m.charAt(0).toLowerCase() + m.slice(1).replace(/\.?$/, '.'))
      } finally {
        setPhase('idle')
      }
    }
    rec.current = r
    started.current = Date.now()
    r.start()
    setPhase('rec')
    limit.current = window.setTimeout(() => r.state === 'recording' && r.stop(), maxSeconds * 1000)
  }
  const stop = () => rec.current?.state === 'recording' && rec.current.stop()
  const label = phase === 'rec' ? 'Stop dictating' : phase === 'send' ? 'Turning speech into text' : 'Dictate'
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon-sm"
      className={cn('cbtn mic text-muted-foreground hover:text-foreground', phase === 'rec' && 'recording', phase === 'send' && 'sending')}
      aria-label={label}
      aria-pressed={phase === 'rec'}
      title={label}
      disabled={phase === 'send'}
      // Keep the caret in the box, where the text will go.
      onMouseDown={(e) => e.preventDefault()}
      onClick={() => (phase === 'rec' ? stop() : start())}
    >
      <MicIcon />
    </Button>
  )
}

// The Dictation panel, from Settings: which service, and its key. Saved
// on the computer only; another device sees what is set and where to go.
export function DictationPanel({ onClose }: { onClose: () => void }) {
  const st = useDictation()
  const [service, setService] = useState<Service>(st?.service ?? 'groq')
  const [key, setKey] = useState('')
  const [url, setUrl] = useState(st?.service === 'custom' ? st.url : '')
  const [model, setModel] = useState(st?.service === 'custom' ? st.model : '')
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const [saved, setSaved] = useState(false)
  useEffect(() => {
    if (!st) load()
  }, [])
  useEffect(() => {
    if (!st) return
    setService(st.service)
    if (st.service === 'custom') (setUrl(st.url), setModel(st.model))
  }, [st?.service, st?.url, st?.model])

  const save = async (clearKey = false) => {
    setBusy(true)
    setErr('')
    setSaved(false)
    try {
      state = await postJSON<DictationState>('/api/dictation', { service, key: clearKey ? '' : key, clearKey, url, model: service === 'custom' ? model : '' })
      tell()
      setKey('')
      setSaved(true)
    } catch (e) {
      const m = e instanceof HTTPError ? e.message : ''
      setErr(m ? m.charAt(0).toUpperCase() + m.slice(1).replace(/\.?$/, '.') : 'Could not save. Check the connection and try again.')
    } finally {
      setBusy(false)
    }
  }

  const same = st?.service === service
  const s = services[service]
  let body = <p className="faint">Loading…</p>
  if (st && !st.local)
    body = (
      <>
        <p>Dictation is set up on the computer Dakort runs on, in Settings there.</p>
        <p className="faint small">{ready(st) ? `It uses ${services[st.service].label}.` : 'No service is set up yet.'}</p>
        {ready(st) && !canRecord() && <p className="faint small">This page is not secure (https), so the browser keeps the microphone from it. Use the keyboard’s own mic here.</p>}
      </>
    )
  else if (st)
    body = (
      <form
        className="devices-form dictation-form"
        onSubmit={(e) => {
          e.preventDefault()
          save()
        }}
      >
        <p className="faint small">The mic in the message box sends what you say to this service, which turns it into text. Its key stays on this computer.</p>
        <div className="dictation-services" role="radiogroup" aria-label="Service">
          {(Object.keys(services) as Service[]).map((k) => (
            <Button key={k} type="button" size="sm" variant={k === service ? 'default' : 'outline'} role="radio" aria-checked={k === service} onClick={() => (setService(k), setSaved(false))}>
              {services[k].label}
            </Button>
          ))}
        </div>
        <p className="faint small">{s.note}</p>
        {service === 'custom' && (
          <>
            <Input className="devices-input" placeholder="Address, such as http://127.0.0.1:8000/v1" value={url} onChange={(e) => setUrl(e.target.value)} aria-label="Address" />
            <Input className="devices-input" placeholder="Model (if it asks for one)" value={model} onChange={(e) => setModel(e.target.value)} aria-label="Model" />
          </>
        )}
        <Input
          className="devices-input"
          type="password"
          autoComplete="off"
          placeholder={same && st.keySet ? 'Key saved (paste a new one to replace it)' : service === 'custom' ? 'Key (if it needs one)' : 'Paste the key'}
          value={key}
          onChange={(e) => setKey(e.target.value)}
          aria-label="Key"
        />
        {s.keyPage && (
          <p className="small">
            <a href={s.keyPage} target="_blank" rel="noopener noreferrer">
              Get a {s.label} key
            </a>
          </p>
        )}
        {err && (
          <p className="form-err" role="alert">
            {err}
          </p>
        )}
        {saved && !err && <p className="faint small">Saved. The mic is in the message box.</p>}
        <div className="dictation-actions">
          <Button type="submit" size="sm" disabled={busy || (service !== 'custom' && !key.trim() && !(same && st.keySet)) || (service === 'custom' && !url.trim())}>
            Save
          </Button>
          {same && st.keySet && (
            <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => save(true)}>
              Remove the key
            </Button>
          )}
        </div>
      </form>
    )
  return (
    <div className={sheetBack()} onClick={onClose}>
      <div className={sheetPanel()} role="dialog" aria-label="Dictation" ref={scrolledEdge} onClick={(e) => e.stopPropagation()}>
        <header className="bar">
          <b>Dictation</b>
          <span className="grow" />
          <Button variant="ghost" size="icon-sm" className="text-muted-foreground hover:text-foreground" onClick={onClose} aria-label="Close">
            <CloseIcon />
          </Button>
        </header>
        <div className="devices">{body}</div>
      </div>
    </div>
  )
}
