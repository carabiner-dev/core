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
