<!--
@component
One labelled field: the label, the control, and the note under it. The
note is the field's error when it has one and its hint otherwise, and it
sits outside the label, so the field's name is the label alone and the
note is its description. With `notesFirst` the hint and the error both
show, over the control, for a field tall enough to put a note under it
out of sight. With `hintFirst` only the hint goes over the control, and
stays there when an error shows under it. The control is a snippet that receives the
id of each note shown as `describedBy`, or undefined while no note shows, and sets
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
    /** What the field belongs to, such as an album's title: read after the label by a screen reader and shown to no one else. */
    object?: string;
    /** Hides the label from the `sm` breakpoint up, where a column head names the field. */
    hideLabel?: boolean;
    /** Puts the notes between the label and the control, the hint staying when there is an error. */
    notesFirst?: boolean;
    /** Puts the hint between the label and the control, where it stays when an error shows under the control. */
    hintFirst?: boolean;
    /** What the field wants, shown while there is no error. */
    hint?: string;
    /** What is wrong with the value, or empty. */
    error?: string;
    control: Snippet<[describedBy: string | undefined]>;
  }

  let { id, label, marker = '', object = '', hideLabel = false, notesFirst = false, hintFirst = false, hint = '', error = '', control }: Props = $props();

  const noteId = $derived(`${id}-note`);
  const errorId = $derived(`${id}-error`);
  const hintShown = $derived(hint !== '' && (notesFirst || hintFirst || error === ''));
  const describedBy = $derived([error && errorId, hintShown && noteId].filter(Boolean).join(' ') || undefined);
</script>

{#snippet hintLine()}
  {#if hintShown}
    <p id={noteId} class="text-sm break-words whitespace-normal opacity-80">{hint}</p>
  {/if}
{/snippet}

{#snippet errorLine()}
  {#if error}
    <p id={errorId} class="text-sm font-semibold break-words whitespace-normal text-ink-error">{error}</p>
  {/if}
{/snippet}

<div class={['flex flex-col', notesFirst ? 'gap-2' : 'gap-1']}>
  <label for={id} class={['font-semibold', hideLabel && 'sm:sr-only']}>
    {label}{#if marker}{' '}<span class="opacity-80">{marker}</span>{/if}{#if object}<span class="sr-only">{` ${object}`}</span>{/if}
  </label>
  {#if notesFirst || hintFirst}{@render hintLine()}{/if}
  {#if notesFirst}{@render errorLine()}{/if}
  {@render control(describedBy)}
  {#if !notesFirst && !hintFirst}{@render hintLine()}{/if}
  {#if !notesFirst}{@render errorLine()}{/if}
</div>
