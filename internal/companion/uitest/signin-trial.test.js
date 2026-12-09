// Trying the agent's sign-in with a tiny prompt: `claude auth status` only says a credential is set; a trial says whether
// Anthropic takes it. The card shows what it found, Check now runs one, a checkbox says whether a start runs one, and the
// Conversation tab warns of a refusal found at start, from the page's state (no sbx asked).
'use strict'
const test = require('node:test')
const assert = require('node:assert/strict')
const { openPage } = require('./page.js')

const SIGNED_IN = { state: 'signed-in', detail: 'API key', manual: ['do this'] }
const REFUSED = { state: 'refused', detail: "Anthropic refused the agent's credentials (401)", manual: ['do this'] }

async function pageWith({ tab = 'admin', agentTrial = null, part = SIGNED_IN, atStart = true, found = { state: 'works' }, restart = () => ({ restarting: true }) } = {}) {
  const trial = { atStart }
  const p = await openPage({
    routes: {
      '/api/state': () => ({ sandbox: 'box', sandboxTabs: true, conversation: true, admin: true, signin: true, signinStart: true, signinKey: true,
        signinTrial: true, agentTrial, attention: {} }),
      '/api/admin': { state: 'running', info: '' },
      '/api/signin': () => ({ agent: 'claude', docker: { state: 'signed-in', manual: [] }, agentSignIn: part }),
      '/api/signin/job': { kind: '', lines: [] },
      '/api/signin/trial': (call) => (call.method === 'POST' ? found : { atStart: trial.atStart, last: agentTrial }),
      '/api/signin/trial/at-start': (call) => { trial.atStart = call.body.on; return { atStart: trial.atStart } },
      '/api/signin/apikey': { set: true },
      '/api/signin/restart': (call) => restart(call.body),
      '/api/conversation': { events: [], last: 0, running: false },
      '/api/log': { entries: [] },
    },
    storage: { 'vibe-companion-tab': tab },
  })
  await p.settle()
  return { p, trial }
}

const agentRow = (p) => p.$('signin-agent')

test('a refused credential is said on the card, with a way to sign in again', async () => {
  const { p } = await pageWith({ part: REFUSED })
  try {
    assert.match(agentRow(p).querySelector('.pill').textContent, /refused/i)
    assert.match(agentRow(p).querySelector('.pill').className, /bad/)
    assert.ok(p.button('Sign in', agentRow(p)), 'no Sign in button for a refused credential')
  } finally { p.close() }
})

// A sandbox made while sbx held an API key is handed that key until it is rebuilt: once sbx holds a sign-in, the host says it
// needs a rebuild (seen with no sign-in on the card to lead to one: the card said "Signed in" over every prompt failing).
const NEEDS_REBUILD = { state: 'needs-rebuild', detail: 'this sandbox was made while sbx held an API key, and sbx hands it that key until it is rebuilt', manual: ['do this'] }

test('a sandbox that needs a rebuild for its sign-in says so on the card, with Rebuild now, which says what it would stop', async () => {
  const asked = []
  const { p } = await pageWith({ part: NEEDS_REBUILD, restart: (body) => { asked.push(body); return { status: 409, body: { error: 'busy', busy: ["this terminal's session (vibe, PID 42)"], rebuild: true } } } })
  try {
    assert.match(agentRow(p).querySelector('.pill').textContent, /needs a rebuild/i)
    assert.match(agentRow(p).querySelector('.pill').className, /bad/)
    const rebuild = p.button('Rebuild now', agentRow(p))
    assert.ok(rebuild, 'no Rebuild now on the card')
    await p.click(rebuild)
    assert.deepEqual(asked, [{ rebuild: true }])
    assert.match(p.$('signin-status').textContent, /this terminal's session \(vibe, PID 42\)/)
    assert.ok(p.button('Rebuild anyway', p.$('signin-status')), 'what it would stop is said without a way to go ahead')
    assert.equal(rebuildButtons(p).length, 1, 'two Rebuild now buttons, one of which only says the same again')
  } finally { p.close() }
})

const rebuildButtons = (p) => Array.from(p.$('panel-admin').querySelectorAll('button')).filter((b) => /^Rebuild (now|anyway)$/.test(b.textContent) && !b.hidden && !b.closest('[hidden]'))

test('a sandbox that needs a rebuild for its sign-in is said on the Conversation tab', async () => {
  const { p } = await pageWith({ part: NEEDS_REBUILD })
  try {
    assert.equal(p.$('convo-signin').hidden, false)
    assert.match(p.$('convo-signin-text').textContent, /rebuil/)
  } finally { p.close() }
})

// A check that failed some other way than a refusal (the VM, 2026-12-09: "couldn't verify your sign-in", every prompt failing) was
// kept beside "Signed in": no Sign in, Check now only failing again, the Conversation tab silent. It is a way back in now.
const CHECK_FAILED = { state: 'check-failed', detail: "me@x.org · the last check failed: Claude Code couldn't verify your sign-in", manual: ['do this'] }

test('a check that failed is said on the card, with a way to sign in again', async () => {
  const { p } = await pageWith({ part: CHECK_FAILED })
  try {
    assert.match(agentRow(p).querySelector('.pill').textContent, /check failed/i)
    assert.match(agentRow(p).querySelector('.pill').className, /bad/)
    assert.ok(p.button('Sign in', agentRow(p)), 'no Sign in for a check that failed')
  } finally { p.close() }
})

test('a check that failed is said on the Conversation tab, from what vibe knows, with the way to the card', async () => {
  const { p } = await pageWith({ tab: 'conversation', agentTrial: { state: 'failed', detail: "Claude Code couldn't verify your sign-in" } })
  try {
    assert.equal(p.$('convo-signin').hidden, false)
    assert.match(p.$('convo-signin-text').textContent, /check .*failed/i)
    assert.match(p.$('convo-signin-text').textContent, /couldn't verify your sign-in/)
  } finally { p.close() }
})

test('Check now tries the agent, then reads the card again', async () => {
  const { p } = await pageWith()
  try {
    const before = p.calls.filter((c) => c.path === '/api/signin').length
    p.$('signin-check').click()
    await p.settle()
    assert.equal(p.sent('/api/signin/trial').length, 1, 'no trial run')
    assert.ok(p.calls.filter((c) => c.path === '/api/signin').length > before, 'the card was not read again')
  } finally { p.close() }
})

test('the card has a checkbox, on by default, for trying the agent at each start, and it is kept', async () => {
  const { p, trial } = await pageWith()
  try {
    const box = agentRow(p).querySelector('input[type=checkbox]')
    assert.ok(box, 'no checkbox')
    assert.equal(box.checked, true)
    assert.match(box.closest('label').textContent, /each time vibe starts/i)
    box.click()
    await p.settle()
    assert.deepEqual(p.posted('/api/signin/trial/at-start'), [{ on: false }])
    assert.equal(trial.atStart, false)
  } finally { p.close() }
})

test('a key just stored is tried', async () => {
  const { p } = await pageWith()
  try {
    const input = agentRow(p).querySelector('input[type=password]')
    input.value = 'sk-ant-new'
    p.button('Use this key', agentRow(p)).click()
    await p.settle()
    await p.confirm(true)
    await p.settle()
    assert.equal(p.sent('/api/signin/trial').length, 1, 'the new key was not tried')
  } finally { p.close() }
})

// A key stored on the card reaches the agent with a restart (a sign-in needs a rebuild): what the card says while it waits is of
// the key, not a sign-in, which it said for both (review #208).
test('a key still refused once stored is restarted for, said as the key', async () => {
  const seen = { restarts: [], during: '', last: null }
  const tries = [{ state: 'refused', detail: "Anthropic refused the agent's credentials (401)" }, { state: 'works' }]
  let page = null
  const p = await openPage({
    routes: {
      '/api/state': () => ({ sandbox: 'box', sandboxTabs: true, conversation: true, admin: true, signin: true, signinStart: true, signinKey: true,
        signinTrial: true, agentTrial: seen.last, attention: {} }),
      '/api/admin': () => {
        if (seen.restarts.length && page) seen.during = page.$('signin-status').textContent
        return { state: 'running', info: '', job: { kind: 'restart', running: false } }
      },
      '/api/signin': () => ({ agent: 'claude', docker: { state: 'signed-in', manual: [] }, agentSignIn: SIGNED_IN }),
      '/api/signin/job': { kind: '', lines: [] },
      '/api/signin/trial': (call) => (call.method === 'POST' ? (seen.last = tries.shift() || { state: 'works' }) : { atStart: true, last: seen.last }),
      '/api/signin/apikey': { set: true },
      '/api/signin/restart': (call) => { seen.restarts.push(call.body); return { restarting: true, rebuild: false } },
      '/api/conversation': { events: [], last: 0, running: false },
      '/api/log': { entries: [] },
    },
    storage: { 'vibe-companion-tab': 'admin' },
  })
  page = p
  try {
    await p.settle()
    const input = agentRow(p).querySelector('input[type=password]')
    input.value = 'sk-ant-new'
    p.button('Use this key', agentRow(p)).click()
    await p.settle()
    await p.confirm(true)
    await p.settle()
    assert.deepEqual(seen.restarts, [{}], 'a key still refused is not restarted for')
    assert.match(seen.during, /Restarting the sandbox, so that it uses the new key/)
    assert.doesNotMatch(seen.during, /sign-in/)
  } finally { p.close() }
})

// A failed check, then a turn that answers (which vibe keeps as a check that worked): the Conversation tab's banner goes. It stood
// beside prompts that answered, with nothing but another check to clear it (review #207).
test('a failed check is said on the Conversation tab until a turn answers', async () => {
  const host = { trial: { state: 'failed', detail: "Claude Code couldn't verify your sign-in" } }
  const p = await openPage({
    routes: {
      '/api/state': () => ({ sandbox: 'box', sandboxTabs: true, conversation: true, admin: true, signin: true, signinStart: true,
        signinTrial: true, agentTrial: host.trial, attention: {} }),
      '/api/admin': { state: 'running', info: '' },
      '/api/signin': () => ({ agent: 'claude', docker: { state: 'signed-in', manual: [] }, agentSignIn: SIGNED_IN }),
      '/api/signin/job': { kind: '', lines: [] },
      '/api/signin/trial': () => ({ atStart: true, last: host.trial }),
      '/api/conversation': { events: [], last: 0, running: false },
      '/api/log': { entries: [] },
    },
    storage: { 'vibe-companion-tab': 'conversation' },
  })
  try {
    await p.settle()
    assert.equal(p.$('convo-signin').hidden, false, 'no banner for a failed check')
    host.trial = { state: 'works' }
    await p.poll()
    await p.settle()
    assert.equal(p.$('convo-signin').hidden, true, 'the banner stays once the agent has answered')
  } finally { p.close() }
})

// claude auth status says signed in (a key is set): the trial in the page's state is what knows better.
test("a refusal found at start is said on the Conversation tab, though the card's reading says signed in", async () => {
  const { p } = await pageWith({ tab: 'conversation', part: SIGNED_IN, agentTrial: { state: 'refused', detail: "Anthropic refused the agent's credentials (401)" } })
  try {
    assert.equal(p.$('convo-signin').hidden, false)
    assert.match(p.$('convo-signin-text').textContent, /refused/)
  } finally { p.close() }
})

test('a trial that worked says nothing on the Conversation tab', async () => {
  const { p } = await pageWith({ tab: 'conversation', agentTrial: { state: 'works' } })
  try {
    assert.equal(p.$('convo-signin').hidden, true)
  } finally { p.close() }
})

// signingInThen is signingIn with a host that answers a restart as restart says, and tries as found (in turn, per try).
async function signingInThen({ restart, found, job = { kind: 'restart', running: false }, adminAnswer, before, signIn = REFUSED }) {
  const host = { job: { kind: '', running: false, done: false, ok: false, lines: [] }, tries: 0, restarts: [], signIn: REFUSED }
  const p = await openPage({
    before,
    routes: {
      '/api/state': () => ({ sandbox: 'box', sandboxTabs: true, conversation: true, admin: true, signin: true, signinStart: true,
        signinTrial: true, agentTrial: { state: 'refused', detail: 'refused' }, attention: {} }),
      // What the card says while the restart (or rebuild) is waited for is kept, as the user would see it then.
      '/api/admin': () => {
        if (host.restarts.length && host.page) host.duringJob = host.page.$('signin-status').textContent
        if (adminAnswer && host.restarts.length) return adminAnswer()
        return { state: 'running', info: '', job }
      },
      '/api/signin': () => ({ agent: 'claude', docker: { state: 'signed-in', manual: [] }, agentSignIn: host.signIn }),
      '/api/signin/start': (call) => { host.job = { kind: call.body.kind, running: true, done: false, ok: false, lines: [] }; return host.job },
      '/api/signin/job': () => host.job,
      '/api/signin/trial': (call) => (call.method === 'POST' ? found[Math.min(host.tries++, found.length - 1)] : { atStart: true, last: null }),
      '/api/signin/restart': (call) => { host.restarts.push(call.body); return restart(call.body) },
      '/api/conversation': { events: [], last: 0, running: false },
      '/api/log': { entries: [] },
    },
    storage: { 'vibe-companion-tab': 'admin' },
  })
  host.page = p
  await p.settle()
  await p.click(p.button('Sign in', p.$('signin-agent')))
  host.job = { kind: 'agent', running: false, done: true, ok: true, lines: [] }
  host.signIn = signIn
  await p.every('pollSignInJob')
  await p.settle()
  p.host = host
  return p
}

const REFUSED_TRY = { state: 'refused', detail: "Anthropic refused the agent's credentials (401)" }

// A sign-in that ends needing a rebuild offers it below the card, saying what it would stop; the card read after it says Needs a
// rebuild too. Both showed a Rebuild now (seen 2026-12-09): the card's only said what was said already, and seemed to do nothing.
test('a rebuild offered below the card is the only Rebuild now, though the card reads Needs a rebuild', async () => {
  const p = await signingInThen({
    restart: (body) => (body.anyway ? { restarting: true, rebuild: true } : { status: 409, body: { error: 'busy', busy: ['a shell in the sandbox (vibe -c, PID 8336)'], rebuild: true } }),
    found: [REFUSED_TRY],
    signIn: NEEDS_REBUILD,
  })
  try {
    assert.ok(p.button('Rebuild anyway', p.$('signin-status')), 'no Rebuild now below the card')
    assert.match(p.$('signin-agent').textContent, /Needs a rebuild/)
    assert.equal(rebuildButtons(p).length, 1, 'two Rebuild now buttons')
    const offer = p.button('Rebuild anyway', p.$('signin-status'))
    assert.ok(!offer.classList.contains('small'), "the offer's button is smaller than the card's others")
    assert.ok(offer.closest('.bar'), "the offer's button is in the line of text, not on a line of its own as the card's others")
  } finally { p.close() }
})

// A sandbox keeps the credential it started with (the user: signed in on the card, still refused until the sandbox was stopped
// and started): one still refused after a sign-in is restarted, and tried again.
test('a sign-in still refused restarts the sandbox, then tries again and goes on', async () => {
  const p = await signingInThen({ restart: () => ({ restarting: true }), found: [REFUSED_TRY, { state: 'works' }] })
  try {
    assert.deepEqual(p.host.restarts, [{ signedIn: true }])
    assert.equal(p.sent('/api/signin/trial').length, 2, 'not tried again after the restart')
    assert.equal(p.$('panel-conversation').hidden, false)
  } finally { p.close() }
})

// A sign-in's credential reaches the agent only once its sandbox is restarted (or rebuilt, for one made for an API key), and a
// sandbox still on the old one doesn't always say 401: a sandbox made for an API key, signed in on the card, answered that
// Claude Code couldn't verify the sign-in to load the organisation's settings, a check that "failed". After a sign-in, anything
// but an answer goes on to the restart, where the host chooses a rebuild; it stopped there instead, the card saying "Signed in".
test('a sign-in whose check fails, not refused, still goes on to the restart, and a rebuild that would stop something waits', async () => {
  const p = await signingInThen({
    restart: (body) => (body.anyway ? { restarting: true, rebuild: true } : { status: 409, body: { error: 'busy', busy: ["this terminal's session (vibe, PID 42)"], rebuild: true } }),
    found: [{ state: 'failed', detail: "Claude Code couldn't verify your sign-in with Anthropic yet" }, { state: 'works' }],
  })
  try {
    assert.deepEqual(p.host.restarts, [{ signedIn: true }])
    assert.match(p.$('signin-status').textContent, /this terminal's session \(vibe, PID 42\)/)
    assert.ok(p.button('Rebuild anyway', p.$('signin-status')), 'no Rebuild now')
    assert.doesNotMatch(p.$('signin-status').textContent, /refuses/, 'a check that failed is said as a refusal')
    assert.match(p.$('signin-status').textContent, /isn't using the new sign-in yet/)
  } finally { p.close() }
})

test('a restart that would stop something says what, and waits for Restart anyway', async () => {
  const p = await signingInThen({
    restart: (body) => (body.anyway ? { restarting: true } : { status: 409, body: { error: 'restarting the sandbox would stop what is running in it', busy: ['a terminal session (vibe, PID 42)'] } }),
    found: [REFUSED_TRY, { state: 'works' }],
  })
  try {
    assert.match(p.$('signin-status').textContent, /a terminal session \(vibe, PID 42\)/)
    const now = p.button('Restart anyway', p.$('signin-status'))
    assert.ok(now, 'no Restart anyway')
    now.click()
    await p.settle()
    assert.deepEqual(p.host.restarts, [{ signedIn: true }, { signedIn: true, anyway: true }])
    assert.equal(p.$('panel-conversation').hidden, false)
  } finally { p.close() }
})

// A sign-in reaches the agent only once its sandbox is rebuilt (a restart after one never mended it, on a Windows VM, 2026-12-09):
// the host rebuilds it, and the card says so, and why, while it does.
test('a sign-in the host answers with a rebuild says so while it runs, then goes on', async () => {
  const p = await signingInThen({ restart: () => ({ restarting: true, rebuild: true }), found: [REFUSED_TRY, { state: 'works' }] })
  try {
    assert.match(p.host.duringJob || '', /Rebuilding the sandbox/)
    assert.match(p.host.duringJob, /takes up a new sign-in when it is rebuilt/)
    assert.equal(p.sent('/api/signin/trial').length, 2, 'not tried again after the rebuild')
    assert.equal(p.$('panel-conversation').hidden, false)
  } finally { p.close() }
})

test('a rebuild that would stop something says it is a rebuild, why, and waits for Rebuild anyway', async () => {
  const p = await signingInThen({
    restart: (body) => (body.anyway ? { restarting: true, rebuild: true } : { status: 409, body: { error: 'busy', busy: ['a terminal session (vibe, PID 42)'], rebuild: true } }),
    found: [REFUSED_TRY, { state: 'works' }],
  })
  try {
    const said = p.$('signin-status').textContent
    assert.match(said, /takes up a new sign-in when it is rebuilt/)
    assert.match(said, /rebuil/i)
    assert.match(said, /a terminal session \(vibe, PID 42\)/)
    const now = p.button('Rebuild anyway', p.$('signin-status'))
    assert.ok(now, 'no Rebuild now')
    now.click()
    await p.settle()
    assert.deepEqual(p.host.restarts, [{ signedIn: true }, { signedIn: true, anyway: true }])
    assert.equal(p.$('panel-conversation').hidden, false)
  } finally { p.close() }
})

// A restart that didn't do (a sandbox's credential mode vibe couldn't read, or another way a sandbox holds on to its credential)
// leaves a way on: a rebuild, offered with why, rather than only words.
test('still refused after a restart, a rebuild is offered, and asked for outright', async () => {
  const p = await signingInThen({ restart: (body) => ({ restarting: true, rebuild: !!body.rebuild }), found: [REFUSED_TRY, REFUSED_TRY, { state: 'works' }] })
  try {
    const now = p.button('Rebuild now', p.$('signin-status'))
    assert.ok(now, 'no Rebuild now after a restart that did not do')
    assert.match(p.$('signin-status').textContent, /memories/)
    now.click()
    await p.settle()
    assert.deepEqual(p.host.restarts, [{ signedIn: true }, { signedIn: true, rebuild: true }])
    assert.equal(p.$('panel-conversation').hidden, false)
  } finally { p.close() }
})

// A sign-in is tried at once: the last trial's refusal would otherwise stand, and the page went on to the
// conversation saying "Signed in" with the refusal still above it (the user, a key in sbx still refused after signing in).
async function signingIn(found) {
  const host = { job: { kind: '', running: false, done: false, ok: false, lines: [] } }
  const p = await openPage({
    routes: {
      '/api/state': () => ({ sandbox: 'box', sandboxTabs: true, conversation: true, admin: true, signin: true, signinStart: true,
        signinTrial: true, agentTrial: { state: 'refused', detail: 'refused' }, attention: {} }),
      '/api/admin': { state: 'running', info: '' },
      '/api/signin': () => ({ agent: 'claude', docker: { state: 'signed-in', manual: [] }, agentSignIn: REFUSED }),
      '/api/signin/start': (call) => { host.job = { kind: call.body.kind, running: true, done: false, ok: false, lines: [] }; return host.job },
      '/api/signin/job': () => host.job,
      '/api/signin/trial': (call) => (call.method === 'POST' ? found : { atStart: true, last: null }),
      '/api/conversation': { events: [], last: 0, running: false },
      '/api/log': { entries: [] },
    },
    storage: { 'vibe-companion-tab': 'admin' },
  })
  await p.settle()
  await p.click(p.button('Sign in', p.$('signin-agent')))
  host.job = { kind: 'agent', running: false, done: true, ok: true, lines: [] }
  await p.every('pollSignInJob')
  await p.settle()
  return p
}

// Still refused once the sandbox has restarted (its host here takes the restart): the page stays on the card, and says why.
test('a sign-in that leaves the agent refused, after a restart too, is said, and the page stays on the card', async () => {
  const p = await signingIn({ state: 'refused', detail: "Anthropic refused the agent's credentials (401)" })
  try {
    assert.equal(p.sent('/api/signin/trial').length, 2, 'not tried after the sign-in and again after the restart')
    assert.equal(p.$('panel-admin').hidden, false, 'moved to the conversation, though still refused')
    assert.doesNotMatch(p.$('toast').textContent, /You can prompt the agent now/)
    assert.match(p.$('signin-status').textContent, /still refuses the agent/)
    assert.match(p.$('signin-status').textContent, /sbx secret rm anthropic -f/)
  } finally { p.close() }
})

test('a sign-in that works goes on to the conversation, as before', async () => {
  const p = await signingIn({ state: 'works' })
  try {
    assert.equal(p.sent('/api/signin/trial').length, 1)
    assert.equal(p.$('panel-conversation').hidden, false)
    assert.match(p.$('toast').textContent, /signed in/i)
  } finally { p.close() }
})

// The card is read when the page opens, often before the start's trial has answered (it takes seconds): the trial's answer,
// in the page's state, has the card read again, so it doesn't go on saying "Signed in" while the Conversation tab warns (the
// user, a rubbish key set and the sandbox restarted).
test('a trial that answers after the card was read has the card read again', async () => {
  const host = { trial: null, part: SIGNED_IN }
  const p = await openPage({
    routes: {
      '/api/state': () => ({ sandbox: 'box', sandboxTabs: true, conversation: true, admin: true, signin: true, signinStart: true,
        signinTrial: true, agentTrial: host.trial, attention: {} }),
      '/api/admin': { state: 'running', info: '' },
      '/api/signin': () => ({ agent: 'claude', docker: { state: 'signed-in', manual: [] }, agentSignIn: host.part }),
      '/api/signin/job': { kind: '', lines: [] },
      '/api/signin/trial': (call) => (call.method === 'POST' ? host.trial : { atStart: true, last: host.trial }),
      '/api/conversation': { events: [], last: 0, running: false },
      '/api/log': { entries: [] },
    },
    storage: { 'vibe-companion-tab': 'admin' },
  })
  try {
    await p.settle()
    assert.match(agentRow(p).querySelector('.pill').textContent, /signed in/i)
    host.trial = { state: 'refused', detail: "Anthropic refused the agent's credentials (401)" }
    host.part = REFUSED
    await p.every('tick')
    await p.settle()
    assert.match(agentRow(p).querySelector('.pill').textContent, /refused/i)
    const asked = p.calls.filter((c) => c.path === '/api/signin').length
    await p.every('tick')
    await p.settle()
    assert.equal(p.calls.filter((c) => c.path === '/api/signin').length, asked, 'read again with no new trial: each read asks sbx')
  } finally { p.close() }
})

// While the start's trial runs, the card says Checking…, not what claude auth status said before it: then its answer.
test('the card says Checking… while a trial runs, then what it found', async () => {
  const host = { trial: { state: 'checking' }, part: { state: 'checking', detail: 'trying the agent with a tiny prompt…', manual: [] } }
  const p = await openPage({
    routes: {
      '/api/state': () => ({ sandbox: 'box', sandboxTabs: true, conversation: true, admin: true, signin: true, signinStart: true,
        signinTrial: true, agentTrial: host.trial, attention: {} }),
      '/api/admin': { state: 'running', info: '' },
      '/api/signin': () => ({ agent: 'claude', docker: { state: 'signed-in', manual: [] }, agentSignIn: host.part }),
      '/api/signin/job': { kind: '', lines: [] },
      '/api/signin/trial': () => ({ atStart: true, last: host.trial }),
      '/api/conversation': { events: [], last: 0, running: false },
      '/api/log': { entries: [] },
    },
    storage: { 'vibe-companion-tab': 'admin' },
  })
  try {
    await p.settle()
    assert.match(agentRow(p).querySelector('.pill').textContent, /checking/i)
    assert.equal(p.$('convo-signin').hidden, true, 'a trial under way is no warning')
    host.trial = { state: 'refused', detail: 'refused' }
    host.part = REFUSED
    await p.every('tick')
    await p.settle()
    assert.match(agentRow(p).querySelector('.pill').textContent, /refused/i)
  } finally { p.close() }
})

// The card's first read takes seconds (it asks sbx): a trial answer that comes while it is under way is read again once it
// ends, not dropped, or the card goes on saying what was so before it (the user: Signed in, while the Conversation tab warned).
test('a trial answer that comes while the card is being read is read again after', async () => {
  const host = { trial: null, part: SIGNED_IN, hold: null }
  const p = await openPage({
    routes: {
      '/api/state': () => ({ sandbox: 'box', sandboxTabs: true, conversation: true, admin: true, signin: true, signinStart: true,
        signinTrial: true, agentTrial: host.trial, attention: {} }),
      '/api/admin': { state: 'running', info: '' },
      // The answer is what was so as the read began; a held one comes when the test lets it, as sbx's take seconds.
      '/api/signin': () => {
        const answer = { agent: 'claude', docker: { state: 'signed-in', manual: [] }, agentSignIn: host.part }
        return host.hold ? host.hold.then(() => answer) : answer
      },
      '/api/signin/job': { kind: '', lines: [] },
      '/api/signin/trial': () => ({ atStart: true, last: host.trial }),
      '/api/conversation': { events: [], last: 0, running: false },
      '/api/log': { entries: [] },
    },
    storage: { 'vibe-companion-tab': 'admin' },
  })
  try {
    await p.settle()
    let release
    host.hold = new Promise((resolve) => { release = resolve })
    p.$('signin-check').click()
    for (let i = 0; i < 10; i++) await new Promise((resolve) => setImmediate(resolve))
    // The trial answers while that read is under way: the poll brings it.
    host.trial = { state: 'refused', detail: 'refused' }
    host.part = REFUSED
    host.hold = null
    await p.kick('tick')
    release()
    await p.settle()
    assert.match(agentRow(p).querySelector('.pill').textContent, /refused/i)
  } finally { p.close() }
})

// A restart that failed is said as such, not as Anthropic refusing the agent: the check after it would be of a sandbox that
// isn't running (review #184).
test('a restart for a sign-in that fails says so, not that Anthropic still refuses', async () => {
  const p = await signingInThen({ restart: () => ({ restarting: true }), found: [REFUSED_TRY, REFUSED_TRY],
    job: { kind: 'restart', running: false, error: "sandbox 'box' didn't start" } })
  try {
    const said = p.$('signin-status').textContent
    assert.match(said, /restart failed/i)
    assert.match(said, /didn't start/)
    assert.doesNotMatch(said, /still refuses/)
  } finally { p.close() }
})

// After a restart, "still refuses" is said only of a refusal: a check that found no sign-in, or couldn't tell, says that.
test('a check after a restart that finds no sign-in says so, not that Anthropic refuses', async () => {
  const p = await signingInThen({ restart: () => ({ restarting: true }),
    found: [REFUSED_TRY, { state: 'signed-out', detail: "the agent isn't signed in" }] })
  try {
    const said = p.$('signin-status').textContent
    assert.doesNotMatch(said, /still refuses/)
    assert.match(said, /isn't signed in/)
  } finally { p.close() }
})

// A sandbox can still fail after the restart a sign-in leads to, in a way that isn't a refusal (the VM, 2026-12-09: a sandbox
// made under a sign-in, then a key, then a sign-in again: "couldn't verify your sign-in" after the restart, mended only by a
// rebuild, as in every such run that day). It said Check now tries again, which only failed again: a rebuild is offered now.
test('a check that still fails after a restart, not refused, offers a rebuild, saying what it found', async () => {
  const failed = { state: 'failed', detail: "Claude Code couldn't verify your sign-in with Anthropic yet" }
  const p = await signingInThen({ restart: (body) => ({ restarting: true, rebuild: !!body.rebuild }), found: [failed, failed, { state: 'works' }] })
  try {
    const said = p.$('signin-status').textContent
    assert.doesNotMatch(said, /still refuses/)
    assert.match(said, /couldn't verify your sign-in/)
    const now = p.button('Rebuild now', p.$('signin-status'))
    assert.ok(now, 'no Rebuild now after a restart that did not do')
    now.click()
    await p.settle()
    assert.deepEqual(p.host.restarts, [{ signedIn: true }, { signedIn: true, rebuild: true }])
  } finally { p.close() }
})

// A rebuild after a restart that didn't mend the agent isn't of a sandbox made for an API key (the VM, 2026-12-09: a sandbox of
// mode none): what it would stop, and the rebuild itself, are said without claiming it was.
test('a rebuild asked for after a restart that did not do is not said to be of a sandbox made for an API key', async () => {
  const failed = { state: 'failed', detail: "Claude Code couldn't verify your sign-in with Anthropic yet" }
  const p = await signingInThen({
    restart: (body) => (body.rebuild && !body.anyway ? { status: 409, body: { error: 'busy', busy: ["this terminal's session (vibe, PID 3112)"], rebuild: true } } : { restarting: true, rebuild: !!body.rebuild }),
    found: [failed, failed, { state: 'works' }],
  })
  try {
    await p.click(p.button('Rebuild now', p.$('signin-status')))
    const busy = p.$('signin-status').textContent
    assert.match(busy, /this terminal's session/)
    assert.doesNotMatch(busy, /made while sbx held an API key/)
    await p.click(p.button('Rebuild anyway', p.$('signin-status')))
    assert.doesNotMatch(p.host.duringJob || '', /made while sbx held an API key/)
    assert.match(p.host.duringJob || '', /Rebuilding the sandbox/)
  } finally { p.close() }
})

// A check under way (Check now's, or the start-up's) keeps Check now off: the card read the poll starts on seeing "checking"
// no longer turns it back on, and isn't made at all for "checking", which says nothing new of sbx (review #187).
test('while a check runs, Check now stays off, and the poll reads the card no more', async () => {
  let release
  const held = new Promise((resolve) => { release = resolve })
  const host = { trial: null }
  const p = await openPage({
    routes: {
      '/api/state': () => ({ sandbox: 'box', sandboxTabs: true, conversation: true, admin: true, signin: true, signinStart: true,
        signinTrial: true, agentTrial: host.trial, attention: {} }),
      '/api/admin': { state: 'running', info: '' },
      '/api/signin': () => ({ agent: 'claude', docker: { state: 'signed-in', manual: [] }, agentSignIn: SIGNED_IN }),
      '/api/signin/job': { kind: '', lines: [] },
      '/api/signin/trial': (call) => (call.method === 'POST' ? held.then(() => ({ state: 'works' })) : { atStart: true, last: host.trial }),
      '/api/conversation': { events: [], last: 0, running: false },
      '/api/log': { entries: [] },
    },
    storage: { 'vibe-companion-tab': 'admin' },
  })
  try {
    await p.settle()
    const reads = () => p.calls.filter((c) => c.path === '/api/signin').length
    p.$('signin-check').click()
    for (let i = 0; i < 10; i++) await new Promise((resolve) => setImmediate(resolve))
    const before = reads()
    host.trial = { state: 'checking' }
    await p.kick('tick')
    for (let i = 0; i < 10; i++) await new Promise((resolve) => setImmediate(resolve))
    assert.equal(reads(), before, 'the card was read again for "checking"')
    assert.equal(p.$('signin-check').disabled, true, 'Check now was turned back on while the check ran')
    host.trial = { state: 'works' }
    release()
    await p.settle()
    assert.equal(p.$('signin-check').disabled, false)
  } finally { release(); p.close() }
})

// A check the host never answered (the network, a timeout) is said, and Check now is on again, rather than "Trying the agent…"
// shown for good.
test('a check the host never answers is said, and Check now comes back', async () => {
  const p = await openPage({
    routes: {
      '/api/state': () => ({ sandbox: 'box', sandboxTabs: true, conversation: true, admin: true, signin: true, signinStart: true,
        signinTrial: true, agentTrial: null, attention: {} }),
      '/api/admin': { state: 'running', info: '' },
      '/api/signin': () => ({ agent: 'claude', docker: { state: 'signed-in', manual: [] }, agentSignIn: SIGNED_IN }),
      '/api/signin/job': { kind: '', lines: [] },
      '/api/signin/trial': (call) => (call.method === 'POST' ? Promise.reject(new Error('the network went away')) : { atStart: true, last: null }),
      '/api/conversation': { events: [], last: 0, running: false },
      '/api/log': { entries: [] },
    },
    storage: { 'vibe-companion-tab': 'admin' },
  })
  try {
    await p.settle()
    p.$('signin-check').click()
    await p.settle()
    assert.match(p.$('signin-status').textContent, /network went away/)
    assert.equal(p.$('signin-check').disabled, false)
  } finally { p.close() }
})

// A check while the agent is being signed in, or while the sandbox is restarted or rebuilt, can only find what is about to
// change: Check now is off then (the user, in the Windows VM: it stayed on through the sign-in and the rebuild).
async function pageDuring({ signInJob = { kind: '', lines: [] }, adminJob = null }) {
  const p = await openPage({
    routes: {
      '/api/state': () => ({ sandbox: 'box', sandboxTabs: true, conversation: true, admin: true, signin: true, signinStart: true,
        signinTrial: true, agentTrial: { state: 'works' }, attention: {} }),
      '/api/admin': () => ({ state: 'running', info: '', status: { exists: true, running: true, profile: 'p' }, job: adminJob }),
      '/api/signin': () => ({ agent: 'claude', docker: { state: 'signed-in', manual: [] }, agentSignIn: SIGNED_IN }),
      '/api/signin/job': () => signInJob,
      '/api/signin/trial': { atStart: true, last: { state: 'works' } },
      '/api/conversation': { events: [], last: 0, running: false },
      '/api/log': { entries: [] },
    },
    storage: { 'vibe-companion-tab': 'admin' },
  })
  await p.settle()
  return p
}

test('Check now is off while the agent is being signed in', async () => {
  const p = await pageDuring({ signInJob: { kind: 'agent', running: true, done: false, ok: false, lines: ['Open this address…'] } })
  try {
    await p.every('pollSignInJob')
    await p.settle()
    assert.equal(p.$('signin-check').disabled, true)
  } finally { p.close() }
})

test('Check now is off while the sandbox is rebuilt or restarted', async () => {
  const p = await pageDuring({ adminJob: { kind: 'reinit', running: true, lines: ['rebuilding…'] } })
  try {
    await p.poll()
    await p.settle()
    assert.equal(p.$('signin-check').disabled, true)
  } finally { p.close() }
})

test('Check now is off while the sandbox is restarted from the Admin tab', async () => {
  const p = await pageDuring({ adminJob: { kind: 'restart', running: true, lines: ['restarting…'] } })
  try {
    await p.poll()
    await p.settle()
    assert.equal(p.$('signin-check').disabled, true)
  } finally { p.close() }
})

test('Check now is on when nothing is under way', async () => {
  const p = await pageDuring({})
  try {
    assert.equal(p.$('signin-check').disabled, false)
  } finally { p.close() }
})

// The answer Check now brings is the page's already: the poll after it, finding the same answer in the state, doesn't read the
// card again, each read being several sbx calls (review #197).
test('Check now reads the card once, and the poll after it not again', async () => {
  const host = { trial: { state: 'refused', detail: 'refused' } }
  const p = await openPage({
    routes: {
      '/api/state': () => ({ sandbox: 'box', sandboxTabs: true, conversation: true, admin: true, signin: true, signinStart: true,
        signinTrial: true, agentTrial: host.trial, attention: {} }),
      '/api/admin': { state: 'running', info: '' },
      '/api/signin': () => ({ agent: 'claude', docker: { state: 'signed-in', manual: [] }, agentSignIn: SIGNED_IN }),
      '/api/signin/job': { kind: '', lines: [] },
      '/api/signin/trial': (call) => {
        if (call.method === 'POST') host.trial = { state: 'works' }
        return call.method === 'POST' ? host.trial : { atStart: true, last: host.trial }
      },
      '/api/conversation': { events: [], last: 0, running: false },
      '/api/log': { entries: [] },
    },
    storage: { 'vibe-companion-tab': 'admin' },
  })
  try {
    await p.settle()
    const reads = () => p.calls.filter((c) => c.path === '/api/signin').length
    const before = reads()
    p.$('signin-check').click()
    await p.settle()
    await p.poll()
    await p.settle()
    assert.equal(reads() - before, 1, 'the card was read again for an answer the page already had')
  } finally { p.close() }
})

// A host that stops answering while the sandbox is restarted for a sign-in isn't waited on for ever: after a minute of no
// answer, the card says so, and Check now is on again (review #198). The page's timers run at once here.
test('a restart the host stops answering about is given up on, and said', async () => {
  const p = await signingInThen({
    restart: () => ({ restarting: true }),
    found: [REFUSED_TRY, REFUSED_TRY],
    adminAnswer: () => ({ status: 503, body: { error: 'the host is busy' } }),
    // The page's wait between looks at the job (1.5 s) runs at once here, so a minute of no answer passes in an instant.
    before: (w) => { const at = w.setTimeout.bind(w); w.setTimeout = (fn, ms) => at(fn, ms === 1500 ? 0 : ms) },
  })
  try {
    // Each of the forty looks takes a turn of the timers (1 ms at least): waited for by what it comes to, up to 5 s.
    for (const until = Date.now() + 5000; Date.now() < until && !/stopped answering/.test(p.$('signin-status').textContent);) {
      await new Promise((resolve) => setTimeout(resolve, 5))
    }
    assert.match(p.$('signin-status').textContent, /stopped answering/)
    await p.settle()
    assert.equal(p.$('signin-check').disabled, false, 'Check now stayed off')
  } finally { p.close() }
})
