// Tests of the notice that the packages the user's cache has are still named in the sandbox's
// own cache by the files it generated, so the IDE can't find them: shown until the files are
// generated again, with a button that asks the agent to do that. In jsdom (see page.js), run with
// page.test.js.
'use strict'
const test = require('node:test')
const assert = require('node:assert/strict')
const { openPage } = require('./page.js')

const syncBody = (extra) => Object.assign({ count: 0, actionable: 0, running: false, auto: false, missing: [], stale: 0, problems: [], skipped: 0 }, extra)

// With lag, the state says what the host's last scan of the workspace found (at.scan), as the host scans only every 10 s; a check
// (POST /api/packages/sync/check) scans at once. Without it, the state says what is so.
async function stalePage({ stale = 2, running = false, tab = 'conversation', sync, projects = [], storage = {}, lag = false } = {}) {
  const at = { sent: [], stale, running, projects, checks: 0 }
  at.scan = { stale, projects }
  const scanned = () => (lag ? at.scan : { stale: at.stale, projects: at.projects })
  const routes = {
    '/api/state': () => ({ sandbox: 'box', sandboxTabs: true, admin: true, conversation: true, attention: {}, packagesStale: scanned().stale, packagesStaleProjects: scanned().projects }),
    '/api/conversation': () => ({ events: [], last: 0, running: at.running }),
    '/api/conversation/send': (call) => { at.sent.push(call.body.prompt); return { ok: true } },
    '/api/packages': { requests: [], config: null },
    '/api/packages/sync': () => sync || syncBody({ stale: at.stale, staleProjects: at.projects }),
    '/api/packages/sync/check': () => {
      at.checks++
      at.scan = { stale: at.stale, projects: at.projects }
      return syncBody({ stale: at.stale, staleProjects: at.projects })
    },
  }
  const p = await openPage({ routes, storage: Object.assign({ 'vibe-companion-tab': tab }, storage) })
  if (running) await p.every('pollConversation')
  return Object.assign(p, { at })
}

const shown = (p, id) => !p.$(id).hidden

test('the conversation says the IDE can’t find packages the cache has, until the files are generated again', async () => {
  const p = await stalePage({ stale: 2 })
  try {
    assert.equal(shown(p, 'convo-stale'), true)
    assert.match(p.$('convo-stale-text').textContent, /2 packages/)
    assert.match(p.$('convo-stale-text').textContent, /IDE/)
    assert.match(p.$('convo-stale-text').textContent, /restore in your IDE/, 'the way that needs no agent is said too')
    p.at.stale = 0
    await p.poll()
    assert.equal(shown(p, 'convo-stale'), false)
  } finally { p.close() }
})

test('with none stale there is no notice', async () => {
  const p = await stalePage({ stale: 0 })
  try { assert.equal(shown(p, 'convo-stale'), false) } finally { p.close() }
})

test('a single package is said in the singular', async () => {
  const p = await stalePage({ stale: 1 })
  try { assert.match(p.$('convo-stale-text').textContent, /^1 package\b.*\bit\b/) } finally { p.close() }
})

test('the button asks the agent to tidy up, and sends it at once: the click is the user’s choice', async () => {
  const p = await stalePage({ stale: 2 })
  try {
    await p.click('convo-stale-ask')
    assert.equal(p.at.sent.length, 1)
    assert.match(p.at.sent[0], /vibe-nuget status/)
    assert.match(p.at.sent[0], /tidy/)
  } finally { p.close() }
})

test('while the agent is working the button leaves the message in the box, for the user to send', async () => {
  const p = await stalePage({ stale: 2, running: true })
  try {
    await p.click('convo-stale-ask')
    assert.deepEqual(p.at.sent, [])
    assert.match(p.$('convo-input').value, /vibe-nuget status/)
  } finally { p.close() }
})

test('while the agent is working the button doesn’t replace what the user was typing', async () => {
  const p = await stalePage({ stale: 2, running: true })
  try {
    await p.type(p.$('convo-input'), 'something else')
    await p.click('convo-stale-ask')
    assert.equal(p.$('convo-input').value, 'something else')
    assert.deepEqual(p.at.sent, [])
  } finally { p.close() }
})

test('the Admin tab’s card says so too, instead of saying the IDE can find everything', async () => {
  const p = await stalePage({ stale: 3, tab: 'admin' })
  try {
    assert.equal(shown(p, 'admin-sync-stale'), true)
    assert.match(p.$('admin-sync-stale').textContent, /3 packages/)
    assert.doesNotMatch(p.$('admin-sync-summary').textContent, /your IDE can find it/)
  } finally { p.close() }
})

test('the Admin tab’s button goes to the conversation and asks the agent', async () => {
  const p = await stalePage({ stale: 3, tab: 'admin' })
  try {
    await p.click('admin-sync-stale-ask')
    assert.equal(p.at.sent.length, 1)
    assert.match(p.at.sent[0], /tidy/)
    assert.equal(p.$('panel-conversation').hidden, false)
  } finally { p.close() }
})

test('the Admin tab says the IDE can find everything when nothing is stale', async () => {
  const p = await stalePage({ stale: 0, tab: 'admin' })
  try {
    assert.equal(shown(p, 'admin-sync-stale'), false)
    assert.match(p.$('admin-sync-summary').textContent, /your IDE can find it/)
  } finally { p.close() }
})

test('a message the user was typing is still in the box after the button sends its own', async () => {
  const p = await stalePage({ stale: 2 })
  try {
    await p.type(p.$('convo-input'), 'something else')
    await p.click('convo-stale-ask')
    assert.equal(p.at.sent.length, 1)
    assert.equal(p.$('convo-input').value, 'something else')
  } finally { p.close() }
})

test('the Admin tab says nothing of stale files while there is still something to fetch, or a fetch is running', async () => {
  for (const extra of [{ count: 2, actionable: 2 }, { running: true }]) {
    const p = await stalePage({ stale: 3, tab: 'admin', sync: syncBody(Object.assign({ stale: 3 }, extra)) })
    try { assert.equal(shown(p, 'admin-sync-stale'), false, JSON.stringify(extra)) } finally { p.close() }
  }
})

// The number is how many packages, and the notice says in how many projects and which: one outside the
// solution is not restored by restoring the solution, and nothing else says where to look.
test('the notice names the projects the packages are in', async () => {
  const p = await stalePage({ stale: 32, projects: ['TestMySqlConnection'] })
  try {
    assert.match(p.$('convo-stale-text').textContent, /32 packages the sandbox restored \(in 1 project: TestMySqlConnection\)/)
  } finally { p.close() }
})

test('several projects are counted and named up to a few, and all are in the tooltip', async () => {
  const projects = ['a', 'b', 'c', 'd', 'e']
  const p = await stalePage({ stale: 9, projects })
  try {
    assert.match(p.$('convo-stale-text').textContent, /\(in 5 projects: a, b, c and 2 more\)/)
    assert.equal(p.$('convo-stale').title, projects.join('\n'))
  } finally { p.close() }
})

test('the Admin tab names the projects too', async () => {
  const p = await stalePage({ stale: 3, tab: 'admin', projects: ['src/Orphan'] })
  try {
    assert.match(p.$('admin-sync-stale-text').textContent, /\(in 1 project: src\/Orphan\)/)
  } finally { p.close() }
})

test('the notice can be dismissed, and stays dismissed for those projects across loads', async () => {
  const p = await stalePage({ stale: 3, projects: ['Orphan'] })
  let kept
  try {
    await p.click('convo-stale-dismiss')
    assert.equal(shown(p, 'convo-stale'), false)
    p.at.stale = 3
    await p.poll()
    assert.equal(shown(p, 'convo-stale'), false, 'no reminder')
    kept = { 'vibe-companion-stale-dismissed': p.window.localStorage.getItem('vibe-companion-stale-dismissed') }
  } finally { p.close() }
  const again = await stalePage({ stale: 3, projects: ['Orphan'], storage: kept })
  try { assert.equal(shown(again, 'convo-stale'), false) } finally { again.close() }
})

test('a project that turns up after a dismissal brings the notice back, naming them all', async () => {
  const p = await stalePage({ stale: 3, projects: ['Orphan'] })
  try {
    await p.click('convo-stale-dismiss')
    p.at.projects = ['Orphan', 'Another']
    await p.poll()
    assert.equal(shown(p, 'convo-stale'), true)
    assert.match(p.$('convo-stale-text').textContent, /Orphan, Another/)
    p.at.projects = ['Another']
    await p.click('convo-stale-dismiss')
    p.at.projects = ['Orphan']
    await p.poll()
    assert.equal(shown(p, 'convo-stale'), false, 'both are dismissed now')
  } finally { p.close() }
})

test('dismissing the notice leaves the Admin tab saying so, for whoever goes to look', async () => {
  const p = await stalePage({ stale: 3, projects: ['Orphan'], tab: 'admin' })
  try {
    p.window.localStorage.setItem('vibe-companion-stale-dismissed', JSON.stringify(['Orphan']))
    await p.poll()
    assert.equal(shown(p, 'admin-sync-stale'), true)
  } finally { p.close() }
})

// Asked, the notice stays until the files are generated again: with its buttons still there it read as if the ask hadn't been
// heard (the user, having pressed it on the Admin tab). While the agent works on it, it says so, without the buttons.
test('once the agent is asked, the notice says it is tidying up, without the buttons', async () => {
  const p = await stalePage({ stale: 1, projects: ['Runner.Baseline'] })
  try {
    p.at.running = true
    await p.click('convo-stale-ask')
    assert.equal(shown(p, 'convo-stale'), true)
    assert.match(p.$('convo-stale-text').textContent, /tidying up/)
    assert.equal(shown(p, 'convo-stale-ask'), false)
    assert.equal(shown(p, 'convo-stale-dismiss'), false)
    await p.poll()
    assert.match(p.$('convo-stale-text').textContent, /tidying up/, 'a poll during the turn put the old words back')
  } finally { p.close() }
})

// The turn ends with some projects still naming the sandbox's copies (one outside the solution the agent restored, say): the
// notice comes back with its buttons, saying the tidy-up didn't reach them, by name.
test('a tidy-up that leaves projects stale says which, and offers the buttons again', async () => {
  const p = await stalePage({ stale: 1, projects: ['Runner.Baseline', 'Runner.Current'] })
  try {
    p.at.running = true
    await p.click('convo-stale-ask')
    p.at.running = false
    await p.every('pollConversation')
    await p.poll()
    const said = p.$('convo-stale-text').textContent
    assert.doesNotMatch(said, /tidying up/)
    assert.match(said, /didn't reach/)
    assert.match(said, /Runner\.Baseline/)
    assert.equal(shown(p, 'convo-stale-ask'), true)
  } finally { p.close() }
})

test('a tidy-up that mends them all leaves no notice', async () => {
  const p = await stalePage({ stale: 1, projects: ['Runner.Baseline'] })
  try {
    p.at.running = true
    await p.click('convo-stale-ask')
    p.at.stale = 0
    p.at.projects = []
    p.at.running = false
    await p.every('pollConversation')
    await p.poll()
    assert.equal(shown(p, 'convo-stale'), false)
  } finally { p.close() }
})

// What the tidy-up didn't reach is said of those projects: others stale later are said as usual.
test('what the tidy-up left is no longer said once the stale projects change', async () => {
  const p = await stalePage({ stale: 1, projects: ['Runner.Baseline'] })
  try {
    p.at.running = true
    await p.click('convo-stale-ask')
    p.at.running = false
    await p.every('pollConversation')
    await p.poll()
    assert.match(p.$('convo-stale-text').textContent, /didn't reach/)
    p.at.projects = ['Other.Project']
    await p.poll()
    assert.doesNotMatch(p.$('convo-stale-text').textContent, /didn't reach/)
  } finally { p.close() }
})

// The host scans the workspace only every 10 s, so a state poll just after the turn can still have the projects as they were
// before the tidy-up: the outcome is decided by a scan asked for once the turn has ended (review #193).
test('a tidy-up that mended everything is seen so at once, though the host has not scanned since', async () => {
  const p = await stalePage({ stale: 1, projects: ['Runner.Baseline', 'Runner.Current'], lag: true })
  try {
    p.at.running = true
    await p.click('convo-stale-ask')
    p.at.stale = 0
    p.at.projects = []
    p.at.running = false
    await p.every('pollConversation')
    await p.settle()
    assert.equal(p.at.checks, 1, 'no scan was asked for when the turn ended')
    assert.equal(shown(p, 'convo-stale'), false)
    await p.poll()
    assert.equal(shown(p, 'convo-stale'), false, 'a state poll brought the notice back')
  } finally { p.close() }
})

test('a tidy-up that left some projects says which, from the scan asked for, and keeps saying it', async () => {
  const p = await stalePage({ stale: 2, projects: ['Runner.Baseline', 'Runner.Current'], lag: true })
  try {
    p.at.running = true
    await p.click('convo-stale-ask')
    p.at.stale = 1
    p.at.projects = ['Runner.Current']
    p.at.running = false
    await p.every('pollConversation')
    await p.settle()
    const said = () => p.$('convo-stale-text').textContent
    assert.match(said(), /didn't reach/)
    assert.match(said(), /Runner\.Current/)
    assert.doesNotMatch(said(), /Runner\.Baseline/)
    await p.poll()
    assert.match(said(), /didn't reach/, 'the next state poll took it away')
  } finally { p.close() }
})
