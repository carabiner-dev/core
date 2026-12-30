// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Selectors as text. Which resources something reaches is written as a
// list of terms, each "kind:expression":
//
//	label:tier=prod
//	label:team in (web, api)
//	role:root,supporting
//	relation:dependsOn
//	place:/services
//	kind:repository
//
// The kind is what stands before the first colon and the expression is
// read by the kind. A label never holds a colon, key or value, so a term
// splits there and nothing is escaped. Every term must hold: "one of" is
// said inside a term, by the label grammar's "in" or by a list.
//
// The terms are the text form of MemberSelector and parse into it. What a
// selector matches is not said here.

// The kinds of term.
const (
	// SelectorLabel selects by effective labels: one requirement of the
	// label grammar (ParseLabelRequirement).
	SelectorLabel = "label"
	// SelectorRole selects by the member's role in its project: one of the
	// roles listed (root, dependency, supporting, unrelated, dependent).
	SelectorRole = "role"
	// SelectorRelation selects by the type of the edge that reaches the
	// member: one of the types listed.
	SelectorRelation = "relation"
	// SelectorPlace selects by the folder the member is placed in or
	// below.
	SelectorPlace = "place"
	// SelectorKind selects by what the member is: one of repository,
	// codebase, artifact.
	SelectorKind = "kind"
)

// SelectorKinds lists the kinds of term, sorted.
var SelectorKinds = []string{SelectorKind, SelectorLabel, SelectorPlace, SelectorRelation, SelectorRole}

// ErrInvalidSelectorTerm marks a term that cannot be read.
var ErrInvalidSelectorTerm = errors.New("invalid selector term")

// SplitSelectorTerm splits a term into its kind and its expression at the
// first colon. Both must say something.
func SplitSelectorTerm(term string) (kind, expression string, err error) {
	kind, expression, found := strings.Cut(strings.TrimSpace(term), ":")
	kind, expression = strings.TrimSpace(kind), strings.TrimSpace(expression)
	if !found || kind == "" || expression == "" {
		return "", "", fmt.Errorf("%w: %q is not kind:expression (label:tier=prod)", ErrInvalidSelectorTerm, term)
	}
	return kind, expression, nil
}

// ParseMemberSelector reads a list of terms into a member selector, and
// validates it. A kind outside of allowed is refused, saying which are
// taken; with none given, every kind is. Each kind but label is said in
// one term, listing what it admits: two terms of it could not both hold.
// No terms is no selector (nil): what that means is the caller's to say.
func ParseMemberSelector(terms []string, allowed ...string) (*MemberSelector, error) {
	if len(allowed) == 0 {
		allowed = SelectorKinds
	}
	if len(terms) == 0 {
		return nil, nil //nolint:nilnil // no terms is no selector, not an error
	}
	out := &MemberSelector{}
	said := map[string]bool{}
	for _, term := range terms {
		kind, expression, err := SplitSelectorTerm(term)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(SelectorKinds, kind) {
			return nil, fmt.Errorf("%w: %q: no kind %q (%s)", ErrInvalidSelectorTerm, term, kind, strings.Join(allowed, ", "))
		}
		if !slices.Contains(allowed, kind) {
			return nil, fmt.Errorf("%w: %q: a %s term is not taken here (%s)", ErrInvalidSelectorTerm, term, kind, strings.Join(allowed, ", "))
		}
		if kind != SelectorLabel && said[kind] {
			return nil, fmt.Errorf("%w: %q: %s is said twice; list what it admits in one term", ErrInvalidSelectorTerm, term, kind)
		}
		said[kind] = true
		if err := addSelectorTerm(out, kind, expression); err != nil {
			return nil, fmt.Errorf("%w: %q: %w", ErrInvalidSelectorTerm, term, err)
		}
	}
	if err := out.Validate(); err != nil {
		return nil, err
	}
	return out, nil
}

// addSelectorTerm reads one term's expression into the selector.
func addSelectorTerm(out *MemberSelector, kind, expression string) error {
	switch kind {
	case SelectorLabel:
		if out.GetLabels() == nil {
			out.Labels = &LabelSelector{}
		}
		return addLabelRequirement(out.GetLabels(), expression)
	case SelectorRole:
		for _, name := range selectorList(expression) {
			role, ok := MemberRole_value["MEMBER_ROLE_"+strings.ToUpper(name)]
			if !ok || role == int32(MemberRole_MEMBER_ROLE_UNSPECIFIED) {
				return fmt.Errorf("no role %q (%s)", name, strings.Join(enumNames(MemberRole_name, "MEMBER_ROLE_"), ", "))
			}
			out.Roles = append(out.Roles, MemberRole(role))
		}
	case SelectorRelation:
		out.RelationshipTypes = append(out.RelationshipTypes, selectorList(expression)...)
	case SelectorPlace:
		out.FolderPathPrefix = expression
	case SelectorKind:
		for _, name := range selectorList(expression) {
			k, ok := MemberKind_value["MEMBER_KIND_"+strings.ToUpper(name)]
			if !ok || k == int32(MemberKind_MEMBER_KIND_UNSPECIFIED) {
				return fmt.Errorf("no kind of member %q (%s)", name, strings.Join(enumNames(MemberKind_name, "MEMBER_KIND_"), ", "))
			}
			out.Kinds = append(out.Kinds, MemberKind(k))
		}
	}
	return nil
}

// selectorList is the entries of a comma separated list.
func selectorList(expression string) []string {
	var out []string
	for entry := range strings.SplitSeq(expression, ",") {
		out = append(out, strings.TrimSpace(entry))
	}
	return out
}

// enumNames is the names an enum's values are written with in a term:
// lower case, without the prefix, the unspecified value left out, sorted.
func enumNames(names map[int32]string, prefix string) []string {
	var out []string
	for value, name := range names {
		if value == 0 {
			continue
		}
		out = append(out, strings.ToLower(strings.TrimPrefix(name, prefix)))
	}
	slices.Sort(out)
	return out
}

// ParseLabelSelector reads a label selector written as text, in the syntax
// Kubernetes made familiar: requirements separated by commas, all of which
// must hold (ParseLabelRequirement says what one is). Empty text is no
// selector (nil). Anything else must read into a valid selector.
func ParseLabelSelector(text string) (*LabelSelector, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil //nolint:nilnil // no text is no selector, not an error
	}
	parts, err := splitLabelRequirements(text)
	if err != nil {
		return nil, err
	}
	out := &LabelSelector{}
	for _, part := range parts {
		if err := addLabelRequirement(out, part); err != nil {
			return nil, err
		}
	}
	if err := out.Validate(); err != nil {
		return nil, err
	}
	return out, nil
}

// ParseLabelRequirement reads one requirement on a label:
//
//	tier=prod            the key is set with this value ("==" works too)
//	experimental=        the key is set with an empty value (a tag)
//	tier!=prod           the key is not set, or has another value
//	owner                the key is set, with any value
//	!deprecated          the key is not set
//	lang in (go,rust)    the key is set with one of these values
//	lang notin (go,rust) the key is not set, or has none of these values
//
// A list in parentheses names at least one value and no empty ones.
func ParseLabelRequirement(text string) (*LabelSelector, error) {
	out := &LabelSelector{}
	if err := addLabelRequirement(out, text); err != nil {
		return nil, err
	}
	if err := out.Validate(); err != nil {
		return nil, err
	}
	return out, nil
}

// splitLabelRequirements splits a selector at the commas outside
// parentheses.
func splitLabelRequirements(text string) ([]string, error) {
	var (
		parts []string
		depth int
		start int
	)
	for i, r := range text {
		switch r {
		case '(':
			depth++
			if depth > 1 {
				return nil, fmt.Errorf("%w: nested parentheses in %q", ErrInvalidSelector, text)
			}
		case ')':
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("%w: unmatched %q in %q", ErrInvalidSelector, ")", text)
			}
		case ',':
			if depth == 0 {
				parts = append(parts, text[start:i])
				start = i + 1
			}
		}
	}
	if depth != 0 {
		return nil, fmt.Errorf("%w: unmatched %q in %q", ErrInvalidSelector, "(", text)
	}
	parts = append(parts, text[start:])
	for i, part := range parts {
		parts[i] = strings.TrimSpace(part)
		if parts[i] == "" {
			return nil, fmt.Errorf("%w: empty requirement in %q", ErrInvalidSelector, text)
		}
	}
	return parts, nil
}

// addLabelRequirement reads one requirement into the selector.
func addLabelRequirement(sel *LabelSelector, text string) error {
	part := strings.TrimSpace(text)
	if part == "" {
		return fmt.Errorf("%w: an empty requirement", ErrInvalidSelector)
	}
	// Set-based forms first: "key in (a,b)" and "key notin (a,b)".
	if open := strings.IndexByte(part, '('); open >= 0 {
		return addLabelSet(sel, part, open)
	}
	if strings.Contains(part, ",") {
		return fmt.Errorf("%w: %q holds more than one requirement", ErrInvalidSelector, part)
	}
	if key, value, ok := strings.Cut(part, "!="); ok {
		sel.MatchExpressions = append(sel.MatchExpressions, &LabelRequirement{
			Key: strings.TrimSpace(key), Operator: LabelOperator_LABEL_OPERATOR_NOT_IN, Values: []string{strings.TrimSpace(value)},
		})
		return nil
	}
	if key, value, ok := strings.Cut(part, "="); ok {
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(strings.TrimPrefix(value, "="))
		if previous, twice := sel.GetMatchLabels()[key]; twice && previous != value {
			return fmt.Errorf("%w: %q is required to equal both %q and %q", ErrInvalidSelector, key, previous, value)
		}
		if sel.MatchLabels == nil {
			sel.MatchLabels = map[string]string{}
		}
		sel.MatchLabels[key] = value
		return nil
	}
	if key, ok := strings.CutPrefix(part, "!"); ok {
		sel.MatchExpressions = append(sel.MatchExpressions, &LabelRequirement{
			Key: strings.TrimSpace(key), Operator: LabelOperator_LABEL_OPERATOR_DOES_NOT_EXIST,
		})
		return nil
	}
	if strings.ContainsAny(part, " \t") {
		return fmt.Errorf("%w: cannot read %q", ErrInvalidSelector, part)
	}
	sel.MatchExpressions = append(sel.MatchExpressions, &LabelRequirement{Key: part, Operator: LabelOperator_LABEL_OPERATOR_EXISTS})
	return nil
}

// addLabelSet reads "key in (a,b)" or "key notin (a,b)", whose list opens
// at open.
func addLabelSet(sel *LabelSelector, part string, open int) error {
	if !strings.HasSuffix(part, ")") {
		return fmt.Errorf("%w: %q must end with %q", ErrInvalidSelector, part, ")")
	}
	head := strings.Fields(part[:open])
	if len(head) != 2 {
		return fmt.Errorf("%w: %q: expected \"key in (…)\" or \"key notin (…)\"", ErrInvalidSelector, part)
	}
	var op LabelOperator
	switch head[1] {
	case "in":
		op = LabelOperator_LABEL_OPERATOR_IN
	case "notin":
		op = LabelOperator_LABEL_OPERATOR_NOT_IN
	default:
		return fmt.Errorf("%w: %q: unknown operator %q", ErrInvalidSelector, part, head[1])
	}
	var values []string
	for value := range strings.SplitSeq(part[open+1:len(part)-1], ",") {
		value = strings.TrimSpace(value)
		// An empty list, or an empty entry, is a typo and not a wish for
		// the empty value: a tag is selected with "key=".
		if value == "" {
			return fmt.Errorf("%w: %q lists an empty value; select a tag with \"key=\"", ErrInvalidSelector, part)
		}
		values = append(values, value)
	}
	sel.MatchExpressions = append(sel.MatchExpressions, &LabelRequirement{Key: head[0], Operator: op, Values: values})
	return nil
}
