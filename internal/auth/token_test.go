package auth

import (
	"encoding/base64"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
)

// The fixtures below are visibly synthetic and deliberately low
// entropy: every one clears the 32-byte length floor while reading as
// an example rather than as a credential, which is what keeps the
// gate's secret scan quiet without an allowlist entry.
const (
	currentFixture  = "dubplate-fixture-current-0000000"
	previousFixture = "dubplate-fixture-previous-000000"

	// foreignLabelFixture is the domain-separation label the session
	// cookie signs under. It is written out here rather than read
	// from session.go, which lands next task, so the cross-purpose
	// row exists before its neighbour does; the row asserts only
	// that a label other than linkPurpose fails, which holds whatever
	// string the session ends up choosing, so long as it is not
	// linkPurpose.
	foreignLabelFixture = "dubplate/session"
)

// fixtureMint, fixtureExpiry, and fixtureNonce pin everything the
// golden vectors depend on, so the checked-in literals below are a
// frozen statement of the wire format rather than whatever the code
// happens to produce today.
var (
	fixtureMint   = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	fixtureExpiry = 15 * time.Minute
	fixtureNonce  = [nonceLength]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
)

// openText and openFixture are one submission id, as the text a request
// carries and as the bytes that text spells.
const openText = "0190a0000000700080000000000000a1"

var openFixture = id.ID{0x01, 0x90, 0xa0, 0, 0, 0, 0x70, 0, 0x80, 0, 0, 0, 0, 0, 0, 0xa1}

func fixtureLink(address string) LinkToken {
	return LinkToken{
		Address:   address,
		MintedAt:  fixtureMint,
		ExpiresAt: fixtureMint.Add(fixtureExpiry),
		Nonce:     fixtureNonce,
	}
}

// TestLinkGoldenVectors freezes the wire format against literals
// derived from the format's written description rather than recomputed
// with the code under test. The second and third rows are the ones a
// raw join would break: a dotted local part is the majority of real
// addresses, and "+" and "=" are both ordinary address characters and
// characters a query would have to escape.
func TestLinkGoldenVectors(t *testing.T) {
	tests := []struct {
		name        string
		address     string
		open        id.ID
		wantEncoded string
	}{
		{
			name:        "plain address",
			address:     "alice@example.test",
			wantEncoded: "ZHVicGxhdGUtbGluay0y.YWxpY2VAZXhhbXBsZS50ZXN0.MTc2NzMyMzk0NQ.MTc2NzMyMzA0NQ.AAECAwQFBgcICQoLDA0ODw.MDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDA.cPZ1mJUYsd-kQLh9gcgANtI7xqUS8FcfdVLnVVyJPMY",
		},
		{
			name:        "local part carrying the field separator",
			address:     "first.last@example.test",
			wantEncoded: "ZHVicGxhdGUtbGluay0y.Zmlyc3QubGFzdEBleGFtcGxlLnRlc3Q.MTc2NzMyMzk0NQ.MTc2NzMyMzA0NQ.AAECAwQFBgcICQoLDA0ODw.MDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDA.WZPG_WcuVQ0MRUv_YDlFj2REozJB-YEvkfkjIeqwaFQ",
		},
		{
			name:        "local part carrying plus and equals",
			address:     "a+b=c@example.test",
			wantEncoded: "ZHVicGxhdGUtbGluay0y.YStiPWNAZXhhbXBsZS50ZXN0.MTc2NzMyMzk0NQ.MTc2NzMyMzA0NQ.AAECAwQFBgcICQoLDA0ODw.MDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDA.m-nuLUAlqXogV_69DIwRPU8PPUnUVoug9SmTVkcZiX0",
		},
		{
			name:        "an open id",
			address:     "alice@example.test",
			open:        openFixture,
			wantEncoded: "ZHVicGxhdGUtbGluay0y.YWxpY2VAZXhhbXBsZS50ZXN0.MTc2NzMyMzk0NQ.MTc2NzMyMzA0NQ.AAECAwQFBgcICQoLDA0ODw.MDE5MGEwMDAwMDAwNzAwMDgwMDAwMDAwMDAwMDAwYTE.SBSSOkd2fgXVgk4mx9BvStXBS_dkfwz74CA01rD_cBM",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tok := fixtureLink(tt.address)
			tok.Open = tt.open
			got := encodeLink([]byte(currentFixture), tok)
			if got != tt.wantEncoded {
				t.Errorf("encodeLink(%q) = %q, want %q", tt.address, got, tt.wantEncoded)
			}
			parsed, err := VerifyLink([]byte(currentFixture), nil, tt.wantEncoded, fixtureMint)
			if err != nil {
				t.Fatalf("VerifyLink(golden) error = %v, want nil", err)
			}
			if parsed.Address != tt.address {
				t.Errorf("address = %q, want %q", parsed.Address, tt.address)
			}
			if !parsed.MintedAt.Equal(fixtureMint) {
				t.Errorf("MintedAt = %v, want %v", parsed.MintedAt, fixtureMint)
			}
			if !parsed.ExpiresAt.Equal(fixtureMint.Add(fixtureExpiry)) {
				t.Errorf("ExpiresAt = %v, want %v", parsed.ExpiresAt, fixtureMint.Add(fixtureExpiry))
			}
			if parsed.Nonce != fixtureNonce {
				t.Errorf("Nonce = %x, want %x", parsed.Nonce, fixtureNonce)
			}
			if parsed.Open != tt.open {
				t.Errorf("Open = %v, want %v", parsed.Open, tt.open)
			}
			// base64url spends no character a query would escape,
			// so an address carrying "+" or "=" reaches the link
			// as itself rather than as a percent sequence a mail
			// client might mangle.
			if escaped := url.QueryEscape(got); escaped != got {
				t.Errorf("the encoded value needs query escaping: %q escapes to %q", got, escaped)
			}
		})
	}
}

// TestVerifyLinkAcceptsPreviousSecret proves rotation: the literal was
// signed with the previous secret alone, and nothing in this package
// can produce it, because MintLink takes one secret.
func TestVerifyLinkAcceptsPreviousSecret(t *testing.T) {
	const rotatedVector = "ZHVicGxhdGUtbGluay0y.YWxpY2VAZXhhbXBsZS50ZXN0.MTc2NzMyMzk0NQ.MTc2NzMyMzA0NQ.AAECAwQFBgcICQoLDA0ODw.MDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDA.bMXMXpCB8K2CGQfmJ7i6mDLhw2jLTw45UVw8AP6zHEg"

	parsed, err := VerifyLink([]byte(currentFixture), []byte(previousFixture), rotatedVector, fixtureMint)
	if err != nil {
		t.Fatalf("VerifyLink with previous secret error = %v, want nil", err)
	}
	if parsed.Address != "alice@example.test" {
		t.Errorf("address = %q, want %q", parsed.Address, "alice@example.test")
	}
	if _, err := VerifyLink([]byte(currentFixture), nil, rotatedVector, fixtureMint); !errors.Is(err, errLinkMAC) {
		t.Errorf("VerifyLink without previous secret error = %v, want ErrLinkMAC", err)
	}
}

// TestLinkCarriesOpen proves a link carries one submission id or none,
// and that the MAC covers which: an id changed, added, or taken out of a
// signed link is refused.
func TestLinkCarriesOpen(t *testing.T) {
	secret := []byte(currentFixture)
	mint := func(t *testing.T, open id.ID) string {
		t.Helper()
		value, minted, err := MintLink(secret, "alice@example.test", open, fixtureMint, fixtureExpiry)
		if err != nil {
			t.Fatalf("MintLink: %v", err)
		}
		if minted.Open != open {
			t.Fatalf("minted Open = %v, want %v", minted.Open, open)
		}
		return value
	}
	withID, without := mint(t, openFixture), mint(t, id.ID{})

	for _, tt := range []struct {
		name, value string
		wantField   string
		want        id.ID
	}{
		{name: "an id", value: withID, wantField: openText, want: openFixture},
		{name: "no id", value: without, wantField: "00000000000000000000000000000000"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if strings.Contains(tt.value, "..") {
				t.Errorf("link value %q holds \"..\", where a mail client may end the address", tt.value)
			}
			if got := string(decodeField(t, strings.Split(tt.value, ".")[5])); got != tt.wantField {
				t.Errorf("wire field = %q, want %q", got, tt.wantField)
			}
			tok, err := VerifyLink(secret, nil, tt.value, fixtureMint)
			if err != nil {
				t.Fatalf("VerifyLink: %v", err)
			}
			if tok.Open != tt.want {
				t.Errorf("Open = %v, want %v", tok.Open, tt.want)
			}
		})
	}

	for _, tt := range []struct{ name, value string }{
		{name: "changed", value: replaceField(withID, 5, []byte("0190a0000000700080000000000000a2"))},
		{name: "added", value: replaceField(without, 5, []byte(openText))},
		{name: "removed", value: replaceField(withID, 5, []byte("00000000000000000000000000000000"))},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tok, err := VerifyLink(secret, nil, tt.value, fixtureMint)
			if !errors.Is(err, errLinkMAC) {
				t.Errorf("VerifyLink error = %v, want %v", err, errLinkMAC)
			}
			if tok != (LinkToken{}) {
				t.Errorf("LinkToken = %+v on a refused value, want the zero value", tok)
			}
		})
	}
}

func TestVerifyLinkRefusals(t *testing.T) {
	valid := encodeLink([]byte(currentFixture), fixtureLink("alice@example.test"))
	expired := fixtureMint.Add(fixtureExpiry).Add(time.Second)

	tests := []struct {
		name  string
		value string
		now   time.Time
		want  error
	}{
		{
			name:  "one bit flipped in the MAC",
			value: flipFieldBit(t, valid, linkFieldCount),
			now:   fixtureMint,
			want:  errLinkMAC,
		},
		{
			name:  "one bit flipped in the address",
			value: flipFieldBit(t, valid, 1),
			now:   fixtureMint,
			want:  errLinkMAC,
		},
		{
			// A value signed under the session cookie's own
			// domain-separation label, which is what a caller
			// would present if a session value were handed to the
			// link verifier under a shared secret.
			name:  "signed under the session domain-separation label",
			value: encodeUnderLabel([]byte(currentFixture), foreignLabelFixture, fixtureLink("alice@example.test")),
			now:   fixtureMint,
			want:  errLinkMAC,
		},
		{
			name:  "past its expiry",
			value: valid,
			now:   expired,
			want:  errLinkExpired,
		},
		{
			// The MAC is checked first, so a value that fails
			// both reports the MAC. Reversing the order would
			// report an expiry read off an unauthenticated field.
			name:  "expired and MAC broken reports the MAC",
			value: flipFieldBit(t, valid, linkFieldCount),
			now:   expired,
			want:  errLinkMAC,
		},
		{
			name:  "exactly at its expiry",
			value: valid,
			now:   fixtureMint.Add(fixtureExpiry),
			want:  errLinkExpired,
		},
		{
			name:  "too few fields",
			value: strings.Join(strings.Split(valid, ".")[:linkFieldCount], "."),
			now:   fixtureMint,
			want:  errLinkMalformed,
		},
		{
			name:  "a field that is not base64url",
			value: "!!!." + strings.SplitN(valid, ".", 2)[1],
			now:   fixtureMint,
			want:  errLinkMalformed,
		},
		{
			name:  "an unknown version label",
			value: replaceField(valid, 0, []byte("dubplate-link-99")),
			now:   fixtureMint,
			want:  errLinkMalformed,
		},
		{
			name:  "a mint time that is not a number",
			value: replaceField(valid, 3, []byte("soon")),
			now:   fixtureMint,
			want:  errLinkMalformed,
		},
		{
			name:  "a nonce of the wrong length",
			value: replaceField(valid, 4, fixtureNonce[:nonceLength-1]),
			now:   fixtureMint,
			want:  errLinkMalformed,
		},
		{
			// A genuine link of the layout before the open id, signed
			// under the current secret.
			name:  "a dubplate-link-1 token",
			value: "ZHVicGxhdGUtbGluay0x.YWxpY2VAZXhhbXBsZS50ZXN0.MTc2NzMyMzk0NQ.MTc2NzMyMzA0NQ.AAECAwQFBgcICQoLDA0ODw.AlrfWVh3uFMLq21CzjH0PEnBk_Ai8FZeiotgxKl0MRg",
			now:   fixtureMint,
			want:  errLinkMalformed,
		},
		{
			// This row and the two after it carry a MAC that verifies,
			// so only the open field's own parse refuses them.
			name:  "a signed open field holding a path",
			value: "ZHVicGxhdGUtbGluay0y.YWxpY2VAZXhhbXBsZS50ZXN0.MTc2NzMyMzk0NQ.MTc2NzMyMzA0NQ.AAECAwQFBgcICQoLDA0ODw.Li4vdXBsb2Fk.Iiup3vbFnCCFfueRakGvnzVn4aGAXaIkctrQa9PEay4",
			now:   fixtureMint,
			want:  errLinkMalformed,
		},
		{
			name:  "a signed open field holding nothing",
			value: "ZHVicGxhdGUtbGluay0y.YWxpY2VAZXhhbXBsZS50ZXN0.MTc2NzMyMzk0NQ.MTc2NzMyMzA0NQ.AAECAwQFBgcICQoLDA0ODw..Q0zx9hoNr8KqkJF8ttMWJkff7Pmu0Ou3szxjVgakphQ",
			now:   fixtureMint,
			want:  errLinkMalformed,
		},
		{
			name:  "a signed open field holding an uppercase id",
			value: "ZHVicGxhdGUtbGluay0y.YWxpY2VAZXhhbXBsZS50ZXN0.MTc2NzMyMzk0NQ.MTc2NzMyMzA0NQ.AAECAwQFBgcICQoLDA0ODw.MDE5MEEwMDAwMDAwNzAwMDgwMDAwMDAwMDAwMDAwQTE.gyuAUani9WYJ-1_pz_gk2v0wpXKeNo3qGUelUfMGNRE",
			now:   fixtureMint,
			want:  errLinkMalformed,
		},
		{
			name:  "an empty value",
			value: "",
			now:   fixtureMint,
			want:  errLinkMalformed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := VerifyLink([]byte(currentFixture), []byte(previousFixture), tt.value, tt.now)
			if !errors.Is(err, tt.want) {
				t.Fatalf("VerifyLink error = %v, want %v", err, tt.want)
			}
			// A refused value yields no nonce, so a caller cannot
			// insert one for a value that failed either check.
			if got.Nonce != ([nonceLength]byte{}) {
				t.Errorf("Nonce = %x on a refused value, want the zero value", got.Nonce)
			}
			if got != (LinkToken{}) {
				t.Errorf("LinkToken = %+v on a refused value, want the zero value", got)
			}
		})
	}
}

// TestMACLengthPrefixesResistFieldShifting presents two field sets
// whose values concatenate to the same bytes: a trailing "1" moved from
// the front of the expiry onto the end of the address. Without a length
// prefix per field the two MAC inputs are identical, so one token's MAC
// would authenticate the other's fields, which moves an expiry fifteen
// years into the future.
func TestMACLengthPrefixesResistFieldShifting(t *testing.T) {
	left := fixtureLink("alice@example.test")
	right := fixtureLink("alice@example.test1")
	right.ExpiresAt = time.Unix(767323945, 0).UTC()

	leftJoined := left.Address + strconv.FormatInt(left.ExpiresAt.Unix(), 10)
	rightJoined := right.Address + strconv.FormatInt(right.ExpiresAt.Unix(), 10)
	if leftJoined != rightJoined {
		t.Fatalf("fixtures do not collide when concatenated: %q vs %q", leftJoined, rightJoined)
	}

	leftMAC := macOf(t, encodeLink([]byte(currentFixture), left))
	rightMAC := macOf(t, encodeLink([]byte(currentFixture), right))
	if leftMAC == rightMAC {
		t.Fatalf("colliding field sets share a MAC (%q); the length prefix is gone", leftMAC)
	}

	// The same property from the verifier's side: the right-hand
	// fields carrying the left-hand MAC are refused.
	spliced := replaceField(encodeLink([]byte(currentFixture), right), linkFieldCount, decodeField(t, leftMAC))
	if _, err := VerifyLink([]byte(currentFixture), nil, spliced, fixtureMint); !errors.Is(err, errLinkMAC) {
		t.Errorf("spliced value error = %v, want ErrLinkMAC", err)
	}
}

func TestMintLink(t *testing.T) {
	now := time.Date(2026, 3, 4, 5, 6, 7, 890_000_000, time.UTC)

	value, minted, err := MintLink([]byte(currentFixture), "Alice.Smith@Example.TEST", id.ID{}, now, fixtureExpiry)
	if err != nil {
		t.Fatalf("MintLink error = %v, want nil", err)
	}
	// The minter normalizes rather than trusting its caller, so the
	// address a MAC covers is the address every later lookup keys on.
	if minted.Address != "alice.smith@example.test" {
		t.Errorf("address = %q, want %q", minted.Address, "alice.smith@example.test")
	}
	if want := now.Truncate(time.Second); !minted.MintedAt.Equal(want) {
		t.Errorf("MintedAt = %v, want %v", minted.MintedAt, want)
	}
	if want := now.Truncate(time.Second).Add(fixtureExpiry); !minted.ExpiresAt.Equal(want) {
		t.Errorf("ExpiresAt = %v, want %v", minted.ExpiresAt, want)
	}
	if minted.Nonce == ([nonceLength]byte{}) {
		t.Error("Nonce is the zero value, want random bytes")
	}

	parsed, err := VerifyLink([]byte(currentFixture), nil, value, now)
	if err != nil {
		t.Fatalf("VerifyLink of a minted value error = %v, want nil", err)
	}
	if parsed != minted {
		t.Errorf("verified token = %+v, want %+v", parsed, minted)
	}

	_, second, err := MintLink([]byte(currentFixture), "alice.smith@example.test", id.ID{}, now, fixtureExpiry)
	if err != nil {
		t.Fatalf("MintLink error = %v, want nil", err)
	}
	if second.Nonce == minted.Nonce {
		t.Error("two mints share a nonce, want a fresh 128-bit value per link")
	}

	if _, _, err := MintLink([]byte(currentFixture), "not-an-address", id.ID{}, now, fixtureExpiry); err == nil || !strings.Contains(err.Error(), "invalid address") {
		t.Errorf("MintLink of an unparseable address error = %v, want an invalid address", err)
	}
}

// TestMintLinkRefusesAnUnrevocableAddress proves no link is minted for
// an address revocation could not key on. net/mail unquotes a quoted local part, so an address
// like "a b"@example.com normalizes to a value net/mail refuses on the
// next parse, and every later step that re-normalizes it, revocation
// included, would fail with an error rather than a verdict. The link
// is refused at mint, before any credential names the address.
func TestMintLinkRefusesAnUnrevocableAddress(t *testing.T) {
	for _, address := range []string{
		`"a b"@example.com`,
		`"a,b"@example.com`,
	} {
		t.Run(address, func(t *testing.T) {
			_, _, err := MintLink([]byte(currentFixture), address, id.ID{}, fixtureMint, fixtureExpiry)
			if err == nil || !strings.Contains(err.Error(), "invalid address") {
				t.Fatalf("MintLink(%q) error = %v, want an invalid address", address, err)
			}
		})
	}
}

// TestLinkHasOneEncoding proves one link has one verifying string. A
// base64url field whose byte length is not a multiple of three leaves
// unused bits in its final character, and a lax decoder ignores them,
// so several strings decode to the same MAC and all verify. The MAC
// field is 32 bytes, which leaves two such bits in the final
// character, so a lax decoder verifies three of the 63 substitutions
// there. encoding/base64 skips CR and LF even in strict mode, so the
// rows that insert one fail unless the parser refuses them itself.
func TestLinkHasOneEncoding(t *testing.T) {
	value, _, err := MintLink([]byte(currentFixture), "alice@example.test", id.ID{}, fixtureMint, fixtureExpiry)
	if err != nil {
		t.Fatalf("MintLink: %v", err)
	}
	for _, variant := range encodingVariants(value) {
		if _, err := VerifyLink([]byte(currentFixture), nil, variant, fixtureMint); err == nil {
			t.Errorf("VerifyLink(%q) verified a non-canonical encoding, want a refusal", variant)
		}
	}
}

// TestSeparatorFloodAllocatesLittle proves the parser's cost does not
// grow with the separators an unauthenticated value carries. A value made only of separators fails the field-count
// check whether or not the split is bounded, with the same sentinel, so
// the refusal cannot tell the two forms apart and the row measures what
// they spend instead. The measurement is bytes rather than allocations:
// an unbounded split makes one slice however many elements it holds, so
// its allocation count is flat while its bytes grow by a 16-byte string
// header per separator.
//
// The ceiling is the flood's own length, one byte per input byte. An
// unbounded split spends sixteen per byte, 16 MiB here, and a bounded
// one a few hundred bytes whatever the input, so the ceiling sits a
// factor of sixteen below the one and thousands above the other.
func TestSeparatorFloodAllocatesLittle(t *testing.T) {
	flood := strings.Repeat(fieldSeparator, 1<<20)
	ceiling := int64(len(flood))

	result := testing.Benchmark(func(b *testing.B) {
		for b.Loop() {
			_, _ = VerifyLink([]byte(currentFixture), nil, flood, fixtureMint)
		}
	})
	if got := result.AllocedBytesPerOp(); got >= ceiling {
		t.Errorf("VerifyLink of %d separators allocates %d bytes per call, want under %d", len(flood), got, ceiling)
	}
}

// TestLinkURL holds security review finding 7: the link is built from
// the configured public origin and the owned prefix, and from nothing a
// request carries, so the URL changes when, and only when, the
// configuration does. It also holds finding 2's fix: the link lands
// under the owned prefix rather than at the bare origin, for both an
// origin with a trailing separator and one without, so a hand
// concatenation that dropped url.JoinPath's cleaning would double a
// separator and fail the exact-string comparison. The token rides in the
// fragment (record 0082), which a browser never sends, so no request line
// a front logs can carry it.
func TestLinkURL(t *testing.T) {
	const vector = "ZHVicGxhdGUtbGluay0y.YWxpY2VAZXhhbXBsZS50ZXN0.MTc2NzMyMzk0NQ.MTc2NzMyMzA0NQ.AAECAwQFBgcICQoLDA0ODw..Q0zx9hoNr8KqkJF8ttMWJkff7Pmu0Ou3szxjVgakphQ"

	tests := []struct {
		name    string
		origin  string
		prefix  string
		want    string
		wantErr bool
	}{
		{
			name:   "origin at the root, default prefix",
			origin: "https://example.test",
			prefix: "/dubplate",
			want:   "https://example.test/dubplate/login/link#t=ZHVicGxhdGUtbGluay0y.YWxpY2VAZXhhbXBsZS50ZXN0.MTc2NzMyMzk0NQ.MTc2NzMyMzA0NQ.AAECAwQFBgcICQoLDA0ODw..Q0zx9hoNr8KqkJF8ttMWJkff7Pmu0Ou3szxjVgakphQ",
		},
		{
			name:   "origin carrying a trailing separator, same prefix, same link",
			origin: "https://example.test/",
			prefix: "/dubplate",
			want:   "https://example.test/dubplate/login/link#t=ZHVicGxhdGUtbGluay0y.YWxpY2VAZXhhbXBsZS50ZXN0.MTc2NzMyMzk0NQ.MTc2NzMyMzA0NQ.AAECAwQFBgcICQoLDA0ODw..Q0zx9hoNr8KqkJF8ttMWJkff7Pmu0Ou3szxjVgakphQ",
		},
		{
			name:   "a different origin, under a different prefix",
			origin: "https://listen.example.test",
			prefix: "/library",
			want:   "https://listen.example.test/library/login/link#t=ZHVicGxhdGUtbGluay0y.YWxpY2VAZXhhbXBsZS50ZXN0.MTc2NzMyMzk0NQ.MTc2NzMyMzA0NQ.AAECAwQFBgcICQoLDA0ODw..Q0zx9hoNr8KqkJF8ttMWJkff7Pmu0Ou3szxjVgakphQ",
		},
		{
			name:    "an origin net/url refuses",
			origin:  "://bad",
			prefix:  "/dubplate",
			wantErr: true,
		},
		{
			name:    "an empty prefix refuses",
			origin:  "https://example.test",
			prefix:  "",
			wantErr: true,
		},
		{
			name:    "a root prefix refuses",
			origin:  "https://example.test",
			prefix:  "/",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := linkURL(tt.origin, tt.prefix, vector)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("linkURL(%q, %q) error = nil, want an error", tt.origin, tt.prefix)
				}
				return
			}
			if err != nil {
				t.Fatalf("linkURL(%q, %q) error = %v, want nil", tt.origin, tt.prefix, err)
			}
			if got != tt.want {
				t.Errorf("linkURL(%q, %q) = %q, want %q", tt.origin, tt.prefix, got, tt.want)
			}
		})
	}
}

// TestErrorsCarryNoFixtureValues searches every error this package can
// produce for the values a refusal must never echo. An error names the
// check that failed; the value that failed it stays out of logs and out
// of an operator's terminal.
func TestErrorsCarryNoFixtureValues(t *testing.T) {
	valid := encodeLink([]byte(currentFixture), fixtureLink("alice@example.test"))
	broken := flipFieldBit(t, valid, linkFieldCount)

	var texts []string
	record := func(err error) {
		if err == nil {
			t.Fatal("expected an error, got nil")
		}
		texts = append(texts, err.Error())
	}

	_, _, err := MintLink([]byte(currentFixture), "not-an-address", id.ID{}, fixtureMint, fixtureExpiry)
	record(err)
	_, err = VerifyLink([]byte(currentFixture), []byte(previousFixture), broken, fixtureMint)
	record(err)
	_, err = VerifyLink([]byte(currentFixture), []byte(previousFixture), valid, fixtureMint.Add(time.Hour))
	record(err)
	_, err = VerifyLink([]byte(currentFixture), []byte(previousFixture), "!!!", fixtureMint)
	record(err)
	_, err = linkURL("://bad", "/dubplate", valid)
	record(err)

	joined := strings.Join(texts, "\n")
	forbidden := []string{
		currentFixture,
		previousFixture,
		valid,
		broken,
		base64.RawURLEncoding.EncodeToString(fixtureNonce[:]),
	}
	for _, value := range forbidden {
		if strings.Contains(joined, value) {
			t.Errorf("an error string carries a fixture value it must never echo (%d bytes)", len(value))
		}
	}
}

// flipFieldBit returns value with the low bit of field index i's first
// decoded byte inverted, re-encoded in place.
func flipFieldBit(t *testing.T, value string, i int) string {
	t.Helper()
	fields := strings.Split(value, ".")
	if i >= len(fields) {
		t.Fatalf("field index %d out of range for %d fields", i, len(fields))
	}
	raw, err := base64.RawURLEncoding.DecodeString(fields[i])
	if err != nil {
		t.Fatalf("decode field %d: %v", i, err)
	}
	raw[0] ^= 0x01
	fields[i] = base64.RawURLEncoding.EncodeToString(raw)
	return strings.Join(fields, ".")
}

// encodingVariants returns strings that differ from value and that a
// lax decoder reads as the same fields: value with its final character
// replaced by each other character of the base64url alphabet, 63
// strings in all, and value with a CR or an LF inserted into its first
// field or appended to its MAC, which even a strict base64 decoder
// skips.
func encodingVariants(value string) []string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	head, last := value[:len(value)-1], value[len(value)-1:]
	var variants []string
	for _, c := range alphabet {
		if string(c) != last {
			variants = append(variants, head+string(c))
		}
	}
	for _, newline := range []string{"\r", "\n"} {
		variants = append(variants, value[:1]+newline+value[1:], value+newline)
	}
	return variants
}

func replaceField(value string, i int, raw []byte) string {
	fields := strings.Split(value, ".")
	fields[i] = base64.RawURLEncoding.EncodeToString(raw)
	return strings.Join(fields, ".")
}

func macOf(t *testing.T, value string) string {
	t.Helper()
	fields := strings.Split(value, ".")
	return fields[len(fields)-1]
}

func decodeField(t *testing.T, field string) []byte {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(field)
	if err != nil {
		t.Fatalf("decode field: %v", err)
	}
	return raw
}

// encodeUnderLabel builds a link-shaped value whose MAC covers label
// instead of linkPurpose, which is the adversary the domain-separation
// label exists to refuse.
func encodeUnderLabel(secret []byte, label string, tok LinkToken) string {
	fields := linkFields(tok)
	parts := make([]string, 0, len(fields)+1)
	for _, f := range fields {
		parts = append(parts, base64.RawURLEncoding.EncodeToString(f))
	}
	parts = append(parts, base64.RawURLEncoding.EncodeToString(sign(secret, label, fields...)))
	return strings.Join(parts, ".")
}
