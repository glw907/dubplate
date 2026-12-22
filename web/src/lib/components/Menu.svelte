<!--
@component
A disclosure menu: a button with `aria-expanded` over a printed panel of
items. The items render only while the menu is open, so a closed menu puts
nothing in the layout or the tab order. Escape closes it and returns focus
to the button. A pointer or focus landing outside it closes it, which also
keeps two menus from standing open at once. The panel is a list: the
`items` snippet renders `<li>` elements and gets `close`, which an item
calls before it moves focus elsewhere.

```svelte
<Menu id="album-menu" label="More for Two Sevens Clash">
  {#snippet trigger()}<Icon name="dots-three" size={20} />{/snippet}
  {#snippet items(close)}<li><button type="button" onclick={close}>Remove</button></li>{/snippet}
</Menu>
```
-->
<script lang="ts">
  import type { Snippet } from 'svelte';

  interface Props {
    /** The button's id, where a caller sends focus back to the menu; the panel's id extends it. */
    id: string;
    /** The button's accessible name, for a trigger that shows only an icon. */
    label: string;
    trigger: Snippet;
    items: Snippet<[close: () => void]>;
  }

  let { id, label, trigger, items }: Props = $props();

  const panelId = $derived(`${id}-panel`);

  let open = $state(false);
  let root = $state<HTMLDivElement>();
  let button = $state<HTMLButtonElement>();

  const close = (): void => {
    open = false;
  };

  function outside(event: Event): void {
    if (open && event.target instanceof Node && !root?.contains(event.target)) close();
  }

  function escape(event: KeyboardEvent): void {
    if (!open || event.key !== 'Escape') return;
    event.preventDefault();
    close();
    button?.focus();
  }
</script>

<svelte:window onpointerdown={outside} onfocusin={outside} onkeydown={escape} />

<!-- `dropdown-open` holds the panel up where a click leaves no focus on the button (Safari). -->
<div class={['dropdown dropdown-end', open && 'dropdown-open']} bind:this={root}>
  <button
    bind:this={button}
    {id}
    type="button"
    class="btn btn-square btn-ghost"
    aria-label={label}
    aria-expanded={open}
    aria-controls={open ? panelId : undefined}
    onclick={() => (open = !open)}
  >
    {@render trigger()}
  </button>
  {#if open}
    <ul id={panelId} class="dropdown-content menu menu-panel z-10 w-60 rounded-box bg-base-100 p-2">
      {@render items(close)}
    </ul>
  {/if}
</div>
