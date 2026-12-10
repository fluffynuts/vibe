// Tests of searching the Review tab's diff, in jsdom (see page.js). A big review draws a file's lines only as it comes
// near the screen, so the browser's own find can't see the rest: the page searches the diff itself. jsdom has no CSS
// highlights, so they're stood in for with a map of what each highlight holds, as search.test.js does.
'use strict'
const test = require('node:test')
const assert = require('node:assert/strict')
const { openPage } = require('./page.js')

const none = { threads: [], lastId: 0, started: '2026-10-16T10:00:00Z' }

// file is a modified file whose one hunk changes line 2 to say what.
const file = (path, what) => ({ path, status: 'modified', hunks: [{ oldStart: 1, newStart: 1, lines: [
  { kind: 'context', old: 1, new: 1, text: 'package main' },
  { kind: 'del', old: 2, text: 'var x = 1' },
  { kind: 'add', new: 2, text: what },
] }] })

const diff = [file('a.go', 'var x = needle'), file('b.go', 'var y = 2'), file('c.go', 'var z = needle + needle')]

// findPage is the Review tab of diff, its files watched for coming near the screen (seeing), none of them yet: only
// what has comments would be drawn.
async function findPage(files = diff) {
  const p = await openPage({
    routes: {
      '/api/state': { sandbox: 'box', sandboxTabs: true, review: true, conversation: true, reviewAt: '', attention: {} },
      '/api/review': { review: none, diff: files },
      '/api/review/highlight': {},
      '/api/log': { entries: [] },
    },
    storage: { 'vibe-companion-tab': 'review' },
    seeing: true,
    before: (w) => {
      // jsdom lays nothing out: each file's card is put a screen below the one before it, so the page is at the first.
      const rect = w.Element.prototype.getBoundingClientRect
      w.Element.prototype.getBoundingClientRect = function () {
        const n = /^review-file-(\d+)$/.exec(this.id || '')
        if (!n) return rect.call(this)
        const top = Number(n[1]) * 1000
        return { top, bottom: top + 900, left: 0, right: 0, width: 0, height: 900, x: 0, y: top }
      }
      w.CSS = { highlights: new Map() }
      w.Highlight = class { constructor(...ranges) { this.ranges = ranges } }
    },
  })
  return p
}

const card = (p, path) => Array.from(p.$('review-files').querySelectorAll('.review-file')).find((c) => c.dataset.path === path)
const drawn = (p, path) => !!card(p, path).querySelector(':scope > table.review-lines')
const highlighted = (p, name) => {
  const h = p.window.CSS.highlights.get(name)
  return h ? h.ranges.map((r) => r.toString()) : []
}
const type = async (p, text) => {
  const input = p.$('review-find-input')
  input.value = text
  input.dispatchEvent(new p.window.Event('input'))
  await p.settle()
}

test("the diff's lines are searched in every file, drawn or not, and the first match is gone to, drawn", async () => {
  const p = await findPage()
  try {
    assert.ok(!drawn(p, 'a.go') && !drawn(p, 'c.go'), 'nothing is drawn until it comes near the screen')
    await p.click('review-find-open')
    await type(p, 'NEEDLE')
    assert.equal(p.$('review-find-count').textContent, '1 of 3', 'matched without regard to case')
    assert.ok(drawn(p, 'a.go'), 'the file of the match gone to is drawn')
    assert.deepEqual(highlighted(p, 'review-find-current'), ['needle'])
  } finally { p.close() }
})

test('Enter goes on to the next match, into a file not drawn yet; Shift+Enter back; round at the ends', async () => {
  const p = await findPage()
  try {
    await p.click('review-find-open')
    await type(p, 'needle')
    const key = async (shiftKey) => {
      p.$('review-find-input').dispatchEvent(new p.window.KeyboardEvent('keydown', { key: 'Enter', shiftKey, bubbles: true }))
      await p.settle()
    }
    await key(false)
    assert.equal(p.$('review-find-count').textContent, '2 of 3')
    assert.ok(drawn(p, 'c.go'), 'c.go is drawn for its match')
    const current = p.window.CSS.highlights.get('review-find-current').ranges[0]
    assert.ok(card(p, 'c.go').contains(current.startContainer), 'the current match is in c.go')
    await key(false)
    await key(false)
    assert.equal(p.$('review-find-count').textContent, '1 of 3', 'round to the first')
    await key(true)
    assert.equal(p.$('review-find-count').textContent, '3 of 3', 'and back round to the last')
    assert.equal(highlighted(p, 'review-find-match').length, 3, 'every match in a drawn file is marked')
  } finally { p.close() }
})

test('files the filter hides are not searched, and no match says so', async () => {
  const p = await findPage()
  try {
    const filter = p.$('review-filter')
    filter.value = 'c.go'
    filter.dispatchEvent(new p.window.Event('input', { bubbles: true }))
    await p.settle()
    await p.click('review-find-open')
    await type(p, 'needle')
    assert.equal(p.$('review-find-count').textContent, '1 of 2', 'only c.go is searched')
    await type(p, 'haystack')
    assert.equal(p.$('review-find-count').textContent, 'No matches')
    assert.ok(p.$('review-find-input').classList.contains('nomatch'))
  } finally { p.close() }
})

test('F3 opens the search on the Review tab, and Escape closes it, its marks gone', async () => {
  const p = await findPage()
  try {
    assert.equal(p.$('review-find').hidden, true)
    p.window.document.dispatchEvent(new p.window.KeyboardEvent('keydown', { key: 'F3', bubbles: true }))
    assert.equal(p.$('review-find').hidden, false)
    assert.equal(p.window.document.activeElement, p.$('review-find-input'))
    await type(p, 'needle')
    assert.ok(highlighted(p, 'review-find-current').length)
    p.$('review-find-input').dispatchEvent(new p.window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await p.settle()
    assert.equal(p.$('review-find').hidden, true)
    assert.deepEqual(highlighted(p, 'review-find-current'), [])
    assert.deepEqual(highlighted(p, 'review-find-match'), [])
  } finally { p.close() }
})

// The browser's own find sees only the files drawn so far: on the Review tab, Ctrl+F (Cmd+F) opens the tab's search instead. Pressed
// again in that search, it is the browser's, for whatever else the page shows.
test("Ctrl+F or Cmd+F opens the Review tab's search; again from inside it, and on other tabs, it is the browser's", async () => {
  const p = await findPage()
  try {
    const press = (opts, at = p.window.document) => {
      const ev = new p.window.KeyboardEvent('keydown', { key: 'f', bubbles: true, cancelable: true, ...opts })
      at.dispatchEvent(ev)
      return ev.defaultPrevented
    }
    assert.equal(press({ ctrlKey: true }), true, 'taken from the browser')
    assert.equal(p.$('review-find').hidden, false)
    assert.equal(p.window.document.activeElement, p.$('review-find-input'))
    assert.equal(press({ ctrlKey: true }, p.$('review-find-input')), false, 'again, inside the search: the browser’s')
    p.$('review-find-input').dispatchEvent(new p.window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    assert.equal(press({ metaKey: true }), true, 'Cmd+F too')
    assert.equal(p.window.document.activeElement, p.$('review-find-input'))
    assert.equal(press({ ctrlKey: true, shiftKey: true }), false, 'Ctrl+Shift+F is something else')
    await p.click('tab-conversation')
    assert.equal(press({ ctrlKey: true }), false, 'another tab: the browser’s')
  } finally { p.close() }
})
