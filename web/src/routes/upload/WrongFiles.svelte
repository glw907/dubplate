<!--
@component
The alert for uploads the server refused before any byte was sent
(deck `wrong_*`): "Nothing was uploaded", then what was wrong in the
reasons' own words, then each reason's next step. Files that aren't
FLAC are counted in the deck's sentence, which names the library by
its site name; any other reason speaks its
own `friendly` line. A reason met twice is said once. The page moves
focus here after a refusal, so it is a named group a screen reader
reads on arrival.
-->
<script lang="ts">
  import type { Reason, Rejects } from '#lib/api/submissions.js';
  import { servedSiteName } from '#lib/copy/title.js';
  import { WRONG } from '#lib/copy/upload.js';

  let { refused }: { refused: Rejects[] } = $props();

  const NOT_FLAC = 'bad_extension';
  const siteName = servedSiteName();

  const reasons = $derived(refused.flatMap((r) => [...r.submission, ...r.files.map((f) => f.reason)]));
  const notFlac = $derived(reasons.filter((r) => r.code === NOT_FLAC).length);
  const others = $derived(unique(reasons.filter((r) => r.code !== NOT_FLAC)));
  const steps = $derived(unique(reasons).filter((r) => r.nextStep !== ''));

  // The first reason of each code, in order.
  function unique(list: Reason[]): Reason[] {
    const first = new Map<string, Reason>();
    for (const r of list) if (!first.has(r.code)) first.set(r.code, r);
    return [...first.values()];
  }
</script>

<div id="upload-refused" tabindex="-1" role="group"
  aria-labelledby="upload-refused-heading"
  aria-describedby="upload-refused-body"
  class="alert alert-soft alert-error"
>
  <div class="flow [--flow-space:.5rem] text-pretty">
    <p id="upload-refused-heading" class="font-semibold text-ink-error">{WRONG.heading}</p>
    <div id="upload-refused-body" class="flow [--flow-space:.5rem]">
    {#if notFlac > 0}
      <p>{notFlac === 1 ? WRONG.oneNotFlac : `${notFlac}${WRONG.notFlacTail}`}{siteName}{WRONG.acceptsOnly}</p>
    {/if}
    {#each others as reason (reason.code)}
      <p>{reason.friendly}</p>
    {/each}
    {#each steps as reason (reason.code)}
      <p class="text-sm"><b>{WRONG.next}</b> {reason.nextStep}</p>
    {/each}
    </div>
  </div>
</div>
