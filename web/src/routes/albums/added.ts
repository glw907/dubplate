/**
 * The day an album came in, as its row says it: "December 14", with the
 * year when it is not this one. Non-breaking spaces keep the date in one
 * piece. English like the rest of the copy, in the reader's time zone.
 */
export function addedOn(added: Date, now: Date): string {
  const year = added.getFullYear() === now.getFullYear() ? undefined : 'numeric';
  return new Intl.DateTimeFormat('en-US', { month: 'long', day: 'numeric', year }).format(added).replaceAll(' ', '\u00a0');
}
