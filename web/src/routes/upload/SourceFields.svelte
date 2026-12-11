<!--
@component
The source question for one answer set (the batch's, or one album's
own): the required choice group, then the store field after "Paid
download" or the note field after "Other", the follow-ons the October
design asks for. `name` keeps each group's radios and field ids apart.
-->
<script lang="ts">
  import ChoiceGroup from '#lib/components/ChoiceGroup.svelte';
  import { SOURCE } from '#lib/copy/upload.js';
  import type { SourceAnswer } from '#lib/upload/picked.svelte.js';
  import { SOURCE_CHOICES } from '#lib/upload/sources.js';

  interface Props {
    answer: SourceAnswer;
    name: string;
    error: string;
    /** The album an album's own question belongs to, named to screen readers. */
    context?: string;
    /** What is wrong with the store link, or empty. */
    storeError?: string;
  }

  let { answer, name, error, context = '', storeError = '' }: Props = $props();
</script>

<ChoiceGroup
  legend={SOURCE.question}
  {context}
  {name}
  choices={SOURCE_CHOICES}
  bind:value={answer.source}
  required
  hint={SOURCE.hint}
  {error}
>
  {#if answer.source === 'bought'}
    <label class="mt-1 flex flex-col gap-1" for={`${name}-store`}>
      <span class="font-semibold">{SOURCE.storeLabel} <span class="opacity-80">{SOURCE.optional}</span></span>
      <input
        id={`${name}-store`}
        class="input w-full sm:max-w-md"
        placeholder={SOURCE.storePlaceholder}
        inputmode="url"
        autocapitalize="off"
        spellcheck="false"
        bind:value={answer.storeURL}
        aria-invalid={storeError ? 'true' : undefined}
        aria-describedby={storeError ? `${name}-store-error` : undefined}
      />
    </label>
    {#if storeError}
      <p id={`${name}-store-error`} class="text-sm font-semibold whitespace-normal text-ink-error">{storeError}</p>
    {/if}
  {:else if answer.source === 'other'}
    <label class="mt-1 flex flex-col gap-1" for={`${name}-note`}>
      <span class="font-semibold">{SOURCE.noteLabel} <span class="opacity-80">{SOURCE.optional}</span></span>
      <input id={`${name}-note`} class="input w-full sm:max-w-md" bind:value={answer.note} />
    </label>
  {/if}
</ChoiceGroup>
