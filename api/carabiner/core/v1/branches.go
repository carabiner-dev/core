// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

// Tracked branches (blueprint docs/branches): which branches of a repository
// the platform follows. Here is what makes a set well formed; whether a
// set tracks a branch is the platform's to say.

// MaxTrackedBranches is how many branches a set may name.
const MaxTrackedBranches = 32

// ErrInvalidTrackedBranches is returned for a set that cannot be stored.
var ErrInvalidTrackedBranches = errors.New("invalid tracked branches")

// Validate checks the branches a set names: each a name or a glob
// path.Match reads, with no space in it, named once, and no more than
// MaxTrackedBranches of them. A nil set is valid: the default branch alone.
func (t *TrackedBranches) Validate() error {
	if n := len(t.GetBranches()); n > MaxTrackedBranches {
		return fmt.Errorf("%w: %d branches named, at most %d", ErrInvalidTrackedBranches, n, MaxTrackedBranches)
	}
	seen := map[string]bool{}
	for _, pattern := range t.GetBranches() {
		switch {
		case pattern == "":
			return fmt.Errorf("%w: an empty branch name", ErrInvalidTrackedBranches)
		case strings.ContainsAny(pattern, " \t\r\n"):
			return fmt.Errorf("%w: %q has a space in it", ErrInvalidTrackedBranches, pattern)
		case seen[pattern]:
			return fmt.Errorf("%w: %q is named twice", ErrInvalidTrackedBranches, pattern)
		}
		if _, err := path.Match(pattern, ""); err != nil {
			return fmt.Errorf("%w: %q is not a pattern: %w", ErrInvalidTrackedBranches, pattern, err)
		}
		seen[pattern] = true
	}
	return nil
}
