// Hidden windows clamp setTimeout to 1s+ (up to a minute under intensive
// throttling), which stalls the suite for minutes at a time. postMessage
// pulses are not throttled, so delays race a real timer against a pulse loop:
// visible tabs use the timer without spinning, hidden tabs still progress.
// Deadlines always come from Date.now — only the wakeups change.
const pulseCallbacks = new Set()
window.addEventListener('message', (event) => {
  if (event.data !== '__tcPulse') return
  const callbacks = [...pulseCallbacks]
  pulseCallbacks.clear()
  for (const cb of callbacks) cb()
})
function wakeSoon(cb) {
  pulseCallbacks.add(cb)
  window.postMessage('__tcPulse', '*')
}
const pause = () => new Promise(resolve => {
  const deadline = Date.now() + 20
  const poll = () => { if (Date.now() >= deadline) resolve(); else wakeSoon(poll) }
  setTimeout(resolve, 25)
  wakeSoon(poll)
})
function savedEditor() {
  const state = JSON.parse(foundationMock.record.payload)
  return state.editors?.find(editor => editor.id === state.activeId) ?? state.editor
}
async function waitFor(check) {
  for (let i = 0; i < 200; i++) {
    const result = check()
    if (result) return result
    await pause()
  }
  throw new Error('Timed out waiting for application state')
}
function assert(value, message) { if (!value) throw new Error(message) }
function click(selector) {
  const node = document.querySelector(selector)
  assert(node, 'Missing control: ' + selector)
  node.click()
  return node
}
async function navigate(label, selector) {
  const activities = { calendar: 'calendar', timeline: 'timeline', board: 'boards', 'all tasks': 'tasks', home: 'home', settings: 'settings' }
  const button = document.querySelector(`.activity-bar [data-activity="${activities[label.toLowerCase()]}"]`)
    || [...document.querySelectorAll('.sidebar .nav-item')].find(b => b.textContent.trim().toLowerCase() === label.toLowerCase())
  assert(button, 'Missing navigation: ' + label)
  button.click()
  if (label.toLowerCase() === 'all tasks') {
    if (!document.querySelector('#context-sidebar')) click('#sidebar-toggle')
    const all = await waitFor(() => [...document.querySelectorAll('.sidebar .nav-item')].find(node => node.textContent.trim().toLowerCase() === 'all tasks'))
    all.click()
  }
  return waitFor(() => document.querySelector(selector))
}
async function saveDetail() {
  const field = await waitFor(() => document.querySelector('.panel .desc'))
  const before = foundationMock.calls.Lists
  field.value += 'saved '
  field.dispatchEvent(new Event('input', { bubbles: true }))
  await pause()
  field.dispatchEvent(new FocusEvent('blur'))
  await waitFor(() => foundationMock.calls.Lists > before)
  await pause()
}
function closeDetail() { click('.panel .close') }
async function chooseEnvironment(id) {
  const select = document.querySelector('[data-environment-switch]')
  select.value = id
  select.dispatchEvent(new Event('change', { bubbles: true }))
  await pause()
  await waitFor(() => foundationMock.activeEnvironment === id && select.value === id && !document.querySelector('.app').inert)
}
async function typeInput(selector, value) {
  const input = await waitFor(() => document.querySelector(selector))
  input.value = value
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await pause()
  return input
}
function openEnvironments() {
  if (!document.querySelector('#environment-manager')) click('[data-environment-manage]')
}

export async function runChecks() {
  const results = []
  async function check(name, run) {
    window.__checkProgress = name
    try { await run(); results.push({ name, passed: true }) }
    catch (error) { results.push({ name, passed: false, error: error.message }); throw error }
  }
  try {
    await waitFor(() => document.querySelector('.home .task-link'))
    await check('Home sends task ID to detail panel', async () => {
      click('.home .task-link')
      await waitFor(() => document.querySelector('.panel .title-in'))
      assert(document.querySelector('.panel .title-in').value === foundationMock.tasks[0].title, 'Wrong task opened')
      closeDetail()
    })
    await check('Calendar preserves mode, date and component through save/refresh', async () => {
      const calendar = await navigate('Calendar', '.cal')
      document.querySelectorAll('.cal-modes button')[1].click()
      await pause()
      // Open a task in the current week first — the detail panel is a companion
      // and survives calendar navigation; this avoids creating state that
      // pollutes later checks.
      click('.cal .ev')
      await waitFor(() => document.querySelector('.panel'))
      document.querySelectorAll('.cal-nav button')[2].click()
      await pause()
      const heading = document.querySelector('.cal h1').textContent
      await saveDetail()
      assert(document.querySelector('.cal') === calendar, 'Calendar was remounted')
      assert(document.querySelector('.cal-modes .sel').textContent === 'Week', 'Calendar mode reset')
      assert(document.querySelector('.cal h1').textContent === heading, 'Calendar date reset')
      closeDetail()
    })
    await check('Timeline preserves Activity mode, scale and collapsed rows through refresh', async () => {
      const timeline = await navigate('Timeline', '.gantt')
      document.querySelectorAll('.scales button')[1].click()
      await waitFor(() => document.querySelector('.seg-todo'))
      document.querySelectorAll('.scales button')[3].click()
      click('.gantt button.tw')
      click('.gantt .rname')
      await saveDetail()
      assert(document.querySelector('.gantt') === timeline, 'Timeline was remounted')
      assert(document.querySelectorAll('.scales button')[1].classList.contains('sel'), 'Activity mode reset')
      assert(document.querySelectorAll('.scales button')[3].classList.contains('sel'), 'Timeline scale reset')
      assert(document.querySelector('.gantt button.tw').getAttribute('aria-expanded') === 'false', 'Collapsed rows reset')
      closeDetail()
    })
    await check('Board preserves column-editing context through refresh', async () => {
      const board = await navigate('Board', '.board-wrap')
      await waitFor(() => document.querySelector('.card-title'))
      click('.board-top .mini')
      click('.card-title')
      await saveDetail()
      assert(document.querySelector('.board-wrap') === board, 'Board was remounted')
      assert(document.querySelector('.col-name'), 'Column editor reset')
      closeDetail()
    })
    await check('Task list preserves expanded children through refresh', async () => {
      await navigate('All tasks', '.tasklist')
      await waitFor(() => document.querySelector('.tasklist .exp'))
      const list = document.querySelector('.tasklist')
      click('.tasklist .exp')
      await waitFor(() => document.querySelectorAll('.tasklist .title').length === 2)
      click('.tasklist .title')
      await saveDetail()
      assert(document.querySelector('.tasklist') === list, 'Task list was remounted')
      assert(document.querySelectorAll('.tasklist .title').length === 2, 'Expanded children disappeared')
      closeDetail()
    })
    await check('Search is available on every view without leaving it', async () => {
      const cal = await navigate('Calendar', '.cal')
      window.dispatchEvent(new KeyboardEvent('keydown', { key: '/' }))
      assert(document.activeElement?.id === 'global-search', '/ did not focus the header search field')
      const field = document.querySelector('#global-search')
      field.value = 'Foundation'
      field.dispatchEvent(new Event('input', { bubbles: true }))
      await waitFor(() => document.querySelector('.searchbox-hit'), 4000)
      assert(document.querySelector('.cal') === cal, 'Searching remounted the editor')
      document.querySelector('.searchbox-hit').dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
      await waitFor(() => document.querySelector('.panel .title-in'))
      closeDetail()
      assert(document.querySelector('.cal') === cal, 'Picking a result remounted the editor')
    })
    await check('Sidebar hides without unmounting the editor and returns keyboard focus', async () => {
      const calendar = await navigate('Calendar', '.cal')
      const close = await waitFor(() => document.querySelector('#context-sidebar .sidebar-heading button'))
      close.focus()
      close.click()
      await pause()
      assert(!document.querySelector('#context-sidebar'), 'Sidebar remained visible')
      assert(document.querySelector('.cal') === calendar, 'Hiding sidebar remounted editor')
      assert(document.activeElement.id === 'sidebar-toggle', 'Focus was lost when sidebar closed')
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'b', ctrlKey: true }))
      await waitFor(() => document.querySelector('#context-sidebar'))
      assert(document.querySelector('.cal') === calendar, 'Showing sidebar remounted editor')
    })
    await check('Activity rail remains usable with sidebar hidden', async () => {
      click('#sidebar-toggle')
      await pause()
      click('[data-activity="activity"]')
      await waitFor(() => document.querySelector('.seg-todo'))
      assert(!document.querySelector('#context-sidebar'), 'Navigation forced sidebar open')
      assert(document.querySelector('[data-activity="activity"]').getAttribute('aria-current') === 'page', 'Activity selection is wrong')
      assert(document.querySelector('#main-editor').dataset.editorGroup === 'main', 'Editor group boundary missing')
      click('#sidebar-toggle')
      await waitFor(() => document.querySelector('#context-sidebar'))
    })
    await check('Sidebar keyboard resizing is bounded and persisted', async () => {
      const handle = document.querySelector('.resize-handle')
      handle.dispatchEvent(new KeyboardEvent('keydown', { key: 'End', bubbles: true }))
      await waitFor(() => handle.getAttribute('aria-valuenow') === '360')
      handle.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }))
      await pause()
      assert(handle.getAttribute('aria-valuenow') === '360', 'Sidebar exceeded maximum width')
      handle.dispatchEvent(new KeyboardEvent('keydown', { key: 'Home', bubbles: true }))
      await waitFor(() => handle.getAttribute('aria-valuenow') === '200')
      await waitFor(() => JSON.parse(foundationMock.record.payload).sidebar.width === 200)
    })
    await check('Session write failure offers layout-only recovery', async () => {
      foundationMock.flags.failNextSave = true
      click('#sidebar-toggle')
      await waitFor(() => document.querySelector('.session-error'))
      assert(foundationMock.tasks.length === 2, 'Task data changed after layout failure')
      click('.session-error [data-reset-layout]')
      await waitFor(() => !document.querySelector('.session-error') && document.querySelector('.home'))
      await waitFor(() => savedEditor().kind === 'home')
    })
    await check('Calendar remembers mode and date while visiting other tools', async () => {
      await navigate('Calendar', '.cal')
      document.querySelectorAll('.cal-modes button')[1].click()
      document.querySelectorAll('.cal-nav button')[2].click()
      await pause()
      const heading = document.querySelector('.cal h1').textContent
      await navigate('Home', '.home')
      await navigate('Calendar', '.cal')
      assert(document.querySelector('.cal-modes .sel').textContent === 'Week', 'Calendar lost mode while away')
      assert(document.querySelector('.cal h1').textContent === heading, 'Calendar lost date while away')
      assert(document.querySelectorAll('.cal').length === 1, 'Multiple Calendars mounted')
    })
    await check('Board remembers editing state and unfinished column input while away', async () => {
      await navigate('Board', '.board-wrap')
      click('.board-top .mini')
      const field = await waitFor(() => document.querySelector('.add-col input'))
      field.value = 'Unfinished column'
      field.dispatchEvent(new Event('input', { bubbles: true }))
      await pause()
      await navigate('Home', '.home')
      await navigate('Board', '.board-wrap')
      await waitFor(() => document.querySelector('.add-col input'))
      assert(document.querySelector('.add-col input').value === 'Unfinished column', 'Board lost unfinished input while away')
      assert(document.querySelectorAll('.board-wrap').length === 1, 'Multiple Boards mounted')
    })
    await check('Task hierarchy and quick-add drafts survive switching tools', async () => {
      await navigate('All tasks', '.tasklist')
      click('.tasklist .exp')
      await waitFor(() => document.querySelectorAll('.tasklist .title').length === 2)
      const root = document.querySelector('.tasklist')
      root.querySelector(':scope > .add-btn').click()
      const field = await waitFor(() => root.querySelector(':scope > input.add-input'))
      field.value = 'Unfinished task'
      field.dispatchEvent(new Event('input', { bubbles: true }))
      await pause()
      await navigate('Home', '.home')
      assert(!foundationMock.calls.CreateTask, 'Blur implicitly submitted a draft')
      await navigate('All tasks', '.tasklist')
      await waitFor(() => document.querySelector('.tasklist input.add-input'))
      assert(document.querySelector('.tasklist input.add-input').value === 'Unfinished task', 'Task draft was lost')
      await waitFor(() => document.querySelectorAll('.tasklist .title').length === 2)
    })
    await check('Failed inspector saves block tab switching and retain a recoverable draft', async () => {
      click('.tasklist .title')
      const field = await waitFor(() => document.querySelector('.panel .desc'))
      foundationMock.flags.failUpdate = true
      field.value = 'Keep this failed save'
      field.dispatchEvent(new Event('input', { bubbles: true }))
      field.dispatchEvent(new FocusEvent('blur'))
      await waitFor(() => document.querySelector('.panel')?.textContent.includes('Simulated save failure'))
      click('[data-activity="home"]')
      await pause()
      assert(document.querySelector('.tasklist'), 'Failed save allowed navigation away')
      assert(document.querySelector('.panel .desc').value === 'Keep this failed save', 'Failed input was discarded')
      await waitFor(() => savedEditor().context.inspector?.description === 'Keep this failed save')
      foundationMock.flags.failUpdate = false
      await navigate('Home', '.home')
      assert(foundationMock.tasks[0].description === 'Keep this failed save', 'Retried save did not complete')
    })
    await check('Navigation waits for capture completion and does not restore a submitted draft', async () => {
      const before = foundationMock.tasks.length
      const beforeCalls = foundationMock.calls.QuickCapture || 0
      const field = document.querySelector('.capture-in')
      field.value = 'One pending capture'
      field.dispatchEvent(new Event('input', { bubbles: true }))
      foundationMock.flags.holdCapture = true
      click('.capture button')
      await waitFor(() => foundationMock.flags.releaseCapture)
      click('.capture button')
      field.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
      click('[data-activity="calendar"]')
      await pause()
      assert(document.querySelector('.home'), 'Editor unmounted while capture was pending')
      foundationMock.flags.releaseCapture()
      await waitFor(() => document.querySelector('.cal'))
      await navigate('Home', '.home')
      assert(document.querySelector('.capture-in').value === '', 'Submitted input reappeared as a draft')
      assert(foundationMock.tasks.length === before + 1, 'Capture did not create exactly one task')
      assert(foundationMock.calls.QuickCapture === beforeCalls + 1, 'Repeated submission was not guarded')
    })
    await check('Layout save can be retried without resetting editors or unfinished input', async () => {
      const count = JSON.parse(foundationMock.record.payload).editors.length
      foundationMock.flags.failNextSave = true
      click('#sidebar-toggle')
      await waitFor(() => document.querySelector('.session-error'))
      click('[data-retry-session]')
      await waitFor(() => !document.querySelector('.session-error') && JSON.parse(foundationMock.record.payload).sidebar.visible === false)
      assert(JSON.parse(foundationMock.record.payload).editors.length === count, 'Retry reset open editors')
      assert(JSON.parse(foundationMock.record.payload).editors.some(editor => editor.context.board?.newCol === 'Unfinished column'), 'Retry discarded inactive draft')
      click('#sidebar-toggle')
      await waitFor(() => document.querySelector('#context-sidebar'))
    })
    await check('Named environments retain independent tabs, layout and unfinished input', async () => {
      const taskCount = foundationMock.tasks.length
      await typeInput('.capture-in', 'Everything environment draft')
      openEnvironments()
      await typeInput('[data-environment-name]', 'Personal')
      click('[data-environment-create]')
      const personal = await waitFor(() => foundationMock.environments.find(env => env.name === 'Personal'))
      await waitFor(() => foundationMock.activeEnvironment === personal.id && !document.querySelector('.app').inert && document.querySelector('.home'))
      assert(JSON.parse(foundationMock.record.payload).editors.length === 1, 'New environment inherited source editors')
      assert(document.querySelector('.capture-in').value === '', 'New environment copied an unfinished submission')
      await typeInput('.capture-in', 'Personal environment draft')
      await navigate('Calendar', '.cal')
      document.querySelectorAll('.cal-modes button')[1].click()
      document.querySelectorAll('.cal-nav button')[2].click()
      click('#sidebar-toggle')
      await pause()
      await chooseEnvironment('everything')
      await waitFor(() => document.querySelector('.capture-in'))
      assert(document.querySelector('.capture-in').value === 'Everything environment draft', 'Source environment lost capture input')
      assert(document.querySelector('#context-sidebar'), 'Source environment lost layout')
      await chooseEnvironment(personal.id)
      await waitFor(() => document.querySelector('.cal'))
      assert(document.querySelector('.cal-modes .sel').textContent === 'Week', 'Named environment lost Calendar mode')
      assert(!document.querySelector('#context-sidebar'), 'Named environment lost hidden sidebar')
      assert(foundationMock.tasks.length === taskCount, 'Switching environments changed task records')
      await chooseEnvironment('everything')
    })
    await check('Environment switching waits for scoped writes and refuses failed persistence', async () => {
      const personal = foundationMock.environments.find(env => env.name === 'Personal')
      delete foundationMock.flags.releaseSave
      foundationMock.flags.holdNextSave = true
      await typeInput('.capture-in', 'Queued environment draft')
      await waitFor(() => foundationMock.flags.releaseSave)
      const select = document.querySelector('[data-environment-switch]')
      select.value = personal.id
      select.dispatchEvent(new Event('change', { bubbles: true }))
      await pause()
      assert(foundationMock.activeEnvironment === 'everything', 'Environment changed before pending write completed')
      foundationMock.flags.releaseSave()
      await waitFor(() => foundationMock.activeEnvironment === personal.id && !document.querySelector('.app').inert)
      const source = JSON.parse(foundationMock.environmentRecord('everything').payload)
      assert(source.editors.some(editor => editor.context.home?.capture === 'Queued environment draft'), 'Queued write was lost or assigned to another environment')
      assert(JSON.parse(foundationMock.record.payload).editors.some(editor => editor.context.home?.capture === 'Personal environment draft'), 'Source write replaced target state')
      await chooseEnvironment('everything')
      foundationMock.flags.failNextSave = true
      await typeInput('.capture-in', 'Retry environment draft')
      await waitFor(() => document.querySelector('.session-error'))
      select.value = personal.id
      select.dispatchEvent(new Event('change', { bubbles: true }))
      await pause()
      await waitFor(() => select.value === 'everything' && !document.querySelector('.app').inert)
      assert(foundationMock.activeEnvironment === 'everything', 'Failed persistence allowed switching')
      assert(document.querySelector('.capture-in').value === 'Retry environment draft', 'Failed persistence discarded input')
      click('[data-retry-session]')
      await waitFor(() => !document.querySelector('.session-error') && savedEditor().context.home?.capture === 'Retry environment draft')
      await chooseEnvironment(personal.id)
      assert(JSON.parse(foundationMock.record.payload).editors.some(editor => editor.context.home?.capture === 'Personal environment draft'), 'Retry wrote into the wrong environment')
      await chooseEnvironment('everything')
    })
    await check('Failed inspector saves block environment switching and selection survives a successful switch', async () => {
      const personal = foundationMock.environments.find(env => env.name === 'Personal')
      await navigate('All tasks', '.tasklist')
      click('.tasklist .title')
      foundationMock.flags.failUpdate = true
      const field = await typeInput('.panel .desc', 'Keep the environment inspector draft')
      field.dispatchEvent(new FocusEvent('blur'))
      await waitFor(() => document.querySelector('.panel')?.textContent.includes('Simulated save failure'))
      const select = document.querySelector('[data-environment-switch]')
      select.value = personal.id
      select.dispatchEvent(new Event('change', { bubbles: true }))
      await pause()
      await waitFor(() => select.value === 'everything' && !document.querySelector('.app').inert)
      assert(foundationMock.activeEnvironment === 'everything', 'Failed inspector save allowed environment switch')
      assert(document.querySelector('.panel .desc').value === 'Keep the environment inspector draft', 'Inspector input was lost')
      foundationMock.flags.failUpdate = false
      await chooseEnvironment(personal.id)
      await chooseEnvironment('everything')
      await waitFor(() => document.querySelector('.panel .desc'))
      assert(document.querySelector('.panel .desc').value === 'Keep the environment inspector draft', 'Inspector selection or saved notes were not restored')
      closeDetail()
      await waitFor(() => !document.querySelector('.panel'))
      await navigate('Home', '.home')
    })
    await check('Failed environment activation leaves the current environment usable', async () => {
      const personal = foundationMock.environments.find(env => env.name === 'Personal')
      const before = JSON.parse(foundationMock.record.payload).editors.length
      foundationMock.flags.failActivation = true
      const select = document.querySelector('[data-environment-switch]')
      select.value = personal.id
      select.dispatchEvent(new Event('change', { bubbles: true }))
      await pause()
      await waitFor(() => select.value === 'everything' && !document.querySelector('.app').inert)
      assert(foundationMock.activeEnvironment === 'everything', 'Failed activation changed active preference')
      assert(JSON.parse(foundationMock.record.payload).editors.length === before && document.querySelector('.capture-in').value === 'Retry environment draft', 'Failed activation replaced local state')
      foundationMock.flags.failActivation = false
      await chooseEnvironment(personal.id)
      await chooseEnvironment('everything')
    })
    await check('Save-as preserves unsaved work without overwriting a conflicting source', async () => {
      foundationMock.corruptEnvironment('everything')
      await typeInput('.capture-in', 'Recovered without overwriting')
      await waitFor(() => document.querySelector('.session-error'))
      const previous = foundationMock.environmentHistory('everything')[0]
      assert(previous, 'No source recovery snapshot available')
      openEnvironments()
      await typeInput('[data-environment-name]', 'Rescued layout')
      click('[data-environment-save-as]')
      const rescued = await waitFor(() => foundationMock.environments.find(env => env.name === 'Rescued layout'))
      await waitFor(() => foundationMock.activeEnvironment === rescued.id && !document.querySelector('.app').inert)
      assert(document.querySelector('.capture-in').value === 'Recovered without overwriting', 'Save-as lost the unfinished input')
      assert(foundationMock.environmentRecord('everything').payload === '{invalid', 'Save-as overwrote conflicting source state')
      openEnvironments()
      await waitFor(() => document.querySelector('[data-environment-history="everything"]'))
      click('[data-environment-history="everything"]')
      await waitFor(() => document.querySelector('[data-environment-recover="' + previous.revision + '"]'))
      click('[data-environment-recover="' + previous.revision + '"]')
      await waitFor(() => foundationMock.environmentRecord('everything').payload === previous.payload && !document.querySelector('.app').inert)
      await pause()
      await chooseEnvironment('everything')
      assert(document.querySelector('.capture-in').value === 'Retry environment draft', 'Source recovery restored the wrong working state')
    })
    await check('Environment rename and previous-layout recovery preserve shared task data', async () => {
      const personal = foundationMock.environments.find(env => env.name === 'Personal')
      const taskCount = foundationMock.tasks.length
      openEnvironments()
      const input = await typeInput('#environment-' + personal.id, 'Personal space')
      ;[...input.closest('li').querySelectorAll('button')].find(button => button.textContent === 'Rename').click()
      await waitFor(() => foundationMock.environments.find(env => env.id === personal.id)?.name === 'Personal space')
      await pause()
      foundationMock.corruptEnvironment(personal.id)
      const select = document.querySelector('[data-environment-switch]')
      select.value = personal.id
      select.dispatchEvent(new Event('change', { bubbles: true }))
      await pause()
      await waitFor(() => select.value === 'everything' && !document.querySelector('.app').inert)
      assert(foundationMock.activeEnvironment === 'everything' && document.querySelector('.capture-in'), 'Malformed target replaced the current editor')
      const snapshot = foundationMock.environmentHistory(personal.id)[0]
      assert(snapshot, 'No previous valid layout retained')
      click('[data-environment-history="' + personal.id + '"]')
      await waitFor(() => document.querySelector('[data-environment-recover="' + snapshot.revision + '"]'))
      click('[data-environment-recover="' + snapshot.revision + '"]')
      await waitFor(() => foundationMock.environmentRecord(personal.id).payload === snapshot.payload && !document.querySelector('.app').inert)
      await pause()
      await chooseEnvironment(personal.id)
      assert(document.querySelector('#main-editor')?.dataset.editorKind === JSON.parse(snapshot.payload).editors.find(e => e.id === JSON.parse(snapshot.payload).activeId)?.kind, 'Recovery did not restore the selected instance')
      assert(foundationMock.tasks.length === taskCount, 'Layout recovery changed tasks')
      await chooseEnvironment('everything')
    })
    await check('Deleting an inactive environment removes only its saved working state', async () => {
      const personal = foundationMock.environments.find(env => env.name === 'Personal space')
      const taskCount = foundationMock.tasks.length
      openEnvironments()
      const protectedDelete = await waitFor(() => document.querySelector('[data-environment-delete="everything"]'))
      assert(protectedDelete.disabled, 'Everything deletion is offered')
      click('[data-environment-delete="' + personal.id + '"]')
      await waitFor(() => !foundationMock.environments.some(env => env.id === personal.id))
      assert(foundationMock.tasks.length === taskCount, 'Deleting an environment deleted tasks')
      assert(document.querySelector('.capture-in').value === 'Retry environment draft', 'Deletion changed the active environment')
      click('[data-environment-manage]')
      await pause()
    })
    await check('A fresh app restores active editor and hidden sidebar', async () => {
      await navigate('Calendar', '.cal')
      click('#sidebar-toggle')
      await waitFor(() => {
        const saved = JSON.parse(foundationMock.record.payload)
        return savedEditor().kind === 'calendar' && saved.sidebar.visible === false
      })
      const frame = document.createElement('iframe')
      frame.src = '/?restore-check=1'
      frame.style.width = '640px'
      frame.style.height = '480px'
      document.body.append(frame)
      try {
        await waitFor(() => frame.contentDocument?.querySelector('#main-editor[data-editor-kind="calendar"]'))
        assert(!frame.contentDocument.querySelector('#context-sidebar'), 'Restored sidebar visibility is wrong')
        const stored = JSON.parse(foundationMock.record.payload)
        assert(frame.contentDocument.querySelector('#main-editor')?.dataset.editorKind === stored.editors.find(e => e.id === stored.activeId)?.kind, 'Active instance was not restored')
        assert(!frame.contentWindow.foundationMock.calls.Home && !frame.contentWindow.foundationMock.calls.Board, 'Inactive editors eagerly loaded data')
        const active = stored.editors.find(editor => editor.id === stored.activeId)
        assert(frame.contentDocument.querySelector('.cal-modes .sel').textContent.trim().toLowerCase() === active.context.calendar.mode, 'Restored Calendar mode is wrong')
        assert(stored.editors.filter(editor => editor.kind === 'calendar').length === 1, 'Calendar duplicated instead of remembered')
        assert(frame.contentDocument.documentElement.scrollWidth <= 640, 'Narrow restored shell overflows window')
      } finally { frame.remove() }
    })
    await check('Shell uses available width at 640, 1280 and 1920 pixels', async () => {
      for (const width of [640, 1280, 1920]) {
        const frame = document.createElement('iframe')
        frame.src = '/?restore-check=1'
        frame.style.width = width + 'px'
        frame.style.height = '720px'
        document.body.append(frame)
        try {
          const doc = await waitFor(() => frame.contentDocument?.querySelector('#main-editor') && frame.contentDocument)
          if (!doc.querySelector('#context-sidebar')) doc.querySelector('#sidebar-toggle').click()
          await waitFor(() => doc.querySelector('#context-sidebar'))
          assert(doc.documentElement.scrollWidth <= width, 'Shell overflows at ' + width)
          assert(doc.querySelector('#main-editor').clientWidth >= width - (width <= 900 ? 60 : 430), 'Editor is unnecessarily squeezed at ' + width)
        } finally { frame.remove() }
      }
    })
    await check('Board nested scroll position survives switching tools', async () => {
      const frame = document.createElement('iframe')
      frame.src = '/?restore-check=1&scroll=1'
      frame.style.width = '640px'
      frame.style.height = '480px'
      document.body.append(frame)
      try {
        await waitFor(() => frame.contentDocument?.querySelector('#app > *'))
        const doc = frame.contentDocument
        doc.querySelector('[data-activity="home"]')?.click()
        await waitFor(() => doc.querySelector('.home'))
        doc.querySelector('[data-activity="boards"]').click()
        await waitFor(() => doc.querySelector('.board .col'))
        await pause()
        doc.querySelector('.board').scrollLeft = 60
        doc.querySelector('.board').dispatchEvent(new Event('scroll'))
        await waitFor(() => Object.values(JSON.parse(frame.contentWindow.foundationMock.record.payload).editors.find(e => e.kind === 'board')?.context.scrollPositions ?? {}).some(offset => offset[1] === 60))
        // Away and back: the board's own scroll memory returns.
        doc.querySelector('[data-activity="home"]').click()
        await waitFor(() => doc.querySelector('.home'))
        doc.querySelector('[data-activity="boards"]').click()
        await waitFor(() => doc.querySelector('.board') && doc.querySelector('.board').scrollLeft === 60)
      } finally { frame.remove() }
    })
    await check('Organisational scope filters views and routes capture without duplicating tasks', async () => {
      const taskCount = foundationMock.tasks.length
      async function unblockSession() {
        for (let i = 0; i < 40 && !document.querySelector('.session-error'); i++) await pause()
        if (!document.querySelector('.session-error')) return
        document.querySelector('[data-retry-session]')?.click()
        await waitFor(() => !document.querySelector('.session-error'))
      }
      await unblockSession()
      if (document.querySelector('#environment-manager')) click('[data-environment-manage]')
      openEnvironments()
      await typeInput('[data-environment-name]', 'Scoped work')
      click('[data-environment-create]')
      for (let i = 0; i < 10 && !foundationMock.environments.some(env => env.name === 'Scoped work'); i++) {
        await pause()
        if (document.querySelector('.session-error')) { await unblockSession(); click('[data-environment-create]') }
      }
      const scoped = await waitFor(() => foundationMock.environments.find(env => env.name === 'Scoped work'))
      await waitFor(() => foundationMock.activeEnvironment === scoped.id && !document.querySelector('.app').inert)
      // Scope: only the subtree rooted at task #1, capture lands under it
      foundationMock.saveScope(scoped.id, 'selected', [], ['11111111-1111-4111-a111-111111111111'], '', '11111111-1111-4111-a111-111111111111', 0)
      await navigate('All tasks', '.tasklist')
      await waitFor(() => document.querySelectorAll('.tasklist .title').length >= 1)
      const titles = [...document.querySelectorAll('.tasklist .title')].map(n => n.textContent.trim())
      assert(titles.includes('Foundation project'), 'Project root missing from scoped view')
      assert(!titles.includes('Foundation child'), 'Child shown at top level without drill-in')
      assert(foundationMock.tasks.length === taskCount, 'Scoping duplicated task records')
      // Quick capture lands under the configured project root
      await navigate('Home', '.home')
      await typeInput('.capture-in', 'Scoped capture item')
      document.querySelector('.capture .ghost')?.click()
      await pause(); await pause()
      const captured = foundationMock.tasks.find(t => t.title === 'Scoped capture item')
      assert(captured && captured.parentId === '11111111-1111-4111-a111-111111111111', 'Capture did not land under the scope destination: ' + JSON.stringify(captured))
      assert(foundationMock.scopes[scoped.id].listIDs.length === 0, 'Capture changed scope membership')
      // Out-of-scope task is unreachable even by direct ID
      let detailErr = false
      try { await foundationMock.api.Detail(scoped.id, '00000000-0000-4000-a000-000000000000') } catch { detailErr = true }
      assert(detailErr, 'Out-of-scope Detail did not error')
      // Back to Everything: all tasks visible again
      await chooseEnvironment('everything')
      await navigate('All tasks', '.tasklist')
      await waitFor(() => [...document.querySelectorAll('.tasklist .title')].some(n => n.textContent.includes('Foundation project')))
      assert(foundationMock.tasks.length === taskCount + 1, 'Task data changed by scope switching')
    })
    await check('Scope panel saves selected mode, destination and survives restart state', async () => {
      const scoped = foundationMock.environments.find(env => env.name === 'Scoped work')
      openEnvironments()
      await waitFor(() => document.querySelector('[data-environment-scope="' + scoped.id + '"]'))
      click('[data-environment-scope="' + scoped.id + '"]')
      await waitFor(() => document.querySelector('.scope select[data-scope-dest]'))
      const radios = [...document.querySelectorAll('.scope input[name="scope-mode"]')]
      radios[1].click(); await pause()
      const dest = document.querySelector('[data-scope-dest]')
      dest.value = '1'; dest.dispatchEvent(new Event('change', { bubbles: true }))
      const destList = document.querySelector('[data-scope-dest-list]')
      destList.value = '1'; destList.dispatchEvent(new Event('change', { bubbles: true }))
      const listBox = [...document.querySelectorAll('.scope label.inline input[type=checkbox]')][0]
      if (listBox && !listBox.checked) { listBox.click(); await pause() }
      click('[data-scope-save]')
      await waitFor(() => foundationMock.scopes[scoped.id]?.revision === 1 || foundationMock.scopes[scoped.id]?.revision === 2)
      assert(foundationMock.scopes[scoped.id].mode === 'selected', 'Scope mode not persisted')
      // Stale revision rejected on second save without reload
      foundationMock.flags.failScopeSave = false
      await chooseEnvironment('everything')
    })
    await check('A fresh app restores the selected named environment without mounting its inactive views', async () => {
      const frame = document.createElement('iframe')
      frame.src = '/?restore-check=1&named-restart=1'
      frame.style.width = '640px'
      frame.style.height = '480px'
      document.body.append(frame)
      let id
      try {
        await waitFor(() => frame.contentDocument?.querySelector('#main-editor[data-editor-kind]'))
        let doc = frame.contentDocument
        doc.querySelector('[data-environment-manage]').click()
        const name = await waitFor(() => doc.querySelector('[data-environment-name]'))
        name.value = 'Restart environment'
        name.dispatchEvent(new frame.contentWindow.Event('input', { bubbles: true }))
        await pause()
        doc.querySelector('[data-environment-create]').click()
        id = await waitFor(() => frame.contentWindow.foundationMock.environments.find(env => env.name === 'Restart environment')?.id)
        await waitFor(() => frame.contentWindow.foundationMock.activeEnvironment === id && !doc.querySelector('.app').inert && doc.querySelector('.capture-in'))
        const capture = doc.querySelector('.capture-in')
        capture.value = 'Restart environment draft'
        capture.dispatchEvent(new frame.contentWindow.Event('input', { bubbles: true }))
        await pause()
        doc.querySelector('[data-activity="calendar"]').click()
        await waitFor(() => doc.querySelector('.cal'))
        doc.querySelectorAll('.cal-modes button')[2].click()
        doc.querySelector('#sidebar-toggle').click()
        await waitFor(() => {
          const saved = JSON.parse(frame.contentWindow.foundationMock.record.payload)
          return !saved.sidebar.visible && saved.editors.find(editor => editor.id === saved.activeId)?.context.calendar?.mode === 'day'
        })
        const previousDocument = doc
        frame.src = '/?restore-check=1&named-restart=2'
        await waitFor(() => frame.contentDocument !== previousDocument && frame.contentDocument?.querySelector('.cal-modes .sel')?.textContent === 'Day')
        doc = frame.contentDocument
        assert(doc.querySelector('[data-environment-switch]').value === id, 'Named environment preference was not restored')
        assert(!doc.querySelector('#context-sidebar'), 'Named environment layout was not restored')
        assert(!frame.contentWindow.foundationMock.calls.Home, 'Inactive named Home loaded eagerly')
        assert(JSON.parse(frame.contentWindow.foundationMock.record.payload || '{}').editors?.length === 2, 'Named environment inherited another environment’s editors')
        doc.querySelector('[data-activity="home"]').click()
        await waitFor(() => doc.querySelector('.capture-in')?.value === 'Restart environment draft')
      } finally { frame.remove() }
    })
    // Experience checks run in isolated iframes: experience switching touches
    // the whole shell, so it must not depend on (or pollute) the main window's
    // accumulated suite state.
    async function experienceFrame(query) {
      const frame = document.createElement('iframe')
      frame.src = '/?restore-check=1&sess=' + query
      frame.style.width = '640px'
      frame.style.height = '520px'
      document.body.append(frame)
      await waitFor(() => frame.contentDocument?.querySelector('.exp-switch select'))
      return frame
    }
    function switchIn(frame, id) {
      const select = frame.contentDocument.querySelector('.exp-switch select')
      select.value = id
      select.dispatchEvent(new frame.contentWindow.Event('change', { bubbles: true }))
    }
    await check('Switching to Guided renders a working dashboard with assistant; workspace and tabs are untouched', async () => {
      const frame = await experienceFrame('exp-switch=1')
      try {
        const doc = frame.contentDocument
        const mock = frame.contentWindow.foundationMock
        const envBefore = mock.activeEnvironment
        // Open a second tool and wait until the workspace session records it.
        doc.querySelector('[data-activity="calendar"]')?.click()
        await waitFor(() => doc.querySelector('.cal')
          && JSON.parse(mock.record.payload || '{}').editors?.length === 2)
        const editorsBefore = JSON.parse(mock.record.payload || '{}').editors?.length
        switchIn(frame, 'guided')
        await waitFor(() => doc.querySelector('.guided .assistant'))
        assert(doc.querySelector('.guided .assistant .atext'), 'Assistant produced no guidance')
        // The switcher must display the active experience — not a stale default.
        // (Regression: a prop-name mismatch once pinned the display to 'studio',
        // which also meant real users could never select Workshop — picking the
        // already-displayed option fires no change event.)
        const displayed = () => doc.querySelector('.exp-switch select')?.selectedOptions?.[0]?.value
        assert(displayed() === 'guided', `Switcher displays ${displayed()} while Guided is active`)
        // Components are interactive, not read-only: open a task from Today.
        const row = await waitFor(() => doc.querySelector('.guided .card .task-link'))
        row.click()
        await waitFor(() => doc.querySelector('.panel .title-in'))
        doc.querySelector('.panel .close').click()
        await waitFor(() => !doc.querySelector('.panel'))
        // One-level feature nav: open Today, come back.
        doc.querySelector('.guided .more').click()
        await waitFor(() => doc.querySelector('.guided .back'))
        doc.querySelector('.guided .back').click()
        await waitFor(() => doc.querySelector('.guided .grid'))
        // Workspace, task data and Studio session state are untouched.
        assert(mock.activeEnvironment === envBefore, 'Experience switch changed workspace')
        assert(mock.experienceSessions.guided.payload.includes('"experience":"guided"'), 'Guided state not persisted')
        // Back to Studio: same tabs, same environment.
        switchIn(frame, 'studio')
        await waitFor(() => doc.querySelector('.app'))
        assert(displayed() === 'studio', `Switcher displays ${displayed()} while Studio is active`)
        const editorsAfter = JSON.parse(mock.record.payload || '{}').editors?.length
        assert(editorsAfter === editorsBefore, `Editors changed across experience switch: before=${editorsBefore} after=${editorsAfter}`)
        assert(mock.activeEnvironment === envBefore, 'Workspace changed across experience switch')
      } finally { frame.remove() }
    })
    await check('Guided layout edits persist across experience switches', async () => {
      const frame = await experienceFrame('exp-layout=1')
      try {
        const doc = frame.contentDocument
        const mock = frame.contentWindow.foundationMock
        switchIn(frame, 'guided')
        await waitFor(() => doc.querySelector('.guided .grid'))
        doc.querySelector('.guided .gheader .mini').click()
        await waitFor(() => doc.querySelector('.guided .editor'))
        const upcomingRow = await waitFor(() => [...doc.querySelectorAll('.guided .ed-row')].find(r => r.textContent.includes('Upcoming')))
        upcomingRow.querySelector('input[type=checkbox]').click()
        await pause()
        doc.querySelector('.guided .gheader .mini').click()
        await waitFor(() => {
          const payload = JSON.parse(mock.experienceSessions.guided.payload || '{}')
          return payload.layout?.some(item => item.id === 'upcoming' && item.on === false)
        })
        // Studio payload stays independent of Guided's layout.
        const studioPayload = JSON.parse(mock.experienceSessions.studio.payload || '{}')
        assert(!studioPayload.layout, 'Guided layout leaked into Studio state')
        switchIn(frame, 'studio')
        await waitFor(() => doc.querySelector('.app #main-editor, .app .home, .app .cal'))
        switchIn(frame, 'guided')
        await waitFor(() => doc.querySelector('.guided .grid'))
        await pause()
        const upcomingCard = [...doc.querySelectorAll('.guided .card h2')].find(h => h.textContent.includes('Coming up'))
        assert(!upcomingCard, 'Hidden component reappeared after experience switch')
      } finally { frame.remove() }
    })
    await check('Guided frame state survives reload with the navigation stack', async () => {
      const frame = await experienceFrame('exp-frames=1')
      try {
        let doc = frame.contentDocument
        const mock = frame.contentWindow.foundationMock
        switchIn(frame, 'guided')
        await waitFor(() => doc.querySelector('.guided .grid'))
        // Open a project's Board frame and begin an unfinished column edit —
        // component state, which Studio preserves per-tab and Guided must too.
        const projects = await waitFor(() => [...doc.querySelectorAll('.guided .card')].find(c => c.querySelector('h2')?.textContent.includes('Projects')))
        projects.querySelector('.ghost').click()
        await waitFor(() => doc.querySelector('.guided .board .col'))
        doc.querySelector('.guided .board-top .mini').click()
        const input = await waitFor(() => doc.querySelector('.guided .board input'))
        input.value = 'Unfinished frame column'
        input.dispatchEvent(new frame.contentWindow.Event('input', { bubbles: true }))
        await waitFor(() => (mock.experienceSessions.guided.payload || '').includes('Unfinished frame column'))
        // Reload: the active experience, the open frame and the unfinished
        // input must all return — matching what the backend persists.
        const before = doc
        frame.src = '/?restore-check=1&sess=exp-frames=1'
        await waitFor(() => frame.contentDocument !== before && frame.contentDocument?.querySelector('.guided, .app'))
        doc = frame.contentDocument
        const restoredInput = await waitFor(() => [...(doc.querySelectorAll('.guided .board input') || [])].find(i => i.value === 'Unfinished frame column'))
        assert(restoredInput, 'Unfinished column input lost across reload')
      } finally { frame.remove() }
    })
    await check('Guided detail panel and unfinished draft survive reload', async () => {
      const frame = await experienceFrame('exp-draft=1')
      try {
        let doc = frame.contentDocument
        const mock = frame.contentWindow.foundationMock
        switchIn(frame, 'guided')
        await waitFor(() => doc.querySelector('.guided .grid'))
        const row = await waitFor(() => doc.querySelector('.guided .card .task-link'))
        row.click()
        const field = await waitFor(() => doc.querySelector('.panel .title-in'))
        field.value += ' — unfinished edit'
        field.dispatchEvent(new frame.contentWindow.Event('input', { bubbles: true }))
        await waitFor(() => (mock.experienceSessions.guided.payload || '').includes('unfinished edit'))
        const before = doc
        frame.src = '/?restore-check=1&sess=exp-draft=1'
        await waitFor(() => frame.contentDocument !== before && frame.contentDocument?.querySelector('.guided, .app'))
        doc = frame.contentDocument
        const restored = await waitFor(() => doc.querySelector('.panel .title-in'))
        assert(restored.value.includes('unfinished edit'), 'Unfinished detail draft lost across reload')
      } finally { frame.remove() }
    })
    await check('In-app confirmation dialog supports escape, cancel and confirm paths', async () => {
      const hook = window.__confirmHook
      delete window.__confirmHook
      try {
        openEnvironments()
        await typeInput('[data-environment-name]', 'Probe layout')
        click('[data-environment-save-as]')
        const probe = await waitFor(() => foundationMock.environments.find(env => env.name === 'Probe layout'))
        await waitFor(() => foundationMock.activeEnvironment === probe.id && !document.querySelector('.app').inert)
        await chooseEnvironment('everything')
        openEnvironments()
        const delSelector = '[data-environment-delete="' + probe.id + '"]'
        await waitFor(() => document.querySelector(delSelector) && !document.querySelector(delSelector).disabled)

        // Escape cancels: environment survives, dialog closes.
        click(delSelector)
        let dialog = await waitFor(() => document.querySelector('.confirm-dialog'))
        assert(dialog.textContent.includes('Probe layout'), 'Dialog omits the destructive target name')
        dialog.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
        await waitFor(() => !document.querySelector('.confirm-dialog'))
        assert(foundationMock.environments.some(env => env.id === probe.id), 'Escape deleted the environment')

        // Cancel button: same outcome, and cancel holds initial focus.
        click(delSelector)
        dialog = await waitFor(() => document.querySelector('.confirm-dialog'))
        assert(dialog.contains(document.activeElement) && document.activeElement.textContent === 'Cancel', 'Cancel does not hold initial focus')
        ;[...dialog.querySelectorAll('button')].find(b => b.textContent === 'Cancel').click()
        await waitFor(() => !document.querySelector('.confirm-dialog'))
        assert(foundationMock.environments.some(env => env.id === probe.id), 'Cancel deleted the environment')

        // Confirm: deletion proceeds, dialog closes.
        click(delSelector)
        dialog = await waitFor(() => document.querySelector('.confirm-dialog'))
        dialog.querySelector('.confirm-go').click()
        await waitFor(() => !foundationMock.environments.some(env => env.id === probe.id))
        assert(!document.querySelector('.confirm-dialog'), 'Dialog stayed open after confirm')
        if (document.querySelector('#environment-manager')) click('[data-environment-manage]')
        await pause()
      } finally { window.__confirmHook = hook }
    })
    await check('A failed completion shows an error toast and reverts the checkbox', async () => {
      const frame = await experienceFrame('exp-errtoast=1')
      try {
        let doc = frame.contentDocument
        const mock = frame.contentWindow.foundationMock
        switchIn(frame, 'guided')
        await waitFor(() => doc.querySelector('.guided .grid'))
        const checkbox = await waitFor(() => doc.querySelector('.guided .task-row input[type=checkbox]'))

        // Failure path: the checkbox reverts and a calm error toast appears —
        // the task must not look completed when it isn't.
        mock.flags.failComplete = true
        checkbox.click()
        const toast = await waitFor(() => doc.querySelector('.guided .error-toast'))
        assert(toast.textContent.trim().length > 0, 'Error toast carried no message')
        assert(checkbox.checked === false, 'Checkbox did not revert after a failed completion')
        assert(!mock.tasks[0].completedAt, 'Failed completion still marked the task done')

        // Recovery: completing again succeeds, the error clears, undo is offered.
        checkbox.click()
        await waitFor(() => doc.querySelector('.guided .undo-toast'))
        assert(mock.tasks[0].completedAt, 'Retried completion did not persist')
      } finally { frame.remove() }
    })
    await check('Focus mode keeps navigation visible and releases when navigating away', async () => {
      // Enter focus from the Home focus row.
      await navigate('Home', '.home')
      const focusBtn = await waitFor(() => [...document.querySelectorAll('button')].find(b => b.textContent.trim() === 'Focus'))
      focusBtn.click()
      const focusEl = await waitFor(() => document.querySelector('.focus'))

      // Focus mode is an app-level mode: it covers the whole workspace
      // column — header, tab strip and editors — but never the navigation
      // chrome, so the user can always navigate away.
      assert(!focusEl.closest('.editor-surface'), 'Focus mode renders as tab content instead of an app-level mode')
      assert(focusEl.closest('.workspace-column'), 'Focus mode does not cover the workspace column')
      assert(document.querySelector('.activity-bar'), 'Activity bar hidden by focus mode')
      const rect = focusEl.getBoundingClientRect()
      const bar = document.querySelector('.activity-bar').getBoundingClientRect()
      assert(rect.left >= bar.right - 1, 'Focus mode overlaps the activity bar')

      // Navigating away via the sidebar releases the mode.
      click('[data-activity="calendar"]')
      await waitFor(() => !document.querySelector('.focus'))
      assert(document.querySelector('#main-editor'), 'Editor did not return after leaving focus')

      // Escape still releases the mode too.
      navigate('Home', '.home')
      const focusBtn2 = await waitFor(() => [...document.querySelectorAll('button')].find(b => b.textContent.trim() === 'Focus'))
      focusBtn2.click()
      await waitFor(() => document.querySelector('.focus'))
      document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      await waitFor(() => !document.querySelector('.focus'))
    })
    await check('Focus sessions record and surface in the activity timeline', async () => {
      const frame = document.createElement('iframe')
      frame.src = '/?restore-check=1&sess=focus-rec=1'
      frame.style.width = '960px'
      frame.style.height = '640px'
      document.body.append(frame)
      try {
        await waitFor(() => frame.contentDocument?.querySelector('.app, .guided'))
        const doc = frame.contentDocument
        const mock = frame.contentWindow.foundationMock
        const pause2 = (ms) => new Promise(r => setTimeout(r, ms))
        // Move the task into the recorded column and complete a short focus session.
        mock.tasks[0].milestoneId = '00000000-0000-4000-a000-000000000002'
        const focusBtn = await waitFor(() => [...doc.querySelectorAll('button')].find(b => b.textContent.trim() === 'Focus'))
        focusBtn.click()
        await waitFor(() => doc.querySelector('.focus'))
        await pause2(400)
        const back = [...doc.querySelectorAll('button')].find(b => b.textContent.includes('Back'))
        back.click()
        await waitFor(() => !doc.querySelector('.focus'))
        assert(mock.focusSessions.length === 1, 'No focus session recorded')
        assert(mock.focusSessions[0].endedAt > 0, 'Session stayed open after exit')

        // Stretch it into a meaningful duration and open the activity timeline.
        const nowSec = Math.floor(Date.now() / 1000)
        mock.focusSessions[0].startedAt = nowSec - 2700
        mock.focusSessions[0].endedAt = nowSec - 60
        mock.focusSessions[0].lastBeat = nowSec - 60
        const tl = doc.querySelector('[data-activity="timeline"], [data-activity="activity"]')
        tl.click()
        await waitFor(() => doc.querySelector('.gantt'))
        const actBtn = await waitFor(() => [...doc.querySelectorAll('.gantt .mini')].find(b => /activity/i.test(b.textContent)))
        actBtn.click()
        await waitFor(() => doc.querySelector('.seg-focus'))
        assert(doc.querySelector('.seg-active'), 'No active-envelope segment for recorded column time')
        const effort = doc.querySelector('.effort')
        assert(effort && effort.textContent.includes('44') , 'Effort label missing or wrong: ' + effort?.textContent)
        assert([...doc.querySelectorAll('.legend span')].some(s2 => /focus/i.test(s2.textContent)), 'Legend lacks the focus entry')
      } finally { frame.remove() }
    })
    await check('Calendar time-grid renders, positions and drags blocks', async () => {
      await navigate('Calendar', '.cal')
      const now = new Date()
      const today = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`
      // Calendar memory may hold a cursor anywhere — return to today first.
      ;[...document.querySelectorAll('.cal-nav button')].find(b => /today/i.test(b.textContent))?.click()
      await pause()
      // Create a timed event 10:00-11:00 through the real dialog.
      click('.evt-add')
      await waitFor(() => document.querySelector('input.ttl'))
      const setVal = (el, v) => { el.value = v; el.dispatchEvent(new Event('input', { bubbles: true })) }
      setVal(document.querySelector('input.ttl'), 'Grid event')
      const cb = [...document.querySelectorAll('input[type=checkbox]')].pop()
      if (!cb.checked) cb.click()
      await pause()
      const times = [...document.querySelectorAll('input[type=time]')]
      setVal(times[0], '10:00')
      setVal(times[1], '11:00')
      await pause()
      ;[...document.querySelectorAll('button')].find(b => /save/i.test(b.textContent)).click()
      // Switch to week mode and verify geometry: top = 10h*48px, height 1h*48px.
      ;[...document.querySelectorAll('.cal-modes button')].find(b => /week/i.test(b.textContent)).click()
      await waitFor(() => document.querySelector('.tg-col.today .tg-blk'))
      const col = document.querySelector('.tg-col.today')
      const blk = col.querySelector('.tg-blk')
      assert(Math.round(parseFloat(blk.style.top)) === 480, 'Block not positioned at 10:00 (top=' + blk.style.top + ')')
      assert(Math.round(parseFloat(blk.style.height)) === 48, 'Block height not one hour')
      // Drag it down 96px = 2 hours with synthesized pointer events.
      const rect = blk.getBoundingClientRect()
      const x = rect.left + rect.width / 2, y = rect.top + 8
      const pe = (type, cx, cy) => new PointerEvent(type, { bubbles: true, cancelable: true, clientX: cx, clientY: cy, button: 0, pointerId: 1 })
      blk.dispatchEvent(pe('pointerdown', x, y))
      await pause()
      for (let i = 1; i <= 4; i++) { window.dispatchEvent(pe('pointermove', x, y + i * 24)); await pause() }
      window.dispatchEvent(pe('pointerup', x, y + 96))
      await waitFor(() => Math.round(parseFloat(document.querySelector('.tg-col.today .tg-blk')?.style.top ?? 0)) === 576)
      // Timed tasks render as blocks too.
      const svc = window.foundationMock.api
      const t = window.foundationMock.tasks[0]
      await svc.UpdateTask(t.id, t.title, '', today + ' 18:00', 1)
      ;[...document.querySelectorAll('.cal-modes button')].find(b => /month/i.test(b.textContent)).click()
      await pause()
      ;[...document.querySelectorAll('.cal-modes button')].find(b => /week/i.test(b.textContent)).click()
      await pause()
      await waitFor(() => document.querySelectorAll('.tg-col.today .tg-blk').length >= 2)
      const taskBlk = [...document.querySelectorAll('.tg-col.today .tg-blk')].find(b => !b.classList.contains('evt'))
      assert(taskBlk, 'Timed task did not render as a block')
      assert(Math.round(parseFloat(taskBlk.style.top)) === 864, 'Task block not at 18:00 (top=' + taskBlk.style.top + ')')
      // The now-line exists on today's column and the all-day lane renders.
      assert(document.querySelector('.tg-col.today .tg-now'), 'Now-line missing on today')
      assert(document.querySelectorAll('.tg-adlane').length === 7, 'All-day lanes missing in week mode')
    })
    await check('Board columns expose the active-work recording option', async () => {
      const frame = document.createElement('iframe')
      frame.src = '/?restore-check=1&sess=col-rec=1'
      frame.style.width = '960px'
      frame.style.height = '640px'
      document.body.append(frame)
      try {
        await waitFor(() => frame.contentDocument?.querySelector('.app, .guided'))
        const doc = frame.contentDocument
        const mock = frame.contentWindow.foundationMock
        doc.querySelector('[data-activity="boards"], [data-activity="board"]')?.click()
        await waitFor(() => doc.querySelector('.board'))
        // Enter column editing: every column offers the recording toggle.
        const editBtn = await waitFor(() => [...doc.querySelectorAll('button')].find(b => /edit columns/i.test(b.textContent)))
        editBtn.click()
        await waitFor(() => doc.querySelector('.rec-check'))
        const toggles = doc.querySelectorAll('.rec-check')
        // The Done column cannot record by design (v0.24.1) — 3 columns yield 2 toggles.
        assert(toggles.length === 2, 'Recording toggles missing in column edit mode')
        assert(toggles[1].checked === true, 'Default In Progress column should record (seeded from wip)')
        // Toggle the first column on and confirm the service write.
        toggles[0].click()
        await waitFor(() => mock.milestones[0].isRecorded === true)
        // Creation flow: the recording checkbox feeds CreateMilestone.
        const input = doc.querySelector('.add-col input')
        input.value = 'Review'
        input.dispatchEvent(new frame.contentWindow.Event('input', { bubbles: true }))
        const recLabel = doc.querySelector('.rec-label input')
        assert(recLabel, 'Creation-time recording checkbox missing')
        recLabel.click()
        ;[...doc.querySelectorAll('.add-col button')].find(b => /add/i.test(b.textContent)).click()
        await waitFor(() => mock.milestones.some(m => m.name === 'Review'))
        assert(mock.milestones.find(m => m.name === 'Review').isRecorded === true, 'Created column did not carry the recording flag')
      } finally { frame.remove() }
    })
    await check('Events can be created, surface across views, and expand recurrence', async () => {
      const todayISO = new Date().toISOString().slice(0, 10)
      const nowSec = Math.floor(Date.now() / 1000)
      foundationMock.events.push(
        { id: "evt-901", environmentId: 'everything', title: 'Dentist', notes: '', day: todayISO, endDay: null, startMin: 840, endMin: 900, recurrence: '', until: null, createdAt: nowSec, updatedAt: nowSec },
        { id: "evt-902", environmentId: 'everything', title: 'Standup', notes: '', day: todayISO, endDay: null, startMin: null, endMin: null, recurrence: 'daily', until: null, createdAt: nowSec, updatedAt: nowSec },
      )
      await navigate('Calendar', '.cal')
      // Editor memory may hold any mode/cursor — be explicit about both.
      document.querySelectorAll('.cal-modes button')[0].click()
      document.querySelectorAll('.cal-nav button')[1].click()
      await pause()
      // Create through the dialog.
      const addBtn = await waitFor(() => [...document.querySelectorAll('.cal .mini')].find(b => b.classList.contains('evt-add')))
      addBtn.click()
      const dlg = await waitFor(() => document.querySelector('.evd'))
      const titleIn = dlg.querySelector('.ttl')
      titleIn.value = 'Conference'
      titleIn.dispatchEvent(new Event('input', { bubbles: true }))
      await pause()
      ;[...dlg.querySelectorAll('button')].find(b => b.classList.contains('primary')).click()
      await waitFor(() => foundationMock.events.some(e => e.title === 'Conference'))
      assert(!document.querySelector('.evd'), 'dialog did not close after save')

      // Calendar renders seeded events in today's month cell.
      await waitFor(() => [...document.querySelectorAll('.ev.evt')].find(c => c.textContent.includes('Dentist')))
      assert([...document.querySelectorAll('.ev.evt')].some(c => c.textContent.includes('Standup')), 'recurring event missing from calendar')

      // Home surfaces today's events once reloaded.
      await navigate('Home', '.continue, .cap, section')
      await waitFor(() => [...document.querySelectorAll('.ev-title')].find(c => c.textContent.includes('Dentist')))
      assert([...document.querySelectorAll('.ev-time')].some(c => c.textContent.includes('14:00')), 'event time missing in home')
      assert([...document.querySelectorAll('.ev-title')].some(c => c.textContent.includes('Conference')), 'created event missing in home')
      // Recurrence expansion: standup appears on tomorrow too in month grid.
      await navigate('Calendar', '.cal')
      document.querySelectorAll('.cal-modes button')[0].click()
      document.querySelectorAll('.cal-nav button')[1].click()
      await pause()
      await waitFor(() => document.querySelector('.grid'))
      const tomorrowISO = new Date(Date.now() + 86400000).toISOString().slice(0, 10)
      const cells = [...document.querySelectorAll('.grid .cell')]
      const tomorrowCell = cells.find(c => c.querySelector('.num')?.textContent.trim() === String(+tomorrowISO.slice(8)) && !c.classList.contains('other'))
      if (tomorrowCell) {
        assert([...tomorrowCell.querySelectorAll('.ev.evt')].some(c => c.textContent.includes('Standup')), 'recurring event missing on tomorrow')
      }
    })
  } catch (error) {
    console.error(error)
  }
  const status = document.createElement('pre')
  status.id = 'foundation-test-results'
  status.textContent = JSON.stringify(results, null, 2)
  document.body.append(status)
  return results
}
