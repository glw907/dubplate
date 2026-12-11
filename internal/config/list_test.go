package config

import (
	"errors"
	"strings"
	"testing"
)

// listSetting returns a well-formed list setting under key over three
// names, so a test can change exactly the field its case is about.
func listSetting(key string) Setting {
	return Setting{
		Key:         key,
		Kind:        KindList,
		Default:     "north,east",
		Form:        "names from north, east, south, comma-joined",
		Apply:       ApplyNextOperation,
		Values:      []string{"north", "east", "south"},
		Description: testDescription,
		Sensitivity: NotSensitive,
	}
}

// TestListSetting walks a registered list setting's validator over
// every shape a write can take. A refusal names the key and the name
// at fault, so a refusal for the wrong reason fails its row.
func TestListSetting(t *testing.T) {
	const key = "DUBPLATE_TEST_LIST"
	r := NewRegistry()
	r.AddSetting(listSetting(key))
	s, ok := r.Setting(key)
	if !ok {
		t.Fatalf("Setting(%s) not registered", key)
	}

	tests := []struct {
		name  string
		value string
		want  string // empty: accepted
	}{
		{name: "the default", value: "north,east"},
		{name: "a reordering", value: "east,north"},
		{name: "every name, reordered", value: "south,north,east"},
		{name: "one name", value: "south"},
		{name: "an empty list", value: ""},
		{name: "an unknown name", value: "north,west", want: `name "west" is not one of north, east, south`},
		{name: "an unknown name alone", value: "west", want: `name "west" is not one of north, east, south`},
		{name: "a name differing only in case", value: "North", want: `name "North" is not one of`},
		{name: "a repeat", value: "north,east,north", want: `name "north" is listed twice`},
		{name: "a blank between commas", value: "north,,east", want: `name "" is not one of`},
		{name: "a trailing comma", value: "north,", want: `name "" is not one of`},
		{name: "a name padded with a space", value: "north, east", want: `name " east" is not one of`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := s.Validate(tt.value)
			if tt.want == "" {
				if err != nil {
					t.Errorf("Validate(%q) = %v, want nil", tt.value, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("Validate(%q) = nil, want an error containing %q", tt.value, tt.want)
			}
			keyed, ok := errors.AsType[*KeyError](err)
			if !ok {
				t.Fatalf("Validate(%q) = %T, want a *KeyError", tt.value, err)
			}
			if keyed.Key != key {
				t.Errorf("Validate(%q) KeyError.Key = %q, want %q", tt.value, keyed.Key, key)
			}
			if !strings.Contains(keyed.Reason, tt.want) {
				t.Errorf("Validate(%q) reason = %q, want it to contain %q", tt.value, keyed.Reason, tt.want)
			}
		})
	}
}

// TestListSetting_ParseKeepsOrder proves two lists compare equal only
// when they hold the same names in the same order, so the settings
// layer's equality check sees a reordering as a change.
func TestListSetting_ParseKeepsOrder(t *testing.T) {
	a, err := KindList.Parse("north,east")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	same, err := KindList.Parse("north,east")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	reordered, err := KindList.Parse("east,north")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if a != same {
		t.Errorf("Parse(%q) = %v and %v, want equal", "north,east", a, same)
	}
	if a == reordered {
		t.Errorf("Parse(%q) == Parse(%q), want a reordering to differ", "north,east", "east,north")
	}
	if got := KindList.String(); got != "KindList" {
		t.Errorf("KindList.String() = %q, want %q", got, "KindList")
	}
}

// TestListSetting_Panics fires every malformed list declaration the
// family refuses at registration.
func TestListSetting_Panics(t *testing.T) {
	const key = "DUBPLATE_TEST_LIST"
	with := func(edit func(*Setting)) Setting {
		s := listSetting(key)
		edit(&s)
		return s
	}
	tests := []struct {
		name string
		s    Setting
		want []string
	}{
		{name: "no allowed values", s: with(func(s *Setting) { s.Values, s.Default = nil, "" }), want: []string{key, "no allowed values"}},
		{name: "a floor", s: with(func(s *Setting) { s.Floor = "1" }), want: []string{key, "floor or ceiling"}},
		{name: "a ceiling", s: with(func(s *Setting) { s.Ceiling = "9" }), want: []string{key, "floor or ceiling"}},
		{name: "a default with an unknown name", s: with(func(s *Setting) { s.Default = "north,west" }), want: []string{key, `invalid default "north,west"`, `"west"`}},
		{name: "a default with a repeat", s: with(func(s *Setting) { s.Default = "east,east" }), want: []string{key, `invalid default "east,east"`, "twice"}},
		{name: "an allowed value holding a comma", s: with(func(s *Setting) { s.Values = []string{"north", "east,south"} }), want: []string{key, `"east,south"`, "comma"}},
		{name: "an allowed value given twice", s: with(func(s *Setting) { s.Values = []string{"north", "east", "north"} }), want: []string{key, `"north"`, "twice"}},
		{name: "an empty allowed value", s: with(func(s *Setting) { s.Values = []string{"north", "east", ""} }), want: []string{key, "empty"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := panicMessage(t, func() { NewRegistry().AddSetting(tt.s) })
			for _, want := range tt.want {
				if !strings.Contains(msg, want) {
					t.Errorf("panic message %q, want it to contain %q", msg, want)
				}
			}
		})
	}
}

// TestListSetting_NotAThresholdKind proves a threshold cannot declare
// a list: a threshold has no closed set to check its names against.
func TestListSetting_NotAThresholdKind(t *testing.T) {
	const key = "DUBPLATE_TEST_LIST_THRESHOLD"
	msg := panicMessage(t, func() {
		NewRegistry().AddThreshold(Threshold{Key: key, Kind: KindList, Default: "north", Description: testDescription, Sensitivity: NotSensitive})
	})
	for _, want := range []string{key, "KindList"} {
		if !strings.Contains(msg, want) {
			t.Errorf("panic message %q, want it to contain %q", msg, want)
		}
	}
}
