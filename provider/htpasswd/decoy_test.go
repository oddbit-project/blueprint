// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package htpasswd

import (
	"testing"
	"time"
)

func newDecoyContainer(t *testing.T) *Container {
	c := NewContainer()
	if err := c.AddUserPassword("alice", "secret"); err != nil {
		t.Fatal(err)
	}
	if err := c.AddUserWithHash("bob", "secret", HashTypeSHA256); err != nil {
		t.Fatal(err)
	}
	if err := c.AddUser("disabled", "!"); err != nil {
		t.Fatal(err)
	}
	return c
}

// A failed login must take as long for a missing or disabled user as for an existing one
func TestVerifyUserTimingDoesNotRevealUsers(t *testing.T) {
	c := newDecoyContainer(t)
	fastest := func(username string) time.Duration {
		best := time.Hour
		for i := 0; i < 5; i++ {
			start := time.Now()
			if valid, _ := c.VerifyUser(username, "wrong"); valid {
				t.Fatalf("%s accepted", username)
			}
			best = min(best, time.Since(start))
		}
		return best
	}
	known := fastest("alice")
	for _, username := range []string{"bob", "nobody", "disabled"} {
		if d := fastest(username); d < known/3 || d > known*3 {
			t.Errorf("%s took %v, an existing user %v", username, d, known)
		}
	}
}

// The password of the decoy entry must not let an unknown or disabled user in
func TestVerifyUserDecoyNeverMatches(t *testing.T) {
	c := newDecoyContainer(t)
	if valid, err := c.VerifyUser("nobody", "secret"); valid || err == nil {
		t.Errorf("unknown user: valid=%v err=%v", valid, err)
	}
	if valid, err := c.VerifyUser("disabled", "secret"); valid || err != nil {
		t.Errorf("disabled user: valid=%v err=%v", valid, err)
	}

	for _, username := range []string{"alice", "bob"} {
		if err := c.DeleteUser(username); err != nil {
			t.Fatal(err)
		}
	}
	if decoys := c.decoyHashes(); len(decoys) != 0 {
		t.Errorf("deleted entries still used as decoys: %v", decoys)
	}
}
