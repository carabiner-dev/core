// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"errors"
	"testing"
)

const (
	defaultBranch = "main"
	brRelease     = "release-1.2"
	sampleTag     = "v1.2.3"
)

func commitSubject(branch string) *TargetSubject {
	return &TargetSubject{Type: TargetSubjectType_TARGET_SUBJECT_TYPE_COMMIT, Qualifier: branch}
}

func tagSubject(glob string) *TargetSubject {
	return &TargetSubject{Type: TargetSubjectType_TARGET_SUBJECT_TYPE_TAG, Qualifier: glob}
}

func releaseSubject() *TargetSubject {
	return &TargetSubject{Type: TargetSubjectType_TARGET_SUBJECT_TYPE_RELEASE}
}

func artifactSubject(qualifier string) *TargetSubject {
	return &TargetSubject{Type: TargetSubjectType_TARGET_SUBJECT_TYPE_ARTIFACT, Qualifier: qualifier}
}

func TestTargetSubjectValidate(t *testing.T) {
	for _, ok := range []*TargetSubject{
		nil, // absent: commits of every tracked branch
		commitSubject(""),
		commitSubject(brRelease),
		commitSubject("release-?"),
		{Type: TargetSubjectType_TARGET_SUBJECT_TYPE_COMMIT, DefaultBranchOnly: true},
		tagSubject(""),
		tagSubject("v*"),
		tagSubject("v[0-9].*"),
		releaseSubject(),
		artifactSubject(""),
		artifactSubject(TargetQualifierReleased),
	} {
		if err := ok.Validate(); err != nil {
			t.Errorf("Validate(%v) = %v, want nil", ok, err)
		}
	}
	for _, bad := range []*TargetSubject{
		{}, // set but no type
		commitSubject("release-["),
		{Type: TargetSubjectType_TARGET_SUBJECT_TYPE_COMMIT, DefaultBranchOnly: true, Qualifier: brMain},
		{Type: TargetSubjectType_TARGET_SUBJECT_TYPE_TAG, DefaultBranchOnly: true},
		{Type: TargetSubjectType_TARGET_SUBJECT_TYPE_RELEASE, DefaultBranchOnly: true},
		{Type: TargetSubjectType_TARGET_SUBJECT_TYPE_ARTIFACT, DefaultBranchOnly: true},
		tagSubject("v["),
		{Type: TargetSubjectType_TARGET_SUBJECT_TYPE_RELEASE, Qualifier: "v1"},
		artifactSubject("v*"),
		{Type: TargetSubjectType(99)},
	} {
		if err := bad.Validate(); !errors.Is(err, ErrInvalidTargetSubject) {
			t.Errorf("Validate(%v) = %v, want ErrInvalidTargetSubject", bad, err)
		}
	}
}

func TestTargetSubjectEffectiveType(t *testing.T) {
	if got := (*TargetSubject)(nil).EffectiveType(); got != TargetSubjectType_TARGET_SUBJECT_TYPE_COMMIT {
		t.Errorf("nil subject reads as %v, want commit", got)
	}
	if got := releaseSubject().EffectiveType(); got != TargetSubjectType_TARGET_SUBJECT_TYPE_RELEASE {
		t.Errorf("release subject reads as %v", got)
	}
}

func TestTargetSubjectMatchesBranch(t *testing.T) {
	onDefault := &TargetSubject{Type: TargetSubjectType_TARGET_SUBJECT_TYPE_COMMIT, DefaultBranchOnly: true}
	cases := []struct {
		name    string
		subject *TargetSubject
		branch  string
		want    bool
	}{
		// Nothing said: every branch, which the tracked set bounds.
		{"absent, the default branch", nil, defaultBranch, true},
		{"absent, another branch", nil, brRelease, true},
		{"no qualifier, another branch", commitSubject(""), "feature/x", true},
		{"no branch", commitSubject(""), "", false},
		{"the default branch alone, on it", onDefault, defaultBranch, true},
		{"the default branch alone, elsewhere", onDefault, brRelease, false},
		{"a name, itself", commitSubject(brRelease), brRelease, true},
		{"a name, another", commitSubject(brRelease), defaultBranch, false},
		{"a pattern", commitSubject("release-?.?"), brRelease, true},
		{"a glob does not cross a slash", commitSubject("feature*"), "feature/x", false},
		{"a bad glob", commitSubject("["), "[", false},
		{"a tag subject", tagSubject("v*"), defaultBranch, false},
		{"a release subject", releaseSubject(), defaultBranch, false},
	}
	for _, c := range cases {
		if got := c.subject.MatchesBranch(c.branch, defaultBranch); got != c.want {
			t.Errorf("%s: MatchesBranch(%q) = %t, want %t", c.name, c.branch, got, c.want)
		}
	}
	// The default branch alone matches nothing while it is not known.
	if onDefault.MatchesBranch(defaultBranch, "") || onDefault.MatchesBranch("", "") {
		t.Error("the default branch alone matched with no default branch known")
	}
}

func TestTargetSubjectUntrackedBranch(t *testing.T) {
	onDefault := &TargetSubject{Type: TargetSubjectType_TARGET_SUBJECT_TYPE_COMMIT, DefaultBranchOnly: true}
	releases := &TrackedBranches{Branches: []string{"release-?.?"}}
	ignoring := &TrackedBranches{IgnoreDefaultBranch: true, Branches: []string{brNext}}
	cases := []struct {
		name    string
		subject *TargetSubject
		tracked *TrackedBranches
		def     string
		want    string
	}{
		{"every branch", nil, ignoring, defaultBranch, ""},
		{"the default branch, tracked", onDefault, releases, defaultBranch, ""},
		{"the default branch, ignored", onDefault, ignoring, defaultBranch, defaultBranch},
		{"the default branch, ignored and not known", onDefault, ignoring, "", ""},
		{"a name that is tracked", commitSubject(brRelease), releases, defaultBranch, ""},
		{"a name that is the default branch", commitSubject(defaultBranch), nil, defaultBranch, ""},
		{"a name that is not tracked", commitSubject("feature"), releases, defaultBranch, "feature"},
		{"a name, nothing said", commitSubject(brRelease), nil, defaultBranch, brRelease},
		// A glob is not compared with the tracked patterns.
		{"a pattern is not compared", commitSubject("feature-*"), releases, defaultBranch, ""},
		// The set counts on a default branch that is not known.
		{"a name, the default branch not known", commitSubject("feature"), releases, "", ""},
		{"a name, the default branch ignored and not known", commitSubject("feature"), ignoring, "", "feature"},
		{"a tag subject", tagSubject("v*"), ignoring, defaultBranch, ""},
	}
	for _, c := range cases {
		if got := c.subject.UntrackedBranch(c.tracked, c.def); got != c.want {
			t.Errorf("%s: UntrackedBranch = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestTargetSubjectMatchesTag(t *testing.T) {
	cases := []struct {
		subject *TargetSubject
		tag     string
		want    bool
	}{
		{tagSubject(""), "anything", true},
		{tagSubject("v*"), sampleTag, true},
		{tagSubject("v*"), "release-1", false},
		{tagSubject("v["), "v1", false}, // a glob Validate refuses matches nothing
		{commitSubject(""), sampleTag, false},
		{nil, sampleTag, false},
	}
	for _, c := range cases {
		if got := c.subject.MatchesTag(c.tag); got != c.want {
			t.Errorf("MatchesTag(%v, %q) = %v, want %v", c.subject, c.tag, got, c.want)
		}
	}
}

func TestTargetSubjectReleasedOnly(t *testing.T) {
	if !artifactSubject(TargetQualifierReleased).ReleasedOnly() {
		t.Error("an artifact subject qualified released admits every artifact")
	}
	for _, s := range []*TargetSubject{nil, artifactSubject(""), releaseSubject(), commitSubject(TargetQualifierReleased)} {
		if s.ReleasedOnly() {
			t.Errorf("%v admits only released artifacts", s)
		}
	}
}
