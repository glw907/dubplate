/**
 * The source question's answers as `ChoiceGroup` takes them: each stored
 * value with its short label (deck `tl_*`) and its Phosphor icon, in the
 * order the page shows them.
 */
import type { Choice } from '#lib/components/ChoiceGroup.svelte';
import type { Source } from '#lib/api/submissions.js';
import type { IconName } from '#lib/icons.js';
import { SOURCE_LABELS } from '#lib/copy/upload.js';

const ICON: Record<Source, IconName> = {
  bought: 'download-simple',
  free_download: 'tag',
  cd: 'disc',
  vinyl: 'vinyl-record',
  own_recording: 'microphone-stage',
  gift: 'gift',
  other: 'dots-three'
};

export const SOURCE_CHOICES: Choice[] = (Object.keys(SOURCE_LABELS) as Source[]).map((value) => ({
  value,
  label: SOURCE_LABELS[value],
  icon: ICON[value]
}));
