<!--
@component
The server settings page: every key the server registers, with its
description, its sensitivity, and when a change to it takes effect. A key the
store holds is a field the admin edits and resets. A key only the
server's environment file sets, or one the environment file sets to a
value, is listed beneath with no control, since only that file changes
it. A yes-or-no key is a switch, and turning it saves the new value at
once, as a switch promises; a refused save leaves it where the admin put
it, as a refused field keeps its edit. A restart-applied key names its stored value as the one the next
start applies.

The list and every write go through the admin-list controller
(`#lib/admin/admin-list.svelte.ts`), and `AdminPage` renders each
status but `ok`. A write the server refuses for want of a recent
sign-in keeps the edit in its field and offers a sign-in link that opens
in a new tab, so the edit survives in this one, and a control to retry it.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import { listSettings, resetSetting, setSetting, type Setting, type SettingWrite } from '#lib/api/v1.js';
  import type { Failure, Result } from '#lib/api/request.js';
  import { createAdminList } from '#lib/admin/admin-list.svelte.js';
  import AdminPage from '#lib/components/AdminPage.svelte';
  import WriteNotice from '#lib/components/WriteNotice.svelte';
  import { failureText } from '#lib/feedback.js';
  import {
    ENVIRONMENT_ONLY_LINE,
    SETTINGS_EDITABLE_HEADING,
    SETTINGS_ENVIRONMENT_HEADING,
    SETTINGS_INTRO,
    SETTING_APPLY,
    SETTING_INVALID_VALUE,
    SETTING_SENSITIVITIES,
    SETTING_RESET,
    SETTING_SAVE,
    SETTING_SOURCES,
    TITLES,
    environmentValueLine,
    nextStartLine,
    resetSettingLabel,
    saveSettingLabel,
    settingResetLine,
    settingSavedLine
  } from '#lib/copy/deck.js';

  const OUTCOME_ID = 'settings-outcome';

  // What the admin has typed into each field, by key, kept across a
  // refused write so the edit survives a sign-in.
  let drafts = $state<Record<string, string>>({});
  // The key the last refusal of a value named, so its field carries the invalid state.
  let refusedKey = $state<string | null>(null);

  const list = createAdminList(listSettings, takeDrafts);

  /** A key the store holds and the environment file does not set: a field to edit. */
  function isEditable(setting: Setting): boolean {
    return setting.home === 'store' && setting.source !== 'environment';
  }

  const editable = $derived(list.entries.filter(isEditable));
  const environmental = $derived(list.entries.filter((setting) => !isEditable(setting)));

  function fieldId(key: string): string {
    return `setting-${key}`;
  }

  /**
   * Seeds each field from its stored value. After a write, a field the
   * admin has typed into since it last held the stored value keeps the edit.
   */
  function takeDrafts(next: Setting[], prior: Setting[], afterWrite: boolean): void {
    const held = new Map(prior.map((setting) => [setting.key, setting.value]));
    const seeded: Record<string, string> = {};
    for (const setting of next) {
      if (setting.value === undefined) continue;
      const edited = afterWrite && Object.hasOwn(drafts, setting.key) && drafts[setting.key] !== held.get(setting.key);
      seeded[setting.key] = edited ? drafts[setting.key] : setting.value;
    }
    drafts = seeded;
  }

  // Only a refusal of the value itself names the field: a network or
  // server failure says nothing about what was typed.
  function refusesValue(failure: Failure): boolean {
    return failure.kind === 'refused' && (failure.code === 'invalid_request' || failure.detail === 'environment_sets');
  }

  // A value the server cannot parse answers `invalid_request` with no
  // detail, which the shared line blames on the page, so this page words it.
  function refusalWording(failure: Failure): string {
    return failure.kind === 'refused' && failure.code === 'invalid_request' && failure.detail === ''
      ? SETTING_INVALID_VALUE
      : failureText(failure);
  }

  async function writeSetting(
    key: string,
    call: () => Promise<Result<SettingWrite>>,
    done: (key: string, apply: string) => string,
    again: () => Promise<void>
  ): Promise<void> {
    refusedKey = null;
    await list.write({
      call,
      done: (written) => done(key, SETTING_APPLY[written.apply]),
      again,
      wording: refusalWording,
      // The alert sits above the list, far from the field a long page
      // puts under the pointer, so the refused field takes the focus.
      refused: async (failure) => {
        if (!refusesValue(failure)) return;
        refusedKey = key;
        await tick();
        document.getElementById(fieldId(key))?.focus();
      },
      succeeded: async () => {
        // The field just written shows what the server now holds, an edit
        // or not. A failed re-read leaves the list stale, so the field
        // keeps its draft rather than the value the write replaced.
        const written = list.entries.find((setting) => setting.key === key);
        if (!list.refreshFailed && written?.value !== undefined) drafts[key] = written.value;
        // A control that removed itself (the retry button, or a Reset
        // whose row is back at its default) leaves focus on the body:
        // the key's field takes it instead.
        await tick();
        if (document.activeElement === document.body || document.activeElement === null) {
          document.getElementById(fieldId(key))?.focus();
        }
      }
    });
  }

  async function save(key: string): Promise<void> {
    await writeSetting(key, () => setSetting(key, drafts[key] ?? ''), settingSavedLine, () => save(key));
  }

  // A turn while a write is out would start a second one; the switch
  // stays focusable (aria-disabled), so the click itself is refused.
  function flip(event: Event & { currentTarget: HTMLInputElement }, key: string): void {
    if (list.busy) {
      event.preventDefault();
      return;
    }
    drafts[key] = String(event.currentTarget.checked);
    void save(key);
  }

  async function reset(key: string): Promise<void> {
    await writeSetting(key, () => resetSetting(key), settingResetLine, () => reset(key));
  }

  /**
   * When a change takes effect. A restart-applied key with a stored
   * value names it as the one the next start applies; with no stored
   * value, only the mode is true.
   */
  function applyLine(setting: Setting): string {
    if (setting.apply === 'restart' && setting.value !== undefined && setting.source !== 'default') return nextStartLine(setting.value);
    return SETTING_APPLY[setting.apply];
  }

  // `SETTING_SOURCES` has no line for `environment`, which never reaches an editable row.
  function sourceLine(setting: Setting): string {
    return setting.source !== undefined && Object.hasOwn(SETTING_SOURCES, setting.source)
      ? SETTING_SOURCES[setting.source as keyof typeof SETTING_SOURCES]
      : '';
  }

  function describedBy(key: string): string {
    const id = fieldId(key);
    return refusedKey === key ? `${id}-desc ${id}-apply ${OUTCOME_ID}` : `${id}-desc ${id}-apply`;
  }
</script>

{#snippet resetButton(setting: Setting)}
  {#if setting.source === 'admin'}
    <button
      type="button"
      class="btn"
      aria-label={resetSettingLabel(setting.key)}
      aria-disabled={list.busy || undefined}
      onclick={() => void reset(setting.key)}>{SETTING_RESET}</button
    >
  {/if}
{/snippet}

<AdminPage title={TITLES.serverSettings} {list}>
  <p>{SETTINGS_INTRO}</p>

  <WriteNotice notice={list.notice} id={OUTCOME_ID} />

  <h2 class="display text-2xl">{SETTINGS_EDITABLE_HEADING}</h2>
  <ul id="settings-editable" class="list" role="list">
    {#each editable as setting (setting.key)}
      <li class="list-row">
        <div class="list-col-grow flow">
          <div class="flex flex-wrap items-center gap-2">
            <label class="font-mono text-xs font-medium" for={fieldId(setting.key)}>{setting.key}</label>
            <span class="badge">{SETTING_SENSITIVITIES[setting.sensitivity]}</span>
          </div>
          <p id="{fieldId(setting.key)}-desc" class="first-letter:uppercase">{setting.description}</p>
          <p id="{fieldId(setting.key)}-apply" class="text-sm">
            {sourceLine(setting)} {applyLine(setting)}
          </p>
        </div>
        {#if setting.kind === 'bool'}
          <div class="list-col-wrap flex flex-wrap items-center gap-2">
            <!-- The wrapping label gives the 24px toggle a 44px target, as the covers page's switches have. -->
            <label class="grid min-h-11 min-w-12 cursor-pointer place-items-center">
              <input
                id={fieldId(setting.key)}
                name={setting.key}
                type="checkbox"
                role="switch"
                class={['toggle', refusedKey === setting.key ? 'toggle-error [--input-color:var(--color-error)]' : 'toggle-primary']}
                checked={drafts[setting.key] === 'true'}
                aria-invalid={refusedKey === setting.key || undefined}
                aria-describedby={describedBy(setting.key)}
                aria-disabled={list.busy || undefined}
                onclick={(event) => flip(event, setting.key)}
              />
            </label>
            {@render resetButton(setting)}
          </div>
        {:else}
          <form
            class="list-col-wrap flex flex-wrap items-center gap-2"
            onsubmit={(event) => {
              event.preventDefault();
              void save(setting.key);
            }}
          >
            <input
              id={fieldId(setting.key)}
              name={setting.key}
              type="text"
              autocomplete="off"
              data-1p-ignore
              data-lpignore="true"
              class={['input', refusedKey === setting.key && 'input-error']}
              aria-invalid={refusedKey === setting.key || undefined}
              aria-describedby={describedBy(setting.key)}
              oninput={() => {
                if (refusedKey === setting.key) refusedKey = null;
              }}
              bind:value={drafts[setting.key]}
            />
            <button type="submit" class="btn btn-primary" aria-label={saveSettingLabel(setting.key)} aria-disabled={list.busy || undefined}
              >{SETTING_SAVE}</button
            >
            {@render resetButton(setting)}
          </form>
        {/if}
      </li>
    {/each}
  </ul>

  <h2 class="display text-2xl">{SETTINGS_ENVIRONMENT_HEADING}</h2>
  <ul id="settings-environment" class="list" role="list">
    {#each environmental as setting (setting.key)}
      <li class="list-row">
        <div class="list-col-grow flow">
          <div class="flex flex-wrap items-center gap-2">
            <span class="font-mono text-xs font-medium">{setting.key}</span>
            <span class="badge">{SETTING_SENSITIVITIES[setting.sensitivity]}</span>
          </div>
          <p class="first-letter:uppercase">{setting.description}</p>
          <p class="text-sm">{setting.value !== undefined ? environmentValueLine(setting.value) : ENVIRONMENT_ONLY_LINE}</p>
        </div>
      </li>
    {/each}
  </ul>
</AdminPage>
