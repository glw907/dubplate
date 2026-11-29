package main

import "testing"

func TestRecordOracleRegistered(t *testing.T) {
	cmd, _, err := newRootCmd().Find([]string{"record-oracle"})
	if err != nil || cmd.Name() != "record-oracle" {
		t.Fatalf("Find(record-oracle) = %v, %v", cmd, err)
	}
}
