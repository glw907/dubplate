// Candidate names for "Albums to settle", for the `names` comparison scene only. Geoff found "Albums to settle"
// strange and rejected "Requests", "Albums to review", and "Needs an admin" (2026-12-21). None of these is settled,
// so none is in copy.js. Each candidate carries the page's one-line intro and the ask email's subject, reworded to
// read naturally with its name (Microsoft editor standard, sentence case, curly quotes).
const NAME_CANDIDATES = [
  { name: 'Album help',
    intro: 'Albums members need help with: uploads they couldn’t match, and problems they reported. The member sees what you decide.',
    subject: (who, album) => `${who} needs help with ${album}` },
  { name: 'Help requests',
    intro: 'Members’ requests for help with albums: uploads they couldn’t match, and problems they reported. The member sees what you decide.',
    subject: (who, album) => `Help request from ${who}: ${album}` },
  { name: 'Inbox',
    intro: 'Uploads members couldn’t match, and problems they reported with albums in this library. The member sees what you decide.',
    subject: (who, album) => `New in your inbox: ${who} asked about ${album}` },
  { name: 'To do',
    intro: 'Albums waiting for an admin: uploads members couldn’t match, and problems they reported. The member sees what you decide.',
    subject: (who, album) => `To do: ${who} asked an admin about ${album}` },
  { name: 'Waiting on you',
    intro: 'Uploads members couldn’t match, and problems they reported, waiting for an admin to decide. The member sees what you decide.',
    subject: (who, album) => `${album} is waiting on you: ${who} asked for help` },
  { name: 'Album problems',
    intro: 'Uploads members couldn’t match, and problems they found in albums in this library. The member sees what you decide.',
    subject: (who, album) => `Album problem: ${who} couldn’t match ${album}` },
];
// The comparison sheet's own labels (scaffolding, not app copy).
const NAME_SHEET = {
  title: 'Names for “Albums to settle”',
  lead: 'Each candidate in place: the admin’s header at 1280 px with the Admin menu open, the phone menu at 390 px, the page’s title and intro, and the ask email’s subject.',
  header: 'Header at 1280 px, its content column, shown at 90 percent',
  phone: 'Phone menu at 390 px, shown at 75 percent',
  page: 'Page title and intro',
  email: 'Email subject',
};
