<!--
@component
The listening volume page, for an admin: how much audio each member's
app passwords and shared links sent in the last 24 hours, as bytes and
tracks, and the week's streams as one total for everyone. No row names
a track, an album, or a time of day (ruling 5). Beneath the table is the
one setting the page owns: how many tracks in a day a member streams
before the admins hear of it (`DUBPLATE_VOLUME_NOTICE_FLOOR`).

The rows and the setting are read together through the admin-list
controller (`#lib/admin/admin-list.svelte.ts`), and `AdminPage`
renders each status but `ok`. Each read tells the header whether this
browser's member is an admin (`SiteHeader`'s `noteAdmin`). The field
keeps what the admin typed across a refused save.
-->
<script lang="ts">
  import { resolve } from '$app/paths';
  import { servedVolume, type VolumeRow } from '#lib/api/volume.js';
  import { listSettings, setSetting } from '#lib/api/v1.js';
  import type { Result } from '#lib/api/request.js';
  import { createAdminList } from '#lib/admin/admin-list.svelte.js';
  import AdminPage from '#lib/components/AdminPage.svelte';
  import { noteAdmin } from '#lib/components/SiteHeader.svelte';
  import WriteNotice from '#lib/components/WriteNotice.svelte';
  import { failureText } from '#lib/feedback.js';
  import { ENVIRONMENT_ONLY_LINE, SETTING_APPLY, SETTING_INVALID_VALUE, SETTING_SAVE, environmentValueLine } from '#lib/copy/deck.js';
  import {
    MEMBERS_APP_PASSWORDS_TITLE,
    LISTENING_VOLUME_TITLE,
    SAVED,
    SHARED_LINK,
    VOLUME_COLUMNS,
    VOLUME_EMPTY,
    VOLUME_NOTICE_LABEL,
    weekStreamsLine
  } from '#lib/copy/playback.js';
  import { sizeOf } from './size.js';

  const FLOOR_KEY = 'DUBPLATE_VOLUME_NOTICE_FLOOR';
  const FLOOR_ID = 'volume-notice-floor';
  const OUTCOME_ID = 'volume-outcome';

  let weekStreams = $state(0);
  // The floor in force, as the last read found it, and what the field
  // holds: null for an empty field, which the field's `required` keeps
  // from a save.
  let floor = $state<number | null>(null);
  let draft = $state<number | null>(null);
  // Not null when the server's environment file sets the floor, which only
  // that file changes: its value, or undefined when the answer carries none.
  let environmentValue = $state<string | undefined | null>(null);
  let refused = $state(false);
  const counts = new Intl.NumberFormat();

  async function read(): Promise<Result<VolumeRow[]>> {
    const [volume, settings] = await Promise.all([servedVolume(), listSettings()]);
    if (volume.kind !== 'ok') {
      if (volume.kind === 'refused' && volume.code === 'forbidden') noteAdmin(false);
      return volume;
    }
    if (settings.kind !== 'ok') return settings;
    noteAdmin(true);
    weekStreams = volume.value.weekStreams;
    const setting = settings.value.find((s) => s.key === FLOOR_KEY);
    environmentValue = setting?.source === 'environment' ? setting.value : null;
    const stored = setting?.value !== undefined && /^\d+$/.test(setting.value) ? Number(setting.value) : null;
    // The field follows the stored value until the admin edits it.
    if (draft === floor) draft = stored;
    floor = stored;
    return { kind: 'ok', value: volume.value.rows };
  }

  const list = createAdminList(read);

  function save(event: SubmitEvent): void {
    event.preventDefault();
    if (draft === null) return;
    refused = false;
    const value = String(draft);
    const again = (): Promise<void> =>
      list.write({
        call: () => setSetting(FLOOR_KEY, value),
        done: (write) => `${SAVED} ${SETTING_APPLY[write.apply]}`,
        again,
        // As on the server settings page: a refusal with no detail is a value the key does not take.
        wording: (failure) =>
          failure.kind === 'refused' && failure.code === 'invalid_request' && !failure.detail ? SETTING_INVALID_VALUE : failureText(failure),
        refused: (failure) => {
          refused = failure.kind === 'refused' && failure.code === 'invalid_request';
        }
      });
    void again();
  }
</script>

<AdminPage title={LISTENING_VOLUME_TITLE} {list}>
  <p><a href={resolve('app-passwords/admin')} class="link link-primary inline-flex min-h-11 items-center">{MEMBERS_APP_PASSWORDS_TITLE}</a></p>

  <p class="font-semibold">{weekStreamsLine(weekStreams)}</p>

  {#if list.entries.length === 0}
    <p id="volume-empty">{VOLUME_EMPTY}</p>
  {:else}
    <!-- The region scrolls sideways on a narrow screen, so it takes focus for the keyboard. -->
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div
      id="volume-rows"
      class="table-frame wide-region overflow-x-auto rounded-box border-2 bg-base-100"
      role="region"
      aria-label={LISTENING_VOLUME_TITLE}
      tabindex="0"
    >
      <table class="table">
        <!-- Full ink: the table's own 60% head color measures 4.23:1 on the day page. -->
        <thead class="text-base-content">
          <tr>
            <th scope="col">{VOLUME_COLUMNS.member}</th>
            <th scope="col">{VOLUME_COLUMNS.source}</th>
            <th scope="col" class="text-end">{VOLUME_COLUMNS.sent}</th>
            <th scope="col" class="text-end">{VOLUME_COLUMNS.tracks}</th>
          </tr>
        </thead>
        <tbody>
          {#each list.entries as row (row.appPasswordId ?? row.shareId)}
            <tr>
              <th scope="row" class="font-medium">{row.displayName}</th>
              <td class="break-words">{row.shareId === null ? row.appPasswordName : SHARED_LINK}</td>
              <td class="font-mono text-xs text-end whitespace-nowrap">{sizeOf(row.bytes)}</td>
              <td class="font-mono text-xs text-end">{counts.format(row.tracks)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}

  {#if environmentValue !== null}
    <div class="flow [--flow-space:.25rem]">
      <p class="font-semibold">{VOLUME_NOTICE_LABEL}</p>
      <p class="text-sm">{environmentValue !== undefined ? environmentValueLine(environmentValue) : ENVIRONMENT_ONLY_LINE}</p>
    </div>
  {:else}
  <form class="flow" onsubmit={save}>
    <div class="fieldset">
      <label class="label whitespace-normal" for={FLOOR_ID}>{VOLUME_NOTICE_LABEL}</label>
      <div class="flex flex-wrap items-center gap-2">
        <input
          id={FLOOR_ID}
          name="floor"
          type="number"
          inputmode="numeric"
          min="1"
          max="1000000"
          step="1"
          required
          class={['input w-36', refused && 'input-error']}
          aria-invalid={refused || undefined}
          aria-describedby={refused ? OUTCOME_ID : undefined}
          oninput={() => (refused = false)}
          bind:value={draft}
        />
        <button type="submit" class="btn btn-primary" aria-disabled={list.busy || undefined}>{SETTING_SAVE}</button>
      </div>
    </div>
  </form>
  {/if}

  <WriteNotice notice={list.notice} id={OUTCOME_ID} />
</AdminPage>

<style>
  /* The framed object rule the component layer gives a card or a list:
     the keyline border and the printed 3px shadow. */
  .table-frame {
    border-color: var(--keyline-base);
    box-shadow: 3px 3px 0 0 color-mix(in oklab, var(--shadow-color) var(--shadow-strength-card), transparent);
  }

  /* Four columns run past the 40rem measure. From 48rem the table
     widens past it, centered on the page, and narrower screens scroll it. */
  @media (min-width: 48rem) {
    .wide-region {
      --wide: min(48rem, 100vw - 4rem);
      width: var(--wide);
      margin-inline: calc((100% - var(--wide)) / 2);
    }
  }
</style>
