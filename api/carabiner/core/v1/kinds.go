// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"slices"
	"strconv"
	"strings"
)

// EventKind is one kind of event the platform defines: a subject and a
// predicate, with the neighborhood a producer attaches to it. The catalog of
// kinds is the contract between the system links that build events and the
// consumers that select subjects from them: a link emits an event of a kind
// with exactly the related subjects the kind lists, and a rule may only
// attest over the subjects the kind lets it.
//
// The neighborhood belongs to the subject, not to the predicate: every event
// about a change relates to the same things, whatever happened to it. The
// catalog says what connects to what, which is not a promise that an event
// carries all of it: a related subject may be absent, because it does not
// exist (a change not merged has no merge revision, a nightly artifact no
// release) or because its producer does not attach it yet.
type EventKind struct {
	Subject   SubjectType
	Predicate Predicate
	// Related are the related subjects an event of this kind carries, each a
	// role and the subject type found in it: those of the kind's subject.
	Related []RelatedKind
}

// RelatedKind is one related subject of an event kind: the role it has
// relative to the principal subject and its type. Attestable says whether
// a rule may attest over it: the related subjects an event is about and
// the ones it happened in (its repository, its branches), as opposed to
// those that only say where it came from or what it was compared with.
type RelatedKind struct {
	Role       SubjectRole
	Type       SubjectType
	Attestable bool
}

// SubjectKind is a subject an event kind can yield to an attestation: a type
// and the role it is found in, the unspecified role being the principal
// subject. It is what a rule's subject selector names.
type SubjectKind struct {
	Type SubjectType
	Role SubjectRole
}

// The related subjects the neighborhoods are made of. The context ones say
// where the subject came from or what it was compared with; the attestable
// ones are what else the event is about and where it happened: a statement
// about the repository as a whole (when it last released, how a branch is
// protected) has the repository or the branch as its subject, not a
// revision of it.
var (
	baseRevision = RelatedKind{Role: SubjectRole_SUBJECT_ROLE_BASE, Type: SubjectType_SUBJECT_TYPE_REVISION}
	producedBy   = RelatedKind{Role: SubjectRole_SUBJECT_ROLE_PRODUCED_BY, Type: SubjectType_SUBJECT_TYPE_PIPELINE_RUN}
	inRelease    = RelatedKind{Role: SubjectRole_SUBJECT_ROLE_IN_RELEASE, Type: SubjectType_SUBJECT_TYPE_RELEASE}

	inRepository      = RelatedKind{Role: SubjectRole_SUBJECT_ROLE_IN_REPOSITORY, Type: SubjectType_SUBJECT_TYPE_REPOSITORY, Attestable: true}
	onBranch          = RelatedKind{Role: SubjectRole_SUBJECT_ROLE_ON_BRANCH, Type: SubjectType_SUBJECT_TYPE_BRANCH, Attestable: true}
	sourceBranch      = RelatedKind{Role: SubjectRole_SUBJECT_ROLE_SOURCE_BRANCH, Type: SubjectType_SUBJECT_TYPE_BRANCH, Attestable: true}
	targetBranch      = RelatedKind{Role: SubjectRole_SUBJECT_ROLE_TARGET_BRANCH, Type: SubjectType_SUBJECT_TYPE_BRANCH, Attestable: true}
	headRevision      = RelatedKind{Role: SubjectRole_SUBJECT_ROLE_HEAD, Type: SubjectType_SUBJECT_TYPE_REVISION, Attestable: true}
	mergeRevision     = RelatedKind{Role: SubjectRole_SUBJECT_ROLE_MERGE, Type: SubjectType_SUBJECT_TYPE_REVISION, Attestable: true}
	taggedRevision    = RelatedKind{Role: SubjectRole_SUBJECT_ROLE_TAGGED, Type: SubjectType_SUBJECT_TYPE_REVISION, Attestable: true}
	builtFrom         = RelatedKind{Role: SubjectRole_SUBJECT_ROLE_BUILT_FROM, Type: SubjectType_SUBJECT_TYPE_REVISION, Attestable: true}
	releasedAs        = RelatedKind{Role: SubjectRole_SUBJECT_ROLE_RELEASED_AS, Type: SubjectType_SUBJECT_TYPE_TAG, Attestable: true}
	publishedArtifact = RelatedKind{Role: SubjectRole_SUBJECT_ROLE_PUBLISHED_ARTIFACT, Type: SubjectType_SUBJECT_TYPE_ARTIFACT, Attestable: true}

	// about is a subject of an attestation's statement, as the statement
	// has it. Its type claims nothing of what it is: a receiver infers
	// that.
	about = RelatedKind{Role: SubjectRole_SUBJECT_ROLE_ABOUT, Type: SubjectType_SUBJECT_TYPE_RESOURCE_DESCRIPTOR, Attestable: true}
)

// MaxAboutSubjects is how many subjects of an attestation an event carries
// as related subjects, at most. An attestation may have hundreds; past the
// limit a producer leaves the rest out, and the attestation subject's
// subject_count tells there are more.
const MaxAboutSubjects = 64

// subjectEvents is what the platform says about one subject type: the
// neighborhood every event about it has, and the things that happen to it,
// in the order of its lifecycle.
type subjectEvents struct {
	subject    SubjectType
	related    []RelatedKind
	predicates []Predicate
}

// eventSubjects is the catalog by subject, in a stable order.
var eventSubjects = []subjectEvents{
	// A commit pushed to a branch, and a commit something was written
	// about at its source afterwards (annotated, a carabiner extension):
	// a git note. An annotation is not on a branch, so the event that
	// tells of one says which branch only when its source knows.
	{
		subject:    SubjectType_SUBJECT_TYPE_REVISION,
		related:    []RelatedKind{inRepository, onBranch},
		predicates: []Predicate{Predicate_PREDICATE_CREATED, Predicate_PREDICATE_ANNOTATED},
	},
	// A tag created; the tagged revision rides along.
	{
		subject:    SubjectType_SUBJECT_TYPE_TAG,
		related:    []RelatedKind{inRepository, taggedRevision},
		predicates: []Predicate{Predicate_PREDICATE_CREATED},
	},
	// A release cut at a tag (carabiner extension): the repository it
	// publishes from, the tag it is cut at, the revision that tag points to
	// and the artifacts it publishes. Its artifacts are also their own
	// published events, each naming the release; the ones a release event
	// carries are not held to be all of them. Its artifacts arrive after it
	// is cut and its fields can be edited: it is updated when either
	// changes, and that event tells the release whole, with every artifact
	// it then has.
	{
		subject:    SubjectType_SUBJECT_TYPE_RELEASE,
		related:    []RelatedKind{inRepository, releasedAs, taggedRevision, publishedArtifact},
		predicates: []Predicate{Predicate_PREDICATE_CREATED, Predicate_PREDICATE_UPDATED},
	},
	// A pipeline run's lifecycle: the repository it ran in and the revision
	// it ran at.
	{
		subject:    SubjectType_SUBJECT_TYPE_PIPELINE_RUN,
		related:    []RelatedKind{inRepository, headRevision},
		predicates: []Predicate{Predicate_PREDICATE_QUEUED, Predicate_PREDICATE_STARTED, Predicate_PREDICATE_FINISHED},
	},
	// A task run's lifecycle: the repository it runs for and the revision
	// it runs at. A task run need not belong to a pipeline run: a job the
	// platform itself queues for a runner (a promotion's) is one, and a
	// queued task run says which runners may take it (runs_on).
	{
		subject:    SubjectType_SUBJECT_TYPE_TASK_RUN,
		related:    []RelatedKind{inRepository, headRevision},
		predicates: []Predicate{Predicate_PREDICATE_QUEUED, Predicate_PREDICATE_STARTED, Predicate_PREDICATE_FINISHED},
	},
	// A change's lifecycle: its head and base revisions, the branches it
	// comes from and goes to and, once merged, the merge revision.
	{
		subject: SubjectType_SUBJECT_TYPE_CHANGE,
		related: []RelatedKind{inRepository, headRevision, baseRevision, sourceBranch, targetBranch, mergeRevision},
		predicates: []Predicate{
			Predicate_PREDICATE_CREATED, Predicate_PREDICATE_UPDATED, Predicate_PREDICATE_REVIEWED,
			Predicate_PREDICATE_MERGED, Predicate_PREDICATE_ABANDONED,
		},
	},
	// An artifact's lifecycle: produced by a run, then available somewhere.
	// It relates to the repository whose product it is, the revision it was
	// built from, the run that produced it and, when one did, the tag that
	// released it and the release it was published under.
	{
		subject:    SubjectType_SUBJECT_TYPE_ARTIFACT,
		related:    []RelatedKind{inRepository, builtFrom, producedBy, releasedAs, inRelease},
		predicates: []Predicate{Predicate_PREDICATE_PACKAGED, Predicate_PREDICATE_PUBLISHED},
	},
	// An attestation received by the platform (carabiner extension): the
	// repository it was received for and what its statement says it is
	// about, as the statement says it. The event tells what arrived, not
	// what it means.
	{
		subject:    SubjectType_SUBJECT_TYPE_ATTESTATION,
		related:    []RelatedKind{inRepository, about},
		predicates: []Predicate{Predicate_PREDICATE_RECEIVED},
	},
}

// eventKinds is the catalog: every kind of event the platform defines, in a
// stable order (by subject, then by the lifecycle the predicates follow).
var eventKinds = func() []EventKind {
	var out []EventKind
	for _, s := range eventSubjects {
		for _, p := range s.predicates {
			out = append(out, EventKind{Subject: s.subject, Predicate: p, Related: s.related})
		}
	}
	return out
}()

// EventKinds returns the catalog of event kinds, in its stable order. The
// slice is a copy; the kinds' related lists are shared and must not be
// modified.
func EventKinds() []EventKind {
	return slices.Clone(eventKinds)
}

// LookupEventKind returns the kind of an event type, or false when the
// subject and predicate do not form a kind the platform defines.
func LookupEventKind(t *EventType) (EventKind, bool) {
	if t == nil {
		return EventKind{}, false
	}
	return lookupEventKind(t.GetSubject(), t.GetPredicate())
}

func lookupEventKind(subject SubjectType, predicate Predicate) (EventKind, bool) {
	for _, k := range eventKinds {
		if k.Subject == subject && k.Predicate == predicate {
			return k, true
		}
	}
	return EventKind{}, false
}

// Type returns the kind as an event type.
func (k EventKind) Type() *EventType {
	return &EventType{Subject: k.Subject, Predicate: k.Predicate}
}

// Subjects lists the subjects an event of this kind yields: its principal
// subject first (the kind's subject type, in the unspecified role), then
// every related subject.
func (k EventKind) Subjects() []SubjectKind {
	out := make([]SubjectKind, 0, 1+len(k.Related))
	out = append(out, SubjectKind{Type: k.Subject, Role: SubjectRole_SUBJECT_ROLE_UNSPECIFIED})
	for _, r := range k.Related {
		out = append(out, SubjectKind{Type: r.Type, Role: r.Role})
	}
	return out
}

// Attestable lists the subjects a rule on this kind may attest over: its
// principal subject first, then the related subjects the event is about
// (the revision a tag points to, a release's artifacts) and the ones it
// happened in (its repository, its branches). What only says where the
// subject came from (the run that produced an artifact, the release it is
// in, a change's base revision) is yielded and not attestable.
// It depends on the kind's subject alone, so every kind of a subject
// offers the same choice.
func (k EventKind) Attestable() []SubjectKind {
	out := []SubjectKind{{Type: k.Subject, Role: SubjectRole_SUBJECT_ROLE_UNSPECIFIED}}
	for _, r := range k.Related {
		if r.Attestable {
			out = append(out, SubjectKind{Type: r.Type, Role: r.Role})
		}
	}
	return out
}

// Attests reports whether a rule on this kind may attest over the subject.
func (k EventKind) Attests(s SubjectKind) bool {
	return slices.Contains(k.Attestable(), s)
}

// ValidateSubjectSelection checks the subjects a rule on an event type asks
// to attest over: the type must be a kind and every subject one the kind
// lets a rule attest (UnknownEventKindError, UnattestableSubjectError). No
// subjects is valid: the rule then attests over the principal.
func ValidateSubjectSelection(t *EventType, subjects ...SubjectKind) error {
	kind, ok := LookupEventKind(t)
	if !ok {
		return &UnknownEventKindError{Type: t}
	}
	for _, s := range subjects {
		if !kind.Attests(s) {
			return &UnattestableSubjectError{Kind: kind, Subject: s}
		}
	}
	return nil
}

// UnattestableSubjectError says a rule asks to attest over a subject its
// event kind does not offer: one the kind does not yield, or one it yields
// only as context.
type UnattestableSubjectError struct {
	Kind    EventKind
	Subject SubjectKind
}

func (e *UnattestableSubjectError) Error() string {
	what := "the " + SubjectTypeName(e.Subject.Type) + " in role " + SubjectRoleName(e.Subject.Role)
	if e.Subject.Role == SubjectRole_SUBJECT_ROLE_UNSPECIFIED {
		what = "a " + SubjectTypeName(e.Subject.Type) + " as its own subject"
	}
	offered := make([]string, 0, len(e.Kind.Attestable()))
	for _, s := range e.Kind.Attestable() {
		if s.Role == SubjectRole_SUBJECT_ROLE_UNSPECIFIED {
			offered = append(offered, "the "+SubjectTypeName(s.Type))
			continue
		}
		offered = append(offered, SubjectRoleName(s.Role)+" "+SubjectTypeName(s.Type))
	}
	return "a rule on " + SubjectTypeName(e.Kind.Subject) + "." + PredicateName(e.Kind.Predicate) +
		" cannot attest over " + what + "; it can attest over " + strings.Join(offered, ", ")
}

// Yields reports whether an event of this kind yields the subject: the
// principal subject when the role is unspecified and the type is the kind's,
// else a related subject of that role and type.
func (k EventKind) Yields(s SubjectKind) bool {
	return slices.Contains(k.Subjects(), s)
}

// ValidateEvent checks an event against its kind: the type must be a kind the
// platform defines and every related subject must be one the kind lists. It
// does not require every listed related subject to be present, since a
// producer may lack one (a run without a head revision). A related
// repository must carry its platform identity (descriptor id): consumers
// route and authorize by it, never by the repository's name. An artifact
// subject must carry its digest: it is the artifact's identity, what
// evidence is looked up by and what sightings are deduped on. A subject
// carried by its descriptor alone must have a digest too, which is all that
// identifies it, and no inline content; an event carries at most
// MaxAboutSubjects of them.
func ValidateEvent(e *Event) error {
	kind, ok := LookupEventKind(e.GetType())
	if !ok {
		return &UnknownEventKindError{Type: e.GetType()}
	}
	if kind.Subject == SubjectType_SUBJECT_TYPE_ARTIFACT && e.GetSubject() != nil && len(e.GetSubject().GetArtifact().GetDigest()) == 0 {
		return &MissingDigestError{Kind: kind}
	}
	descriptors := 0
	for _, rel := range e.GetRelated() {
		s := SubjectKind{Type: rel.GetType(), Role: rel.GetRole()}
		if s.Role == SubjectRole_SUBJECT_ROLE_UNSPECIFIED || !kind.Yields(s) {
			return &UnexpectedSubjectError{Kind: kind, Subject: s}
		}
		if s.Type == SubjectType_SUBJECT_TYPE_REPOSITORY && rel.GetDescriptor_().GetId() == "" {
			return &MissingIdentityError{Kind: kind, Subject: s}
		}
		if s.Type == SubjectType_SUBJECT_TYPE_RESOURCE_DESCRIPTOR {
			descriptors++
			switch {
			case len(rel.GetDescriptor_().GetDigest()) == 0:
				return &InvalidDescriptorError{Kind: kind, Subject: s, Reason: "has no digest"}
			case len(rel.GetDescriptor_().GetContent()) > 0:
				return &InvalidDescriptorError{Kind: kind, Subject: s, Reason: "carries inline content"}
			case descriptors > MaxAboutSubjects:
				return &InvalidDescriptorError{
					Kind: kind, Subject: s, Reason: "is one more than the " + strconv.Itoa(MaxAboutSubjects) + " an event carries",
				}
			}
		}
	}
	return nil
}

// InvalidDescriptorError says a related subject carried by its descriptor
// alone is not one an event may carry: it has no digest, it brings inline
// content, or there are more of them than an event takes.
type InvalidDescriptorError struct {
	Kind    EventKind
	Subject SubjectKind
	Reason  string
}

func (e *InvalidDescriptorError) Error() string {
	return "event kind " + SubjectTypeName(e.Kind.Subject) + "." + PredicateName(e.Kind.Predicate) +
		": the " + SubjectTypeName(e.Subject.Type) + " subject in role " + SubjectRoleName(e.Subject.Role) + " " + e.Reason
}

// MissingIdentityError says a related subject that must carry its platform
// identity (a repository) came without one.
type MissingIdentityError struct {
	Kind    EventKind
	Subject SubjectKind
}

func (e *MissingIdentityError) Error() string {
	return "event kind " + SubjectTypeName(e.Kind.Subject) + "." + PredicateName(e.Kind.Predicate) +
		": the " + SubjectTypeName(e.Subject.Type) + " subject in role " + SubjectRoleName(e.Subject.Role) + " has no platform identity (descriptor id)"
}

// MissingDigestError says an artifact subject came without its content
// digest.
type MissingDigestError struct {
	Kind EventKind
}

func (e *MissingDigestError) Error() string {
	return "event kind " + SubjectTypeName(e.Kind.Subject) + "." + PredicateName(e.Kind.Predicate) + ": the artifact subject has no digest"
}

// UnknownEventKindError says an event type is not a kind the platform
// defines.
type UnknownEventKindError struct {
	Type *EventType
}

func (e *UnknownEventKindError) Error() string {
	return "unknown event kind " + SubjectTypeName(e.Type.GetSubject()) + "." + PredicateName(e.Type.GetPredicate())
}

// UnexpectedSubjectError says an event carries, or a selector asks for, a
// subject its kind does not yield.
type UnexpectedSubjectError struct {
	Kind    EventKind
	Subject SubjectKind
}

func (e *UnexpectedSubjectError) Error() string {
	return "event kind " + SubjectTypeName(e.Kind.Subject) + "." + PredicateName(e.Kind.Predicate) +
		" does not yield a " + SubjectTypeName(e.Subject.Type) + " subject in role " + SubjectRoleName(e.Subject.Role)
}
