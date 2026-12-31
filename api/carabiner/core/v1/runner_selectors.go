// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Selecting runners. Which runners take a job is written as selector
// terms, as everything is (selectors.go):
//
//	label:pool=build
//	system:github
//	namespace:github/acme
//	repository:github/acme/app
//
// A label is what a runner says of itself. The other three are where a
// runner runs, which is proven and not said: a runner that joined from a
// place is that repository, the namespace the repository is under and
// the system the namespace is of (a runner started by a repository's own
// pipeline, for one). A term of those kinds lists the ones it admits, and
// holds for a runner that is one of them. Every term must hold.
//
// Any runner of the platform is selected this way, whatever it runs. What
// uses a selector says which kinds it takes (ParseRunnerSelector).

// The kinds of term that select a runner by where it runs.
const (
	// SelectorSystem selects runners running in one of the systems
	// listed: a system's name ("github"), or its name under the
	// organization it is registered to ("carabiner/github").
	SelectorSystem = "system"
	// SelectorNamespace selects runners running under one of the
	// namespaces listed: "<system>/<name>" ("github/acme"), or the
	// namespace's platform identity (a UUID).
	SelectorNamespace = "namespace"
	// SelectorRepository selects runners running in one of the
	// repositories listed: "<system>/<namespace>/<name>"
	// ("github/acme/app"), or the repository's platform identity (a UUID).
	SelectorRepository = "repository"
)

// RunnerSelectorKinds lists the kinds of term that select a runner, sorted.
var RunnerSelectorKinds = []string{SelectorLabel, SelectorNamespace, SelectorRepository, SelectorSystem}

var (
	// selectorSegment is one part of a name in a term: what a system, an
	// account or a repository is named with.
	selectorSegment = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	// selectorUUID is a platform identity.
	selectorUUID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// RunnerSelector selects runners: those every set field admits. It is
// what a list of terms reads into (ParseRunnerSelector).
type RunnerSelector struct {
	// Labels admits runners whose labels satisfy the selector.
	Labels *LabelSelector
	// Systems, Namespaces and Repositories admit runners running in one
	// of those listed, each as written in its term.
	Systems      []string
	Namespaces   []string
	Repositories []string
}

// Runner is what a runner selector is matched against.
type Runner struct {
	// Labels is what the runner says of itself.
	Labels map[string]string
	// Systems, Namespaces and Repositories say where the runner runs, by
	// proof: every way the place is referred to (its platform identity,
	// its name), so a term written either way finds it. Empty for a
	// runner that joined as itself and runs nowhere the platform knows.
	Systems      []string
	Namespaces   []string
	Repositories []string
}

// ByPlace says the selector asks where a runner runs, by a system, a
// namespace or a repository term, and not for labels alone.
func (s *RunnerSelector) ByPlace() bool {
	return s != nil && len(s.Systems)+len(s.Namespaces)+len(s.Repositories) > 0
}

// Matches says the runner satisfies every term. No selector matches every
// runner.
func (s *RunnerSelector) Matches(r *Runner) bool {
	if s == nil {
		return true
	}
	if s.Labels != nil && !s.Labels.Matches(r.Labels) {
		return false
	}
	return oneOf(s.Systems, r.Systems) && oneOf(s.Namespaces, r.Namespaces) && oneOf(s.Repositories, r.Repositories)
}

// oneOf says a term listing admitted holds for what a runner is: nothing
// listed asks nothing.
func oneOf(admitted, is []string) bool {
	if len(admitted) == 0 {
		return true
	}
	return slices.ContainsFunc(admitted, func(ref string) bool { return slices.Contains(is, ref) })
}

// ParseRunnerSelector reads a list of terms into a runner selector. A
// kind outside of allowed is refused, saying which are taken; with none
// given, every kind that selects a runner is. Each kind but label is said
// in one term, listing what it admits. No terms is no selector (nil):
// what that means is the caller's to say.
func ParseRunnerSelector(terms []string, allowed ...string) (*RunnerSelector, error) {
	if len(allowed) == 0 {
		allowed = RunnerSelectorKinds
	}
	if len(terms) == 0 {
		return nil, nil //nolint:nilnil // no terms is no selector, not an error
	}
	out := &RunnerSelector{}
	said := map[string]bool{}
	for _, term := range terms {
		kind, expression, err := SplitSelectorTerm(term)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(RunnerSelectorKinds, kind) {
			return nil, fmt.Errorf("%w: %q: no kind %q selects a runner (%s)", ErrInvalidSelectorTerm, term, kind, strings.Join(allowed, ", "))
		}
		if !slices.Contains(allowed, kind) {
			return nil, fmt.Errorf("%w: %q: a %s term is not taken here (%s)", ErrInvalidSelectorTerm, term, kind, strings.Join(allowed, ", "))
		}
		if kind != SelectorLabel && said[kind] {
			return nil, fmt.Errorf("%w: %q: %s is said twice; list what it admits in one term", ErrInvalidSelectorTerm, term, kind)
		}
		said[kind] = true
		if err := addRunnerTerm(out, kind, expression); err != nil {
			return nil, fmt.Errorf("%w: %q: %w", ErrInvalidSelectorTerm, term, err)
		}
	}
	if out.Labels != nil {
		if err := out.Labels.Validate(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// addRunnerTerm reads one term's expression into the selector.
func addRunnerTerm(out *RunnerSelector, kind, expression string) error {
	if kind == SelectorLabel {
		if out.Labels == nil {
			out.Labels = &LabelSelector{}
		}
		return addLabelRequirement(out.Labels, expression)
	}
	refs := selectorList(expression)
	for _, ref := range refs {
		if err := checkPlaceReference(kind, ref); err != nil {
			return err
		}
	}
	switch kind {
	case SelectorSystem:
		out.Systems = refs
	case SelectorNamespace:
		out.Namespaces = refs
	case SelectorRepository:
		out.Repositories = refs
	}
	return nil
}

// checkPlaceReference refuses a reference that cannot name a place of its
// kind: a platform identity, or the names down to it.
func checkPlaceReference(kind, ref string) error {
	parts := strings.Split(ref, "/")
	for _, part := range parts {
		if !selectorSegment.MatchString(part) {
			return fmt.Errorf("%q does not name a %s", ref, kind)
		}
	}
	identity := len(parts) == 1 && selectorUUID.MatchString(ref)
	switch kind {
	case SelectorSystem:
		// "github", or "carabiner/github": the organization it is
		// registered to, then its name.
		if len(parts) > 2 {
			return fmt.Errorf("%q does not name a system (github)", ref)
		}
	case SelectorNamespace:
		if !identity && len(parts) != 2 {
			return fmt.Errorf("%q does not name a namespace: <system>/<name> (github/acme) or its id", ref)
		}
	case SelectorRepository:
		if !identity && len(parts) != 3 {
			return fmt.Errorf("%q does not name a repository: <system>/<namespace>/<name> (github/acme/app) or its id", ref)
		}
	}
	return nil
}
