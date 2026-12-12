import { trackService } from '../src/lib/service-lifecycle.js'

const day = new Date().toISOString().slice(0, 10)
const now = Math.floor(Date.now() / 1000)
const tasks = [
  { id: '11111111-1111-4111-a111-111111111111', listId: 'a1111111-1111-4111-a111-111111111111', parentId: null, title: 'Foundation project', description: '', dueDate: day, startDate: day, finishDate: day, priority: 1, milestoneId: '00000000-0000-4000-a000-000000000001', childCount: 1, completedChildCount: 0, childTitles: ['Foundation child'], createdAt: now - 86400 },
  { id: '22222222-2222-4222-a222-222222222222', listId: 'a1111111-1111-4111-a111-111111111111', parentId: '11111111-1111-4111-a111-111111111111', title: 'Foundation child', description: '', dueDate: day, priority: 1, milestoneId: '00000000-0000-4000-a000-000000000001', childCount: 0, completedChildCount: 0, createdAt: now - 86400 },
]
const lists = [{ id: 'a1111111-1111-4111-a111-111111111111', name: 'Foundation list', description: '', outstanding: 2 }]
const milestones = [{ id: '00000000-0000-4000-a000-000000000001', name: 'To Do', sortOrder: 0 }, { id: '00000000-0000-4000-a000-000000000002', name: 'In Progress', sortOrder: 1, isWip: true, isRecorded: true }, { id: '00000000-0000-4000-a000-000000000003', name: 'Done', sortOrder: 2, isDone: true }]
const focusSessions = []
let focusSessionSeq = 1
const events = []
let eventSeq = 1
function eventOccursOn(e, iso) {
  if (iso < e.day) return false
  if (e.until && iso > e.until) return false
  const wd = new Date(iso + 'T12:00:00').getDay()
  switch (e.recurrence || '') {
    case '': return e.startMin == null && e.endDay && e.endDay > e.day ? iso >= e.day && iso <= e.endDay : iso === e.day
    case 'daily': return true
    case 'weekdays': return wd !== 0 && wd !== 6
    case 'weekly': return wd === new Date(e.day + 'T12:00:00').getDay()
  }
  return false
}
function expandEvents(from, to) {
  const out = []
  for (let d = from; d <= to; d = new Date(new Date(d + 'T12:00:00').getTime() + 86400000).toISOString().slice(0, 10)) {
    for (const e of events) {
      if (!eventOccursOn(e, d)) continue
      let end = d
      if (e.endDay && e.endDay > d && e.startMin == null && !e.recurrence) end = e.endDay
      out.push({ event: { ...e }, day: d, endDay: end })
    }
    if (d === to) break
  }
  return out
}
const copy = value => structuredClone(value)
const calls = {}
const settings = { capacity: 'normal', language: 'en', last_view: 'home' }
// Optional ?sess=<id> namespaces the session storage so iframe-based checks
// can run isolated from the main window's own session writes (iframes share
// the parent's sessionStorage otherwise).
const sessNs = new URLSearchParams(location.search).get('sess')
const sessionKey = 'thoughtcompass-foundation-session' + (sessNs ? '-' + sessNs : '')
const environmentsKey = sessionKey + '-environments'
const experiencesKey = sessionKey + '-experiences'
if (!new URLSearchParams(location.search).has('restore-check')) {
  // Clear the base session and every ?sess=-namespaced variant so each suite
  // run starts from a clean slate (iframe checks reuse storage per namespace).
  for (const key of Object.keys(sessionStorage)) {
    if (key.startsWith('thoughtcompass-foundation-session')) sessionStorage.removeItem(key)
  }
}
const readRecord = () => JSON.parse(sessionStorage.getItem(sessionKey) || '{"payload":"","revision":0}')
const readEnvironments = () => JSON.parse(sessionStorage.getItem(environmentsKey) || '{"active":"everything","environments":[{"id":"everything","name":"Everything"}],"records":{},"history":{}}')
const writeEnvironments = state => sessionStorage.setItem(environmentsKey, JSON.stringify(state))
const environmentRecord = id => {
  const state = readEnvironments()
  if (!state.environments.some(env => env.id === id)) throw new Error('Unknown environment')
  return id === 'everything' ? readRecord() : state.records[id]
}
const flags = {}
const scopes = {}   // envID -> {mode,listIDs,rootIDs,defaultListID,defaultParentID,revision}
// Experience sessions mirror the backend's database persistence — they must
// survive iframe reloads so reload-restoration checks exercise reality.
const readExperiences = () => JSON.parse(sessionStorage.getItem(experiencesKey) || '{"active":"studio","sessions":{}}')
const writeExperiences = state => sessionStorage.setItem(experiencesKey, JSON.stringify(state))
const experienceSessions = new Proxy({}, {
  get(_, id) {
    return (readExperiences().sessions[id] ??= { payload: '', revision: 0 })
  },
  set(_, id, value) {
    const state = readExperiences()
    state.sessions[id] = value
    writeExperiences(state)
    return true
  },
})
function visibleTasks(env) {
  const sc = scopes[env]
  if (!sc || sc.mode === 'all') return tasks
  const inc = new Set()
  const kidsOf = id => tasks.filter(t => t.parentId === id)
  const add = id => { if (!inc.has(id)) { inc.add(id); kidsOf(id).forEach(c => add(c.id)) } }
  tasks.forEach(t => { if (sc.listIDs.includes(t.listId)) add(t.id) })
  sc.rootIDs.forEach(add)
  return tasks.filter(t => inc.has(t.id))
}
const visibleLists = env => { const sc = scopes[env]; if (!sc || sc.mode === 'all') return lists; const ids = new Set(visibleTasks(env).map(t => t.listId)); return lists.filter(l => sc.listIDs.includes(l.id) || ids.has(l.id)) }
const inScope = (env, id) => visibleTasks(env).some(t => t.id === id)
const api = {
  WorkspaceSession: () => environmentRecord('everything'),
  SaveWorkspaceSession: (payload, revision) => api.SaveEnvironmentSession('everything', payload, revision),
  Environments: () => readEnvironments().environments.map(env => ({ ...env, revision: environmentRecord(env.id).revision })),
  ActiveEnvironment: () => readEnvironments().active,
  EnvironmentSession: id => copy(environmentRecord(id)),
  CreateEnvironment: name => {
    const state = readEnvironments()
    name = name.trim()
    if (!name || state.environments.some(env => env.name.toLowerCase() === name.toLowerCase())) throw new Error('Invalid or duplicate environment name')
    const env = { id: 'env-' + crypto.randomUUID(), name, revision: 0 }
    state.environments.push(env)
    state.records[env.id] = { payload: '', revision: 0 }
    writeEnvironments(state)
    return copy(env)
  },
  CreateEnvironmentFromSession: (name, payload) => {
    JSON.parse(payload)
    const env = api.CreateEnvironment(name)
    const state = readEnvironments()
    state.records[env.id] = { payload, revision: 1 }
    writeEnvironments(state)
    return { ...env, revision: 1 }
  },
  RenameEnvironment: (id, previousName, name) => {
    const state = readEnvironments()
    const env = state.environments.find(env => env.id === id && env.name === previousName)
    if (!env || id === 'everything') throw new Error('Invalid environment rename')
    env.name = name.trim()
    writeEnvironments(state)
  },
  ActivateEnvironment: (id, revision) => {
    if (flags.failActivation) throw new Error('Simulated environment activation failure')
    if (environmentRecord(id).revision !== revision) throw new Error('Stale environment activation')
    const state = readEnvironments()
    state.active = id
    writeEnvironments(state)
  },
  DeleteEnvironment: (id, revision) => {
    const state = readEnvironments()
    if (id === 'everything' || state.active === id || environmentRecord(id).revision !== revision) throw new Error('Invalid environment deletion')
    state.environments = state.environments.filter(env => env.id !== id)
    delete state.records[id]
    delete state.history[id]
    writeEnvironments(state)
  },
  SaveEnvironmentSession: async (id, payload, revision) => {
    if (flags.holdNextSave) {
      flags.holdNextSave = false
      await new Promise(resolve => { flags.releaseSave = resolve })
    }
    if (flags.failNextSave) { flags.failNextSave = false; throw new Error('Test write failure') }
    const current = environmentRecord(id)
    if (current.revision !== revision) throw new Error('Stale test session')
    const state = readEnvironments()
    if (current.payload && current.payload !== payload) {
      try {
        JSON.parse(current.payload)
        state.history[id] = [{ ...current, updatedAt: now }, ...(state.history[id] || [])].slice(0, 5)
      } catch {}
    }
    const record = { payload, revision: revision + 1 }
    if (id === 'everything') sessionStorage.setItem(sessionKey, JSON.stringify(record))
    else state.records[id] = record
    writeEnvironments(state)
    return revision + 1
  },
  EnvironmentHistory: id => copy(readEnvironments().history[id] || []),
  RestoreEnvironmentSession: (id, historyRevision, revision) => {
    const snapshot = readEnvironments().history[id]?.find(snapshot => snapshot.revision === historyRevision)
    if (!snapshot) throw new Error('Missing previous layout')
    return api.SaveEnvironmentSession(id, snapshot.payload, revision)
  },
  Lists: (env) => copy(visibleLists(env)),
  Settings: () => copy(settings),
  SetSetting: (key, value) => { settings[key] = value },
  Version: () => 'test',
  Home: (env) => { const vis = visibleTasks(env); return copy({ lastOpened: vis[0], focusTasks: [vis[0]], dueToday: [vis[0]], overdue: [], upcoming: [], capacity: 'normal', inboxId: 'a1111111-1111-4111-a111-111111111111' }) },
  AllTasks: (env) => copy(visibleTasks(env)),
  TasksIn: (env, listID, parentID) => copy(visibleTasks(env).filter(t => t.listId === listID && (t.parentId || null) === (parentID || null))),
  Board: (env, listID, parentID) => copy(milestones.map(m => ({ ...m, tasks: visibleTasks(env).filter(t => t.milestoneId === m.id && (t.parentId || null) === (parentID || null)) }))),
  Milestones: () => copy(milestones),
  WIPCount: () => 0,
  CalendarEntries: (env, from) => copy(visibleTasks(env).filter(t => t.dueDate || t.startDate || t.finishDate)),
  Gantt: (env) => copy({ rows: visibleTasks(env).map((task, i) => ({ task, depth: i, hasChildren: i === 0, effectiveStart: day, effectiveFinish: day, childCount: task.childCount, completedChildCount: 0 })), edges: [] }),
  Activity: (env) => copy(visibleTasks(env).map((task, i) => ({ task, depth: i, hasChildren: i === 0, events: [{ kind: 'created', at: now - 86400 }], focusSessions: focusSessions.filter(fs => fs.taskId === task.id) }))),
  Detail: (env, id) => {
    const task = tasks.find(t => t.id === id)
    if (!task || !inScope(env, id)) throw new Error('Unknown task ID: ' + id)
    return copy({ task, listName: lists[0].name, breadcrumb: [], children: tasks.filter(t => t.parentId === id), completed: [], dependsOn: [] })
  },
  UpdateTask: (id, title, description, dueDate, priority) => {
    if (flags.failUpdate) throw new Error('Simulated save failure')
    return Object.assign(tasks.find(t => t.id === id), { title, description, dueDate, priority })
  },
  CreateTask: (env, listId, parentId, title) => {
    const sc = scopes[env]
    if (sc && sc.mode === 'selected') {
      const ok = parentId ? inScope(env, parentId) : sc.listIDs.includes(listId)
      if (!ok) throw new Error('choose an included list or project as the capture destination in environment settings')
    }
    const task = { ...tasks[0], id: crypto.randomUUID(), listId, parentId, title, description: '', childCount: 0, childTitles: [], dueDate: null }
    tasks.push(task)
    return copy(task)
  },
  CreateList: (env, name) => {
    const list = { id: crypto.randomUUID(), name, description: '', outstanding: 0 }
    lists.push(list)
    const sc = scopes[env]
    if (sc && sc.mode === 'selected') sc.listIDs.push(list.id)
    return copy(list)
  },
  QuickCapture: async (env, title) => {
    if (flags.failCapture) throw new Error('Simulated capture failure')
    if (flags.holdCapture) await new Promise(resolve => { flags.releaseCapture = () => { flags.holdCapture = false; resolve() } })
    const sc = scopes[env]
    if (sc && sc.mode === 'selected') {
      const dl = sc.defaultListID || tasks.find(t => t.id === sc.defaultParentID)?.listId
      if (!dl) throw new Error('choose an included list or project as the capture destination in environment settings')
      return api.CreateTask(env, dl, sc.defaultParentID || null, title)
    }
    return api.CreateTask(env, lists[0].id, null, title)
  },
  ActiveExperience: () => readExperiences().active,
  SetActiveExperience: id => {
    if (!['focus','guided','studio'].includes(id)) return
    const state = readExperiences()
    state.active = id
    writeExperiences(state)
  },
  ExperienceState: id => copy(experienceSessions[id] || { payload: '', revision: 0 }),
  SaveExperienceState: (id, payload, revision) => {
    const cur = experienceSessions[id] || { payload: '', revision: 0 }
    const h = JSON.parse(payload)
    if (h.version !== 1 || h.experience !== id) throw new Error('unsupported experience session')
    if (cur.revision !== revision) throw new Error('experience state changed elsewhere; reload before saving')
    experienceSessions[id] = { payload, revision: revision + 1 }
    return revision + 1
  },
  ExperienceHistory: () => [],
  RestoreExperienceState: () => 1,
  EnvironmentScope: id => copy(scopes[id] || { mode: 'all', listIDs: [], rootIDs: [], defaultListID: '', defaultParentID: '', revision: 0 }),
  SaveEnvironmentScope: (id, mode, listIDs, rootIDs, defaultListID, defaultParentID, revision) => {
    const cur = scopes[id] || { revision: 0 }
    if (id === 'everything') throw new Error('Everything always includes all lists and tasks')
    if (cur.revision !== revision) throw new Error('environment scope changed; refresh before saving or creating work')
    if (flags.failScopeSave) throw new Error('Simulated scope save failure')
    scopes[id] = { mode, listIDs: [...listIDs], rootIDs: [...rootIDs], defaultListID, defaultParentID, revision: revision + 1 }
    return copy(scopes[id])
  },
  RenameMilestone: (id, name) => { milestones.find(m => m.id === id).name = name },
  CreateMilestone: (name, recorded) => {
    const m = { id: crypto.randomUUID(), name, sortOrder: milestones.length, isRecorded: !!recorded }
    milestones.push(m)
    return copy(m)
  },
  SetMilestoneRecorded: (id, recorded) => { const m = milestones.find(m => m.id === id); if (m) m.isRecorded = !!recorded },
  CreateEvent: (env, title, day, endDay, startMin, endMin, hasTime, recurrence, until, notes) => {
    const e = { id: eventSeq++, environmentId: env, title, notes: notes || '', day,
      endDay: endDay || null, startMin: hasTime ? startMin : null, endMin: hasTime ? endMin : null,
      recurrence: recurrence || '', until: until || null, createdAt: now, updatedAt: now }
    events.push(e)
    return copy(e)
  },
  UpdateEvent: (env, e) => {
    const i = events.findIndex(x => x.id === e.id)
    if (i >= 0) events[i] = { ...events[i], ...e }
  },
  DeleteEvent: (env, id) => { const i = events.findIndex(x => x.id === id); if (i >= 0) events.splice(i, 1) },
  EventsIn: (env, from, to) => copy(expandEvents(from, to)),
  SetDates: (id, startDate, finishDate) => Object.assign(tasks.find(t => t.id === id), { startDate, finishDate }),
  TodayTasks: (env) => copy(visibleTasks(env)),
  OverdueTasks: () => [],
  Completed: (env) => copy(visibleTasks(env).filter(t => t.completedAt)),
  Search: (env, q) => copy(visibleTasks(env).filter(t => !q || t.title.toLowerCase().includes(q.toLowerCase())).map(task => ({ task, listName: lists[0].name, breadcrumb: [] }))),
  SetFocus: (id, isFocus) => { tasks.find(t => t.id === id).isFocus = isFocus },
  CompleteTask: id => {
    if (flags.failComplete) { flags.failComplete = false; throw new Error('Simulated complete failure') }
    const t = tasks.find(t => t.id === id)
    if (t) t.completedAt = Math.floor(Date.now() / 1000)
  },
  ReopenTask: id => { const t = tasks.find(t => t.id === id); if (t) delete t.completedAt },
  PostponeTask: (id, days) => {
    const t = tasks.find(t => t.id === id)
    if (t?.dueDate) { const d = new Date(t.dueDate); d.setDate(d.getDate() + days); t.dueDate = d.toISOString().slice(0, 10) }
  },
  SetCapacity: v => { settings.capacity = v },
  SetFocusTaskID: (id) => {
    const t = Math.floor(Date.now() / 1000)
    for (const fs of focusSessions) if (!fs.endedAt && fs.taskId !== id) fs.endedAt = t
    if (id && !focusSessions.some(fs => !fs.endedAt)) focusSessions.push({ id: focusSessionSeq++, taskId: id, startedAt: t, lastBeat: t, endedAt: 0 })
  },
  FocusHeartbeat: () => {
    const t = Math.floor(Date.now() / 1000)
    for (const fs of focusSessions) if (!fs.endedAt) fs.lastBeat = t
  },
  Assistant: (env) => {
    if (flags.failAssistant) throw new Error('Simulated assistant failure')
    const vis = visibleTasks(env)
    const due = vis.filter(t => t.dueDate)
    const items = []
    if (due.length) items.push({ kind: 'today', count: due.length, taskId: due[0].id })
    const todayISO = new Date().toISOString().slice(0, 10)
    const occs = expandEvents(todayISO, todayISO)
    if (occs.length) {
      let mins = 0
      for (const o of occs) {
        if (o.event.startMin == null) mins += 480
        else if (o.event.endMin > o.event.startMin) mins += o.event.endMin - o.event.startMin
      }
      items.push({ kind: 'events', count: occs.length, minutes: mins })
    }
    if (!items.length) items.push({ kind: 'calm' })
    return copy({ greeting: 'morning', items })
  },
}
const SCOPED_CALLS = new Set(['Lists','CreateList','RenameList','DeleteList','ReorderLists','TasksIn','AllTasks','Completed','Detail','Search','TodayTasks','OverdueTasks','Home','QuickCapture','Breakdown','CreateTask','Board','WIPCount','CalendarEntries','Gantt','Activity','CreateEvent','UpdateEvent','DeleteEvent','EventsIn','Dependencies','Assistant'])
export const TaskService = trackService(Object.fromEntries(Object.entries(api).map(([key, fn]) => [key, async (...args) => {
  calls[key] = (calls[key] || 0) + 1
  if (SCOPED_CALLS.has(key)) return fn(globalThis.__tcEnv || 'everything', ...args)
  return fn(...args)
}])))
export const BackupService = { DatabasePath: async () => 'test.db' }
export const NotificationService = {}
export function SetThemeMode() {}
globalThis.foundationMock = { calls, tasks, flags, lists, scopes, experienceSessions, api, focusSessions, milestones, events,
  saveScope: api.SaveEnvironmentScope,
  get record() { return environmentRecord(readEnvironments().active) },
  get environments() { return api.Environments() },
  get activeEnvironment() { return readEnvironments().active },
  environmentHistory: id => api.EnvironmentHistory(id),
  environmentRecord,
  corruptEnvironment(id) {
    const record = { ...environmentRecord(id), payload: '{invalid', revision: environmentRecord(id).revision + 1 }
    if (id === 'everything') sessionStorage.setItem(sessionKey, JSON.stringify(record))
    else { const state = readEnvironments(); state.records[id] = record; writeEnvironments(state) }
  },
}
