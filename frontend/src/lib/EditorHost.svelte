<script>
  import Home from './Home.svelte'
  import Board from './Board.svelte'
  import Calendar from './Calendar.svelte'
  import Gantt from './Gantt.svelte'
  import TaskList from './TaskList.svelte'
  import { t } from '../i18n/index.svelte.js'
  import { editorKinds } from './editor-state.js'
  import { onMount, onDestroy, tick, untrack } from 'svelte'
  import { awaitServiceIdle } from './service-lifecycle.js'
  let {
    editorId, savedState = {}, onState = () => {},
    kind, revision, selectedList, boardScope, capacity, timelineMode = $bindable('planned'),
    onOpen, onChanged, onEnterFocus, onBoard, onBack, offerUndo, onError, children,
  } = $props()
  let main = $state(null)
  let disposed = false
  let restored = false
  const position = untrack(() => [savedState.scrollTop || 0, savedState.scrollLeft || 0])
  const nestedPositions = untrack(() => savedState.scrollPositions ?? {})
  function rememberScroll(e) {
    if (!restored || disposed) return
    const target = e.target
    if (target === main) { onState({ scrollTop: main.scrollTop, scrollLeft: main.scrollLeft }); return }
    const path = []
    let node = target
    while (node && node !== main) {
      if (!node.parentElement) return
      path.unshift([...node.parentElement.children].indexOf(node))
      node = node.parentElement
    }
    if (node !== main || path.join('.').length > 256) return
    const positions = { ...savedState.scrollPositions, [path.join('.')]: [target.scrollTop, target.scrollLeft] }
    onState({ scrollPositions: Object.fromEntries(Object.entries(positions).slice(-64)) })
  }
  onDestroy(() => disposed = true)
  onMount(() => {
    ;(async () => {
      await tick()
      await awaitServiceIdle()
      if (disposed) return
      main.scrollTop = position[0]
      main.scrollLeft = position[1]
      for (const [path, offset] of Object.entries(nestedPositions)) {
        if (!/^\d+(?:\.\d+)*$/.test(path) || !Array.isArray(offset) || offset.length !== 2 || !offset.every(value => typeof value === 'number' && Number.isFinite(value))) continue
        let node = main
        for (const index of path.split('.').map(Number)) node = node?.children[index]
        if (node) { node.scrollTop = offset[0]; node.scrollLeft = offset[1] }
      }
      restored = true
    })()
  })
</script>

<main bind:this={main} onscrollcapture={rememberScroll} id="main-editor" data-editor-kind={kind} data-editor-group="main" tabindex="-1" aria-label={t('shell.editor')}>
  <div id="editor-panel" role="tabpanel" aria-labelledby={'tab-' + editorId}>
  {#if kind === 'home'}
    <Home {savedState} {onState} {revision} onOpenDetail={onOpen} {onEnterFocus} {onChanged} {offerUndo} {onError} />
  {:else if kind === 'board'}
    {#key `${boardScope?.listID ?? ""}:${boardScope?.parentID ?? ""}`}
      <Board {savedState} {onState} {revision} listID={boardScope?.listID ?? ""} parentID={boardScope?.parentID ?? ""}
        title={boardScope?.title ?? t('nav.board')} {capacity} {onOpen} {onChanged} {onBack} {onBoard} {offerUndo} />
    {/key}
  {:else if kind === 'calendar'}
    <Calendar {savedState} {onState} {revision} {onOpen} {onChanged} />
  {:else if kind === 'gantt'}
    <Gantt {savedState} {onState} {revision} bind:mode={timelineMode} {onOpen} {onChanged} />
  {:else if kind === 'list' && selectedList}
    <div class="list-head">
      <h1>{selectedList.name}</h1>
      <button onclick={() => onBoard(null, selectedList.name, selectedList.id)}>{t('nav.board')}</button>
    </div>
    {#if selectedList.description}<p class="listdesc">{selectedList.description}</p>{/if}
    {#key selectedList.id}
      <TaskList {savedState} {onState} {revision} listID={selectedList.id} onOpenDetail={onOpen} {onChanged} {offerUndo} />
    {/key}
  {:else if !editorKinds.includes(kind) || kind === 'list'}
    <p>{t('tabs.unavailable')}</p>
  {:else}
    {@render children?.()}
  {/if}
  </div>
</main>

<style>
  main { flex: 1; overflow: auto; padding: 18px 22px; min-width: 0; min-height: 0; }
  #editor-panel { height: 100%; min-width: 0; }
  .list-head { display: flex; align-items: center; gap: 10px; }
  h1 { font-size: 17px; margin: 0 0 12px; }
  .list-head button { border: 1px solid var(--line); background: var(--card); border-radius: 6px; padding: 5px 12px; font-size: 12px; cursor: pointer; color: var(--mute); }
  .list-head button:hover { border-color: var(--accent); color: var(--accent); }
  .listdesc { color: var(--mute); font-size: 12.5px; margin: -8px 0 10px; }
  @media (max-width: 760px) { main { padding: 14px 12px; } }
</style>
