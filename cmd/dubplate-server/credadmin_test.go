package main

import "testing"

// TestDoctorAddressCountGap proves the doctor row that names the gap in
// the admin's app password list: in the default, direct mode it warns
// that the list counts no addresses, without failing doctor, and in
// trusted-proxy mode it reads ok. Fixture state: doctorEnviron, which
// sets no trusted-proxy key, then the same with the trusted-proxy class
// turned on and satisfied.
//
// Mutation: the mode check removed (the trusted-proxy run warns).
func TestDoctorAddressCountGap(t *testing.T) {
	for _, tt := range []struct {
		name  string
		extra []string
		want  string
	}{
		{
			name: "the default mode",
			want: "warning: direct mode, so the admin's app password list counts no addresses; turn on trusted proxy to count them",
		},
		{
			name: "trusted-proxy mode",
			extra: []string{
				"DUBPLATE_TRUSTED_PROXY_ENABLED=true",
				"DUBPLATE_TRUSTED_PROXY_ADDRS=203.0.113.7",
				"DUBPLATE_TRUSTED_PROXY_HEADER=X-Forwarded-For",
			},
			want: "ok",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			environ := withEnv(doctorEnviron(t), tt.extra...)
			rows, _, err := doctorRows(t, environ)
			if err != nil {
				t.Fatalf("doctor = %v, want nil: the row warns without failing", err)
			}
			if got, ok := rows[appPasswordDoctorRow]; !ok || got != tt.want {
				t.Errorf("%q = %q (present %v), want %q", appPasswordDoctorRow, got, ok, tt.want)
			}
		})
	}
}
