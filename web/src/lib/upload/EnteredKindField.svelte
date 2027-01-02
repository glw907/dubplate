<!--
@component
The kind of album that Unlisted music is, as one select after the year.
It shows Album until someone picks, and only a pick sets `kind`: an
album whose kind nobody gave is sent with none, which the server reads
as an album.
-->
<script lang="ts">
  import { ENTERED_KINDS, type EnteredKind } from '#lib/api/queue.js';
  import Field from '#lib/components/Field.svelte';
  import { ENTERED_KIND_LABELS, NAMES } from '#lib/copy/upload.js';

  interface Props {
    id: string;
    /** The kind picked, or undefined while nobody has. */
    kind?: EnteredKind;
    disabled?: boolean;
  }

  let { id, kind = $bindable(), disabled = false }: Props = $props();
</script>

<Field {id} label={NAMES.kind}>
  {#snippet control(describedBy)}
    <select {id} class="select w-full" bind:value={() => kind ?? 'album', (picked) => (kind = picked)} {disabled} aria-describedby={describedBy}>
      {#each ENTERED_KINDS as value (value)}
        <option {value}>{ENTERED_KIND_LABELS[value]}</option>
      {/each}
    </select>
  {/snippet}
</Field>
