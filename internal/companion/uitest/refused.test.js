// A turn whose credentials the API refused (a bad API key in sbx): vibe stops it at once, and the Conversation tab says why and
// what to do, not "Stopped." as though the user had stopped it.
'use strict'
const test = require('node:test')
const assert = require('node:assert/strict')
const { openPage } = require('./page.js')

const retry = { type: 'system', subtype: 'api_retry', attempt: 3, max_retries: 10, error_status: 401, error: 'authentication_failed' }
const result = { type: 'result', subtype: 'error_during_execution', is_error: true, errors: ['AxiosError: Request failed with status code 502'] }

async function pageWith({ signin }) {
  const events = [{ seq: 1, kind: 'user', text: 'please say hi' }, { seq: 2, kind: 'agent', agent: retry }, { seq: 3, kind: 'refused' },
    { seq: 4, kind: 'agent', text: 'refused', agent: result }, { seq: 5, kind: 'done', text: 'refused' }]
  const p = await openPage({
    routes: {
      '/api/state': { sandbox: 'box', sandboxTabs: true, conversation: true, admin: true, signin, signinStart: signin, attention: {} },
      '/api/admin': { state: 'running', info: '' },
      '/api/signin': { agent: 'claude', docker: { state: 'signed-in', manual: [] }, agentSignIn: { state: 'signed-in', manual: [] } },
      '/api/signin/job': { kind: '', lines: [] },
      '/api/conversation': (call) => {
        const after = Number(new URLSearchParams(call.query).get('after') || 0)
        return { events: events.filter((e) => e.seq > after), last: 5, running: false }
      },
      '/api/log': { entries: [] },
    },
    storage: { 'vibe-companion-tab': 'conversation' },
  })
  await p.every('pollConversation')
  return p
}

const said = (p) => p.$('convo-log').textContent

test('a refused turn says the credentials were refused and what to do, with a button to the Sign-in card', async () => {
  const p = await pageWith({ signin: true })
  try {
    const notes = p.$('convo-log').querySelectorAll('.msg.error')
    assert.equal(notes.length, 1, 'one error, the refusal: not the stopped turn\'s own errors as well')
    assert.match(notes[0].textContent, /refused the agent's credentials/)
    assert.match(notes[0].textContent, /sbx secret rm anthropic -f/)
    assert.match(notes[0].textContent, /send your prompt again/)
    const open = p.button('Open Sign-in', notes[0])
    assert.ok(open, 'no button to the Sign-in card')
  } finally { p.close() }
})

test('a refused turn is not said to have been stopped', async () => {
  const p = await pageWith({ signin: true })
  try {
    assert.doesNotMatch(said(p), /Stopped\./)
  } finally { p.close() }
})

test('with no sign-in on this page, a refused turn says where to sign in instead', async () => {
  const p = await pageWith({ signin: false })
  try {
    const note = p.$('convo-log').querySelector('.msg.error')
    assert.match(note.textContent, /refused the agent's credentials/)
    assert.ok(!p.button('Open Sign-in', note), 'a button to a Sign-in card this page has not got')
  } finally { p.close() }
})
