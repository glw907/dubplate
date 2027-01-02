<!--
@component
The kind of album that Unlisted music is, as one select after the year.
It shows Album until someone picks, and reports a pick alone: an album
whose kind nobody gave is sent with none, which the server reads as an
album.
-->
<script lang="ts">
  import { isEnteredKind, type EnteredKind } from '#lib/api/queue.js';
  import Field from '#lib/components/Field.svelte';
  import { ENTERED_KIND_LABELS, NAMES } from '#lib/copy/upload.js';

  interface Props {
    id: string;
    /** The kind picked, or undefined while nobody has. */
    kind: EnteredKind | undefined;
    disabled?: boolean;
    onpick: (kind: EnteredKind) => void;
  }

  const { id, kind, disabled = false, onpick }: Props = $props();

  function pick(event: Event & { currentTarget: HTMLSelectElement }): void {
    const { value } = event.currentTarget;
    if (isEnteredKind(value)) onpick(value);
  }
</script>

<Field {id} label={NAMES.kind}>
  {#snippet control(describedBy)}
    <select {id} class="select w-full" value={kind ?? 'album'} onchange={pick} {disabled} aria-describedby={describedBy}>
      {#each Object.entries(ENTERED_KIND_LABELS) as [value, label] (value)}
        <option {value}>{label}</option>
      {/each}
    </select>
  {/snippet}
</Field>
