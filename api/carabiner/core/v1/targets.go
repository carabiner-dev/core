// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"errors"
	"fmt"
)

// ErrInvalidTargetAnchor is returned by TargetAnchor.Validate.
var ErrInvalidTargetAnchor = errors.New("invalid target anchor")

// ReplacesAll is the value in a target's replaces list that closes every
// inherited closure key: the target's anchor is the whole story.
const ReplacesAll = "*"

// PolicyClosureKeyPrefix marks the closure key of a target whose
// requirement is a policy: distinct from any framework id, so a policy
// target never implicitly closes a framework its controls touch, and a
// framework target never closes a policy.
const PolicyClosureKeyPrefix = "policy:"

// PolicyClosureKey is the closure key of a target that requires the
// policy material. A replaces entry may name it to close the inherited
// policy target explicitly.
func PolicyClosureKey(materialID string) string {
	return PolicyClosureKeyPrefix + materialID
}

// Validate checks that the anchor names exactly one point and that a
// folder path is well formed.
func (a *TargetAnchor) Validate() error {
	switch at := a.GetAt().(type) {
	case *TargetAnchor_Project:
		if !at.Project {
			return fmt.Errorf("%w: project must be true when set", ErrInvalidTargetAnchor)
		}
	case *TargetAnchor_FolderPath:
		if err := ValidateFolderPath(at.FolderPath); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidTargetAnchor, err)
		}
	case *TargetAnchor_RepositoryId:
		if at.RepositoryId == "" {
			return fmt.Errorf("%w: empty repository id", ErrInvalidTargetAnchor)
		}
	case *TargetAnchor_CodebaseId:
		if at.CodebaseId == "" {
			return fmt.Errorf("%w: empty codebase id", ErrInvalidTargetAnchor)
		}
	case *TargetAnchor_ArtifactId:
		if at.ArtifactId == "" {
			return fmt.Errorf("%w: empty artifact id", ErrInvalidTargetAnchor)
		}
	case nil:
		return fmt.Errorf("%w: nothing set", ErrInvalidTargetAnchor)
	default:
		return fmt.Errorf("%w: unknown anchor", ErrInvalidTargetAnchor)
	}
	return nil
}

// Key renders the anchor: "project", "folder:<path>", "repository:<id>",
// "codebase:<id>" or "artifact:<id>"; empty for an invalid one.
func (a *TargetAnchor) Key() string {
	switch at := a.GetAt().(type) {
	case *TargetAnchor_Project:
		return "project"
	case *TargetAnchor_FolderPath:
		return "folder:" + at.FolderPath
	case *TargetAnchor_RepositoryId:
		return "repository:" + at.RepositoryId
	case *TargetAnchor_CodebaseId:
		return "codebase:" + at.CodebaseId
	case *TargetAnchor_ArtifactId:
		return "artifact:" + at.ArtifactId
	}
	return ""
}

// Target is what a compliance target shows of itself to whoever resolves
// which targets apply: where it is set, what it narrows to under there,
// what requirement it stands for and the inherited keys it stands in for.
// Resolving is not done here. The shape stays so that the services'
// target types, which assert it, keep compiling.
type Target interface {
	GetAnchor() *TargetAnchor
	GetMembers() *MemberSelector
	// ClosureKey identifies what a nearer target replaces: the framework
	// id of a framework target, PolicyClosureKey of the material for a
	// policy target.
	ClosureKey() string
	GetReplaces() []string
}
