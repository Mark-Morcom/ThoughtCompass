<script>
  // Guided — a structured working environment: one scrolled dashboard of live,
  // interactive components over a light single-level feature stack. Not a
  // renamed Home: no tabs, no activity bar, its own chrome, its own layout
  // persisted in the `guided` experience payload.
  import { onMount, untrack } from 'svelte'
  import { TaskService } from '../lib/api.js'
  import { t as tr, setLocale, locales } from '../i18n/index.svelte.js'
  import { GUIDED_COMPONENTS } from '../lib/experience-state.js'
  import AssistantHost from '../lib/AssistantHost.svelte'
  import ExperienceSwitcher from '../lib/ExperienceSwitcher.svelte'
  import SearchBox from '../lib/SearchBox.svelte'
  import DetailPanel from '../lib/DetailPanel.svelte'
  import Board from '../lib/Board.svelte'
  import Calendar from '../lib/Calendar.svelte'
  import Gantt from '../lib/Gantt.svelte'
  import TaskList from '../lib/TaskList.svelte'
  import FocusMode from '../lib/FocusMode.svelte'

  let {
    experience = 'guided',
    savedExperience = {},
    onExperienceState = () => {},
    onSwitchExperience = () => {},
    experienceBusy = false,
  } = $props()

  let home = $state(null)
  let lists = $state([])
  let appSettings = $state({})
  let refreshKey = $state(0)
  let ready = $state(false)

  // Presentation state persisted via the experience payload. `savedExperience`
  // is a one-time initialiser: local state owns the live values from here on.
  const restored = untrack(() => savedExperience)
  let layout = $state(restored.layout?.length ? restored.layout : GUIDED_COMPONENTS.map(c => ({ ...c })))
  let capture = $state(restored.capture ?? '')
  let stack = $state(restored.stack ?? [])
  let frameStates = $state(restored.frames ?? {})
  let detailDraft = $state(restored.detailDraft ?? null)
  let assistantCollapsed = $state(restored.assistantCollapsed ?? false)
  let editing = $state(false)

  const frame = $derived(stack[stack.length - 1] ?? null)
  const frameKey = $derived(frame ? frame.kind + ':' + (frame.listID ?? '') + ':' + (frame.parentID ?? '') : '')
  function saveFrameState(s) {
    if (!frameKey) return
    frameStates = { ...frameStates, [frameKey]: s }
  }

  function persist(patch) { onExperienceState(patch) }
  function persistLayout() { persist({ layout }) }
  $effect(() => {
    // Frame state is only meaningful while its frame is on the stack — prune
    // the rest so the payload stays small. Frames are light navigation;
    // revisiting a popped frame starts fresh by design.
    const keys = new Set(stack.map(f => f.kind + ':' + (f.listID ?? '') + ':' + (f.parentID ?? '')))
    const pruned = Object.fromEntries(Object.entries(frameStates).filter(([k]) => keys.has(k)))
    persist({ capture, stack, assistantCollapsed, frames: pruned, detail: detailID, detailDraft })
  })

  function move(i, dir) {
    const j = i + dir
    if (j < 0 || j >= layout.length) return
    const l = [...layout]
    ;[l[i], l[j]] = [l[j], l[i]]
    layout = l
    persistLayout()
  }
  function toggle(i) {
    layout = layout.map((c, k) => k === i ? { ...c, on: !c.on } : c)
    persistLayout()
  }

  const visible = $derived(layout.filter(c => c.on).map(c => c.id))

  // Single-level light navigation — opening a feature pushes one frame.
  function openFeature(kind, extra = {}) {
    stack = [...stack, { kind, ...extra }].slice(-8)
  }
  function back() { stack = stack.slice(0, -1) }

  let allTasks = $state([])
  let loadError = $state('')
  // Never throws — a backend hiccup must degrade to a retryable banner, not
  // a permanently busy shell. Studio makes the same guarantee via
  // initialiseShell().catch().
  async function refresh() {
    refreshKey++
    try {
      home = await TaskService.Home()
      lists = await TaskService.Lists()
      if (frame?.kind === 'all') allTasks = await TaskService.AllTasks()
      loadError = ''
    } catch { loadError = tr('guided.loadError') }
  }

  let detailID = $state(restored.detail ?? null)
  let inspector = $state(null)
  async function openDetail(id) {
    if (inspector && !await inspector.prepareToLeave()) return
    if (typeof id === 'string' && id) detailID = id
  }
  async function closeDetail() {
    if (inspector && !await inspector.prepareToLeave()) return false
    detailID = null
    return true
  }
  // Detail panel can jump to a task or 'list:<id>'.
  async function panelNavigate(target) {
    if (typeof target === 'string' && target.startsWith('list:')) {
      const l = lists.find(x => x.id === +target.slice(5))
      if (l) openFeature('list', { listID: l.id, title: l.name })
      return
    }
    await openDetail(target)
  }

  let focusMode = $state(false)
  async function enterFocus(taskId) {
    if (taskId) await TaskService.SetFocusTaskID(taskId)
    focusMode = true
  }

  // Undo — same pattern as Studio.
  let undo = $state(null)
  let undoTimer = null
  let errMsg = $state('')
  let errTimer = null
  function notifyError(msg) {
    clearTimeout(errTimer)
    errMsg = msg
    errTimer = setTimeout(() => errMsg = '', 6000)
  }
  function offerUndo(label, fn) {
    clearTimeout(undoTimer)
    undo = { label, fn }
    undoTimer = setTimeout(() => undo = null, 9000)
  }
  async function doUndo() {
    clearTimeout(undoTimer)
    const fn = undo?.fn
    undo = null
    if (fn) { await fn(); await refresh() }
  }

  async function complete(t, e) {
    try { await TaskService.CompleteTask(t.id) } catch { if (e?.target) e.target.checked = false; notifyError(tr('shell.actionError')); return }
    offerUndo(`Completed “${t.title}”`, () => TaskService.ReopenTask(t.id))
    await refresh()
  }
  async function postpone(t) { try { await TaskService.PostponeTask(t.id, 1) } catch { notifyError(tr('shell.actionError')); return } await refresh() }
  async function unfocus(t) { try { await TaskService.SetFocus(t.id, false) } catch { notifyError(tr('shell.actionError')); return } await refresh() }
  async function setCapacity(v) { try { await TaskService.SetCapacity(v) } catch { notifyError(tr('shell.actionError')); return } await refresh() }

  let captured = $state(false)
  let capturing = $state(false)
  let captureError = $state('')
  let captureTimer
  async function quickCapture() {
    const title = capture.trim()
    if (!title || capturing) return
    capturing = true
    captureError = ''
    try {
      await TaskService.QuickCapture(title)
      capture = ''; captured = true
      clearTimeout(captureTimer)
      captureTimer = setTimeout(() => captured = false, 3000)
      await refresh()
    } catch (e) { captureError = String(e?.message ?? e) }
    finally { capturing = false }
  }

  // Settings-side applications (text size, density, wallpaper, locale) —
  // same helpers as Studio so the user's comfort prefs hold in Guided.
  function applyTextSize(v) { v === 'default' ? document.documentElement.removeAttribute('data-textsize') : document.documentElement.setAttribute('data-textsize', v) }
  function applyDensity(v) { v === 'default' ? document.documentElement.removeAttribute('data-density') : document.documentElement.setAttribute('data-density', v) }
  function applyWall(v) { (v === 'none' || v === 'default') ? document.documentElement.removeAttribute('data-wall') : document.documentElement.setAttribute('data-wall', v) }
  function applyLocale(v) { setLocale(v === 'default' ? (navigator.language || 'en').slice(0, 2) : v) }

  onMount(async () => {
    globalThis.__tcEnv = await TaskService.ActiveEnvironment()
    appSettings = await TaskService.Settings()
    applyTextSize(appSettings.text_size || 'default')
    applyDensity(appSettings.density || 'default')
    applyWall(appSettings.wall || 'none')
    applyLocale(appSettings.language || 'default')
    await refresh()
    ready = true
    // Undo/capture timers must not fire into an unmounted shell after an
    // experience switch — the service calls are idempotent but pointless.
    return () => { clearTimeout(undoTimer); clearTimeout(errTimer); clearTimeout(captureTimer) }
  })

  // Escape backs out of whatever is open, innermost first.
  function onKey(e) {
    if (e.key !== 'Escape') return
    if (focusMode) { focusMode = false; refresh(); return }
    if (detailID) { closeDetail(); return }
    if (editing) { editing = false; return }
    if (frame) back()
  }

  const capacity = $derived(appSettings.capacity || 'normal')
  const dueToday = $derived(home?.dueToday ?? [])
  const overdue = $derived(home?.overdue ?? [])
  const upcoming = $derived(home?.upcoming ?? [])
  const inProgress = $derived(home?.inProgress ?? [])
  const recent = $derived(home?.recent ?? [])
  const weekStrip = $derived(home?.weekStrip ?? [])
  const focusTasks = $derived(home?.focusTasks ?? [])
  const allByList = $derived.by(() => {
    const m = new Map()
    for (const l of lists) m.set(l.id, { list: l, roots: [] })
    for (const t of allTasks) if (!t.parentId) m.get(t.listId)?.roots.push(t)
    return [...m.values()].filter(g => g.roots.length)
  })
</script>

<svelte:window onkeydown={onKey} />

<div class="guided" aria-busy={!ready}>
  {#if loadError}
    <div class="load-error" role="alert">{loadError}<button onclick={refresh}>{tr('env.refresh')}</button></div>
  {/if}
  <header class="gheader">
    {#if frame}
      <button class="back" onclick={back}>‹ {tr('guided.back')}</button>
      <span class="gtitle">{frame.title ?? tr('nav.' + (frame.kind === 'dashboard' ? 'lists' : frame.kind))}</span>
    {:else}
      <span class="gtitle">{tr('guided.title')}</span>
    {/if}
    <span class="grow"></span>
    <SearchBox onPick={(id) => openDetail(id)} />
    {#if !frame}
      <button class="mini" class:sel={editing} onclick={() => editing = !editing}>
        {editing ? tr('guided.editDone') : tr('guided.editLayout')}
      </button>
    {/if}
    <ExperienceSwitcher active={experience} busy={experienceBusy} onSwitch={onSwitchExperience} />
  </header>

  <main class="gmain">
  {#if focusMode}
    <FocusMode onExit={() => { focusMode = false; refresh() }} onChanged={refresh} />
  {:else}
  {#if !frame}
    {#if editing}
      <div class="editor">
        <p class="ed-lead">{tr('guided.editHint')}</p>
        {#each layout as c, i}
          <div class="ed-row">
            <label class="ed-name"><input type="checkbox" checked={c.on} onchange={() => toggle(i)} /> {tr('dash.' + c.id)}</label>
            <button class="mini" disabled={i === 0} onclick={() => move(i, -1)}>▲</button>
            <button class="mini" disabled={i === layout.length - 1} onclick={() => move(i, 1)}>▼</button>
          </div>
        {/each}
      </div>
    {/if}

    {#if home}
    <div class="grid">
    {#each visible as cid (cid)}

      {#if cid === 'assistant'}
        <AssistantHost revision={refreshKey} collapsible bind:collapsed={assistantCollapsed} onOpenDetail={openDetail} />
      {/if}

      {#if cid === 'continue' && home.lastOpened}
        <section class="card">
          <h2>{tr('dash.continue')}</h2>
          <div class="row">
            <button class="task-link lead" onclick={() => openDetail(home.lastOpened.id)}>{home.lastOpened.title}</button>
            <button class="ghost" onclick={() => enterFocus(home.lastOpened.id)}>{tr('home.continue')}</button>
          </div>
        </section>
      {/if}

      {#if cid === 'capture'}
        <section class="card">
          <h2>{tr('home.capturePrompt')}</h2>
          <div class="capture-row">
            <input class="capture-in" readonly={capturing} aria-busy={capturing} placeholder={tr('home.capturePlaceholder')}
              bind:value={capture} onkeydown={(e) => e.key === 'Enter' && quickCapture()} />
            <button class="ghost" disabled={capturing} onclick={quickCapture}>{tr('home.save')}</button>
          </div>
          {#if captureError}<p role="status" class="err">{captureError}</p>{/if}
          {#if captured}<p class="ok">{tr('home.saved')}</p>{/if}
        </section>
      {/if}

      {#if cid === 'due'}
        <section class="card">
          <h2>{tr('guided.today')}</h2>
          {#each (capacity === 'low' ? dueToday.slice(0, 3) : dueToday) as t (t.id)}
            <div class="task-row">
              <input type="checkbox" title={tr('home.complete')} onchange={(e) => complete(t, e)} />
              <button class="task-link" onclick={() => openDetail(t.id)}>{t.title}</button>
              <button class="ghost" onclick={() => enterFocus(t.id)}>{tr('home.focus')}</button>
            </div>
          {/each}
          {#each (capacity === 'low' ? overdue.slice(0, 2) : overdue) as t (t.id)}
            <div class="task-row">
              <input type="checkbox" title={tr('home.complete')} onchange={(e) => complete(t, e)} />
              <button class="task-link overdue" onclick={() => openDetail(t.id)}>{t.title}</button>
              <span class="due">{t.dueDate}</span>
              <button class="mini" title={tr('home.postponeTomorrow')} onclick={() => postpone(t)}>{tr('home.postponeTomorrow')}</button>
            </div>
          {/each}
          {#if !dueToday.length && !overdue.length}<p class="empty">{tr('guided.nothingDue')}</p>{/if}
          <button class="more" onclick={() => openFeature('today')}>{tr('nav.today')} ›</button>
        </section>
      {/if}

      {#if cid === 'upcoming' && capacity !== 'low'}
        <section class="card">
          <h2>{tr('guided.upcoming')}</h2>
          {#each upcoming.slice(0, 6) as t (t.id)}
            <div class="task-row">
              <button class="task-link" onclick={() => openDetail(t.id)}>{t.title}</button>
              <span class="due">{t.dueDate}</span>
            </div>
          {:else}<p class="empty">{tr('guided.nothingUpcoming')}</p>{/each}
        </section>
      {/if}

      {#if cid === 'projects'}
        <section class="card">
          <h2>{tr('guided.projects')}</h2>
          {#each lists as l (l.id)}
            <div class="task-row">
              <button class="task-link" onclick={() => openFeature('list', { listID: l.id, title: l.name })}>{l.name}</button>
              <span class="due">{tr('lists.open', { n: l.outstanding })}</span>
              <button class="ghost" onclick={() => openFeature('board', { listID: l.id, title: l.name })}>{tr('nav.board')}</button>
            </div>
          {:else}<p class="empty">{tr('guided.noProjects')}</p>{/each}
        </section>
      {/if}

      {#if cid === 'focus' && focusTasks.length}
        <section class="card">
          <h2>{tr('home.yourFocus')}</h2>
          {#each focusTasks.slice(0, 5) as t (t.id)}
            <div class="task-row">
              <input type="checkbox" title={tr('home.complete')} onchange={(e) => complete(t, e)} />
              <button class="task-link" onclick={() => openDetail(t.id)}>{t.title}</button>
              <button class="ghost" onclick={() => enterFocus(t.id)}>{tr('home.focus')}</button>
              <button class="mini" title={tr('home.unfocus')} onclick={() => unfocus(t)}>×</button>
            </div>
          {/each}
        </section>
      {/if}

      {#if cid === 'inProgress' && inProgress.length}
        <section class="card">
          <h2>{tr('dash.inProgress')}</h2>
          {#each inProgress.slice(0, 6) as t (t.id)}
            <div class="task-row">
              <button class="task-link" onclick={() => openDetail(t.id)}>{t.title}</button>
              <button class="ghost" onclick={() => enterFocus(t.id)}>{tr('home.focus')}</button>
            </div>
          {/each}
        </section>
      {/if}

      {#if cid === 'recent' && recent.length}
        <section class="card">
          <h2>{tr('dash.recent')}</h2>
          {#each recent.slice(0, 5) as t (t.id)}
            <div class="task-row"><button class="task-link" onclick={() => openDetail(t.id)}>{t.title}</button></div>
          {/each}
        </section>
      {/if}

      {#if cid === 'weekStrip' && weekStrip.length}
        <section class="card">
          <h2>{tr('dash.weekStrip')}</h2>
          <div class="strip">
            {#each weekStrip as d (d.date)}
              {@const dt = new Date(d.date + 'T00:00')}
              <span class="chip" class:today={d.date === weekStrip[0]?.date}>
                {dt.toLocaleDateString(undefined, { weekday: 'short' })} {dt.getDate()}
                {#if d.count}<b>{d.count}</b>{/if}
              </span>
            {/each}
          </div>
          <button class="more" onclick={() => openFeature('calendar')}>{tr('nav.calendar')} ›</button>
        </section>
      {/if}

      {#if cid === 'capacity'}
        <section class="card cap">
          <span class="cap-label">{tr('home.capacity')}</span>
          <div class="cap-btns" role="radiogroup" aria-label={tr('home.capacity')}>
            {#each [['low','home.cap.low'],['normal','home.cap.normal'],['high','home.cap.high']] as [v, key]}
              <button class="cap-btn" class:sel={capacity === v} onclick={() => setCapacity(v)}>{tr(key)}</button>
            {/each}
          </div>
        </section>
      {/if}

    {/each}
    </div>
    {/if}

  {:else}
    <!-- Feature frame — the one-level-deep working view -->
    {#key frame.kind + ':' + (frame.listID ?? '') + ':' + (frame.parentID ?? '')}
    {#if frame.kind === 'board'}
      <Board savedState={frameStates[frameKey] ?? {}} onState={saveFrameState} revision={refreshKey} listID={frame.listID ?? ''} parentID={frame.parentID ?? ''}
        title={frame.title ?? tr('nav.board')} {capacity} onOpen={openDetail} onChanged={refresh} onBack={back}
        onBoard={(id, name, listID) => openFeature('board', id ? { parentID: id, title: name } : { listID, title: name })} {offerUndo} />
    {:else if frame.kind === 'calendar'}
      <Calendar savedState={frameStates[frameKey] ?? {}} onState={saveFrameState} revision={refreshKey} onOpen={openDetail} onChanged={refresh} />
    {:else if frame.kind === 'gantt'}
      <Gantt savedState={frameStates[frameKey] ?? {}} onState={saveFrameState} revision={refreshKey} onOpen={openDetail} onChanged={refresh} />
    {:else if frame.kind === 'list' || frame.kind === 'all'}
      {#if frame.kind === 'list'}
        {#key frame.listID}
          <TaskList savedState={frameStates[frameKey] ?? {}} onState={saveFrameState} revision={refreshKey} listID={frame.listID} onOpenDetail={openDetail} onChanged={refresh} {offerUndo} />
        {/key}
      {:else}
        {#each allByList as g (g.list.id)}
          <h2 class="group">{g.list.name}</h2>
          <TaskList savedState={{}} onState={() => {}} revision={refreshKey} listID={g.list.id} tasks={g.roots}
            onOpenDetail={openDetail} onChanged={refresh} {offerUndo} />
        {:else}
          <p class="empty">{tr('tasks.none')}</p>
        {/each}
      {/if}
    {:else if frame.kind === 'today'}
      <h2 class="group">{tr('today.dueToday')}</h2>
      {#each dueToday as t (t.id)}
        <div class="task-row">
          <input type="checkbox" title={tr('home.complete')} onchange={(e) => complete(t, e)} />
          <button class="task-link" onclick={() => openDetail(t.id)}>{t.title}</button>
          <span class="due">{t.dueDate}</span>
        </div>
      {:else}<p class="empty">{tr('guided.nothingDue')}</p>{/each}
      <h2 class="group">{tr('today.overdue')}</h2>
      {#each overdue as t (t.id)}
        <div class="task-row">
          <input type="checkbox" title={tr('home.complete')} onchange={(e) => complete(t, e)} />
          <button class="task-link overdue" onclick={() => openDetail(t.id)}>{t.title}</button>
          <span class="due">{t.dueDate}</span>
          <button class="mini" onclick={() => postpone(t)}>{tr('home.postponeTomorrow')}</button>
        </div>
      {:else}<p class="empty">{tr('dash.nothingOverdue')}</p>{/each}
    {/if}
    {/key}
  {/if}
    {/if}
  </main>

  {#if detailID && !focusMode}
    <DetailPanel savedDraft={detailDraft} onDraft={d => detailDraft = d} taskId={detailID} {lists}
      bind:this={inspector}
      onClose={closeDetail} onNavigate={panelNavigate} onChanged={refresh} {offerUndo}
      onBoard={async (id, name) => { if (await closeDetail()) openFeature('board', { parentID: id, title: name }) }} />
  {/if}

  {#if errMsg}
    <div class="undo-toast error-toast" role="alert">
      <span>{errMsg}</span>
      <button class="mini" onclick={() => errMsg = ''}>×</button>
    </div>
  {/if}

  {#if undo}
    <div class="undo-toast">
      <span>{undo.label}</span>
      <button class="undo-btn" onclick={doUndo}>{tr('undo.undo')}</button>
      <button class="mini" onclick={() => undo = null}>×</button>
    </div>
  {/if}
</div>

<style>
  .load-error { padding: 8px 12px; color: var(--danger); background: var(--danger-bg); font-size: 12px; display: flex; align-items: center; gap: 10px; }
  .load-error button { border: 1px solid var(--line); background: var(--card); border-radius: 5px; color: var(--ink); cursor: pointer; padding: 4px 10px; font-size: 12px; }
  .guided { display: flex; flex-direction: column; height: 100vh; background: var(--card); }
  .gheader {
    display: flex; align-items: center; gap: 12px; padding: 8px 16px;
    border-bottom: 1px solid var(--line); background: var(--card); flex-shrink: 0;
  }
  .gtitle { font-weight: 600; font-size: 14.5px; }
  .grow { flex: 1; }
  .back { border: 0; background: none; color: var(--accent); cursor: pointer; font-size: 13.5px; padding: 4px; }
  .gmain { flex: 1; overflow: auto; padding: 18px 22px; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(300px, 1fr)); gap: 16px; max-width: 1100px; margin: 0 auto; }
  .card { border: 1px solid var(--line); border-radius: var(--radius-card); padding: 14px 18px; background: var(--card); min-width: 0; box-shadow: var(--shadow-card); }
  h2 { font-size: 12px; text-transform: uppercase; letter-spacing: .5px; color: var(--mute); margin: 0 0 6px; }
  .task-row, .row { display: flex; align-items: center; gap: 8px; padding: 4px 0; }
  .task-link { flex: 1; text-align: left; border: 0; background: none; cursor: pointer; font-size: 14px; color: var(--ink); padding: 4px; min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  .task-link:hover { color: var(--accent); }
  .task-link.lead { font-size: 15px; font-weight: 600; }
  .task-link.overdue { color: var(--danger); }
  .ghost { border: 1px solid var(--line); background: none; border-radius: 6px; padding: 3px 10px; font-size: 12px; cursor: pointer; color: var(--accent); }
  .ghost:hover { border-color: var(--accent); background: var(--accent-soft); }
  .mini { border: 0; background: none; color: var(--mute); cursor: pointer; font-size: 12.5px; }
  .mini:hover { color: var(--accent); }
  .mini:disabled { opacity: .3; cursor: default; }
  .mini.sel { color: var(--accent); }
  .more { border: 0; background: none; color: var(--accent); cursor: pointer; font-size: 12.5px; padding: 6px 0 0; }
  .due { font-size: 11.5px; color: var(--mute); white-space: nowrap; }
  .empty { color: var(--mute); font-size: 13px; margin: 4px 0; }
  .err { color: var(--danger); font-size: 12.5px; }
  .ok { color: var(--ok-line); font-size: 12.5px; margin: 4px 0 0; }
  .capture-row { display: flex; gap: 8px; }
  .capture-in { flex: 1; padding: 8px 12px; border: 1px solid var(--line); border-radius: 6px; font-size: 14px; outline: none; background: var(--card); color: var(--ink); }
  .capture-in:focus { border-color: var(--accent); }
  .editor { border: 1px dashed var(--line); border-radius: 8px; padding: 10px 14px; margin-bottom: 14px; max-width: 560px; }
  .ed-lead { font-size: 12px; color: var(--mute); margin: 0 0 6px; }
  .ed-row { display: flex; align-items: center; gap: 6px; padding: 2px 0; }
  .ed-name { flex: 1; font-size: 13px; display: flex; align-items: center; gap: 8px; cursor: pointer; }
  .strip { display: flex; gap: 6px; flex-wrap: wrap; }
  .chip { border: 1px solid var(--line); border-radius: 999px; padding: 4px 12px; font-size: 12.5px; color: var(--mute); background: var(--card); }
  .chip b { color: var(--accent); margin-left: 4px; }
  .chip.today { border-color: var(--accent); color: var(--ink); }
  .cap { display: flex; align-items: center; gap: 10px; }
  .cap-label { font-size: 12.5px; color: var(--mute); }
  .cap-btns { display: flex; gap: 6px; }
  .cap-btn { border: 1px solid var(--line); background: var(--card); border-radius: 999px; padding: 4px 14px; font-size: 12.5px; cursor: pointer; color: var(--mute); }
  .cap-btn.sel { background: var(--accent-soft); border-color: var(--accent); color: var(--accent); font-weight: 600; }
  .error-toast { border-color: color-mix(in srgb, var(--danger) 40%, var(--line)); }
  .undo-toast { position: fixed; bottom: 18px; left: 50%; transform: translateX(-50%); display: flex; align-items: center; gap: 10px; border: 1px solid var(--line); border-radius: 8px; background: var(--card); padding: 8px 14px; box-shadow: 0 4px 16px rgba(0,0,0,.25); }
  .undo-btn { border: 0; background: none; color: var(--accent); cursor: pointer; font-size: 13px; }
  .group { font-size: 12px; text-transform: uppercase; letter-spacing: .5px; color: var(--mute); margin: 18px 0 6px; }
</style>
