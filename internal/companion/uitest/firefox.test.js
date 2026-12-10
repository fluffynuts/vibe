// Tests of the companion page in a real Firefox (Playwright's), for what
// jsdom can't show: layout, hover, and how a real browser hands out pointer
// events. Run by `node --test` from firefox_test.go, which serves the page
// (VIBE_PAGE_URL) for a repository where a.txt's lines 20-22 are changed,
// and main.go's line 4.
// Needs `npm ci` and `npx playwright install firefox` in this folder.
'use strict'
const test = require('node:test')
const assert = require('node:assert/strict')
const { firefox } = require('playwright')

const URL = process.env.VIBE_PAGE_URL
const plusSel = (label) => `[aria-label="Comment on line ${label}"]`

let browser
test.before(async () => { browser = await firefox.launch() })
test.after(async () => { if (browser) await browser.close() })

// endedByClose says an error in a route's handler is its page being closed under it: a poll still being fetched when a test closes its page
// has its request or response disposed ("Request context disposed", "Response has been disposed"). That is the end of the test, not a
// failure; left to throw, it was an unhandled rejection that failed whole CI runs in which every test had passed. The page counts as
// closed only after its close has disposed of what was in flight, so isClosed() can still be false then (5 times in 40, tried
// 2026-11-27): the error's own words are what say so. Any other error is still the test's.
const endedByClose = (page, e) => page.isClosed() || /Request context disposed|Response has been disposed|has been closed/.test(String(e && e.message))

// stateWith serves /api/state as the server answers it, with patch merged in.
const stateWith = (page, patch) => async (route) => {
  try {
    const state = await (await route.fetch()).json()
    await route.fulfill({ contentType: 'application/json', body: JSON.stringify(Object.assign(state, patch)) })
  } catch (e) {
    if (!endedByClose(page, e)) throw e
  }
}

// reviewPage opens the page on its Review tab (before, if given, gets the page first: to route its calls, say), the diff drawn, and a.txt's card coloured: each side's colours arriving
// draws the card afresh (redrawCard), even for plain text that gains none, which takes away a selection in it, the
// hover that shows a line's +, and a drag under way. Not waited for, they landed in the middle of a test on a slow runner
// (a drag between two +s found the second not shown, on macOS CI). Counting the card's redraws can't tell: a whole
// review's redraw (its options arriving, say) takes the card away too. So the page notes the card as it is when the last
// side's colours are read, which is before they are drawn (the page's own handling of them follows in the same chain of
// promises, so nothing else can be drawn in between), and the card that replaces that one has them. Watched from the
// page's first moment, as the colours can come before the diff is seen here; polled, as the page's policy forbids the
// eval Playwright's own waiting uses.
async function reviewPage(before) {
  const page = await browser.newPage({ viewport: { width: 1400, height: 1000 } })
  if (before) await before(page)
  await page.addInitScript(() => {
    // The card keeps its element when drawn afresh (a smooth scroll to it would be dropped otherwise): its lines are new.
    const card = () => { const c = document.querySelector('.review-file[data-path="a.txt"]'); return c && c.querySelector(':scope > table') }
    const json = Response.prototype.json
    let landed = 0
    Response.prototype.json = function () {
      const url = new URL(this.url || 'about:blank')
      const ours = url.pathname === '/api/review/highlight' && url.searchParams.get('path') === 'a.txt'
      return json.call(this).then((body) => {
        if (ours && ++landed === 2) window.vibeTestCardBeforeColours = card()
        return body
      })
    }
    window.vibeTestColoured = () => landed >= 2 && card() !== null && card() !== window.vibeTestCardBeforeColours
  })
  await page.goto(URL)
  await page.click('#tab-review')
  await page.waitForSelector(plusSel('R20'), { state: 'attached' })
  let coloured = false
  for (let i = 0; i < 100 && !(coloured = await page.evaluate(() => window.vibeTestColoured())); i++) await page.waitForTimeout(50)
  assert.ok(coloured, "a.txt's card was drawn with both sides' colours within 5s")
  return page
}

// hoverPlus hovers a line's number, where its + shows, and gives the + once it shows: a box read of one not shown is null.
async function hoverPlus(page, label) {
  const plus = page.locator(plusSel(label))
  await plus.evaluate((el) => el.closest('td').scrollIntoView({ block: 'center' }))
  await page.hover(`td:has(> ${plusSel(label)})`)
  await plus.waitFor({ state: 'visible', timeout: 5000 })
  return plus
}

const composerSays = (page) => page.locator('.review-compose-head').textContent()

test("a review comment's emoji list opens at the colon being typed, over the box, and Tab puts the character in", async () => {
  const page = await reviewPage()
  try {
    await (await hoverPlus(page, 'R20')).click()
    const box = page.locator('textarea[aria-label="Your comment"]')
    await box.click()
    await page.keyboard.type('looks good :roc')
    const list = page.locator('.review-composer ul.emoji')
    await list.waitFor({ state: 'visible', timeout: 5000 })
    const [l, b] = [await list.boundingBox(), await box.boundingBox()]
    assert.ok(l.x >= b.x - 1 && l.x + l.width <= b.x + b.width + 1, 'the list is not over the box: ' + JSON.stringify({ l, b }))
    assert.ok(Math.abs(l.y + l.height - b.y) < 60 || Math.abs(l.y - b.y) < 60, 'the list is far from the line typed on: ' + JSON.stringify({ l, b }))
    await page.keyboard.press('Tab')
    assert.equal(await box.inputValue(), 'looks good 🚀 ')
    assert.equal(await list.isVisible(), false)
  } finally { await page.close() }
})

test('Shift-click makes a range on one side', async () => {
  const page = await reviewPage()
  try {
    await (await hoverPlus(page, 'R20')).click()
    // Said apart from the range: macOS CI once ended with a comment on R22 alone, so either this click opened nothing or what
    // it opened was gone by the Shift-click.
    assert.equal(await composerSays(page), 'Add a comment on line R20', 'the first click opened no comment on R20')
    await (await hoverPlus(page, 'R22')).click({ modifiers: ['Shift'] })
    assert.equal(await composerSays(page), 'Add a comment on lines R20–R22')
  } finally { await page.close() }
})

// An unchanged line's + to click is the left column's, the old file's; a
// changed line's new + is in the middle column.
test('Shift-click from the left column to the middle one ranges on the side both rows share', async () => {
  const page = await reviewPage()
  try {
    await (await hoverPlus(page, 'L18')).click()
    await (await hoverPlus(page, 'R22')).click({ modifiers: ['Shift'] })
    assert.equal(await composerSays(page), 'Add a comment on lines R18–R22')
  } finally { await page.close() }
})

test("dragging one + onto another moves the comment being written, keeping its text", async () => {
  const page = await reviewPage()
  try {
    await (await hoverPlus(page, 'R20')).click()
    await page.fill('.review-compose-text', 'kept')
    const from = await (await hoverPlus(page, 'R20')).boundingBox()
    await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2)
    await page.mouse.down()
    const to = await (await hoverPlus(page, 'R23')).boundingBox()
    await page.mouse.move(to.x + to.width / 2, to.y + to.height / 2, { steps: 5 })
    await page.mouse.up()
    assert.equal(await composerSays(page), 'Add a comment on line R23')
    assert.equal(await page.inputValue('.review-compose-text'), 'kept')
  } finally { await page.close() }
})

// The lines a comment is on stand out on their own side, over a changed
// line's colour too; the other side is left alone.
test("a range's lines are marked on their side, over the colour of changed lines", async () => {
  const page = await reviewPage()
  try {
    await (await hoverPlus(page, 'R20')).click()
    await (await hoverPlus(page, 'R21')).click({ modifiers: ['Shift'] })
    // The code cells of new lines 21 (in the range) and 22 (not), both
    // added, and of old line 21, beside the first.
    const look = (side, line) => page.evaluate(([side, line]) => {
      const plus = document.querySelector(`[aria-label="Comment on line ${side === 'new' ? 'R' : 'L'}${line}"]`)
      const num = plus.closest('td')
      const code = num.nextElementSibling.nextElementSibling
      const css = (el) => { const s = getComputedStyle(el); return s.backgroundColor + ' ' + s.backgroundImage + ' ' + s.boxShadow }
      return { num: css(num), code: css(code) }
    }, [side, line])
    const inRange = await look('new', 21)
    const outside = await look('new', 22)
    const otherSide = await look('old', 21)
    const otherSideOutside = await look('old', 22)
    assert.notEqual(inRange.code, outside.code, 'the code stands out')
    assert.notEqual(inRange.num, outside.num, 'and its number')
    assert.equal(otherSide.code, otherSideOutside.code, 'the old side is left alone')
  } finally { await page.close() }
})


// withReview serves /api/review as the server answers it, changed by patch(body) (body: { review, diff }).
const withReview = (page, patch) => page.route(/\/api\/review(\?|$)/, async (route) => {
  try {
    const body = await (await route.fetch()).json()
    patch(body)
    await route.fulfill({ contentType: 'application/json', body: JSON.stringify(body) })
  } catch (e) {
    if (!endedByClose(page, e)) throw e
  }
})

// A long path and a long label would wrap a file's header onto two lines: the path gives way from the left instead, its name last,
// and the label from its end, so the header stays one line. (The file added here can't be coloured, being made up: the long note that
// says so gives way too.)
test("a long path gives way from the left, keeping its name, and a long label from its end: the header stays one line", async () => {
  const long = 'library/base/clipboard-bridge/agent-files/.local/share/vibe/clipboard-page.html'
  const page = await reviewPage((p) => withReview(p, (body) => {
    if (body.diff) {
      const main = body.diff.find((f) => f.path === 'main.go')
      if (main && !body.diff.some((f) => f.path === long)) body.diff.push(Object.assign({}, main, { path: long }))
    }
    body.review.order = [{ file: long, label: 'clipboard: toasts replace the status line, and the gaps on the page are all the same' }]
  }))
  try {
    await page.setViewportSize({ width: 900, height: 1000 })
    const seen = await page.evaluate((long) => {
      const head = document.querySelector(`.review-file[data-path="${long}"] > header`)
      const short = document.querySelector('.review-file[data-path="a.txt"] > header')
      const dir = head.querySelector('.review-path .dir')
      const name = head.querySelector('.review-path .name')
      const stop = head.querySelector('.review-stop')
      const text = dir.querySelector('bdi').firstChild
      const charBox = (i) => { const r = document.createRange(); r.setStart(text, i); r.setEnd(text, i + 1); return r.getBoundingClientRect() }
      const box = dir.getBoundingClientRect()
      return {
        tall: head.getBoundingClientRect().height, short: short.getBoundingClientRect().height,
        nameWhole: name.scrollWidth <= name.clientWidth + 1,
        dirCut: dir.scrollWidth > dir.clientWidth + 1,
        lastShown: charBox(text.length - 1).right <= box.right + 1 && charBox(text.length - 1).left >= box.left - 1,
        firstHidden: charBox(0).right <= box.left + 1,
        stopCut: stop.scrollWidth > stop.clientWidth + 1,
      }
    }, long)
    assert.ok(seen.tall < seen.short * 1.5, `the long header is ${seen.tall}px tall, a one-line one ${seen.short}px: it wrapped`)
    assert.ok(seen.nameWhole, "the file's name was cut")
    assert.ok(seen.dirCut, 'the folders were not cut, at 900px')
    assert.ok(seen.lastShown, 'the folder nearest the name is not in sight: the path was cut from the wrong end')
    assert.ok(seen.firstHidden, 'the start of the path is in sight: the path was cut from the wrong end')
    assert.ok(seen.stopCut, 'the long label was not cut')
  } finally { await page.close() }
})

// A rename's paths are the header's items, as a path's are: however little room the new path's folders have, its name keeps its
// distance from the arrow.
test("a renamed file's new name keeps its distance from the arrow at every width", async () => {
  const from = 'library/base/clipboard-bridge/agent-files/.local/share/vibe/old-clipboard-page.html'
  const to = 'library/base/clipboard-bridge/agent-files/.local/share/vibe/clipboard-page.html'
  const page = await reviewPage((p) => withReview(p, (body) => {
    if (!body.diff) return
    const main = body.diff.find((f) => f.path === 'main.go')
    if (main && !body.diff.some((f) => f.path === to)) body.diff.push(Object.assign({}, main, { path: to, oldPath: from, status: 'renamed' }))
  }))
  try {
    // At every width, down to where the new folders have no room at all: the name never comes against the arrow.
    for (let width = 900; width >= 420; width -= 40) {
      await page.setViewportSize({ width, height: 1000 })
      const seen = await page.evaluate((to) => {
        const head = document.querySelector(`.review-file[data-path="${to}"] > header`)
        // The arrow itself, not its box, which holds the spaces either side of it.
        const text = head.querySelector('.review-path .arrow').firstChild
        const range = document.createRange()
        range.setStart(text, text.data.indexOf('→'))
        range.setEnd(text, text.data.indexOf('→') + 1)
        const arrow = range.getBoundingClientRect()
        const name = head.querySelectorAll('.review-path .name')[1].getBoundingClientRect()
        return { gap: name.left - arrow.right, sameLine: Math.abs(name.top - arrow.top) < 2 }
      }, to)
      if (seen.sameLine) assert.ok(seen.gap >= 4, `${width}px: the new name is ${Math.round(seen.gap)}px from the arrow`)
    }
  } finally { await page.close() }
})

// Going to a comment puts it just under its file's header, pinned below the bar: that file's header, however tall, not the first's.
test("going to a comment puts it below its own file's header, taller than the first file's", async () => {
  const page = await reviewPage((p) => withReview(p, (body) => {
    body.review.threads = (body.review.threads || []).concat([{ id: 900, file: 'main.go', side: 'new', line: 4, status: 'open',
      comments: [{ author: 'agent', body: 'a comment on main.go', at: '2026-11-20T10:00:00Z' }] }])
    body.review.lastId = Math.max(body.review.lastId || 0, 900)
  }))
  try {
    await page.waitForSelector('#review-thread-900', { state: 'attached' })
    // Short enough that the comment can be scrolled right up under the header.
    await page.setViewportSize({ width: 1400, height: 400 })
    // As a header wrapped onto more lines is (set from script: the page's policy refuses a style sheet of the test's own).
    await page.evaluate(() => { document.querySelector('.review-file[data-path="main.go"] > header').style.paddingBottom = '40px' })
    await page.click('#review-next-comment')
    let last = null
    let pos = null
    for (let i = 0; i < 100; i++) {
      pos = await page.evaluate(() => ({
        thread: document.getElementById('review-thread-900').getBoundingClientRect().top,
        head: document.querySelector('.review-file[data-path="main.go"] > header').getBoundingClientRect().bottom,
        bar: document.querySelector('#panel-review > .bar').getBoundingClientRect().bottom,
      }))
      if (last && Math.abs(last.thread - pos.thread) < 0.5) break
      last = pos
      await page.waitForTimeout(50)
    }
    assert.ok(pos.thread - pos.bar < 150, `the comment was not scrolled up under the bar (it is ${Math.round(pos.thread - pos.bar)}px below it)`)
    assert.ok(pos.thread >= pos.head, `the comment (top ${Math.round(pos.thread)}) is under its file's header (bottom ${Math.round(pos.head)})`)
  } finally { await page.close() }
})

// selectNewSide selects, in the split diff of a.txt, from the start of new line `from`'s code to the end of new line
// `to`'s: the rows between hold old-side cells too, which a native Range takes in whole.
const selectNewSide = (page, from, to) => page.evaluate(([from, to]) => {
  const code = (n) => document.querySelector(`[aria-label="Comment on line R${n}"]`).closest('td').nextElementSibling.nextElementSibling
  const start = code(from)
  const end = code(to)
  start.scrollIntoView({ block: 'center' })
  window.getSelection().setBaseAndExtent(start, 0, end, end.childNodes.length)
}, [from, to])

// paintedSelection gives, once a frame has been drawn, where the selection's painted marks are, each with the side
// of the diff under its middle, and where the new side's own text of the selection is: the rects of the Range that
// land on a new-side cell.
const paintedSelection = (page) => page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => {
  const sideAt = (x, y) => {
    const marks = document.getElementById('split-selection-overlay')
    marks.style.display = 'none' // its marks don't take the pointer, but are looked through anyway, to be sure
    const under = document.elementFromPoint(x, y)
    marks.style.display = ''
    const cell = under && under.closest('[data-side]')
    return cell ? cell.dataset.side + (cell.classList.contains('code') ? '' : ' ' + cell.className) : null
  }
  const marks = Array.from(document.querySelectorAll('.split-selection-mark')).map((m) => {
    const r = m.getBoundingClientRect()
    return { top: Math.round(r.top), left: Math.round(r.left), side: sideAt(r.left + 1, r.top + r.height / 2) }
  })
  const text = Array.from(window.getSelection().getRangeAt(0).getClientRects())
    .filter((r) => sideAt(r.left + 1, r.top + r.height / 2) === 'new')
    .map((r) => ({ top: Math.round(r.top), left: Math.round(r.left) }))
  resolve({ marks, text })
}))))

test('a selection begun on one side of a split diff is painted on that side alone', async () => {
  const page = await reviewPage()
  try {
    await selectNewSide(page, 18, 24)
    const { marks, text } = await paintedSelection(page)
    // The selection as it was is said with a failure, as the browser's state is all there is to go on afterwards.
    const selection = await page.evaluate(() => { const s = window.getSelection(); return { ranges: s.rangeCount, collapsed: s.isCollapsed, onThePage: !!(s.anchorNode && s.anchorNode.isConnected) } })
    assert.ok(marks.length >= 7, `the seven new lines are painted (${marks.length} marks; the selection: ${JSON.stringify(selection)})`)
    assert.deepEqual(marks.filter((m) => m.side !== 'new'), [], "every mark is on the new side's code: none on the old side, nor on a line number or sign")
    // The browser's own highlight is off for the diff's cells, and what is in them, on both sides: only the marks show.
    const nativeHighlights = await page.evaluate(() => {
      const code = (side, n) => document.querySelector(`[aria-label="Comment on line ${side}${n}"]`).closest('td').nextElementSibling.nextElementSibling
      return [code('R', 20), code('L', 20), code('R', 18)].flatMap((cell) => [cell, ...cell.querySelectorAll('*')])
        .map((el) => getComputedStyle(el, '::selection').backgroundColor)
        .filter((colour) => colour !== 'rgba(0, 0, 0, 0)' && colour !== 'transparent')
    })
    assert.deepEqual(nativeHighlights, [], "the browser's own highlight shows in the diff's cells")
    assert.deepEqual(marks.map(({ top, left }) => ({ top, left })), text, 'the marks are where the selected new-side text is')
  } finally { await page.close() }
})

test('the painted selection moves with the diff as it scrolls', async () => {
  const page = await reviewPage()
  try {
    await page.setViewportSize({ width: 1400, height: 360 }) // short enough that the diff scrolls
    await selectNewSide(page, 18, 24)
    const before = await paintedSelection(page)
    // The diff's own scroller, whichever element that is, scrolled as a wheel would.
    const scrolled = await page.evaluate(() => {
      let el = document.querySelector('[aria-label="Comment on line R20"]').closest('td')
      while (el && !(el.scrollHeight > el.clientHeight && /auto|scroll/.test(getComputedStyle(el).overflowY))) el = el.parentElement
      const scroller = el || document.scrollingElement
      const was = scroller.scrollTop
      scroller.scrollTop += 60
      return { by: scroller.scrollTop - was, what: scroller.id || scroller.className || scroller.tagName }
    })
    assert.ok(scrolled.by > 0, `the diff scrolled (${scrolled.what} moved ${scrolled.by}px)`)
    const after = await paintedSelection(page)
    assert.notDeepEqual(after.text, before.text, 'the diff scrolled')
    assert.deepEqual(after.marks.map(({ top, left }) => ({ top, left })), after.text, 'the marks are still where the selected text is')
  } finally { await page.close() }
})

// Code is coloured once its file is near the screen, and the colours show.
// Colours arrive a file at a time, each redrawing the diff: so each step
// here is one call into the page, finding what it needs as it then is.
// (Polled from here: the page's policy forbids the eval Playwright's own
// waiting uses.)
test('code is coloured by its language', async () => {
  const page = await reviewPage()
  try {
    await page.evaluate(() => document.querySelector('.review-file[data-path="main.go"]').scrollIntoView())
    const look = () => page.evaluate(() => {
      const kw = document.querySelector('.review-file[data-path="main.go"] .hl-kw')
      return kw && [getComputedStyle(kw).color, getComputedStyle(kw.closest('td')).color]
    })
    let colours = null
    for (let i = 0; i < 100 && !(colours = await look()); i++) await page.waitForTimeout(50)
    assert.ok(colours, 'main.go was coloured within 5s')
    assert.notEqual(colours[0], colours[1], 'a keyword stands out from plain code')
  } finally { await page.close() }
})

// The comments pane slides in over the diff, below the review's bar: the
// diff isn't resized for it.
test('the comments pane slides in over the diff, without resizing it', async () => {
  const page = await reviewPage()
  try {
    const box = (sel) => page.evaluate((sel) => { const r = document.querySelector(sel).getBoundingClientRect(); return { left: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width } }, sel)
    const before = await box('.review-main')
    await page.click('#review-comments-open')
    let pane = null
    for (let i = 0; i < 40; i++) {
      pane = await box('#review-comments')
      if (Math.abs(pane.right - 1400) < 1) break
      await page.waitForTimeout(50)
    }
    assert.ok(Math.abs(pane.right - 1400) < 1, 'flush with the right edge once in: ' + JSON.stringify(pane))
    const bar = await box('#panel-review > .bar')
    assert.ok(pane.top >= bar.bottom - 1, 'below the bar')
    assert.equal((await box('.review-main')).width, before.width, 'the diff not resized')
  } finally { await page.close() }
})

// A toast is never hidden: not by the comments pane, nor a dialog.
test('a toast shows over the comments pane', async () => {
  const page = await reviewPage()
  try {
    await page.click('#review-comments-open')
    // Once it's all the way in.
    for (let i = 0; i < 40 && Math.abs(await page.evaluate(() => document.getElementById('review-comments').getBoundingClientRect().right) - 1400) >= 1; i++) await page.waitForTimeout(50)
    // A paste with no clipboard page to take it: the page says so, in a toast.
    // (Firefox ignores data given to a made-up paste event: it's set on it.)
    await page.evaluate(() => {
      const ev = new Event('paste', { bubbles: true, cancelable: true })
      Object.defineProperty(ev, 'clipboardData', { value: { files: [new File(['png'], 'shot.png', { type: 'image/png' })], getData: () => '' } })
      document.querySelector('#review-files').dispatchEvent(ev)
    })
    const onTop = () => page.evaluate(() => {
      const t = document.getElementById('toast')
      if (t.hidden) return null
      const r = t.getBoundingClientRect()
      const at = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2)
      return !!at && (at === t || t.contains(at))
    })
    let seen = null
    for (let i = 0; i < 40 && (seen = await onTop()) === null; i++) await page.waitForTimeout(50)
    assert.equal(seen, true, 'the toast is what shows where it is')
    const where = await page.evaluate(() => { const r = document.getElementById('toast').getBoundingClientRect(); return [Math.round(innerWidth - r.right), Math.round(innerHeight - r.bottom)] })
    assert.deepEqual(where, [16, 16], 'in its place, bottom right')
  } finally { await page.close() }
})

// conversationPage opens the page on its Conversation tab, the model and
// effort drop-downs drawn, at width pixels wide.
async function conversationPage(width) {
  const page = await browser.newPage({ viewport: { width, height: 900 } })
  await page.goto(URL)
  await page.click('#tab-conversation')
  await page.waitForSelector('#choice-model option:nth-child(3)', { state: 'attached' })
  return page
}

const box = (page, sel) => page.locator(sel).boundingBox()

// Stop is shown and every box read in one turn of the page: its conversation poll hides Stop again whenever the agent isn't
// running (every 700 ms), so a poll that landed between showing it and a later measurement left it unrendered, and its box
// null (seen on a slow CI runner).
const stopShownAndMeasured = (page) => page.evaluate(() => {
  const rect = (id) => { const r = document.getElementById(id).getBoundingClientRect(); return { x: r.x, y: r.y, width: r.width, height: r.height } }
  const before = rect('convo-choice')
  document.getElementById('convo-stop').hidden = false
  return { before, during: rect('convo-choice'), send: rect('convo-send'), stop: rect('convo-stop') }
})

test('the model and effort stay where they are while Stop comes and goes, wide and narrow', async () => {
  for (const width of [1500, 1000, 600]) {
    const page = await conversationPage(width)
    try {
      const { before, during, send, stop } = await stopShownAndMeasured(page)
      assert.deepEqual(during, before, `at ${width}px wide, Stop appearing moved them`)
      assert.ok(stop.width > 0 && stop.height > 0, `at ${width}px, Stop wasn't drawn`)
      assert.ok(stop.x + stop.width <= during.x || stop.y >= during.y + during.height, `at ${width}px, Stop overlaps them`)
      assert.ok(send.x + send.width <= page.viewportSize().width, `at ${width}px, Send is off the page`)
    } finally { await page.close() }
  }
})

test('the model and effort are centred under the prompt when there is room, and on a row of their own when there is not', async () => {
  const wide = await conversationPage(1500)
  try {
    const form = await box(wide, '#convo-form')
    const group = await box(wide, '#convo-choice')
    assert.ok(Math.abs((group.x + group.width / 2) - (form.x + form.width / 2)) <= 2, 'centred in the form')
    const send = await box(wide, '#convo-send')
    assert.ok(Math.abs(group.y + group.height / 2 - (send.y + send.height / 2)) <= 12, 'on the same row as Send')
  } finally { await wide.close() }
  const narrow = await conversationPage(600)
  try {
    const form = await box(narrow, '#convo-form')
    const group = await box(narrow, '#convo-choice')
    const send = await box(narrow, '#convo-send')
    assert.ok(group.y + group.height <= send.y, 'above Send')
    assert.ok(Math.abs((group.x + group.width / 2) - (form.x + form.width / 2)) <= 2, 'centred in the form')
    assert.ok(group.x >= 0 && group.x + group.width <= 600, 'on the page')
  } finally { await narrow.close() }
})

test('the bubble over the info button moves nothing, and stays on the page', async () => {
  for (const width of [1500, 600]) {
    const page = await conversationPage(width)
    try {
      const watched = ['#convo-input', '#convo-send', '#choice-model-box', '#choice-ran', '#convo-log']
      const before = await Promise.all(watched.map((sel) => box(page, sel)))
      await page.click('#choice-info')
      await page.waitForSelector('#choice-bubble:not([hidden])')
      const after = await Promise.all(watched.map((sel) => box(page, sel)))
      assert.deepEqual(after, before, `at ${width}px wide, opening the bubble moved something`)
      const bubble = await box(page, '#choice-bubble')
      assert.ok(bubble.x >= 0 && bubble.x + bubble.width <= width, `at ${width}px, the bubble runs off the page: ${JSON.stringify(bubble)}`)
      assert.ok(bubble.y >= 0, `at ${width}px, the bubble runs off the top`)
    } finally { await page.close() }
  }
})

test('the drop-downs are the same size whatever they hold, so the lists arriving moves nothing', async () => {
  const page = await conversationPage(1500)
  try {
    const sizes = () => Promise.all(['#choice-model-box .fs-trigger', '#choice-effort', '#convo-choice'].map((sel) => box(page, sel)))
    const full = await sizes()
    await page.evaluate(() => {
      for (const id of ['choice-model', 'choice-effort']) {
        const select = document.getElementById(id)
        select.replaceChildren(Object.assign(document.createElement('option'), { value: '', textContent: 'Default' }))
      }
    })
    const bare = await sizes()
    assert.deepEqual(bare.map((b) => b.width), full.map((b) => b.width), 'what they hold changed how wide they are')
    const group = bare[2]
    assert.deepEqual(await box(page, '#convo-choice'), group)
  } finally { await page.close() }
})

test('the spinner coming and going moves nothing in the widget', async () => {
  for (const width of [1500, 600]) {
    const page = await conversationPage(width)
    try {
      const watched = ['#convo-choice', '#choice-model-box', '#choice-effort', '#choice-info', '#convo-send']
      const read = () => Promise.all(watched.map((sel) => box(page, sel)))
      await page.evaluate(() => { document.getElementById('choice-spinner').hidden = true })
      const without = await read()
      await page.evaluate(() => { document.getElementById('choice-spinner').hidden = false })
      const spinning = await read()
      assert.deepEqual(spinning, without, `at ${width}px wide, the spinner moved something`)
      const spinner = await box(page, '#choice-spinner')
      const model = await box(page, '#choice-model-box')
      assert.ok(spinner.x + spinner.width <= model.x, `at ${width}px, the spinner isn't to the left of the model drop-down`)
    } finally { await page.close() }
  }
})

// The model panel opens upwards from the foot of the page, and has to stay on the page whatever its width; typing narrows it.
test('the model panel opens on the page at any width, narrows as it is typed into, and closes with Escape', async () => {
  for (const width of [1500, 600]) {
    const page = await conversationPage(width)
    try {
      await page.click('#choice-model-box .fs-trigger')
      await page.waitForSelector('#choice-model-box .fs-panel:not([hidden])')
      const panel = await box(page, '#choice-model-box .fs-panel')
      assert.ok(panel.x >= 0 && panel.x + panel.width <= width, `at ${width}px, the panel runs off the side: ${JSON.stringify(panel)}`)
      assert.ok(panel.y >= 0, `at ${width}px, the panel runs off the top: ${JSON.stringify(panel)}`)
      const trigger = await box(page, '#choice-model-box .fs-trigger')
      assert.ok(panel.y + panel.height <= trigger.y + 1, `at ${width}px, the panel isn't above the button it opened from`)
      const all = await page.locator('#choice-model-box .fs-opt:visible').count()
      const texts = await page.locator('#choice-model-box .fs-opt').allTextContents()
      await page.keyboard.type('haiku')
      const narrowed = await page.locator('#choice-model-box .fs-opt:visible').count()
      assert.ok(narrowed >= 1 && narrowed < all, `typing didn't narrow the list (${all} then ${narrowed}); the models: ${JSON.stringify(texts)}; the filter has ${JSON.stringify(await page.inputValue('#choice-model-box .fs-filter'))}`)
      await page.keyboard.press('Escape')
      assert.ok(await page.locator('#choice-model-box .fs-panel').isHidden(), 'Escape left the panel open')
      assert.equal(await page.evaluate(() => document.activeElement.id), 'choice-model-button')
    } finally { await page.close() }
  }
})

// Arrowing through a long list has to keep the row it is on in view (jsdom has no scrolling, so only a browser can say).
test('arrowing down a long model list keeps the active row inside the list', async () => {
  const page = await conversationPage(1500)
  try {
    await page.evaluate(() => {
      const select = document.getElementById('choice-model')
      for (let i = 0; i < 40; i++) select.append(Object.assign(document.createElement('option'), { value: 'vendor/model-' + i, textContent: 'Vendor model ' + i }))
    })
    await page.click('#choice-model-box .fs-trigger')
    await page.waitForSelector('#choice-model-box .fs-opt:nth-of-type(30)', { state: 'attached' })
    for (let i = 0; i < 30; i++) {
      await page.keyboard.press('ArrowDown')
      const rows = await page.evaluate(() => {
        const list = document.querySelector('#choice-model-box .fs-list').getBoundingClientRect()
        const row = document.querySelector('#choice-model-box .fs-opt.active').getBoundingClientRect()
        return { listTop: list.top, listBottom: list.bottom, top: row.top, bottom: row.bottom }
      })
      assert.ok(rows.top >= rows.listTop - 1 && rows.bottom <= rows.listBottom + 1, `after ${i + 1} presses, the active row is outside the list: ${JSON.stringify(rows)}`)
    }
  } finally { await page.close() }
})

// A choice is saved with the control disabled; the keyboard user's place in the page must survive that.
test('after choosing with Enter, focus is on the model button, and Tab goes on to the effort drop-down', async () => {
  const page = await conversationPage(1500)
  try {
    await page.click('#choice-model-box .fs-trigger')
    await page.keyboard.type('haiku')
    await page.keyboard.press('Enter')
    // Saved when the button is let be used again (polled: the page's policy forbids waitForFunction).
    for (let i = 0; i < 60 && await page.evaluate(() => document.getElementById('choice-model-button').disabled); i++) await page.waitForTimeout(50)
    assert.ok(!await page.evaluate(() => document.getElementById('choice-model-button').disabled), 'the choice was never saved')
    const focused = await page.evaluate(() => document.activeElement.id || document.activeElement.tagName)
    assert.equal(focused, 'choice-model-button', `focus was lost after the choice was kept: it is on ${focused}`)
    await page.keyboard.press('Tab')
    assert.equal(await page.evaluate(() => document.activeElement.id), 'choice-effort')
  } finally { await page.close() }
})

test('the longest everyday entries fit their drop-downs without being cut off', async () => {
  const page = await conversationPage(1500)
  try {
    const fits = await page.evaluate(() => {
      const measure = document.createElement('canvas').getContext('2d')
      const out = {}
      for (const [id, texts] of [['choice-model', ['Default (Opus 5.5)', 'Sonnet 5.5', 'Fable 5.1', 'Haiku 5.5']], ['choice-effort', ['Default effort', 'Medium effort', 'Extra High effort']]]) {
        // The model drop-down is a button over the native select (see syncFilterSelect).
        const select = id === 'choice-model' ? document.querySelector('#choice-model-box .fs-trigger') : document.getElementById(id)
        const style = getComputedStyle(select)
        measure.font = style.font
        // room for the text: the box, less its padding and the arrow the browser draws
        const room = select.getBoundingClientRect().width - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight) - 26
        out[id] = texts.map((t) => ({ t, width: Math.round(measure.measureText(t).width), room: Math.round(room) }))
      }
      return out
    })
    for (const rows of Object.values(fits)) for (const r of rows) assert.ok(r.width <= r.room, `"${r.t}" is ${r.width}px wide, and has ${r.room}px`)
  } finally { await page.close() }
})

test('Send stays on one line at every width, wherever the widget is on the row or above it', async () => {
  for (const width of [520, 700, 900, 1000, 1100, 1200, 1300, 1400, 1500, 1700, 1900]) {
    const page = await conversationPage(width)
    try {
      const send = await box(page, '#convo-send')
      const oneLine = await page.evaluate(() => {
        const b = document.getElementById('convo-send')
        return b.getBoundingClientRect().height <= parseFloat(getComputedStyle(b).lineHeight || 20) + parseFloat(getComputedStyle(b).paddingTop) * 2 + 8
      })
      assert.ok(oneLine, `at ${width}px wide, Send wraps (it is ${Math.round(send.width)}x${Math.round(send.height)}; the widget is ${Math.round((await box(page, '#convo-choice')).width)}px, the form ${Math.round((await box(page, '#convo-form')).width)}px)`)
      const group = await box(page, '#convo-choice')
      const form = await box(page, '#convo-form')
      assert.ok(group.x >= form.x - 1 && group.x + group.width <= form.x + form.width + 1, `at ${width}px wide, the widget runs out of the form: ${JSON.stringify(group)} in ${JSON.stringify(form)}`)
    } finally { await page.close() }
  }
})

// toolsPage opens the Conversation tab on a conversation that is whatever events() says it is, asked again
// every time the page polls.
async function toolsPage(events, running) {
  const page = await browser.newPage({ viewport: { width: 1100, height: 700 } })
  const at = { events, running }
  await page.route(/\/api\/conversation\?/, (route) => {
    const after = Number(new (require('node:url').URL)(route.request().url()).searchParams.get('after')) || 0
    route.fulfill({ contentType: 'application/json', body: JSON.stringify({ events: at.events.filter((e) => e.seq > after), last: at.events.reduce((m, e) => Math.max(m, e.seq), 0), running: at.running }) })
  })
  await page.goto(URL)
  await page.click('#tab-conversation')
  await page.waitForSelector('#convo-log .msg.agent')
  return Object.assign(page, { at })
}

const sayEv = (seq, text) => ({ seq, kind: 'agent', agent: { type: 'assistant', message: { content: [{ type: 'text', text }] } } })
const useEv = (seq) => ({ seq, kind: 'agent', agent: { type: 'assistant', message: { content: [{ type: 'tool_use', name: 'Bash', input: { command: 'echo ' + seq } }] } } })
const outEv = (seq) => ({ seq, kind: 'agent', agent: { type: 'user', message: { content: [{ type: 'tool_result', content: 'out ' + seq }] } } })

test('a conversation of many tools is the words of the agent with a line for each group, and the tools open from it', async () => {
  const events = []
  let seq = 1
  for (let i = 1; i <= 12; i++) {
    for (let t = 0; t < 8; t++) { events.push(useEv(seq++), outEv(seq++)) }
    events.push(sayEv(seq++, 'comment number ' + i))
  }
  const page = await toolsPage(events, false)
  try {
    const group = await page.locator('details.tool-group').first().boundingBox()
    assert.ok(group.height < 30, `a group of 8 tools takes ${group.height}px: it should be one line`)
    assert.equal(await page.locator('details.tool-group[open]').count(), 0)
    await page.locator('details.tool-group > summary').first().click()
    assert.equal(await page.locator('details.tool-group[open] .msg.tool').count(), 8)
    assert.equal(await page.locator('details.tool-group > summary').first().textContent(), '⚙ 8 tool uses · Bash ×8')
  } finally { await page.close() }
})

// The emoji list is drawn over the page like the slash commands': above the prompt, on the page, with the characters drawn.
test('the emoji list opens above the prompt, on the page, with each emoji drawn beside its name, at every width', async () => {
  for (const width of [1200, 700, 380]) {
    const page = await browser.newPage({ viewport: { width, height: 800 } })
    try {
      await page.route(/\/api\/state$/, stateWith(page, { conversation: true }))
      await page.route(/\/api\/conversation\?/, (route) => route.fulfill({ contentType: 'application/json', body: JSON.stringify({ events: [], last: 0, running: false }) }))
      await page.goto(URL)
      await page.click('#tab-conversation')
      await page.fill('#convo-input', 'go :roc')
      await page.waitForSelector('#convo-emoji:not([hidden]) li')
      const box = await page.evaluate(() => {
        const list = document.getElementById('convo-emoji').getBoundingClientRect()
        const input = document.getElementById('convo-input').getBoundingClientRect()
        const glyph = document.querySelector('#convo-emoji li .glyph').getBoundingClientRect()
        return { list: { top: list.top, bottom: list.bottom, left: list.left, right: list.right }, inputTop: input.top, glyph: { w: glyph.width, h: glyph.height }, width: innerWidth }
      })
      assert.ok(box.list.left >= 0 && box.list.right <= box.width, `at ${width}px the list is across ${box.list.left}..${box.list.right}`)
      // At the colon, which is on the prompt's first line here: above that line, not over the whole prompt.
      assert.ok(box.list.bottom <= box.inputTop + 24, `at ${width}px the list (to ${box.list.bottom}) covers the prompt (from ${box.inputTop})`)
      assert.ok(box.list.top >= 0, `at ${width}px the list starts off the top of the page: ${box.list.top}`)
      assert.ok(box.glyph.w > 8 && box.glyph.h > 8, `the emoji has no room: ${JSON.stringify(box.glyph)}`)
    } finally { await page.close() }
  }
})

// The emoji list opens at the colon: just above its line, left edge there, and never outside the prompt box.
async function promptPage(width) {
  const page = await browser.newPage({ viewport: { width, height: 800 } })
  await page.route(/\/api\/state$/, stateWith(page, { conversation: true }))
  await page.route(/\/api\/conversation\?/, (route) => route.fulfill({ contentType: 'application/json', body: JSON.stringify({ events: [], last: 0, running: false }) }))
  await page.goto(URL)
  await page.click('#tab-conversation')
  return page
}

test('the splitter shows only under the pointer, and dragging it shares the width, a fifth at least either side, kept for the page', async () => {
  const page = await promptPage(1400)
  try {
    const widths = () => page.evaluate(() => {
      const w = (sel) => document.querySelector(sel).getBoundingClientRect().width
      return { convo: w('.convo'), clip: w('.convo-clip'), layout: w('.convo-layout') }
    })
    const line = () => page.evaluate(() => getComputedStyle(document.getElementById('convo-splitter'), '::after').opacity)
    assert.equal(await line(), '0', 'the line shows with the pointer elsewhere')
    const s = await page.locator('#convo-splitter').boundingBox()
    assert.ok(s && s.width >= 10, 'the splitter has no width to grab: ' + JSON.stringify(s))
    await page.mouse.move(s.x + s.width / 2, s.y + 100)
    await page.waitForFunction(() => getComputedStyle(document.getElementById('convo-splitter'), '::after').opacity === '1')
    assert.equal(await page.evaluate(() => getComputedStyle(document.getElementById('convo-splitter')).cursor), 'col-resize')
    const before = await widths()
    assert.ok(Math.abs(before.convo / (before.convo + before.clip) - 2 / 3) < 0.02, 'not two thirds to start with: ' + JSON.stringify(before))
    await page.mouse.down()
    // Over the clipboard's frame, which mustn't take the pointer from the drag.
    const layout = await page.locator('.convo-layout').boundingBox()
    await page.mouse.move(layout.x + layout.width * 0.4, s.y + 100, { steps: 8 })
    await page.mouse.up()
    const after = await widths()
    assert.ok(Math.abs(after.convo / after.layout - 0.4) < 0.03, 'dragged to 40%, the conversation has ' + JSON.stringify(after))
    const moved = await page.locator('#convo-splitter').boundingBox()
    await page.mouse.move(moved.x + moved.width / 2, s.y + 100)
    await page.mouse.down()
    await page.mouse.move(layout.x + 20, s.y + 100, { steps: 8 })
    await page.mouse.up()
    const least = await widths()
    assert.ok(Math.abs(least.convo / least.layout - 0.2) < 0.02, 'dragged to the edge, the conversation should keep a fifth: ' + JSON.stringify(least))
    assert.equal(await page.evaluate(() => localStorage.getItem('vibe-convo-share')), '20')
    await page.screenshot({ path: '/tmp/convo-splitter.png' })
  } finally { await page.close() }
})

// listBox is where the list is, where the prompt is, and how high a line of it is.
const listBox = (page) => page.evaluate(() => {
  const ta = document.getElementById('convo-input')
  const t = ta.getBoundingClientRect()
  const l = document.getElementById('convo-emoji').getBoundingClientRect()
  const cs = getComputedStyle(ta)
  return {
    list: { left: l.left, right: l.right, top: l.top, bottom: l.bottom },
    ta: { left: t.left, right: t.right, top: t.top, bottom: t.bottom },
    pad: parseFloat(cs.paddingTop) + parseFloat(cs.borderTopWidth), line: parseFloat(cs.lineHeight) || parseFloat(cs.fontSize) * 1.2,
  }
})

test('the emoji list opens at the colon, not at the left of the prompt', async () => {
  const page = await promptPage(1200)
  try {
    await page.fill('#convo-input', 'a few words before :roc')
    await page.waitForSelector('#convo-emoji:not([hidden]) li')
    const b = await listBox(page)
    assert.ok(b.list.left > b.ta.left + 100, `the list starts at ${b.list.left}, the prompt at ${b.ta.left}: it didn't follow the colon`)
    assert.ok(b.list.left < b.ta.left + 400, `the list starts at ${b.list.left}: far past a colon after a few words`)
  } finally { await page.close() }
})

test('at the right edge of the prompt the emoji list stays inside it, moved left of the colon', async () => {
  for (const width of [1200, 700, 420]) {
    const page = await promptPage(width)
    try {
      // As many x as put the colon about 40px short of the right edge of the first line, measured as the prompt draws them.
      const put = await page.evaluate(() => {
        const ta = document.getElementById('convo-input')
        const cs = getComputedStyle(ta)
        const ctx = document.createElement('canvas').getContext('2d')
        ctx.font = cs.font
        const inner = ta.clientWidth - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight)
        let n = 1
        while (ctx.measureText('x'.repeat(n + 1) + ' ').width < inner - 40) n++
        return { n, colonX: ctx.measureText('x'.repeat(n) + ' ').width + parseFloat(cs.paddingLeft) }
      })
      await page.fill('#convo-input', 'x'.repeat(put.n) + ' :roc')
      await page.waitForSelector('#convo-emoji:not([hidden]) li')
      const b = await listBox(page)
      assert.ok(b.list.right <= b.ta.right + 1, `at ${width}px the list reaches ${b.list.right}, past the prompt's ${b.ta.right}`)
      assert.ok(b.list.left >= b.ta.left - 1, `at ${width}px the list starts at ${b.list.left}, before the prompt's ${b.ta.left}`)
      const listWidth = b.list.right - b.list.left
      // The one check that shows the clamping: it must not be skippable. If the colon is not near enough the edge for the list
      // to have run past it, this tests nothing, and is to be fixed by a closer colon, not passed over.
      assert.ok(put.colonX + listWidth > b.ta.right - b.ta.left, `at ${width}px the colon (${put.colonX}) is not near enough the edge for a ${listWidth}px list to run past it: this does not test the clamp`)
      assert.ok(b.list.left < b.ta.left + put.colonX - 10, `at ${width}px the list starts at the colon (${b.list.left}) and would run past the edge: it should have moved left`)
    } finally { await page.close() }
  }
})

test('on a later line of the prompt the emoji list is above that line, not above the prompt', async () => {
  const page = await promptPage(1200)
  try {
    await page.fill('#convo-input', 'first line\nsecond line\nthird :roc')
    await page.waitForSelector('#convo-emoji:not([hidden]) li')
    const b = await listBox(page)
    const thirdLineTop = b.ta.top + b.pad + 2 * b.line
    assert.ok(Math.abs(b.list.bottom - thirdLineTop) < 10, `the list ends at ${b.list.bottom}; the third line starts at ${thirdLineTop}`)
    await page.fill('#convo-input', ':roc')
    await page.waitForSelector('#convo-emoji:not([hidden]) li')
    const first = await listBox(page)
    assert.ok(first.list.bottom < b.list.bottom - b.line, 'the list did not move down with the caret')
  } finally { await page.close() }
})

test('a prompt that has scrolled puts the emoji list at the visible caret', async () => {
  const page = await promptPage(1200)
  try {
    const lines = Array.from({ length: 20 }, (_, i) => 'line ' + (i + 1)).join('\n')
    await page.fill('#convo-input', lines + '\nlast')
    // Typed at the end, as a person does: the prompt scrolls to the caret by itself.
    await page.focus('#convo-input')
    await page.keyboard.press('Control+End')
    await page.keyboard.type(' :roc')
    await page.waitForSelector('#convo-emoji:not([hidden]) li')
    assert.ok(await page.evaluate(() => document.getElementById('convo-input').scrollTop > 0), 'the prompt did not scroll, so this tests nothing')
    const b = await listBox(page)
    assert.ok(b.list.bottom <= b.ta.bottom + 1 && b.list.bottom >= b.ta.top, `the list ends at ${b.list.bottom}, the prompt spans ${b.ta.top}..${b.ta.bottom}: not at the caret in view`)
  } finally { await page.close() }
})

// The browser may scroll the prompt to the caret after the input that showed the list (Firefox on Windows CI did): the list
// follows the prompt's scrolling, or it is left where the caret was before, below the prompt.
test('the emoji list follows the prompt as it scrolls', async () => {
  const page = await promptPage(1200)
  try {
    const lines = Array.from({ length: 20 }, (_, i) => 'line ' + (i + 1)).join('\n')
    await page.fill('#convo-input', lines + '\nlast')
    await page.focus('#convo-input')
    await page.keyboard.press('Control+End')
    await page.keyboard.type(' :roc')
    await page.waitForSelector('#convo-emoji:not([hidden]) li')
    const before = await listBox(page)
    // Recorded from here on, and said if the list never moves: on macOS CI the prompt was seen scrolled back to its caret
    // (scrollTop 94.65 → 33.75 → 94.65) with no clue what did it. Every scroll of the prompt, any script setting its scrollTop
    // (with where from), its height being set (which can reset its scroll), its focus, input and selection, and the window's
    // size and visibility.
    await page.evaluate(() => {
      const ta = document.getElementById('convo-input')
      const log = window.vibeTestPromptLog = []
      const t0 = performance.now()
      const note = (what, extra) => log.push(Object.assign({ t: Math.round(performance.now() - t0), what, scrollTop: Math.round(ta.scrollTop),
        height: ta.style.height, focused: document.activeElement === ta, caret: ta.selectionStart }, extra))
      const scrollTop = Object.getOwnPropertyDescriptor(Element.prototype, 'scrollTop')
      Object.defineProperty(ta, 'scrollTop', {
        configurable: true,
        get() { return scrollTop.get.call(this) },
        set(v) { note('scrollTop set', { to: Math.round(v), by: (new Error().stack || '').split('\n').slice(1, 4).join(' | ') }); scrollTop.set.call(this, v) },
      })
      ta.addEventListener('scroll', () => note('scroll'))
      for (const e of ['focus', 'blur', 'input', 'select', 'keydown']) ta.addEventListener(e, () => note(e))
      document.addEventListener('selectionchange', () => note('selectionchange'))
      window.addEventListener('resize', () => note('resize', { w: innerWidth, h: innerHeight }))
      document.addEventListener('visibilitychange', () => note('visibility ' + document.visibilityState))
      new MutationObserver(() => note('style set')).observe(ta, { attributes: true, attributeFilter: ['style'] })
    })
    // The browser's own scroll to the caret, after the keystroke that showed the list, can come late: on macOS CI it came after the
    // test's scroll and undid it (the log: scrollTop set 95 → 34, then a scroll back to 95 that no script made). So the prompt is
    // let settle first (its scrollTop the same over a few frames), then scrolled as a person would, with the wheel.
    const settled = () => page.evaluate(() => new Promise((resolve) => {
      const ta = document.getElementById('convo-input')
      let last = ta.scrollTop
      let still = 0
      const frame = () => {
        if (ta.scrollTop === last) { if (++still >= 3) { resolve(last); return } } else { still = 0; last = ta.scrollTop }
        requestAnimationFrame(frame)
      }
      requestAnimationFrame(frame)
    }))
    const was = await settled()
    // The wheel is over the prompt itself, not the list, which opens over the prompt: a wheel over the list scrolls nothing of it.
    const point = await page.evaluate(() => {
      const ta = document.getElementById('convo-input')
      const box = ta.getBoundingClientRect()
      for (const fy of [0.5, 0.3, 0.7, 0.15, 0.85]) {
        for (const fx of [0.5, 0.2, 0.8]) {
          const x = box.left + box.width * fx
          const y = box.top + box.height * fy
          if (document.elementFromPoint(x, y) === ta) return { x, y }
        }
      }
      return null
    })
    assert.ok(point, 'no part of the prompt is left uncovered by the list to scroll it with the wheel')
    await page.mouse.move(point.x, point.y)
    // The line as listBox measures it: a computed line-height can be "normal" (macOS CI), which is no number to scroll by.
    await page.mouse.wheel(0, -3 * before.line)
    // Playwright's wheel doesn't wait for the scroll it causes, and Firefox on macOS scrolls later (and smoothly): settling at once
    // took the prompt as it was before the scroll began (macOS CI: scrollTop 94.65 → 94.65). So the scroll is waited for, then let
    // settle; a prompt that never moves is said, after a bound.
    await page.evaluate((from) => new Promise((resolve) => {
      const ta = document.getElementById('convo-input')
      const t0 = performance.now()
      const frame = () => (ta.scrollTop < from || performance.now() - t0 > 5000 ? resolve() : requestAnimationFrame(frame))
      requestAnimationFrame(frame)
    }), was)
    const scrolled = { was, now: await settled() }
    assert.ok(scrolled.now < scrolled.was, `the prompt did not scroll (scrollTop ${scrolled.was} → ${scrolled.now}), so this tests nothing`)
    // Polled, saying where things were if the list never moves: it timed out once on macOS CI with nothing to go on.
    let seen = null
    for (let i = 0; i < 100; i++) {
      seen = await page.evaluate(() => {
        const list = document.getElementById('convo-emoji')
        return { bottom: list.getBoundingClientRect().bottom, hidden: list.hidden, top: list.style.top, scrollTop: document.getElementById('convo-input').scrollTop }
      })
      if (seen.bottom > before.list.bottom + 10) break
      await page.waitForTimeout(50)
    }
    if (!(seen.bottom > before.list.bottom + 10)) {
      const log = await page.evaluate(() => window.vibeTestPromptLog.slice(-40))
      assert.fail(`the list did not move down with the prompt within 5s: before ${JSON.stringify(before.list)}, ` +
        `scrolled ${JSON.stringify(scrolled)}, then ${JSON.stringify(seen)}; what the prompt saw since (last 40):\n` +
        log.map((e) => JSON.stringify(e)).join('\n'))
    }
    const after = await listBox(page)
    const moved = after.list.bottom - before.list.bottom
    const by = scrolled.was - scrolled.now
    assert.ok(Math.abs(moved - by) < 10, `the prompt scrolled ${by}px, the list moved ${moved}px`)
  } finally { await page.close() }
})

// The browser's own undo, which the page leaves alone: Ctrl+Z, but Cmd+Z on a Mac (where Control+z does nothing: macOS CI failed all four).
const undo = 'ControlOrMeta'

// Picking is an edit like any other: Ctrl+Z gives back what was typed, as it does for a person's own typing.
test('Ctrl+Z after picking an emoji gives back the name that was typed', async () => {
  const page = await promptPage(1200)
  try {
    await page.focus('#convo-input')
    await page.keyboard.type('hello :roc')
    await page.waitForSelector('#convo-emoji:not([hidden]) li')
    await page.keyboard.press('Tab')
    assert.equal(await page.inputValue('#convo-input'), 'hello 🚀 ')
    await page.keyboard.press(`${undo}+z`)
    assert.equal(await page.inputValue('#convo-input'), 'hello :roc')
  } finally { await page.close() }
})

test('Ctrl+Z after a :name: turns into its emoji gives back the name', async () => {
  const page = await promptPage(1200)
  try {
    await page.focus('#convo-input')
    // Recorded, and said if the typing doesn't arrive whole: macOS CI once saw 'nice :tad' (the last two keys lost) with nothing
    // to go on. Every key, input and change of focus, and the box's value at each.
    await page.evaluate(() => {
      const ta = document.getElementById('convo-input')
      const log = window.vibeTestTypingLog = []
      const t0 = performance.now()
      const note = (what) => log.push({ t: Math.round(performance.now() - t0), what, value: ta.value, focused: document.activeElement && (document.activeElement.id || document.activeElement.tagName) })
      for (const e of ['keydown', 'keypress', 'beforeinput', 'input']) ta.addEventListener(e, (ev) => note(e + ' ' + (ev.key || ev.data || ev.inputType || '')))
      document.addEventListener('focusin', (ev) => note('focusin ' + (ev.target.id || ev.target.tagName)))
      document.addEventListener('focusout', (ev) => note('focusout ' + (ev.target.id || ev.target.tagName)))
    })
    await page.keyboard.type('nice :tada:')
    const typed = await page.inputValue('#convo-input')
    if (typed !== 'nice 🎉') {
      const log = await page.evaluate(() => window.vibeTestTypingLog.slice(-40))
      assert.fail(`typed 'nice :tada:', the box has ${JSON.stringify(typed)}; what it saw (last 40):\n` + log.map((e) => JSON.stringify(e)).join('\n'))
    }
    await page.keyboard.press(`${undo}+z`)
    assert.equal(await page.inputValue('#convo-input'), 'nice :tada:')
  } finally { await page.close() }
})

test('Ctrl+Z after picking a slash command gives back what was typed', async () => {
  const page = await promptPage(1200)
  try {
    await page.route(/\/api\/conversation\?/, (route) => route.fulfill({ contentType: 'application/json', body: JSON.stringify({ events: [], last: 0, running: false, commands: ['review', 'rebase'], commandsSeq: 1 }) }))
    await page.reload()
    await page.click('#tab-conversation')
    await page.focus('#convo-input')
    await page.keyboard.type('/rev')
    await page.waitForSelector('#convo-commands:not([hidden]) li')
    await page.keyboard.press('Tab')
    assert.equal(await page.inputValue('#convo-input'), '/review ')
    await page.keyboard.press(`${undo}+z`)
    assert.equal(await page.inputValue('#convo-input'), '/rev')
  } finally { await page.close() }
})

// Emoticons, typed by hand in a real browser: finished by a space or Enter, undone by Ctrl+Z.
test('typing an emoticon and a space gives the emoji, and Ctrl+Z gives the emoticon back', async () => {
  const page = await promptPage(1200)
  try {
    await page.focus('#convo-input')
    await page.keyboard.type('fine :) ')
    assert.equal(await page.inputValue('#convo-input'), 'fine 🙂 ')
    await page.keyboard.press(`${undo}+z`)
    assert.equal(await page.inputValue('#convo-input'), 'fine :) ')
  } finally { await page.close() }
})

test(':D and Enter is the grinning face, and a smiley mid-sentence is left alone until it is finished', async () => {
  const page = await promptPage(1200)
  try {
    await page.focus('#convo-input')
    await page.keyboard.type('great :D')
    await page.waitForSelector('#convo-emoji:not([hidden]) li')
    assert.equal(await page.inputValue('#convo-input'), 'great :D', 'changed before it was finished')
    await page.keyboard.press('Enter')
    assert.equal(await page.inputValue('#convo-input'), 'great 😀 ')
  } finally { await page.close() }
})

test('Enter after :) is the emoji and then a new line', async () => {
  const page = await promptPage(1200)
  try {
    await page.focus('#convo-input')
    await page.keyboard.type('nice :)')
    await page.keyboard.press('Enter')
    assert.equal(await page.inputValue('#convo-input'), 'nice 🙂\n')
  } finally { await page.close() }
})

test('a URL, a path and code are typed as they are, with the setting on', async () => {
  const page = await promptPage(1200)
  try {
    await page.focus('#convo-input')
    await page.keyboard.type('see http://example.com and C:/Users and `a :) ` ok ')
    assert.equal(await page.inputValue('#convo-input'), 'see http://example.com and C:/Users and `a :) ` ok ')
  } finally { await page.close() }
})

// viewerPage opens the Conversation tab on a conversation that mentions the first of files (path -> text), and
// the file viewer open on it, width pixels wide. The host is stubbed: it has a folder to show files from.
async function viewerPage(files, width) {
  const page = await browser.newPage({ viewport: { width, height: 900 } })
  const first = Object.keys(files)[0]
  const events = [{ seq: 1, kind: 'user', text: 'hi' }, sayEv(2, 'See `' + first + '`.')]
  const json = (route, body) => route.fulfill({ contentType: 'application/json', body: JSON.stringify(body) })
  const query = (route) => new (require('node:url').URL)(route.request().url()).searchParams
  await page.route(/\/api\/state$/, stateWith(page, { viewFiles: true }))
  await page.route(/\/api\/conversation\?/, (route) => json(route, { events: events.filter((e) => e.seq > (Number(query(route).get('after')) || 0)), last: 2, running: false }))
  await page.route(/\/api\/workspace-files\?/, (route) => json(route, { files: query(route).getAll('path').filter((p) => p in files) }))
  await page.route(/\/api\/workspace-file\?/, (route) => json(route, { path: query(route).get('path'), text: files[query(route).get('path')] }))
  await page.goto(URL)
  await page.click('#tab-conversation')
  await page.waitForSelector('#convo-log button.file-ref')
  await page.click('#convo-log button.file-ref')
  await page.waitForSelector('#file-view-body h1')
  return page
}

// A file opened at a line (app.go:120, as an agent writes it) shows that line marked and in view, its number beside it, and what is selected
// of the text is the file's alone: the numbers are the style's.
test('a file opened at a line shows it marked and in view, numbered beside it, and a selection of it carries no numbers', async () => {
  const page = await browser.newPage({ viewport: { width: 1200, height: 800 } })
  const text = Array.from({ length: 300 }, (_, i) => 'line ' + (i + 1) + ' of the file').join('\n') + '\n'
  const events = [{ seq: 1, kind: 'user', text: 'hi' }, sayEv(2, 'See `app.go:120`.')]
  const json = (route, body) => route.fulfill({ contentType: 'application/json', body: JSON.stringify(body) })
  const query = (route) => new (require('node:url').URL)(route.request().url()).searchParams
  await page.route(/\/api\/state$/, stateWith(page, { viewFiles: true }))
  await page.route(/\/api\/conversation\?/, (route) => json(route, { events: events.filter((e) => e.seq > (Number(query(route).get('after')) || 0)), last: 2, running: false }))
  await page.route(/\/api\/workspace-files\?/, (route) => json(route, { files: query(route).getAll('path').filter((p) => p === 'app.go') }))
  await page.route(/\/api\/workspace-file\?/, (route) => json(route, { path: 'app.go', text }))
  try {
    await page.goto(URL)
    await page.click('#tab-conversation')
    await page.click('#convo-log button.file-ref')
    await page.waitForSelector('#file-view-body .fv-line.marked')
    const m = await page.evaluate(() => {
      const body = document.getElementById('file-view-body').getBoundingClientRect()
      const line = document.querySelector('#file-view-body .fv-line.marked')
      const r = line.getBoundingClientRect()
      const number = getComputedStyle(line, '::before').content
      const range = document.createRange()
      range.selectNodeContents(document.querySelector('#file-view-body pre code'))
      getSelection().removeAllRanges()
      getSelection().addRange(range)
      // Firefox gives a selection's line breaks as the platform's: \r\n on Windows.
      const selected = getSelection().toString().replace(/\r\n/g, '\n')
      return { inView: r.top >= body.top && r.bottom <= body.bottom, n: line.dataset.n, number, wide: r.width, bodyWide: body.width, selected }
    })
    assert.ok(m.inView, 'the marked line is not in view')
    assert.equal(m.n, '120')
    assert.equal(m.number, '"120"', 'its number is not drawn beside it')
    assert.ok(m.wide >= m.bodyWide - 20, `the mark is ${m.wide}px of the ${m.bodyWide}px across`)
    assert.equal(m.selected, text, 'what is selected is not the file, exactly')
  } finally { await page.close() }
})

// A Markdown file opened at a line is shown formatted, the block the line is in marked and in view.
test('a Markdown file opened at a line shows the block the line is in, marked and in view', async () => {
  const page = await browser.newPage({ viewport: { width: 1200, height: 800 } })
  const text = '# Long\n\n' + Array.from({ length: 150 }, (_, i) => 'Paragraph ' + (i + 1) + ', the words of it.').join('\n\n') + '\n'
  const events = [{ seq: 1, kind: 'user', text: 'hi' }, sayEv(2, 'See `docs/long.md:203`.')]
  const json = (route, body) => route.fulfill({ contentType: 'application/json', body: JSON.stringify(body) })
  const query = (route) => new (require('node:url').URL)(route.request().url()).searchParams
  await page.route(/\/api\/state$/, stateWith(page, { viewFiles: true }))
  await page.route(/\/api\/conversation\?/, (route) => json(route, { events: events.filter((e) => e.seq > (Number(query(route).get('after')) || 0)), last: 2, running: false }))
  await page.route(/\/api\/workspace-files\?/, (route) => json(route, { files: query(route).getAll('path').filter((p) => p === 'docs/long.md') }))
  await page.route(/\/api\/workspace-file\?/, (route) => json(route, { path: 'docs/long.md', text }))
  try {
    await page.goto(URL)
    await page.click('#tab-conversation')
    await page.click('#convo-log button.file-ref')
    await page.waitForSelector('#file-view-body .md > .marked')
    const m = await page.evaluate(() => {
      const body = document.getElementById('file-view-body').getBoundingClientRect()
      const block = document.querySelector('#file-view-body .md > .marked')
      const r = block.getBoundingClientRect()
      return { inView: r.top >= body.top && r.bottom <= body.bottom, text: block.textContent }
    })
    assert.equal(m.text, 'Paragraph 101, the words of it.', 'line 203 is paragraph 101')
    assert.ok(m.inView, 'the marked block is not in view')
  } finally { await page.close() }
})

// The pull request open for the branch is a link at the end of the git status: on the top bar's one line when there's room, and on
// the page whatever its width (the bar wraps when narrow, as it did before).
test("the branch's pull request link keeps to the top bar's line when wide, and on the page when narrow", async () => {
  for (const width of [1500, 1000, 600]) {
    const page = await browser.newPage({ viewport: { width, height: 700 } })
    await page.route(/\/api\/state$/, stateWith(page, { folder: '~/code/opensource/vibe',
      git: { branch: 'feat/review-tab-pr-link', modified: 2, ahead: 1, web: 'https://github.com/me/vibe' },
      branchPullRequest: { number: 40, url: 'https://github.com/me/vibe/pull/40' } }))
    try {
      await page.goto(URL)
      await page.waitForSelector('#pr')
      const m = await page.evaluate(() => {
        const r = (el) => el.getBoundingClientRect()
        const link = r(document.querySelector('#pr'))
        const project = r(document.querySelector('.brand .project'))
        return { linkTop: link.top, linkRight: link.right, projectTop: project.top, lineHeight: project.height,
          page: document.documentElement.scrollWidth <= document.documentElement.clientWidth, vw: window.innerWidth }
      })
      if (width === 1500) assert.ok(Math.abs(m.linkTop - m.projectTop) < m.lineHeight / 2, `at ${width}px the link went to another line`)
      assert.ok(m.linkRight <= m.vw, `at ${width}px the link runs off the page (${m.linkRight} > ${m.vw})`)
      assert.ok(m.page, `at ${width}px the page scrolls sideways`)
    } finally { await page.close() }
  }
})

// The dot pulses while a check runs, and not with reduced motion asked for (the title says it then).
test('the pull request dot pulses while a check runs, and is still with reduced motion', async () => {
  for (const reducedMotion of ['no-preference', 'reduce']) {
    const page = await browser.newPage({ viewport: { width: 1200, height: 600 }, reducedMotion })
    await page.route(/\/api\/state$/, stateWith(page, { folder: '~/code/opensource/vibe',
      git: { branch: 'feat/a', web: 'https://github.com/me/vibe' },
      branchPullRequest: { number: 41, url: 'https://github.com/me/vibe/pull/41', status: 'pending', running: true, why: '2 checks running' } }))
    try {
      await page.goto(URL)
      await page.waitForSelector('#pr-dot.running')
      const animation = await page.evaluate(() => getComputedStyle(document.getElementById('pr-dot')).animationName)
      assert.equal(animation, reducedMotion === 'reduce' ? 'none' : 'pr-pulse', `with ${reducedMotion}`)
    } finally { await page.close() }
  }
})

const longFile = (title) => '# ' + title + '\n\n' + Array.from({ length: 150 }, (_, i) => 'Paragraph ' + i + ' of ' + title + '.').join('\n\n') + '\n\nOn to [the other](./b.md).'

test("the file viewer's bar is one line from wide to narrow: buttons, then the path between them and the close button", async () => {
  for (const width of [1100, 700, 420]) {
    const page = await viewerPage({ 'docs/a.md': longFile('A'), 'docs/b.md': '# B' }, width)
    try {
      const ids = ['file-view-back', 'file-view-forward', 'file-view-reload', 'file-view-path', 'file-view-copy', 'file-view-close']
      const b = {}
      for (const id of ids) b[id] = await box(page, '#' + id)
      const tops = ids.map((id) => b[id].y + b[id].height / 2)
      assert.ok(Math.max(...tops) - Math.min(...tops) < 8, `at ${width}px the bar is on more than one line: ${tops}`)
      for (let i = 1; i < ids.length; i++) {
        assert.ok(b[ids[i]].x >= b[ids[i - 1]].x + b[ids[i - 1]].width - 1, `at ${width}px ${ids[i]} is not after ${ids[i - 1]}`)
      }
      assert.ok(b['file-view-path'].width > 80, `at ${width}px the path bar is ${b['file-view-path'].width}px`)
      const close = b['file-view-close']
      assert.ok(close.x + close.width <= width, `at ${width}px the close button is off the page`)
      assert.ok(close.width < 40, 'the close button is an icon, not a word')
    } finally { await page.close() }
  }
})

test('the file viewer fills the space between its buttons with the path, however long the path is', async () => {
  const path = 'docs/' + 'a-long-folder-name/'.repeat(5) + 'a.md'
  const page = await viewerPage({ [path]: '# Long' }, 700)
  try {
    const dialog = await box(page, '#file-view')
    const close = await box(page, '#file-view-close')
    const url = await box(page, '#file-view-path')
    assert.ok(close.x + close.width <= dialog.x + dialog.width, 'the close button stays inside the dialog')
    assert.ok(url.x + url.width <= close.x, 'the path stops short of the close button')
    assert.equal(await page.inputValue('#file-view-path'), path, 'and is the whole path, to read by scrolling it')
  } finally { await page.close() }
})

// A path too long for the bar shows its end, the file's name, and cuts the start: two paths that differ only
// in the part cut look the same.
test("a path too long for the file viewer's bar is cut at its start, so the file's name shows", async () => {
  // Longer than the bar shows, so none of what differs is in view.
  const shared = '/shared-folder/and-another/and-a-third-one/and-then-a-fourth-one/the-file-with-a-name.md'
  const bars = []
  for (const start of ['a', 'b']) {
    const page = await viewerPage({ ['docs/' + start.repeat(40) + shared]: '# Long' }, 600)
    try {
      assert.ok(await page.evaluate(() => { const i = document.getElementById('file-view-path'); return i.scrollWidth > i.clientWidth }), 'the path fits the bar: the test shows nothing')
      assert.ok(await page.evaluate(() => { const i = document.getElementById('file-view-path'); return i.scrollLeft + i.clientWidth >= i.scrollWidth - 1 }), 'the bar is at the end of the path as soon as the file is shown')
      bars.push(await page.locator('#file-view-path').screenshot())
    } finally { await page.close() }
  }
  assert.ok(bars[0].equals(bars[1]), 'the bar shows the start of the path, which differs, and not its end')
})

// A bar drawn right to left would put a path's leading dot or underscore at the other end of it: .github/ci.md as github/ci.md.
test("the file viewer's path is drawn left to right, so a leading dot stays where it is", async () => {
  const page = await viewerPage({ '.github/workflows/ci.md': '# CI' }, 600)
  try {
    assert.equal(await page.evaluate(() => getComputedStyle(document.getElementById('file-view-path')).direction), 'ltr')
    assert.equal(await page.inputValue('#file-view-path'), '.github/workflows/ci.md')
  } finally { await page.close() }
})

// The power button is the one thing at the top right that says whether vibe is reached, so the states are told
// apart by brightness and glow as well as by hue (red and green look alike to many), and changing state moves nothing.
test('the power button changes state without moving the bar, and the states differ in glow and brightness, not only in colour', async () => {
  const page = await browser.newPage({ viewport: { width: 1000, height: 700 } })
  try {
    await page.goto(URL)
    const look = (state) => page.evaluate((s) => {
      const link = document.getElementById('link')
      for (const c of ['up', 'down', 'connecting']) link.classList.toggle(c, c === s)
      link.style.animation = 'none'
      const style = getComputedStyle(link)
      const box = link.getBoundingClientRect()
      const bar = document.querySelector('.top').getBoundingClientRect()
      return { glow: style.boxShadow, opacity: style.opacity, box: [box.x, box.y, box.width, box.height], bar: [bar.width, bar.height] }
    }, state)
    const up = await look('up')
    const down = await look('down')
    const connecting = await look('connecting')
    assert.deepEqual(down.box, up.box, 'the button moved between up and down')
    assert.deepEqual(connecting.box, up.box, 'the button moved between up and connecting')
    assert.deepEqual(down.bar, up.bar, 'the bar changed size between up and down')
    assert.notEqual(up.glow, 'none', 'up has no glow')
    assert.equal(down.glow, 'none', 'down glows')
    assert.ok(Number(down.opacity) < Number(up.opacity), `down (${down.opacity}) is not dimmer than up (${up.opacity})`)
  } finally { await page.close() }
})

// The menu opens from the button at the top right, whose room is the page's width: it has to stay on the page, long
// reasons and all, however narrow the page is.
test('the power menu stays on the page at every width, with a long reason beside a disabled item', async () => {
  for (const width of [1000, 600, 360]) {
    const page = await browser.newPage({ viewport: { width, height: 700 } })
    try {
      await page.goto(URL)
      await page.click('#link')
      // After the click, which sets them from what vibe says (nothing, for this page).
      await page.evaluate(() => {
        document.getElementById('power-actions').hidden = false
        const item = document.getElementById('power-restart')
        item.disabled = true
        item.querySelector('.power-why').textContent = ' (a vibe here has a terminal session, which a restart from the page cannot give back: run vibe --restart in a terminal)'
      })
      const box = await page.evaluate(() => {
        const r = document.getElementById('power-menu').getBoundingClientRect()
        return { left: r.left, right: r.right, bottom: r.bottom, width: innerWidth, height: innerHeight }
      })
      assert.ok(box.left >= 0 && box.right <= box.width, `at ${width}px the menu is across ${box.left}..${box.right}`)
      assert.ok(box.bottom <= box.height, `at ${width}px the menu runs off the bottom: ${box.bottom}`)
    } finally { await page.close() }
  }
})

// Every entry runs the width of the menu, so that the one under the pointer is lit across it, not as far as its words.
test('every power menu entry spans the width of the menu', async () => {
  const page = await browser.newPage({ viewport: { width: 1000, height: 700 } })
  try {
    await page.goto(URL)
    await page.click('#link')
    await page.evaluate(() => { document.getElementById('power-actions').hidden = false })
    const widths = await page.evaluate(() => {
      const menu = document.getElementById('power-menu')
      const style = getComputedStyle(menu)
      const inner = menu.getBoundingClientRect().width - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight) - parseFloat(style.borderLeftWidth) - parseFloat(style.borderRightWidth)
      const items = [...menu.querySelectorAll('[role=menuitem]')].filter((el) => el.getBoundingClientRect().width > 0)
      return { inner, items: items.map((el) => [el.id || el.textContent.trim(), el.getBoundingClientRect().width]) }
    })
    assert.ok(widths.items.length >= 4, 'the menu shows ' + JSON.stringify(widths.items))
    for (const [name, width] of widths.items) {
      assert.ok(Math.abs(width - widths.inner) < 1, `${name} is ${width}px wide in a menu ${widths.inner}px wide inside`)
    }
  } finally { await page.close() }
})

// The status of the folder's git at the top of the page is read as the command-line prompt's is (powerline's):
// what is dirty, in yellow; what is pushed or kept, in green; what is new, in light blue; what is wrong, in red.
test("the git status's parts have the prompt's colours, in the light and the dark theme", async () => {
  const expected = {
    branch: '--ok', operation: '--bad', staged: '--amber', modified: '--amber', untracked: '--git-untracked',
    conflicted: '--bad', ahead: '--ok', behind: '--ok', stashed: '--ok', noupstream: '--muted',
  }
  for (const scheme of ['light', 'dark']) {
    const page = await browser.newPage({ viewport: { width: 1000, height: 700 }, colorScheme: scheme })
    try {
      await page.goto(URL)
      const seen = await page.evaluate((classes) => {
        const box = document.getElementById('git')
        box.replaceChildren(...Object.keys(classes).map((cls) => Object.assign(document.createElement('span'), { className: cls, textContent: cls })))
        const colourOf = (node) => getComputedStyle(node).color
        const probe = document.createElement('span')
        document.body.append(probe)
        const out = {}
        for (const [cls, variable] of Object.entries(classes)) {
          probe.style.color = 'var(' + variable + ')'
          out[cls] = { got: colourOf(box.querySelector('.' + cls)), want: colourOf(probe) }
        }
        probe.remove()
        return out
      }, expected)
      for (const [cls, colours] of Object.entries(seen)) {
        assert.equal(colours.got, colours.want, `${scheme}: .${cls} is ${colours.got}, not ${expected[cls]} (${colours.want})`)
      }
      // The ones the prompt makes the same are the same, and the ones it makes different are not.
      assert.notEqual(seen.untracked.got, seen.staged.got)
      assert.notEqual(seen.ahead.got, seen.modified.got, 'an unpushed commit reads as an uncommitted file')
    } finally { await page.close() }
  }
})

// The Admin tab's small cards after the wide one (the agent's instructions) share a row, when there is room for three:
// what they say is in settings.test.js, where they are is here.
test('the admin tab puts profile backups, settings and the GitHub token on one row, below the instructions', async () => {
  const page = await browser.newPage({ viewport: { width: 1600, height: 900 } })
  try {
    await page.goto(URL)
    const rects = await page.evaluate(() => {
      document.getElementById('panel-admin').hidden = false
      const rect = (heading) => {
        const h2 = [...document.querySelectorAll('#panel-admin .admin-grid > section.card > h2')].find((h) => h.textContent.trim().startsWith(heading))
        const r = h2.parentElement.getBoundingClientRect()
        return { top: r.top, left: r.left, bottom: r.bottom }
      }
      return { instructions: rect('Agent instructions'), backups: rect('Profile backups'), settings: rect('Settings'), git: rect('GitHub token') }
    })
    assert.ok(Math.abs(rects.backups.top - rects.settings.top) < 1 && Math.abs(rects.settings.top - rects.git.top) < 1,
      `the three aren't on one row: tops ${rects.backups.top}, ${rects.settings.top}, ${rects.git.top}`)
    assert.ok(rects.backups.left < rects.settings.left && rects.settings.left < rects.git.left, 'they are not in that order, left to right')
    assert.ok(rects.instructions.bottom <= rects.backups.top, 'the instructions are not above them')
  } finally { await page.close() }
})

// A side with no line for the other's is hatched. Each of its cells (the number, the sign, the code) paints its own
// copy, so the stripes only join where every copy starts from the same place, and the rows are all the height of the
// pattern: seen as one hatched block, not a band for each row.
test('the hatching of a side with no line is one continuous pattern, from row to row and across the cells of a row', async () => {
  const page = await browser.newPage({ viewport: { width: 1000, height: 700 } })
  try {
    await page.goto(URL)
    await page.evaluate(() => {
      const table = document.createElement('table')
      table.className = 'review-lines'
      table.id = 'hatch-test'
      table.style.cssText = 'position: fixed; z-index: 99999; top: 20px; left: 20px; width: 600px; table-layout: fixed; background: #fff;'
      table.innerHTML = '<colgroup><col class="num"><col class="sign"><col></colgroup><tbody>' +
        '<tr><td class="num blank"></td><td class="sign blank"></td><td class="code blank"></td></tr>'.repeat(4) + '</tbody>'
      for (const td of table.querySelectorAll('td')) td.style.height = '20px'
      document.body.prepend(table)
      // The same pattern on one box as wide as a row, for the rows to be compared with.
      const block = document.createElement('div')
      block.id = 'hatch-reference'
      const first = getComputedStyle(table.querySelector('td.num'))
      block.style.cssText = 'position: fixed; z-index: 99999; top: 200px; left: 20px; width: 600px; height: 20px; background: #fff; background-image: ' + first.backgroundImage + '; background-size: ' + first.backgroundSize + ';'
      document.body.prepend(block)
    })
    const rows = []
    for (let i = 1; i <= 4; i++) rows.push(await page.locator(`#hatch-test tr:nth-child(${i})`).screenshot())
    for (let i = 1; i < rows.length; i++) {
      assert.ok((await pixelsApart(page, rows[i], rows[0])) < seamPixels, `row ${i + 1}'s hatching doesn't continue row 1's: the stripes break at the row boundary`)
    }
    const reference = await page.locator('#hatch-reference').screenshot()
    assert.ok((await pixelsApart(page, rows[0], reference)) < seamPixels, "a row's three cells don't hatch as one: the stripes break between the cells")
  } finally { await page.close() }
})

// seamPixels is how many a seam between cells may move: a few of the 12,000 in a row, where a stripe's edge is anti-aliased.
const seamPixels = 20

// pixelsApart is how many pixels of two same-sized screenshots differ by more than the anti-aliasing of an edge would:
// the same stripes drawn from a different origin come out a few bytes apart, never equal.
async function pixelsApart(page, a, b) {
  return page.evaluate(async ([x, y]) => {
    const draw = async (base64) => {
      const img = new Image()
      img.src = 'data:image/png;base64,' + base64
      await img.decode()
      const canvas = document.createElement('canvas')
      canvas.width = img.width
      canvas.height = img.height
      const c = canvas.getContext('2d')
      c.drawImage(img, 0, 0)
      return c.getImageData(0, 0, img.width, img.height).data
    }
    const [p, q] = [await draw(x), await draw(y)]
    if (p.length !== q.length) return -1
    let apart = 0
    for (let i = 0; i < p.length; i += 4) {
      if (Math.max(Math.abs(p[i] - q[i]), Math.abs(p[i + 1] - q[i + 1]), Math.abs(p[i + 2] - q[i + 2])) > 6) apart++
    }
    return apart
  }, [a.toString('base64'), b.toString('base64')])
}

// eventually waits for check to say yes: polled, as the page's policy doesn't allow waitForFunction.
async function eventually(page, what, check) {
  for (let i = 0; i < 80; i++) {
    if (await check()) return
    await page.waitForTimeout(50)
  }
  assert.fail('never: ' + what)
}

test('Reload keeps the place in the file, and Back goes to where it was left in the one before', async () => {
  const page = await viewerPage({ 'docs/a.md': longFile('A'), 'docs/b.md': longFile('B') }, 1100)
  try {
    const place = () => page.evaluate(() => document.getElementById('file-view-body').scrollTop)
    const title = () => page.evaluate(() => (document.querySelector('#file-view-body h1') || {}).textContent)
    await page.evaluate(() => { document.getElementById('file-view-body').scrollTop = 600 })
    const was = await place()
    assert.ok(was > 300, `the file isn't long enough to scroll: ${was}`)
    await page.click('#file-view-reload')
    await eventually(page, 'the file reloaded, at its place', async () => Math.abs((await place()) - was) < 6)
    // A link is a button once the host has said its file is there: that comes a moment after the file is drawn.
    await eventually(page, 'the link to the next file is a button', () => page.evaluate(() => !!document.querySelector('#file-view-body button.file-ref')))
    // Not page.click, which scrolls the link into view first: it is the place at the click that is remembered.
    await page.evaluate(() => document.querySelector('#file-view-body button.file-ref').click())
    await eventually(page, 'the next file shown', async () => (await title()) === 'B')
    assert.equal(await place(), 0, 'a file arrived at is at its top')
    await page.click('#file-view-back')
    await eventually(page, 'the first file shown again', async () => (await title()) === 'A')
    await eventually(page, 'back at its place', async () => Math.abs((await place()) - was) < 6)
  } finally { await page.close() }
})

// The dark theme's CSS is written twice: for a system that is dark (CSS alone, no script), and for dark chosen in the power menu
// (a data-theme attribute, set by theme.js before the page is drawn). They are two copies of the same colours and must not drift
// apart: whatever the stylesheet sets as a custom property, and the glass over the page when vibe is gone, must come out the same
// whichever way the theme was come by, for light as for dark.
async function lookOf(colorScheme, chosen) {
  const page = await browser.newPage({ colorScheme, viewport: { width: 1000, height: 700 } })
  try {
    if (chosen) await page.addInitScript((c) => { document.cookie = 'vibe-theme=' + c + '; Path=/' }, chosen)
    await page.goto(URL)
    return await page.evaluate(async () => {
      const css = await (await fetch('/app.css')).text()
      const names = [...new Set(css.match(/--[a-z0-9-]+(?=\s*:)/g))].sort()
      const root = getComputedStyle(document.documentElement)
      const look = {}
      for (const name of names) look[name] = root.getPropertyValue(name).trim()
      const glass = document.getElementById('offline')
      look['offline background'] = getComputedStyle(glass).backgroundColor
      look['_names'] = names.length
      // Not part of the look compared: a system that is dark gets its native controls dark from the page's meta tag, so the
      // property reads "normal" there, where a choice sets it.
      look['_colorScheme'] = root.colorScheme
      return look
    })
  } finally { await page.close() }
}

test('dark chosen in the menu looks as a dark system does, and so does light', async () => {
  const systemDark = await lookOf('dark', null)
  const systemLight = await lookOf('light', null)
  assert.notDeepEqual(systemDark, systemLight, 'the two themes were not told apart: this test would prove nothing')
  assert.ok(systemDark._names > 20, 'only ' + systemDark._names + ' custom properties were found')
  const strip = ({ _colorScheme, ...look }) => look
  const darkChosen = await lookOf('light', 'dark')
  const lightChosen = await lookOf('dark', 'light')
  assert.deepEqual(strip(darkChosen), strip(systemDark), 'dark chosen on a light system')
  assert.deepEqual(strip(lightChosen), strip(systemLight), 'light chosen on a dark system')
  // A choice also tells the browser, for what it draws itself (scrollbars, form controls).
  assert.equal(darkChosen._colorScheme, 'dark')
  assert.equal(lightChosen._colorScheme, 'light')
})

// The choice is one for the whole host: kept in a cookie, which a browser shares between the ports of a host (a page's
// localStorage is its own), so it holds for every sandbox's page, each on a port of its own; and a page that is open follows a
// choice made in another. Here two pages on two ports of localhost, as two sandboxes' are (a second tab of one page is not let to
// stay open, so it is two pages and not two tabs).
const OTHER_URL = process.env.VIBE_PAGE_URL_OTHER

test('a theme chosen on one sandbox\'s page is followed by another\'s on its own port, and is kept as a host-wide cookie', async () => {
  assert.notEqual(new globalThis.URL(URL).port, new globalThis.URL(OTHER_URL).port, 'two pages on different ports')
  assert.equal(new globalThis.URL(URL).hostname, new globalThis.URL(OTHER_URL).hostname, 'on one host')
  const context = await browser.newContext({ colorScheme: 'dark', viewport: { width: 1000, height: 700 } })
  try {
    const one = await context.newPage()
    const two = await context.newPage()
    await one.goto(URL)
    await two.goto(OTHER_URL)
    const themeOf = (page) => page.evaluate(() => document.documentElement.getAttribute('data-theme'))
    assert.equal(await themeOf(two), null)
    await one.click('#link')
    await one.click('#theme-light')
    assert.equal(await themeOf(one), 'light')
    await eventually(two, 'the other port\'s page to follow', async () => (await themeOf(two)) === 'light')
    assert.equal(await two.getAttribute('#theme-light', 'aria-checked'), 'true')
    const cookie = (await context.cookies()).find((c) => c.name === 'vibe-theme')
    assert.ok(cookie, 'the choice is a cookie')
    assert.equal(cookie.value, 'light')
    assert.equal(cookie.path, '/')
    assert.equal(cookie.httpOnly, false, 'the head script reads it')
    assert.equal(cookie.sameSite, 'Lax')
    assert.ok(cookie.expires > Date.now() / 1000 + 300 * 24 * 3600, 'kept for about a year: expires ' + cookie.expires)
    // A page opened afterwards, on the other port (its first one closed: only one of a page is let to stay), starts in it: no flash
    // of the system's first.
    await two.close()
    const three = await context.newPage()
    // Sampled when <body> first exists: the head's scripts have run, and nothing has been drawn yet.
    await three.addInitScript(() => {
      new MutationObserver((_, observer) => {
        if (document.body) { window.__first = document.documentElement.getAttribute('data-theme'); observer.disconnect() }
      }).observe(document, { childList: true, subtree: true })
    })
    await three.goto(OTHER_URL)
    assert.equal(await themeOf(three), 'light')
    assert.equal(await three.evaluate(() => window.__first), 'light')
    // Back to the system's: the cookie goes, and that page follows.
    await one.click('#link')
    await one.click('#theme-system')
    await eventually(three, 'the other port\'s page to go back to the system', async () => (await themeOf(three)) === null)
    assert.equal((await context.cookies()).some((c) => c.name === 'vibe-theme'), false)
  } finally { await context.close() }
})

// The syntax colours of a block in the conversation are the page's own (the ones the Review tab's files have), in the light theme and
// in the dark: the classes the host's colours become are styled inside a conversation block, not only in a file.
test('a coloured block in the conversation has the syntax colours, in the light and the dark theme', async () => {
  for (const colorScheme of ['light', 'dark']) {
    const page = await browser.newPage({ colorScheme, viewport: { width: 1000, height: 700 } })
    try {
      await page.goto(URL)
      const found = await page.evaluate(() => {
        const md = document.createElement('div')
        md.className = 'md'
        md.innerHTML = '<div class="code-block"><pre><code><span class="hl-kw">a</span><span class="hl-str">b</span><span class="hl-comment">c</span><span class="hl-num">d</span><span class="hl-del">e</span><span class="hl-ins">f</span>plain</code></pre></div>'
        document.body.append(md)
        // What a colour variable is, as the browser computes a colour: through an element, as the page's style can only be set from script.
        const probe = (name) => { const p = document.createElement('span'); p.style.color = 'var(' + name + ')'; document.body.append(p); return getComputedStyle(p).color }
        const code = md.querySelector('code')
        const of = (cls) => getComputedStyle(md.querySelector('.' + cls)).color
        return {
          plain: getComputedStyle(code).color,
          kw: of('hl-kw'), str: of('hl-str'), comment: of('hl-comment'), num: of('hl-num'), del: of('hl-del'), ins: of('hl-ins'),
          wantKw: probe('--hl-kw'), wantStr: probe('--hl-str'), wantComment: probe('--hl-comment'), wantNum: probe('--hl-num'), wantDel: probe('--bad'), wantIns: probe('--ok'),
          italic: getComputedStyle(md.querySelector('.hl-comment')).fontStyle,
        }
      })
      assert.equal(found.kw, found.wantKw, colorScheme + ': keyword')
      assert.equal(found.str, found.wantStr, colorScheme + ': string')
      assert.equal(found.comment, found.wantComment, colorScheme + ': comment')
      assert.equal(found.num, found.wantNum, colorScheme + ': number')
      assert.equal(found.del, found.wantDel, colorScheme + ': deleted line of a diff')
      assert.equal(found.ins, found.wantIns, colorScheme + ': inserted line of a diff')
      assert.notEqual(found.del, found.ins, colorScheme + ': deleted and inserted are told apart')
      assert.notEqual(found.kw, found.plain, colorScheme + ': a keyword reads as one')
      assert.equal(found.italic, 'italic')
    } finally { await page.close() }
  }
})

// The status button and New conversation sit at the tab bar's end (see layout.test.js), kept in reach when the tabs need the
// width; their balloon hangs below the tab bar, under the button, and moves nothing; the conversation and the clipboard start
// right under the tab bar, with no bar of their own taking the height.
test('the status button and New conversation sit in the tab bar, in reach at every width, and the conversation starts under it', async () => {
  for (const width of [1500, 1000, 420]) {
    const page = await conversationPage(width)
    try {
      // Opened from the button, the balloon stays (until closed) whatever the page's polls do meanwhile, so every box is read with it open.
      const measure = () => page.evaluate(() => {
        const r = (el) => { const b = (typeof el === 'string' ? document.getElementById(el) : el).getBoundingClientRect(); return { left: b.left, right: b.right, top: b.top, bottom: b.bottom } }
        return { info: r('status-info'), fresh: r('convo-new'), log: r('convo-log'), tabbar: r('tabbar'), balloon: r('status-balloon'),
          clip: r(document.querySelector('.convo-clip')), open: !document.getElementById('status-balloon').hidden,
          viewport: document.documentElement.clientWidth, sideways: document.documentElement.scrollWidth > document.documentElement.clientWidth }
      })
      const closed = await measure()
      for (const key of ['info', 'fresh']) {
        assert.ok(closed[key].top >= closed.tabbar.top && closed[key].bottom <= closed.tabbar.bottom, `${width}px: ${key} is not in the tab bar`)
        assert.ok(closed[key].left >= 0 && closed[key].right <= closed.viewport, `${width}px: ${key} is out of reach (${Math.round(closed[key].left)}–${Math.round(closed[key].right)})`)
      }
      assert.ok(closed.info.right <= closed.fresh.left && closed.fresh.left - closed.info.right < 16, `${width}px: the button is not just left of New conversation`)
      assert.ok(closed.log.top - closed.tabbar.bottom < 30, `${width}px: ${Math.round(closed.log.top - closed.tabbar.bottom)}px between the tab bar and the conversation`)
      // Side by side; narrow, the clipboard is stacked under the conversation.
      if (closed.clip.left > closed.log.left) {
        assert.ok(closed.clip.top - closed.tabbar.bottom < 30, `${width}px: ${Math.round(closed.clip.top - closed.tabbar.bottom)}px between the tab bar and the clipboard`)
      }
      assert.ok(!closed.sideways, `${width}px: the page scrolls sideways`)
      await page.click('#status-info')
      const open = await measure()
      assert.ok(open.open, `${width}px: the balloon did not open`)
      for (const key of ['info', 'fresh', 'log']) {
        assert.equal(Math.round(open[key].top), Math.round(closed[key].top), `${width}px: opening the balloon moved ${key}`)
        assert.equal(Math.round(open[key].left), Math.round(closed[key].left), `${width}px: opening the balloon moved ${key}`)
      }
      assert.ok(open.balloon.left >= 0 && open.balloon.right <= open.viewport, `${width}px: the balloon runs off the page (${Math.round(open.balloon.left)}–${Math.round(open.balloon.right)})`)
      assert.ok(open.balloon.top >= open.tabbar.bottom, `${width}px: the balloon is not below the tab bar`)
      assert.ok(open.balloon.left <= open.info.left && open.balloon.right >= open.info.right, `${width}px: the balloon is not under its button`)
    } finally { await page.close() }
  }
})

// The note beside Refresh that the code has changed under the diff (see reviewstale.test.js) is one more thing in the Review bar
// when it shows: it must not push the controls after it off the page, or the page sideways, at any width.
test('the note that the code has changed fits the Review bar beside Refresh, at every width', async () => {
  for (const width of [1400, 1000, 700]) {
    const page = await browser.newPage({ viewport: { width, height: 900 } })
    try {
      await page.goto(URL)
      await page.click('#tab-review')
      await page.waitForSelector(plusSel('R20'), { state: 'attached' })
      const measure = () => page.evaluate(() => {
        const rect = (id) => { const r = document.getElementById(id).getBoundingClientRect(); return { left: r.left, right: r.right, top: r.top, bottom: r.bottom } }
        return { refresh: rect('review-refresh'), comments: rect('review-comments-open'), wide: document.documentElement.scrollWidth > innerWidth }
      })
      const before = await measure()
      await page.evaluate(() => { document.getElementById('review-stale').hidden = false })
      const after = await measure()
      assert.equal(after.wide, before.wide, `at ${width}px wide, showing the note made the page wider than the window`)
      assert.ok(after.comments.right <= width, `at ${width}px wide, the comments button is pushed off the page (${Math.round(after.comments.right)})`)
      assert.ok(after.refresh.right <= width, `at ${width}px wide, Refresh is pushed off the page`)
      const noteBox = await page.locator('#review-stale').boundingBox()
      assert.ok(noteBox && noteBox.width > 0 && noteBox.x + noteBox.width <= width, `at ${width}px wide, the note isn't drawn inside the window: ${JSON.stringify(noteBox)}`)
    } finally { await page.close() }
  }
})

// A Network log row whose rule is being changed says "Updating…" in its status cell, with a spinner. Wider than the words a status
// is usually (Unblocked), it wrapped, and the row was twice as tall for as long as sbx took; and a column that grows for it moves
// every other column as it comes and goes. The row is made as the page makes one, and its status cell swapped for what the page
// puts there, since the page's own log is empty here.
test('a Network log row says it is updating without growing, and without moving its columns', async () => {
  const page = await browser.newPage({ viewport: { width: 1400, height: 900 } })
  try {
    await page.goto(URL)
    await page.click('#tab-log')
    await page.waitForSelector('#log-table')
    const measured = await page.evaluate(() => {
      const body = document.querySelector('#log-table tbody')
      const row = document.createElement('tr')
      row.className = 'entry'
      const cell = (cls, html) => { const td = document.createElement('td'); if (cls) td.className = cls; td.innerHTML = html; return td }
      const status = cell('', '<span class="status unblocked">Unblocked</span>')
      row.append(cell('when', '13 Nov, 07:57:36'), cell('host', 'kernel.org:443'), cell('num', '1'), status,
        cell('mono', 'no applicable policies for op(action=net:connect:tcp, resource=net:domain:kernel.org:443)'), cell('', '<button type="button" class="small">Allow</button>'))
      body.append(row)
      const widths = () => Array.from(document.querySelectorAll('#log-table thead th')).map((th) => Math.round(th.getBoundingClientRect().width * 10) / 10)
      const before = { height: row.getBoundingClientRect().height, widths: widths() }
      status.innerHTML = '<span class="updating"><span class="spinner" aria-hidden="true"></span>Updating…</span>'
      const during = { height: row.getBoundingClientRect().height, widths: widths() }
      return { before, during }
    })
    assert.ok(measured.during.height <= measured.before.height + 1, `the row is ${measured.during.height}px tall while updating, ${measured.before.height}px otherwise`)
    assert.deepEqual(measured.during.widths, measured.before.widths, `a column changed width when the row began to say it is updating: ${JSON.stringify(measured.before.widths)} then ${JSON.stringify(measured.during.widths)}`)
  } finally { await page.close() }
})

// A host wrapped in the middle of its port ("kernel.org:44" then "3") and a rule's text broken in the middle of its words are hard to read,
// and both were so whenever a long rule text squeezed the other columns. The host keeps its width; the rule breaks between its words.
test('in the Network log a host stays on one line and a rule breaks between its words, not in them', async () => {
  const page = await browser.newPage({ viewport: { width: 1100, height: 900 } })
  try {
    await page.goto(URL)
    await page.click('#tab-log')
    await page.waitForSelector('#log-table')
    const measured = await page.evaluate(() => {
      const body = document.querySelector('#log-table tbody')
      const row = document.createElement('tr')
      row.className = 'entry'
      const cell = (cls, html) => { const td = document.createElement('td'); if (cls) td.className = cls; td.innerHTML = html; return td }
      const rule = 'denied: rule "local:49b1b3fa-a378-47c1-a4bd-4b3dc7c0f3fb" matched op(action=net:connect:tcp, resource=net:domain:mirrors.kernel.org:443)'
      const host = cell('host', 'mirrors.kernel.org:443')
      const text = cell('mono', rule)
      row.append(cell('when', '13 Nov, 15:14:21'), host, cell('num', '1'), cell('', '<span class="status blocked">Blocked</span>'), text, cell('', '<button type="button" class="small">Allow</button>'))
      body.append(row)
      // Lines a run of text sits on: more than one rectangle for it means it was broken.
      const lines = (td, from, to) => { const r = document.createRange(); r.setStart(td.firstChild, from); r.setEnd(td.firstChild, to); return r.getClientRects().length }
      const hostLines = lines(host, 0, host.textContent.length)
      const split = []
      let at = 0
      for (const word of rule.split(' ')) {
        if (word && lines(text, at, at + word.length) > 1 && word.length < 40) split.push(word)
        at += word.length + 1
      }
      return { hostLines, split, ruleLines: lines(text, 0, rule.length), cellWidth: text.getBoundingClientRect().width, hostWidth: host.getBoundingClientRect().width, hostMin: getComputedStyle(host).minWidth, hostFont: getComputedStyle(host).fontFamily + ' ' + getComputedStyle(host).fontSize }
    })
    assert.equal(measured.hostLines, 1, 'the host is broken over lines: ' + JSON.stringify(measured))
    assert.deepEqual(measured.split, [], `words of the rule were broken in the middle (cell ${measured.cellWidth}px wide)`)
  } finally { await page.close() }
})

// "Removing…" is wider than the Remove button it replaces, and the columns of the Network rules moved to make room for it, as the log's did for
// "Updating…": the last column keeps the width the words need.
test('a Network rules row says it is removing without moving the columns', async () => {
  const page = await browser.newPage({ viewport: { width: 1400, height: 900 } })
  try {
    await page.goto(URL)
    await page.click('#tab-rules')
    await page.waitForSelector('#rules-table')
    const measured = await page.evaluate(() => {
      const body = document.querySelector('#rules-table tbody')
      const row = document.createElement('tr')
      row.className = 'entry'
      const cell = (cls, html) => { const td = document.createElement('td'); if (cls) td.className = cls; td.innerHTML = html; return td }
      const action = cell('', '<button type="button" class="small ghost">Remove</button>')
      row.append(cell('', '<span class="status allowed">Allowed</span>'), cell('mono', 'test.example.org'), cell('', 'scoped'), cell('', 'sandbox:vibe'), cell('', ''), action)
      body.append(row)
      const widths = () => Array.from(document.querySelectorAll('#rules-table thead th')).map((th) => Math.round(th.getBoundingClientRect().width * 10) / 10)
      const before = { height: row.getBoundingClientRect().height, widths: widths() }
      action.innerHTML = '<span class="updating"><span class="spinner" aria-hidden="true"></span>Removing…</span>'
      const during = { height: row.getBoundingClientRect().height, widths: widths() }
      return { before, during }
    })
    assert.ok(measured.during.height <= measured.before.height + 1, `the row is ${measured.during.height}px tall while removing, ${measured.before.height}px otherwise`)
    assert.deepEqual(measured.during.widths, measured.before.widths, `a column changed width when the row began to say it is removing: ${JSON.stringify(measured.before.widths)} then ${JSON.stringify(measured.during.widths)}`)
  } finally { await page.close() }
})

test('a state poll cut off by its page closing is not an error, and any other failure of one still is', async () => {
  const failing = (e) => ({ fetch: async () => { throw e }, fulfill: async () => {} })
  const gone = new Error('apiResponse.json: Response has been disposed')
  const broken = new Error('the server answered 500')
  const open = await browser.newPage()
  try {
    await assert.rejects(stateWith(open, {})(failing(broken)), /answered 500/, 'a real failure while the page is open was swallowed')
    // A page being closed disposes what is in flight before it counts as closed: the error's words say so while isClosed() is false.
    await stateWith(open, {})(failing(gone))
    await stateWith(open, {})(failing(new Error('route.fetch: Request context disposed.')))
  } finally { await open.close() }
  const closed = await browser.newPage()
  await closed.close()
  await stateWith(closed, {})(failing(gone))
  await stateWith(closed, {})(failing(broken))
})

// A countdown bar (see the countdown tests in page.test.js) runs for as long as its --countdown-ms says, inside the top edge of what it
// is in, and stands still when held: jsdom runs no animations.
test('a countdown bar shrinks over its time inside the top edge of its toast, and is full and still when held', async () => {
  const page = await browser.newPage({ viewport: { width: 1000, height: 700 } })
  try {
    await page.goto(URL)
    const read = await page.evaluate(() => {
      const t = document.getElementById('toast')
      t.textContent = 'Copied'
      t.hidden = false
      t.showPopover()
      const bar = document.createElement('span')
      bar.className = 'countdown'
      bar.style.setProperty('--countdown-ms', '4000ms')
      t.append(bar)
      const held = document.createElement('span')
      held.className = 'countdown held'
      document.getElementById('status-balloon').append(held)
      const s = getComputedStyle(bar)
      const tr = t.getBoundingClientRect()
      const br = bar.getBoundingClientRect()
      return { name: s.animationName, duration: s.animationDuration, timing: s.animationTimingFunction, height: br.height,
        topInside: br.top - tr.top, leftInside: br.left - tr.left, rightInside: tr.right - br.right,
        heldName: getComputedStyle(held).animationName }
    })
    assert.equal(read.name, 'countdown')
    assert.equal(read.duration, '4s')
    assert.equal(read.timing, 'linear')
    assert.equal(read.height, 2)
    assert.ok(read.topInside >= 0 && read.topInside <= 2, `not along the top edge: ${read.topInside}px down`)
    assert.ok(read.leftInside > 0 && read.rightInside > 0, 'it runs into the rounded corners')
    assert.equal(read.heldName, 'none', 'a held bar moves')
    // Set to its middle, not waited for: a busy runner's clock would make the reading anything.
    const scale = await page.evaluate(() => {
      const bar = document.querySelector('#toast .countdown')
      const run = bar.getAnimations()[0]
      run.pause()
      run.currentTime = 2000
      return new DOMMatrix(getComputedStyle(bar).transform).a
    })
    assert.ok(Math.abs(scale - 0.5) < 0.01, `halfway through, it is at ${scale} of its width`)
  } finally { await page.close() }
})

// The permission mode beside Send (see permissionmode.test.js) takes no extra height: the bar under the prompt is as tall with it
// as without, wide and narrow (it made the row taller when it first showed).
test('the permission mode beside Send leaves the bar under the prompt no taller, wide and narrow', async () => {
  for (const width of [1500, 1000, 600]) {
    const page = await conversationPage(width)
    try {
      const m = await page.evaluate(() => {
        const bar = document.getElementById('convo-send').closest('.bar')
        const label = document.getElementById('agent-mode')
        const before = bar.getBoundingClientRect().height
        label.textContent = 'Permissions: Bypass permissions'
        label.hidden = false
        const r = (el) => { const b = el.getBoundingClientRect(); return { top: b.top, bottom: b.bottom, height: b.height } }
        const b = bar.getBoundingClientRect()
        const l = label.getBoundingClientRect()
        const s = document.getElementById('convo-send').getBoundingClientRect()
        return { before, after: b.height, label: r(label), send: r(document.getElementById('convo-send')),
          inside: l.left >= b.left - 1 && s.right <= b.right + 1, page: document.documentElement.scrollWidth <= document.documentElement.clientWidth }
      })
      assert.ok(m.after <= m.before + 1, `at ${width}px the bar grew from ${m.before}px to ${m.after}px (label ${JSON.stringify(m.label)}, Send ${JSON.stringify(m.send)})`)
      assert.ok(m.inside, `at ${width}px the label or Send runs out of the bar`)
      assert.ok(m.page, `at ${width}px the page scrolls sideways`)
    } finally { await page.close() }
  }
})

// The permission mode beside Send shows only when it isn't the one chosen (see permissionmode.test.js), and then always in amber,
// the colour the page warns in.
test('the permission mode beside Send is amber whenever it shows', async () => {
  const page = await conversationPage(1500)
  try {
    const m = await page.evaluate(() => {
      const label = document.getElementById('agent-mode')
      label.textContent = 'Permissions: Manual'
      label.hidden = false
      const probe = document.createElement('span')
      probe.style.color = 'var(--amber)'
      document.body.append(probe)
      const amber = getComputedStyle(probe).color
      probe.remove()
      return { label: getComputedStyle(label).color, amber }
    })
    assert.equal(m.label, m.amber)
  } finally { await page.close() }
})

// activityPage opens the Activity tab on a day whose branches have long names (and, with many, enough of them to scroll), its calls
// answered here.
async function activityPage(width, many = 0) {
  const page = await browser.newPage({ viewport: { width, height: 900 } })
  await page.route('**/api/state', stateWith(page, { activity: true }))
  const commits = (n) => Array.from({ length: n }, (_, i) => ':bug: line ' + (i + 1) + ' saying what was done, long enough to need wrapping on a narrow window, and then some')
  const branch = (repo, name, hours, more = {}) => Object.assign({
    repo, branch: name, hours, commits: commits(1),
    folders: ['~/code/' + repo], stretches: [{ start: '2026-11-26T09:10:00Z', end: '2026-11-26T11:40:00Z', measured: true }],
    measuredMinutes: 150, estimatedMinutes: 0,
  }, more)
  const branches = [
    branch('yumbi-web', 'feat/a-branch-name-as-long-as-they-come-in-a-busy-team-with-a-ticket-number-1234', 3, { commits: commits(many ? 20 : 1) }),
    branch('a-repository-with-a-long-name-too', 'fix/y', 1, { estimatedMinutes: 30, ticket: 'https://trello.com/c/abc' }),
  ]
  for (let i = 0; i < many; i++) branches.push(branch('vibe', 'feat/n' + String(i).padStart(2, '0'), 0.5))
  const day = { date: '2026-11-26', hours: 4 + many / 2, branches }
  await page.route('**/api/activity', (route) => route.fulfill({ contentType: 'application/json', body: JSON.stringify({
    report: { day, today: '2026-11-26', earliest: '2026-11-19', problems: [] }, attention: [], problems: [], rounding: '30m',
    summaries: day.branches.map((b, i) => ({ key: 'k' + i, state: 'ready', bullets: ['what stands out on ' + b.branch + ', said in a line long enough to wrap'] })) }) }))
  await page.goto(URL)
  await page.click('#tab-activity')
  await page.waitForSelector('.activity-toggle')
  return page
}

test("each branch's row is one line on the page at every width, a long name cut short rather than pushing the rest off", async () => {
  for (const width of [1400, 800, 420]) {
    const page = await activityPage(width)
    try {
      const rows = await page.evaluate(() => [...document.querySelectorAll('.activity-head')].map((s) => {
        const r = s.getBoundingClientRect()
        // What isn't displayed (the bar, on a narrow window) has no box to measure.
        const kids = [...s.querySelectorAll('.activity-toggle > *, .activity-info')].map((c) => c.getBoundingClientRect()).filter((k) => k.width > 0)
        return { right: Math.max(...kids.map((k) => k.right)), top: Math.min(...kids.map((k) => k.top)), bottom: Math.max(...kids.map((k) => k.bottom)), height: r.height }
      }))
      const pageWidth = await page.evaluate(() => document.documentElement.clientWidth)
      for (const row of rows) {
        assert.ok(row.right <= pageWidth, `at ${width}px, a row runs off the page: ${JSON.stringify(row)} past ${pageWidth}`)
        assert.ok(row.bottom - row.top < 30, `at ${width}px, a row is more than one line: ${JSON.stringify(row)}`)
      }
      const hours = await page.locator('.activity-hours').first().boundingBox()
      assert.ok(hours && hours.width > 0, `at ${width}px, the hours aren't shown`)
      // A repository's heading and its rows line up: the hours, and the bar where there is one.
      const lined = await page.evaluate(() => {
        const box = (sel, within) => within.querySelector(sel) ? within.querySelector(sel).getBoundingClientRect() : null
        const group = document.querySelector('.activity-group')
        const head = group.querySelector('.activity-group-head'), row = group.querySelector('.activity-toggle')
        const edges = (b) => b && b.width ? [Math.round(b.left), Math.round(b.right)] : null
        return { hours: [edges(box('.activity-hours', head)), edges(box('.activity-hours', row))], bar: [edges(box('meter', head)), edges(box('meter', row))] }
      })
      assert.deepEqual(lined.hours[0], lined.hours[1], `at ${width}px, the heading's hours aren't over its rows': ${JSON.stringify(lined)}`)
      assert.deepEqual(lined.bar[0], lined.bar[1], `at ${width}px, the heading's bar isn't over its rows': ${JSON.stringify(lined)}`)
      // The summary and commits sit side by side where there is room, one over the other where there isn't, never off the page.
      await page.click('.activity-toggle')
      const [summary, commits] = await page.evaluate(() => [...document.querySelector('.activity-work').children].map((c) => {
        const r = c.getBoundingClientRect()
        return { left: r.left, right: r.right, top: r.top, bottom: r.bottom }
      }))
      assert.ok(summary.right <= pageWidth && commits.right <= pageWidth, `at ${width}px, a side runs off the page`)
      if (width >= 800) assert.ok(commits.left >= summary.right && commits.top === summary.top, `at ${width}px, the sides aren't side by side: ${JSON.stringify([summary, commits])}`)
      else assert.ok(commits.top >= summary.bottom, `at ${width}px, the sides overlap: ${JSON.stringify([summary, commits])}`)
    } finally { await page.close() }
  }
})

test('opening a row below the open one keeps the row clicked where it was on the screen', async () => {
  const page = await activityPage(1200, 40)
  try {
    const toggles = page.locator('.activity-toggle')
    await toggles.nth(0).click()
    // Down to a row below the open one's long commits, as reading on would.
    const target = toggles.nth(30)
    await target.scrollIntoViewIfNeeded()
    const before = (await target.boundingBox()).y
    await target.click()
    const after = (await target.boundingBox()).y
    assert.ok(Math.abs(after - before) <= 2, `the row clicked moved from ${before} to ${after}`)
    assert.equal(await toggles.nth(0).getAttribute('aria-expanded'), 'false', 'the first row closed')
    assert.equal(await target.getAttribute('aria-expanded'), 'true')
  } finally { await page.close() }
})

// weekPage opens the Activity tab's week: many repositories, long names among them, a few big and many small.
async function weekPage(width) {
  const page = await browser.newPage({ viewport: { width, height: 900 } })
  await page.route('**/api/state', stateWith(page, { activity: true }))
  const names = ['vibe', 'yumbi-web', 'codeo.core', 'NExpect', 'PeanutButter', 'a-repository-with-a-long-name-too', 'zarro', 'yafs', 'yumbi-api',
    'codeo.infra', 'dotfiles', 'gitea-mirror']
  const repos = names.map((repo, i) => {
    const days = [0, 1, 2, 3, 4, 5, 6].map((d) => (i === 0 ? 4 : (i + d) % 3 === 0 ? 0.5 : 0))
    const hours = days.reduce((a, b) => a + b, 0)
    const commits = [{ date: '2026-11-24', lines: [':bug: a commit saying what was done, long enough to need wrapping on a narrow window, and then some'] }]
    return { repo, days, hours, branches: [0, 1].map((n) => ({ branch: 'feat/a-branch-name-as-long-as-they-come-' + i + '-' + n, days, hours: hours / 2, commits })) }
  }).filter((r) => r.hours > 0)
  const week = { start: '2026-11-23', days: ['2026-11-23', '2026-11-24', '2026-11-25', '2026-11-26', '2026-11-27', '2026-11-28', '2026-11-29'],
    unread: [], today: '2026-11-26', earliest: '2026-11-13', problems: [], repos, hours: repos.reduce((a, r) => a + r.hours, 0) }
  const summaries = Object.fromEntries(repos.flatMap((r) => r.branches.map((b) => [r.repo + ' ' + b.branch,
    { key: 'k', state: 'ready', bullets: ['what stands out on ' + b.branch + ' this week, said in a line long enough to wrap'] }])))
  await page.route('**/api/activity/week*', (route) => route.fulfill({ contentType: 'application/json', body: JSON.stringify({
    week, fills: Object.fromEntries(repos.map((r, i) => [r.repo, i])), colourBlind: false, rounding: '30m', attention: [], summaries }) }))
  await page.route('**/api/activity', (route) => route.fulfill({ contentType: 'application/json', body: JSON.stringify({
    report: { day: { date: '2026-11-26', hours: 0, branches: [] }, today: '2026-11-26', earliest: '2026-11-13', problems: [] }, attention: [], problems: [], rounding: '30m', summaries: [] }) }))
  await page.goto(URL)
  await page.click('#tab-activity')
  await page.click('#activity-mode [data-mode="week"]')
  await page.waitForSelector('#activity-week-pie path')
  return page
}

test("the week's pie, its list and the day columns fit the window at every width, and the fills are drawn", async () => {
  for (const width of [1400, 800, 420]) {
    const page = await weekPage(width)
    try {
      const m = await page.evaluate(() => {
        const panel = document.getElementById('panel-activity')
        const box = (id) => document.getElementById(id).getBoundingClientRect()
        const slice = document.querySelector('#activity-week-pie path')
        const pattern = document.getElementById(slice.getAttribute('fill').replace(/^url\(#|\)$/g, ''))
        return { overflow: panel.scrollWidth - panel.clientWidth, panelRight: panel.getBoundingClientRect().right,
          pie: box('activity-week-pie'), legend: box('activity-week-legend'), columns: box('activity-week-columns'), pattern: !!pattern }
      })
      assert.ok(m.overflow <= 1, `the week overflows sideways by ${m.overflow}px at ${width}px`)
      for (const part of ['pie', 'legend', 'columns']) {
        assert.ok(m[part].width > 0 && m[part].right <= m.panelRight + 1, `the ${part} isn't drawn within the window at ${width}px: ${JSON.stringify(m[part])}`)
      }
      assert.ok(m.pattern, `a slice's fill isn't drawn at ${width}px`)
      await page.click('#activity-week-legend button >> nth=0')
      await page.click('#activity-week-all')
      const open = await page.evaluate(() => {
        const panel = document.getElementById('panel-activity')
        const heads = [...document.querySelectorAll('#activity-week-branches .activity-head')].map((h) => {
          // The name's line: the days' line under it is the button's too.
          const kids = [...h.querySelectorAll('.activity-toggle > :not(.activity-week-days), .activity-actions')].map((c) => c.getBoundingClientRect()).filter((k) => k.width > 0)
          return { top: Math.min(...kids.map((k) => k.top)), bottom: Math.max(...kids.map((k) => k.bottom)), right: Math.max(...kids.map((k) => k.right)) }
        })
        return { overflow: panel.scrollWidth - panel.clientWidth, panelRight: panel.getBoundingClientRect().right, heads,
          panes: document.querySelectorAll('#activity-week-branches .activity-pane').length }
      })
      assert.equal(open.panes, 4, `Expand all didn't open both rows at ${width}px`)
      assert.ok(open.overflow <= 1, `the open rows overflow sideways by ${open.overflow}px at ${width}px`)
      for (const h of open.heads) {
        assert.ok(h.bottom - h.top < 40 && h.right <= open.panelRight + 1, `a row isn't one line within the window at ${width}px: ${JSON.stringify(h)}`)
      }
      if (width === 1400) await page.screenshot({ path: '/tmp/activity-week.png', fullPage: true })
    } finally { await page.close() }
  }
})

test("a balloon opens just under its own button: a row's (i), the help's, and the day's list", async () => {
  const page = await activityPage(1200)
  try {
    const near = async (button, box, align) => {
      await page.click(button)
      const b = await page.locator(button).boundingBox()
      const x = await page.locator(box).boundingBox()
      assert.ok(x, `${box} didn't open`)
      assert.ok(x.y >= b.y + b.height && x.y - (b.y + b.height) <= 8, `${box} isn't just under ${button}: ${JSON.stringify({ b, x })}`)
      const edge = align === 'right' ? Math.abs(x.x + x.width - (b.x + b.width)) : Math.abs(x.x - b.x)
      assert.ok(edge <= 2, `${box} isn't lined up with ${button}'s ${align} edge: ${JSON.stringify({ b, x })}`)
    }
    await near('.activity-info >> nth=1', '#activity-row-balloon', 'right')
    await page.screenshot({ path: '/tmp/activity-balloon.png' })
    await near('#activity-help', '#activity-help-balloon', 'left')
    await near('#activity-day', '#activity-days-list', 'left')
  } finally { await page.close() }
})

test("the power menu's progress dialog never scrolls sideways itself, wide and narrow: only its log does, for a line too long to wrap", async () => {
  for (const width of [1400, 400]) {
    const page = await browser.newPage({ viewport: { width, height: 900 } })
    try {
      await page.goto(URL)
      await page.evaluate(() => {
        document.getElementById('power-log').textContent = 'vibe: its page:\nhttp://localhost:10000/#' + 'f'.repeat(120) + '\n'
        document.getElementById('power-progress').showModal()
      })
      const sizes = await page.evaluate(() => {
        const d = document.getElementById('power-progress')
        return { scrollWidth: d.scrollWidth, clientWidth: d.clientWidth }
      })
      assert.ok(sizes.scrollWidth <= sizes.clientWidth, `at ${width}px wide, the dialog scrolls sideways: ${JSON.stringify(sizes)}`)
    } finally { await page.close() }
  }
})
