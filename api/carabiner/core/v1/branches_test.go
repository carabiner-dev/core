// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"errors"
	"testing"
)

// Branch names the tests use.
const (
	brMain  = "main"
	brNext  = "next"
	brLint  = "lint"
	brTrunk = "trunk"
	brOwn   = "own"
)

func TestTrackedBranchesValidate(t *testing.T) {
	many := &TrackedBranches{}
	for i := range MaxTrackedBranches + 1 {
		many.Branches = append(many.Branches, "b"+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	for _, tc := range []struct {
		name string
		set  *TrackedBranches
		ok   bool
	}{
		{"no setting", nil, true},
		{"the default alone", &TrackedBranches{}, true},
		{"names and globs", &TrackedBranches{Branches: []string{brNext, "release-*", "release/[0-9]*"}}, true},
		{"nothing tracked", &TrackedBranches{IgnoreDefaultBranch: true}, true},
		{"an empty name", &TrackedBranches{Branches: []string{""}}, false},
		{"a space", &TrackedBranches{Branches: []string{"my branch"}}, false},
		{"twice", &TrackedBranches{Branches: []string{brNext, brNext}}, false},
		{"not a pattern", &TrackedBranches{Branches: []string{"release-["}}, false},
		{"too many", many, false},
	} {
		err := tc.set.Validate()
		if (err == nil) != tc.ok {
			t.Errorf("%s: err = %v, want ok %v", tc.name, err, tc.ok)
		}
		if err != nil && !errors.Is(err, ErrInvalidTrackedBranches) {
			t.Errorf("%s: err = %v, want ErrInvalidTrackedBranches", tc.name, err)
		}
	}
}
