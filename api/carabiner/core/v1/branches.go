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
// the platform follows. The functions here are the one place that says
// whether a set tracks a branch and which branch of an event decides, so
// every service agrees.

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

// Tracks reports whether the set tracks a branch of a repository whose
// default branch is defaultBranch. The default branch is tracked by role:
// whichever it is now, unless the set ignores it, and not at all when it
// is not known. A nil set tracks the default branch alone. No branch is
// never tracked.
func (t *TrackedBranches) Tracks(branch, defaultBranch string) bool {
	if branch == "" {
		return false
	}
	if !t.GetIgnoreDefaultBranch() && branch == defaultBranch {
		return true
	}
	for _, pattern := range t.GetBranches() {
		if matched, err := path.Match(pattern, branch); err == nil && matched {
			return true
		}
	}
	return false
}

// TracksNothing reports whether the set follows no branch at all: it
// ignores the default one and names none.
func (t *TrackedBranches) TracksNothing() bool {
	return t.GetIgnoreDefaultBranch() && len(t.GetBranches()) == 0
}

// EffectiveTrackedBranches is the set in effect on a repository: its own
// when it has one, which replaces its project's, else its project's, else
// the default branch alone. Never nil.
func EffectiveTrackedBranches(repository, project *TrackedBranches) *TrackedBranches {
	switch {
	case repository != nil:
		return repository
	case project != nil:
		return project
	default:
		return &TrackedBranches{}
	}
}

// DecidingBranch is the branch of an event that says whether the event is
// followed: for a change (a pull request) the branch it targets, since its
// own is never tracked; otherwise the branch the event happened on. named
// is false for an event that names neither (a tag, a release, an artifact,
// an annotation whose source does not know the branch): no branch decides
// for it.
func (e *Event) DecidingBranch() (branch string, named bool) {
	var on string
	for _, rel := range e.GetRelated() {
		name := rel.GetDescriptor_().GetName()
		if name == "" {
			continue
		}
		role := rel.GetRole()
		if role == SubjectRole_SUBJECT_ROLE_TARGET_BRANCH {
			return name, true
		}
		if role == SubjectRole_SUBJECT_ROLE_ON_BRANCH && on == "" {
			on = name
		}
	}
	return on, on != ""
}

// TracksEvent reports whether an event of a repository is followed under
// the set: the branch that decides for it is tracked, or no branch decides.
func (t *TrackedBranches) TracksEvent(event *Event, defaultBranch string) bool {
	branch, named := event.DecidingBranch()
	return !named || t.Tracks(branch, defaultBranch)
}
