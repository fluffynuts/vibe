// A rebuild whose create failed (twice: vibe tries once more itself) leaves no sandbox. The page offers to try again, once, where
// it says the rebuild failed: on the Admin tab's Last action card, and on the sign-in card for a rebuild after a sign-in. After a
// try that fails too, it says how to look further instead of offering another: a create that fails the same way twice will again.
'use strict'
const test = require('node:test')
const assert = require('node:assert/strict')
const { openPage } = require('./page.js')

const FAILED = "sbx failed again creating sandbox 'box' (Docker couldn't unpack the agent's image)"

// adminPage is the Admin tab after a rebuild that ended as job says, with the sandbox there or not (exists), or as status says
// (host.status, which a test can change between polls).
async function adminPage(job, exists, status = null) {
  const host = { done: [], status: status || { exists, running: false, profile: 'p', commands: {} } }
  const p = await openPage({
    routes: {
      '/api/state': { sandbox: 'box', sandboxTabs: true, conversation: true, admin: true, attention: {} },
      '/api/conversation': { events: [], last: 0, running: false },
      '/api/admin': () => ({ status: host.status, job, upgrades: {} }),
      '/api/admin/do': (call) => { host.done.push(call.body); return { ok: true } },
      '/api/log': { entries: [] },
    },
    storage: { 'vibe-companion-tab': 'admin' },
  })
  await p.poll()
  return Object.assign(p, { host })
}

const failedRebuild = (more) => Object.assign({ kind: 'reinit', running: false, lines: ['removing sandbox', 'sbx failed'], error: FAILED, started: 1, ended: 2 }, more)

test('a rebuild that failed and left no sandbox offers Try again on its card, which rebuilds it once more at once', async () => {
  const p = await adminPage(failedRebuild(), false)
  try {
    const again = p.$('admin-job-again')
    assert.equal(again.hidden, false)
    assert.match(again.textContent, /there is none now/)
    await p.click(p.button('Try again', again))
    assert.deepEqual(p.host.done, [{ kind: 'reinit', again: true }], 'rebuilt, said to be the try again, without asking: there is nothing left to lose')
  } finally { p.close() }
})

test('a try again that failed too offers no other, and says how to look further', async () => {
  const p = await adminPage(failedRebuild({ again: true }), false)
  try {
    const again = p.$('admin-job-again')
    assert.equal(again.hidden, false)
    assert.equal(p.button('Try again', again), undefined)
    assert.match(again.textContent, /sbx ls/)
    assert.match(again.textContent, /kit/)
  } finally { p.close() }
})

test('a rebuild that failed with the sandbox still there, or one cancelled, offers no Try again', async () => {
  for (const [job, exists] of [[failedRebuild(), true], [failedRebuild({ error: '', cancelled: true }), false]]) {
    const p = await adminPage(job, exists)
    try { assert.equal(p.$('admin-job-again').hidden, true, JSON.stringify(job)) } finally { p.close() }
  }
})

// SBX_STUCK is the status when sbx didn't answer: vibe can't tell whether the sandbox is there, and says exists false.
const SBX_STUCK = "sbx didn't answer within 20s, so the sandbox's state is unknown — 'sbx ls' in a terminal shows whether sbx itself is stuck"
// KIT_BROKEN is a status error from before sbx is asked: exists is false only because nobody asked.
const KIT_BROKEN = "profile 'p': reading its kit: kit.yaml: line 3: mapping values are not allowed here"
const SBX_STUCK_STATUS = { error: SBX_STUCK, sbxUnknown: true }
const KIT_BROKEN_STATUS = { error: KIT_BROKEN }

test("a rebuild that failed while sbx isn't answering offers no Try again, says vibe can't tell, and offers it once sbx says there's no sandbox", async () => {
  const p = await adminPage(failedRebuild(), false, { exists: false, running: false, profile: 'p', commands: {}, error: SBX_STUCK, sbxUnknown: true })
  try {
    const again = p.$('admin-job-again')
    assert.equal(again.hidden, false)
    assert.equal(p.button('Try again', again), undefined, 'offered while vibe can\'t tell whether the sandbox is there')
    assert.match(again.textContent, /can't tell whether the sandbox is there/)
    assert.doesNotMatch(again.textContent, /there is none now/)
    p.host.status = { exists: false, running: false, profile: 'p', commands: {} }
    await p.poll()
    assert.match(again.textContent, /there is none now/)
    assert.ok(p.button('Try again', again), 'not offered once sbx said there is no sandbox')
  } finally { p.close() }
})

// signingInRebuild is the sign-in card, after a sign-in, with a host whose rebuild for it ends as jobs says, in turn; with
// after, the status after it has an error: sbx not answering (SBX_STUCK_STATUS), or another (KIT_BROKEN_STATUS).
async function signingInRebuild(jobs, after = null) {
  const host = { restarts: [], signInJob: { kind: '', running: false, done: false, ok: false, lines: [] } }
  const p = await openPage({
    routes: {
      '/api/state': () => ({ sandbox: 'box', sandboxTabs: true, conversation: true, admin: true, signin: true, signinStart: true,
        signinTrial: true, agentTrial: { state: 'refused', detail: 'refused' }, attention: {} }),
      '/api/admin': () => ({ status: { exists: !host.restarts.length && !after, running: false, profile: 'p', commands: {}, ...(after && host.restarts.length ? after : {}) },
        job: host.restarts.length ? jobs[host.restarts.length - 1] : null, upgrades: {} }),
      '/api/signin': () => ({ agent: 'claude', docker: { state: 'signed-in', manual: [] }, agentSignIn: { state: 'refused', detail: 'refused', manual: [] } }),
      '/api/signin/start': (call) => { host.signInJob = { kind: call.body.kind, running: true, done: false, ok: false, lines: [] }; return host.signInJob },
      '/api/signin/job': () => host.signInJob,
      '/api/signin/trial': (call) => (call.method === 'POST' ? { state: 'refused', detail: 'refused' } : { atStart: true, last: null }),
      '/api/signin/restart': (call) => { host.restarts.push(call.body); return { restarting: true, rebuild: true } },
      '/api/conversation': { events: [], last: 0, running: false },
      '/api/log': { entries: [] },
    },
    storage: { 'vibe-companion-tab': 'admin' },
  })
  await p.settle()
  await p.click(p.button('Sign in', p.$('signin-agent')))
  host.signInJob = { kind: 'agent', running: false, done: true, ok: true, lines: [] }
  await p.every('pollSignInJob')
  await p.settle()
  return Object.assign(p, { host })
}

test("a sign-in's rebuild that left no sandbox offers Try again below the card, once", async () => {
  const p = await signingInRebuild([failedRebuild({ forSignIn: true }), failedRebuild({ forSignIn: true, again: true })])
  try {
    assert.deepEqual(p.host.restarts, [{ signedIn: true }])
    const status = p.$('signin-status')
    assert.match(status.textContent, /there is none now/)
    await p.click(p.button('Try again', status))
    await p.settle()
    assert.deepEqual(p.host.restarts, [{ signedIn: true }, { signedIn: true, rebuild: true, anyway: true, again: true }])
    assert.equal(p.button('Try again', status), undefined, 'offered a third try')
    assert.match(status.textContent, /sbx ls/)
  } finally { p.close() }
})

test("a sign-in's rebuild that failed while sbx isn't answering offers no Try again, and says where it will be", async () => {
  const p = await signingInRebuild([failedRebuild({ forSignIn: true })], SBX_STUCK_STATUS)
  try {
    const status = p.$('signin-status')
    assert.equal(p.button('Try again', status), undefined)
    assert.match(status.textContent, /can't tell whether the sandbox is there/)
    assert.match(status.textContent, /Admin tab/)
    assert.doesNotMatch(status.textContent, /there is none now/)
  } finally { p.close() }
})

test("a rebuild that failed with an error that isn't sbx's says that error, and nothing of sbx", async () => {
  const p = await adminPage(failedRebuild(), false, { exists: false, running: false, profile: 'p', commands: {}, error: KIT_BROKEN })
  try {
    assert.equal(p.$('admin-job-again').hidden, true, 'offered Try again, or said vibe can\'t tell, for a broken kit')
    assert.equal(p.$('admin-error').hidden, false)
    assert.equal(p.$('admin-error').textContent, KIT_BROKEN)
  } finally { p.close() }
})

test("a sign-in's rebuild that failed with an error that isn't sbx's offers no Try again, and doesn't blame sbx", async () => {
  const p = await signingInRebuild([failedRebuild({ forSignIn: true })], KIT_BROKEN_STATUS)
  try {
    const status = p.$('signin-status')
    assert.equal(p.button('Try again', status), undefined)
    assert.doesNotMatch(status.textContent, /sbx isn't answering|can't tell whether the sandbox is there/)
    assert.match(status.textContent, /The rebuild failed: /)
    assert.match(status.textContent, /Admin tab/)
  } finally { p.close() }
})
