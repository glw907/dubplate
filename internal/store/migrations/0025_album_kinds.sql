-- What an album is, as MusicBrainz types its release. kind is the main
-- kind, which the server shows, and other_kinds a JSON list of the rest,
-- in the order they are shown. An album of one separate track is a song.
-- compilation is 1 when the release is credited to Various Artists,
-- whatever its kinds. disc_titles is a JSON list of
-- {"disc":N,"title":"..."}, one for each disc that has a title.
ALTER TABLE albums ADD COLUMN kind TEXT NOT NULL DEFAULT 'album' CHECK (kind IN (
	'album', 'ep', 'single', 'live', 'compilation', 'mixtape', 'dj_mix', 'soundtrack', 'remixes', 'demo', 'spoken_word', 'song'
));
ALTER TABLE albums ADD COLUMN other_kinds TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(other_kinds));
ALTER TABLE albums ADD COLUMN compilation INTEGER NOT NULL DEFAULT 0 CHECK (compilation IN (0, 1));
ALTER TABLE albums ADD COLUMN disc_titles TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(disc_titles));

UPDATE albums SET kind = 'song' WHERE unit = 'track';
