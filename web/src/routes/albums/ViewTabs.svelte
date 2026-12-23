<!--
@component
An admin's two tabs, "Added by you" and "All albums", over the panel
`panelId` names. Arrow keys, Home, and End move between the tabs, and
Enter, Space, or a click opens one: "All albums" is read from the server,
so passing over it asks for nothing (ARIA APG, tabs with manual
activation). The chosen tab alone is in the tab order.
-->
<script lang="ts">
  import { MEMBER_STATE } from '#lib/copy/memberstate.js';
  import type { View } from './albums.svelte.js';

  interface Props {
    view: View;
    open: (view: View) => void;
    /** The id each tab's own id extends. */
    id: string;
    panelId: string;
  }

  let { view, open, id, panelId }: Props = $props();

  const TABS: { view: View; label: string }[] = [
    { view: 'mine', label: MEMBER_STATE.al_tab_mine },
    { view: 'all', label: MEMBER_STATE.al_tab_all }
  ];

  const buttons = $state<HTMLButtonElement[]>([]);

  function move(event: KeyboardEvent, from: number): void {
    // Alt and an arrow is the browser's Back.
    if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
    const stops: Record<string, number | undefined> = { ArrowRight: from + 1, ArrowLeft: from - 1, Home: 0, End: TABS.length - 1 };
    const to = stops[event.key];
    if (to === undefined) return;
    event.preventDefault();
    buttons[(to + TABS.length) % TABS.length]?.focus();
  }
</script>

<div role="tablist" aria-label={MEMBER_STATE.al_tabs_label} class="page-tabs">
  {#each TABS as tab, i (tab.view)}
    <button
      bind:this={buttons[i]}
      type="button"
      role="tab"
      id={`${id}-${tab.view}`}
      aria-selected={tab.view === view}
      aria-controls={tab.view === view ? panelId : undefined}
      tabindex={tab.view === view ? 0 : -1}
      class={tab.view === view ? undefined : 'hover:text-ink-primary'}
      onclick={() => open(tab.view)}
      onkeydown={(event) => move(event, i)}>{tab.label}</button
    >
  {/each}
</div>
