<!--
@component
The link back to the page a member came from, above a page's heading,
in a `nav` landmark so a screen-reader user can jump to it. It goes in
`PageShell`'s `before` snippet, which drops it on a not-found,
signed-out, or failed page.
-->
<script lang="ts">
  interface Props {
    href: string;
    /** The `nav` landmark's accessible name. */
    label: string;
    /** The link's text: the name of the page it returns to. */
    text: string;
  }

  let { href, label, text }: Props = $props();
</script>

<nav aria-label={label}>
  <a class="link inline-flex min-h-11 items-center gap-1 text-sm" {href}
    ><svg
      viewBox="0 0 24 24"
      width="16"
      height="16"
      fill="none"
      stroke="currentColor"
      stroke-width="2.5"
      stroke-linecap="square"
      aria-hidden="true"><path d="M15 6l-6 6 6 6" /></svg
    >{text}</a
  >
</nav>
