<!--
@component
One question with one answer, drawn as one frame (the visual identity
spec's level tier): DaisyUI's `fieldset` layout with its legend line
asking the question, then one row per answer, each a label around a
native radio. The question is one named radio group, never a fieldset
wrapped around a radio group, so a screen reader names it once.
The radios stay in the page, each laid over its whole answer at zero
opacity, so the browser keeps the group's single tab stop, its arrow
keys, and its required check, and a radio's own box is the answer's
full tap target; the label carries the focus ring and the chosen state. `value` is bindable
and holds the chosen answer's value, or `undefined` before a choice.

An `error` renders between the legend and the answers, GOV.UK's place
for it, and a `hint` after them. The radio group and each radio carry
both lines as their description, so the error is read wherever focus
lands, and the group carries an error as `aria-invalid`: ARIA gives that
state to the radio group, never the radio. `children` renders last, for
a follow-on field that belongs to the same question.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import Icon from './Icon.svelte';
  import type { IconName } from '#lib/icons.js';

  /** One answer: what the form submits, what it says, and its icon. */
  export interface Choice {
    value: string;
    label: string;
    icon: IconName;
  }

  interface Props {
    /** The question, read as the group's accessible name. */
    legend: string;
    /** The form field name every radio shares; unique on the page. */
    name: string;
    choices: Choice[];
    value?: string;
    required?: boolean;
    disabled?: boolean;
    /** What the question is about, added to its name for screen readers alone, where one page asks it more than once. */
    context?: string;
    /** Why the answer is wanted, shown under the answers. */
    hint?: string;
    /** What is wrong with the answer, or empty when nothing is. */
    error?: string;
    children?: Snippet;
  }

  let {
    legend,
    name,
    choices,
    value = $bindable(),
    required = false,
    disabled = false,
    context = '',
    hint = '',
    error = '',
    children
  }: Props = $props();

  const legendId = $derived(`${name}-legend`);
  const hintId = $derived(`${name}-hint`);
  const errorId = $derived(`${name}-error`);
  const describedBy = $derived([error ? errorId : '', hint ? hintId : ''].filter(Boolean).join(' ') || undefined);
</script>

<div class="fieldset min-w-0 gap-2 p-0 text-sm">
  <p id={legendId} class="fieldset-legend">{legend}{#if context}<span class="sr-only">: {context}</span>{/if}</p>
  {#if error}
    <p id={errorId} class="text-sm font-semibold whitespace-normal text-ink-error">{error}</p>
  {/if}
  <div
    class="choice-group"
    role="radiogroup"
    aria-labelledby={legendId}
    aria-describedby={describedBy}
    aria-invalid={error ? 'true' : undefined}
    aria-required={required ? 'true' : undefined}
  >
    {#each choices as choice (choice.value)}
      <label class="choice">
        <input
          type="radio"
          class="absolute inset-0 m-0 size-full cursor-pointer appearance-none opacity-0 disabled:cursor-not-allowed"
          {name}
          value={choice.value}
          {required}
          {disabled}
          aria-describedby={describedBy}
          bind:group={value}
        />
        <Icon name={choice.icon} size={18} />
        <span>{choice.label}</span>
        <span class="choice-check"><Icon name="check" size={18} /></span>
      </label>
    {/each}
  </div>
  {#if hint}
    <p id={hintId} class="text-sm whitespace-normal opacity-80">{hint}</p>
  {/if}
  {@render children?.()}
</div>
