// Going to a comment a little way down, in a real Firefox (Playwright's): on the way is long.txt, not drawn yet, whose long
// lines wrap, so it is drawn taller than its place was reckoned. The comment must still land just under its file's header.
// A smooth scroll, aimed where the comment was as it set out, stopped short by the difference. Run by `node --test` from
// firefox_test.go (TestANearCommentInFirefox), which serves the page (VIBE_PAGE_URL).
'use strict'
const test = require('node:test')
const assert = require('node:assert/strict')
const { firefox } = require('playwright')

const URL = process.env.VIBE_PAGE_URL

test('the comment arrow goes to a comment past a file whose lines wrap, and puts it just under its file\'s header', async () => {
  const browser = await firefox.launch()
  try {
    const page = await browser.newPage({ viewport: { width: 1400, height: 1600 } })
    await page.goto(URL)
    await page.click('#tab-review')
    await page.waitForFunction(() => document.querySelectorAll('.review-file').length === 4)
    // What makes it a test of this: long.txt waits to be drawn, and the comment is near enough not to be jumped to.
    const before = await page.evaluate(() => {
      const card = (name) => [...document.querySelectorAll('.review-file')].find((c) => c.dataset.path === name)
      const panel = document.getElementById('panel-review')
      return { lazy: !!card('long.txt').querySelector(':scope > .review-lazy'),
        near: card('target.go').getBoundingClientRect().top - panel.getBoundingClientRect().top < 2 * panel.clientHeight }
    })
    assert.deepEqual(before, { lazy: true, near: true }, 'the page isn\'t laid out as this test needs')
    await page.click('#review-next-comment')
    await page.waitForFunction(() => {
      const thread = document.activeElement && document.activeElement.closest('.review-thread')
      if (!thread) return false
      const bar = document.querySelector('#panel-review > .bar').getBoundingClientRect().bottom
      const head = thread.closest('.review-file').querySelector(':scope > header').getBoundingClientRect().height
      return Math.abs(thread.getBoundingClientRect().top - (bar + head + 8)) <= 1
    }, null, { timeout: 5000 }).catch(async () => {
      const at = await page.evaluate(() => {
        const thread = document.activeElement && document.activeElement.closest('.review-thread')
        return thread && { top: thread.getBoundingClientRect().top, bar: document.querySelector('#panel-review > .bar').getBoundingClientRect().bottom,
          head: thread.closest('.review-file').querySelector(':scope > header').getBoundingClientRect().height }
      })
      assert.fail(`the comment isn't where the arrow went: ${JSON.stringify(at)}`)
    })
  } finally { await browser.close() }
})
