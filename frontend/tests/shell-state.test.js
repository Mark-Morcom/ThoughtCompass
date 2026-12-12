import test from 'node:test'
import assert from 'node:assert/strict'
import { activityFor, shellSnapshot, parseShellSnapshot } from '../src/lib/shell-state.js'

test('single editor shell snapshot round trips without task data', () => {
  const state = shellSnapshot('list', 'aaaaaaaa-aaaa-4aaa-aaaa-aaaaaaaaaaaa', 'planned', false, 300)
  assert.deepEqual(parseShellSnapshot(JSON.stringify(state)), state)
  assert.equal(state.editor.id, 'main-editor')
  assert.equal(state.editor.groupId, 'main')
  assert.equal('tasks' in state, false)
})

test('activity selection derives from active editor and timeline mode', () => {
  assert.equal(activityFor('gantt'), 'timeline')
  assert.equal(activityFor('gantt', 'activity'), 'activity')
  assert.equal(activityFor('board'), 'boards')
  for (const kind of ['list', 'all', 'search', 'completed', 'dashboard']) assert.equal(activityFor(kind), 'tasks')
  assert.equal(activityFor('today'), 'home')
  assert.equal(activityFor('settings'), 'settings')
})

test('malformed and unsupported snapshots are rejected, not guessed', () => {
  for (const payload of ['{', 'null', '{}', '{"version":99}']) assert.throws(() => parseShellSnapshot(payload))
  for (const change of [
    s => s.version = 2,
    s => s.editor.kind = 'unknown',
    s => s.editor.id = 'other',
    s => s.editor.groupId = 'other',
    s => s.editor.listID = 42,
    s => s.editor.mode = 'unknown',
    s => s.sidebar.width = 199,
    s => s.sidebar.width = 361,
    s => s.sidebar.width = 240.5,
    s => s.sidebar.visible = 'false',
  ]) {
    const state = shellSnapshot('home', null, 'planned', true, 240)
    change(state)
    assert.throws(() => parseShellSnapshot(JSON.stringify(state)))
  }
})

test('a list editor requires a resource identifier', () => {
  assert.throws(() => parseShellSnapshot(JSON.stringify(shellSnapshot('list', null, 'planned', true, 240))))
})
