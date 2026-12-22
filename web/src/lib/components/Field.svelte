<!--
@component
One labelled field: the label, the control, and the note under it. The
note is the field's error when it has one and its hint otherwise, and it
sits outside the label, so the field's name is the label alone and the
note is its description. The control is a snippet that receives the
note's id as `describedBy`, or undefined while no note shows, and sets
its own `id`, `aria-invalid`, and attributes.

```svelte
<Field id="artist" label="Artist" {error}>
  {#snippet control(describedBy)}
    <input id="artist" class="input w-full" aria-describedby={describedBy} />
  {/snippet}
</Field>
```
-->
<script lang="ts">
  import type { Snippet } from 'svelte';

  interface Props {
    /** The control's id, which the label points at and the note's id extends. */
    id: string;
    label: string;
    /** A muted word after the label, such as "optional", or empty. */
    marker?: string;
    /** Hides the label from the `sm` breakpoint up, where a column head names the field. */
    hideLabel?: boolean;
    /** What the field wants, shown while there is no error. */
    hint?: string;
    /** What is wrong with the value, or empty. */
    error?: string;
    control: Snippet<[describedBy: string | undefined]>;
  }

  let { id, label, marker = '', hideLabel = false, hint = '', error = '', control }: Props = $props();

  const noteId = $derived(`${id}-note`);
  const describedBy = $derived(error || hint ? noteId : undefined);
</script>

<div class="flex flex-col gap-1">
  <label for={id} class={['font-semibold', hideLabel && 'sm:sr-only']}>
    {label}{#if marker}{' '}<span class="opacity-80">{marker}</span>{/if}
  </label>
  {@render control(describedBy)}
  {#if error}
    <p id={noteId} class="text-sm font-semibold whitespace-normal text-ink-error">{error}</p>
  {:else if hint}
    <p id={noteId} class="text-sm whitespace-normal opacity-80">{hint}</p>
  {/if}
</div>
