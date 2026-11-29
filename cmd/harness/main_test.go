package main

import "testing"

// TestCorpusVerbsRegistered checks that each beets corpus verb answers
// under the corpus parent and nowhere at the root.
func TestCorpusVerbsRegistered(t *testing.T) {
	for _, verb := range []string{"capture", "freeze", "synth", "seed-items"} {
		t.Run(verb, func(t *testing.T) {
			cmd, _, err := newRootCmd().Find([]string{"corpus", verb})
			if err != nil || cmd.Name() != verb || cmd.Parent().Name() != "corpus" {
				t.Fatalf("Find(corpus %s) = %v, %v", verb, cmd, err)
			}
			if root, _, _ := newRootCmd().Find([]string{verb}); root.Name() == verb {
				t.Errorf("%s also answers at the root", verb)
			}
		})
	}
}
