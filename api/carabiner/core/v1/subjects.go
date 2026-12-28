// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

// TargetQualifierReleased is the qualifier of an artifact subject that
// narrows it to the artifacts of a release.
const TargetQualifierReleased = "released"

// ErrInvalidTargetSubject is returned by TargetSubject.Validate.
var ErrInvalidTargetSubject = errors.New("invalid target subject")

// Validate checks a target's subject: a set subject names one type, and
// its qualifier follows the type's rule (a glob over branches for commits,
// or the default branch alone and no glob; a glob for tags, nothing for a
// release, "released" or nothing for artifacts). An absent subject is
// valid: it reads as commits of every tracked branch.
func (s *TargetSubject) Validate() error {
	if s == nil {
		return nil
	}
	switch s.GetType() {
	case TargetSubjectType_TARGET_SUBJECT_TYPE_COMMIT:
		if s.GetDefaultBranchOnly() && s.GetQualifier() != "" {
			return fmt.Errorf("%w: the default branch alone takes no branch pattern", ErrInvalidTargetSubject)
		}
		if _, err := path.Match(s.GetQualifier(), ""); err != nil {
			return fmt.Errorf("%w: branch glob %q: %w", ErrInvalidTargetSubject, s.GetQualifier(), err)
		}
		return nil
	case TargetSubjectType_TARGET_SUBJECT_TYPE_TAG:
		if _, err := path.Match(s.GetQualifier(), ""); err != nil {
			return fmt.Errorf("%w: tag glob %q: %w", ErrInvalidTargetSubject, s.GetQualifier(), err)
		}
	case TargetSubjectType_TARGET_SUBJECT_TYPE_RELEASE:
		if s.GetQualifier() != "" {
			return fmt.Errorf("%w: a release subject takes no qualifier", ErrInvalidTargetSubject)
		}
	case TargetSubjectType_TARGET_SUBJECT_TYPE_ARTIFACT:
		if q := s.GetQualifier(); q != "" && q != TargetQualifierReleased {
			return fmt.Errorf("%w: an artifact subject takes %q or no qualifier, not %q", ErrInvalidTargetSubject, TargetQualifierReleased, q)
		}
	case TargetSubjectType_TARGET_SUBJECT_TYPE_UNSPECIFIED:
		return fmt.Errorf("%w: no type set", ErrInvalidTargetSubject)
	default:
		return fmt.Errorf("%w: unknown type", ErrInvalidTargetSubject)
	}
	if s.GetDefaultBranchOnly() {
		return fmt.Errorf("%w: only a commit subject is of the default branch alone", ErrInvalidTargetSubject)
	}
	return nil
}

// EffectiveType is the kind of subject the target is checked on, reading
// an absent subject as commits.
func (s *TargetSubject) EffectiveType() TargetSubjectType {
	if s.GetType() == TargetSubjectType_TARGET_SUBJECT_TYPE_UNSPECIFIED {
		return TargetSubjectType_TARGET_SUBJECT_TYPE_COMMIT
	}
	return s.GetType()
}

// MatchesBranch reports whether a commit subject admits commits of the
// named branch: every branch when it says nothing (the branches a
// repository is followed on bound it: an event on any other never gets
// here), the repository's default branch alone when it says so, the glob's
// matches otherwise. It is false for any other type, for no branch, for a
// glob Validate would refuse, and for the default branch alone when the
// default branch is not known.
func (s *TargetSubject) MatchesBranch(branch, defaultBranch string) bool {
	if s.EffectiveType() != TargetSubjectType_TARGET_SUBJECT_TYPE_COMMIT || branch == "" {
		return false
	}
	if s.GetDefaultBranchOnly() {
		return branch == defaultBranch
	}
	q := s.GetQualifier()
	if q == "" {
		return true
	}
	ok, err := path.Match(q, branch)
	return err == nil && ok
}

// UntrackedBranch names the one branch a commit subject is about when the
// repository is not followed on it, so that nothing will ever be evaluated
// for the target there: the default branch, for a subject on it alone in a
// repository that ignores it, or the branch a qualifier names plainly. It
// is empty when the subject admits a branch that is tracked, when it
// cannot be told (a glob is not compared with the tracked patterns; the
// default branch is not known and the set counts on it) and for any other
// type.
func (s *TargetSubject) UntrackedBranch(tracked *TrackedBranches, defaultBranch string) string {
	if s.EffectiveType() != TargetSubjectType_TARGET_SUBJECT_TYPE_COMMIT {
		return ""
	}
	if defaultBranch == "" && !tracked.GetIgnoreDefaultBranch() {
		return ""
	}
	branch := s.GetQualifier()
	switch {
	case s.GetDefaultBranchOnly():
		branch = defaultBranch
	case strings.ContainsAny(branch, `*?[\`):
		return ""
	}
	if branch == "" || tracked.Tracks(branch, defaultBranch) {
		return ""
	}
	return branch
}

// MatchesTag reports whether a tag subject admits the named tag: every tag
// when the qualifier is empty, the glob's matches otherwise. It is false
// for any other type, and for a glob Validate would refuse.
func (s *TargetSubject) MatchesTag(name string) bool {
	if s.GetType() != TargetSubjectType_TARGET_SUBJECT_TYPE_TAG {
		return false
	}
	q := s.GetQualifier()
	if q == "" {
		return true
	}
	ok, err := path.Match(q, name)
	return err == nil && ok
}

// ReleasedOnly reports whether an artifact subject admits only the
// artifacts of a release. It is false for every artifact, and for any
// other type.
func (s *TargetSubject) ReleasedOnly() bool {
	return s.GetType() == TargetSubjectType_TARGET_SUBJECT_TYPE_ARTIFACT && s.GetQualifier() == TargetQualifierReleased
}
