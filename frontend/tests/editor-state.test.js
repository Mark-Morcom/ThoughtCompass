import test from 'node:test'
import assert from 'node:assert/strict'
import { newEditor, parseEditorSession, hasEditorDraft } from '../src/lib/editor-state.js'
import { shellSnapshot } from '../src/lib/shell-state.js'

function session(editors = [newEditor('calendar')]) {
  return { version: 2, sidebar: { visible: false, width: 300 }, editors, activeId: editors[0]?.id ?? null, closed: [] }
}

test('v1 migrates to one stable editor without copying resource data', () => {
  const restored = parseEditorSession(JSON.stringify(shellSnapshot('list', 'aaaaaaaa-aaaa-4aaa-aaaa-aaaaaaaaaaaa', 'planned', false, 300)))
  assert.equal(restored.version, 2)
  assert.equal(restored.editors[0].id, 'main-editor')
  assert.equal(restored.editors[0].listID, 'aaaaaaaa-aaaa-4aaa-aaaa-aaaaaaaaaaaa')
  assert.equal(restored.activeId, 'main-editor')
})

test('independent instances round trip with their own contexts', () => {
  const first = newEditor('calendar')
  const second = newEditor('calendar')
  first.context.calendar = { mode: 'week', cursor: '2026-12-01' }
  second.context.calendar = { mode: 'month', cursor: '2027-02-01' }
  const state = session([first, second])
  assert.notEqual(first.id, second.id)
  assert.deepEqual(parseEditorSession(JSON.stringify(state)), state)
})





test('invalid sessions are rejected while unknown tools remain recoverable descriptors', () => {
  const state = session()
  for (const mutate of [
    s => s.version = 99,
    s => s.activeId = 'missing',
    s => s.closed.push(s.editors[0]),
    s => s.editors[0].context = [],
    s => s.editors[0].groupId = 'split',
    s => s.editors[0].listID = 42,
    s => s.editors = Array.from({ length: 65 }, () => newEditor('home')),
  ]) {
    const copy = structuredClone(state)
    mutate(copy)
    assert.throws(() => parseEditorSession(JSON.stringify(copy)))
  }
  state.editors[0].kind = 'future-tool'
  state.editors[0].context = { futureValue: 'preserve me' }
  assert.deepEqual(parseEditorSession(JSON.stringify(state)), state)
})
