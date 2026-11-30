package main

import "testing"

func TestRecordReferenceRegistered(t *testing.T) {
	cmd, _, err := newRootCmd().Find([]string{"subsonic", "record-reference"})
	if err != nil || cmd.Name() != "record-reference" || cmd.Parent().Name() != "subsonic" {
		t.Fatalf("Find(subsonic record-reference) = %v, %v", cmd, err)
	}
}
