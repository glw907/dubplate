/**
 * How the listening volume page writes a byte count. The server rounds
 * each row up to a multiple of 10 MB (decimal), so the page writes
 * megabytes below 1,000 MB and gigabytes, to one decimal, from there.
 */

const MB = 1_000_000;
const GB = 1_000_000_000;

const megabytes = new Intl.NumberFormat(undefined, { style: 'unit', unit: 'megabyte', maximumFractionDigits: 0 });
const gigabytes = new Intl.NumberFormat(undefined, { style: 'unit', unit: 'gigabyte', maximumFractionDigits: 1 });

/** `bytes` as the page shows it, such as "40 MB" or "1.2 GB". */
export function sizeOf(bytes: number): string {
  return bytes < GB ? megabytes.format(bytes / MB) : gigabytes.format(bytes / GB);
}
