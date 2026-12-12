import { parseShellSnapshot } from './shell-state.js'

export const editorKinds = ['home', 'dashboard', 'list', 'all', 'today', 'completed', 'search', 'settings', 'board', 'calendar', 'gantt']
let sequence = 0
export function newEditor(kind, listID = '', mode = 'planned') {
  return { id: globalThis.crypto?.randomUUID?.() ?? `editor-${Date.now()}-${++sequence}`, groupId: 'main', kind, listID, mode, context: {} }
}
function safeContext(value, depth = 0) {
  if (depth > 32) return false
  if (value === null || typeof value === 'string' || typeof value === 'boolean') return true
  if (typeof value === 'number') return Number.isFinite(value)
  return typeof value === 'object' && Object.values(value).every(item => safeContext(item, depth + 1))
}
function validViewState(context) {
  const object = value => value && typeof value === 'object' && !Array.isArray(value)
  const strings = (value, keys) => keys.every(key => value[key] === undefined || typeof value[key] === 'string')
  const booleans = (value, keys) => keys.every(key => value[key] === undefined || typeof value[key] === 'boolean')
  const flags = value => object(value) && Object.values(value).every(flag => typeof flag === 'boolean')
  const date = value => {
    if (typeof value !== 'string' || !/^\d{4}-\d{2}-\d{2}$/.test(value)) return false
    const parsed = new Date(value + 'T00:00:00Z')
    return !Number.isNaN(parsed.getTime()) && parsed.toISOString().slice(0, 10) === value
  }
  if (!safeContext(context) || !strings(context, ['query', 'newListName']) || !booleans(context, ['addingList'])) return false
  for (const key of ['scrollTop', 'scrollLeft']) if (context[key] !== undefined && (typeof context[key] !== 'number' || Math.abs(context[key]) > 1e9)) return false
  if (context.detailID != null && typeof context.detailID !== 'string') return false
  const calendar = context.calendar
  if (calendar && (!object(calendar) || !strings(calendar, ['newTitle']) || (calendar.mode !== undefined && !['month', 'week', 'day', 'agenda'].includes(calendar.mode))
    || (calendar.cursor !== undefined && !date(calendar.cursor)) || (calendar.addingDay != null && !date(calendar.addingDay)))) return false
  const gantt = context.gantt
  if (gantt && (!object(gantt) || (gantt.scale !== undefined && !['week', 'month', 'quarter'].includes(gantt.scale)) || (gantt.collapsed !== undefined && !flags(gantt.collapsed)))) return false
  const home = context.home
  if (home && (!object(home) || !strings(home, ['capture']))) return false
  const board = context.board
  if (board && (!object(board) || !strings(board, ['newCol', 'newTask']) || !booleans(board, ['editing'])
    || (board.addingCol != null && typeof board.addingCol !== 'string')
    || (board.columnDrafts !== undefined && (!object(board.columnDrafts) || Object.values(board.columnDrafts).some(value => typeof value !== 'string'))))) return false
  if (context.taskLists !== undefined && (!object(context.taskLists) || Object.values(context.taskLists).some(value => !object(value) || !strings(value, ['newTitle']) || !booleans(value, ['adding']) || (value.expanded !== undefined && !flags(value.expanded))))) return false
  const inspector = context.inspector
  if (inspector && (!object(inspector) || typeof inspector.taskId !== 'string' || !inspector.taskId || ![0, 1, 2].includes(inspector.priority)
    || typeof inspector.dirty !== 'boolean' || !['title', 'description', 'dueDate', 'startDate', 'finishDate', 'newSub', 'stepsText'].every(key => typeof inspector[key] === 'string'))) return false
  const scope = value => value == null || (object(value) && strings(value, ['title']) && ['listID', 'parentID'].every(key => value[key] === undefined || (typeof value[key] === 'string' && value[key])))
  return scope(context.boardScope) && (context.boardStack === undefined || (Array.isArray(context.boardStack) && context.boardStack.every(scope)))
}
export function parseEditorSession(payload) {
  let state = JSON.parse(payload)
  if (state?.version === 1) {
    const old = parseShellSnapshot(payload)
    state = { version: 2, sidebar: old.sidebar, editors: [{ ...old.editor, context: {} }], activeId: old.editor.id, closed: [] }
  }
  if (state?.version !== 2 || typeof state.sidebar?.visible !== 'boolean' || !Number.isInteger(state.sidebar.width)
    || state.sidebar.width < 200 || state.sidebar.width > 360 || !Array.isArray(state.editors) || state.editors.length > 64
    || !Array.isArray(state.closed) || state.closed.length > 10) throw new Error('Unsupported editor session')
  const ids = new Set()
  for (const editor of [...state.editors, ...state.closed]) {
    if (typeof editor?.id !== 'string' || !editor.id || editor.id.length > 100 || ids.has(editor.id) || editor.groupId !== 'main'
      || typeof editor.kind !== 'string' || !/^[a-z][a-z0-9-]{0,39}$/.test(editor.kind)
      || typeof editor.listID !== 'string' || (editor.kind === 'list' && !editor.listID)
      || !['planned', 'activity'].includes(editor.mode) || !editor.context || Array.isArray(editor.context)
      || typeof editor.context !== 'object' || !validViewState(editor.context) || new TextEncoder().encode(JSON.stringify(editor.context)).length > 32768
      || (editor.lastUsed !== undefined && (!Number.isSafeInteger(editor.lastUsed) || editor.lastUsed < 0))) throw new Error('Invalid editor')
    ids.add(editor.id)
  }
  if (state.editors.length ? !state.editors.some(e => e.id === state.activeId) : state.activeId !== null) throw new Error('Invalid active editor')
  return state
}
export function hasEditorDraft(context, depth = 0) {
  if (!context || typeof context !== 'object') return false
  if (depth > 32) return true
  return Object.entries(context).some(([key, value]) =>
    (key === 'dirty' && value === true)
    || (/^(capture|newTitle|newTask|newCol|newListName|newSub|stepsText)$/.test(key) && typeof value === 'string' && value.trim())
    || (key === 'columnDrafts' && value && Object.keys(value).length > 0)
    || (value && typeof value === 'object' && hasEditorDraft(value, depth + 1)))
}
