/** A release as the server names it: MusicBrainz's title, first year, country code, and label. */
export interface Release {
  title: string;
  /** 0 when MusicBrainz gives no date. */
  year: number;
  /** A MusicBrainz country code: ISO 3166-1, or one of its own such as `XW`. Empty when it gives none. */
  country: string;
  label: string;
}

const REGIONS = new Intl.DisplayNames('en-US', { type: 'region', style: 'short', fallback: 'none' });

/** MusicBrainz's own codes that name a place a member knows. ICU has no name for either. */
const MUSICBRAINZ_REGIONS: Record<string, string> = { XW: 'worldwide', XE: 'Europe' };

/** The name a member reads for a country code, or an empty string for a code with none. */
function countryName(code: string): string {
  // `of` throws a RangeError on text that is no region code.
  if (!/^[A-Z]{2}$/.test(code)) return '';
  return MUSICBRAINZ_REGIONS[code] ?? REGIONS.of(code) ?? '';
}

/** A release as one line says it: "London Calling, 1979, UK, CBS", without the parts it lacks. */
export function releaseText({ title, year, country, label }: Release): string {
  return [title, year > 0 ? String(year) : '', countryName(country), label].filter((part) => part !== '').join(', ');
}
