<!--
@component
A share's tracks, typeset like a sleeve's back cover (the identity
spec's "Component layer"): the track number, the title, a dotted
leader, and the length. A screen reader hears "Track" before the number
and "Duration" before the length. A track by someone other than the
share's artist names them under its title.

When `playable` is set, each track carries its own player, which asks
for nothing until the listener presses play, or the not-ready line for
a track whose copies the server has not made yet. Starting one player
pauses any other, so two tracks never play over each other. A paused
share lists its tracks with no players.
-->
<script lang="ts">
  import { audioURL, type ShareTrack } from '#lib/api/share.js';
  import { DURATION_LABEL, TRACK_LABEL, TRACK_NOT_READY } from '#lib/copy/playback.js';
  import { formatDuration } from './duration.js';

  interface Props {
    tracks: ShareTrack[];
    /** The share's own artist, which a track's artist line is left out for. */
    artist: string;
    /** The share's token, which every player's address carries. */
    token: string;
    /** Whether each track gets a player. */
    playable: boolean;
    /** Whether the players take the MP3 copy rather than the Opus one. */
    mp3: boolean;
    /** The id of the heading that names the list. */
    labelledBy: string;
  }

  let { tracks, artist, token, playable, mp3, labelledBy }: Props = $props();

  // An album on more than one disc numbers its tracks disc by disc, so a
  // number alone would repeat; each then reads as disc-track.
  const discs = $derived(new Set(tracks.map((t) => t.disc)).size > 1);

  /** A track's number as the sleeve prints it, its place in the list standing in for a missing one. */
  function numberOf(t: ShareTrack, i: number): string {
    const n = t.track || i + 1;
    return discs ? `${t.disc}-${n}` : String(n);
  }

  // The player that last started; nothing on the page reads it.
  let current: HTMLAudioElement | null = null;

  /** Pauses the player that was playing, when `playing` is another one. */
  function pauseOthers(playing: HTMLAudioElement): void {
    if (current !== null && current !== playing) current.pause();
    current = playing;
  }
</script>

<!-- `role="list"` keeps the list a list to WebKit, which drops it once its markers are gone. -->
<ol class={['tracklist', discs && 'discs']} role="list" aria-labelledby={labelledBy}>
  <!-- Unkeyed: a share is read whole and never reordered, and a key would throw on a repeated id. -->
  {#each tracks as t, i}
    <li>
      <span class="list-number"><span class="sr-only">{TRACK_LABEL} </span>{numberOf(t, i)}</span>
      <span class="title" id={`track-${i}`}>{t.title}</span>
      <span class="leader" aria-hidden="true"></span>
      <span class="mono-data"><span class="sr-only">{DURATION_LABEL} </span>{formatDuration(t.duration)}</span>
      {#if t.artist !== '' && t.artist !== artist}
        <p class="byline text-sm">{t.artist}</p>
      {/if}
      {#if playable}
        <div class="player">
          {#if t.ready}
            <audio
              controls
              preload="none"
              src={audioURL(token, t.id, mp3)}
              aria-labelledby={`track-${i}`}
              onplay={(e) => pauseOthers(e.currentTarget)}
            ></audio>
          {:else}
            <p class="text-sm">{TRACK_NOT_READY}</p>
          {/if}
        </div>
      {/if}
    </li>
  {/each}
</ol>

<style>
  .tracklist {
    list-style: none;
    padding: 0;
  }
  .tracklist li {
    display: grid;
    /* The title takes what it needs and wraps before the leader shrinks under its floor. */
    grid-template-columns: var(--number-column, 3ch) minmax(0, max-content) minmax(1.5rem, 1fr) auto;
    column-gap: 0.5rem;
    align-items: baseline;
    padding-block: 0.5rem;
  }
  /* Room for a disc-track number such as 2-10. */
  .discs {
    --number-column: 5ch;
  }
  .title {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .leader {
    border-bottom: 2px dotted currentColor;
    opacity: 0.5;
  }
  .byline {
    grid-column: 2 / -1;
  }
  .player {
    grid-column: 2 / -1;
    margin-top: 0.5rem;
  }
  .player audio {
    display: block;
    width: 100%;
  }
</style>
