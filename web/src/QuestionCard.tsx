import { useState } from 'react'
import { HTTPError, postJSON } from './api'
import { Icon } from './icons'
import type { Permission } from './types'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

// Claude's AskUserQuestion arrives as a permission request whose input is
// the questions. Allowing it alone tells Claude "The user did not answer
// the questions", so this card asks them: one or more questions, each
// with its options (several may be picked when multiSelect is set) and an
// Other box for words of one's own. The answers go back with the allow,
// keyed by question text (see runner.answer). Skip denies, which Claude
// reads as the person declining to answer.

type Option = { label: string; description?: string }
type Question = { question: string; header?: string; options: Option[]; multiSelect?: boolean }

export function askQuestions(perm: Permission): Question[] | null {
  if (perm.tool !== 'AskUserQuestion') return null
  const qs = (perm.input as { questions?: unknown } | undefined)?.questions
  if (!Array.isArray(qs) || qs.length === 0) return null
  const out: Question[] = []
  for (const q of qs) {
    if (!q || typeof q.question !== 'string' || !Array.isArray(q.options)) return null
    out.push({
      question: q.question,
      header: typeof q.header === 'string' ? q.header : undefined,
      multiSelect: q.multiSelect === true,
      options: q.options
        .filter((o: unknown) => o && typeof (o as Option).label === 'string')
        .map((o: Option) => ({ label: o.label, description: typeof o.description === 'string' ? o.description : undefined })),
    })
  }
  return out
}

const OTHER = '\u0000other'

export function QuestionCard({ session, perm, questions, more }: { session: string; perm: Permission; questions: Question[]; more: number }) {
  // picked[i]: the labels chosen for question i (OTHER for the Other box)
  const [picked, setPicked] = useState<string[][]>(() => questions.map(() => []))
  const [other, setOther] = useState<string[]>(() => questions.map(() => ''))
  const [sending, setSending] = useState(false)
  const [error, setError] = useState('')

  // Several picks in the options' order, whatever the order of the taps;
  // Other's words last.
  const answerOf = (i: number) =>
    [...questions[i].options.map((o) => o.label).filter((l) => picked[i].includes(l)), ...(picked[i].includes(OTHER) ? [other[i].trim()] : [])]
      .filter(Boolean)
      .join(', ')
  // Each question answered, and an Other that was picked has words in it.
  const ready = questions.every((_, i) => answerOf(i) !== '' && !(picked[i].includes(OTHER) && other[i].trim() === ''))

  const pick = (i: number, label: string) =>
    setPicked((p) =>
      p.map((ls, j) => {
        if (j !== i) return ls
        if (!questions[i].multiSelect) return [label]
        return ls.includes(label) ? ls.filter((l) => l !== label) : [...ls, label]
      }),
    )

  const send = async (allow: boolean) => {
    setSending(true)
    setError('')
    const body = allow
      ? { allow: true, answers: Object.fromEntries(questions.map((q, i) => [q.question, answerOf(i)])) }
      : { allow: false, message: 'The user chose not to answer the questions.' }
    try {
      await postJSON(`/api/sessions/${session}/permissions/${encodeURIComponent(perm.id)}`, body)
    } catch (e) {
      if (!(e instanceof HTTPError && e.status === 409)) setError(e instanceof Error ? e.message : String(e))
      setSending(false)
    }
  }

  return (
    <div className="permission" role="region" aria-label="Claude asks">
      <div className="perm-card ask">
        <div className="perm-title">
          <Icon name="info" sm className="perm-mark" />
          <span className="perm-q">Claude asks</span>
          {more > 0 && (
            <span className="perm-more" title={`${more} more waiting after this one`} data-tip-tap="">
              {more} more
            </span>
          )}
        </div>
        {questions.map((q, i) => (
          <fieldset key={i} className="ask-q">
            <legend>
              {q.header && <span className="ask-head">{q.header}</span>}
              <span className="ask-text">{q.question}</span>
              {q.multiSelect && <span className="ask-hint">Pick any</span>}
            </legend>
            <div className="ask-options">
              {q.options.map((o, k) => (
                <button
                  key={k}
                  type="button"
                  className="ask-option"
                  aria-pressed={picked[i].includes(o.label)}
                  disabled={sending}
                  onClick={() => pick(i, o.label)}
                >
                  <span className="ask-label">{o.label}</span>
                  {o.description && <span className="ask-desc">{o.description}</span>}
                </button>
              ))}
              <button
                type="button"
                className="ask-option"
                aria-pressed={picked[i].includes(OTHER)}
                disabled={sending}
                onClick={() => pick(i, OTHER)}
              >
                <span className="ask-label">Other</span>
                <span className="ask-desc">Answer in your own words</span>
              </button>
            </div>
            {picked[i].includes(OTHER) && (
              <Input
                className="perm-why"
                autoFocus
                placeholder="Your answer"
                aria-label={`Your answer to: ${q.question}`}
                value={other[i]}
                onChange={(e) => setOther((o) => o.map((v, j) => (j === i ? e.target.value : v)))}
                onKeyDown={(e) => e.key === 'Enter' && !e.nativeEvent.isComposing && ready && !sending && send(true)}
              />
            )}
          </fieldset>
        ))}
        {error && <div className="perm-error">{error}</div>}
        <div className="perm-buttons">
          <Button variant="outline" size="sm" disabled={sending} onClick={() => send(false)}>
            Skip
          </Button>
          <Button variant="default" size="sm" disabled={sending || !ready} onClick={() => send(true)}>
            Answer
          </Button>
        </div>
      </div>
    </div>
  )
}
