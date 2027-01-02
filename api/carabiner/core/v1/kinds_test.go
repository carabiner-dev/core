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
	widgetsRepoID  = "0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"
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
	event.GetSubject().GetArtifact().Digest = map[string]string{digestSHA256: "0123"}
	if err := ValidateEvent(event); err != nil {
		t.Errorf("a well-formed artifact.published is refused: %v", err)
	}
	if got := event.ObjectRef().Canonical(); got != "artifact:pkg:github/acme/widgets@v1.0.0#widgets-linux-amd64" {
		t.Errorf("ref = %q", got)
	}
}

// releaseTag is the tag the artifact and release tests cut at.
const releaseTag = "v1.0.0"

// digestSHA256 is the name of the content digest the tests use.
const digestSHA256 = "sha256"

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
	// A release whose artifacts or fields changed is told again, with the
	// same neighborhood.
	updated, ok := LookupEventKind(&EventType{Subject: SubjectType_SUBJECT_TYPE_RELEASE, Predicate: Predicate_PREDICATE_UPDATED})
	if !ok {
		t.Fatal("release.updated is not a kind")
	}
	if !slices.Equal(updated.Subjects(), created.Subjects()) || !slices.Equal(updated.Attestable(), created.Attestable()) {
		t.Errorf("release.updated yields %v, release.created %v", updated.Subjects(), created.Subjects())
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

// An attestation received says what arrived and what its statement is about,
// as the statement says it: the subjects ride along by their descriptors,
// with no kind claimed for them.
func TestAttestationKind(t *testing.T) {
	received := &EventType{Subject: SubjectType_SUBJECT_TYPE_ATTESTATION, Predicate: Predicate_PREDICATE_RECEIVED}
	kind, ok := LookupEventKind(received)
	if !ok {
		t.Fatal("attestation.received is not a kind")
	}
	about := SubjectKind{Type: SubjectType_SUBJECT_TYPE_RESOURCE_DESCRIPTOR, Role: SubjectRole_SUBJECT_ROLE_ABOUT}
	for _, s := range []SubjectKind{
		{Type: SubjectType_SUBJECT_TYPE_ATTESTATION},
		{Type: SubjectType_SUBJECT_TYPE_REPOSITORY, Role: SubjectRole_SUBJECT_ROLE_IN_REPOSITORY},
		about,
	} {
		if !kind.Yields(s) {
			t.Errorf("attestation.received does not yield %v", s)
		}
	}
	if !kind.Attests(about) {
		t.Error("a rule cannot attest over what an attestation is about")
	}
	// The event does not say what a subject is: no kind of thing is yielded
	// in the role.
	for _, typ := range []SubjectType{SubjectType_SUBJECT_TYPE_REVISION, SubjectType_SUBJECT_TYPE_ARTIFACT} {
		if kind.Yields(SubjectKind{Type: typ, Role: SubjectRole_SUBJECT_ROLE_ABOUT}) {
			t.Errorf("attestation.received yields a %s as what it is about", SubjectTypeName(typ))
		}
	}
	if got := SubjectTypeName(received.GetSubject()) + "." + PredicateName(received.GetPredicate()); got != "attestation.received" {
		t.Errorf("kind name = %q", got)
	}
	if got := SubjectRoleName(SubjectRole_SUBJECT_ROLE_ABOUT) + " " + SubjectTypeName(SubjectType_SUBJECT_TYPE_RESOURCE_DESCRIPTOR); got != "about resourceDescriptor" {
		t.Errorf("related subject name = %q", got)
	}

	const attestationID = "9c1e6a52-0d3f-4a7b-8e21-5b6c7d8e9f01"
	commit := &RelatedSubject{
		Role: SubjectRole_SUBJECT_ROLE_ABOUT, Type: SubjectType_SUBJECT_TYPE_RESOURCE_DESCRIPTOR,
		// Some tools name a commit's digest gitCommit, some sha1, some both
		Descriptor_: &ResourceDescriptor{Digest: map[string]string{DigestGitCommit: "2222", "sha1": "2222"}},
	}
	file := &RelatedSubject{
		Role: SubjectRole_SUBJECT_ROLE_ABOUT, Type: SubjectType_SUBJECT_TYPE_RESOURCE_DESCRIPTOR,
		Descriptor_: &ResourceDescriptor{Name: "widgets.tar.gz", Digest: map[string]string{digestSHA256: "abcd"}},
	}
	repository := &RelatedSubject{
		Role: SubjectRole_SUBJECT_ROLE_IN_REPOSITORY, Type: SubjectType_SUBJECT_TYPE_REPOSITORY,
		Descriptor_: &ResourceDescriptor{Id: widgetsRepoID, Uri: widgetsRepoURI},
	}
	event := func(related ...*RelatedSubject) *Event {
		return &Event{
			Type: received,
			Subject: &Subject{Id: attestationID, Data: &Subject_Attestation{Attestation: &Attestation{
				PredicateType: "https://slsa.dev/provenance/v1",
				Signers:       []string{"ci@example.com"},
				Organization:  "acme",
				Namespace:     "repository:acme/github/acme-gh/widgets",
				Digest:        map[string]string{digestSHA256: "ffff"},
				SubjectCount:  2,
			}}},
			Related: related,
		}
	}
	if err := ValidateEvent(event(repository, commit, file)); err != nil {
		t.Errorf("a well-formed attestation.received is refused: %v", err)
	}
	// One about nothing the event carries is still an event
	if err := ValidateEvent(event(repository)); err != nil {
		t.Errorf("an attestation.received with no subjects is refused: %v", err)
	}

	// The attestation is an object; what it is about is not known to be
	// one, so nothing is indexed by it.
	if got := CanonicalRefs(event(repository, commit, file).ObjectRefs()); !slices.Equal(got, []string{
		"attestation:" + attestationID, "repository:" + widgetsRepoURI,
	}) {
		t.Errorf("refs = %v", got)
	}
	if commit.ObjectRef() != nil || file.ObjectRef() != nil {
		t.Error("a subject carried by its descriptor has an object reference")
	}

	var invalid *InvalidDescriptorError
	// A digest is all that identifies a subject
	err := ValidateEvent(event(repository, &RelatedSubject{
		Role: SubjectRole_SUBJECT_ROLE_ABOUT, Type: SubjectType_SUBJECT_TYPE_RESOURCE_DESCRIPTOR,
		Descriptor_: &ResourceDescriptor{Name: "widgets.tar.gz"},
	}))
	if !errors.As(err, &invalid) || invalid.Error() != "event kind attestation.received: the resourceDescriptor subject in role about has no digest" {
		t.Errorf("a subject with no digest: %v", err)
	}
	// Related subjects are coordinates, never content
	err = ValidateEvent(event(repository, &RelatedSubject{
		Role: SubjectRole_SUBJECT_ROLE_ABOUT, Type: SubjectType_SUBJECT_TYPE_RESOURCE_DESCRIPTOR,
		Descriptor_: &ResourceDescriptor{Digest: map[string]string{digestSHA256: "abcd"}, Content: []byte("data")},
	}))
	if !errors.As(err, &invalid) || invalid.Reason != "carries inline content" {
		t.Errorf("a subject with content: %v", err)
	}
	// An event carries so many, the attestation has the rest
	many := make([]*RelatedSubject, 0, MaxAboutSubjects+2)
	many = append(many, repository)
	for range MaxAboutSubjects {
		many = append(many, file)
	}
	if err := ValidateEvent(event(many...)); err != nil {
		t.Errorf("an event with as many subjects as it may carry is refused: %v", err)
	}
	err = ValidateEvent(event(append(many, file)...))
	if !errors.As(err, &invalid) || invalid.Error() != "event kind attestation.received: the resourceDescriptor subject in role about is one more than the 64 an event carries" {
		t.Errorf("one subject too many: %v", err)
	}
	// What a subject is, the event does not say
	var unexpected *UnexpectedSubjectError
	err = ValidateEvent(event(repository, &RelatedSubject{
		Role: SubjectRole_SUBJECT_ROLE_ABOUT, Type: SubjectType_SUBJECT_TYPE_REVISION,
		Descriptor_: &ResourceDescriptor{Digest: map[string]string{DigestGitCommit: "2222"}},
	}))
	if !errors.As(err, &unexpected) {
		t.Errorf("a subject typed as a revision: %v", err)
	}
}

// What a rule may attest over is decided by the event's subject: the thing
// itself, what else the event is about and where it happened (its
// repository, its branches), never what only says where it came from.
func TestAttestableSubjects(t *testing.T) {
	own := func(t SubjectType) SubjectKind { return SubjectKind{Type: t} }
	rev := func(r SubjectRole) SubjectKind { return SubjectKind{Type: SubjectType_SUBJECT_TYPE_REVISION, Role: r} }
	branch := func(r SubjectRole) SubjectKind { return SubjectKind{Type: SubjectType_SUBJECT_TYPE_BRANCH, Role: r} }
	repository := SubjectKind{Type: SubjectType_SUBJECT_TYPE_REPOSITORY, Role: SubjectRole_SUBJECT_ROLE_IN_REPOSITORY}
	releasedAs := SubjectKind{Type: SubjectType_SUBJECT_TYPE_TAG, Role: SubjectRole_SUBJECT_ROLE_RELEASED_AS}
	want := map[SubjectType][]SubjectKind{
		SubjectType_SUBJECT_TYPE_REVISION: {own(SubjectType_SUBJECT_TYPE_REVISION), repository, branch(SubjectRole_SUBJECT_ROLE_ON_BRANCH)},
		SubjectType_SUBJECT_TYPE_TAG:      {own(SubjectType_SUBJECT_TYPE_TAG), repository, rev(SubjectRole_SUBJECT_ROLE_TAGGED)},
		SubjectType_SUBJECT_TYPE_RELEASE: {
			own(SubjectType_SUBJECT_TYPE_RELEASE), repository, releasedAs, rev(SubjectRole_SUBJECT_ROLE_TAGGED),
			{Type: SubjectType_SUBJECT_TYPE_ARTIFACT, Role: SubjectRole_SUBJECT_ROLE_PUBLISHED_ARTIFACT},
		},
		SubjectType_SUBJECT_TYPE_PIPELINE_RUN: {own(SubjectType_SUBJECT_TYPE_PIPELINE_RUN), repository, rev(SubjectRole_SUBJECT_ROLE_HEAD)},
		SubjectType_SUBJECT_TYPE_TASK_RUN:     {own(SubjectType_SUBJECT_TYPE_TASK_RUN), repository, rev(SubjectRole_SUBJECT_ROLE_HEAD)},
		SubjectType_SUBJECT_TYPE_CHANGE: {
			own(SubjectType_SUBJECT_TYPE_CHANGE), repository, rev(SubjectRole_SUBJECT_ROLE_HEAD),
			branch(SubjectRole_SUBJECT_ROLE_SOURCE_BRANCH), branch(SubjectRole_SUBJECT_ROLE_TARGET_BRANCH),
			rev(SubjectRole_SUBJECT_ROLE_MERGE),
		},
		SubjectType_SUBJECT_TYPE_ARTIFACT: {own(SubjectType_SUBJECT_TYPE_ARTIFACT), repository, rev(SubjectRole_SUBJECT_ROLE_BUILT_FROM), releasedAs},
		SubjectType_SUBJECT_TYPE_ATTESTATION: {
			own(SubjectType_SUBJECT_TYPE_ATTESTATION), repository,
			{Type: SubjectType_SUBJECT_TYPE_RESOURCE_DESCRIPTOR, Role: SubjectRole_SUBJECT_ROLE_ABOUT},
		},
	}
	// What only says where a subject came from or what it was compared
	// with is context for every kind.
	context := []SubjectKind{
		rev(SubjectRole_SUBJECT_ROLE_BASE),
		{Type: SubjectType_SUBJECT_TYPE_PIPELINE_RUN, Role: SubjectRole_SUBJECT_ROLE_PRODUCED_BY},
		{Type: SubjectType_SUBJECT_TYPE_RELEASE, Role: SubjectRole_SUBJECT_ROLE_IN_RELEASE},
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
			// What is attestable is yielded, and is never context.
			if !k.Yields(s) || !k.Attests(s) {
				t.Errorf("%s attests %v without yielding it", key, s)
			}
			if slices.Contains(context, s) {
				t.Errorf("%s attests over %v, which is context", key, s)
			}
		}
		// Every event happens in a repository, which a rule may attest over.
		if !k.Attests(repository) {
			t.Errorf("%s does not attest over its repository", key)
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
	// A push happens in a repository and on a branch: both may be attested
	// over, as a whole.
	if err := ValidateSubjectSelection(push, repository, branch(SubjectRole_SUBJECT_ROLE_ON_BRANCH)); err != nil {
		t.Errorf("the repository and the branch of a push: %v", err)
	}
	var refused *UnattestableSubjectError
	// An artifact yields the run that produced it, as context only.
	published := &EventType{Subject: SubjectType_SUBJECT_TYPE_ARTIFACT, Predicate: Predicate_PREDICATE_PUBLISHED}
	err := ValidateSubjectSelection(published, SubjectKind{Type: SubjectType_SUBJECT_TYPE_PIPELINE_RUN, Role: SubjectRole_SUBJECT_ROLE_PRODUCED_BY})
	if !errors.As(err, &refused) || refused.Error() != "a rule on artifact.published cannot attest over the pipelineRun in role producedBy; it can attest over the artifact, inRepository repository, builtFrom revision, releasedAs tag" {
		t.Errorf("the run that produced an artifact: %v", err)
	}
	// A tag is no subject of a push at all.
	err = ValidateSubjectSelection(push, own(SubjectType_SUBJECT_TYPE_TAG))
	if !errors.As(err, &refused) || refused.Error() != "a rule on revision.created cannot attest over a tag as its own subject; it can attest over the revision, inRepository repository, onBranch branch" {
		t.Errorf("a tag on a push: %v", err)
	}
	release := &EventType{Subject: SubjectType_SUBJECT_TYPE_RELEASE, Predicate: Predicate_PREDICATE_CREATED}
	if err := ValidateSubjectSelection(release, want[SubjectType_SUBJECT_TYPE_RELEASE]...); err != nil {
		t.Errorf("everything a release offers: %v", err)
	}
	err = ValidateSubjectSelection(release, rev(SubjectRole_SUBJECT_ROLE_HEAD))
	if !errors.As(err, &refused) || refused.Error() != "a rule on release.created cannot attest over the revision in role head; it can attest over the release, inRepository repository, releasedAs tag, tagged revision, publishedArtifact artifact" {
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

// A task run is queued, started and finished, and a queued one says which
// runners may take it in terms a runner selector reads.
func TestTaskRunKinds(t *testing.T) {
	for _, p := range []Predicate{Predicate_PREDICATE_QUEUED, Predicate_PREDICATE_STARTED, Predicate_PREDICATE_FINISHED} {
		if _, ok := LookupEventKind(&EventType{Subject: SubjectType_SUBJECT_TYPE_TASK_RUN, Predicate: p}); !ok {
			t.Errorf("taskRun.%s is not a kind", PredicateName(p))
		}
	}
	queued := &Event{
		Type: &EventType{Subject: SubjectType_SUBJECT_TYPE_TASK_RUN, Predicate: Predicate_PREDICATE_QUEUED},
		Subject: &Subject{Data: &Subject_TaskRun{TaskRun: &TaskRun{
			Status: RunStatus_RUN_STATUS_QUEUED,
			RunsOn: []string{"repository:github/acme/widgets"},
		}}},
		Related: []*RelatedSubject{
			{Role: SubjectRole_SUBJECT_ROLE_IN_REPOSITORY, Type: SubjectType_SUBJECT_TYPE_REPOSITORY, Descriptor_: &ResourceDescriptor{Id: widgetsRepoID, Uri: widgetsRepoURI}},
			{Role: SubjectRole_SUBJECT_ROLE_HEAD, Type: SubjectType_SUBJECT_TYPE_REVISION},
		},
	}
	if err := ValidateEvent(queued); err != nil {
		t.Fatalf("a queued task run is refused: %v", err)
	}
	// One that runs for no repository the platform knows is still told.
	if err := ValidateEvent(&Event{Type: queued.GetType(), Subject: queued.GetSubject()}); err != nil {
		t.Errorf("a queued task run with no related subjects: %v", err)
	}
	selector, err := ParseRunnerSelector(queued.GetSubject().GetTaskRun().GetRunsOn())
	if err != nil {
		t.Fatalf("reading runs_on: %v", err)
	}
	if !selector.ByPlace() || !slices.Equal(selector.Repositories, []string{"github/acme/widgets"}) {
		t.Errorf("runs_on reads as %+v", selector)
	}
}
