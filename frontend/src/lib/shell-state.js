const kinds = ['home', 'dashboard', 'list', 'all', 'today', 'completed', 'search', 'settings', 'board', 'calendar', 'gantt']

export function activityFor(kind, mode = 'planned') {
  if (kind === 'gantt') return mode === 'activity' ? 'activity' : 'timeline'
  if (kind === 'board') return 'boards'
  if (['list', 'all', 'dashboard', 'completed', 'search'].includes(kind)) return 'tasks'
  return kind === 'today' ? 'home' : kind
}

export function shellSnapshot(kind, listID, mode, visible, width) {
  return {
    version: 1,
    sidebar: { visible, width },
    editor: { id: 'main-editor', groupId: 'main', kind, listID: listID ?? '', mode },
  }
}

export function parseShellSnapshot(payload) {
  const state = JSON.parse(payload)
  const editor = state?.editor
  const sidebar = state?.sidebar
  if (state?.version !== 1 || editor?.id !== 'main-editor' || editor?.groupId !== 'main' || !kinds.includes(editor?.kind)
    || !['planned', 'activity'].includes(editor?.mode) || typeof editor?.listID !== 'string'
    || (editor.kind === 'list' && !editor.listID) || typeof sidebar?.visible !== 'boolean'
    || !Number.isInteger(sidebar.width) || sidebar.width < 200 || sidebar.width > 360) {
    throw new Error('Unsupported workspace session')
  }
  return state
}
