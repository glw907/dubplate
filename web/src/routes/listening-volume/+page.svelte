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
  import { SETTING_APPLY, SETTING_INVALID_VALUE, SETTING_SAVE } from '#lib/copy/deck.js';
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
  // The floor in force, as the last read found it, and what the field holds.
  let floor = $state('');
  let draft = $state('');
  let refused = $state(false);

  async function read(): Promise<Result<VolumeRow[]>> {
    const [volume, settings] = await Promise.all([servedVolume(), listSettings()]);
    if (volume.kind !== 'ok') {
      if (volume.kind === 'refused' && volume.code === 'forbidden') noteAdmin(false);
      return volume;
    }
    if (settings.kind !== 'ok') return settings;
    noteAdmin(true);
    weekStreams = volume.value.weekStreams;
    const stored = settings.value.find((s) => s.key === FLOOR_KEY)?.value ?? '';
    // The field follows the stored value until the admin edits it.
    if (draft === floor) draft = stored;
    floor = stored;
    return { kind: 'ok', value: volume.value.rows };
  }

  const list = createAdminList(read);

  function save(event: SubmitEvent): void {
    event.preventDefault();
    refused = false;
    const value = draft.trim();
    const again = (): Promise<void> =>
      list.write({
        call: () => setSetting(FLOOR_KEY, value),
        done: (write) => `${SAVED} ${SETTING_APPLY[write.apply]}`,
        again,
        wording: (failure) => (failure.kind === 'refused' && failure.code === 'invalid_request' ? SETTING_INVALID_VALUE : failureText(failure)),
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
    <div id="volume-rows" class="overflow-x-auto rounded-box border-2 border-base-content bg-base-100" role="region" aria-label={LISTENING_VOLUME_TITLE} tabindex="0">
      <table class="table">
        <thead>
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
              <td class="font-mono text-sm text-end whitespace-nowrap">{sizeOf(row.bytes)}</td>
              <td class="font-mono text-sm text-end">{row.tracks}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}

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
          bind:value={() => draft, (v) => (draft = v === null || v === undefined ? '' : String(v))}
        />
        <button type="submit" class="btn" aria-disabled={list.busy || undefined}>{SETTING_SAVE}</button>
      </div>
    </div>
  </form>

  <WriteNotice notice={list.notice} id={OUTCOME_ID} />
</AdminPage>
