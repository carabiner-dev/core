// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"errors"
	"fmt"
	"path"
)

// TargetQualifierReleased is the qualifier of an artifact subject that
// narrows it to the artifacts of a release.
const TargetQualifierReleased = "released"

// ErrInvalidTargetSubject is returned by TargetSubject.Validate.
var ErrInvalidTargetSubject = errors.New("invalid target subject")

// Validate checks a target's subject: a set subject names one type, and
// its qualifier follows the type's rule (a branch for commits, a glob for
// tags, nothing for a release, "released" or nothing for artifacts). An
// absent subject is valid: it reads as commits of the default branch.
func (s *TargetSubject) Validate() error {
	if s == nil {
		return nil
	}
	switch s.GetType() {
	case TargetSubjectType_TARGET_SUBJECT_TYPE_COMMIT:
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

// Branch is the branch a commit subject watches: its qualifier, or the
// repository's default branch when the qualifier (or the whole subject) is
// absent. It is empty for any other type.
func (s *TargetSubject) Branch(defaultBranch string) string {
	if s.EffectiveType() != TargetSubjectType_TARGET_SUBJECT_TYPE_COMMIT {
		return ""
	}
	if q := s.GetQualifier(); q != "" {
		return q
	}
	return defaultBranch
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
