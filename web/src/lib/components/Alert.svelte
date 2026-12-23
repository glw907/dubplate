<!--
@component
A DaisyUI alert in a feedback line's tone: the one place a `Tone` from
`#lib/feedback.ts` becomes an alert class. Every tone is a tinted panel
(`alert-soft`) bordered in the tone's ink, since solid red is reserved
for the primary action; a status takes no color modifier.

A bare alert holds its children as they come. One with a `title` or
`actions` wraps them in the single content column: the semibold title in
the tone's ink, the body, then the actions in a wrapping row.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLAttributes } from 'svelte/elements';
  import type { Tone } from '#lib/feedback.js';

  interface Props extends Omit<HTMLAttributes<HTMLDivElement>, 'title' | 'children'> {
    tone: Tone;
    /** The heading line, in the tone's ink. */
    title?: string;
    /** The id of the title line, for a `aria-labelledby` that names it. */
    titleId?: string;
    /** Controls that follow the body, such as a sign-in link. */
    actions?: Snippet;
    children?: Snippet;
  }

  let { tone, title, titleId, actions, children, class: className, ...rest }: Props = $props();
</script>

<div
  {...rest}
  class={[
    'alert alert-soft',
    tone === 'success' && 'alert-success',
    tone === 'warning' && 'alert-warning',
    tone === 'error' && 'alert-error',
    className
  ]}
>
  {#if title !== undefined || actions}
    <div class="flow flow-row text-pretty">
      {#if title !== undefined}
        <p
          id={titleId}
          class={[
            'font-semibold wrap-anywhere',
            tone === 'success' && 'text-ink-success',
            tone === 'warning' && 'text-ink-warning',
            tone === 'error' && 'text-ink-error'
          ]}
        >
          {title}
        </p>
      {/if}
      {@render children?.()}
      {#if actions}
        <div class="flex flex-wrap gap-2">{@render actions()}</div>
      {/if}
    </div>
  {:else}
    {@render children?.()}
  {/if}
</div>
