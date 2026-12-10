// Tests of files the agent names that vibe won't show whole (too big, not text, outside the workspace): every file there is a
// button saying what it is, with a way through where there is one; and paths are asked about again when the agent's turn
// ends. In jsdom (see page.js), run with page.test.js.
'use strict'
const test = require('node:test')
const assert = require('node:assert/strict')
const { openPage } = require('./page.js')

const said = (seq, text) => ({ seq, kind: 'agent', agent: { type: 'assistant', message: { content: [{ type: 'text', text }] } } })

// whyPage is a page whose conversation holds text, the agent at work while at.running. at.files are the files vibe shows whole
// (path -> text, or a function of the part asked for giving a body or a { status, body } refusal); at.why says why of others.
async function whyPage(text, { files = {}, why = {}, running = false } = {}) {
  const at = { files, why, running, events: [{ seq: 1, kind: 'user', text: 'hi' }, said(2, text)] }
  const routes = {
    '/api/state': { sandbox: 'box', sandboxTabs: true, conversation: true, viewFiles: true, attention: {} },
    '/api/conversation': (call) => {
      const after = Number(new URLSearchParams(call.query).get('after') || 0)
      return { events: at.events.filter((e) => e.seq > after), last: at.events.length, running: at.running }
    },
    '/api/workspace-files': (call) => {
      const asked = new URLSearchParams(call.query).getAll('path')
      return { files: asked.filter((a) => a in at.files), why: Object.fromEntries(asked.filter((a) => a in at.why).map((a) => [a, at.why[a]])) }
    },
    '/api/workspace-files/named': { found: {} },
    '/api/workspace-file': (call) => {
      const q = new URLSearchParams(call.query)
      const path = q.get('path')
      const file = at.files[path]
      if (typeof file === 'function') return file(q.get('part') || '')
      if (typeof file === 'string') return { path, text: file }
      return { status: 404, body: { error: 'there is no file ' + path + ' in the workspace', code: 'missing' } }
    },
    '/api/log': { entries: [] },
  }
  const p = await openPage({ routes, storage: { 'vibe-companion-tab': 'conversation' } })
  await p.every('pollConversation')
  await p.settle()
  return Object.assign(p, { at })
}

const refs = (p) => Array.from(p.$('convo-log').querySelectorAll('button.file-ref')).map((b) => ({ path: b.textContent, muted: b.classList.contains('not-shown'), title: b.title }))
const checks = (p) => p.calls.filter((c) => c.path === '/api/workspace-files').map((c) => new URLSearchParams(c.query).getAll('path'))
const fileAsks = (p) => p.calls.filter((c) => c.path === '/api/workspace-file').map((c) => { const q = new URLSearchParams(c.query); return q.get('path') + (q.get('part') ? '#' + q.get('part') : '') })
const viewerButtons = (p) => Array.from(p.$('file-view-body').querySelectorAll('button')).map((b) => b.textContent)

const tooBigText = { kind: 'tooBig', size: 7654321, message: '7.3 MB, more than the 1 MB of text vibe shows at first' }
const tooBigPicture = { kind: 'tooBig', size: 23456789, image: true, message: 'a picture of 22.4 MB, more than the 10 MB vibe shows at first' }
const binary = { kind: 'notText', size: 2048, message: 'not text, nor a picture vibe shows (2.0 KB)' }
const outside = { kind: 'outside', message: 'outside the folder this sandbox works in: vibe never shows files from elsewhere, as the agent chooses these paths' }

test("every file that's there is a button; one vibe won't show whole is muted, saying why; a path with nothing there is plain", async () => {
  const p = await whyPage('`a.md`, `big.log`, `shot.png`, `app.zip`, `~/.ssh/id.pub` and `nope.md`',
    { files: { 'a.md': 'x' }, why: { 'big.log': tooBigText, 'shot.png': tooBigPicture, 'app.zip': binary, '~/.ssh/id.pub': outside } })
  try {
    const got = refs(p)
    assert.deepEqual(got.map((r) => r.path), ['a.md', 'big.log', 'shot.png', 'app.zip', '~/.ssh/id.pub'])
    assert.deepEqual(got.map((r) => r.muted), [false, true, true, true, true])
    assert.match(got[1].title, /7\.3 MB, more than the 1 MB/)
    assert.match(got[3].title, /not text/)
    assert.match(got[4].title, /outside the folder this sandbox works in/)
    const muted = p.$('convo-log').querySelector('button.not-shown')
    assert.match(muted.getAttribute('aria-description'), /7\.3 MB/)
    assert.equal(p.$('convo-log').querySelectorAll('code').length, 6, 'nope.md is still code, as the buttons are')
  } finally { p.close() }
})

test('a text file too big offers its first 1 MB, its last 1 MB, or all of it, and says which part it shows', async () => {
  const p = await whyPage('`big.log`', {
    files: { 'big.log': (part) => part === 'tail' ? { path: 'big.log', text: 'the end\n', part: 'tail', size: 7654321 }
      : part === 'head' ? { path: 'big.log', text: 'the start\n', part: 'head', size: 7654321 }
        : part === 'all' ? { path: 'big.log', text: 'the start\nthe end\n', part: 'all', size: 7654321 }
          : { status: 413, body: { error: 'big.log is 7.3 MB, more than the 1 MB of text vibe shows at first', code: 'tooBig', size: 7654321 } } },
    why: { 'big.log': tooBigText },
  })
  try {
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    assert.match(p.$('file-view-body').textContent, /7\.3 MB, more than the 1 MB/)
    assert.deepEqual(viewerButtons(p), ['Show the first 1 MB', 'Show the last 1 MB', 'Show all of it (7.3 MB: the tab may be slow)'])
    await p.click(Array.from(p.$('file-view-body').querySelectorAll('button')).find((b) => /last/.test(b.textContent)))
    assert.deepEqual(fileAsks(p), ['big.log', 'big.log#tail'])
    assert.match(p.$('file-view-body').textContent, /the end/)
    assert.match(p.$('file-view-part').textContent, /the last 1 MB of 7\.3 MB/i)
    assert.deepEqual(Array.from(p.$('file-view-part').querySelectorAll('button')).map((b) => b.textContent), ['Show the first 1 MB', 'Show all of it (7.3 MB: the tab may be slow)'])
    await p.click(Array.from(p.$('file-view-part').querySelectorAll('button')).find((b) => /all/.test(b.textContent)))
    assert.match(p.$('file-view-body').textContent, /the start[\s\S]*the end/)
    assert.match(p.$('file-view-part').textContent, /all of it, 7\.3 MB/i)
    await p.click('file-view-reload')
    assert.equal(fileAsks(p).at(-1), 'big.log#all', 'Reload keeps the part')
  } finally { p.close() }
})

test('a picture too big can be shown anyway', async () => {
  const image = 'data:image/png;base64,iVBORw0KGgo='
  const p = await whyPage('`shot.png`', {
    files: { 'shot.png': (part) => part === 'all' ? { path: 'shot.png', image, part: 'all', size: 23456789 }
      : { status: 413, body: { error: 'shot.png is 22.4 MB, more than the 10 MB of a picture vibe shows at first', code: 'tooBig', size: 23456789, image: true } } },
    why: { 'shot.png': tooBigPicture },
  })
  try {
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    assert.deepEqual(viewerButtons(p), ['Show it anyway (22.4 MB)'])
    await p.click(p.$('file-view-body').querySelector('button'))
    assert.equal(p.$('file-view-body').querySelector('img').getAttribute('src'), image)
  } finally { p.close() }
})

test('a file outside the workspace, or not text, says why with no way through but its path to copy', async () => {
  const p = await whyPage('`~/.ssh/id.pub` and `app.zip`', {
    files: {
      'app.zip': () => ({ status: 415, body: { error: "app.zip doesn't look like a text file", code: 'notText', size: 2048 } }),
      '~/.ssh/id.pub': () => ({ status: 403, body: { error: '~/.ssh/id.pub is outside the folder this sandbox works in, so vibe won\'t show it', code: 'outside' } }),
    },
    why: { 'app.zip': binary, '~/.ssh/id.pub': outside },
  })
  try {
    const written = []
    Object.defineProperty(p.window.navigator, 'clipboard', { configurable: true, value: { writeText: async (t) => { written.push(t) } } })
    const [ssh, zip] = Array.from(p.$('convo-log').querySelectorAll('button.file-ref'))
    await p.click(ssh)
    assert.match(p.$('file-view-body').textContent, /outside the folder/)
    assert.match(p.$('file-view-body').textContent, /the agent chooses/i, 'and why vibe holds to it')
    assert.deepEqual(viewerButtons(p), ['Copy the path'])
    await p.click('file-view-close')
    await p.click(zip)
    assert.match(p.$('file-view-body').textContent, /doesn't look like a text file/)
    assert.match(p.$('file-view-body').textContent, /2\.0 KB/)
    await p.click(p.$('file-view-body').querySelector('button'))
    assert.deepEqual(written, ['app.zip'])
  } finally { p.close() }
})

test("a path not there yet is asked about again when the agent's turn ends, and becomes its button once it is there", async () => {
  const p = await whyPage('I will write `docs/plan.md`, beside `a.md`.', { files: { 'a.md': 'x' }, running: true })
  try {
    await p.every('pollConversation')
    assert.deepEqual(refs(p).map((r) => r.path), ['a.md'])
    const before = checks(p).length
    p.at.files['docs/plan.md'] = '# Plan'
    p.at.running = false
    await p.every('pollConversation')
    await p.settle()
    assert.deepEqual(refs(p).map((r) => r.path), ['docs/plan.md', 'a.md'])
    assert.deepEqual(checks(p).slice(before), [['docs/plan.md']], 'one ask, only of what was still plain')
  } finally { p.close() }
})

test('a turn that ends with nothing plain left asks nothing', async () => {
  const p = await whyPage('`a.md`', { files: { 'a.md': 'x' }, running: true })
  try {
    await p.every('pollConversation')
    const before = checks(p).length
    p.at.running = false
    await p.every('pollConversation')
    assert.equal(checks(p).length, before)
  } finally { p.close() }
})

test('a text file past the ceiling offers only its first or last 1 MB, and its path, never all of it', async () => {
  const size = 116936704
  const p = await whyPage('`huge.log`', {
    files: { 'huge.log': (part) => part === 'tail' ? { path: 'huge.log', text: 'the end\n', part: 'tail', size, pastCeiling: true }
      : { status: 413, body: { error: 'huge.log is 111.5 MB, more than the 100 MB vibe ever shows: only its first or last 1 MB', code: 'tooBig', size, pastCeiling: true, hostPath: '/home/me/proj/huge.log' } } },
    why: { 'huge.log': { kind: 'tooBig', size, pastCeiling: true, message: '111.5 MB, more than the 100 MB vibe ever shows: only its first or last 1 MB' } },
  })
  try {
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    assert.deepEqual(viewerButtons(p), ['Show the first 1 MB', 'Show the last 1 MB', 'Copy the path'])
    await p.click(Array.from(p.$('file-view-body').querySelectorAll('button')).find((b) => /last/.test(b.textContent)))
    assert.deepEqual(Array.from(p.$('file-view-part').querySelectorAll('button')).map((b) => b.textContent), ['Show the first 1 MB'])
  } finally { p.close() }
})

test('Copy the path copies where the file is on the host, when vibe says', async () => {
  const p = await whyPage('`app.zip`', {
    files: { 'app.zip': () => ({ status: 415, body: { error: "app.zip doesn't look like a text file", code: 'notText', size: 2048, hostPath: 'C:\\Users\\me\\proj\\app.zip' } }) },
    why: { 'app.zip': binary },
  })
  try {
    const written = []
    Object.defineProperty(p.window.navigator, 'clipboard', { configurable: true, value: { writeText: async (t) => { written.push(t) } } })
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    await p.click(p.$('file-view-body').querySelector('button'))
    assert.deepEqual(written, ['C:\\Users\\me\\proj\\app.zip'])
  } finally { p.close() }
})

const numbers = (p) => Array.from(p.$('file-view-body').querySelectorAll('.fv-line')).map((l) => l.dataset.n)

test("the last 1 MB is numbered as the file's lines are; past the ceiling, its lines aren't numbered, and it says why", async () => {
  const p = await whyPage('`big.log` and `huge.log`', {
    files: {
      'big.log': (part) => part === 'tail' ? { path: 'big.log', text: 'x\ny\n', part: 'tail', size: 7654321, firstLine: 65637 }
        : { status: 413, body: { error: 'big.log is 7.3 MB', code: 'tooBig', size: 7654321 } },
      'huge.log': (part) => part === 'tail' ? { path: 'huge.log', text: 'x\ny\n', part: 'tail', size: 116936704, pastCeiling: true }
        : { status: 413, body: { error: 'huge.log is 111.5 MB', code: 'tooBig', size: 116936704, pastCeiling: true } },
    },
    why: { 'big.log': tooBigText, 'huge.log': { ...tooBigText, pastCeiling: true } },
  })
  try {
    const [big, huge] = Array.from(p.$('convo-log').querySelectorAll('button.file-ref'))
    await p.click(big)
    await p.click(Array.from(p.$('file-view-body').querySelectorAll('button')).find((b) => /last/.test(b.textContent)))
    assert.deepEqual(numbers(p), ['65637', '65638'])
    await p.click('file-view-close')
    await p.click(huge)
    await p.click(Array.from(p.$('file-view-body').querySelectorAll('button')).find((b) => /last/.test(b.textContent)))
    assert.deepEqual(numbers(p), [undefined, undefined])
    assert.match(p.$('file-view-part').textContent, /not numbered/i)
  } finally { p.close() }
})

test("a path still plain once the agent is idle again isn't asked about at later turns' ends: only the newer ones are", async () => {
  const p = await whyPage('I will write `docs/never.md`.', { running: true })
  try {
    await p.every('pollConversation')
    p.at.running = false
    await p.every('pollConversation')
    await p.settle()
    const before = checks(p).length
    p.at.running = true
    p.at.events.push(said(3, 'And `docs/later.md`.'))
    await p.every('pollConversation')
    await p.settle()
    p.at.running = false
    await p.every('pollConversation')
    await p.settle()
    assert.deepEqual(checks(p).slice(before), [['docs/later.md'], ['docs/later.md']], 'asked when drawn, and at its turn\'s end; never docs/never.md again')
  } finally { p.close() }
})
