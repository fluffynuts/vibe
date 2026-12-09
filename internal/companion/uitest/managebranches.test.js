// The branch each sandbox's folder has checked out, on its row of the Profiles tab: read when the tab is shown (and when its
// sandboxes change), never on the tab's poll, as the host reads every folder for it.
'use strict'
const test = require('node:test')
const assert = require('node:assert/strict')
const { openPage } = require('./page.js')

const sandbox = (name, folder, flags = []) => ({ id: 'sandbox:' + name, name, folder, flags, actions: [] })
const inventory = (sandboxes) => ({ profiles: [{ id: 'profile:p', name: 'p', features: [], flags: [], actions: [], sandboxes }], unknown: [] })

async function profilesPage(branches, tab = 'manage') {
  const host = { asked: 0, sandboxes: [sandbox('box', '~/code/box'), sandbox('loose', '~/code/loose'), sandbox('plain', '~/notes'), sandbox('old', '~/gone', ['folder gone'])] }
  const p = await openPage({
    routes: {
      '/api/state': { sandbox: 'box', sandboxTabs: true, conversation: true, manage: true, attention: {} },
      '/api/conversation': { events: [], last: 0, running: false },
      '/api/manage': () => ({ inventory: inventory(host.sandboxes), job: null }),
      '/api/manage/branches': () => { host.asked++; return { branches } },
      '/api/log': { entries: [] },
    },
    storage: { 'vibe-companion-tab': tab },
  })
  await p.poll()
  return Object.assign(p, { host })
}

const row = (p, name) => Array.from(p.$('manage-list').querySelectorAll('.mgr-row')).find((r) => r.querySelector('input[data-id="sandbox:' + name + '"]'))
const branchOf = (p, name) => { const b = row(p, name).querySelector('.mgr-branch'); return b ? b.textContent : null }

const BRANCHES = { 'sandbox:box': { name: 'feat/page-polish' }, 'sandbox:loose': { detached: 'abc1234' }, 'sandbox:plain': { notRepo: true }, 'sandbox:old': { gone: true } }

test("each sandbox's row says the branch its folder has checked out, or that it has none", async () => {
  const p = await profilesPage(BRANCHES)
  try {
    assert.equal(branchOf(p, 'box'), 'feat/page-polish')
    assert.equal(branchOf(p, 'loose'), 'detached at abc1234')
    assert.equal(branchOf(p, 'plain'), 'not a git repository')
    assert.equal(branchOf(p, 'old'), null, 'a folder gone is said by its flag already')
  } finally { p.close() }
})

test("the branches are read when the tab is shown, and when its sandboxes change, not on every poll", async () => {
  const p = await profilesPage(BRANCHES)
  try {
    assert.equal(p.host.asked, 1)
    await p.poll()
    await p.poll()
    assert.equal(p.host.asked, 1, 'read again on a poll with nothing new')
    p.host.sandboxes = [...p.host.sandboxes, sandbox('new', '~/code/new')]
    await p.poll()
    assert.equal(p.host.asked, 2, 'not read again for a sandbox new on the tab')
    await p.click('tab-conversation')
    await p.click('tab-manage')
    await p.poll()
    assert.equal(p.host.asked, 3, 'not read again on coming back to the tab')
  } finally { p.close() }
})

test("branches that can't be read say so on the rows, with why", async () => {
  const p = await openPage({
    routes: {
      '/api/state': { sandbox: 'box', sandboxTabs: true, conversation: true, manage: true, attention: {} },
      '/api/conversation': { events: [], last: 0, running: false },
      '/api/manage': { inventory: inventory([sandbox('box', '~/code/box')]), job: null },
      '/api/manage/branches': { status: 500, body: { error: "reading instances dir: permission denied" } },
      '/api/log': { entries: [] },
    },
    storage: { 'vibe-companion-tab': 'manage' },
  })
  try {
    await p.poll()
    const b = row(p, 'box').querySelector('.mgr-branch')
    assert.equal(b.textContent, 'branch unknown')
    assert.match(b.title, /permission denied/)
  } finally { p.close() }
})
