<!--
@component
The alert that reports an admin page's last write, or nothing when
there is no notice. It takes a plain `Feedback` as well as a `Notice`.
A write refused for want of a recent sign-in adds a
sign-in link that opens in a new tab, so the pending change survives in
this one, and a control that runs the write again.
-->
<script lang="ts">
  import { resolve } from '$app/paths';
  import type { Notice } from '#lib/admin/admin-list.svelte.js';
  import type { Feedback } from '#lib/feedback.js';
  import Alert from './Alert.svelte';
  import { OPENS_IN_NEW_TAB, REAUTH_SIGN_IN, RETRY_CONTROL } from '#lib/copy/deck.js';

  interface Props {
    notice: Feedback | Notice | null;
    /** The alert's id, which a refused field's `aria-describedby` names. */
    id: string;
    /** The text's id, set when the page moves focus to the text. */
    textId?: string;
  }

  let { notice, id, textId }: Props = $props();
</script>

{#if notice}
  {@const reauthenticate = 'reauthenticate' in notice ? notice.reauthenticate : null}
  <Alert {id} tone={notice.tone}>
    <div class="flex flex-col gap-2">
      <span id={textId} tabindex="-1">{notice.text}</span>
      {#if reauthenticate}
        <div class="flex flex-wrap gap-2">
          <a href={resolve('login')} target="_blank" rel="noopener" class="btn"
            >{REAUTH_SIGN_IN}<span class="sr-only"> {OPENS_IN_NEW_TAB}</span></a
          >
          <button type="button" class="btn btn-primary" onclick={() => void reauthenticate.retry()}>{RETRY_CONTROL}</button>
        </div>
      {/if}
    </div>
  </Alert>
{/if}
