<!--
@component
A tab list over the one panel `panelId` names. Arrow keys, Home, and End
move between the tabs, and Enter, Space, or a click opens one: opening a
tab may read from the server, so passing over it asks for nothing (ARIA
APG, tabs with manual activation). The chosen tab alone is in the tab
order.
-->
<script lang="ts" generics="Key extends string">
  interface Props {
    tabs: readonly { key: Key; label: string }[];
    selected: Key;
    open: (key: Key) => void;
    /** The list's accessible name. */
    label: string;
    /** The id each tab's own id extends, as `{id}-{key}`, for the panel's `aria-labelledby`. */
    id: string;
    panelId: string;
  }

  let { tabs, selected, open, label, id, panelId }: Props = $props();

  const buttons = $state<HTMLButtonElement[]>([]);

  function move(event: KeyboardEvent, from: number): void {
    // Alt and an arrow is the browser's Back.
    if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
    const stops: Record<string, number | undefined> = { ArrowRight: from + 1, ArrowLeft: from - 1, Home: 0, End: tabs.length - 1 };
    const to = stops[event.key];
    if (to === undefined) return;
    event.preventDefault();
    buttons[(to + tabs.length) % tabs.length]?.focus();
  }
</script>

<div role="tablist" aria-label={label} class="tabs tabs-border">
  {#each tabs as tab, i (tab.key)}
    <button
      bind:this={buttons[i]}
      type="button"
      class="tab"
      role="tab"
      id={`${id}-${tab.key}`}
      aria-selected={tab.key === selected}
      aria-controls={tab.key === selected ? panelId : undefined}
      tabindex={tab.key === selected ? 0 : -1}
      onclick={() => open(tab.key)}
      onkeydown={(event) => move(event, i)}>{tab.label}</button
    >
  {/each}
</div>
