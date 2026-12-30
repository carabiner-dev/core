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
