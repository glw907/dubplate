<!--
@component
One playlist a member may edit: its covers, its name, how long it is, and
who can edit it. `action` is the row's one control, and `panel` what it
opened.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { pictureURL } from '#lib/api/pictures.js';
  import type { Playlist } from '#lib/api/playlists.js';
  import ListRow from '#lib/components/ListRow.svelte';
  import Thumb from '#lib/components/Thumb.svelte';
  import { MEMBER_STATE } from '#lib/copy/memberstate.js';
  import { lengthOf } from './length.js';

  interface Props {
    playlist: Playlist;
    /** The line that says who can edit the playlist. */
    access: string;
    action: Snippet;
    panel?: Snippet;
    panelId?: string;
  }

  let { playlist, access, action, panel, panelId }: Props = $props();
</script>

<ListRow dense leadWidth="3.5rem" {action} {panel} {panelId}>
  {#snippet lead()}
    <Thumb src={playlist.coverHashes.map(pictureURL)} size="lg" />
  {/snippet}
  {#snippet children()}
    <p class="leading-snug font-semibold break-words">{playlist.name}</p>
    <p class="mt-0.5 text-sm tabular-nums opacity-80">{MEMBER_STATE.pl_meta(playlist.songCount, lengthOf(playlist.duration))}</p>
    <p class="mt-0.5 text-sm break-words">{access}</p>
  {/snippet}
</ListRow>
