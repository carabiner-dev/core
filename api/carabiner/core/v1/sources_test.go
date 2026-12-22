// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"errors"
	"slices"
	"testing"
)

const (
	// otherSystem is a source system that is not GitHub.
	otherSystem = SystemGitLab
	changed     = "changed"
)

// The catalog holds together: names are distinct, every source is asked
// about a type that is collected, every collection is on events the event
// catalog has and that yield a subject of its type to ask about, and every
// default is a source of the catalog for that type.
func TestAttestationSourcesAreWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range AttestationSources() {
		if s.Name == "" {
			t.Errorf("a source has no name: %+v", s)
		}
		if seen[s.Name] {
			t.Errorf("source %s is listed twice", s.Name)
		}
		seen[s.Name] = true
		if !slices.Contains(CollectedSubjectTypes(), s.Subject) {
			t.Errorf("source %s is asked about a %s, which is never collected", s.Name, SubjectTypeName(s.Subject))
		}
		if len(s.Needs) == 0 {
			t.Errorf("source %s says nothing of what it needs of its system", s.Name)
		}
		got, ok := LookupAttestationSource(s.Name)
		if !ok || got.Name != s.Name {
			t.Errorf("source %s is not found by its name", s.Name)
		}
	}

	types := map[SubjectType]bool{}
	for _, c := range collections {
		name := SubjectTypeName(c.subject)
		if types[c.subject] {
			t.Errorf("the %s is collected twice", name)
		}
		types[c.subject] = true
		if len(c.on) == 0 {
			t.Errorf("the %s is never collected", name)
		}
		for _, et := range c.on {
			kind, ok := LookupEventKind(et)
			if !ok {
				t.Errorf("the %s is collected on %v, which is not an event kind", name, et)
				continue
			}
			found := false
			for _, s := range kind.Collects() {
				found = found || s.Type == c.subject
			}
			if !found {
				t.Errorf("%s.%s yields no %s to ask about",
					SubjectTypeName(kind.Subject), PredicateName(kind.Predicate), name)
			}
		}
		if err := ValidateAttestationSources(c.subject, "", c.defaults...); err != nil {
			t.Errorf("the defaults of the %s are not valid: %v", name, err)
		}
	}
}

// A commit annotated is a kind of its own, named as the events are, with
// the neighborhood of a pushed commit: the repository and, when its source
// knows it, the branch.
func TestRevisionAnnotated(t *testing.T) {
	annotated := &EventType{Subject: SubjectType_SUBJECT_TYPE_REVISION, Predicate: Predicate_PREDICATE_ANNOTATED}
	kind, ok := LookupEventKind(annotated)
	if !ok {
		t.Fatal("revision.annotated is not in the catalog")
	}
	if got := SubjectTypeName(kind.Subject) + "." + PredicateName(kind.Predicate); got != "revision.annotated" {
		t.Errorf("named %q", got)
	}
	pushed, _ := LookupEventKind(&EventType{Subject: SubjectType_SUBJECT_TYPE_REVISION, Predicate: Predicate_PREDICATE_CREATED})
	if len(kind.Attestable()) != len(pushed.Attestable()) {
		t.Errorf("an annotated commit yields %v, a pushed one %v", kind.Attestable(), pushed.Attestable())
	}
	// A note is not on a branch: the event is whole without one.
	event := &Event{
		Id: "e1", Source: "github", Type: annotated,
		Subject: &Subject{Id: "2222222222222222222222222222222222222222", Source: "repository://github.com/acme/widget"},
		Related: []*RelatedSubject{{
			Role: SubjectRole_SUBJECT_ROLE_IN_REPOSITORY, Type: SubjectType_SUBJECT_TYPE_REPOSITORY,
			Descriptor_: &ResourceDescriptor{Id: "6e4699c0-af2a-4922-bcac-bef3b7aeae5d", Uri: "repository://github.com/acme/widget"},
		}},
	}
	if err := ValidateEvent(event); err != nil {
		t.Errorf("an annotated commit with no branch: %v", err)
	}
}

func TestCollects(t *testing.T) {
	revision := SubjectType_SUBJECT_TYPE_REVISION
	change := SubjectType_SUBJECT_TYPE_CHANGE
	principal := SubjectRole_SUBJECT_ROLE_UNSPECIFIED

	for _, tc := range []struct {
		name      string
		subject   SubjectType
		predicate Predicate
		want      []SubjectKind
	}{
		{
			"a pushed commit", revision, Predicate_PREDICATE_CREATED,
			[]SubjectKind{{Type: revision, Role: principal}},
		},
		{
			"a commit annotated", revision, Predicate_PREDICATE_ANNOTATED,
			[]SubjectKind{{Type: revision, Role: principal}},
		},
		{
			// The head and, once there is one, the merge commit. Never
			// the base: it only says what the change was compared with.
			"a change opened", change, Predicate_PREDICATE_CREATED,
			[]SubjectKind{
				{Type: revision, Role: SubjectRole_SUBJECT_ROLE_HEAD},
				{Type: revision, Role: SubjectRole_SUBJECT_ROLE_MERGE},
			},
		},
		{
			"a change merged", change, Predicate_PREDICATE_MERGED,
			[]SubjectKind{
				{Type: revision, Role: SubjectRole_SUBJECT_ROLE_HEAD},
				{Type: revision, Role: SubjectRole_SUBJECT_ROLE_MERGE},
			},
		},
		{"a change reviewed brings no commit", change, Predicate_PREDICATE_REVIEWED, nil},
		{"a change abandoned brings no commit", change, Predicate_PREDICATE_ABANDONED, nil},
		{
			// The tag of the release, not the commit it tags: that one
			// was collected when it was pushed.
			"a release made", SubjectType_SUBJECT_TYPE_RELEASE, Predicate_PREDICATE_CREATED,
			[]SubjectKind{{Type: SubjectType_SUBJECT_TYPE_TAG, Role: SubjectRole_SUBJECT_ROLE_RELEASED_AS}},
		},
		{
			"a release changed", SubjectType_SUBJECT_TYPE_RELEASE, Predicate_PREDICATE_UPDATED,
			[]SubjectKind{{Type: SubjectType_SUBJECT_TYPE_TAG, Role: SubjectRole_SUBJECT_ROLE_RELEASED_AS}},
		},
		{"a tag alone has nothing at its source yet", SubjectType_SUBJECT_TYPE_TAG, Predicate_PREDICATE_CREATED, nil},
		{
			// The run, for what it left among its artifacts, and the
			// commit it ran on, for what it wrote about it.
			"a run finished", SubjectType_SUBJECT_TYPE_PIPELINE_RUN, Predicate_PREDICATE_FINISHED,
			[]SubjectKind{
				{Type: SubjectType_SUBJECT_TYPE_PIPELINE_RUN, Role: principal},
				{Type: SubjectType_SUBJECT_TYPE_REVISION, Role: SubjectRole_SUBJECT_ROLE_HEAD},
			},
		},
		{"a run that has only started has left nothing", SubjectType_SUBJECT_TYPE_PIPELINE_RUN, Predicate_PREDICATE_STARTED, nil},
		{
			// The artifact alone, not the tag it was released as.
			"an artifact published", SubjectType_SUBJECT_TYPE_ARTIFACT, Predicate_PREDICATE_PUBLISHED,
			[]SubjectKind{{Type: SubjectType_SUBJECT_TYPE_ARTIFACT, Role: principal}},
		},
		{
			"an artifact packaged", SubjectType_SUBJECT_TYPE_ARTIFACT, Predicate_PREDICATE_PACKAGED,
			[]SubjectKind{{Type: SubjectType_SUBJECT_TYPE_ARTIFACT, Role: principal}},
		},
		// What the store was just given is not asked for at the source.
		{"an attestation received", SubjectType_SUBJECT_TYPE_ATTESTATION, Predicate_PREDICATE_RECEIVED, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			kind, ok := LookupEventKind(&EventType{Subject: tc.subject, Predicate: tc.predicate})
			if !ok {
				t.Fatalf("not an event kind")
			}
			got := kind.Collects()
			if !slices.Equal(got, tc.want) {
				t.Errorf("collects %v, want %v", got, tc.want)
			}
			// What is collected is always something a rule could attest
			// over: what the event is about.
			for _, s := range got {
				if !kind.Attests(s) {
					t.Errorf("collects %v, which the kind is not about", s)
				}
			}
		})
	}
}

func TestDefaultAttestationSources(t *testing.T) {
	if got := DefaultAttestationSources(SubjectType_SUBJECT_TYPE_REVISION); !slices.Equal(got, []string{SourceNote}) {
		t.Errorf("a revision defaults to %v", got)
	}
	if got := DefaultAttestationSources(SubjectType_SUBJECT_TYPE_TAG); !slices.Equal(got, []string{SourceRelease}) {
		t.Errorf("a tag defaults to %v", got)
	}
	if got := DefaultAttestationSources(SubjectType_SUBJECT_TYPE_ARTIFACT); !slices.Equal(got, []string{SourceGitHub}) {
		t.Errorf("an artifact defaults to %v", got)
	}
	if got := DefaultAttestationSources(SubjectType_SUBJECT_TYPE_PIPELINE_RUN); !slices.Equal(got, []string{SourceActions}) {
		t.Errorf("a run defaults to %v", got)
	}
	if got := DefaultAttestationSources(SubjectType_SUBJECT_TYPE_CHANGE); got != nil {
		t.Errorf("a change has no sources, got %v", got)
	}
}

func TestValidateAttestationSources(t *testing.T) {
	revision := SubjectType_SUBJECT_TYPE_REVISION
	tag := SubjectType_SUBJECT_TYPE_TAG
	for _, tc := range []struct {
		name    string
		subject SubjectType
		system  string
		sources []string
		invalid string // the source refused; "-" for the type itself
	}{
		{"the default", revision, SystemGitHub, []string{SourceNote}, ""},
		{"nothing asked", revision, SystemGitHub, nil, ""},
		{"notes are in any git host", revision, otherSystem, []string{SourceNote}, ""},
		{"a release on github", tag, SystemGitHub, []string{SourceRelease}, ""},
		{"any system", tag, "", []string{SourceRelease}, ""},
		{"a release elsewhere", tag, otherSystem, []string{SourceRelease}, SourceRelease},
		{"not in the catalog", revision, SystemGitHub, []string{"https"}, "https"},
		{"of another type", revision, SystemGitHub, []string{SourceRelease}, SourceRelease},
		{"twice", revision, SystemGitHub, []string{SourceNote, SourceNote}, SourceNote},
		{"github's store, about an artifact", SubjectType_SUBJECT_TYPE_ARTIFACT, SystemGitHub, []string{SourceGitHub}, ""},
		{"github's store elsewhere", SubjectType_SUBJECT_TYPE_ARTIFACT, otherSystem, []string{SourceGitHub}, SourceGitHub},
		{"a run's artifacts", SubjectType_SUBJECT_TYPE_PIPELINE_RUN, SystemGitHub, []string{SourceActions}, ""},
		{"a run's artifacts, about a commit", revision, SystemGitHub, []string{SourceActions}, SourceActions},
		{"a type with no sources", SubjectType_SUBJECT_TYPE_CHANGE, SystemGitHub, nil, "-"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateAttestationSources(tc.subject, tc.system, tc.sources...)
			if tc.invalid == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			var invalid *InvalidAttestationSourceError
			if !errors.As(err, &invalid) {
				t.Fatalf("got %v, want a refusal", err)
			}
			want := tc.invalid
			if want == "-" {
				want = ""
			}
			if invalid.Name != want || invalid.Subject != tc.subject || invalid.Error() == "" {
				t.Errorf("refused %q of a %s: %v", invalid.Name, SubjectTypeName(invalid.Subject), err)
			}
		})
	}
}

func TestSourceNeeds(t *testing.T) {
	if got := SourceNeeds(); got != nil {
		t.Errorf("no source needs %v", got)
	}
	got := SourceNeeds(SourceNote, SourceRelease, "unknown")
	if !slices.Equal(got, []SourceAccess{SourceAccessContents}) {
		t.Errorf("notes and releases need %v", got)
	}
	// Each once, sorted, whatever the order asked in.
	got = SourceNeeds(SourceActions, SourceGitHub, SourceNote, SourceActions)
	if !slices.Equal(got, []SourceAccess{SourceAccessAttestations, SourceAccessContents, SourceAccessRuns}) {
		t.Errorf("every source needs %v", got)
	}
}

// What the catalog hands out is the caller's: changing it does not change
// the catalog.
func TestAttestationSourcesAreCopies(t *testing.T) {
	all := AttestationSources()
	all[0].Name = changed
	all[1].Systems[0] = changed
	all[0].Needs[0] = changed
	DefaultAttestationSources(SubjectType_SUBJECT_TYPE_REVISION)[0] = changed

	note, _ := LookupAttestationSource(SourceNote)
	release, _ := LookupAttestationSource(SourceRelease)
	if note.Needs[0] != SourceAccessContents || !release.Reads(SystemGitHub) || release.Reads(otherSystem) {
		t.Errorf("the catalog changed: %+v %+v", note, release)
	}
	if got := DefaultAttestationSources(SubjectType_SUBJECT_TYPE_REVISION); got[0] != SourceNote {
		t.Errorf("the defaults changed: %v", got)
	}
}

// The kept names are kept, and the list handed out is the caller's own.
func TestReservedSystems(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{
		SystemGitHub: true, SystemGitLab: true, SystemBitbucket: true,
		SystemAzureDevOps: true, SystemCodeberg: true, SystemCarabiner: true,
		"github.com": false, "gitlab.com": false, "GitHub": false, "ci": false, "": false,
	} {
		if got := ReservedSystem(name); got != want {
			t.Errorf("ReservedSystem(%q) = %v, want %v", name, got, want)
		}
	}
	list := ReservedSystems()
	if len(list) != 6 {
		t.Fatalf("ReservedSystems() = %v, want the six kept names", list)
	}
	list[0] = "taken"
	if !ReservedSystem(SystemGitHub) || ReservedSystem("taken") {
		t.Error("a caller's change to the list reached the registry's")
	}
}
