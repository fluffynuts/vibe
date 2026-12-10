// Tests of hosts the user said never to be told of as blocked, in any sandbox: kept by vibe in its home (see
// internal/quiethosts), in jsdom (see page.js), run with page.test.js.
'use strict'
const test = require('node:test')
const assert = require('node:assert/strict')
const { openPage } = require('./page.js')

// quietPage is a page whose sandbox has blocked what at.blocked says, with vibe's list at.quiet (undefined: the page keeps
// none), on the conversation. The list's route keeps what is added and removed, as vibe would; at.failChange makes it fail.
async function quietPage(blocked, quiet, { tab = 'conversation', quietError } = {}) {
  const at = { blocked, quiet, failChange: false, log: { entries: [] } }
  const routes = {
    '/api/state': () => Object.assign({ sandbox: 'box', sandboxTabs: true, conversation: true, attention: {}, blockedHosts: at.blocked },
      at.quiet === undefined ? {} : { quietHosts: at.quiet }, quietError ? { quietHostsError: quietError } : {}),
    '/api/conversation': { events: [], last: 0, running: false },
    '/api/log': () => at.log,
    '/api/rules': { rules: [] },
    '/api/quiet-hosts': (call) => {
      if (at.failChange) return { status: 500, body: { error: 'disk full' } }
      const { add = [], remove = [] } = call.body
      at.quiet = [...new Set(at.quiet.concat(add))].filter((h) => !remove.includes(h)).sort()
      return { quietHosts: at.quiet }
    },
  }
  // Seen already: the first visit takes what's blocked then as seen, so nothing would be news.
  const p = await openPage({ routes, storage: { 'vibe-companion-tab': tab, 'vibe-companion-blocked-seen': '{}' } })
  return Object.assign(p, { at })
}

const notice = (p) => (p.$('convo-blocked').hidden ? null : p.$('convo-blocked-text').textContent)
const dot = (p) => (p.$('tab-log').querySelector('.tab-dot') ? p.$('tab-log').title : null)

test('the notice offers, beside Dismiss, never being told of these hosts in any sandbox', async () => {
  const p = await quietPage(['noisy.example:443', 'other.example'], [])
  try {
    assert.match(notice(p), /noisy\.example/)
    assert.equal(p.$('convo-blocked-menu').hidden, true)
    await p.click('convo-blocked-more')
    assert.equal(p.$('convo-blocked-menu').hidden, false)
    assert.equal(p.$('convo-blocked-more').getAttribute('aria-expanded'), 'true')
    assert.match(p.$('convo-blocked-never').textContent, /never tell me about these, in any sandbox/i)
    await p.click('convo-blocked-never')
    assert.deepEqual(p.sent('/api/quiet-hosts'), [{ add: ['noisy.example:443', 'other.example'] }])
    assert.equal(notice(p), null)
    assert.equal(dot(p), null)
    assert.equal(p.$('convo-blocked-menu').hidden, true)
    // Nothing is kept in this browser for it: it is vibe's list.
    assert.equal(p.window.localStorage.getItem('vibe-companion-blocked-dismissed'), null)
  } finally { p.close() }
})

test("a host on vibe's list is never news, here or in a page for another sandbox, however often it is blocked", async () => {
  const p = await quietPage(['quiet.example'], ['quiet.example'])
  try {
    assert.equal(notice(p), null)
    assert.equal(dot(p), null)
    p.at.blocked = []
    await p.poll()
    p.at.blocked = ['quiet.example', 'new.example']
    await p.poll()
    assert.match(notice(p), /new\.example/)
    assert.doesNotMatch(notice(p), /quiet\.example/)
    assert.match(dot(p), /1 new blocked host: new\.example/)
  } finally { p.close() }
})

test('a page that keeps no list has no such menu, and Dismiss is as it was', async () => {
  const p = await quietPage(['noisy.example'], undefined)
  try {
    assert.match(notice(p), /noisy\.example/)
    assert.equal(p.$('convo-blocked-more').hidden, true)
    await p.click('convo-blocked-dismiss')
    assert.equal(notice(p), null)
    assert.deepEqual(p.sent('/api/quiet-hosts'), [])
  } finally { p.close() }
})

test('a change vibe fails to keep says so, and the notice stays', async () => {
  const p = await quietPage(['noisy.example'], [])
  try {
    p.at.failChange = true
    await p.click('convo-blocked-more')
    await p.click('convo-blocked-never')
    assert.match(notice(p), /noisy\.example/)
    assert.match(p.window.document.body.textContent, /disk full/)
  } finally { p.close() }
})

test("a list vibe can't read is said on the notice, which tells of every host", async () => {
  const p = await quietPage(['noisy.example'], [], { quietError: '~/.vibe/quiet-hosts.yaml can\'t be read' })
  try {
    assert.match(notice(p), /noisy\.example/)
    assert.match(notice(p), /quiet-hosts\.yaml can't be read/)
  } finally { p.close() }
})

test('Escape closes the menu, back on its button', async () => {
  const p = await quietPage(['noisy.example'], [])
  try {
    await p.click('convo-blocked-more')
    p.$('convo-blocked-never').dispatchEvent(new p.window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    assert.equal(p.$('convo-blocked-menu').hidden, true)
    assert.equal(p.window.document.activeElement, p.$('convo-blocked-more'))
  } finally { p.close() }
})

// The Network log still lists a quiet host, blocked as before and still to be allowed there, saying it isn't told of.
const quietLog = { entries: [
  { host: 'quiet.example:443', decision: 'blocked', hits: 3, lastSeen: '2026-12-10T10:00:00Z' },
  { host: 'loud.example', decision: 'blocked', hits: 1, lastSeen: '2026-12-10T10:00:00Z' },
] }

test("the Network log marks a host never told of, which can still be allowed, and Tell me again takes it off vibe's list", async () => {
  const p = await quietPage(['quiet.example:443', 'loud.example'], ['quiet.example:443'], { tab: 'log' })
  try {
    p.at.log = quietLog
    await p.poll()
    const row = (host) => Array.from(p.$('log-table').tBodies[0].rows).find((r) => r.querySelector('.host') && r.querySelector('.host').textContent.startsWith(host))
    assert.match(row('quiet.example:443').textContent, /not told of/i)
    assert.doesNotMatch(row('loud.example').textContent, /not told of/i)
    const buttons = Array.from(row('quiet.example:443').querySelectorAll('button')).map((b) => b.textContent)
    assert.deepEqual(buttons, ['Allow', 'Tell me again'])
    assert.deepEqual(Array.from(row('loud.example').querySelectorAll('button')).map((b) => b.textContent), ['Allow'])
    await p.click(row('quiet.example:443').querySelectorAll('button')[1])
    assert.deepEqual(p.sent('/api/quiet-hosts'), [{ remove: ['quiet.example:443'] }])
    assert.doesNotMatch(row('quiet.example:443').textContent, /not told of/i)
  } finally { p.close() }
})

// The notices over the conversation were written afresh on every poll, the same words in a new text node, which took away
// a selection in them: the blocked hosts couldn't be selected to copy.
test('the notices over the conversation keep their text while it says the same, so it can be selected', async () => {
  const p = await quietPage(['noisy.example'], [])
  try {
    const kept = (id) => {
      const node = p.$(id).firstChild
      const range = p.window.document.createRange()
      range.selectNodeContents(p.$(id))
      p.window.getSelection().removeAllRanges()
      p.window.getSelection().addRange(range)
      return node
    }
    const blocked = kept('convo-blocked-text')
    await p.poll()
    await p.poll()
    assert.equal(p.$('convo-blocked-text').firstChild, blocked, 'the same words, the same text')
    assert.match(p.window.getSelection().toString(), /noisy\.example/)
    p.at.blocked = ['noisy.example', 'more.example']
    await p.poll()
    assert.match(p.$('convo-blocked-text').textContent, /more\.example/, 'new words are shown')
  } finally { p.close() }
})
