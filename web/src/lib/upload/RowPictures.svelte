<!--
@component
The pictures of an accepted upload row: its cover and its artists'
photos, with the member's way to change them. It renders nothing yet;
the pictures task fills it.
-->
<script lang="ts">
  interface Props {
    /** The accepted submission whose pictures the row shows. */
    submissionId: string;
  }

  let { submissionId }: Props = $props();
</script>

<div hidden data-submission={submissionId}></div>
