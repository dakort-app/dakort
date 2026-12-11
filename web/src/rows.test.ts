import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import { answer, group, landed, promptText, type Part } from './rows'
import type { Block, Row } from './types'

let n = 0
const row = (role: Row['role'], blocks: Block[], extra: Partial<Row> = {}): Row => ({
  uuid: 'u' + n++,
  role,
  time: '2026-10-22T10:00:00Z',
  offset: 0,
  end: 0,
  blocks,
  ...extra,
})
const text = (t: string): Block => ({ type: 'text', text: t })

describe('a sent prompt landing', () => {
  const before = [row('user', [text('next')]), row('assistant', [text('done')])]
  const last = before[1].uuid
  it('is not the same words sent before it', () => {
    expect(landed({ text: 'next' }, before, last)).toBe(false)
  })
  it('is its words in a row after the send, or the row the stream named', () => {
    const after = [...before, row('user', [text('next')])]
    expect(landed({ text: 'next' }, after, last)).toBe(true)
    expect(landed({ text: 'next', row: after[2].uuid }, after, last)).toBe(true)
    expect(landed({ text: 'next', row: 'elsewhere' }, after, last)).toBe(false)
  })
  it('goes by its words once the turn is over, when the named row never came', () => {
    const after = [...before, row('user', [text('next')])]
    expect(landed({ text: 'next', row: 'elsewhere' }, after, last, true)).toBe(true)
    expect(landed({ text: 'other', row: 'elsewhere' }, after, last, true)).toBe(false)
  })
  it('takes only a row with an image for a prompt of images only', () => {
    expect(landed({ text: '' }, [...before, row('assistant', [text('a reply')])], last, true)).toBe(false)
    expect(landed({ text: '' }, [...before, row('user', [{ type: 'image', asset: 'a' }])], last, true)).toBe(true)
  })
  it('counts every row of a session that had none at the send', () => {
    expect(landed({ text: 'next' }, before, '')).toBe(true)
  })
})

describe('background task news', () => {
  it('is a line of its own, and the wake-up answer a new reply', () => {
    const done = '<task-notification>\n<task-id>b1</task-id>\n<status>completed</status>\n<summary>Background command "Build" completed (exit code 0)</summary>\n</task-notification>'
    const tick =
      '<task-notification>\n<task-id>b2</task-id>\n<summary>Monitor event: "ticks"</summary>\n<event>tick 1</event>\nIf this event is something the user would act on now, send a PushNotification.\n</task-notification>'
    const items = group([
      row('user', [text('Build it in the background')]),
      row('assistant', [text('Started.')]),
      row('user', [text(done)]),
      row('assistant', [text('The build finished.')]),
      row('user', [text(tick)]),
      row('assistant', [text('Tick 1 printed.')]),
    ])
    expect(items.map((it) => it.kind + ':' + (it.kind === 'notice' ? it.text : ''))).toEqual([
      'prompt:',
      'reply:',
      'notice:Background command "Build" completed (exit code 0)',
      'reply:',
      'notice:Monitor event: "ticks": tick 1',
      'reply:',
    ])
    // For its bubble: what happened, the task's name, how it ended.
    const news = items.flatMap((it) => (it.kind === 'notice' ? (it.tasks ?? []) : []))
    expect(news).toEqual([
      { label: 'Background task finished', name: 'Build', detail: 'exit code 0' },
      { label: 'Monitor update', name: 'ticks', detail: 'tick 1' },
    ])
  })
})

describe('a background agent handing back its report', () => {
  const handback = (id: string, report: string) =>
    `Another Claude session sent a message:\n<agent-message from="${id}">\n[Subagent hand-back] The text below is the final report of a subagent this session delegated to. The report follows:\n  ${report}\n</agent-message>`
  it('starts a turn of its own, so the answer to the prompt stays the answer', () => {
    const items = group([
      row('user', [text('Sweep the editors in the background')]),
      row('assistant', [{ type: 'tool_use', id: 'a1', name: 'Agent', input: { description: 'Single-user sweep of 1722 editors' } }]),
      row('user', [{ type: 'tool_result', id: 'a1', content: [text('Async agent launched successfully.\nagentId: a7641 (internal)')] }]),
      row('assistant', [text('Started.')]),
      row('user', [text('let me see the comment')]),
      row('assistant', [text('Here is the comment.')]),
      row('user', [text(handback('a7641', 'VERDICT: fail. One defect.\n  D1 ...'))], { meta: true }),
      row('assistant', [text('Fixing D1.')]),
      row('user', [text(handback('zzz', 'D1 is fixed.'))], { meta: true }),
      row('assistant', [text('Pushed.')]),
    ])
    expect(items.map((it) => it.kind)).toEqual(['prompt', 'reply', 'prompt', 'reply', 'notice', 'reply', 'notice', 'reply'])
    const answer = items[3]
    expect(answer.kind === 'reply' && answer.parts).toEqual([{ kind: 'text', text: 'Here is the comment.' }])
    const news = items.flatMap((it) => (it.kind === 'notice' ? (it.tasks ?? []) : []))
    expect(news).toEqual([
      { label: 'Background agent finished', name: 'Single-user sweep of 1722 editors', detail: '' },
      { label: 'Background agent finished', name: 'D1 is fixed.', detail: '' },
    ])
  })
})

describe('copying a reply', () => {
  const t = (s: string): Part => ({ kind: 'text', text: s })
  const tool: Part = { kind: 'tool', use: { type: 'tool_use', name: 'Bash' } }
  it('takes the text after the last tool call', () => {
    expect(answer([t('Checking.'), tool, t('Found it.'), tool, t('## Done\n'), { kind: 'thinking', text: '' }, t('Second part.')])).toBe('## Done\n\nSecond part.')
  })
  it('takes all the text when there were no tools, and nothing when a tool came last', () => {
    expect(answer([t('One.'), t('  '), t('Two.')])).toBe('One.\n\nTwo.')
    expect(answer([t('Running it.'), tool])).toBe('')
  })
})

describe('grouping rows', () => {
  it('shows a slash command as typed and its printout as a card; /compact and /rename stay quiet', () => {
    const cmd = (name: string, args = '') =>
      row('user', [text(`<command-name>${name}</command-name>\n            <command-message>${name.slice(1)}</command-message>\n            <command-args>${args}</command-args>`)])
    const items = group([
      row('user', [text('<local-command-caveat>Run directly.</local-command-caveat>')], { meta: true }),
      cmd('/context'),
      row('system', [], { subtype: 'local_command', content: '<local-command-stdout>## Context Usage\n\n| a | b |</local-command-stdout>' }),
      cmd('/goal', 'ship it'),
      cmd('/compact'),
      row('user', [text('<local-command-stdout>Compacted </local-command-stdout>')]),
      cmd('/rename', 'New name'),
      row('system', [], { subtype: 'local_command', content: '<local-command-stdout>Session renamed to: New name</local-command-stdout>' }),
    ])
    expect(items.map((it) => (it.kind === 'notice' ? `${it.tone}:${it.text.split('\n')[0]}` : `${it.kind}:${'text' in it ? it.text : ''}`))).toEqual([
      'prompt:/context',
      'output:## Context Usage',
      'prompt:/goal ship it',
    ])
  })

  it('says how much a compaction saved', () => {
    const notice = (extra: Partial<Row>) => group([row('system', [], { subtype: 'compact_boundary', ...extra })])[0]
    expect(notice({ preTokens: 231_400, postTokens: 18_200 })).toMatchObject({ kind: 'notice', text: 'Conversation compacted, 231k → 18k' })
    expect(notice({ preTokens: 32_000 })).toMatchObject({ text: 'Conversation compacted (was 32k)' })
    expect(notice({})).toMatchObject({ text: 'Conversation compacted' })
  })

  it('makes one reply per turn, with tools paired to their results', () => {
    const items = group([
      row('user', [text('<system-reminder>ctx</system-reminder>'), text('fix the bug')]),
      row('assistant', [{ type: 'thinking', text: '' }], { messageId: 'm1' }),
      row('assistant', [{ type: 'tool_use', id: 't1', name: 'Bash', input: { command: 'go test ./...' } }], { messageId: 'm1' }),
      row('user', [{ type: 'tool_result', id: 't1', content: [text('ok')] }]),
      row('user', [text('<task-notification>x</task-notification>')], { meta: true }),
      row('assistant', [text('Fixed.')], { messageId: 'm2' }),
      row('user', [text('[Request interrupted by user]')]),
      row('user', [text('thanks'), { type: 'image', asset: 'a.png', mediaType: 'image/png' }]),
    ])
    expect(items.map((i) => i.kind)).toEqual(['prompt', 'reply', 'notice', 'prompt'])
    const [p, r, , p2] = items
    expect(p.kind === 'prompt' && p.text).toBe('fix the bug')
    if (r.kind !== 'reply') throw new Error('not a reply')
    expect(r.parts.map((x) => x.kind)).toEqual(['thinking', 'tool', 'text'])
    const tool = r.parts[1]
    expect(tool.kind === 'tool' && tool.result?.content?.[0].text).toBe('ok')
    expect([r.first, r.last]).toEqual([1, 5])
    expect(p2.kind === 'prompt' && p2.media).toHaveLength(1)
  })

  it('shows compaction, API errors, and hides other system rows and sidechains', () => {
    const items = group([
      row('system', [], { subtype: 'compact_boundary' }),
      row('user', [text('summary...')], { compactSummary: true }),
      row('system', [], { subtype: 'turn_duration' }),
      row('assistant', [text('API Error: 529')], { apiError: true }),
      row('assistant', [text('from a subagent')], { sidechain: true }),
    ])
    // The summary is the compaction line's disclosure, not a line of its own.
    expect(items.map((i) => (i.kind === 'notice' ? i.tone : i.kind))).toEqual(['divider', 'error'])
    expect(items[0]).toMatchObject({ text: 'Conversation compacted', detail: 'summary...' })
  })

  it('marks a lapsed login for the sign-in, not a refresh clash', () => {
    const items = group([
      row('assistant', [text('Failed to authenticate: this login reached its time limit and cannot be renewed.')], { apiError: true, error: 'authentication_failed' }),
      row('assistant', [text('Could not refresh your login because another Claude Code process is refreshing it')], { apiError: true, error: 'authentication_failed' }),
      row('assistant', [text('API Error: 529')], { apiError: true }),
    ])
    expect(items.map((i) => i.kind === 'notice' && !!i.signIn)).toEqual([true, false, false])
  })

  it('matches the server on prompt text', () => {
    expect(promptText(row('user', [text('[Image: source: C:\\a.png]'), text('  look  ')]))).toBe('look')
    expect(promptText(row('user', [text('hi')], { meta: true }))).toBe('')
  })
})

// Real rows, when DAKORT_ROWS names a dump of a session page (see BRIEF,
// piece 5). Not committed: transcripts are private.
const dump = process.env.DAKORT_ROWS
describe.skipIf(!dump)('grouping real rows', () => {
  it('covers every visible row once, in order, with unique keys', () => {
    const rows: Row[] = JSON.parse(readFileSync(dump!, 'utf8')).rows
    const items = group(rows)
    const keys = new Set(items.map((i) => i.key))
    expect(keys.size).toBe(items.length)
    for (let i = 1; i < items.length; i++) expect(items[i].first).toBeGreaterThan(items[i - 1].last)
    let tools = 0
    let paired = 0
    for (const it of items) {
      if (it.kind === 'prompt') expect(it.text.startsWith('<')).toBe(false)
      if (it.kind !== 'reply') continue
      for (const p of it.parts) {
        if (p.kind !== 'tool') continue
        tools++
        if (p.result) paired++
      }
    }
    // Only a call cut off by the end of the page may lack its result.
    expect(tools - paired).toBeLessThanOrEqual(1)
    console.log(`${rows.length} rows, ${items.length} items, ${tools} tool calls`)
  })
})

describe('an interrupt', () => {
  it('drops the CLI filler reply after it, and keeps real replies', () => {
    const items = group([
      row('user', [text('go')]),
      row('assistant', [text('working')], { model: 'claude-opus-5-5' }),
      row('user', [text('[Request interrupted by user]')]),
      row('assistant', [text('No response requested.')], { model: '<synthetic>' }),
    ])
    expect(items.map((i) => i.kind)).toEqual(['prompt', 'reply', 'notice'])
  })
})
