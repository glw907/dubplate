package config

import (
	"errors"
	"strings"
	"testing"
)

// boolSetting returns a well-formed yes-or-no setting under key, so a
// test can change exactly the field its case is about.
func boolSetting(key string) Setting {
	return Setting{
		Key:         key,
		Kind:        KindBool,
		Default:     "false",
		Form:        "true or false",
		Apply:       ApplyNextOperation,
		Description: testDescription,
		Sensitivity: NotSensitive,
	}
}

// TestBoolSetting walks a registered yes-or-no setting's validator over
// the two values it takes and the spellings strconv.ParseBool would
// also take, which it refuses so the stored value has one form.
func TestBoolSetting(t *testing.T) {
	const key = "DUBPLATE_TEST_BOOL"
	r := NewRegistry()
	r.AddSetting(boolSetting(key))
	s, ok := r.Setting(key)
	if !ok {
		t.Fatalf("Setting(%s) not registered", key)
	}

	tests := []struct {
		value string
		ok    bool
	}{
		{"true", true},
		{"false", true},
		{"", false},
		{"1", false},
		{"0", false},
		{"t", false},
		{"TRUE", false},
		{"True", false},
		{"yes", false},
		{" true", false},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			err := s.Validate(tt.value)
			if tt.ok {
				if err != nil {
					t.Errorf("Validate(%q) = %v, want nil", tt.value, err)
				}
				return
			}
			keyed, isKeyed := errors.AsType[*KeyError](err)
			if !isKeyed {
				t.Fatalf("Validate(%q) = %v, want a *KeyError", tt.value, err)
			}
			if keyed.Key != key {
				t.Errorf("Validate(%q) KeyError.Key = %q, want %q", tt.value, keyed.Key, key)
			}
			if want := `want true or false`; !strings.Contains(keyed.Reason, want) {
				t.Errorf("Validate(%q) reason = %q, want it to contain %q", tt.value, keyed.Reason, want)
			}
		})
	}
}

// TestKindBool_Parse holds Parse to the two spellings and the bool each
// names, so the settings layer's equality check compares two values.
func TestKindBool_Parse(t *testing.T) {
	for _, tt := range []struct {
		s    string
		want bool
	}{{"true", true}, {"false", false}} {
		got, err := KindBool.Parse(tt.s)
		if err != nil {
			t.Fatalf("Parse(%q): %v", tt.s, err)
		}
		if got != tt.want {
			t.Errorf("Parse(%q) = %v, want %v", tt.s, got, tt.want)
		}
	}
	if _, err := KindBool.Parse("1"); err == nil {
		t.Errorf(`Parse("1") = nil error, want a refusal`)
	}
	if got := KindBool.String(); got != "KindBool" {
		t.Errorf("KindBool.String() = %q, want %q", got, "KindBool")
	}
}

// TestBoolSetting_Panics fires every malformed yes-or-no declaration
// the family refuses at registration.
func TestBoolSetting_Panics(t *testing.T) {
	const key = "DUBPLATE_TEST_BOOL"
	with := func(edit func(*Setting)) Setting {
		s := boolSetting(key)
		edit(&s)
		return s
	}
	tests := []struct {
		name string
		s    Setting
		want []string
	}{
		{name: "a floor", s: with(func(s *Setting) { s.Floor = "false" }), want: []string{key, "floor or ceiling"}},
		{name: "a ceiling", s: with(func(s *Setting) { s.Ceiling = "true" }), want: []string{key, "floor or ceiling"}},
		{name: "allowed values", s: with(func(s *Setting) { s.Values = []string{"true"} }), want: []string{key, "allowed values"}},
		{name: "a default spelled another way", s: with(func(s *Setting) { s.Default = "0" }), want: []string{key, `invalid default "0"`}},
		{name: "no default", s: with(func(s *Setting) { s.Default = "" }), want: []string{key, `invalid default ""`}},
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

// TestBoolSetting_NotAThresholdKind proves a threshold cannot declare a
// yes-or-no: Threshold.Value has no reader for one.
func TestBoolSetting_NotAThresholdKind(t *testing.T) {
	const key = "DUBPLATE_TEST_BOOL_THRESHOLD"
	msg := panicMessage(t, func() {
		NewRegistry().AddThreshold(Threshold{Key: key, Kind: KindBool, Default: "false", Description: testDescription, Sensitivity: NotSensitive})
	})
	for _, want := range []string{key, "KindBool"} {
		if !strings.Contains(msg, want) {
			t.Errorf("panic message %q, want it to contain %q", msg, want)
		}
	}
}
