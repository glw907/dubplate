var COPY = (function(exports) {
	Object.defineProperty(exports, Symbol.toStringTag, { value: "Module" });
	// \0rolldown/runtime.js
	var __defProp = Object.defineProperty;
	var __exportAll = (all, flags) => {
		let target = Object.setPrototypeOf({}, null);
		for (var name in all) __defProp(target, name, {
			get: all[name],
			enumerable: true
		});
		if (!(flags & 1)) __defProp(target, Symbol.toStringTag, { value: "Module" });
		return flags & 2 ? target : Object.preventExtensions(target);
	};
	// ../../../web/src/lib/copy/deck.ts
	var deck_exports = /* @__PURE__ */ __exportAll({
		ADD_MEMBER_HINTS: () => ADD_MEMBER_HINTS,
		ADD_MEMBER_LABELS: () => ADD_MEMBER_LABELS,
		ADD_MEMBER_LEGEND: () => ADD_MEMBER_LEGEND,
		ADD_MEMBER_SUBMIT: () => ADD_MEMBER_SUBMIT,
		ADMIN_BADGE_LABEL: () => ADMIN_BADGE_LABEL,
		API_DETAILS: () => API_DETAILS,
		API_REFUSALS: () => API_REFUSALS,
		AUTH_OUTCOMES: () => AUTH_OUTCOMES,
		CONFIRM_CANCEL: () => CONFIRM_CANCEL,
		CONFIRM_DEMOTE: () => CONFIRM_DEMOTE,
		CONFIRM_REMOVE: () => CONFIRM_REMOVE,
		CONTINUE_LINK: () => CONTINUE_LINK,
		COPIED_VALUE: () => COPIED_VALUE,
		COPY_VALUE: () => COPY_VALUE,
		CROSS_ORIGIN_REFUSED: () => CROSS_ORIGIN_REFUSED,
		DEMOTE_CONTROL: () => DEMOTE_CONTROL,
		EMAIL_ADDRESS_LABEL: () => EMAIL_ADDRESS_LABEL,
		ENVIRONMENT_ONLY_LINE: () => ENVIRONMENT_ONLY_LINE,
		GENERIC_FAILURE: () => GENERIC_FAILURE,
		INTERSTITIAL_CONTROL: () => INTERSTITIAL_CONTROL,
		INTERSTITIAL_STATEMENT: () => INTERSTITIAL_STATEMENT,
		LINK_TOKEN_MISSING: () => LINK_TOKEN_MISSING,
		LIST_REFRESH_FAILED: () => LIST_REFRESH_FAILED,
		LOADING: () => LOADING,
		LOGIN_SUBLINE: () => LOGIN_SUBLINE,
		MEMBERS_EMPTY_STATE: () => MEMBERS_EMPTY_STATE,
		NETWORK_FAILURE: () => NETWORK_FAILURE,
		NOT_FOUND_BODY: () => NOT_FOUND_BODY,
		OPENS_IN_NEW_TAB: () => OPENS_IN_NEW_TAB,
		REAUTH_SIGN_IN: () => REAUTH_SIGN_IN,
		REFUSED_LINK: () => REFUSED_LINK,
		REMOVE_CONTROL: () => REMOVE_CONTROL,
		RETRY_CONTROL: () => RETRY_CONTROL,
		SENT_ESCAPE_HATCH: () => SENT_ESCAPE_HATCH,
		SERVER_SETTINGS_LINK: () => SERVER_SETTINGS_LINK,
		SETTINGS_EDITABLE_HEADING: () => SETTINGS_EDITABLE_HEADING,
		SETTINGS_ENVIRONMENT_HEADING: () => SETTINGS_ENVIRONMENT_HEADING,
		SETTINGS_INTRO: () => SETTINGS_INTRO,
		SETTING_APPLY: () => SETTING_APPLY,
		SETTING_INVALID_VALUE: () => SETTING_INVALID_VALUE,
		SETTING_RESET: () => SETTING_RESET,
		SETTING_SAVE: () => SETTING_SAVE,
		SETTING_SENSITIVITIES: () => SETTING_SENSITIVITIES,
		SETTING_SOURCES: () => SETTING_SOURCES,
		SIGN_IN_PAGE_LINK: () => SIGN_IN_PAGE_LINK,
		SIGN_OUT_CONTROL: () => SIGN_OUT_CONTROL,
		SKIP_LINK: () => SKIP_LINK,
		THEME_TOGGLE_LABEL: () => THEME_TOGGLE_LABEL,
		TITLES: () => TITLES,
		UNKNOWN_ADDRESS_NO_ADMIN: () => UNKNOWN_ADDRESS_NO_ADMIN,
		addedMemberLine: () => addedMemberLine,
		confirmDemoteLine: () => confirmDemoteLine,
		confirmRemoveLine: () => confirmRemoveLine,
		demoteControlLabel: () => demoteControlLabel,
		demotedMemberLine: () => demotedMemberLine,
		environmentValueLine: () => environmentValueLine,
		memberCountLine: () => memberCountLine,
		nextStartLine: () => nextStartLine,
		removeControlLabel: () => removeControlLabel,
		removedMemberLine: () => removedMemberLine,
		resetSettingLabel: () => resetSettingLabel,
		saveSettingLabel: () => saveSettingLabel,
		settingResetLine: () => settingResetLine,
		settingSavedLine: () => settingSavedLine,
		unknownAddressLine: () => unknownAddressLine
	});
	/**
	* The string deck: every user-facing string of the login, consumption,
	* members, and server settings pages, the error page, and the signed-in
	* header, as named constants and outcome-keyed tables.
	*
	* This module has two readers: the pages, through `#lib/copy/deck.js`,
	* and the rendered harness's `run.ts`, through a relative import
	* under Node's type-stripping loader. So it imports nothing and uses
	* only erasable TypeScript syntax (no `enum`, no `#lib` import): both
	* fail under `node`'s strip-only mode. The keyed tables are `as const`,
	* so a misspelled key fails the type check; `#lib/feedback.ts` checks
	* each table against the wire union it answers.
	*
	* Every value is plain text. No value carries `<`, `>`, `&`, or a
	* straight apostrophe (U+0027); every apostrophe is the curly U+2019,
	* so no page needs Svelte's raw-HTML tag to render one. `deck-coverage.ts` checks
	* both rules against every string this module exports.
	*/
	/**
	* The consumption page's link onward once the member is signed in, to
	* the upload page, every member's landing. The mockup's deck has no line
	* for it; the string comes from BACKLOG #57's Continue link.
	*/
	var CONTINUE_LINK = "Continue";
	/** The login page's subline, under the group's name heading. */
	var LOGIN_SUBLINE = "Sign in with your email. We’ll send you a link.";
	/** The email address field's label, on the login form and the add-member form. */
	var EMAIL_ADDRESS_LABEL = "Email address";
	/**
	* The line a member sees for `unknown` when the roster carries no
	* admin: the request-link answer's nil `admin_contact` case.
	*/
	var UNKNOWN_ADDRESS_NO_ADMIN = "We don’t recognize that address. Check the spelling, or ask whoever runs this server to add you.";
	/**
	* The `refused` outcome's line, structured so a page can wrap
	* `linkText` in an anchor without ever restating the sentence around
	* it. `AUTH_OUTCOMES.refused` composes the same three parts, so the
	* two can never drift apart.
	*/
	var REFUSED_LINK = {
		before: "That sign-in link doesn’t work anymore. Each link works only once and expires after a short time. Get a new one from ",
		linkText: "the sign-in page",
		after: "."
	};
	/**
	* The line shown when the server faulted or its answer could not be
	* read, for any `/api/v1` call and for the sign-in outcome `failed`.
	*/
	var GENERIC_FAILURE = "Something went wrong on our end. Try again in a few minutes.";
	/**
	* Every outcome `internal/auth/handlers.go` answers with, one line
	* each, keyed by the outcome value. Covers both the request-link and
	* the consumption flow, since a status like `rate_limited` answers
	* both. `unknown`'s line is the nil-contact case;
	* `unknownAddressLine` below is the form a page renders once it has
	* an admin contact.
	*/
	var AUTH_OUTCOMES = {
		sent: "A sign-in link is on its way to your inbox.",
		requested: "If that address belongs to a member, we’ll send it a sign-in link.",
		unknown: UNKNOWN_ADDRESS_NO_ADMIN,
		rate_limited: "Too many requests. Wait a while and try again.",
		invalid_address: "That doesn’t look like an email address. Check it and try again.",
		too_large: "That was too much to send. Check what you entered and try again.",
		malformed: "Something went wrong sending that. Reload the page and try again.",
		failed: GENERIC_FAILURE,
		signed_in: "You’re signed in.",
		refused: `${REFUSED_LINK.before}${REFUSED_LINK.linkText}${REFUSED_LINK.after}`,
		signed_out: "You’re signed out in this browser."
	};
	/**
	* The `unknown` outcome's line, given the roster's admin contact
	* (`internal/auth/handlers.go`'s `answer.AdminContact`, `omitempty`,
	* carrying both `display_name` and `address`). A nil contact renders
	* `UNKNOWN_ADDRESS_NO_ADMIN` instead.
	*/
	function unknownAddressLine(adminContact) {
		return adminContact ? `We don’t recognize that address. Check the spelling, or ask ${adminContact.displayName} (${adminContact.address}) to add you.` : UNKNOWN_ADDRESS_NO_ADMIN;
	}
	/** The cross-origin refusal a request-link submission can meet. */
	var CROSS_ORIGIN_REFUSED = "We couldn’t accept that from another site. Go to this site’s address directly and try again.";
	/** A request that never reached the server at all (a network failure). */
	var NETWORK_FAILURE = "We couldn’t reach the server. Check your connection and try again.";
	/** The sent moment's escape hatch back to the request-link form. */
	var SENT_ESCAPE_HATCH = "Use a different address";
	/** The consumption interstitial's statement, before its one control. */
	var INTERSTITIAL_STATEMENT = "To finish signing in, select Sign in.";
	/**
	* The consumption interstitial's one control. Mail scanners open links
	* on their own, so the token is spent only when a person selects it.
	*/
	var INTERSTITIAL_CONTROL = "Sign in";
	/**
	* The consumption page's line when it loaded with no token at all (a
	* reload, or a copied address missing its query): nothing was spent,
	* so the mailed link itself still works.
	*/
	var LINK_TOKEN_MISSING = "Open the link from your email again.";
	/** The signed-in header's sign-out control. */
	var SIGN_OUT_CONTROL = "Sign out";
	/** The root layout's skip link, ahead of every page's content (W3.6). */
	var SKIP_LINK = "Skip to content";
	/** The add-member form's name and username labels; the address field reads {@link EMAIL_ADDRESS_LABEL}. */
	var ADD_MEMBER_LABELS = {
		displayName: "Name",
		username: "Username"
	};
	/** The add-member form's legend. */
	var ADD_MEMBER_LEGEND = "Add a member";
	/** The add-member form's submit control. */
	var ADD_MEMBER_SUBMIT = "Add member";
	/** The badge on an admin's row in the member list. */
	var ADMIN_BADGE_LABEL = "Admin";
	/**
	* The retry control an admin page offers when its read could not be
	* reached, and a write notice's retry: shown beside
	* {@link NETWORK_FAILURE} or {@link GENERIC_FAILURE}.
	*/
	var RETRY_CONTROL = "Try again";
	/**
	* Shown beside the list when the read that follows a write that went
	* through fails: the write stands, so the line never invites a repeat.
	*/
	var LIST_REFRESH_FAILED = "The change went through, but the list couldn’t be refreshed and may be out of date. Reload the page.";
	/**
	* The add-member form's field hints. `username` states the
	* write path's own shape (`internal/auth/roster.go`'s
	* `usernamePattern`): an alphanumeric first character, then any run of
	* letters, numbers, periods, underscores, hyphens, plus signs, or `@`,
	* up to 64 characters (the field is ASCII-only, so bytes and characters
	* agree).
	*/
	var ADD_MEMBER_HINTS = { username: "The name the member types into a music app. Starts with a letter or number, then any mix of letters, numbers, periods, underscores, hyphens, plus signs, and @. Up to 64 characters." };
	/** The add-member write's success line, naming the member it added. */
	function addedMemberLine(displayName) {
		return `Added ${displayName}.`;
	}
	/**
	* What a refused `/api/v1` call says, keyed by its wire code
	* (`internal/ops/errors.go`'s codes). A code with an `error.detail` reads
	* {@link API_DETAILS} first. Member-facing lines never say "roster".
	*/
	var API_REFUSALS = {
		unauthenticated: "You’re signed out. Sign in again to continue.",
		reauthentication_required: "This change needs a recent sign-in. Sign in again in this browser, then try it again.",
		forbidden: "Your account can’t make this change.",
		not_found: "That member is no longer in the group. Reload the page.",
		conflict: "That doesn’t match what the group has now. Reload the page and try again.",
		invalid_request: "The server didn’t accept that. Reload the page and try again.",
		unavailable: "That didn’t go through. Try again.",
		canceled: "That didn’t go through. Try again.",
		internal: GENERIC_FAILURE
	};
	/**
	* The finer `error.detail` lines, keyed by the value
	* `internal/ops/details.go` declares. `deck-coverage.ts` reads that file
	* and fails on a detail with no line here. The page that writes a note puts
	* the note's length in place of `{n}` in `note_too_long`.
	*/
	var API_DETAILS = {
		duplicate_address: "That email address already belongs to a member.",
		duplicate_username: "That username is already taken. Choose a different one.",
		duplicate_principal: "That username is another member’s email address. Choose a different one.",
		invalid_address: "That doesn’t look like an email address. Check it and try again.",
		invalid_display_name: "That name is too long, or it has characters it can’t use, such as tabs or line breaks.",
		blank_display_name: "Enter a name.",
		invalid_username: "Start the username with a letter or number, and use only letters, numbers, periods, underscores, hyphens, plus signs, or @.",
		missing_username: "Enter a username.",
		last_admin: "The group needs at least one admin, so that member can’t be removed or demoted.",
		environment_sets: "The server’s environment file sets this, so it can’t be changed here.",
		busy: "That didn’t go through. Try again.",
		store_url: "That link doesn’t look right. Use the full address of the page where you got the music, starting with https://.",
		extra: "Separate tracks take music files only. Leave out the scans and other files, or upload the whole album instead.",
		manifest: "The list of files has a mistake: a file is listed twice, or one has a size that can’t be right. Pick the files again.",
		blank_entered_artist: "Enter the artist’s name as it appears on the album.",
		long_entered_artist: "That artist name is too long. Use the name as it appears on the album.",
		invalid_entered_artist: "That artist name has characters it can’t use, such as tabs or line breaks.",
		blank_entered_album: "Enter the album’s title as it appears on the cover.",
		long_entered_album: "That title is too long. Use the title as it appears on the cover.",
		invalid_entered_album: "That title has characters it can’t use, such as tabs or line breaks.",
		blank_entered_title: "Enter the track’s title.",
		long_entered_title: "That title is too long.",
		invalid_entered_title: "That title has characters it can’t use, such as tabs or line breaks.",
		entered_year: "Enter the year the album came out, such as 1977. If you’re not sure, leave it blank.",
		picture_format: "Use a JPEG, PNG, or WebP image.",
		picture_too_large: "That image is too big. Use one under 10 MB.",
		picture_too_complex: "That image is too large to process. Try a smaller copy of it.",
		picture_too_small: "That image is too small. Use one at least 500 × 500 pixels.",
		app_password_cap: "You have the most app passwords this library allows. Remove one to make another.",
		unknown_member: "That member isn’t in this library.",
		note_too_long: "This note is {n} characters. Shorten it to 500 or fewer."
	};
	/** The sign-in link a refusal that needs a fresh sign-in offers. */
	var REAUTH_SIGN_IN = "Sign in again";
	/** The screen-reader note on {@link REAUTH_SIGN_IN}, which opens in a new tab so the page keeps what was typed. */
	var OPENS_IN_NEW_TAB = "(opens in a new tab)";
	/**
	* The copy control beside a value, and its text for two seconds after a
	* copy (deck `su_copy` and `su_copied`). Its accessible name adds what
	* it copies.
	*/
	var COPY_VALUE = "Copy";
	var COPIED_VALUE = "Copied";
	/** The link to the sign-in page that a signed-out admin page and the not-found page offer. */
	var SIGN_IN_PAGE_LINK = "Go to the sign-in page";
	/** The status line an admin page shows while its first read is in flight. */
	var LOADING = "Loading";
	/** The member row's remove control; its accessible name is {@link removeControlLabel}. */
	var REMOVE_CONTROL = "Remove";
	/** The member row's demote control; its accessible name is {@link demoteControlLabel}. */
	var DEMOTE_CONTROL = "Demote";
	/** The confirm step's remove control. */
	var CONFIRM_REMOVE = "Remove member";
	/** The confirm step's demote control. */
	var CONFIRM_DEMOTE = "Demote member";
	/** The confirm step's cancel control. */
	var CONFIRM_CANCEL = "Cancel";
	/** The member row's remove control, named for the member it removes. */
	function removeControlLabel(displayName) {
		return `Remove ${displayName}`;
	}
	/** The member row's demote control, named for the member it demotes. */
	function demoteControlLabel(displayName) {
		return `Demote ${displayName}`;
	}
	/** The confirm step's question before a removal. A destructive confirm is plain and never playful. */
	function confirmRemoveLine(displayName) {
		return `Remove ${displayName} from the group? They’ll be signed out right away.`;
	}
	/** The confirm step's question before a demotion. */
	function confirmDemoteLine(displayName) {
		return `Demote ${displayName}? They’ll stay in the group without admin rights.`;
	}
	/** The success line for a removal. */
	function removedMemberLine(displayName) {
		return `Removed ${displayName}.`;
	}
	/** The success line for a demotion. */
	function demotedMemberLine(displayName) {
		return `${displayName} is no longer an admin.`;
	}
	/** The members page's one link to the server settings page. */
	var SERVER_SETTINGS_LINK = "Server settings";
	/** The server settings page's lead. */
	var SETTINGS_INTRO = "What the server does, and how. A change takes effect when its line says so. Keys set in the server’s environment file are listed beneath, and change only there.";
	/** The heading over the keys an admin can change. */
	var SETTINGS_EDITABLE_HEADING = "Settings you can change";
	/** The heading over the keys only the environment file sets. */
	var SETTINGS_ENVIRONMENT_HEADING = "Changed only in the environment file";
	/**
	* What a refused value says on the settings page: the server answers
	* `invalid_request` with no detail for a value that does not parse, falls
	* outside its bounds, or breaks a rule between settings, and reloading
	* the page cannot help.
	*/
	var SETTING_INVALID_VALUE = "That value isn’t one this setting takes. Check its description and try again.";
	/** A settings row's save control; its accessible name is {@link saveSettingLabel}. */
	var SETTING_SAVE = "Save";
	/** A settings row's reset control; its accessible name is {@link resetSettingLabel}. */
	var SETTING_RESET = "Reset to default";
	/** A key's sensitivity, as the badge on its row reads it. */
	var SETTING_SENSITIVITIES = {
		sensitive: "Sensitive",
		not_sensitive: "Not sensitive"
	};
	/** When a write takes effect, keyed by the apply mode the server answers with. */
	var SETTING_APPLY = {
		immediately: "Takes effect right away.",
		next_operation: "Takes effect from the next request.",
		restart: "Takes effect at the next server start."
	};
	/**
	* Where a stored value came from, keyed by the source the server answers
	* with. An `environment` source never reaches an editable row, so it has
	* no line here.
	*/
	var SETTING_SOURCES = {
		admin: "Changed here.",
		env_seed: "Taken from the environment file at first start.",
		default: "The default."
	};
	/** A key only the environment file sets, with no value shown. */
	var ENVIRONMENT_ONLY_LINE = "Only the server’s environment file sets this. Change it there and restart the server.";
	/** A key whose value the environment file sets, so it cannot be edited or reset here. */
	function environmentValueLine(value) {
		return `Set to ${value} in the server’s environment file. Change it there and restart the server.`;
	}
	/** What a restart-applied key's stored value means: it is the one the next start applies. */
	function nextStartLine(value) {
		return `The stored value ${value} applies at the next server start.`;
	}
	/** The success line for a save, naming the key and when it takes effect. */
	function settingSavedLine(key, applyLine) {
		return `Saved ${key}. ${applyLine}`;
	}
	/** The success line for a reset, naming the key and when it takes effect. */
	function settingResetLine(key, applyLine) {
		return `Reset ${key} to its default. ${applyLine}`;
	}
	/** The save control's accessible name, naming the key its row holds. */
	function saveSettingLabel(key) {
		return `Save ${key}`;
	}
	/** The reset control's accessible name, naming the key its row holds. */
	function resetSettingLabel(key) {
		return `Reset to default: ${key}`;
	}
	/** The member list's empty state (no members yet). */
	var MEMBERS_EMPTY_STATE = "No members yet.";
	/** The member list's plural-aware member count. */
	function memberCountLine(count) {
		return count === 1 ? "1 member" : `${count} members`;
	}
	/** The body line under a not-found heading ({@link TITLES}' `notFound`). */
	var NOT_FOUND_BODY = "That page doesn’t exist.";
	/**
	* The theme toggle's accessible name. The toggle is icon-only, so this
	* name is all a screen reader hears of it.
	*/
	var THEME_TOGGLE_LABEL = "Dark theme";
	/**
	* Every page `<title>`'s state string, one per page and state where
	* the state changes it (W7.14). `title.ts` composes each of these with
	* the served site name, and a page's `h1` reads the same string.
	*/
	var TITLES = {
		login: "Sign in",
		loginSent: "Check your email",
		loginLink: "Confirm sign-in",
		loginLinkSignedIn: "Signed in",
		loginLinkRefused: "That link didn’t work",
		members: "Members",
		serverSettings: "Server settings",
		signedOut: "Signed out",
		notFound: "Page not found",
		error: "Something went wrong"
	};
	// ../../../web/src/lib/copy/covers.ts
	var covers_exports = /* @__PURE__ */ __exportAll({
		CHANGE_LINK: () => CHANGE_LINK,
		CONNECTED: () => CONNECTED,
		CONNECTED_LINES: () => CONNECTED_LINES,
		COVERS_INTRO: () => COVERS_INTRO,
		COVERS_TITLE: () => COVERS_TITLE,
		MOVE_DOWN: () => MOVE_DOWN,
		MOVE_UP: () => MOVE_UP,
		NOT_SET_UP: () => NOT_SET_UP,
		ORDER_HEADINGS: () => ORDER_HEADINGS,
		PHOTO_FALLBACK: () => PHOTO_FALLBACK,
		READ_TERMS: () => READ_TERMS,
		SET_UP_LINK: () => SET_UP_LINK,
		SOURCE_NAMES: () => SOURCE_NAMES,
		SOURCE_TERMS: () => SOURCE_TERMS,
		TERMS_HEADING: () => TERMS_HEADING,
		TERMS_INTRO: () => TERMS_INTRO,
		USE_SOURCE: () => "Use"
	});
	/**
	* The "Covers and photos" admin page's strings, word for word from the
	* uploader mockup's deck (`docs/research/2026-12-09-uploader-mockup/copy.js`).
	* The source names and the switch's name prefix come from the mockup's
	* own markup (`app.html`, `SRC` and `sourceList`), which the deck leaves out.
	*
	* It has the same two readers as `deck.ts`, the page and the rendered
	* harness under Node's type-stripping loader, so it imports nothing and
	* every value is plain text. `deck-coverage.ts` checks every export.
	*/
	/** The page's title and `h1` (deck `as_title`). */
	var COVERS_TITLE = "Covers and photos";
	/** What the page does and how the order works (deck `as_intro`). */
	var COVERS_INTRO = "Choose where dubplate looks for album covers and artist photos, and in what order. For each album and artist, it tries the sources from the top and uses the first picture it finds. When someone changes a picture, they can choose from every source that’s turned on.";
	/** Each order list's heading (deck `as_covers` and `as_photos`), by the kind of picture it orders. */
	var ORDER_HEADINGS = {
		cover: "Album covers",
		photo: "Artist photos"
	};
	/** The fixed end of the photo order (deck `as_last`). */
	var PHOTO_FALLBACK = "If none of these has a photo of an artist, dubplate will show one of their album covers until someone adds a photo.";
	/** The terms section's heading and intro (deck `as_sources_head` and `as_sources_intro`). */
	var TERMS_HEADING = "Sources and their terms";
	var TERMS_INTRO = "What each source’s terms allow, and what it needs before you can turn it on.";
	/** The link to a source's own terms page (deck `as_read_terms`). */
	var READ_TERMS = "Read the full terms";
	/** A source whose account is not saved yet (deck `as_not_set_up`). */
	var NOT_SET_UP = "Not set up";
	/** A source whose account is saved and was checked (deck `as_connected`). */
	var CONNECTED = "Connected";
	/** The link to a source's setup page before and after its account is saved (deck `as_set_up_link` and `as_change_link`). */
	var SET_UP_LINK = "Set up";
	var CHANGE_LINK = "Change";
	/**
	* The order buttons and the switch, whose accessible names add the
	* source's name after these (deck `as_up` and `as_down`; the switch's
	* prefix is the mockup's markup).
	*/
	var MOVE_UP = "Move up";
	var MOVE_DOWN = "Move down";
	/** Each picture source's name, keyed by the server's source name (the mockup's `SRC`). */
	var SOURCE_NAMES = {
		files: "Uploaded files",
		cover_art_archive: "Cover Art Archive",
		wikimedia_commons: "Wikimedia Commons",
		discogs: "Discogs",
		deezer: "Deezer",
		spotify: "Spotify"
	};
	/** Each source's note on its terms (deck `t_*`), keyed by the server's source name. */
	var SOURCE_TERMS = {
		files: "The cover that comes with an upload, inside the files or beside them in the folder.",
		cover_art_archive: "A free archive of album covers, run by volunteers. It grants no license for its images and says to use them at your own risk.",
		wikimedia_commons: "The free media site behind Wikipedia. Each photo carries its own license, usually Creative Commons. dubplate saves each photo’s license and the photographer’s name, and shows them with the photo.",
		discogs: "Discogs says to keep its images no longer than you need them, and to show “Data provided by Discogs” with a link next to each one. dubplate saves the images it uses, and player apps can’t show that credit.",
		deezer: "Deezer doesn’t allow keeping copies of its images or combining them with other images. Its terms limit use to approved developers, though its API answers without a key.",
		spotify: "Spotify doesn’t allow storing its images, and allows cover art only next to Spotify’s own music, with a credit and a link back. It needs a Spotify app of your own, on an account with Premium."
	};
	/**
	* The success line on the return from a setup page (deck `su_connected`),
	* keyed by the source that was connected: the same sentence with each
	* service's name.
	*/
	var CONNECTED_LINES = {
		discogs: "Discogs is connected. Turn it on in the lists below when you’re ready.",
		spotify: "Spotify is connected. Turn it on in the lists below when you’re ready."
	};
	// ../../../web/src/lib/copy/setup.ts
	var setup_exports = /* @__PURE__ */ __exportAll({
		CONNECT_HEADING: () => CONNECT_HEADING,
		COPIED_VALUE: () => COPIED_VALUE,
		COPY_VALUE: () => COPY_VALUE,
		DOTS_ERROR: () => DOTS_ERROR,
		FIELD_HINTS: () => FIELD_HINTS,
		FIELD_LABELS: () => FIELD_LABELS,
		FRESH_BODY: () => FRESH_BODY,
		FRESH_HEAD: () => FRESH_HEAD,
		REDIRECT_ADDRESS: () => REDIRECT_ADDRESS,
		REFUSED_BODIES: () => REFUSED_BODIES,
		REFUSED_HEADS: () => REFUSED_HEADS,
		REMOVE_TOKEN: () => REMOVE_TOKEN,
		SAVE_AND_CHECK: () => SAVE_AND_CHECK,
		SETUP_BACK: () => SETUP_BACK,
		SETUP_BACK_NAV: () => SETUP_BACK_NAV,
		SETUP_CANCEL: () => SETUP_CANCEL,
		SETUP_PURPOSES: () => SETUP_PURPOSES,
		SETUP_STEPS: () => SETUP_STEPS,
		SETUP_TITLES: () => SETUP_TITLES,
		STEPS_HEADINGS: () => STEPS_HEADINGS
	});
	/**
	* The setup pages' strings: one page for each picture source that needs
	* an account, "Set up <service>" (the mockup's `COMPOSITION.md`, "Setup
	* pages"), word for word from the uploader mockup's deck
	* (`docs/research/2026-12-09-uploader-mockup/copy.js`). It follows
	* `deck.ts`'s rules, and `deck-coverage.ts` checks every export.
	*
	* A step's text keeps the deck's emphasis as three marks, since no copy
	* string may carry markup: `**bold**` for a label on the service's own
	* screen, `_italic_` for an example, and `[text]` for the step's one link
	* out of dubplate. `#lib/setup/marks.ts` reads them.
	*/
	/**
	* Each setup page's title and `h1` (deck `su_discogs_title` and
	* `su_spotify_title`), keyed by the `service` value the page's address
	* carries.
	*/
	var SETUP_TITLES = {
		discogs: "Set up Discogs",
		spotify: "Set up Spotify"
	};
	/** What dubplate does with each service, then what it takes (deck `su_discogs_purpose` and `su_spotify_purpose`). */
	var SETUP_PURPOSES = {
		discogs: "dubplate looks up album covers and artist photos on Discogs with a personal token from your Discogs account.",
		spotify: "dubplate looks up album covers and artist photos on Spotify by signing in as a Spotify app of your own. Making the app takes a Spotify account with Premium."
	};
	/** The back link's text, after a left caret (deck `su_back`), and its landmark's name (the mockup's markup). */
	var SETUP_BACK = "Covers and photos";
	var SETUP_BACK_NAV = "Breadcrumb";
	/** The steps' heading (deck `su_steps_head_token` and `su_steps_head`), by service. */
	var STEPS_HEADINGS = {
		discogs: "Get the token",
		spotify: "Make the app"
	};
	/** The fields' heading, the save, and the way back (deck `su_connect_head`, `su_save`, and `su_cancel`). */
	var CONNECT_HEADING = "Connect it";
	var SAVE_AND_CHECK = "Save and check";
	var SETUP_CANCEL = "Cancel";
	/** The control that clears a saved token (the spec's `as_remove_token`). */
	var REMOVE_TOKEN = "Remove token";
	/** What the redirect address's field and its copy control name (the mockup's `copyValue` label). */
	var REDIRECT_ADDRESS = "the redirect address";
	/** The sign-in check's alert (deck `su_fresh_head` and `su_fresh_body`). */
	var FRESH_HEAD = "Sign in again first";
	var FRESH_BODY = "To save a token, you need a recent sign-in. Sign in again, and you’ll come back to this page.";
	/**
	* Every step, its side notes, and its warnings, keyed by the deck's id
	* (`su_sp_*` for Spotify, `su_dc_*` for Discogs), in the marks the module
	* comment names.
	*/
	var SETUP_STEPS = {
		su_sp_1: "Open the [Spotify developer dashboard] and sign in with your Premium account.",
		su_sp_2: "Select **Create app**.",
		su_sp_3: "In **App name**, enter **dubplate**. In **App description**, enter what it’s for, such as _Album covers and artist photos for our music library_. Leave **Website** empty.",
		su_sp_4: "In **Redirect URIs**, enter this address, then select **Add**:",
		su_sp_4_note: "dubplate never uses this address, but Spotify won’t save the app without one.",
		su_sp_5: "Select **I understand and agree with Spotify’s Developer Terms of Service and Design Guidelines**, then select **Save**.",
		su_sp_6: "On the app’s **Basic Information** page, under **Credentials**, copy the **Client ID** and paste it below.",
		su_sp_6_note: "The page also lists **App scopes**. dubplate needs none of them, so leave them as they are.",
		su_sp_7: "Reveal the **Client secret**, then copy it and paste it below.",
		su_sp_7_warn: "The secret shows as dots until you reveal it. Copying the dots won’t work.",
		su_dc_1: "Open your [Discogs developer settings] and sign in.",
		su_dc_2: "If the page shows a token, copy it. If it doesn’t, select **Generate new token**, then copy the token.",
		su_dc_2_warn: "Generating a new token stops the old one working. If another app already uses your token, copy the one shown instead.",
		su_dc_3: "Paste the token below."
	};
	/** Each field's label, keyed by the value name `set_source_token` takes (deck `su_client_id`, `su_client_secret`, and `su_token`). */
	var FIELD_LABELS = {
		client_id: "Client ID",
		client_secret: "Client secret",
		token: "Token"
	};
	/**
	* Each field's expected shape, shown under it and, for a value of the
	* wrong shape, as its error (deck `su_client_id_hint`,
	* `su_client_secret_hint`, and `su_token_hint`).
	*/
	var FIELD_HINTS = {
		client_id: "32 letters and digits",
		client_secret: "32 letters and digits, once you reveal it",
		token: "40 letters and digits"
	};
	/** A secret pasted as the dots a hidden field shows (deck `su_dots_error`). */
	var DOTS_ERROR = "Those are the hidden dots, not the secret. In Spotify, reveal the Client secret, then copy and paste it again.";
	/**
	* The error alert when the service refuses the values (deck
	* `su_refused_head` and `su_refused_body` for Spotify). The deck has no
	* Discogs pair, so Discogs' takes the same head with its name and names
	* its one likeliest cause.
	*/
	var REFUSED_HEADS = {
		discogs: "Discogs didn’t accept this token",
		spotify: "Spotify didn’t accept these credentials"
	};
	var REFUSED_BODIES = {
		discogs: "Check that you copied the whole token from your Discogs developer settings, then paste it again.",
		spotify: "Check that the Client ID matches the one in Spotify, then reveal and copy the Client secret again."
	};
	// ../../../web/src/lib/copy/upload.ts
	var upload_exports = /* @__PURE__ */ __exportAll({
		DROP: () => DROP,
		EARLIER: () => EARLIER,
		EMPTY: () => EMPTY,
		INCOMPLETE: () => INCOMPLETE,
		INTRO: () => INTRO,
		INTRO_IOS: () => INTRO_IOS,
		IOS: () => IOS,
		KINDS: () => KINDS,
		LIST: () => LIST,
		NAMES: () => NAMES$1,
		NO_MATCH: () => NO_MATCH,
		READY: () => READY,
		REFUSED: () => REFUSED,
		SENDING: () => SENDING,
		SOURCE: () => SOURCE,
		SOURCE_LABELS: () => SOURCE_LABELS,
		STATUS_LINES: () => STATUS_LINES,
		UPLOAD_TITLE: () => UPLOAD_TITLE,
		WAITING: () => WAITING,
		WRONG: () => WRONG
	});
	/**
	* The upload page's strings, word for word from the uploader mockup's
	* deck (`docs/research/2026-12-09-uploader-mockup/copy.js`), where the
	* deck outranks the older copy contract. `INTRO` is the wording the
	* intake spec's "The wire" gives it.
	*
	* It has the same two readers as `deck.ts`, the page and the rendered
	* harness under Node's type-stripping loader, so it imports nothing and
	* every value is plain text. `deck-coverage.ts` checks every export, and
	* every export is a string or a flat dictionary of strings: a deck
	* string with bold words is split at them, and a counted string at its
	* count, so the page composes them and no export is a function.
	*/
	/** The page's title and `h1` (deck `title`). */
	var UPLOAD_TITLE = "Add music";
	/**
	* The page's opening line (deck `intro`), split around its two bold
	* runs. The page puts the served site name between `lead` and `accepts`,
	* as in "The Wright Family library accepts": the library's name says whose
	* rule this is.
	*/
	var INTRO = {
		lead: "The ",
		accepts: " library accepts ",
		format: "lossless FLAC",
		middle: " files, CD quality or better. Upload whole albums as a folder, a .zip file, or individual files, up to ",
		size: "4\xA0GB",
		tail: " each. dubplate looks for a cover for each album."
	};
	/** The line an iPhone or iPad adds to the intro (deck `intro_ios`), split around its bold run. */
	var INTRO_IOS = {
		lead: "On an iPhone or iPad, a ",
		zip: ".zip",
		tail: " file of the album is easiest, but you can also choose the files."
	};
	/** The drop target and its buttons (deck `drop_*`, `choose_*`, `drag_cover`). */
	var DROP = {
		heading: "Drop albums anywhere on this page",
		or: "or",
		chooseFiles: "Choose files",
		chooseFolder: "Choose a folder",
		hint: "Each folder or .zip file becomes one album. Individual files you choose together also become one album.",
		cover: "Drop to upload"
	};
	/** The iPhone and iPad path (deck `choose_ios`, `ios_hint`, `what_can`), the hint split around its bold runs. */
	var IOS = {
		choose: "Choose from Files",
		hintLead: "To pick several songs at once, tap ",
		hintMore: "⋯",
		hintMiddle: " in the picker, then ",
		hintSelect: "Select",
		hintTail: ".",
		whatCan: "What can I upload?"
	};
	/** The empty state's line beside its photo (deck `empty`). */
	var EMPTY = "No albums yet. Upload the first one.";
	/** The list of albums picked and not yet sent (deck "Before upload"). */
	var READY = {
		heading: "Ready to upload",
		addAs: "Add as",
		more: "More for",
		differentSource: "Choose a different source",
		remove: "Remove",
		startOver: "Start over",
		uploadOne: "Upload the album",
		uploadLead: "Upload ",
		albums: " albums",
		tracks: " tracks",
		track: " track",
		files: " files",
		file: " file",
		zip: "A .zip",
		heldOne: "1 more album is ready to upload.",
		heldMany: " more albums are ready to upload."
	};
	/** The three answers to "Add as" (deck `kind_*`). */
	var KINDS = {
		album: "An album",
		unlisted: "Unlisted music",
		tracks: "Separate tracks"
	};
	/**
	* The source question (deck `source_q`, `source_hint`, `store_*`), with
	* the note field's label and the required answer's error, which the
	* deck lacks. Every string here that the deck lacks is listed in the
	* pull request that added it, for the uploader sitting.
	*/
	var SOURCE = {
		question: "Where did this music come from?",
		hint: "Your answer applies to everything you’re uploading. The group asks so that this library has only music its members own.",
		storeLabel: "Where you bought it",
		optional: "(optional)",
		storePlaceholder: "A store name or link",
		noteLabel: "A note",
		required: "Choose where this music came from."
	};
	/**
	* The source question's seven short answers (deck `tl_*`), keyed by the
	* value `create_submission` stores (`internal/intake/gate/manifest.go`),
	* in the order the page shows them.
	*/
	var SOURCE_LABELS = {
		bought: "Paid download",
		free_download: "Free download",
		cd: "My CD",
		vinyl: "My vinyl or tape",
		own_recording: "My recording",
		gift: "A gift",
		other: "Other"
	};
	/** The two name forms (deck `unlisted_*`, `tracks_*`, `f_*`). */
	var NAMES$1 = {
		unlistedHeading: "Unlisted music",
		unlistedWhat: "Use this for music that isn’t a published album, such as a live recording, a demo, or a mixtape. It’s added to Unlisted music, a separate section of this library, under the names you give it.",
		tracksHeading: "Name each track",
		tracksWhat: "Separate tracks are added to Unlisted music under the names you give them. These names come from your files. Correct any that are wrong.",
		artist: "Artist",
		album: "Album",
		title: "Title",
		year: "Year",
		track: "Track"
	};
	/**
	* A refused manifest (deck `wrong_*`): the heading, the not-FLAC body
	* split at its count, and the label before a reason's next step. The
	* deck words the body for more than one file; `oneNotFlac` is its
	* singular.
	*/
	var WRONG = {
		heading: "Nothing was uploaded",
		notFlacTail: " of these files aren’t FLAC, and the ",
		oneNotFlac: "1 of these files isn’t FLAC, and the ",
		acceptsOnly: " library accepts only lossless FLAC.",
		next: "Next:"
	};
	/**
	* "Your uploads" (deck "The list"): the heading, the overall line split
	* at its counts, the summary of uploads that need the member split at
	* its count, the screen switch, the fold, and Cancel, whose narrow form
	* is a × named `cancelNarrow`.
	*/
	var LIST = {
		heading: "Your uploads",
		overallLead: "Uploading ",
		overallAlbums: " albums, ",
		overallAlbum: " album, ",
		of: " of ",
		mb: " MB",
		allDone: "All done. You can close this page.",
		needOne: "1 upload needs your attention",
		needMany: " uploads need your attention",
		wake: "Keep my screen on while uploading",
		earlier: "Earlier",
		cancel: "Cancel",
		cancelNarrow: "Cancel this upload"
	};
	/**
	* A row while its bytes are in flight (deck "Uploading"), each counted
	* or bold string split where the page composes it. `pausedMade` and
	* `pausedTail` hold `paused_more` around its byte count and file count,
	* and `mismatch*` hold `mismatch` around the file it names.
	*/
	var SENDING = {
		uploadingLead: "Uploading, ",
		waiting: "Waiting to upload",
		stopped: "Upload stopped",
		stoppedLead: "The connection was interrupted. Nothing you uploaded is lost. Check that you’re online, and then select ",
		stoppedResume: "Resume",
		stoppedTail: ". The upload continues from where it stopped.",
		resume: "Resume",
		paused: "Paused because the page was closed",
		pausedMade: " MB uploaded. To finish, choose the same ",
		pausedTail: " files again.",
		pausedTailOne: " file again.",
		pickAgain: "Choose the files again",
		mismatchLead: "“",
		mismatchMiddle: "” isn’t part of this upload. Choose the same ",
		mismatchTail: " files as before.",
		mismatchTailOne: " file as before.",
		signedOutHeading: "You’re signed out",
		signedOut: "Sign in again to continue. Your uploads stay on this page so that you can finish them.",
		signInAgain: "Sign in again"
	};
	/**
	* The status line of a row the server has taken past its bytes (deck
	* `st_*`), keyed by the submission's state (`internal/intake/submission.go`);
	* `checkingZip` is a `.zip`'s `checking` line.
	*/
	var STATUS_LINES = {
		checking: "Checking the files",
		checkingZip: "Unpacking and checking the files",
		check_unfinished: "The check didn’t finish",
		matching: "Looking up the album",
		match_unavailable: "Can’t look up albums right now",
		pushed_back: "Not found on MusicBrainz",
		accepted: "Found. It’s being added to this library.",
		acceptedUnlisted: "Being added to Unlisted music",
		slow: "Taking longer than usual"
	};
	/**
	* What a row that waits on a check or a lookup says under its status
	* (deck "Checking and matching"): the reassurance, the one action that
	* tries again, and Cancel the upload.
	*/
	var WAITING = {
		unfinishedMore: "Your album uploaded safely, so you don’t need to upload it again.",
		checkAgain: "Check again",
		unavailableMore: "The service that identifies albums isn’t responding. Your album uploaded safely and is saved here. Try looking it up again later.",
		lookAgain: "Look it up again",
		slowMore: "This page keeps checking, and you don’t need to do anything.",
		cancelUpload: "Cancel the upload"
	};
	/**
	* An album MusicBrainz didn't find (deck "No match"): the panel, the
	* fold of other fixes, and the form that sends it to Unlisted music,
	* whose fields take the `NAMES` labels.
	*/
	var NO_MATCH = {
		more: "dubplate uses MusicBrainz, a free music database, to name and organize albums. MusicBrainz couldn’t find this one. If it’s a home recording, a bootleg, or something else MusicBrainz won’t list, add it as unlisted music.",
		addUnlisted: "Add as unlisted music",
		otherWays: "It’s a published album",
		publishedMore: "Check the artist and album names in your files, fix any typos, and upload it again. If the names are right, MusicBrainz may not have the album yet. Anyone can add it there with a free account, and then you can look it up again here.",
		fixNames: "Fix the names and upload again",
		addToMusicBrainz: "Add it to MusicBrainz",
		formHead: "Add as unlisted music",
		formWhat: "It’s added to Unlisted music under the names you enter here. You don’t need to upload it again.",
		formFilled: "These names come from your files. Correct any that are wrong.",
		back: "Back"
	};
	/**
	* An upload that didn't go in (deck "Didn’t go in"). The counted line
	* ("2 of 8 tracks are below CD quality") is split at its counts, with
	* the reason's own label after it; `tracksIs` and `trackIs` are its
	* singulars, and `showTrack` the singular of "Show the 8 tracks". A
	* refusal of the whole upload says its reason's label, except a twin,
	* which says `duplicate`.
	*/
	var REFUSED = {
		of: " of ",
		tracksAre: " tracks are ",
		tracksIs: " tracks is ",
		trackIs: " track is ",
		more: "None of this album was added. dubplate adds an album only when every track is accepted.",
		next: "Next:",
		showLead: "Show the ",
		showTracks: " tracks",
		showTrack: " track",
		dismiss: "Dismiss",
		duplicate: "Already in this library",
		duplicateMore: "You don’t need to upload it again."
	};
	/** How a finished upload reads in "Earlier" (deck `e_*`); an admitted album's row reads `accepted` too. */
	var EARLIER = {
		accepted: "In this library",
		cancelled: "Cancelled",
		expired: "Expired. The upload didn’t finish in time, so dubplate deleted its files."
	};
	/**
	* An album that went in with tracks missing (the catalog spec's
	* "Words"). Its status line is split at its two counts, found and in
	* the release, while it is accepted and once it is in this library. The
	* detail panel lists each missing track under `missing`, as its position
	* and title, with the disc and `disc` before the position on an album of
	* more than one disc.
	*/
	var INCOMPLETE = {
		foundLead: "Found, with ",
		inLead: "In this library, with ",
		of: " of ",
		foundTail: " tracks. It’s being added to this library.",
		inTail: " tracks",
		missing: "Missing tracks",
		disc: "-",
		title: ". "
	};
	// ../../../web/src/lib/copy/playback.ts
	var playback_exports = /* @__PURE__ */ __exportAll({
		ADMIN_APP_PASSWORDS_EMPTY: () => ADMIN_APP_PASSWORDS_EMPTY,
		ADMIN_LIST_COLUMNS: () => ADMIN_LIST_COLUMNS,
		ADMIN_SEES: () => ADMIN_SEES,
		APP_PASSWORDS_EMPTY: () => APP_PASSWORDS_EMPTY,
		APP_PASSWORDS_LEAD: () => APP_PASSWORDS_LEAD,
		APP_PASSWORDS_TITLE: () => APP_PASSWORDS_TITLE,
		CAP_LABEL: () => CAP_LABEL,
		DURATION_LABEL: () => DURATION_LABEL,
		LISTENING_VOLUME_TITLE: () => LISTENING_VOLUME_TITLE,
		MAKE_APP_PASSWORD: () => MAKE_APP_PASSWORD,
		MEMBERS_APP_PASSWORDS_TITLE: () => MEMBERS_APP_PASSWORDS_TITLE,
		NAME_HINT: () => NAME_HINT,
		NAME_LABEL: () => NAME_LABEL,
		NEVER_USED: () => NEVER_USED,
		NOT_USED_TAG: () => NOT_USED_TAG,
		REMOVE_APP_PASSWORD: () => REMOVE_APP_PASSWORD,
		SAVED: () => SAVED,
		SHARED_BY: () => SHARED_BY,
		SHARED_LINK: () => SHARED_LINK,
		SHARE_EXPIRED: () => SHARE_EXPIRED,
		SHARE_PAUSED: () => SHARE_PAUSED,
		SHOWN_ONCE: () => SHOWN_ONCE,
		TRACKS_HEADING: () => TRACKS_HEADING,
		TRACK_LABEL: () => TRACK_LABEL,
		TRACK_NOT_READY: () => TRACK_NOT_READY,
		UNREADABLE_LINE: () => UNREADABLE_LINE,
		VOLUME_COLUMNS: () => VOLUME_COLUMNS,
		VOLUME_EMPTY: () => VOLUME_EMPTY,
		VOLUME_NOTICE_LABEL: () => VOLUME_NOTICE_LABEL,
		atCapLine: () => atCapLine,
		capHintLine: () => capHintLine,
		capSavedLine: () => capSavedLine,
		confirmAdminRemoveLine: () => confirmAdminRemoveLine,
		confirmRemoveAppPasswordLine: () => confirmRemoveAppPasswordLine,
		removedAppPasswordLine: () => removedAppPasswordLine,
		serverAddressLine: () => serverAddressLine,
		usernameLine: () => usernameLine,
		weekStreamsLine: () => weekStreamsLine
	});
	/**
	* The playback pages' strings (app passwords, the admin's pages, and the
	* share page), word for word from the playback
	* spec's "Words" (`docs/specs/2026-12-16-playback.md`). It follows
	* `deck.ts`'s rules, and `deck-coverage.ts` checks every export. The
	* page's confirm step reuses the deck's `CONFIRM_CANCEL`, and its copy
	* control reuses `COPY_VALUE` and `COPIED_VALUE` from `setup.ts`.
	*/
	/** The page's title and its `h1`. */
	var APP_PASSWORDS_TITLE = "App passwords";
	/** The page's lead, beneath the title. */
	var APP_PASSWORDS_LEAD = "Music apps sign in with an app password. Make one for each app or device.";
	/**
	* What the admin sees (ruling 5). The spec writes it as "Admins see how
	* much music each of your app passwords has streamed or downloaded, as
	* totals. They don't see which songs." and the deck's rule curls its
	* apostrophe.
	*/
	var ADMIN_SEES = "Admins see how much music each of your app passwords has streamed or downloaded, as totals. They don’t see which songs.";
	/** The name field's label and its hint, and the button that makes one. */
	var NAME_LABEL = "Name";
	var NAME_HINT = "For example, Amperfy on my phone";
	var MAKE_APP_PASSWORD = "Make an app password";
	/** The line over a new password, which the page shows only in the answer that made it. */
	var SHOWN_ONCE = "Copy this password now. dubplate shows it only once.";
	/** The username a music app signs in with, beside the new password. */
	function usernameLine(username) {
		return `Username: ${username}`;
	}
	/** The address a music app connects to, beside the new password. */
	function serverAddressLine(url) {
		return `Server address: ${url}`;
	}
	/** A row's remove control; its accessible name adds the app password's name. */
	var REMOVE_APP_PASSWORD = "Remove";
	/** The confirm step's question for a removal. */
	function confirmRemoveAppPasswordLine(name) {
		return `Remove ${name}? Apps that use it stop signing in.`;
	}
	/** What the page says in place of the form once the member holds the cap. */
	function atCapLine(n) {
		return `You have ${n} app passwords, the most this library allows. Remove one to make another.`;
	}
	/** The tag on an app password no app has signed in with for 90 days. */
	var NOT_USED_TAG = "Not used in 90 days";
	/** The line on an app password sealed under a key this server no longer holds. */
	var UNREADABLE_LINE = "This app password stopped working when dubplate was restored. Remove it and make a new one.";
	/** The list's empty state. */
	var APP_PASSWORDS_EMPTY = "No app passwords yet.";
	/** The admin list's title and `h1`, and the link to it from the listening volume view. */
	var MEMBERS_APP_PASSWORDS_TITLE = "Members’ app passwords";
	/** The admin list's column headings, in order. */
	var ADMIN_LIST_COLUMNS = {
		name: "Name",
		member: "Member",
		made: "Made",
		lastUsed: "Last used",
		addresses: "Addresses in 7 days",
		remove: "Remove"
	};
	/** The admin list's empty state. */
	var ADMIN_APP_PASSWORDS_EMPTY = "No member has an app password yet.";
	/** A Last used cell for an app password no music app has signed in with. */
	var NEVER_USED = "Never";
	/** The admin's confirm step for removing a member's app password. */
	function confirmAdminRemoveLine(name, member) {
		return `Remove ${name}, ${member}’s app password? Apps that use it stop signing in.`;
	}
	/** The cap override field's label, under the member's name. */
	var CAP_LABEL = "App passwords allowed";
	/** The cap override field's hint, naming the library's own limit. */
	function capHintLine(n) {
		return `Leave empty to use the library’s limit of ${n}.`;
	}
	/** The success line for a saved cap override. */
	function capSavedLine(member) {
		return `Saved ${member}’s limit.`;
	}
	/** The volume view's title and its `h1`. */
	var LISTENING_VOLUME_TITLE = "Listening volume";
	/** The volume view's column headings, in order. */
	var VOLUME_COLUMNS = {
		member: "Member",
		source: "App password or share",
		sent: "Sent in 24 hours",
		tracks: "Tracks in 24 hours"
	};
	/** The source cell for a row a shared link sent, which has no name of its own. */
	var SHARED_LINK = "Shared link";
	/** The week's streams, one total for everyone (ruling 5). */
	function weekStreamsLine(n) {
		return `Streams this week, everyone: ${n.toLocaleString()}`;
	}
	/** The volume view's empty state. */
	var VOLUME_EMPTY = "Nothing streamed in the last 24 hours.";
	/** The volume notice setting's label. */
	var VOLUME_NOTICE_LABEL = "Tell me when a member streams more tracks in a day than";
	/** The first half of a saved setting's line; the deck's `SETTING_APPLY` line follows it. */
	var SAVED = "Saved.";
	/** The success line for the admin's removal of a member's app password. */
	function removedAppPasswordLine(name, member) {
		return `Removed ${name}, ${member}’s app password.`;
	}
	/** The line naming who shared the album or song; the member's display name follows it. */
	var SHARED_BY = "Shared by";
	/** The share page's line for a link whose share has expired, been deleted, or never stood. */
	var SHARE_EXPIRED = "This link has expired.";
	/** The share page's line for a share paused at its listener limit. */
	var SHARE_PAUSED = "This link is paused.";
	/**
	* A shared track whose copies the server has not made yet. The spec
	* writes it as "This track isn't ready yet." and the deck's rule curls
	* its apostrophe.
	*/
	var TRACK_NOT_READY = "This track isn’t ready yet.";
	/** The tracklist's visually hidden labels, which a screen reader reads before a track's number and its length. */
	var TRACK_LABEL = "Track";
	var DURATION_LABEL = "Duration";
	/** The share page's heading over its tracklist, the identity spec's word for the back-cover card. */
	var TRACKS_HEADING = "Tracklist";
	// ../../../web/src/lib/copy/memberstate.ts
	var memberstate_exports = /* @__PURE__ */ __exportAll({ MEMBER_STATE: () => MEMBER_STATE });
	/**
	* The member-state pages' strings and the header's navigation, word for
	* word from the mockup's deck
	* (`docs/research/2026-12-19-member-state-mockup/copy.js`) and keyed as
	* it is, so the two compare key by key. A line that names an album, a
	* playlist, a member, or a count is a function. It follows `deck.ts`'s rules,
	* imports nothing, and `deck-coverage.ts` checks every export.
	*/
	/** Joins names as a sentence lists them: "Ana and Rob", "Ana, Mara, and Rob". */
	var NAMES = new Intl.ListFormat("en-US", { type: "conjunction" });
	var MEMBER_STATE = {
		nav_label: "Main",
		nav_add: "Add music",
		nav_albums: "Your albums",
		nav_playlists: "Playlists",
		nav_apps: "App passwords",
		nav_admin: "Admin",
		nav_members: "Members",
		nav_settings: "Server settings",
		nav_art: "Covers and photos",
		nav_volume: "Listening volume",
		nav_all_apps: "Members’ app passwords",
		nav_menu: "Menu",
		nav_sign_out: "Sign out",
		nav_dark: "Dark theme",
		al_title: "Your albums",
		al_lead: "Albums you added to this library. A note you add appears with the album in music apps that show album notes.",
		al_tab_mine: "Added by you",
		al_tab_all: "All albums",
		al_tabs_label: "Albums to show",
		al_find: "Find an album by artist or title",
		al_count: (n) => n === 1 ? "1 album" : `${n.toLocaleString("en-US")} albums`,
		al_more: "Show more",
		al_shown: (n, total) => `Showing ${n} of ${total.toLocaleString("en-US")}`,
		/**
		* When an album came in and where from. `who` added it, null for the
		* reader, whom `byYou` names in a list that holds other members' albums.
		*/
		al_meta: (when, src, who, byYou = false) => {
			const whose = who === null ? "your" : `${who}’s`;
			const thing = {
				cd: "CD",
				vinyl: "vinyl",
				bought: "download",
				own_recording: "own recording"
			}[src];
			const added = who === null && byYou ? "Added by you" : "Added";
			if (thing !== void 0) return `${added} ${when}, from ${whose} ${thing}`;
			return who === null ? `${added} ${when}` : `Added by ${who} on ${when}`;
		},
		al_write: "Add note",
		al_edit: "Edit note",
		al_note_label: "Note",
		al_note_hint: (line) => `Music apps show your note with the album, followed by “${line}”`,
		al_note_hint_admin: (who, line) => `${who} added this album. Music apps show the note followed by “${line}”`,
		/** The line music apps show after a note, which `internal/subsonic/albuminfo.go` writes. */
		al_line: (src, who) => {
			return {
				cd: `From ${who}’s CD.`,
				vinyl: `From ${who}’s vinyl.`,
				bought: `From ${who}’s download.`,
				own_recording: `${who}’s own recording.`
			}[src] ?? `Added by ${who}.`;
		},
		al_note_count: (n) => `${n} of 500 characters`,
		al_save: "Save",
		al_cancel: "Cancel",
		al_remove: "Remove note",
		al_saved: (album) => `Saved the note on ${album}.`,
		al_removed: (album) => `Removed the note from ${album}.`,
		al_too_long: (n) => `This note is ${n} characters. Shorten it to 500 or fewer.`,
		al_empty: "No albums yet.",
		al_empty_link: "Add music",
		al_none_found: (q) => `No albums match “${q}”.`,
		pl_title: "Playlists",
		pl_lead: "Make playlists and add songs in your music app. On this page, choose who else can edit the playlists you own.",
		pl_mine: "Your playlists",
		pl_shared: "Shared with you",
		pl_meta: (songs, time) => `${songs === 1 ? "1 song" : `${songs} songs`}, ${time}`,
		pl_only_you: "Only you can edit this playlist.",
		pl_editors: (names) => `${NAMES.format(names)} can also edit this playlist.`,
		pl_owner: (who) => `${who}’s playlist. You can edit it.`,
		pl_who: "Who can edit",
		pl_who_named: (name) => `Who can edit ${name}`,
		pl_panel_head: (name) => `Who can edit ${name}`,
		pl_panel_hint: "Editors can add, remove, and reorder songs in their music app. Only you can rename or delete the playlist or change who can edit it.",
		pl_save: "Save",
		pl_cancel: "Cancel",
		/** What a save did; `names` is every editor the playlist now has. */
		pl_saved: (name, names) => names.length > 0 ? `${NAMES.format(names)} can now edit ${name}.` : `Only you can edit ${name} now.`,
		pl_leave: "Leave",
		pl_leave_q: (name, who) => `Leave ${name}? You can’t edit it again unless ${who} adds you.`,
		pl_leave_confirm: "Leave playlist",
		pl_keep: "Cancel",
		pl_leave_named: (name) => `Leave ${name}`,
		pl_left: (name) => `You left ${name}.`,
		pl_no_members: "There are no other members yet.",
		pl_empty: "You don’t have any playlists yet.",
		pl_empty_next: "Playlists you make in a music app appear here.",
		pl_shared_empty: "No one has shared a playlist with you yet."
	};
	// ../../../web/src/lib/copy/pictures.ts
	var pictures_exports = /* @__PURE__ */ __exportAll({
		PICKER: () => PICKER,
		ROW_PICTURES: () => ROW_PICTURES
	});
	/**
	* The picture strings of an accepted upload's row: its cover, its
	* artists' photos, and the picker. Each is word for word from the
	* uploader mockup's deck (`docs/research/2026-12-09-uploader-mockup/copy.js`),
	* groups "Pictures on a matched row" and "The picture picker". The deck's
	* sample names (Millie Small, My Boy Lollipop, Discogs) are where the row
	* puts its own.
	*
	* It follows `upload.ts`'s rules: it imports nothing, every value is
	* plain text, and every export is a string or a flat dictionary of
	* strings. A deck string that carries a name or a count is split there,
	* so the row composes it and no export is a function. `deck-coverage.ts`
	* checks every export.
	*/
	/** The lines a row's pictures panel shows (deck `pic_*`). */
	var ROW_PICTURES = {
		/** `pic_finding`, before the artist's name. */
		findingLead: "Looking for a photo of ",
		/** `pic_new`, after the artist's name. */
		newTail: " is new to this library.",
		changePhoto: "Change photo",
		changeCover: "Change cover",
		addPhoto: "Add photo",
		/** `pic_comp`, after the count of new artists and around the count with photos. */
		compilationMiddle: " artists on this album are new to this library. dubplate found photos of ",
		compilationTail: " of them.",
		/** The compilation's list of found photos, by its accessible name. */
		photosFound: "Photos found",
		/** `pic_comp_rest`, before the names that have no photo yet. */
		noPhotoYet: "No photo yet:",
		/** `pic_fallback`, around the artist's name. */
		fallbackLead: "dubplate couldn’t find a photo of ",
		fallbackTail: ". Until someone adds one, dubplate will show one of their album covers instead.",
		/** `pic_unlisted`, around the artist's name. */
		unlistedLead: "dubplate doesn’t look up unlisted music, so it can’t find a photo of ",
		unlistedTail: ". You can add one."
	};
	/** The picker's lines (deck `pk_*`). */
	var PICKER = {
		/** `pk_photo_head`, before the artist's name. */
		photoHeadLead: "Choose a photo of ",
		/** `pk_cover_head`, before the album's title. */
		coverHeadLead: "Choose a cover for ",
		sharedPhoto: "Everyone in the group sees the photo you choose.",
		sharedCover: "Everyone in the group sees the cover you choose.",
		/** `pk_searching`, before the names of the sources still out. */
		searchingLead: "Still looking on ",
		inUse: "In use now",
		fromFiles: "From your files",
		albumCover: "Album cover",
		usePhoto: "Use this photo",
		useCover: "Use this cover",
		upload: "Upload your own",
		/** The button under `upload` that opens the device's file picker. */
		chooseImage: "Choose a picture",
		uploadHint: "JPEG, PNG, or WebP, at least 500\xA0×\xA0500 pixels.",
		/** `pk_none`, around the artist's name. */
		noneLead: "dubplate couldn’t find a photo of ",
		noneTail: ". You can upload one, or keep the album cover for now.",
		keepPhoto: "Keep the current photo",
		keepCover: "Keep the current cover",
		keepAlbum: "Keep the album cover",
		/** The sign between a candidate's width and height, spaced as the deck spaces it. */
		by: "\xA0×\xA0",
		/** The word that joins the last two sources still out. */
		and: "and"
	};
	Object.defineProperty(exports, "covers", {
		enumerable: true,
		get: () => covers_exports
	});
	Object.defineProperty(exports, "deck", {
		enumerable: true,
		get: () => deck_exports
	});
	Object.defineProperty(exports, "memberstate", {
		enumerable: true,
		get: () => memberstate_exports
	});
	Object.defineProperty(exports, "pictures", {
		enumerable: true,
		get: () => pictures_exports
	});
	Object.defineProperty(exports, "playback", {
		enumerable: true,
		get: () => playback_exports
	});
	Object.defineProperty(exports, "setup", {
		enumerable: true,
		get: () => setup_exports
	});
	Object.defineProperty(exports, "upload", {
		enumerable: true,
		get: () => upload_exports
	});
	return exports;
})({});
