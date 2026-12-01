// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"errors"
	"slices"
	"testing"
)

func TestEventKindsAreDistinctAndWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, k := range EventKinds() {
		if k.Subject == SubjectType_SUBJECT_TYPE_UNSPECIFIED || k.Predicate == Predicate_PREDICATE_UNSPECIFIED {
			t.Errorf("kind %v has an unspecified half", k)
		}
		key := SubjectTypeName(k.Subject) + "." + PredicateName(k.Predicate)
		if seen[key] {
			t.Errorf("kind %s listed twice", key)
		}
		seen[key] = true
		roles := map[SubjectRole]bool{}
		for _, r := range k.Related {
			if r.Role == SubjectRole_SUBJECT_ROLE_UNSPECIFIED || r.Type == SubjectType_SUBJECT_TYPE_UNSPECIFIED {
				t.Errorf("kind %s has an unspecified related subject %v", key, r)
			}
			if roles[r.Role] {
				t.Errorf("kind %s lists role %s twice", key, SubjectRoleName(r.Role))
			}
			roles[r.Role] = true
		}
		// Every kind happens in a repository.
		if !k.Yields(SubjectKind{Type: SubjectType_SUBJECT_TYPE_REPOSITORY, Role: SubjectRole_SUBJECT_ROLE_IN_REPOSITORY}) {
			t.Errorf("kind %s does not relate to its repository", key)
		}
	}
}

func TestLookupEventKindAndSubjects(t *testing.T) {
	kind, ok := LookupEventKind(&EventType{Subject: SubjectType_SUBJECT_TYPE_TAG, Predicate: Predicate_PREDICATE_CREATED})
	if !ok {
		t.Fatal("tag.created is not a kind")
	}
	want := []SubjectKind{
		{Type: SubjectType_SUBJECT_TYPE_TAG},
		{Type: SubjectType_SUBJECT_TYPE_REPOSITORY, Role: SubjectRole_SUBJECT_ROLE_IN_REPOSITORY},
		{Type: SubjectType_SUBJECT_TYPE_REVISION, Role: SubjectRole_SUBJECT_ROLE_TAGGED},
	}
	got := kind.Subjects()
	if len(got) != len(want) {
		t.Fatalf("subjects = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("subject %d = %v, want %v", i, got[i], want[i])
		}
	}
	// The principal is yielded in the unspecified role only; a pipeline run
	// is not a subject of a tag event.
	if !kind.Yields(SubjectKind{Type: SubjectType_SUBJECT_TYPE_TAG}) {
		t.Error("the principal tag is not yielded")
	}
	if kind.Yields(SubjectKind{Type: SubjectType_SUBJECT_TYPE_TAG, Role: SubjectRole_SUBJECT_ROLE_HEAD}) {
		t.Error("a tag in role head is yielded")
	}
	if kind.Yields(SubjectKind{Type: SubjectType_SUBJECT_TYPE_PIPELINE_RUN}) {
		t.Error("a pipeline run is yielded by a tag event")
	}
	// The neighborhood is the subject's: every change kind yields the merge
	// revision, which an event of a change not merged simply does not carry.
	merge := SubjectKind{Type: SubjectType_SUBJECT_TYPE_REVISION, Role: SubjectRole_SUBJECT_ROLE_MERGE}
	merged, _ := LookupEventKind(&EventType{Subject: SubjectType_SUBJECT_TYPE_CHANGE, Predicate: Predicate_PREDICATE_MERGED})
	created, _ := LookupEventKind(&EventType{Subject: SubjectType_SUBJECT_TYPE_CHANGE, Predicate: Predicate_PREDICATE_CREATED})
	if !merged.Yields(merge) || !created.Yields(merge) {
		t.Error("the merge revision is not yielded by every change kind")
	}

	if _, ok := LookupEventKind(&EventType{Subject: SubjectType_SUBJECT_TYPE_REVISION, Predicate: Predicate_PREDICATE_MERGED}); ok {
		t.Error("revision.merged is a kind")
	}
	if _, ok := LookupEventKind(nil); ok {
		t.Error("a nil type is a kind")
	}
}

// widgetsRepoURI is the name of the repository the fixtures are about; its
// platform identity is widgetsRepoID.
const (
	widgetsRepoURI = "repository://github.com/acme/widgets"
	widgetsRepoID  = "1b2023ec-394f-4214-b516-df7724442e0d"
)

func TestArtifactKinds(t *testing.T) {
	published, ok := LookupEventKind(&EventType{Subject: SubjectType_SUBJECT_TYPE_ARTIFACT, Predicate: Predicate_PREDICATE_PUBLISHED})
	if !ok {
		t.Fatal("artifact.published is not a kind")
	}
	for _, s := range []SubjectKind{
		{Type: SubjectType_SUBJECT_TYPE_ARTIFACT},
		{Type: SubjectType_SUBJECT_TYPE_REPOSITORY, Role: SubjectRole_SUBJECT_ROLE_IN_REPOSITORY},
		{Type: SubjectType_SUBJECT_TYPE_REVISION, Role: SubjectRole_SUBJECT_ROLE_BUILT_FROM},
		{Type: SubjectType_SUBJECT_TYPE_TAG, Role: SubjectRole_SUBJECT_ROLE_RELEASED_AS},
	} {
		if !published.Yields(s) {
			t.Errorf("artifact.published does not yield %v", s)
		}
	}
	// Packaged and published are the same artifact: both relate to the run
	// that produced it and to the release it was published under, whichever
	// of them an event carries.
	packaged, _ := LookupEventKind(&EventType{Subject: SubjectType_SUBJECT_TYPE_ARTIFACT, Predicate: Predicate_PREDICATE_PACKAGED})
	for _, s := range []SubjectKind{
		{Type: SubjectType_SUBJECT_TYPE_PIPELINE_RUN, Role: SubjectRole_SUBJECT_ROLE_PRODUCED_BY},
		{Type: SubjectType_SUBJECT_TYPE_RELEASE, Role: SubjectRole_SUBJECT_ROLE_IN_RELEASE},
	} {
		if !packaged.Yields(s) || !published.Yields(s) {
			t.Errorf("the artifact kinds do not both yield %v", s)
		}
	}

	// The names render as CDEvents spells them.
	if got := SubjectTypeName(SubjectType_SUBJECT_TYPE_ARTIFACT) + "." + PredicateName(Predicate_PREDICATE_PUBLISHED); got != "artifact.published" {
		t.Errorf("name = %q", got)
	}
	if got := SubjectRoleName(SubjectRole_SUBJECT_ROLE_RELEASED_AS); got != "releasedAs" {
		t.Errorf("role name = %q", got)
	}

	// An artifact carries its digest, or it is refused.
	event := &Event{
		Type:    published.Type(),
		Subject: &Subject{Id: "pkg:github/acme/widgets@v1.0.0#widgets-linux-amd64", Data: &Subject_Artifact{Artifact: &Artifact{Name: "widgets-linux-amd64", Kind: "binary"}}},
		Related: []*RelatedSubject{
			{Role: SubjectRole_SUBJECT_ROLE_IN_REPOSITORY, Type: SubjectType_SUBJECT_TYPE_REPOSITORY, Descriptor_: &ResourceDescriptor{Id: widgetsRepoID, Uri: widgetsRepoURI}},
			{Role: SubjectRole_SUBJECT_ROLE_RELEASED_AS, Type: SubjectType_SUBJECT_TYPE_TAG, Descriptor_: &ResourceDescriptor{Name: releaseTag}},
		},
	}
	var missing *MissingDigestError
	if err := ValidateEvent(event); !errors.As(err, &missing) || missing.Error() != "event kind artifact.published: the artifact subject has no digest" {
		t.Errorf("artifact without digest: %v", err)
	}
	event.GetSubject().GetArtifact().Digest = map[string]string{"sha256": "0123"}
	if err := ValidateEvent(event); err != nil {
		t.Errorf("a well-formed artifact.published is refused: %v", err)
	}
	if got := event.ObjectRef().Canonical(); got != "artifact:pkg:github/acme/widgets@v1.0.0#widgets-linux-amd64" {
		t.Errorf("ref = %q", got)
	}
}

// releaseTag is the tag the artifact and release tests cut at.
const releaseTag = "v1.0.0"

func TestReleaseKind(t *testing.T) {
	created, ok := LookupEventKind(&EventType{Subject: SubjectType_SUBJECT_TYPE_RELEASE, Predicate: Predicate_PREDICATE_CREATED})
	if !ok {
		t.Fatal("release.created is not a kind")
	}
	// A release relates to its repository, the tag it is cut at, the
	// revision the tag points to and the artifacts it publishes.
	for _, s := range []SubjectKind{
		{Type: SubjectType_SUBJECT_TYPE_RELEASE},
		{Type: SubjectType_SUBJECT_TYPE_REPOSITORY, Role: SubjectRole_SUBJECT_ROLE_IN_REPOSITORY},
		{Type: SubjectType_SUBJECT_TYPE_TAG, Role: SubjectRole_SUBJECT_ROLE_RELEASED_AS},
		{Type: SubjectType_SUBJECT_TYPE_REVISION, Role: SubjectRole_SUBJECT_ROLE_TAGGED},
		{Type: SubjectType_SUBJECT_TYPE_ARTIFACT, Role: SubjectRole_SUBJECT_ROLE_PUBLISHED_ARTIFACT},
	} {
		if !created.Yields(s) {
			t.Errorf("release.created does not yield %v", s)
		}
	}
	if got := SubjectRoleName(SubjectRole_SUBJECT_ROLE_PUBLISHED_ARTIFACT); got != "publishedArtifact" {
		t.Errorf("role name = %q", got)
	}
	// A published artifact names the release it was published under.
	published, _ := LookupEventKind(&EventType{Subject: SubjectType_SUBJECT_TYPE_ARTIFACT, Predicate: Predicate_PREDICATE_PUBLISHED})
	if !published.Yields(SubjectKind{Type: SubjectType_SUBJECT_TYPE_RELEASE, Role: SubjectRole_SUBJECT_ROLE_IN_RELEASE}) {
		t.Error("artifact.published does not yield the release")
	}
	if got := SubjectTypeName(SubjectType_SUBJECT_TYPE_RELEASE) + "." + PredicateName(Predicate_PREDICATE_CREATED); got != "release.created" {
		t.Errorf("name = %q", got)
	}
	if got := SubjectRoleName(SubjectRole_SUBJECT_ROLE_IN_RELEASE); got != "inRelease" {
		t.Errorf("role name = %q", got)
	}
	// The release is addressed by its tag's name.
	event := &Event{
		Type:    created.Type(),
		Subject: &Subject{Id: releaseTag, Data: &Subject_Release{Release: &Release{Name: "Widgets 1.0", TagName: releaseTag, ExternalId: "4242"}}},
		Related: []*RelatedSubject{
			{Role: SubjectRole_SUBJECT_ROLE_IN_REPOSITORY, Type: SubjectType_SUBJECT_TYPE_REPOSITORY, Descriptor_: &ResourceDescriptor{Id: widgetsRepoID, Uri: widgetsRepoURI}},
			{Role: SubjectRole_SUBJECT_ROLE_RELEASED_AS, Type: SubjectType_SUBJECT_TYPE_TAG, Descriptor_: &ResourceDescriptor{Name: releaseTag}},
		},
	}
	if err := ValidateEvent(event); err != nil {
		t.Errorf("a well-formed release.created is refused: %v", err)
	}
	// It may carry artifacts it publishes, several in the one role.
	event.Related = append(event.Related,
		&RelatedSubject{Role: SubjectRole_SUBJECT_ROLE_PUBLISHED_ARTIFACT, Type: SubjectType_SUBJECT_TYPE_ARTIFACT, Descriptor_: &ResourceDescriptor{Name: "widgets-linux-amd64"}},
		&RelatedSubject{Role: SubjectRole_SUBJECT_ROLE_PUBLISHED_ARTIFACT, Type: SubjectType_SUBJECT_TYPE_ARTIFACT, Descriptor_: &ResourceDescriptor{Name: "widgets-darwin-arm64"}},
	)
	if err := ValidateEvent(event); err != nil {
		t.Errorf("a release.created with its artifacts is refused: %v", err)
	}
	if got := event.ObjectRef().Canonical(); got != "release:"+releaseTag {
		t.Errorf("ref = %q", got)
	}
}

// What a rule may attest over is decided by the event's subject: the thing
// itself and what else the event is about, never what only places it.
func TestAttestableSubjects(t *testing.T) {
	own := func(t SubjectType) SubjectKind { return SubjectKind{Type: t} }
	rev := func(r SubjectRole) SubjectKind { return SubjectKind{Type: SubjectType_SUBJECT_TYPE_REVISION, Role: r} }
	releasedAs := SubjectKind{Type: SubjectType_SUBJECT_TYPE_TAG, Role: SubjectRole_SUBJECT_ROLE_RELEASED_AS}
	want := map[SubjectType][]SubjectKind{
		SubjectType_SUBJECT_TYPE_REVISION: {own(SubjectType_SUBJECT_TYPE_REVISION)},
		SubjectType_SUBJECT_TYPE_TAG:      {own(SubjectType_SUBJECT_TYPE_TAG), rev(SubjectRole_SUBJECT_ROLE_TAGGED)},
		SubjectType_SUBJECT_TYPE_RELEASE: {
			own(SubjectType_SUBJECT_TYPE_RELEASE), releasedAs, rev(SubjectRole_SUBJECT_ROLE_TAGGED),
			{Type: SubjectType_SUBJECT_TYPE_ARTIFACT, Role: SubjectRole_SUBJECT_ROLE_PUBLISHED_ARTIFACT},
		},
		SubjectType_SUBJECT_TYPE_PIPELINE_RUN: {own(SubjectType_SUBJECT_TYPE_PIPELINE_RUN), rev(SubjectRole_SUBJECT_ROLE_HEAD)},
		SubjectType_SUBJECT_TYPE_CHANGE:       {own(SubjectType_SUBJECT_TYPE_CHANGE), rev(SubjectRole_SUBJECT_ROLE_HEAD), rev(SubjectRole_SUBJECT_ROLE_MERGE)},
		SubjectType_SUBJECT_TYPE_ARTIFACT:     {own(SubjectType_SUBJECT_TYPE_ARTIFACT), rev(SubjectRole_SUBJECT_ROLE_BUILT_FROM), releasedAs},
	}
	seen := map[SubjectType]bool{}
	for _, k := range EventKinds() {
		key := SubjectTypeName(k.Subject) + "." + PredicateName(k.Predicate)
		seen[k.Subject] = true
		// Every kind of a subject offers the same choice.
		if got := k.Attestable(); !slices.Equal(got, want[k.Subject]) {
			t.Errorf("%s attests %v, want %v", key, got, want[k.Subject])
		}
		for _, s := range k.Attestable() {
			// What is attestable is yielded, and is never the repository
			// or a branch.
			if !k.Yields(s) || !k.Attests(s) {
				t.Errorf("%s attests %v without yielding it", key, s)
			}
			if s.Type == SubjectType_SUBJECT_TYPE_REPOSITORY || s.Type == SubjectType_SUBJECT_TYPE_BRANCH {
				t.Errorf("%s attests over %v, which only places the event", key, s)
			}
		}
	}
	if len(seen) != len(want) {
		t.Errorf("the catalog has %d subjects, the test knows %d", len(seen), len(want))
	}

	push := &EventType{Subject: SubjectType_SUBJECT_TYPE_REVISION, Predicate: Predicate_PREDICATE_CREATED}
	if err := ValidateSubjectSelection(push); err != nil {
		t.Errorf("no subjects: %v", err)
	}
	if err := ValidateSubjectSelection(push, own(SubjectType_SUBJECT_TYPE_REVISION)); err != nil {
		t.Errorf("the commit of a push: %v", err)
	}
	var refused *UnattestableSubjectError
	// A push yields its repository, as context only.
	err := ValidateSubjectSelection(push, SubjectKind{Type: SubjectType_SUBJECT_TYPE_REPOSITORY, Role: SubjectRole_SUBJECT_ROLE_IN_REPOSITORY})
	if !errors.As(err, &refused) || refused.Error() != "a rule on revision.created cannot attest over the repository in role inRepository; it can attest over the revision" {
		t.Errorf("the repository of a push: %v", err)
	}
	// A tag is no subject of a push at all.
	err = ValidateSubjectSelection(push, own(SubjectType_SUBJECT_TYPE_TAG))
	if !errors.As(err, &refused) || refused.Error() != "a rule on revision.created cannot attest over a tag as its own subject; it can attest over the revision" {
		t.Errorf("a tag on a push: %v", err)
	}
	release := &EventType{Subject: SubjectType_SUBJECT_TYPE_RELEASE, Predicate: Predicate_PREDICATE_CREATED}
	if err := ValidateSubjectSelection(release, want[SubjectType_SUBJECT_TYPE_RELEASE]...); err != nil {
		t.Errorf("everything a release offers: %v", err)
	}
	err = ValidateSubjectSelection(release, rev(SubjectRole_SUBJECT_ROLE_HEAD))
	if !errors.As(err, &refused) || refused.Error() != "a rule on release.created cannot attest over the revision in role head; it can attest over the release, releasedAs tag, tagged revision, publishedArtifact artifact" {
		t.Errorf("a head revision on a release: %v", err)
	}
	var unknown *UnknownEventKindError
	if err := ValidateSubjectSelection(&EventType{Subject: SubjectType_SUBJECT_TYPE_BRANCH, Predicate: Predicate_PREDICATE_CREATED}); !errors.As(err, &unknown) {
		t.Errorf("unknown kind: %v", err)
	}
}

func TestValidateEvent(t *testing.T) {
	push := &Event{
		Type: &EventType{Subject: SubjectType_SUBJECT_TYPE_REVISION, Predicate: Predicate_PREDICATE_CREATED},
		Related: []*RelatedSubject{
			{Role: SubjectRole_SUBJECT_ROLE_IN_REPOSITORY, Type: SubjectType_SUBJECT_TYPE_REPOSITORY, Descriptor_: &ResourceDescriptor{Id: widgetsRepoID, Uri: widgetsRepoURI}},
			{Role: SubjectRole_SUBJECT_ROLE_ON_BRANCH, Type: SubjectType_SUBJECT_TYPE_BRANCH},
		},
	}
	if err := ValidateEvent(push); err != nil {
		t.Fatalf("a well-formed push is refused: %v", err)
	}
	// The repository must carry its platform identity; its name is not one.
	var missing *MissingIdentityError
	err := ValidateEvent(&Event{
		Type:    push.GetType(),
		Related: []*RelatedSubject{{Role: SubjectRole_SUBJECT_ROLE_IN_REPOSITORY, Type: SubjectType_SUBJECT_TYPE_REPOSITORY, Descriptor_: &ResourceDescriptor{Uri: widgetsRepoURI}}},
	})
	if !errors.As(err, &missing) || missing.Error() != "event kind revision.created: the repository subject in role inRepository has no platform identity (descriptor id)" {
		t.Errorf("repository without identity: %v", err)
	}
	// A related subject may be missing.
	if err := ValidateEvent(&Event{Type: push.GetType()}); err != nil {
		t.Fatalf("a push without related subjects is refused: %v", err)
	}

	var unknown *UnknownEventKindError
	err = ValidateEvent(&Event{Type: &EventType{Subject: SubjectType_SUBJECT_TYPE_BRANCH, Predicate: Predicate_PREDICATE_CREATED}})
	if !errors.As(err, &unknown) || unknown.Error() != "unknown event kind branch.created" {
		t.Errorf("unknown kind: %v", err)
	}

	var unexpected *UnexpectedSubjectError
	err = ValidateEvent(&Event{
		Type:    push.GetType(),
		Related: []*RelatedSubject{{Role: SubjectRole_SUBJECT_ROLE_HEAD, Type: SubjectType_SUBJECT_TYPE_REVISION}},
	})
	if !errors.As(err, &unexpected) || unexpected.Error() != "event kind revision.created does not yield a revision subject in role head" {
		t.Errorf("unexpected subject: %v", err)
	}
	// A related subject in the unspecified role is never valid.
	err = ValidateEvent(&Event{
		Type:    push.GetType(),
		Related: []*RelatedSubject{{Type: SubjectType_SUBJECT_TYPE_REPOSITORY}},
	})
	if !errors.As(err, &unexpected) {
		t.Errorf("unspecified role: %v", err)
	}
}
