// A comment on the Review tab can be copied as the Markdown it was written in, to pass a finding on (into a pull request's
// review, say): its list, code and emphasis as they were, not the words picked out of the drawn page. In jsdom (see page.js).
'use strict'
const test = require('node:test')
const assert = require('node:assert/strict')
const { openPage } = require('./page.js')

const FINDING = 'P2: the retry swallows the error.\n\n- `fetch` fails\n- the loop **retries** forever\n\nFix: give up after three.'
const thread = { id: 1, file: 'a.go', side: 'new', line: 1, endLine: 1, status: 'open', comments: [
  { author: 'agent', body: FINDING, at: '2026-12-10T10:00:00Z' },
  { author: 'user', body: 'agreed, _please_ fix', at: '2026-12-10T10:05:00Z', sent: true },
] }
const review = { threads: [thread], lastId: 1, started: '2026-12-10T09:00:00Z', ref: 'master', state: 'done' }
const diff = [{ path: 'a.go', status: 'modified', lines: 1, fingerprint: 'f', hunks: [{ oldStart: 1, newStart: 1, lines: [{ kind: 'add', new: 1, text: 'x' }] }] }]

test('each comment on the Review tab copies as the Markdown it was written in', async () => {
  const p = await openPage({
    routes: {
      '/api/state': { sandbox: 'box', sandboxTabs: true, review: true, conversation: true, reviewAt: '', attention: {} },
      '/api/review': (call) => (call.query.includes('diff=1') ? { review, diff, diffKey: 'k' } : { review }),
      '/api/conversation': { events: [], last: 0, running: false },
      '/api/log': { entries: [] },
    },
    storage: { 'vibe-companion-tab': 'review' },
  })
  try {
    await p.settle()
    let copied = null
    Object.defineProperty(p.window.navigator, 'clipboard', { value: { writeText: async (t) => { copied = t } }, configurable: true })
    const comments = [...p.$('review-thread-1').querySelectorAll('.comment')]
    assert.equal(comments.length, 2)
    for (const [i, want] of [[0, FINDING], [1, 'agreed, _please_ fix']]) {
      const button = comments[i].querySelector('button[aria-label="Copy this comment as Markdown"]')
      assert.ok(button, `comment ${i} has no copy button`)
      await p.click(button)
      assert.equal(copied, want)
    }
  } finally { p.close() }
})
