-- The kind of album a person says an upload is, beside the names they
-- enter for it. Only an album with no release takes it, and one with none
-- given is an album. song is no choice, since only an album of one
-- separate track is a song.
ALTER TABLE submissions ADD COLUMN entered_kind TEXT CHECK (entered_kind IN (
	'album', 'ep', 'single', 'live', 'compilation', 'mixtape', 'dj_mix', 'soundtrack', 'remixes', 'demo', 'spoken_word'
));
