<!--
@component
A menu in the header: a button and a `popover` panel that daisyUI's `dropdown`
and `menu` classes place and style (record 0098). The browser opens it, closes
it on Escape and on an outside click, keeps one open at a time, and reports
whether it is expanded. Script never writes that state. It moves focus to the
current item as the panel opens, walks the items with the arrow keys, Home, and
End, and closes the panel when focus leaves it.

An item is a link or a button, each in its own `li`. The current one says so
with `aria-current` or `aria-checked`. In a `choices` menu, the `li` carries
`role="none"` and the button `role="menuitemradio"` with `tabindex="-1"`, so Tab
leaves the menu. A browser with popovers and no anchor positioning shows the
panel centered over a dimmed page.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import { afterNavigate } from '$app/navigation';

  interface Props {
    /** The button's id; the panel's extends it. */
    id: string;
    /** `links` is a list of places to go. `choices` is a menu of answers, one of them in force. */
    kind: 'links' | 'choices';
    /** Names the panel, and the button too, which may show only an icon. */
    label: string;
    /** The button's classes, in place of the square icon button's. */
    triggerClass?: ClassValue;
    /** Classes the panel adds, such as its width. */
    panelClass?: ClassValue;
    trigger: Snippet;
    /** The items; `close` shuts the panel and sends focus back to the button. */
    items: Snippet<[close: () => void]>;
  }

  let { id, kind, label, triggerClass = 'btn btn-square btn-ghost', panelClass, trigger, items }: Props = $props();

  const panelId = $derived(`${id}-panel`);

  let button: HTMLButtonElement;
  let panel: HTMLUListElement;

  // A link to the page already open mounts nothing new, so the panel would stay up.
  afterNavigate(() => panel.hidePopover());

  function close(): void {
    panel.hidePopover();
    // The browser hands focus back only where the click that opened the panel gave the button focus, which Safari's doesn't.
    button.focus();
  }

  const itemList = (): HTMLElement[] => [...panel.querySelectorAll<HTMLElement>('a, button')];

  function focusCurrent(event: ToggleEvent): void {
    if (event.newState !== 'open') return;
    const list = itemList();
    (list.find((item) => item.matches('[aria-current], [aria-checked="true"]')) ?? list[0])?.focus();
  }

  function walk(event: KeyboardEvent): void {
    if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
    const list = itemList();
    const at = list.findIndex((item) => item === document.activeElement);
    const to = {
      ArrowDown: (at + 1) % list.length,
      ArrowUp: (Math.max(at, 0) - 1 + list.length) % list.length,
      Home: 0,
      End: list.length - 1
    }[event.key];
    if (to === undefined) return;
    event.preventDefault();
    list[to]?.focus();
  }

  // Focus that goes nowhere stays the browser's: the window lost it, or a press landed on something that takes none.
  function leave({ relatedTarget }: FocusEvent): void {
    if (!(relatedTarget instanceof Node) || button.contains(relatedTarget) || panel.contains(relatedTarget)) return;
    panel.hidePopover();
  }
</script>

<button
  bind:this={button}
  {id}
  type="button"
  class={triggerClass}
  aria-label={label}
  aria-haspopup={kind === 'choices' ? 'menu' : undefined}
  popovertarget={panelId}
  onfocusout={leave}
>
  {@render trigger()}
</button>
<!-- The panel names its own text color: a menu on a dark bar would otherwise inherit the bar's. -->
<ul
  bind:this={panel}
  id={panelId}
  popover="auto"
  role={kind === 'choices' ? 'menu' : 'list'}
  aria-label={label}
  class={['dropdown dropdown-end menu min-w-48 rounded-box bg-base-100 text-base-content', panelClass]}
  ontoggle={focusCurrent}
  onkeydown={walk}
  onfocusout={leave}
>
  {@render items(close)}
</ul>
