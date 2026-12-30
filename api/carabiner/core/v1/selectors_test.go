// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"errors"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
)

func TestParseMemberSelector(t *testing.T) {
	t.Parallel()
	got, err := ParseMemberSelector([]string{
		"label:tier=prod", " label: team in (ui, api) ", "label:!deprecated",
		"role:root, supporting", "relation:dependsOn", "place:/services", "kind:repository",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := &MemberSelector{
		Roles:             []MemberRole{MemberRole_MEMBER_ROLE_ROOT, MemberRole_MEMBER_ROLE_SUPPORTING},
		RelationshipTypes: []string{RelationshipDependsOn},
		FolderPathPrefix:  "/services",
		Kinds:             []MemberKind{MemberKind_MEMBER_KIND_REPOSITORY},
		Labels: &LabelSelector{
			MatchLabels: map[string]string{"tier": "prod"},
			MatchExpressions: []*LabelRequirement{
				{Key: "team", Operator: LabelOperator_LABEL_OPERATOR_IN, Values: []string{"ui", "api"}},
				{Key: "deprecated", Operator: LabelOperator_LABEL_OPERATOR_DOES_NOT_EXIST},
			},
		},
	}
	if !proto.Equal(got, want) {
		t.Errorf("selector = %v, want %v", got, want)
	}

	// No terms is no selector: what that means is the caller's.
	if got, err := ParseMemberSelector(nil); got != nil || err != nil {
		t.Errorf("no terms = %v, %v", got, err)
	}
}

func TestParseMemberSelectorRefuses(t *testing.T) {
	t.Parallel()
	const notATerm = "is not kind:expression"
	for name, tc := range map[string]struct {
		terms   []string
		allowed []string
		says    string
	}{
		"no colon":             {terms: []string{"tier=prod"}, says: notATerm},
		"no expression":        {terms: []string{"label:"}, says: notATerm},
		"no kind":              {terms: []string{":tier"}, says: notATerm},
		"an unknown kind":      {terms: []string{"name:panoptes"}, says: `no kind "name"`},
		"a kind not taken":     {terms: []string{"role:root"}, allowed: []string{SelectorLabel}, says: "a role term is not taken here (label)"},
		"a kind said twice":    {terms: []string{"role:root", "role:dependency"}, says: "role is said twice"},
		"an unknown role":      {terms: []string{"role:primary"}, says: `no role "primary" (dependency, dependent, root, supporting, unrelated)`},
		"an unknown member":    {terms: []string{"kind:service"}, says: `no kind of member "service"`},
		"an unknown relation":  {terms: []string{"relation:likes"}, says: "is not one a project may carry"},
		"a place not a path":   {terms: []string{"place:services"}, says: "folder path prefix"},
		"two requirements":     {terms: []string{"label:a=1,b=2"}, says: "more than one requirement"},
		"a label with a colon": {terms: []string{"label:tier=a:b"}, says: "value"},
		"a value twice":        {terms: []string{"label:tier=prod", "label:tier=dev"}, says: "equal both"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := ParseMemberSelector(tc.terms, tc.allowed...)
			if err == nil || !strings.Contains(err.Error(), tc.says) {
				t.Errorf("error = %v, want one saying %q", err, tc.says)
			}
		})
	}
	if _, err := ParseMemberSelector([]string{"nope"}); !errors.Is(err, ErrInvalidSelectorTerm) {
		t.Errorf("error = %v, want ErrInvalidSelectorTerm", err)
	}
}

func TestParseLabelSelector(t *testing.T) {
	t.Parallel()
	got, err := ParseLabelSelector("tier=prod, experimental=, owner, !deprecated, lang in (go,rust), os notin (windows), team!=ui, env==dev")
	if err != nil {
		t.Fatal(err)
	}
	want := &LabelSelector{
		MatchLabels: map[string]string{"tier": "prod", "experimental": "", "env": "dev"},
		MatchExpressions: []*LabelRequirement{
			{Key: "owner", Operator: LabelOperator_LABEL_OPERATOR_EXISTS},
			{Key: "deprecated", Operator: LabelOperator_LABEL_OPERATOR_DOES_NOT_EXIST},
			{Key: "lang", Operator: LabelOperator_LABEL_OPERATOR_IN, Values: []string{"go", "rust"}},
			{Key: "os", Operator: LabelOperator_LABEL_OPERATOR_NOT_IN, Values: []string{"windows"}},
			{Key: "team", Operator: LabelOperator_LABEL_OPERATOR_NOT_IN, Values: []string{"ui"}},
		},
	}
	if !proto.Equal(got, want) {
		t.Errorf("selector = %v, want %v", got, want)
	}
	if got, err := ParseLabelSelector("  "); got != nil || err != nil {
		t.Errorf("no text = %v, %v", got, err)
	}
	for text, says := range map[string]string{
		"tier in (":         `unmatched "("`,
		"tier in (a))":      `unmatched ")"`,
		"tier in ((a))":     "nested parentheses",
		"a=1,,b=2":          "empty requirement",
		"tier in ()":        "lists an empty value",
		"tier of (a)":       `unknown operator "of"`,
		"tier in (a) x":     `must end with ")"`,
		"tier prod":         "cannot read",
		"tier=prod,tier=qa": "equal both",
		"Tier/=x":           "key",
	} {
		if _, err := ParseLabelSelector(text); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%q: error = %v, want one saying %q", text, err, says)
		}
	}
	// One requirement alone, as a label term holds.
	one, err := ParseLabelRequirement("lang in (go, rust)")
	if err != nil || len(one.GetMatchExpressions()) != 1 {
		t.Errorf("one requirement = %v, %v", one, err)
	}
}
