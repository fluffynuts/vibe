// A big review in a real Firefox (Playwright's): only the files near the screen have their lines drawn, and going to a
// file or a comment far away still lands on it, which jsdom (no layout, no scrolling) can't show. Run by `node --test`
// from firefox_test.go (TestABigReviewInFirefox), which serves the page (VIBE_PAGE_URL) for a repository of 200 changed
// files of 40 lines (src/dirNN/fileNNNN.go), with the agent's comments on files 0, 100 and 109 (the last in the tree's order: dir09, about ten files from the end).
// Needs `npm ci` and `npx playwright install firefox` in this folder.
'use strict'
const test = require('node:test')
const assert = require('node:assert/strict')
const { firefox } = require('playwright')

const URL = process.env.VIBE_PAGE_URL

let browser
test.before(async () => { browser = await firefox.launch() })
test.after(async () => { if (browser) await browser.close() })

async function reviewPage() {
  const page = await browser.newPage({ viewport: { width: 1400, height: 900 } })
  await page.goto(URL)
  await page.click('#tab-review')
  await page.waitForFunction(() => document.querySelectorAll('.review-file').length === 200)
  return page
}

const name = (n) => `file${String(n).padStart(4, '0')}.go`

test('a big review draws the lines of the files near the screen, and of every file with a comment', async () => {
  const page = await reviewPage()
  try {
    // Counted at one moment: files come near the screen, and are drawn, between two calls into the page.
    const { drawn, waiting } = await page.evaluate(() => ({
      drawn: [...document.querySelectorAll('.review-file')]
        .filter((c) => c.querySelector(':scope > table.review-lines')).map((c) => c.dataset.path.replace(/.*\//, '')),
      waiting: document.querySelectorAll('.review-file > .review-lazy').length,
    }))
    assert.ok(drawn.length < 50, `${drawn.length} of 200 files drawn`)
    for (const n of [0, 100, 109]) assert.ok(drawn.includes(name(n)), `${name(n)}, commented on, is drawn`)
    assert.equal(waiting, 200 - drawn.length, 'the rest hold their place, waiting to be drawn')
  } finally { await page.close() }
})

// A smooth scroll is aimed where its target is as it sets out: files drawn on the way, taller than guessed, moved the
// target on, and a click in the tree stopped thousands of pixels short of a file far down.
test('the tree goes to a file far down: it lands just under the bar, its lines drawn', async () => {
  const page = await reviewPage()
  try {
    for (const n of [180, 60]) {
      await page.evaluate((file) => [...document.querySelectorAll('#review-tree [data-path]')].find((b) => b.dataset.path.endsWith(file)).click(), name(n))
      await page.waitForFunction((file) => {
        const card = [...document.querySelectorAll('.review-file')].find((c) => c.dataset.path.endsWith(file))
        const bar = document.querySelector('#panel-review > .bar').getBoundingClientRect().bottom
        return Math.abs(card.getBoundingClientRect().top - bar - 8) <= 1 && !!card.querySelector(':scope > table.review-lines')
      }, name(n), { timeout: 5000 }).catch(async () => {
        const at = await page.evaluate((file) => {
          const card = [...document.querySelectorAll('.review-file')].find((c) => c.dataset.path.endsWith(file))
          return { top: card.getBoundingClientRect().top, bar: document.querySelector('#panel-review > .bar').getBoundingClientRect().bottom, drawn: !!card.querySelector('table') }
        }, name(n))
        assert.fail(`${name(n)} isn't where the tree went: ${JSON.stringify(at)}`)
      })
    }
  } finally { await page.close() }
})

test('the comment arrows go round to the last comment, far down, and put it just under its file\'s header', async () => {
  const page = await reviewPage()
  try {
    await page.click('#review-prev-comment')
    await page.waitForFunction(() => {
      const thread = document.activeElement && document.activeElement.closest('.review-thread')
      if (!thread || !thread.closest('.review-file').dataset.path.endsWith('file0109.go')) return false
      const bar = document.querySelector('#panel-review > .bar').getBoundingClientRect().bottom
      const head = thread.closest('.review-file').querySelector(':scope > header').getBoundingClientRect().height
      return Math.abs(thread.getBoundingClientRect().top - (bar + head + 8)) <= 1
    }, null, { timeout: 5000 }).catch(async () => {
      const at = await page.evaluate(() => {
        const a = document.activeElement
        const thread = a && a.closest('.review-thread')
        if (!thread) return { focused: a && (a.id || a.tagName) }
        return { file: thread.closest('.review-file').dataset.path, top: thread.getBoundingClientRect().top,
          bar: document.querySelector('#panel-review > .bar').getBoundingClientRect().bottom,
          head: thread.closest('.review-file').querySelector(':scope > header').getBoundingClientRect().height }
      })
      assert.fail(`the last comment isn't where the arrow went: ${JSON.stringify(at)}`)
    })
  } finally { await page.close() }
})

test("the page's search finds a line in a file far down, not drawn yet, and brings it into view, marked", async () => {
  const page = await reviewPage()
  try {
    await page.keyboard.press('Control+f')
    await page.waitForFunction(() => document.activeElement === document.getElementById('review-find-input'))
    await page.fill('#review-find-input', 'line 30 of file 150 changed')
    await page.waitForFunction(() => document.getElementById('review-find-count').textContent === '1 of 1')
    await page.waitForFunction(() => {
      const h = CSS.highlights.get('review-find-current')
      const r = h && [...h][0]
      if (!r || r.toString() !== 'line 30 of file 150 changed') return false
      const at = r.getBoundingClientRect()
      const panel = document.getElementById('panel-review').getBoundingClientRect()
      const bar = document.querySelector('#panel-review > .bar').getBoundingClientRect().bottom
      return at.top >= bar && at.bottom <= panel.bottom
    }, null, { timeout: 5000 })
  } finally { await page.close() }
})
