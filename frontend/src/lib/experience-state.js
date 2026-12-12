// Per-experience presentation state — the payload body inside the
// {version:1, experience} envelope validated by SaveExperienceState.
// Presentation config only: tabs/editors live in workspace sessions.
export const EXPERIENCES = ['focus', 'guided', 'studio']

// Guided dashboard components and their defaults. The default layout is the
// handover-approved set; extra components start hidden.
export const GUIDED_COMPONENTS = [
  { id: 'assistant',  on: true  },
  { id: 'continue',   on: true  },
  { id: 'capture',    on: true  },
  { id: 'due',        on: true  },   // "Today": due today + overdue
  { id: 'upcoming',   on: true  },
  { id: 'projects',   on: true  },   // in-scope lists/projects with open counts
  { id: 'focus',      on: false },
  { id: 'inProgress', on: false },
  { id: 'recent',     on: false },
  { id: 'weekStrip',  on: false },
  { id: 'capacity',   on: false },
]

const isId = value => typeof value === 'string' && /^[a-z][a-z0-9]{0,39}$/.test(value)

function validLayout(layout) {
  if (!Array.isArray(layout) || layout.length > GUIDED_COMPONENTS.length) return false
  const ids = new Set(GUIDED_COMPONENTS.map(c => c.id))
  const seen = new Set()
  for (const item of layout) {
    if (!item || !ids.has(item.id) || seen.has(item.id) || typeof item.on !== 'boolean') return false
    seen.add(item.id)
  }
  return true
}

function defaultState(experience) {
  if (experience === 'guided') return { layout: GUIDED_COMPONENTS.map(c => ({ ...c })), capture: '' }
  if (experience === 'focus') return { shelf: ['tasks', 'notes', 'calendar', 'reminders', 'projects'], assistantCollapsed: false }
  return {} // studio — presentation config lands with its assistant panel
}

function validState(experience, state) {
  if (!state || typeof state !== 'object' || Array.isArray(state)) return false
  if (experience === 'guided') {
    if (state.layout !== undefined && !validLayout(state.layout)) return false
    if (state.capture !== undefined && typeof state.capture !== 'string') return false
    if (state.stack !== undefined && (!Array.isArray(state.stack) || state.stack.length > 8
      || !state.stack.every(f => f && typeof f === 'object' && isId(f.kind)))) return false
    // Per-frame component state, keyed by kind:listID:parentID. Bounded so a
    // corrupt or runaway payload can never bloat the session record.
    if (state.detail !== undefined && state.detail !== null
      && typeof state.detail !== 'string') return false
    // Unfinished detail-panel draft — same shape Studio keeps in workspace
    // sessions, bounded so the payload stays small.
    if (state.detailDraft !== undefined && state.detailDraft !== null) {
      const d = state.detailDraft
      if (!d || typeof d !== 'object' || Array.isArray(d) || typeof d.taskId !== 'string') return false
      if (JSON.stringify(d).length > 8192) return false
    }
    if (state.frames !== undefined) {
      if (!state.frames || typeof state.frames !== 'object' || Array.isArray(state.frames)) return false
      const keys = Object.keys(state.frames)
      if (keys.length > 16 || !keys.every(k => /^[a-z][a-z0-9]{0,39}(:[0-9a-f-]{0,36}){0,2}$/.test(k))) return false
      if (!Object.values(state.frames).every(v => v && typeof v === 'object' && !Array.isArray(v))) return false
      if (JSON.stringify(state.frames).length > 32768) return false
    }
  }
  if (experience === 'focus' && state.shelf !== undefined
    && (!Array.isArray(state.shelf) || state.shelf.length > 32 || !state.shelf.every(isId))) return false
  return true
}

// parseExperiencePayload → { experience, ...state } or throws (caller falls
// back to defaults / recovery history — same contract as parseEditorSession).
export function parseExperiencePayload(experience, payload) {
  if (!payload) return { ...defaultState(experience) }
  const parsed = JSON.parse(payload)
  if (parsed?.version !== 1 || parsed.experience !== experience) throw new Error('unsupported experience session')
  const { version, experience: _id, ...state } = parsed
  if (!validState(experience, state)) throw new Error('invalid experience state')
  return { ...defaultState(experience), ...state }
}

export function serializeExperience(experience, state) {
  return JSON.stringify({ version: 1, experience, ...state })
}
