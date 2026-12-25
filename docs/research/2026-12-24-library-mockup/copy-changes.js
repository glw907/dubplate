// The shipped lines this mockup changes, in one place, so the spec can list them. Each keeps its shipped key.
(() => {
  const net = 'Can’t reach dubplate. Check your internet connection, then try again.', failed = 'Something went wrong on the server. Try again in a few minutes.', put = (k, o) => { COPY = { ...COPY, [k]: { ...COPY[k], ...o } }; };
  const d = COPY.deck, v = COPY.covers, s = COPY.setup;
  put('deck', { NETWORK_FAILURE: net,
    GENERIC_FAILURE: failed,
    API_DETAILS: { ...d.API_DETAILS, last_admin: 'The group needs at least one admin. Make someone else an admin first.',
      internal: failed,
      manifest: 'One of the files was included twice, or its size can’t be right. Choose the files again.',
      invalid_display_name: d.API_DETAILS.invalid_display_name.replace('characters it can’t use', 'characters dubplate can’t use'),
      invalid_entered_artist: 'That artist name has characters dubplate can’t use, such as tabs or line breaks. Clear the box and type the name again.',
      invalid_entered_album: 'That title has characters dubplate can’t use, such as tabs or line breaks. Clear the box and type the title again.',
      invalid_entered_title: 'That title has characters dubplate can’t use, such as tabs or line breaks. Clear the box and type the title again.',
      blank_entered_title: 'Enter the title.',
      picture_too_complex: 'That image has too many pixels for dubplate to process. Use a smaller copy of it.' },
    AUTH_OUTCOMES: { ...d.AUTH_OUTCOMES, failed, rate_limited: 'Too many tries. Wait a while, then try again.' } });
  put('covers', { SOURCE_TERMS: Object.fromEntries(Object.entries(v.SOURCE_TERMS).map(([k, t]) => [k, t.replace('player apps can’t', 'music apps can’t').replace('though its API answers without a key', 'though it works without an account').replace('It needs a Spotify app of your own, on an account with Premium.', 'It needs an app you create on Spotify’s developer site, with a Premium account.')])),
    CONNECTED_LINES: Object.fromEntries(Object.entries(v.CONNECTED_LINES).map(([k, t]) => [k, t.replace('in the lists below when you’re ready', 'in Covers and photos')])) });
  put('upload', { WAITING: { ...COPY.upload.WAITING, unfinishedMore: 'You don’t need to upload it again.', unavailableMore: 'The service that identifies albums isn’t responding. You don’t need to upload your album again. Try looking it up again later.', slowMore: 'This page keeps checking.' } });
  put('covers', { COVERS_INTRO: 'For each album and artist, dubplate tries these sources from the top and uses the first picture it finds.', TERMS_INTRO: '' });
  put('covers', { PHOTO_FALLBACK: 'If none of these has a photo of an artist, the library shows one of their album covers until someone adds a photo.' });
  put('setup', { SETUP_PURPOSES: { discogs: 'To use Discogs, dubplate needs a personal token from your Discogs account.', spotify: 'To use Spotify, dubplate needs the ID and secret of an app you create there. That takes a Spotify account with Premium.' }, REMOVE_TOKEN: 'Disconnect Discogs', DOTS_DISCOGS: 'Those are hidden dots, not the token. Copy the token from your Discogs developer settings, then paste it again.' });
})();
