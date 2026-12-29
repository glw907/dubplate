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

The browser sets no `aria-expanded` attribute, so a trigger that changes while
its panel is open is styled by `:has(+ :popover-open)`.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { afterNavigate } from '$app/navigation';

  interface Props {
    /** The button's id; the panel's extends it. */
    id: string;
    /** `links` is a list of places to go. `choices` is a menu of answers, one of them in force. */
    kind: 'links' | 'choices';
    /** Names a button that shows only an icon. Any other takes its trigger's text, and the button names the panel. */
    label?: string;
    /** Whether the menu holds the page the reader is on, which the button then says with `aria-current`. */
    current?: boolean;
    triggerClass?: string;
    panelClass?: string;
    trigger: Snippet;
    /** The items; `close` shuts the panel and sends focus back to the button. */
    items: Snippet<[close: () => void]>;
  }

  let {
    id,
    kind,
    label,
    current = false,
    triggerClass = 'btn btn-square btn-ghost',
    panelClass,
    trigger,
    items
  }: Props = $props();

  const panelId = $derived(`${id}-panel`);

  let button: HTMLButtonElement;
  let panel: HTMLUListElement;

  // A browser with no popovers has no method to call, and an error here would stop the page's start.
  const hide = (): void => panel.hidePopover?.();

  // A link to the page already open mounts nothing new, so the panel would stay up.
  afterNavigate(hide);

  // The browser returns focus only from inside the panel, and a link or button pressed in Safari may not take it there.
  function close(): void {
    hide();
    button.focus();
  }

  // On closing, the browser hands focus back to what held it here, and a click in Safari leaves the button without it.
  function focusButton(event: ToggleEvent): void {
    if (event.newState === 'open') button.focus();
  }

  const itemList = (): HTMLElement[] => [...panel.querySelectorAll<HTMLElement>('a, button')];

  function focusCurrent(event: ToggleEvent): void {
    if (event.newState !== 'open') return;
    const list = itemList();
    (list.find((item) => item.matches('[aria-current], [aria-checked="true"]')) ?? list[0])?.focus();
  }

  function walk(event: KeyboardEvent): void {
    // A menu of choices is one stop. Closing puts focus on the button, and the browser moves on from there.
    if (event.key === 'Tab' && kind === 'choices') hide();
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
    hide();
  }
</script>

<button
  bind:this={button}
  {id}
  type="button"
  class={triggerClass}
  aria-label={label}
  aria-current={current ? 'true' : undefined}
  aria-haspopup={kind === 'choices' ? 'menu' : undefined}
  popovertarget={panelId}
  onfocusout={leave}
>
  {@render trigger()}
</button>
<!--
The panel names its own text color: a menu on a dark bar would otherwise inherit the bar's. It can hold focus, so a
press on its padding leaves the arrow keys and Escape working. A list taller than the space under the bar scrolls.
-->
<ul
  bind:this={panel}
  id={panelId}
  popover="auto"
  tabindex="-1"
  role={kind === 'choices' ? 'menu' : 'list'}
  aria-labelledby={id}
  class={[
    'dropdown dropdown-end menu max-h-[calc(100%-1.5rem)] min-w-48 flex-nowrap scroll-py-1.5 overflow-y-auto rounded-box bg-base-100 p-1.5 text-base-content supports-[position-area:bottom]:mt-4',
    panelClass
  ]}
  onbeforetoggle={focusButton}
  ontoggle={focusCurrent}
  onkeydown={walk}
  onfocusout={leave}
>
  {@render items(close)}
</ul>
