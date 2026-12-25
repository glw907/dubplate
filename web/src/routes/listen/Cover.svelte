<!--
@component
The shared album's or song's cover, on the large sleeve with the paper
grain. A share with no cover, or one whose cover fails to load, gets the
plain die-cut sleeve a test pressing ships in, with the record inside and
its cream label showing through the centered hole. The label stays blank:
the identity spec writes the title on it in Permanent Marker, a face the
bundle does not ship yet. The die-cut hole replaces the peek as the sign
a record is inside.
-->
<script lang="ts">
  import Sleeve from '#lib/components/Sleeve.svelte';

  interface Props {
    /** The cover's address. */
    src: string;
  }

  let { src }: Props = $props();

  // Set when the cover answers anything but a picture: the share has
  // none, or the route refused it.
  let missing = $state(false);
</script>

<Sleeve size="lg" art={missing ? null : src} face="label" grain onerror={() => (missing = true)} />
