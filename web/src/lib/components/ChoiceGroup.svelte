<!--
@component
One question with one answer, or with any number of them, drawn as one frame (the visual identity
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
state to the radio group, never the radio. An answer's own
`description` is read with its radio, after those lines. `children` renders last, for
a follow-on field that belongs to the same question.

With `multiple` any number of answers may be chosen, none included, and
`chosen` holds their values in the choices' order. Each answer then leads
with a visible native checkbox, takes the tint without the chosen rule,
and flows into two columns where both fit. The hint comes before the
answers, since it says what choosing one does.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import Icon from './Icon.svelte';
  import type { IconName } from '#lib/icons.js';

  /** One answer: what the form submits, what it says, and its icon, which a `multiple` group's checkbox replaces. */
  export interface Choice {
    value: string;
    label: string;
    icon?: IconName;
    /** What choosing it means, under its label. A `multiple` group draws none. */
    description?: string;
  }

  /** One answer is asked for, or with `multiple` any number of them. */
  type Answer =
    | {
        multiple?: false;
        /** The chosen answer's value. */
        value?: string;
        required?: boolean;
        chosen?: never;
      }
    | {
        multiple: true;
        /** The chosen answers' values. */
        chosen?: string[];
        value?: never;
        required?: never;
      };

  type Props = Answer & {
    /** The question, read as the group's accessible name. */
    legend: string;
    /** The form field name every answer shares; unique on the page. */
    name: string;
    choices: Choice[];
    disabled?: boolean;
    /** What the question is about, added to its name for screen readers alone, where one page asks it more than once. */
    context?: string;
    /** Why the answer is wanted, shown under the answers, or over them in a `multiple` group. */
    hint?: string;
    /** What is wrong with the answer, or empty when nothing is. */
    error?: string;
    children?: Snippet;
  };

  let {
    legend,
    name,
    choices,
    value = $bindable(),
    multiple = false,
    chosen = $bindable([]),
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

  const descriptionId = (choice: Choice): string => `${name}-${choice.value}-description`;
</script>

{#snippet hintLine()}
  {#if hint}
    <p id={hintId} class="text-sm whitespace-normal opacity-80">{hint}</p>
  {/if}
{/snippet}

<div class="fieldset min-w-0 gap-2 p-0 text-sm">
  <p id={legendId} class={['fieldset-legend', multiple && 'mb-0 min-w-0 py-0 leading-normal wrap-anywhere']}>{legend}{#if context}<span class="sr-only">: {context}</span>{/if}</p>
  {#if error}
    <p id={errorId} class="text-sm font-semibold whitespace-normal text-ink-error">{error}</p>
  {/if}
  {#if multiple}
    {@render hintLine()}
    <div class="choice-group choice-many" role="group" aria-labelledby={legendId} aria-describedby={describedBy}>
      <div class="choice-grid">
        {#each choices as choice (choice.value)}
          <label class="choice">
            <input type="checkbox" class="checkbox" {name} value={choice.value} {disabled} bind:group={chosen} />
            <span class="min-w-0 py-1 break-words">{choice.label}</span>
          </label>
        {/each}
      </div>
    </div>
  {:else}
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
            aria-labelledby={choice.description ? `${descriptionId(choice)}-label` : undefined}
            aria-describedby={choice.description ? [describedBy, descriptionId(choice)].filter(Boolean).join(' ') : describedBy}
            bind:group={value}
          />
          {#if choice.icon}<Icon name={choice.icon} size={18} />{/if}
          {#if choice.description}
            <span class="min-w-0 flex-1 py-2 leading-normal">
              <span id={`${descriptionId(choice)}-label`} class="block font-semibold">{choice.label}</span>
              <span id={descriptionId(choice)} class="block font-normal text-base-content/80 text-pretty">{choice.description}</span>
            </span>
          {:else}
            <span>{choice.label}</span>
          {/if}
          <span class="choice-check"><Icon name="check" size={18} /></span>
        </label>
      {/each}
    </div>
    {@render hintLine()}
  {/if}
  {@render children?.()}
</div>
