// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"errors"
	"fmt"
	"slices"
	"strings"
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

// Contains reports whether the member is under the anchor: every member is
// under the project, a member under the folders on its path, a repository
// and its codebases and artifacts under the repository, a codebase or an
// artifact under itself. An absent anchor is an organization target's — it
// has no project tree to anchor in — and contains every member, as the
// outermost layer of the walk.
func (a *TargetAnchor) Contains(m *Member) bool {
	if a == nil {
		return true
	}
	if a.Validate() != nil {
		return false
	}
	switch at := a.GetAt().(type) {
	case *TargetAnchor_Project:
		return true
	case *TargetAnchor_FolderPath:
		return FolderPathHasPrefix(m.FolderPath, at.FolderPath)
	case *TargetAnchor_RepositoryId:
		switch m.Kind {
		case MemberKind_MEMBER_KIND_REPOSITORY:
			return m.ID == at.RepositoryId
		case MemberKind_MEMBER_KIND_CODEBASE, MemberKind_MEMBER_KIND_ARTIFACT:
			return m.RepositoryID == at.RepositoryId
		case MemberKind_MEMBER_KIND_UNSPECIFIED:
			return false
		}
	case *TargetAnchor_CodebaseId:
		return m.Kind == MemberKind_MEMBER_KIND_CODEBASE && m.ID == at.CodebaseId
	case *TargetAnchor_ArtifactId:
		return m.Kind == MemberKind_MEMBER_KIND_ARTIFACT && m.ID == at.ArtifactId
	}
	return false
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

// distance ranks how near an anchor that contains the member is to it:
// the codebase or artifact itself, its repository, then the folders from
// the deepest up, then the project, then the organization (an absent
// anchor). Smaller is nearer.
func (a *TargetAnchor) distance(m *Member) int {
	const (
		self         = 0
		repository   = 1
		folders      = 2
		project      = 1 << 30
		organization = project + 1
	)
	if a == nil {
		return organization
	}
	switch at := a.GetAt().(type) {
	case *TargetAnchor_CodebaseId, *TargetAnchor_ArtifactId:
		return self
	case *TargetAnchor_RepositoryId:
		if m.Kind == MemberKind_MEMBER_KIND_REPOSITORY {
			return self
		}
		return repository
	case *TargetAnchor_FolderPath:
		return folders + folderDepth(m.FolderPath) - folderDepth(at.FolderPath)
	default:
		return project
	}
}

// folderDepth is the number of segments in a folder path: 0 for "/".
func folderDepth(path string) int {
	if path == "/" || path == "" {
		return 0
	}
	return strings.Count(path, "/")
}

// Target is a compliance target as the resolver needs it: where it is
// set, what it narrows to under there, what requirement it stands for and
// the inherited keys it stands in for. nomos's ComplianceTarget satisfies
// it.
type Target interface {
	GetAnchor() *TargetAnchor
	GetMembers() *MemberSelector
	// ClosureKey identifies what a nearer target replaces: the framework
	// id of a framework target, PolicyClosureKey of the material for a
	// policy target. Overlap between the kinds never closes: a policy
	// whose controls touch a framework contributes to its grid and leaves
	// the framework target standing.
	ClosureKey() string
	GetReplaces() []string
}

// TargetReaches reports whether a target applies to a member before
// inheritance is considered: its anchor contains the member and its
// selector, when set, matches it.
func TargetReaches(t Target, m *Member) bool {
	if !t.GetAnchor().Contains(m) {
		return false
	}
	return t.GetMembers() == nil || t.GetMembers().Matches(m)
}

// EffectiveTargets resolves the targets that apply to a member, nearest
// anchor first. Walking the member's anchors from the nearest out —
// ending at the organization's anchorless targets, the outermost layer —
// the targets reaching it at an anchor apply unless their closure key is
// closed; after the anchor, their keys close, and so do the ones they
// list in replaces (ReplacesAll closes everything and ends the walk).
// Every target at one anchor applies, whatever its siblings close.
func EffectiveTargets[T Target](m *Member, targets []T) []T {
	byDistance := map[int][]T{}
	for _, t := range targets {
		if TargetReaches(t, m) {
			d := t.GetAnchor().distance(m)
			byDistance[d] = append(byDistance[d], t)
		}
	}
	distances := make([]int, 0, len(byDistance))
	for d := range byDistance {
		distances = append(distances, d)
	}
	slices.Sort(distances)

	closed := map[string]bool{}
	var out []T
	for _, d := range distances {
		var closing []string
		all := false
		for _, t := range byDistance[d] {
			if closed[t.ClosureKey()] {
				continue
			}
			out = append(out, t)
			closing = append(closing, t.ClosureKey())
			for _, r := range t.GetReplaces() {
				if r == ReplacesAll {
					all = true
				} else {
					closing = append(closing, r)
				}
			}
		}
		for _, f := range closing {
			closed[f] = true
		}
		if all {
			break
		}
	}
	return out
}
