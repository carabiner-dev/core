// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

const (
	testRepositoryID = "0a1b2c3d-0000-4000-8000-00000000abcd"
	poolBuild        = "build"
	termPoolBuild    = "label:pool=" + poolBuild
	termSystemGitHub = "system:github"
	notARepository   = "does not name a repository"
)

func TestParseRunnerSelector(t *testing.T) {
	t.Parallel()
	got, err := ParseRunnerSelector([]string{
		termPoolBuild, " system: github ", "namespace:github/acme, github/other",
		"repository:github/acme/app," + testRepositoryID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Systems, []string{SourceGitHub}) ||
		!slices.Equal(got.Namespaces, []string{"github/acme", "github/other"}) ||
		!slices.Equal(got.Repositories, []string{"github/acme/app", testRepositoryID}) ||
		got.Labels.GetMatchLabels()["pool"] != poolBuild || !got.ByPlace() {
		t.Fatalf("selector = %+v", got)
	}

	// Labels alone ask nothing of where a runner runs; no terms is no
	// selector.
	labels, err := ParseRunnerSelector([]string{termPoolBuild})
	if err != nil || labels.ByPlace() {
		t.Fatalf("labels alone: %+v, %v", labels, err)
	}
	none, err := ParseRunnerSelector(nil)
	if err != nil || none != nil || none.ByPlace() {
		t.Fatalf("no terms: %+v, %v", none, err)
	}
	// A system under the organization it is registered to.
	if _, err := ParseRunnerSelector([]string{"system:carabiner/github"}); err != nil {
		t.Fatal(err)
	}
}

func TestParseRunnerSelectorRefuses(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		terms   []string
		allowed []string
		want    string
	}{
		"a kind that selects members":   {[]string{SelectorRole + ":root"}, nil, "selects a runner"},
		"a kind not taken here":         {[]string{"repository:github/acme/app"}, []string{SelectorLabel}, "not taken here"},
		"a kind said twice":             {[]string{termSystemGitHub, "system:gitlab"}, nil, "said twice"},
		"a repository without its path": {[]string{"repository:app"}, nil, notARepository},
		"a repository one part short":   {[]string{"repository:acme/app"}, nil, notARepository},
		"a namespace without a system":  {[]string{"namespace:acme"}, nil, "does not name a namespace"},
		"a system three parts long":     {[]string{"system:a/b/c"}, nil, "does not name a system"},
		"an empty entry":                {[]string{"namespace:github/acme,"}, nil, "does not name a namespace"},
		"a name with a space":           {[]string{"repository:github/ac me/app"}, nil, notARepository},
		"a term with no expression":     {[]string{"system:"}, nil, "kind:expression"},
		"a bad label":                   {[]string{"label:a in ()"}, nil, "empty value"},
	} {
		_, err := ParseRunnerSelector(tc.terms, tc.allowed...)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want one saying %q", name, err, tc.want)
			continue
		}
		if !errors.Is(err, ErrInvalidSelectorTerm) && !errors.Is(err, ErrInvalidSelector) {
			t.Errorf("%s: err %v is not a selector error", name, err)
		}
	}
}

func TestRunnerSelectorMatches(t *testing.T) {
	t.Parallel()
	// A runner that joined as a repository: every way its place is named.
	inApp := &Runner{
		Systems:      []string{SourceGitHub, "carabiner/github"},
		Namespaces:   []string{"github/acme"},
		Repositories: []string{"github/acme/app", testRepositoryID},
	}
	// One that joined as itself, with labels.
	enrolled := &Runner{Labels: map[string]string{"pool": poolBuild}}

	for name, tc := range map[string]struct {
		terms  []string
		runner *Runner
		want   bool
	}{
		"its repository by name":           {[]string{"repository:github/acme/app"}, inApp, true},
		"its repository by identity":       {[]string{"repository:" + testRepositoryID}, inApp, true},
		"one of the repositories listed":   {[]string{"repository:github/acme/web,github/acme/app"}, inApp, true},
		"another repository":               {[]string{"repository:github/acme/web"}, inApp, false},
		"its namespace":                    {[]string{"namespace:github/acme"}, inApp, true},
		"its system":                       {[]string{termSystemGitHub}, inApp, true},
		"its system and another namespace": {[]string{termSystemGitHub, "namespace:github/other"}, inApp, false},
		"a label it does not carry":        {[]string{termSystemGitHub, termPoolBuild}, inApp, false},
		"a place, of a runner with none":   {[]string{termSystemGitHub}, enrolled, false},
		"a label, of a runner carrying it": {[]string{termPoolBuild}, enrolled, true},
	} {
		sel, err := ParseRunnerSelector(tc.terms)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := sel.Matches(tc.runner); got != tc.want {
			t.Errorf("%s: matches = %v, want %v", name, got, tc.want)
		}
	}
	// No selector asks nothing.
	var none *RunnerSelector
	if !none.Matches(enrolled) || !none.Matches(inApp) {
		t.Error("no selector refused a runner")
	}
}
