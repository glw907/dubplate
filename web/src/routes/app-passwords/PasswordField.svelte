<!--
@component
A new app password, shown once: the password as text in the recessed
field's look, joined to a copy control that reads "Copied" for two
seconds after a copy. It is text, not a form field, so no browser
saves it to restore a session, and it wraps rather than scrolls, so
a member typing it into a TV or car app reads it whole at 320px.
Where the browser refuses the clipboard, the press moves focus to the
text and selects it, so the member can copy it by hand.
-->
<script lang="ts">
  import { createCopyPress } from '#lib/components/copy-press.svelte.js';
  import { COPIED_VALUE, COPY_VALUE } from '#lib/copy/deck.js';

  interface Props {
    password: string;
    /** The app password's name, which the copy control's accessible name carries. */
    name: string;
  }

  let { password, name }: Props = $props();

  const press = createCopyPress();
  let text = $state<HTMLElement | null>(null);

  function copy(): Promise<void> {
    return press.copy(password, () => {
      if (text) {
        text.focus();
        window.getSelection()?.selectAllChildren(text);
      }
    });
  }
</script>

<!-- The button stretches with a wrapped password, so the pair stays one control. -->
<div class="join w-full items-stretch sm:w-auto">
  <!-- DaisyUI's field is a flex box that never wraps, so the password is its own shrinkable item. -->
  <code class="input join-item h-auto min-h-(--size) min-w-0 flex-1 py-2 font-mono text-[13px] sm:w-72"
    ><span bind:this={text} tabindex="-1" class="min-w-0 break-all whitespace-normal select-all">{password}</span></code
  >
  <!-- The name starts with the visible word, so a voice command that says "Copied" still finds it. -->
  <button type="button" class="btn join-item h-auto min-h-(--size)" onclick={() => void copy()}
    >{press.copied ? COPIED_VALUE : COPY_VALUE}<span class="sr-only">{` ${name}`}</span></button
  >
</div>
