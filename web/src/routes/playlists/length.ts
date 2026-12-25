const unit = (name: 'hour' | 'minute') => new Intl.NumberFormat('en-US', { style: 'unit', unit: name, unitDisplay: 'short' });
const HOURS = unit('hour');
const MINUTES = unit('minute');

/**
 * How long a playlist runs, as its row says it: "1 hr 38 min", "38 min",
 * or "2 hr". `seconds` rounds to the nearest minute, and anything shorter
 * than one reads as one. Non-breaking spaces keep the time in one piece.
 */
export function lengthOf(seconds: number): string {
  const minutes = seconds > 0 ? Math.max(1, Math.round(seconds / 60)) : 0;
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  const parts = [hours > 0 ? HOURS.format(hours) : '', rest > 0 || hours === 0 ? MINUTES.format(rest) : ''];
  return parts.filter(Boolean).join(' ').replaceAll(' ', '\u00a0');
}
