<!--
@component
One question with one answer, drawn as one frame (the visual identity
spec's level tier): a DaisyUI `fieldset` whose `legend` asks the
question, then one row per answer, each a label around a native radio.
The radios stay in the page, visually hidden, so the browser keeps the
group's single tab stop, its arrow keys, and its required check; the
label carries the focus ring and the chosen state. `value` is bindable
and holds the chosen answer's value, or `undefined` before a choice.
-->
<script lang="ts">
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
  }

  let { legend, name, choices, value = $bindable(), required = false, disabled = false }: Props = $props();
</script>

<fieldset class="fieldset" {disabled}>
  <legend class="fieldset-legend">{legend}</legend>
  <div class="choice-group">
    {#each choices as choice (choice.value)}
      <label class="choice">
        <input type="radio" class="sr-only" {name} value={choice.value} {required} bind:group={value} />
        <Icon name={choice.icon} size={18} />
        <span>{choice.label}</span>
        <span class="choice-check"><Icon name="check" size={18} /></span>
      </label>
    {/each}
  </div>
</fieldset>
