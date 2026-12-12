<script>
  import { t } from '../i18n/index.svelte.js'
  import { Browser } from '@wailsio/runtime'
  let { activity, onNavigate } = $props()
  const discordPath = 'M20.317 4.37a19.79 19.79 0 00-4.885-1.515.074.074 0 00-.079.037c-.21.375-.444.864-.608 1.25a18.27 18.27 0 00-5.487 0 12.64 12.64 0 00-.617-1.25.077.077 0 00-.079-.037A19.736 19.736 0 003.677 4.37a.07.07 0 00-.032.027C.533 9.046-.32 13.58.099 18.057a.082.082 0 00.031.057 19.9 19.9 0 005.993 3.03.078.078 0 00.084-.028 14.09 14.09 0 001.226-1.994.076.076 0 00-.041-.106 13.107 13.107 0 01-1.872-.892.077.077 0 01-.008-.128 10.2 10.2 0 00.372-.292.074.074 0 01.077-.01c3.928 1.793 8.18 1.793 12.062 0a.074.074 0 01.078.01c.12.098.246.198.373.292a.077.077 0 01-.006.127 12.299 12.299 0 01-1.873.892.077.077 0 00-.041.107c.36.698.772 1.362 1.225 1.993a.076.076 0 00.084.028 19.839 19.839 0 006.002-3.03.077.077 0 00.032-.054c.5-5.177-.838-9.674-3.549-13.66a.061.061 0 00-.031-.03zM8.02 15.33c-1.183 0-2.157-1.085-2.157-2.419 0-1.333.956-2.418 2.157-2.418 1.21 0 2.176 1.095 2.157 2.418 0 1.334-.956 2.418-2.157 2.418zm7.975 0c-1.183 0-2.157-1.085-2.157-2.419 0-1.333.955-2.418 2.157-2.418 1.21 0 2.176 1.095 2.157 2.418 0 1.334-.946 2.418-2.157 2.418z'
  const items = [
    { id: 'home', view: 'home', label: 'nav.home', path: 'M3 11 12 3l9 8M5 10v11h5v-7h4v7h5V10' },
    { id: 'tasks', view: 'all', label: 'shell.tasks', path: 'm3 6 2 2 4-4M12 6h9M3 13h6m3 0h9M3 20h6m3 0h9' },
    { id: 'boards', view: 'board', label: 'nav.board', path: 'M3 3h5v18H3zm7 0h5v13h-5zm7 0h4v8h-4z' },
    { id: 'calendar', view: 'calendar', label: 'nav.calendar', path: 'M4 5h16v16H4zM4 10h16M8 2v6m8-6v6' },
    { id: 'timeline', view: 'gantt', label: 'nav.gantt', path: 'M3 3v18h18M6 6h8v3H6zm4 6h10v3H10z' },
    { id: 'activity', view: 'activity', label: 'gantt.activity', path: 'M3 12h4l3-8 4 16 3-8h4' },
  ]
</script>

<nav class="activity-bar" aria-label={t('shell.navigation')}>
  {#each items as item}
    <button class:active={activity === item.id} aria-current={activity === item.id ? 'page' : undefined}
      aria-label={t(item.label)} title={t(item.label)} data-activity={item.id} onclick={() => onNavigate(item.view)}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d={item.path} /></svg>
    </button>
  {/each}
  <div class="spacer"></div>
  <button aria-label="Discord community" title="Discord community" data-activity="discord"
    onclick={() => Browser.OpenURL('https://discord.gg/PnE97JJ5u')}>
    <svg class="fill-icon" viewBox="0 0 24 24" aria-hidden="true"><path d={discordPath} /></svg>
  </button>
  <button class:active={activity === 'settings'} aria-current={activity === 'settings' ? 'page' : undefined}
    aria-label={t('nav.settings')} title={t('nav.settings')} data-activity="settings" onclick={() => onNavigate('settings')}>
    <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 7h16M4 17h16M8 4v6m8 4v6" /></svg>
  </button>
</nav>

<style>
  .activity-bar { width: 54px; flex-shrink: 0; display: flex; flex-direction: column; align-items: center; gap: 4px; padding: 8px 3px; background: var(--panel); border-right: 1px solid var(--line); overflow-y: auto; }
  button { width: 44px; min-height: 44px; flex-shrink: 0; display: grid; place-items: center; border: 0; border-radius: 5px; background: transparent; color: var(--mute); cursor: pointer; }
  button:hover { background: var(--hover); color: var(--ink); }
  button.active { color: var(--accent); background: var(--accent-soft); box-shadow: inset 3px 0 var(--accent); }
  svg { width: 24px; height: 24px; fill: none; stroke: currentColor; stroke-width: 1.5; stroke-linecap: round; stroke-linejoin: round; vertical-align: middle; }
  svg.fill-icon { fill: currentColor; stroke: none; }
  .spacer { flex: 1; }
</style>
