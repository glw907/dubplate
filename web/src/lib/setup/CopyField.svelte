<!--
@component
A value the admin types on another service's screen: a read-only field
joined to a copy control, which reads "Copied" for two seconds after a
copy. Where the browser refuses the clipboard, the press selects the
field's text instead, so the admin can copy it by hand.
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

  let copied = $state(false);
  let field = $state<HTMLInputElement | null>(null);

  $effect(() => {
    if (!copied) return;
    const timer = setTimeout(() => (copied = false), COPIED_MS);
    return () => clearTimeout(timer);
  });

  async function copy(): Promise<void> {
    try {
      await navigator.clipboard.writeText(value);
    } catch {
      field?.select();
      return;
    }
    copied = true;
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
  <button type="button" class="btn join-item" aria-label="{COPY_VALUE} {label}" onclick={() => void copy()}
    >{copied ? COPIED_VALUE : COPY_VALUE}</button
  >
</div>
