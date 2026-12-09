// Tests of seeing a file of the workspace that the agent names, over the conversation, in jsdom (see page.js),
// run with page.test.js.
'use strict'
const test = require('node:test')
const assert = require('node:assert/strict')
const { openPage } = require('./page.js')

const said = (seq, text) => ({ seq, kind: 'agent', agent: { type: 'assistant', message: { content: [{ type: 'text', text }] } } })

// filePage is a page whose conversation holds what the agent said, and whose host has files: path -> text, or a
// { status, body } refusal.
async function filePage(text, { files = {}, viewFiles = true, alsoListed = [], checkFails = false, found = {}, namedFails = false } = {}) {
  const events = [{ seq: 1, kind: 'user', text: 'hi' }, said(2, text)]
  const routes = {
    '/api/state': { sandbox: 'box', sandboxTabs: true, conversation: true, viewFiles, attention: {} },
    '/api/conversation': (call) => {
      const after = Number(new URLSearchParams(call.query).get('after') || 0)
      return { events: events.filter((e) => e.seq > after), last: 2, running: false }
    },
    // Which of the paths asked about are files: those the host holds, and any that go on being listed though gone by the time they are opened.
    '/api/workspace-files': (call) => {
      if (checkFails) return { status: 500, body: { error: 'boom' } }
      const asked = new URLSearchParams(call.query).getAll('path')
      return { files: asked.filter((a) => a in files || alsoListed.includes(a)) }
    },
    // Where each file named without its folder is, when the host finds one file of that name.
    '/api/workspace-files/named': (call) => {
      if (namedFails) return { status: 500, body: { error: 'boom' } }
      const asked = new URLSearchParams(call.query).getAll('name')
      return { found: Object.fromEntries(asked.filter((a) => a in found).map((a) => [a, found[a]])) }
    },
    '/api/workspace-file': (call) => {
      const path = new URLSearchParams(call.query).get('path')
      const file = files[path]
      if (file === undefined) return { status: 404, body: { error: 'there is no file ' + path + ' in the workspace', code: 'missing' } }
      return typeof file === 'string' ? { path, text: file } : file
    },
    '/api/log': { entries: [] },
  }
  const p = await openPage({ routes, storage: { 'vibe-companion-tab': 'conversation' } })
  await p.every('pollConversation')
  await p.settle()
  return p
}

const refs = (p) => Array.from(p.$('convo-log').querySelectorAll('button.file-ref')).map((b) => b.textContent)
const checks = (p) => p.calls.filter((c) => c.path === '/api/workspace-files').map((c) => new URLSearchParams(c.query).getAll('path'))
const asked = (p) => p.calls.filter((c) => c.path === '/api/workspace-file').map((c) => new URLSearchParams(c.query).get('path'))
const clipboardOf = (p) => {
  const written = []
  Object.defineProperty(p.window.navigator, 'clipboard', { configurable: true, value: { writeText: async (t) => { written.push(t) } } })
  return written
}

test('a path in code is a button only if the host says it is a file it can show; other code, and what is not a file, is just code', async () => {
  const text = 'The plan is at `doc/plans/a.md`, see `src/x.go`, `README.md`, `./run.sh`, `safe.directory`, `core.checkStat`, `~/.gitconfig`, `go test ./...`, `foo()`, `1.2.3`, `a@b.com`, `src/`, `x`, `https://example.com/a.md`, `a b/c.md` and `Makefile`.'
  const p = await filePage(text, { files: { 'doc/plans/a.md': 'x', 'src/x.go': 'x', 'README.md': 'x' } })
  try {
    assert.deepEqual(refs(p), ['doc/plans/a.md', 'src/x.go', 'README.md'])
    assert.deepEqual(checks(p), [['doc/plans/a.md', 'src/x.go', 'README.md', './run.sh', 'safe.directory', 'core.checkStat', '~/.gitconfig']], 'one ask, of what reads like a path and nothing else')
  } finally { p.close() }
})

test('a path is asked about once however often it is mentioned', async () => {
  const p = await filePage('`a.md` and `a.md` and `b.md`', { files: { 'a.md': 'x' } })
  try {
    assert.deepEqual(checks(p), [['a.md', 'b.md']])
    assert.deepEqual(refs(p), ['a.md', 'a.md'])
  } finally { p.close() }
})

test('when the host cannot say which are files, none is offered', async () => {
  const p = await filePage('See `doc/a.md`.', { files: { 'doc/a.md': 'x' }, checkFails: true })
  try {
    assert.deepEqual(refs(p), [])
    assert.equal(p.$('convo-log').querySelectorAll('code').length, 1, 'still shown as code')
  } finally { p.close() }
})

test('a path in code inside a link, or in a code block, is just code', async () => {
  const p = await filePage('[the `a.md` plan](http://localhost:3000/x)\n\n```\ndoc/plans/a.md\n```')
  try {
    assert.deepEqual(refs(p), [])
  } finally { p.close() }
})

test('nothing can be opened when the host has no folder to show from', async () => {
  const p = await filePage('See `doc/a.md`.', { viewFiles: false })
  try {
    assert.deepEqual(refs(p), [])
    assert.deepEqual(checks(p), [], 'and the host is not asked')
  } finally { p.close() }
})

test('opening a path asks the host for that file, and shows it over the conversation, as Markdown for Markdown', async () => {
  const p = await filePage('See `doc/a.md`.', { files: { 'doc/a.md': '# The plan\n\n- one\n- two\n\n<script>alert(1)</script>' } })
  try {
    assert.ok(!p.$('file-view').open)
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    assert.deepEqual(asked(p), ['doc/a.md'])
    assert.ok(p.$('file-view').open)
    assert.equal(p.$('file-view-path').value, 'doc/a.md')
    assert.equal(p.$('file-view-body').querySelector('h1').textContent, 'The plan')
    assert.equal(p.$('file-view-body').querySelectorAll('li').length, 2)
    assert.equal(p.$('file-view-body').querySelector('script'), null, 'what the file holds is never markup')
    assert.match(p.$('file-view-body').textContent, /<script>alert\(1\)<\/script>/)
  } finally { p.close() }
})

test('any other file is shown as it is, in a block of its own', async () => {
  const p = await filePage('See `src/x.go`.', { files: { 'src/x.go': 'package x\n\n# not a heading\n' } })
  try {
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    const pre = p.$('file-view-body').querySelector('pre')
    assert.equal(pre.textContent, 'package x\n\n# not a heading\n')
    assert.equal(p.$('file-view-body').querySelector('h1'), null)
  } finally { p.close() }
})

test('the file is shown whole and read-only, and closing it leaves the conversation as it was', async () => {
  const p = await filePage('See `doc/a.md`.', { files: { 'doc/a.md': 'text' } })
  try {
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    assert.equal(p.$('file-view-body').querySelector('textarea, input'), null, 'nothing to edit')
    await p.click('file-view-close')
    assert.ok(!p.$('file-view').open)
    assert.deepEqual(refs(p), ['doc/a.md'])
  } finally { p.close() }
})

test('the file has a button copying its text, just as it is', async () => {
  const p = await filePage('See `doc/a.md`.', { files: { 'doc/a.md': '# Plan\n\n  indented\n' } })
  try {
    const written = clipboardOf(p)
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    await p.click('file-view-copy')
    assert.deepEqual(written, ['# Plan\n\n  indented\n'])
    assert.equal(p.$('toast').textContent, 'Copied')
  } finally { p.close() }
})

test('hidden control characters in a file are shown, and copied without', async () => {
  const p = await filePage('See `doc/a.md`.', { files: { 'doc/a.md': 'a\u001b[201~rm -rf b' } })
  try {
    const written = clipboardOf(p)
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    assert.ok(!p.$('file-view-body').textContent.includes('\u001b'), 'the escape is shown as a symbol')
    await p.click('file-view-copy')
    assert.deepEqual(written, ['a[201~rm -rf b'])
    assert.match(p.$('toast').textContent, /hidden control character/)
  } finally { p.close() }
})

test('a file outside the workspace is said to be, with a warning, and nothing of it is shown', async () => {
  const p = await filePage('Open `/etc/notes.md` and `../x.md`.', {
    alsoListed: ['../x.md'],
    files: { '/etc/notes.md': { status: 403, body: { error: '/etc/notes.md is outside the folder this sandbox works in, so vibe won\'t show it', code: 'outside' } } },
  })
  try {
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    assert.ok(p.$('file-view').open)
    assert.ok(p.$('file-view').classList.contains('outside'), 'styled as a warning')
    assert.match(p.$('file-view-body').textContent, /outside the folder this sandbox works in/)
    assert.equal(p.$('file-view-copy').hidden, true, 'nothing to copy')
  } finally { p.close() }
})

test('a file that is not there, or not text, says so in the same place', async () => {
  const p = await filePage('See `gone.md` and `big.bin`.', {
    alsoListed: ['gone.md'],
    files: { 'big.bin': { status: 415, body: { error: 'big.bin doesn\'t look like a text file', code: 'notText' } } },
  })
  try {
    const [gone, big] = Array.from(p.$('convo-log').querySelectorAll('button.file-ref'))
    await p.click(gone)
    assert.match(p.$('file-view-body').textContent, /there is no file gone\.md/)
    assert.ok(!p.$('file-view').classList.contains('outside'))
    await p.click(big)
    assert.match(p.$('file-view-body').textContent, /doesn't look like a text file/)
    assert.equal(p.$('file-view-path').value, 'big.bin')
  } finally { p.close() }
})

test('opening another file after one replaces what is shown', async () => {
  const p = await filePage('`a.md` and `b.md`', { files: { 'a.md': 'first', 'b.md': 'second' } })
  try {
    const [a, b] = Array.from(p.$('convo-log').querySelectorAll('button.file-ref'))
    await p.click(a)
    await p.click('file-view-close')
    await p.click(b)
    assert.equal(p.$('file-view-body').textContent.trim(), 'second')
  } finally { p.close() }
})

test('a path written ./ or ../ in a file being viewed is from that file, and is shown as written', async () => {
  const p = await filePage('See `docs/plans/a.md`.', { files: {
    'docs/plans/a.md': 'Next: `./b.md`, up: `../c.md`, from the root: `src/x.go`, out: `../../../z.md`.',
    'docs/plans/b.md': 'the sibling', 'docs/c.md': 'one up', 'src/x.go': 'x', 'b.md': 'the one at the root, not what was meant',
  } })
  try {
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    const buttons = () => Array.from(p.$('file-view-body').querySelectorAll('button.file-ref'))
    assert.deepEqual(buttons().map((b) => b.textContent), ['./b.md', '../c.md', 'src/x.go'], 'shown as written')
    assert.deepEqual(checks(p).pop(), ['docs/plans/b.md', 'docs/c.md', 'src/x.go', '../z.md'], 'but asked about from the file')
    await p.click(buttons()[0])
    assert.equal(p.$('file-view-path').value, 'docs/plans/b.md')
    assert.equal(p.$('file-view-body').textContent.trim(), 'the sibling')
  } finally { p.close() }
})

test('a Markdown link to a file is a button showing it, in the conversation and in a viewed file, and is otherwise the words and its address', async () => {
  const p = await filePage('See [the plan](docs/plans/a.md), [site](https://example.com/x.md), [gone](nowhere.md) and [part](docs/c.md#top).', { files: {
    'docs/plans/a.md': 'Next: [the sibling](./b.md), [up](../c.md).',
    'docs/plans/b.md': 'the sibling', 'docs/c.md': 'one up',
  } })
  try {
    assert.deepEqual(refs(p), ['the plan', 'part'], 'the words of the link, not its address')
    assert.deepEqual(checks(p), [['docs/plans/a.md', 'nowhere.md', 'docs/c.md']], 'a web address is not asked about')
    const text = p.$('convo-log').textContent
    assert.match(text, /site \(https:\/\/example\.com\/x\.md\)/, 'a web link stays words and its address')
    assert.match(text, /gone \(nowhere\.md\)/, 'so does a link to what is not there')
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    assert.equal(p.$('file-view-path').value, 'docs/plans/a.md')
    const buttons = () => Array.from(p.$('file-view-body').querySelectorAll('button.file-ref'))
    assert.deepEqual(buttons().map((b) => b.textContent), ['the sibling', 'up'])
    await p.click(buttons()[0])
    assert.equal(p.$('file-view-path').value, 'docs/plans/b.md', 'from the viewed file, not the root')
    assert.equal(p.$('file-view-body').textContent.trim(), 'the sibling')
  } finally { p.close() }
})

// --- moving about in the viewer, as in a browser ---

// viewing is a page with a file docs/a.md that links to b.md and c.md beside it, b.md to c.md, and the viewer open on docs/a.md.
async function viewing(extra = {}) {
  const files = Object.assign({
    'docs/a.md': '# A\n\nTo [bee](./b.md) and [sea](./c.md).',
    'docs/b.md': '# B\n\nOn to [sea](./c.md).',
    'docs/c.md': '# C\n\nThe end.',
  }, extra)
  const p = await filePage('See `docs/a.md`.', { files })
  await p.click(p.$('convo-log').querySelector('button.file-ref'))
  Object.assign(p, { files })
  return p
}
const nav = (p) => ({ back: p.$('file-view-back'), forward: p.$('file-view-forward'), reload: p.$('file-view-reload'), url: p.$('file-view-path') })
const follow = (p, words) => p.click(Array.from(p.$('file-view-body').querySelectorAll('button.file-ref')).find((b) => b.textContent === words))
const heading = (p) => p.$('file-view-body').querySelector('h1').textContent

test('the viewer has back, forward and reload, a path bar that can be read and not changed, and a close button that is an icon', async () => {
  const p = await viewing()
  try {
    const n = nav(p)
    assert.ok(n.back && n.forward && n.reload, 'the three buttons are there')
    assert.equal(n.url.tagName, 'INPUT')
    assert.ok(n.url.readOnly, 'the path can be selected, not edited')
    assert.equal(n.url.value, 'docs/a.md')
    assert.equal(n.back.getAttribute('aria-label'), 'Back')
    assert.equal(n.forward.getAttribute('aria-label'), 'Forward')
    assert.equal(n.reload.getAttribute('aria-label'), 'Reload')
    const close = p.$('file-view-close')
    assert.equal(close.getAttribute('aria-label'), 'Close')
    assert.ok(close.querySelector('svg') && close.textContent.trim() === '', 'an icon, not the word')
    const header = p.$('file-view').querySelector('header')
    const order = Array.from(header.children).map((c) => c.id || c.className)
    assert.deepEqual(order.slice(0, 3), ['file-view-back', 'file-view-forward', 'file-view-reload'], 'the buttons first')
    assert.equal(order[order.length - 1], 'file-view-close', 'and the close button last')
    assert.ok(order.indexOf('file-view-url') > 2 && order.indexOf('file-view-url') < order.length - 1, 'the path bar between them')
    assert.ok(header.querySelector('.file-view-url #file-view-path'))
  } finally { p.close() }
})

test('with nowhere to go back or forward to, those buttons are off', async () => {
  const p = await viewing()
  try {
    assert.ok(nav(p).back.disabled && nav(p).forward.disabled)
  } finally { p.close() }
})

test('following a link in the viewer can be undone with Back, and redone with Forward', async () => {
  const p = await viewing()
  try {
    await follow(p, 'bee')
    assert.equal(nav(p).url.value, 'docs/b.md')
    assert.equal(heading(p), 'B')
    assert.ok(!nav(p).back.disabled && nav(p).forward.disabled)
    await p.click(nav(p).back)
    assert.equal(nav(p).url.value, 'docs/a.md')
    assert.equal(heading(p), 'A')
    assert.ok(nav(p).back.disabled && !nav(p).forward.disabled, 'at the start, with the way on to B still there')
    await p.click(nav(p).forward)
    assert.equal(heading(p), 'B')
    assert.ok(nav(p).forward.disabled)
  } finally { p.close() }
})

test('two links away from a file is two Backs from it', async () => {
  const p = await viewing()
  try {
    await follow(p, 'bee')
    await follow(p, 'sea')
    assert.equal(heading(p), 'C')
    await p.click(nav(p).back)
    assert.equal(heading(p), 'B')
    await p.click(nav(p).back)
    assert.equal(heading(p), 'A')
    assert.ok(nav(p).back.disabled)
  } finally { p.close() }
})

test('following a link after going back takes the way forward away, as a browser does', async () => {
  const p = await viewing()
  try {
    await follow(p, 'bee')
    await p.click(nav(p).back)
    await follow(p, 'sea')
    assert.equal(heading(p), 'C')
    assert.ok(nav(p).forward.disabled, 'B is no longer ahead')
    await p.click(nav(p).back)
    assert.equal(heading(p), 'A', 'back from C is A, which it was followed from')
  } finally { p.close() }
})

test('Reload asks the host for the file again, and shows what it holds now', async () => {
  const p = await viewing()
  try {
    p.files['docs/a.md'] = '# A, changed\n\nNo links now.'
    await p.click(nav(p).reload)
    assert.deepEqual(asked(p), ['docs/a.md', 'docs/a.md'])
    assert.equal(heading(p), 'A, changed')
    assert.ok(nav(p).back.disabled, 'reloading goes nowhere')
  } finally { p.close() }
})

test('going back to a file shows it where it was read to', async () => {
  const p = await viewing()
  try {
    const body = p.$('file-view-body')
    body.scrollTop = 120
    await follow(p, 'bee')
    assert.equal(body.scrollTop, 0, 'a file arrived at is at its top')
    await p.click(nav(p).back)
    assert.equal(body.scrollTop, 120)
  } finally { p.close() }
})

test('reloading keeps the place in the file', async () => {
  const p = await viewing()
  try {
    p.$('file-view-body').scrollTop = 80
    await p.click(nav(p).reload)
    assert.equal(p.$('file-view-body').scrollTop, 80)
  } finally { p.close() }
})

test('closing the viewer ends what was followed: the next file opened is the first of a new run', async () => {
  const p = await viewing()
  try {
    await follow(p, 'bee')
    assert.ok(!nav(p).back.disabled)
    await p.click('file-view-close')
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    assert.equal(nav(p).url.value, 'docs/a.md')
    assert.ok(nav(p).back.disabled && nav(p).forward.disabled)
  } finally { p.close() }
})

test('a file that cannot be shown is a place in the history too, and Back leaves it', async () => {
  const p = await filePage('See `docs/a.md`.', { files: { 'docs/a.md': 'To [gone](./gone.md).' }, alsoListed: ['docs/gone.md'] })
  try {
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    await follow(p, 'gone')
    assert.equal(nav(p).url.value, 'docs/gone.md')
    assert.match(p.$('file-view-body').textContent, /there is no file docs\/gone\.md/)
    await p.click(nav(p).back)
    assert.equal(nav(p).url.value, 'docs/a.md')
    assert.match(p.$('file-view-body').textContent, /To gone/)
  } finally { p.close() }
})

test('a refused file keeps its warning only while it is the one shown', async () => {
  const p = await filePage('See `docs/a.md`.', { files: {
    'docs/a.md': 'To [out](./out.md).',
    'docs/out.md': { status: 403, body: { error: 'that is outside the folder this sandbox works in', code: 'outside' } },
  }, alsoListed: ['docs/out.md'] })
  try {
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    await follow(p, 'out')
    assert.ok(p.$('file-view').classList.contains('outside'))
    await p.click(nav(p).back)
    assert.ok(!p.$('file-view').classList.contains('outside'), 'back at a file that is fine')
  } finally { p.close() }
})

// --- code, coloured ---

// colour is what the host gives for source text: each line as runs of Chroma's classes.
const colour = (...lines) => ({ language: 'Go', lines: lines.map((runs) => runs.map(([c, t]) => (c ? { c, t } : { t }))) })
const view = async (path, file) => {
  const p = await filePage('See `' + path + '`.', { files: { [path]: file } })
  await p.click(p.$('convo-log').querySelector('button.file-ref'))
  return p
}

test('a code file is shown with its keywords, strings, comments and the rest coloured, and says nothing else of it', async () => {
  const text = 'package main // hi\nvar s = "x"\n'
  const p = await view('x.go', { path: 'x.go', text, colour: colour([['kn', 'package'], ['', ' '], ['nx', 'main'], ['', ' '], ['c1', '// hi']], [['kd', 'var'], ['', ' s = '], ['s', '"x"']]) })
  try {
    const code = p.$('file-view-body').querySelector('pre code')
    assert.equal(code.textContent, text, 'the text is the file, exactly')
    const kinds = Array.from(code.querySelectorAll('span[class^="hl-"]')).map((s) => [s.className, s.textContent])
    assert.deepEqual(kinds, [['hl-kw', 'package'], ['hl-comment', '// hi'], ['hl-kw', 'var'], ['hl-str', '"x"']])
  } finally { p.close() }
})

test('what the colours cannot tell is left as plain text, in the text', async () => {
  const p = await view('x.go', { path: 'x.go', text: 'a b\n', colour: colour([['nx', 'a'], ['', ' b']]) })
  try {
    const code = p.$('file-view-body').querySelector('pre code')
    assert.equal(code.querySelectorAll('span[class^="hl-"]').length, 0)
    assert.equal(code.textContent, 'a b\n')
  } finally { p.close() }
})

test('a file with no colours is shown as plain text as it always was', async () => {
  const p = await view('notes.txt', 'just words\n')
  try {
    assert.equal(p.$('file-view-body').querySelector('pre code').textContent, 'just words\n')
    assert.equal(p.$('file-view-body').querySelectorAll('span[class^="hl-"]').length, 0)
  } finally { p.close() }
})

test('a line whose colours do not spell it (the file changed since) is plain, and the others still coloured', async () => {
  const p = await view('x.go', { path: 'x.go', text: 'package main\nfunc f() {}\n', colour: colour([['kn', 'package'], ['', ' main']], [['kd', 'func'], ['', ' g() {}']]) })
  try {
    const code = p.$('file-view-body').querySelector('pre code')
    assert.equal(code.textContent, 'package main\nfunc f() {}\n')
    assert.deepEqual(Array.from(code.querySelectorAll('span[class^="hl-"]')).map((s) => s.textContent), ['package'])
  } finally { p.close() }
})

test('a hidden control character in a coloured line is shown as a symbol, as in plain text', async () => {
  const text = 'var s = "a\u001b[31mb"\n'
  const p = await view('x.go', { path: 'x.go', text, colour: colour([['kd', 'var'], ['', ' s = '], ['s', '"a\u001b[31mb"']]) })
  try {
    const code = p.$('file-view-body').querySelector('pre code')
    assert.ok(!code.textContent.includes('\u001b'), 'the escape is not in the page')
    assert.ok(code.textContent.includes('\u241b'), 'but its symbol is')
    assert.ok(code.querySelector('.hl-str'))
  } finally { p.close() }
})

test('a file CRLF-ended is shown as it was, in lines, coloured', async () => {
  const p = await view('x.go', { path: 'x.go', text: 'package main\r\nvar x int\r\n', colour: colour([['kn', 'package'], ['', ' main']], [['kd', 'var'], ['', ' x int']]) })
  try {
    const code = p.$('file-view-body').querySelector('pre code')
    assert.equal(code.textContent, 'package main\nvar x int\n')
    assert.equal(code.querySelectorAll('.hl-kw').length, 2)
  } finally { p.close() }
})

test('a file too long to colour says so above the text, which is shown plain', async () => {
  const p = await view('big.go', { path: 'big.go', text: 'a\nb\n', colour: { skipped: 'too long to colour (12000 lines)' } })
  try {
    assert.match(p.$('file-view-body').textContent, /Not coloured: too long to colour \(12000 lines\)/)
    assert.equal(p.$('file-view-body').querySelector('pre code').textContent, 'a\nb\n')
  } finally { p.close() }
})

test('Markdown is shown as Markdown, whatever colours come with it', async () => {
  const p = await view('a.md', { path: 'a.md', text: '# Plan\n', colour: colour([['gh', '# Plan']]) })
  try {
    assert.equal(p.$('file-view-body').querySelector('h1').textContent, 'Plan')
    assert.equal(p.$('file-view-body').querySelector('pre'), null)
  } finally { p.close() }
})

// --- a path with a line ---------------------------------------------------------------------------------------------------------

// An agent writes where in a file it means as path:line (app.js:6342), path:line:column, path:from-to, or in a link's address as
// GitHub does (path#L12, path#L12-L20). Each shows the file at that line, marked; the host is asked about the path alone.
const lines4 = 'one\ntwo\nthree\nfour\n'
const marked = (p) => Array.from(p.$('file-view-body').querySelectorAll('.fv-line.marked')).map((n) => Number(n.dataset.n))

for (const [written, path, want] of [
  ['`src/a.go:3`', 'src/a.go', [3]],
  ['`src/a.go:3:7`', 'src/a.go', [3]],
  ['`src/a.go:2-3`', 'src/a.go', [2, 3]],
  ['[there](src/a.go#L2)', 'src/a.go', [2]],
  ['[there](src/a.go#L2-L3)', 'src/a.go', [2, 3]],
]) {
  test('a file named with a line, as ' + written + ', is a button showing the file there, the line marked', async () => {
    const p = await filePage('See ' + written + '.', { files: { [path]: lines4 } })
    try {
      assert.deepEqual(checks(p), [[path]], 'the host is asked about the path alone')
      const ref = p.$('convo-log').querySelector('button.file-ref')
      assert.ok(ref, 'no button')
      assert.match(ref.title, want.length > 1 ? /at lines 2-3$/ : new RegExp('at line ' + want[0] + '$'))
      await p.click(ref)
      assert.deepEqual(asked(p), [path])
      assert.deepEqual(marked(p), want)
    } finally { p.close() }
  })
}

test('what only looks like a path with a line stays as it was written', async () => {
  const p = await filePage('`1.2.3:4`, `a.go:abc`, `http://x:80` and `a.go:0`', { files: { 'a.go': lines4 } })
  try {
    assert.deepEqual(refs(p), [])
    assert.deepEqual(checks(p).flat().filter((x) => x !== 'a.go'), [], 'asked about what is not a path')
  } finally { p.close() }
})

test('the viewer numbers each line of a file, the numbers not part of its text', async () => {
  const p = await filePage('See `src/a.go`.', { files: { 'src/a.go': lines4 } })
  try {
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    const code = p.$('file-view-body').querySelector('pre code')
    assert.deepEqual(Array.from(code.querySelectorAll('.fv-line')).map((n) => [n.dataset.n, n.textContent]), [['1', 'one'], ['2', 'two'], ['3', 'three'], ['4', 'four']])
    assert.equal(code.textContent, lines4, 'the text is the file, exactly: copied, it has no numbers')
    assert.deepEqual(marked(p), [], 'nothing marked without a line')
  } finally { p.close() }
})

test('a line past the end of the file says so, and shows its end', async () => {
  const p = await filePage('See `src/a.go:99`.', { files: { 'src/a.go': lines4 } })
  try {
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    assert.match(p.$('file-view-body').textContent, /Line 99 is past the end of src\/a\.go \(4 lines\)/)
    assert.deepEqual(marked(p), [])
  } finally { p.close() }
})

test('back at a file opened at a line, the line is still marked', async () => {
  const p = await filePage('See `docs/a.md`.', { files: { 'docs/a.md': '# A\n\nSee [the code](../src/a.go#L2).', 'src/a.go': lines4 } })
  try {
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    await p.click(Array.from(p.$('file-view-body').querySelectorAll('button.file-ref')).find((b) => b.textContent === 'the code'))
    assert.deepEqual(marked(p), [2])
    await p.click('file-view-back')
    await p.click('file-view-forward')
    assert.deepEqual(marked(p), [2])
  } finally { p.close() }
})

// Markdown is shown formatted, which has no lines: at a line, the block the line is in is marked (the paragraph, the list, the table); its
// source, numbered, is a button away, the line marked there.
const markedBlocks = (p) => Array.from(p.$('file-view-body').querySelectorAll('.md > .marked')).map((n) => n.textContent)
const plan = '# Plan\n\nThe first paragraph,\nover two lines.\n\n- one\n- two\n\nThe end.\n'

test('a Markdown file named with a line is shown formatted, the block the line is in marked', async () => {
  const p = await filePage('See `docs/plan.md:4`.', { files: { 'docs/plan.md': plan } })
  try {
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    assert.equal(p.$('file-view-body').querySelector('h1').textContent, 'Plan', 'not formatted')
    assert.deepEqual(markedBlocks(p), ['The first paragraph, over two lines.'])
    assert.match(p.$('file-view-mode').title, /source/i)
    await p.click('file-view-mode')
    assert.deepEqual(marked(p), [4], 'in its source, the line itself')
    await p.click('file-view-mode')
    assert.deepEqual(markedBlocks(p), ['The first paragraph, over two lines.'])
  } finally { p.close() }
})

test('a range of lines marks every block it touches', async () => {
  const p = await filePage('See `docs/plan.md:4-6`.', { files: { 'docs/plan.md': plan } })
  try {
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    assert.deepEqual(markedBlocks(p), ['The first paragraph, over two lines.'])
    assert.deepEqual(Array.from(p.$('file-view-body').querySelectorAll('.md li.marked')).map((n) => n.textContent), ['one'], 'the items it touches')
  } finally { p.close() }
})

test('a line in a list marks its item, not the whole list', async () => {
  const p = await filePage('See `docs/plan.md:7`.', { files: { 'docs/plan.md': plan } })
  try {
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    assert.deepEqual(markedBlocks(p), [], 'the whole list')
    assert.deepEqual(Array.from(p.$('file-view-body').querySelectorAll('.md li.marked')).map((n) => n.textContent), ['two'])
  } finally { p.close() }
})

test('a file shown formatted runs its wrapped lines together, as GitHub shows it', async () => {
  const p = await filePage('See `docs/plan.md`.', { files: { 'docs/plan.md': plan } })
  try {
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    assert.equal(p.$('file-view-body').querySelector('.md p').textContent, 'The first paragraph, over two lines.')
    assert.equal(p.$('file-view-body').querySelector('.md p br'), null)
  } finally { p.close() }
})

test('a blank line between blocks marks the block before it', async () => {
  const p = await filePage('See `docs/plan.md:5`.', { files: { 'docs/plan.md': plan } })
  try {
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    assert.deepEqual(markedBlocks(p), ['The first paragraph, over two lines.'])
  } finally { p.close() }
})

test('a Markdown file is shown formatted, with a way to its source; other files have no such button', async () => {
  const p = await filePage('`docs/a.md` and `src/a.go`', { files: { 'docs/a.md': '# A\n', 'src/a.go': lines4 } })
  try {
    const [md, go] = Array.from(p.$('convo-log').querySelectorAll('button.file-ref'))
    await p.click(md)
    assert.equal(p.$('file-view-body').querySelector('h1').textContent, 'A')
    assert.ok(!p.$('file-view-mode').hidden)
    await p.click(p.$('file-view-mode'))
    assert.deepEqual(Array.from(p.$('file-view-body').querySelectorAll('.fv-line')).map((n) => n.textContent), ['# A'])
    await p.click('file-view-close')
    await p.click(go)
    assert.ok(p.$('file-view-mode').hidden)
  } finally { p.close() }
})

// A step's place is remembered only once its file is drawn: left while it was still loading, it is opened again as it would have
// been (at its marked line), not at the top of the "Loading…" that was there.
test('a file left while it loads opens at its line when gone back to', async () => {
  let release
  const loading = new Promise((resolve) => { release = resolve })
  const p = await filePage('See `docs/a.md`.', { files: { 'docs/a.md': '# A\n\nSee [the code](../src/a.go#L3).', 'src/a.go': loading } })
  try {
    const scrolled = []
    p.window.Element.prototype.scrollIntoView = function () { scrolled.push(this) }
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    Array.from(p.$('file-view-body').querySelectorAll('button.file-ref')).find((b) => b.textContent === 'the code').click()
    // A few turns of the page, for the link's file to be asked for (and held), as the page's other tests do.
    for (let i = 0; i < 20; i++) await new Promise((resolve) => setImmediate(resolve))
    p.$('file-view-back').click()
    release({ path: 'src/a.go', text: lines4 })
    await p.settle()
    await p.click('file-view-forward')
    assert.deepEqual(marked(p), [3])
    assert.ok(scrolled.some((n) => n.classList.contains('marked')), 'not scrolled to its line')
  } finally { p.close() }
})

// An empty file has no lines to number: the viewer says so, in its middle, whether it would be shown as code or formatted.
for (const path of ['src/empty.go', 'docs/empty.md']) {
  test('an empty file says so, with no line numbers: ' + path, async () => {
    const p = await filePage('See `' + path + '`.', { files: { [path]: '' } })
    try {
      await p.click(p.$('convo-log').querySelector('button.file-ref'))
      const body = p.$('file-view-body')
      assert.equal(body.querySelectorAll('.fv-line').length, 0, 'numbered')
      assert.equal(body.querySelector('.fv-empty').textContent, 'Empty File')
    } finally { p.close() }
  })
}

// An agent names the second of two files in one folder by its name alone: the host finds the one file of that name, and it is
// a button like the first, showing what was written, opening the file where it is.
test('a file named without its folder, found by the host, is a button that opens it where it is', async () => {
  const p = await filePage('`local-tasks/update-version.ts` and `update-info.ts` are TypeScript.', {
    files: { 'local-tasks/update-version.ts': 'a', 'local-tasks/update-info.ts': 'the info' },
    found: { 'update-info.ts': 'local-tasks/update-info.ts' },
  })
  try {
    assert.deepEqual(refs(p), ['local-tasks/update-version.ts', 'update-info.ts'])
    const bare = Array.from(p.$('convo-log').querySelectorAll('button.file-ref')).find((b) => b.textContent === 'update-info.ts')
    assert.equal(bare.title, 'Show local-tasks/update-info.ts')
    bare.click()
    await p.settle()
    const opened = p.calls.filter((c) => c.path === '/api/workspace-file').map((c) => new URLSearchParams(c.query).get('path'))
    assert.deepEqual(opened, ['local-tasks/update-info.ts'])
  } finally { p.close() }
})

// Names are asked on their own, after the paths, and only those that aren't files as written: their look walks the workspace,
// and must never hold up the paths' buttons (review #183).
test('names without a folder are asked apart, after the paths, and a failed ask leaves the paths their buttons', async () => {
  const p = await filePage('`local-tasks/update-version.ts` and `update-info.ts` and `top.md`.', {
    files: { 'local-tasks/update-version.ts': 'a', 'top.md': 'b' },
    namedFails: true,
  })
  try {
    assert.deepEqual(refs(p), ['local-tasks/update-version.ts', 'top.md'])
    const named = p.calls.filter((c) => c.path === '/api/workspace-files/named').map((c) => new URLSearchParams(c.query).getAll('name'))
    assert.deepEqual(named, [['update-info.ts']])
    const order = p.calls.map((c) => c.path).filter((x) => x.startsWith('/api/workspace-files'))
    assert.deepEqual(order, ['/api/workspace-files', '/api/workspace-files/named'])
  } finally { p.close() }
})

test('a name the host finds no one file for stays as written', async () => {
  const p = await filePage('`app.ts` is in two places.', { files: { 'src/app.ts': 'a', 'lib/app.ts': 'b' } })
  try {
    assert.deepEqual(refs(p), [])
  } finally { p.close() }
})

const svg = "<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 2 2'><script>alert(1)</script><rect width='2' height='2'/></svg>\n"

test('an image is shown as the image, named by its path, with no source or copy button', async () => {
  const image = 'data:image/png;base64,iVBORw0KGgo='
  const p = await filePage('See `icons/a.png`.', { files: { 'icons/a.png': { path: 'icons/a.png', image } } })
  try {
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    const img = p.$('file-view-body').querySelector('img')
    assert.equal(img.getAttribute('src'), image)
    assert.equal(img.alt, 'icons/a.png')
    assert.ok(p.$('file-view-mode').hidden)
    assert.ok(p.$('file-view-copy').hidden)
  } finally { p.close() }
})

test('an SVG is drawn as an image, never as part of the page, with a way to its source and back', async () => {
  const p = await filePage('See `icons/a.svg`.', { files: { 'icons/a.svg': svg } })
  try {
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    const body = p.$('file-view-body')
    const img = body.querySelector('img')
    assert.equal(img.getAttribute('src'), 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg))
    assert.equal(body.querySelector('svg, script, rect'), null, 'its markup is never in the page, so nothing in it runs')
    assert.ok(!p.$('file-view-mode').hidden)
    assert.equal(p.$('file-view-mode').textContent, 'Source')
    assert.ok(!p.$('file-view-copy').hidden, 'its source can be copied')
    await p.click('file-view-mode')
    assert.deepEqual(Array.from(body.querySelectorAll('.fv-line')).map((n) => n.textContent), [svg.trimEnd()])
    assert.equal(body.querySelector('img'), null)
    assert.equal(p.$('file-view-mode').textContent, 'Picture')
    await p.click('file-view-mode')
    assert.ok(body.querySelector('img'))
  } finally { p.close() }
})

test('an SVG named with a line is shown as its source, that line marked', async () => {
  const p = await filePage('See `a.svg:2`.', { files: { 'a.svg': '<svg>\n<rect/>\n</svg>\n' } })
  try {
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    assert.equal(p.$('file-view-body').querySelector('img'), null)
    assert.equal(p.$('file-view-body').querySelector('.fv-line.marked').textContent, '<rect/>')
    assert.equal(p.$('file-view-mode').textContent, 'Picture')
  } finally { p.close() }
})

test('an image that cannot be shown says why, as any file does', async () => {
  const p = await filePage('See `a.png`.', { files: { 'a.png': { status: 415, body: { error: "a.png has the name of an image (image/png) but isn't one", code: 'notImage' } } } })
  try {
    await p.click(p.$('convo-log').querySelector('button.file-ref'))
    assert.match(p.$('file-view-body').textContent, /isn't one/)
    assert.equal(p.$('file-view-body').querySelector('img'), null)
  } finally { p.close() }
})
