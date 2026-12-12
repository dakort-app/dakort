import { describe, expect, it, vi } from 'vitest'

// sound.ts listens for the first press when it loads; outside a browser
// that listener goes nowhere.
vi.stubGlobal('addEventListener', () => {})
const { unclaimed } = await import('./sound')

describe('one chime per finish', () => {
  it('rings when no tab has rung in the last second', () => {
    expect(unclaimed(null, 5000)).toBe(true)
    expect(unclaimed('3000', 5000)).toBe(true)
  })
  it('stays quiet when another tab just rang', () => {
    expect(unclaimed('4500', 5000)).toBe(false)
  })
})
