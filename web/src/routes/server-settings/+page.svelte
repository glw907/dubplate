<!--
@component
The server settings page: every key the server registers, with its
description, its sensitivity, and when a change to it takes effect. A key the
store holds is a field the admin edits and resets. A key only the
server's environment file sets, or one the environment file sets to a
value, is listed beneath with no control, since only that file changes
it. A restart-applied key names its stored value as the one the next
start applies.

The list and every write go through the admin-list controller
(`#lib/admin/admin-list.svelte.ts`), and `AdminPage` renders each
status but `ok`. A write the server refuses for want of a recent
sign-in keeps the edit in its field and offers a sign-in link that opens
in a new tab, so the edit survives in this one, and a control to retry it.
-->
<script lang="ts">
  import { onMount, tick } from 'svelte';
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

  onMount(() => {
    void list.load();
  });

  /** A key the store holds and the environment file does not set: a field to edit. */
  function isEditable(e: Setting): boolean {
    return e.home === 'store' && e.source !== 'environment';
  }

  const editable = $derived(list.entries.filter(isEditable));
  const environmental = $derived(list.entries.filter((e) => !isEditable(e)));

  function fieldId(key: string): string {
    return `setting-${key}`;
  }

  /**
   * Seeds each field from its stored value. After a write, a field the
   * admin has typed into since it last held the stored value keeps the edit.
   */
  function takeDrafts(next: Setting[], prior: Setting[], afterWrite: boolean): void {
    const held = new Map(prior.map((e) => [e.key, e.value]));
    const seeded: Record<string, string> = {};
    for (const e of next) {
      if (e.value === undefined) continue;
      const edited = afterWrite && Object.hasOwn(drafts, e.key) && drafts[e.key] !== held.get(e.key);
      seeded[e.key] = edited ? drafts[e.key] : e.value;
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

  function applyText(apply: Setting['apply']): string {
    return SETTING_APPLY[apply];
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
      done: (written) => done(key, applyText(written.apply)),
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
        // The field just written shows what the server now holds, an edit or not.
        const written = list.entries.find((e) => e.key === key);
        if (written?.value !== undefined) drafts[key] = written.value;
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

  async function reset(key: string): Promise<void> {
    await writeSetting(key, () => resetSetting(key), settingResetLine, () => reset(key));
  }

  /**
   * When a change takes effect. A restart-applied key with a stored
   * value names it as the one the next start applies; with no stored
   * value, only the mode is true.
   */
  function applyLine(e: Setting): string {
    if (e.apply === 'restart' && e.value !== undefined && e.source !== 'default') return nextStartLine(e.value);
    return applyText(e.apply);
  }

  // `SETTING_SOURCES` has no line for `environment`, which never reaches an editable row.
  function sourceLine(e: Setting): string {
    return e.source !== undefined && Object.hasOwn(SETTING_SOURCES, e.source)
      ? SETTING_SOURCES[e.source as keyof typeof SETTING_SOURCES]
      : '';
  }

  function describedBy(key: string): string {
    const id = fieldId(key);
    return refusedKey === key ? `${id}-desc ${id}-apply ${OUTCOME_ID}` : `${id}-desc ${id}-apply`;
  }
</script>

<AdminPage title={TITLES.serverSettings} {list}>
  <p>{SETTINGS_INTRO}</p>

  <WriteNotice notice={list.notice} id={OUTCOME_ID} />

  <h2 class="display text-2xl">{SETTINGS_EDITABLE_HEADING}</h2>
  <ul id="settings-editable" class="list" role="list">
    {#each editable as e (e.key)}
      <li class="list-row">
        <div class="list-col-grow flow">
          <div class="flex flex-wrap items-center gap-2">
            <label class="font-mono text-xs font-medium" for={fieldId(e.key)}>{e.key}</label>
            <span class="badge">{SETTING_SENSITIVITIES[e.sensitivity]}</span>
          </div>
          <p id="{fieldId(e.key)}-desc" class="first-letter:uppercase">{e.description}</p>
          <p id="{fieldId(e.key)}-apply" class="text-sm">
            {sourceLine(e)} {applyLine(e)}
          </p>
        </div>
        <form
          class="list-col-wrap flex flex-wrap items-center gap-2"
          onsubmit={(event) => {
            event.preventDefault();
            void save(e.key);
          }}
        >
          <input
            id={fieldId(e.key)}
            name={e.key}
            type="text"
            autocomplete="off"
            data-1p-ignore
            data-lpignore="true"
            class={['input', refusedKey === e.key && 'input-error']}
            aria-invalid={refusedKey === e.key || undefined}
            aria-describedby={describedBy(e.key)}
            oninput={() => {
              if (refusedKey === e.key) refusedKey = null;
            }}
            bind:value={drafts[e.key]}
          />
          <button type="submit" class="btn btn-primary" aria-label={saveSettingLabel(e.key)} aria-disabled={list.busy || undefined}
            >{SETTING_SAVE}</button
          >
          {#if e.source === 'admin'}
            <button
              type="button"
              class="btn"
              aria-label={resetSettingLabel(e.key)}
              aria-disabled={list.busy || undefined}
              onclick={() => void reset(e.key)}>{SETTING_RESET}</button
            >
          {/if}
        </form>
      </li>
    {/each}
  </ul>

  <h2 class="display text-2xl">{SETTINGS_ENVIRONMENT_HEADING}</h2>
  <ul id="settings-environment" class="list" role="list">
    {#each environmental as e (e.key)}
      <li class="list-row">
        <div class="list-col-grow flow">
          <div class="flex flex-wrap items-center gap-2">
            <span class="font-mono text-xs font-medium">{e.key}</span>
            <span class="badge">{SETTING_SENSITIVITIES[e.sensitivity]}</span>
          </div>
          <p class="first-letter:uppercase">{e.description}</p>
          <p class="text-sm">{e.value !== undefined ? environmentValueLine(e.value) : ENVIRONMENT_ONLY_LINE}</p>
        </div>
      </li>
    {/each}
  </ul>
</AdminPage>
