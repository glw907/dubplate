# Streaming to iPhones: what to send and how to make it

Research for the transcoding spec that amends the streamer spec's "Streaming and transcoding"
section (`docs/specs/2026-09-07-streamer-2-0-design.md`, lines 511 to 589). Gathered 2026-11-29.

Geoff's rulings, all 2026-11-29: Opus is the preferred lossy format, and MP3 is the fallback for
listeners who need it. iOS is the most important streaming platform. Only the current iOS (27)
matters, and older versions can go for a simpler design. A Go library is preferred over an outside
program (draft record 0047). The design should be "the least complex, most common, and cleanest
option", and ffmpeg may be taken as an outside dependency if needed. Copies can be made ahead of
time, because "space is cheap". The goals are the current iOS, a simple and streamlined
architecture, and quality music, with Amperfy and the other major iOS apps supported and room to
grow. Day-to-day streaming over cellular, on iOS and Android, has to work well.

Every source repo was cloned shallow into the session scratchpad and read with grep and sed. None
was built or run. App Store and release-note claims are the developers' own words, not tests.

## What every iPhone app can play

The original FLAC file plays in every iOS app checked, served as a plain file with ranges.

- Amperfy decodes FLAC through Apple's AudioToolbox, by way of the AudioStreaming library
  (Amperfy `dd74c681`, AudioStreaming 1.4.5).
- Apple's player (AVPlayer) has played FLAC since iOS 11. Swiftfin and Jellyfin Web both send
  FLAC to it untouched.
- Every open-source Subsonic app read for this report offers an "original" or `format=raw` choice.

MP3 is the other format no app has trouble with. Amperfy asks for it by default. flo and Songr
transcode to MP3 only, and flo says why: "Currently the output format is MP3 due to compatibility
issues" (`flo/Navigation/PreferencesView.swift:388` at `3922f15`).

## Where Opus fails on iPhones

Opus splits the iOS apps into two groups.

Apps that bring their own decoder play Ogg Opus: Minidisc (an AudioStreaming fork with libopus),
Naviamp and iSub (the BASS library), Primuse (FFmpeg), and SideDeck (libopusfile). Naviamp even
defaults to Opus at 192 kbps on cellular (`AppSettings.kt:526` at `57e2bf6`).

Apps on Apple's stack do not, or do so only under conditions.

1. Amperfy can't decode Opus at all. AudioStreaming sends every Ogg stream to a Vorbis decoder,
   which fails silently on Opus (AudioStreaming issue #137, open; Amperfy #626, #672, #914).
2. Substreamer's docs say "iOS cannot play Opus-in-Ogg (which is what every server outputs)" and
   that Opus works on iOS only inside MP4 (`SERVERS.md:351`, `README.md:119` at `9ed2eb0`).
3. An Apple engineer said on the developer forums (thread 759210) that Opus plays only in MP4,
   from iOS 17 on. Apple's iOS 27 release notes say nothing about Opus or Ogg.
4. Jellify switched to sending Ogg Opus as-is after a test on the iOS 27 simulator (PR #1547), then
   reverted 4.5 hours later: "Opus in Ogg fails to play on iOS when streamed as is" (PR #1564).
5. Navidrome limits Safari to MP3 when it transcodes. Its comment says Safari "cannot reliably
   stream Ogg containers (reports canPlayType support but fails on non-seekable transcoded
   streams)", while Ogg "direct play works fine since the server can handle range requests"
   (`ui/src/transcode/browserProfile.js:21` at `c28cbc3`, PR #5171).
6. Shelv, on Apple's player, downloads a transcoded Opus track to a local file before playing it
   (`docs/precache.md:62` at `ec32ee3`).
7. Jellyfin sends Opus to Safari only in MP4, for Safari 17 and later, in stereo. Swiftfin's
   profile for Apple's player lists no Opus, and Swiftfin plays Opus only through its bundled MPV.

Items 4 to 6 share a pattern. The failures are live transcodes with no length and no ranges. The
successes are complete files. No source reports a test of a complete Ogg Opus file played from a
server on a real iOS 27 device, so that pattern is a strong hint, not a finding.

## AAC

Geoff ruled Opus and MP3, and the evidence doesn't argue for adding AAC. MP3 covers every iOS app
checked. Many iOS apps offer AAC (Arpeggi, NaviBeat, Lyris, Resonus), and Jellyfin's clients use it
for Apple's player, but none needs it where MP3 is offered.

If AAC is ever added, it has to go in MP4. The streamer spec's ADTS stream (`audio/aac`) is the form
Shelv disabled, because Navidrome "does not deliver it reliably in a container AVPlayer can use"
(`ShelvCore/Services/TranscodingPolicy.swift:21` at `ec32ee3`).

## The OpenSubsonic transcoding extension

Only one client calls `getTranscodeDecision`: Navic, which is Android-only
(`SubsonicMusicServer.kt:300` at `231ac13`). No iOS app read for this report calls it. Substreamer
defines the method but never calls it, and Naviamp lists it as a future improvement. This supports
the streamer spec's fork A, which leaves the extension out of 0.8.

## Encoders

No pure-Go path makes both formats well.

| Job | Best Go library | What stops it |
| --- | --- | --- |
| Opus | `tphakala/go-opus` v1.4.0, BSD-3 | 16-bit input only, and 48 kHz or lower. A 44.1 kHz FLAC needs resampling first. |
| Opus, all modes | `thesyncim/gopus` v0.2.11, BSD-3 | Pre-1.0 API. Same sample-rate limit. The caller computes the end trim. |
| Resampling | `tphakala/go-audio-resampler` v1.9.0 | LGPL-2.1, which brings relinking duties to a static binary. The MIT options have little quality evidence. |
| MP3 | `braheezy/shine-mp3` v0.2.0 | LGPL-2.1, fixed at 128 kbps, and no gapless header. |
| FLAC decode and seek | `mewkiz/flac` v1.0.14, Unlicense | Usable. A file with no seek table is decoded in full on its first seek. |
| Opus in MP4 | `Eyevinn/mp4ff` v0.64.0, MIT | Usable. The sample entry and the pre-skip timing are assembled by hand. |

ffmpeg covers every row. Navidrome's default profiles run it for MP3 at 192 kbps and Opus at
128 kbps (`consts/consts.go:188` at `c28cbc3`), using LAME for MP3 and libopus for Opus, and it
resamples internally. Jellyfin uses it to make Opus in MP4 for Safari. The box already installs it
through cloud-init, and only the server transcodes, so no member installs it.

Record 0047 allows an outside program where no good Go library does the job and a spec names it.
The resampler's licence and Shine's quality are that case.


## Gapless copies, tested

Run on the workstation with Homebrew's ffmpeg 9.1, built with libopus and LAME. The source was a
synthetic 44.1 kHz stereo FLAC of 441,542 samples, a length that fits no codec's frame size. A
gapless copy decodes back to exactly the source's length: 441,542 samples at 44.1 kHz, or 480,590
at 48 kHz.

| Copy | ffmpeg output | Decoded samples | Gapless data |
| --- | --- | --- | --- |
| Ogg Opus, 128 kbps | file | 480,590 | OpusHead pre-skip 312 |
| Opus in MP4, 128 kbps | file | 480,590 | `dOps` pre-skip 312 and an edit list |
| Ogg Opus remuxed to MP4 (`-c copy`) | file | 480,648 | Pre-skip kept, end trim lost |
| Opus to Ogg and MP4 in one run (`-f tee`) | files | 480,590 each, identical audio | Both kept |
| MP3, 192 kbps CBR | file | 441,542 | Info frame with LAME delay 1,363 and padding 36 |
| MP3, 256 kbps CBR | file | 441,542 | Same |
| MP3, 192 kbps CBR | pipe (`-f mp3 -`) | 443,520 | No Info frame |

ffmpeg sets the Opus pre-skip and end trim itself. It writes the MP3 Info frame only when its output
is seekable, as its docs say ("only if the output is seekable",
[FFmpeg formats](https://ffmpeg.org/ffmpeg-formats.html#mp3),
[mp3enc.c](https://ffmpeg.org/doxygen/4.4/mp3enc_8c_source.html)). Navidrome's piped MP3 therefore
plays 1,978 extra samples per track, about 45 ms. A remux from Ogg to MP4 drops the end trim, so
the two Opus containers come from one encode written to both through ffmpeg's `tee` output.

## Cellular

Apps cap the bitrate on cellular, and the server must honor the cap. Amperfy offers no limit and
32 to 320 kbps, with separate Wi-Fi and cellular settings, both defaulting to no limit
(`SettingEnumerations.swift:95-105` at `dd74c681`). Tempus, a major open-source Android app, offers
32 to 320 kbps and Opus, AAC, MP3, or the original on mobile data, also defaulting to the original
and no limit (`arrays.xml:80,168` and `Preferences.kt:606` at `be56e98`). Symfonium has Wi-Fi and
mobile caps, and can restart playback when Wi-Fi drops so the mobile cap applies at once
([Symfonium settings](https://docs.symfonium.app/wiki/settings/settings-playback-decoding-and-transcoding/)).

A dropout is the other cellular case, and complete files handle it better than live encodes.
AudioStreaming, under Amperfy, resumes at the byte it reached when the source supports ranges, and
otherwise requests the track again from byte 0 (`RemoteAudioSource.swift:180-186` and `:405-411`).
Tempus turns off its stall recovery for every transcode, because "a reconnect resumes with a range
request, which radio and the transcodes the app asks for do not support"
(`DynamicMediaSourceFactory.kt:61`).

So one copy per format is not enough. Each format gets a short ladder of fixed copies, and a cap
picks the highest rung at or under it. A cap below the lowest rung gets the lowest rung.

## Bitrates

| Format | Rungs | Why |
| --- | --- | --- |
| Opus, VBR | 128, 96, 64 kbps | Xiph gives 96 to 128 kbps for stereo music and calls 128 "pretty much transparent" ([Opus Recommended Settings](https://wiki.xiph.org/Opus_Recommended_Settings)). 64 kbps is the data-saving rung, about 29 MB an hour. |
| MP3, CBR | 256, 192, 128 kbps | Hydrogenaudio calls LAME's V0 (about 245 kbps) to V3 normally transparent ([LAME](https://wiki.hydrogenaud.io/?title=LAME)). 192 kbps is Navidrome's default, and 128 kbps is about 58 MB an hour. |

MP3 is CBR because AudioStreaming places a seek by the time's share of the file's bytes
(`AudioFileStreamProcessor.swift:181`), which is exact only at a constant bitrate. MP3 is the lossy
format most iPhone apps get, so its top rung sits above V0's average.

## Recommendation

Make every copy ahead of time and serve every format as a complete file with a length and ranges.
Never stream a live encode.

| Request | Answer |
| --- | --- |
| `format=raw`, or no format and no cap | The FLAC original |
| `format=opus` | The Ogg Opus rung for the cap, 128 kbps with none: Android, desktop, browsers, and iOS apps with their own decoder |
| `format=mp3` | The MP3 rung for the cap, 256 kbps with none: Amperfy and the apps on Apple's player |
| No format, with a cap | The Opus rung for the cap, as Navidrome does (`consts.go:187`, `legacy_client.go:23` at `c28cbc3`) |
| Any other format (`aac`, `m4a`, `ogg`) | The MP3 rung for the cap, which every listed client decodes |

One ffmpeg run per track decodes the FLAC once and writes all six copies at intake. Each copy is
written to a temporary file, then renamed into the store with `internal/atomicfile`. A one-time
backfill converts the current library. A request never waits on an encode, so playback starts as
fast on cellular as the first bytes arrive.

Each choice rests on documented behavior.

- Ogg for `format=opus` is the Subsonic convention. Navidrome sends it, Navic declares it
  (`SubsonicClientInfo.kt:50`), and the own-decoder iOS apps read it through libopus, BASS, or
  libopusfile. Android has decoded Ogg Opus for years, and Tempus offers it on mobile data.
- dubplate's web app sends Safari the same Ogg Opus file. Navidrome keeps Ogg in Safari's direct-play
  profile because "direct play works fine since the server can handle range requests" (PR #5171).
  If the device check fails, Safari gets Opus in MP4, which is one more `tee` output per rung and a
  backfill. Apple's engineer named MP4 as Opus's container (forum thread 759210).
- MP3 for Amperfy is the format Amperfy asks for, since it can't decode Opus.

This removes the streamer spec's live transcode path: the fill-while-read cache and
`djherbis/stream`, the `Accept-Ranges: none` answer, `timeOffset` seeking under `transcodeOffset`,
and the concurrent-encode cap on the request path. The device profile's bitrate ceiling becomes a
cap that picks a rung.

The most common design is Navidrome's: ffmpeg encodes live into the response through a pipe. It is
not the cleanest here. A live Ogg Opus stream is the case Apple's stack fails, a piped MP3 isn't
gapless, and a dropout restarts the track's download. The common piece kept is ffmpeg.

The option passed over is to encode on first request into a complete file and keep it. It stores
only what members play, and the first play of each track waits for its whole encode, which hurts
most on cellular.

Storage: the six copies add about 864 kbps against FLAC's roughly 1 Mbps, so they nearly double
it: near 5.5 to 6 GB for the 6.6 GB library in `docs/STATUS.md`, if that library is all FLAC near
1 Mbps. Geoff ruled space cheap. The encode speed on the box was not measured.

## The roster

Geoff ruled on 2026-11-29 that the roster holds "the most common/popular clients on all standard
platforms." That replaces the 2026-10-05 roster in `docs/research/2026-10-05-client-roster-audit.md`,
which favored open-source clients and let a closed one in only when a member used it daily. Counts were
pulled on 2026-11-29. No poll of client use exists for any platform, so the ranks rest on store counts,
GitHub stars and downloads, and Navidrome's apps page (<https://www.navidrome.org/apps/>). Geoff approved
the list below on 2026-11-30.

| Platform | Client | Source | Evidence | Default request | Copy it gets |
| --- | --- | --- | --- | --- | --- |
| Android | Symfonium | Closed | 500K+ Play downloads, about 10.7K reviews | `format=opus` with a cap ([support forum](https://support.symfonium.app/t/transcoding-on-mobile-data-on-navidrome/4044)) | Opus rungs |
| Android | Tempus | GPL-3.0 | 1,460 stars; F-Droid; release 2026-11-26 | `raw`, with separate Wi-Fi and mobile settings | FLAC, or Opus rungs |
| Android and iOS | Substreamer | GPL-3.0 | 50K+ Play downloads; 144 US App Store ratings | `raw` (`playbackSettingsStore.ts:230` at `9ed2eb0`) | FLAC; Opus rungs on Android; MP3 rungs on iOS |
| iOS | play:Sub | Closed | 435 US App Store ratings, the most of any iOS client | Direct play, with a cellular bitrate ([App Store](https://apps.apple.com/us/app/play-sub-music-streamer/id955329386)) | FLAC, or MP3 rungs (unverified) |
| iOS | Amperfy | GPL-3.0 | 1,876 stars; 154 US ratings | `mp3` or `raw` by setting | FLAC, or MP3 rungs |
| Windows, macOS, Linux, web | Feishin | GPL-3.0 | 10,531 stars; 32,731 Windows downloads of v1.17.0 | No format; the transcoding extension when offered | FLAC, or Opus rungs |
| Windows, macOS, Linux | Supersonic | GPL-3.0 | 2,440 stars; 12,037 downloads of v0.22.1 | No format; `opus` at 160 kbps when transcoding is on (`backend/config.go:293`) | FLAC, or Opus rungs |
| Linux | Rufin | GPL-3.0 | 336 stars; Geoff's daily client | `raw` (`crates/sources/src/subsonic/client.rs:477`) | FLAC, or Opus rungs |
| Web | Aonsoku | MIT | 984 stars; 52,915 downloads of v0.15.0 | Not read | FLAC, or Opus rungs |
| Every browser | dubplate's web app | dubplate | First-party | dubplate's choice | Ogg Opus rungs, with Safari's container checked on a device |

Navic stays on watch: it bundles FFmpeg and declares Ogg Opus, and it isn't on Play. macOS has no native
client with a clear lead, so Feishin and Supersonic cover it.

No platform's limit lowers another's. Android, the desktop, and browsers get Opus at up to 128 kbps,
the rate Xiph calls pretty much transparent. Apps on Apple's player take MP3, at up to 256 kbps. An app
that asks for a format dubplate doesn't hold, such as Substreamer's `aac` or `m4a` on iOS, gets the MP3
rung. A closed client's request is read from its forum and store page, never its source, so the device
checks confirm it.

## Other standards

Geoff asked on 2026-11-29 whether dubplate should speak a standard beyond Subsonic. The streamer spec
turned down the Jellyfin API on 2026-09-07 because its Subsonic bridges were archived and it had one
strong music client, then in beta. Two facts have changed since. Navidrome now ships a Jellyfin API,
off by default (`jellyfin.enabled`, `conf/configuration.go:1109` at `c28cbc3`). It holds 87 routes in
about 5,500 lines (`server/jellyfin/`). Finamp reached 1.0 on 2026-10-29, and Jellify is active.

Finamp, Jellify, and Plexamp are the only popular music apps found that can't reach a Subsonic server.
Plexamp speaks only Plex's API, which is proprietary and tied to plex.tv accounts. Symfonium and Feishin
speak both Subsonic and Jellyfin. Ampache's API has no popular client that lacks Subsonic, and MPD is a
player daemon, not a library API.

Casting is the other kind of standard. A Chromecast or a UPnP renderer fetches the stream URL from the
server itself, so dubplate's copies must suit the receiver as well as the phone. Google's Cast list
includes FLAC, MP3, and Opus in Ogg (<https://developers.google.com/cast/docs/media>). Sonos lists FLAC,
MP3, AAC in MP4, and Ogg Vorbis, with no Opus (<https://docs.sonos.com/docs/supported-audio-formats>).
AirPlay sends audio from the phone, so the server's format matters only to the phone. The FLAC original
and the MP3 copies cover every receiver listed, which is one more reason MP3 stays.

OpenSubsonic stays the only API at 0.8. The Jellyfin music API is the one candidate for after 0.8, taken
up through a new decision that supersedes the streamer spec's rejection. Geoff placed it in
`IDEAS.md` on 2026-11-30.

## Room to grow

The OpenSubsonic transcoding extension lets a client declare the codec, container, and bitrate it
plays. When dubplate adds it after 0.8, it answers from the same rungs with no live encoding. A new
format, container, or rung is one more ffmpeg output at intake and one more backfill.

## Device checks

No source tested a complete file from a server on a real iOS 27 device. Each check confirms a path
before the spec's build ends.

1. Amperfy over cellular, with a 128 kbps cap and with none: the MP3 rungs and the FLAC original,
   each streamed, seeked, played across an album for gaps, and resumed after airplane mode.
2. Safari on iOS 27, through the web app: the Ogg Opus rungs, the same way. A failure moves Safari
   to Opus in MP4.
3. play:Sub and Substreamer on iOS 27 over cellular, with a cap: the MP3 rungs, Substreamer's `aac`
   choice answered with MP3, and an Ogg Opus rung to learn whether a complete Ogg file now plays there.
4. Symfonium and Tempus on Android over mobile data, with a 64 kbps cap: the Opus rungs, the same way.
5. Feishin, Supersonic, Rufin, and Aonsoku: the Opus rungs, streamed and seeked, at the roster walk.

## How Amperfy seeks in a complete file

Read from Amperfy `dd74c681` and AudioStreaming 1.4.5. A complete file seeks inside the player,
with a range request, and needs no `timeOffset`.

1. AudioStreaming marks a source seekable when the server answers 206, or sends `Accept-Ranges`
   with any value but `none` (`RemoteAudioSource.swift:341-345`).
2. It knows the duration from the packet count, or from the byte length over the bitrate, so a
   `Content-Length` is enough (`AudioEntry.swift:131-151`).
3. Amperfy restarts a stream with `timeOffset` only for a transcoded stream whose duration the
   player doesn't know. Its comment says why: "Transcoded streams have no Content-Length and no
   range support" (`BackendAudioPlayer.swift:206-211`).
4. Otherwise it calls the player's seek (`BackendAudioPlayer.swift:384-395`), which sends
   `Range: bytes=<offset>-` (`RemoteAudioSource.swift:383-384`).

So dubplate's lossy copies need `Content-Length` and range support, and they need no
`transcodeOffset` extension for Amperfy.
