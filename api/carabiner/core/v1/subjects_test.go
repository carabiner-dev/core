// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"errors"
	"testing"
)

const (
	defaultBranch = "main"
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
		nil, // absent: commits of the default branch
		commitSubject(""),
		commitSubject("release-1.2"),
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

func TestTargetSubjectBranch(t *testing.T) {
	cases := []struct {
		subject *TargetSubject
		want    string
	}{
		{nil, defaultBranch},
		{commitSubject(""), defaultBranch},
		{commitSubject("release-1.2"), "release-1.2"},
		{tagSubject("v*"), ""},
		{releaseSubject(), ""},
	}
	for _, c := range cases {
		if got := c.subject.Branch(defaultBranch); got != c.want {
			t.Errorf("Branch(%v) = %q, want %q", c.subject, got, c.want)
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
