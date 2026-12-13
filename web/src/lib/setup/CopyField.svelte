<!--
@component
A value the admin types on another service's screen: a read-only field
joined to a copy control, which reads "Copied" for two seconds after a
copy. Where the browser refuses the clipboard, the press focuses and
selects the field's text instead, so the admin can copy it by hand.
-->
<script lang="ts">
  import { announce } from '#lib/announcer.svelte.js';
  import { COPIED_VALUE, COPY_VALUE } from '#lib/copy/setup.js';

  interface Props {
    value: string;
    /** What the value is, which the field's and the control's accessible names carry. */
    label: string;
  }

  let { value, label }: Props = $props();

  const COPIED_MS = 2_000;

  // Each copy stamps a new press, so a second copy within two seconds
  // restarts the "Copied" timer rather than inheriting the first one's.
  let press = $state(0);
  const copied = $derived(press > 0);
  let field = $state<HTMLInputElement | null>(null);

  $effect(() => {
    if (press === 0) return;
    const timer = setTimeout(() => (press = 0), COPIED_MS);
    return () => clearTimeout(timer);
  });

  async function copy(): Promise<void> {
    try {
      await navigator.clipboard.writeText(value);
    } catch {
      field?.focus();
      field?.select();
      return;
    }
    press += 1;
    announce(COPIED_VALUE, 'polite');
  }
</script>

<div class="join w-full sm:w-auto">
  <input
    bind:this={field}
    readonly
    class="input join-item min-w-0 flex-1 font-mono text-[13px] sm:w-72"
    {value}
    aria-label={label}
  />
  <!-- The name starts with the visible word, so a voice command that says "Copied" still finds it. -->
  <button type="button" class="btn join-item" onclick={() => void copy()}
    >{copied ? COPIED_VALUE : COPY_VALUE}<span class="sr-only">{` ${label}`}</span></button
  >
</div>
