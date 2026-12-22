<!--
@component
A disclosure menu: a button with `aria-expanded` over a printed panel of
items. The items render only while the menu is open, so a closed menu puts
nothing in the layout or the tab order. Escape closes it and returns focus
to the button. A pointer or focus landing outside it closes it, which also
keeps two menus from standing open at once, and so does a navigation. The
panel is a list: the `items` snippet renders `<li role="listitem">` elements
and gets `close`, which shuts the menu and puts focus back on the button. An
item that sends focus elsewhere does so after calling it.

```svelte
<Menu id="album-menu" label="More for Two Sevens Clash">
  {#snippet trigger()}<Icon name="dots-three" size={20} />{/snippet}
  {#snippet items(close)}<li role="listitem"><button type="button" onclick={close}>Done</button></li>{/snippet}
</Menu>
```
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import { afterNavigate } from '$app/navigation';

  interface Props {
    /** The button's id, where a caller sends focus back to the menu; the panel's id extends it. */
    id: string;
    /** The button's accessible name, for a trigger that shows only an icon. */
    label?: string;
    /** Whether the menu holds the page the reader is on, which the button then says with `aria-current`. */
    current?: boolean;
    /** The root's classes; `static` hangs the panel from a positioned ancestor instead of the button. */
    class?: ClassValue;
    /** The button's classes, in place of the square icon button's. */
    triggerClass?: ClassValue;
    /** Classes the panel adds, such as where it hangs. */
    panelClass?: ClassValue;
    trigger: Snippet;
    items: Snippet<[close: () => void]>;
  }

  let {
    id,
    label,
    current = false,
    class: classes,
    triggerClass = 'btn btn-square btn-ghost',
    panelClass,
    trigger,
    items
  }: Props = $props();

  const panelId = $derived(`${id}-panel`);

  let open = $state(false);
  let root = $state<HTMLDivElement>();
  let button = $state<HTMLButtonElement>();

  // An outside dismissal leaves focus where the member put it. An item's
  // `close` unmounts the focused item, so it hands focus back to the button.
  const dismiss = (): void => {
    open = false;
  };

  // A link to the page already open mounts nothing new, so the menu would stay up.
  afterNavigate(dismiss);

  function close(): void {
    dismiss();
    button?.focus();
  }

  function outside(event: Event): void {
    if (open && event.target instanceof Node && !root?.contains(event.target)) dismiss();
  }

  function escape(event: KeyboardEvent): void {
    if (!open || event.key !== 'Escape' || event.defaultPrevented) return;
    event.preventDefault();
    close();
  }
</script>

<svelte:window onpointerdown={outside} onfocusin={outside} onkeydown={escape} />

<!-- `dropdown-open` holds the panel up where a click leaves no focus on the button (Safari). -->
<div class={['dropdown dropdown-end', open && 'dropdown-open', classes]} bind:this={root}>
  <button
    bind:this={button}
    {id}
    type="button"
    class={triggerClass}
    aria-label={label}
    aria-current={current ? 'true' : undefined}
    aria-expanded={open}
    aria-controls={open ? panelId : undefined}
    onclick={() => (open = !open)}
  >
    {@render trigger()}
  </button>
  {#if open}
    <!-- The panel names its own text color: a menu on a dark bar would otherwise inherit the bar's. -->
    <ul
      id={panelId}
      role="list"
      class={['dropdown-content menu menu-panel z-10 min-w-60 rounded-box bg-base-100 p-2 text-base-content', panelClass]}
    >
      {@render items(close)}
    </ul>
  {/if}
</div>
