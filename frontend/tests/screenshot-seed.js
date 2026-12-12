// Seeds the mock with fictional demo data and per-view session state for
// store screenshots. Runs before the app boots (module order + TLA).
// Activated by ?shot=<view>; harmless otherwise.
const params = new URLSearchParams(location.search)
const shot = params.get('shot')
if (shot) {
  const mock = await import('/tests/mock-api.js').then(() => globalThis.foundationMock)
  // Clear test fixtures.
  mock.tasks.length = 0
  mock.lists.length = 0
  mock.events.length = 0
  const day = new Date().toISOString().slice(0, 10)
  const plus = n => new Date(Date.now() + n * 86400000).toISOString().slice(0, 10)
  const now = Math.floor(Date.now() / 1000)
  const L = { personal: 'a0000001-0000-4000-a000-000000000001', house: 'a0000002-0000-4000-a000-000000000002', studio: 'a0000003-0000-4000-a000-000000000003' }
  const M = { todo: '00000000-0000-4000-a000-000000000001', wip: '00000000-0000-4000-a000-000000000002', done: '00000000-0000-4000-a000-000000000003' }
  mock.lists.push(
    { id: L.personal, name: 'Personal', description: 'Everyday life, errands and looking after myself', outstanding: 3 },
    { id: L.house, name: 'House move', description: 'Everything for the March move', outstanding: 6 },
    { id: L.studio, name: 'Thought Studio', description: 'Building the app', outstanding: 2 },
  )
  let seq = 0
  const T = (list, parent, title, opts = {}) => {
    const id = 'b000000' + (seq++) + '-0000-4000-a000-0000000000' + String(seq).padStart(2, '0')
    mock.tasks.push({ id, listId: list, parentId: parent || null, title, description: opts.desc || '', dueDate: opts.due, startDate: opts.due, finishDate: opts.due, priority: opts.pri ?? 1, milestoneId: opts.col || M.todo, childCount: 0, completedChildCount: 0, createdAt: now - 86400 * 3, ...(opts.extra || {}) })
    return id
  }
  const van = T(L.house, null, 'Book the removal van', { due: plus(2), pri: 2, desc: "Get three quotes. The one Sarah recommended was Baxter's — ask first." })
  T(L.house, van, 'Measure the sofa — will it fit the lift?', { due: plus(2) })
  T(L.house, van, 'Check parking permit for moving day', { due: plus(2) })
  const pack = T(L.house, null, 'Pack the kitchen', { due: plus(6), desc: 'Everything except daily essentials. Label boxes by room AND contents.', col: M.wip })
  T(L.house, pack, 'Buy more boxes')
  T(L.house, pack, 'Bubble wrap for glasses', { col: M.done })
  T(L.house, null, 'Redirect the post', { due: plus(4), col: M.done })
  T(L.house, null, 'Register with the new GP', { due: plus(12), pri: 0, desc: 'Need proof of address first — wait for the tenancy agreement.' })
  T(L.personal, null, 'Repeat prescription', { due: day, pri: 2, desc: "Dr Okafor's surgery — order online, collect after 2pm." })
  T(L.personal, null, 'Phone Mum', { due: plus(1), desc: "It's been two weeks. Sunday afternoon." })
  T(L.personal, null, 'Car MOT', { due: plus(9), desc: 'Expires end of month. Kwik-fit on Bristol Rd was fine last year.' })
  T(L.studio, null, 'Write release notes for 0.28', { due: plus(3), desc: 'Include the sync-foundations work and screenshots.' })
  T(L.studio, null, 'Weekly review', { due: plus(5), desc: 'Clear the inbox, review milestones, plan next week.' })
  // fix childCounts
  for (const t of mock.tasks) t.childCount = mock.tasks.filter(c => c.parentId === t.id).length

  mock.events.push(
    { id: 'e1', title: 'Surgery appointment', day, startMin: 570, endMin: 600, notes: 'Repeat prescription pickup' },
    { id: 'e2', title: 'Removal van arrives', day: plus(8), startMin: 480, endMin: 720, notes: "Baxter's — confirmed" },
    { id: 'e3', title: 'Weekly planning', day: plus(5), startMin: 960, endMin: 990, recurrence: 'weekly', notes: '' },
    { id: 'e4', title: 'Tenancy starts', day: plus(7), notes: 'Keys from the agent after midday' },
  )

  // Per-view session state. The mock reads these storage keys at boot.
  const sessKey = 'thoughtcompass-foundation-session'
  const expKey = sessKey + '-experiences'
  const houseEditor = (mode) => ({ id: 'e1', groupId: 'main', kind: 'list', listID: L.house, mode, context: {} })
  const sessions = {
    guided: { exp: 'guided', editors: null },
    board: { exp: 'studio', editors: [{ id: 'e1', groupId: 'main', kind: 'board', listID: L.house, mode: 'planned', context: {} }], active: 'e1' },
    tasks: { exp: 'studio', editors: [houseEditor('planned')], active: 'e1' },
    home: { exp: 'studio', editors: [{ id: 'e1', groupId: 'main', kind: 'home', listID: '', mode: 'planned', context: {} }], active: 'e1' },
    calendar: { exp: 'studio', editors: [{ id: 'e1', groupId: 'main', kind: 'calendar', listID: '', mode: 'planned', context: {} }], active: 'e1' },
    gantt: { exp: 'studio', editors: [{ id: 'e1', groupId: 'main', kind: 'gantt', listID: L.house, mode: 'planned', context: {} }], active: 'e1' },
  }
  const cfg = sessions[shot] || sessions.home
  sessionStorage.setItem(expKey, JSON.stringify({ active: cfg.exp, sessions: {} }))
  if (cfg.editors) {
    sessionStorage.setItem(sessKey, JSON.stringify({ payload: JSON.stringify({ version: 2, sidebar: { visible: true, width: 260 }, editors: cfg.editors, activeId: cfg.active, closed: [] }), revision: 1 }))
  }
}
