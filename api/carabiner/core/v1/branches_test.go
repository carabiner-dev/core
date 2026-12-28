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

func TestTrackedBranchesTracks(t *testing.T) {
	releases := &TrackedBranches{Branches: []string{"release-*", "release/*", brNext}}
	only := &TrackedBranches{IgnoreDefaultBranch: true, Branches: []string{"stable"}}
	for _, tc := range []struct {
		name          string
		set           *TrackedBranches
		branch, deflt string
		want          bool
	}{
		{"no setting: the default branch", nil, brMain, brMain, true},
		{"no setting: another branch", nil, brLint, brMain, false},
		{"the default by role, whatever its name", nil, brTrunk, brTrunk, true},
		{"the branch that stopped being the default", nil, brMain, brTrunk, false},
		{"an unknown default tracks nothing", nil, brMain, "", false},
		{"no branch", releases, "", brMain, false},
		{"a name", releases, brNext, brMain, true},
		{"a glob", releases, "release-1.2", brMain, true},
		{"a star does not cross a slash", releases, "release-1/fix", brMain, false},
		{"a glob under a slash", releases, "release/1.2", brMain, true},
		{"the default beside the named", releases, brMain, brMain, true},
		{"unnamed", releases, brLint, brMain, false},
		{"the default ignored", only, brMain, brMain, false},
		{"the default ignored, named kept", only, "stable", brMain, true},
		{"the default named after all", &TrackedBranches{IgnoreDefaultBranch: true, Branches: []string{brMain}}, brMain, brMain, true},
		{"nothing tracked", &TrackedBranches{IgnoreDefaultBranch: true}, brMain, brMain, false},
	} {
		if got := tc.set.Tracks(tc.branch, tc.deflt); got != tc.want {
			t.Errorf("%s: Tracks(%q, %q) = %v, want %v", tc.name, tc.branch, tc.deflt, got, tc.want)
		}
	}
	if !(&TrackedBranches{IgnoreDefaultBranch: true}).TracksNothing() || only.TracksNothing() || (*TrackedBranches)(nil).TracksNothing() {
		t.Error("TracksNothing: only a set that ignores the default and names none")
	}
}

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

func TestEffectiveTrackedBranches(t *testing.T) {
	own := &TrackedBranches{Branches: []string{brOwn}}
	project := &TrackedBranches{Branches: []string{"project"}}
	if got := EffectiveTrackedBranches(own, project); got != own {
		t.Errorf("its own replaces the project's, got %v", got)
	}
	if got := EffectiveTrackedBranches(nil, project); got != project {
		t.Errorf("unset inherits the project's, got %v", got)
	}
	if got := EffectiveTrackedBranches(nil, nil); got == nil || got.GetIgnoreDefaultBranch() || len(got.GetBranches()) != 0 {
		t.Errorf("neither set is the default branch alone, got %v", got)
	}
	// Its own empty set is a set: the default alone, whatever the project says.
	if got := EffectiveTrackedBranches(&TrackedBranches{}, project); got.Tracks("project", brMain) {
		t.Error("an own empty set must not inherit")
	}
}

func TestEventDecidingBranch(t *testing.T) {
	related := func(role SubjectRole, name string) *RelatedSubject {
		return &RelatedSubject{Role: role, Type: SubjectType_SUBJECT_TYPE_BRANCH, Descriptor_: &ResourceDescriptor{Name: name}}
	}
	push := &Event{Related: []*RelatedSubject{related(SubjectRole_SUBJECT_ROLE_ON_BRANCH, brLint)}}
	change := &Event{Related: []*RelatedSubject{
		related(SubjectRole_SUBJECT_ROLE_SOURCE_BRANCH, brLint),
		related(SubjectRole_SUBJECT_ROLE_TARGET_BRANCH, brMain),
	}}
	tag := &Event{Related: []*RelatedSubject{{Role: SubjectRole_SUBJECT_ROLE_IN_REPOSITORY, Type: SubjectType_SUBJECT_TYPE_REPOSITORY, Descriptor_: &ResourceDescriptor{Name: "acme/widgets"}}}}

	if b, named := push.DecidingBranch(); b != brLint || !named {
		t.Errorf("a push: %q, %v, want the branch it is on", b, named)
	}
	if b, named := change.DecidingBranch(); b != brMain || !named {
		t.Errorf("a change: %q, %v, want the branch it targets", b, named)
	}
	if b, named := tag.DecidingBranch(); b != "" || named {
		t.Errorf("a tag: %q, %v, want no branch", b, named)
	}

	var set *TrackedBranches
	if set.TracksEvent(push, brMain) {
		t.Error("a push to a pull request's branch is not followed")
	}
	if !set.TracksEvent(change, brMain) {
		t.Error("a change whose base is tracked is followed")
	}
	if !set.TracksEvent(tag, brMain) {
		t.Error("an event that names no branch is followed")
	}
	if (&TrackedBranches{IgnoreDefaultBranch: true}).TracksEvent(change, brMain) {
		t.Error("a change whose base is not tracked is not followed")
	}
}
