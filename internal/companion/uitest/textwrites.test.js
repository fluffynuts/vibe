// The page's scripts give an element found by its id its text through setText, never by writing textContent: written again
// with the same words, textContent is a new text node, and the selection of anyone copying from it is gone. Much of the page
// is drawn again on each poll, every couple of seconds, so a notice whose text didn't change couldn't be selected at all.
'use strict'
const test = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')

const ui = path.join(__dirname, '..', 'ui')

for (const file of fs.readdirSync(ui).filter((f) => f.endsWith('.js'))) {
  test(file + " gives elements found by id their text through setText, which leaves the same words alone", () => {
    const text = fs.readFileSync(path.join(ui, file), 'utf8').replace(/\r\n/g, '\n')
    const direct = []
    for (const [i, line] of text.split('\n').entries()) {
      if (/\$\(\s*['"`][^'"`]+['"`]\s*\)\.(textContent|innerText)\s*=(?!=)/.test(line)) direct.push((i + 1) + ': ' + line.trim())
    }
    assert.deepEqual(direct, [], 'use setText($(id), text)')
  })
}
