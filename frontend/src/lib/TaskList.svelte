<script>
  import { untrack } from 'svelte'
  import { TaskService } from './api.js'
  import { t as tr } from '../i18n/index.svelte.js'
  import { focus } from './focus.js'
  import Self from './TaskList.svelte'

  let {
    savedState = {}, onState = () => {},
    revision = 0,
    listID,
    parentID = null,
    depth = 0,
    tasks = null,          // null → load own
    onOpenDetail,          // (taskId) => {}
    onChanged,             // () => {} — bubble refresh
    offerUndo,             // (label, fn) => {} — optional undo affordance
  } = $props()

  const stateKey = untrack(() => `${listID}:${parentID ?? ''}`)
  const initial = untrack(() => savedState.taskLists?.[stateKey] ?? {})
  let items = $state([])
  let expanded = $state(initial.expanded ?? {})       // taskID -> bool
  let childrenOf = $state({})     // taskID -> Task[]
  let adding = $state(initial.adding ?? false)
  let newTitle = $state(initial.newTitle ?? '')
  let creating = $state(false)
  $effect(() => {
    const entry = { expanded: $state.snapshot(expanded), adding, newTitle }
    untrack(() => onState({ taskLists: { ...savedState.taskLists, [stateKey]: entry } }))
  })
  let dragID = $state(null)
  let dropPos = $state(null)      // {id, before:bool}
  let err = $state('')

  let loadVersion = 0
  $effect(() => {
    revision; tasks; listID; parentID
    untrack(load)
  })

  async function load() {
    const version = ++loadVersion
    const currentList = listID
    try {
      const nextItems = tasks ?? await TaskService.TasksIn(currentList, parentID)
      if (version !== loadVersion) return
      items = nextItems
      const childIDs = nextItems.filter(item => expanded[item.id]).map(item => String(item.id))
      const children = await Promise.all(childIDs.map(id => TaskService.TasksIn(currentList, id)))
      if (version !== loadVersion) return
      childrenOf = { ...childrenOf, ...Object.fromEntries(childIDs.map((id, i) => [id, children[i]])) }
    } catch (e) { if (version === loadVersion) err = String(e?.message ?? e) }
  }

  async function toggle(task) {
    expanded[task.id] = !expanded[task.id]
    if (expanded[task.id] && !childrenOf[task.id]) {
      childrenOf[task.id] = await TaskService.TasksIn(listID, task.id)
    }
  }

  async function refresh() {
    if (tasks === null) await load()
    // refresh expanded children
    for (const id of Object.keys(childrenOf)) {
      if (expanded[id]) childrenOf[id] = await TaskService.TasksIn(listID, id)
    }
    onChanged?.()
  }

  async function complete(task) {
    err = ''
    try { await TaskService.CompleteTask(task.id) }
    catch (e) { err = tr('tasklist.blocked', { title: task.title }) ; return }
    offerUndo?.(`Completed “${task.title}”`, () => TaskService.ReopenTask(task.id))
    await refresh()
  }

  async function toggleFocus(task) {
    const next = !task.isFocus
    task.isFocus = next
    try { await TaskService.SetFocus(task.id, next) }
    catch (e) { task.isFocus = !next; err = String(e?.message ?? e); return }
    onChanged?.() // Home may care; don't rebuild this list
  }

  async function add() {
    const title = newTitle.trim()
    if (!title) { adding = false; return }
    if (creating) return
    creating = true
    try {
      await TaskService.CreateTask(listID, parentID, title)
      newTitle = ''
      await refresh()
    } catch (e) { err = String(e?.message ?? e) }
    finally { creating = false }
    // keep entry open for rapid capture
  }

  function dragStart(e, t) {
    dragID = t.id
    e.dataTransfer.effectAllowed = 'move'
    e.stopPropagation()
  }
  function dragOver(e, t, before) {
    if (dragID == null || dragID === t.id) return
    e.preventDefault()
    e.stopPropagation()
    dropPos = { id: t.id, before }
  }
  async function drop(e, t, before) {
    e.preventDefault(); e.stopPropagation()
    if (dragID == null) return
    const ids = items.map(i => i.id).filter(id => id !== dragID)
    let at = ids.indexOf(t.id) + (before ? 0 : 1)
    ids.splice(at, 0, dragID)
    try {
      if (items.find(i => i.id === dragID)) {
        await TaskService.ReorderTasks(listID, parentID, ids)
      } else {
        // task dragged in from another sibling set
        await TaskService.MoveTask(dragID, listID, parentID, at)
      }
    } catch (e2) { err = String(e2?.message ?? e2) }
    dragID = null; dropPos = null
    await refresh()
  }
  function dragEnd() { dragID = null; dropPos = null }

</script>

<div class="tasklist" role="list" style:--depth={depth}>
  {#if err}<div class="err">{err} <button class="mini" onclick={() => err=''}>×</button></div>{/if}

  {#each items as t (t.id)}
    <div class="row-wrap">
      {#if dropPos?.id === t.id && dropPos.before}<div class="dropline"></div>{/if}
      <div class="task-row" role="listitem"
        draggable="true"
        ondragstart={(e) => dragStart(e, t)}
        ondragover={(e) => { const r = e.currentTarget.getBoundingClientRect(); dragOver(e, t, e.clientY < r.top + r.height/2) }}
        ondrop={(e) => { const r = e.currentTarget.getBoundingClientRect(); drop(e, t, e.clientY < r.top + r.height/2) }}
        ondragend={dragEnd}>
        <button class="exp" class:hidden={!t.childCount} onclick={() => toggle(t)}
          title={expanded[t.id] ? tr('common.collapse') : tr('common.expand')}>
          {expanded[t.id] ? '▾' : '▸'}
        </button>
        <input type="checkbox" title={tr('tasklist.complete')} onchange={() => complete(t)} />
        <button class="title" class:high={t.priority === 2} onclick={() => onOpenDetail(t.id)} title={t.title}>
          {#if t.priority === 2}<span class="bang">!</span>{/if}{t.title}
        </button>
        <button class="star" class:on={t.isFocus} title={t.isFocus ? tr('tasklist.unfocus') : tr('tasklist.focus')}
          onclick={() => toggleFocus(t)}>{t.isFocus ? '★' : '☆'}</button>
        {#if t.dueDate}<span class="due" class:overdue={t.dueDate < today()}>{t.dueDate}</span>{/if}
        {#if t.childCount}
          <span class="prog">{t.completedChildCount}/{t.childCount}</span>
        {/if}
      </div>
      {#if dropPos?.id === t.id && !dropPos.before}<div class="dropline"></div>{/if}

      {#if expanded[t.id] && childrenOf[t.id]}
        <Self {savedState} {onState} listID={listID} parentID={t.id} tasks={childrenOf[t.id]}
          depth={depth + 1} {onOpenDetail} {offerUndo} onChanged={refresh} />
      {/if}
    </div>
  {/each}

  {#if adding}
    <input class="add-input" readonly={creating} aria-busy={creating} style="margin-left:{24 + depth*18}px"
      placeholder={tr('tasklist.placeholder')} bind:value={newTitle} use:focus
      onkeydown={(e) => { if (e.key === 'Enter') add(); if (e.key === 'Escape') { adding=false; newTitle='' } }}
      onblur={() => { if (!newTitle.trim()) adding = false }} />
  {:else}
    <button class="add-btn" style="margin-left:{depth*18}px" onclick={() => { adding = true }}>
      {tr('tasklist.add')}
    </button>
  {/if}
</div>

<script module>
  function today() {
    const d = new Date()
    return `${d.getFullYear()}-${String(d.getMonth()+1).padStart(2,'0')}-${String(d.getDate()).padStart(2,'0')}`
  }
</script>

<style>
  .tasklist { display: flex; flex-direction: column; }
  .task-row {
    display: flex; align-items: center; gap: 6px; padding: 3px 6px 3px 0;
    border-radius: 5px; cursor: default;
  }
  .task-row:hover { background: var(--hover); }
  .exp { width: 18px; border: 0; background: none; cursor: pointer; color: var(--mute); font-size: 11px; padding: 0; }
  .exp.hidden { visibility: hidden; }
  .title {
    flex: 1; text-align: left; border: 0; background: none; cursor: pointer;
    padding: 1px 0; font-size: 13.5px; color: var(--ink);
    overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  .title.high { font-weight: 600; }
  .bang { color: var(--danger); margin-right: 3px; }
  .star { border: 0; background: none; cursor: pointer; color: var(--dash-line); font-size: 13px; padding: 0 2px; }
  .star:hover { color: var(--accent); }
  .star.on { color: var(--accent); }
  .due { font-size: 11px; color: var(--mute); }
  .due.overdue { color: var(--danger); }
  .prog { font-size: 11px; color: var(--mute); }
  .dropline { height: 2px; background: var(--accent); margin-left: 24px; }
  .add-btn {
    border: 0; background: none; color: var(--accent); cursor: pointer;
    padding: 4px 6px 4px 24px; text-align: left; font-size: 13px; border-radius: 5px;
    font-weight: 500;
  }
  .add-btn:hover { background: var(--accent-soft); }
  .add-input {
    padding: 4px 8px; border: 1px solid var(--accent); border-radius: 5px;
    font-size: 13px; outline: none; background: var(--card); margin-top: 2px;
  }
  .err {
    background: var(--danger-err-bg); border: 1px solid var(--danger-err-line); color: var(--danger-err-text);
    padding: 6px 10px; border-radius: 6px; font-size: 12px; margin: 4px 0;
    display: flex; justify-content: space-between; align-items: center;
  }
</style>
