// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"slices"
	"strings"
)

// AttestationSource is one place the platform looks for attestations other
// systems made about a subject and left at its source: a commit's notes, a
// release's assets. What is found there is copied into the store, so that
// whoever evaluates a subject has one place to look.
//
// The catalog of sources is a contract, as the catalog of event kinds is:
// whoever fetches runs the sources it lists, whoever keeps an account's
// choice of sources checks it against the catalog, and a system link reads
// in it what a source needs of the link's system. An account chooses among
// the sources of the catalog; it does not define one.
//
// A source is named as the attestation repository that reads it is in the
// collector library (github.com/policylabs/collector). The word repository
// is not used here: in this package it is a repository of code.
type AttestationSource struct {
	// Name identifies the source: what a setting lists.
	Name string
	// Subject is the type of subject the source is asked about. Everything
	// a fetch needs is taken from the event: the subject and the
	// repository it is in.
	Subject SubjectType
	// Systems are the source systems the source reads, by the registry's
	// name ("github"). Empty is any system: the source reads something
	// every system of its kind has, as git notes are in any git host.
	Systems []string
	// Needs is what reading the source takes of the system it is in, said
	// without the system's words. A link turns it into its system's
	// permissions and asks for those and no more.
	Needs []SourceAccess
}

// SourceAccess is something of a source system that a fetch reads. It is
// always read access, and it is not a system's permission: the link of each
// system knows which of its permissions gives it.
type SourceAccess string

const (
	// SourceAccessContents is the code and what is kept with it: git
	// objects and references, releases and their assets.
	SourceAccessContents SourceAccess = "contents"
	// SourceAccessRuns is the runs of the system's pipelines and what
	// they leave behind: a workflow run's artifacts.
	SourceAccessRuns SourceAccess = "runs"
	// SourceAccessAttestations is the attestations the system keeps
	// itself, in a store of its own, about what was built in it.
	SourceAccessAttestations SourceAccess = "attestations"
)

// The sources of the catalog, by name.
const (
	// SourceNote reads the attestations in the git notes of a commit.
	SourceNote = "note"
	// SourceRelease reads the attestations among a release's assets and
	// the attestation the system makes of an immutable release.
	SourceRelease = "release"
	// SourceGitHub reads the attestations GitHub keeps in its own store
	// about an artifact, by the artifact's digest.
	SourceGitHub = "github"
	// SourceActions reads the attestations among the artifacts a
	// workflow run of GitHub Actions uploaded.
	SourceActions = "actions"
)

// The source systems whose names the registry keeps. A kept name is the
// same system in every organization and belongs to it alone: the registry
// gives it to a system of that type only, the type being the same word,
// and to no other. A self-hosted instance of the same software (a GitHub
// Enterprise Server, a GitLab of one's own) is another system under a
// name of the organization's choosing.
const (
	// SystemGitHub is public GitHub (github.com).
	SystemGitHub = "github"
	// SystemGitLab is public GitLab (gitlab.com).
	SystemGitLab = "gitlab"
	// SystemBitbucket is Bitbucket Cloud (bitbucket.org).
	SystemBitbucket = "bitbucket"
	// SystemAzureDevOps is Azure DevOps Services (dev.azure.com).
	SystemAzureDevOps = "azuredevops"
	// SystemCodeberg is Codeberg (codeberg.org).
	SystemCodeberg = "codeberg"
	// SystemCarabiner is the platform itself, should it ever be where a
	// repository lives. No such system exists; the name is kept from
	// meaning anything else.
	SystemCarabiner = "carabiner"
)

// reservedSystems are the names ReservedSystem answers for.
var reservedSystems = []string{
	SystemGitHub, SystemGitLab, SystemBitbucket, SystemAzureDevOps, SystemCodeberg, SystemCarabiner,
}

// ReservedSystems lists the names the registry keeps for the systems
// above.
func ReservedSystems() []string {
	return slices.Clone(reservedSystems)
}

// ReservedSystem tells whether name is kept, as a system's name or as its
// type.
func ReservedSystem(name string) bool {
	return slices.Contains(reservedSystems, name)
}

var attestationSources = []AttestationSource{
	{
		Name:    SourceNote,
		Subject: SubjectType_SUBJECT_TYPE_REVISION,
		Needs:   []SourceAccess{SourceAccessContents},
	},
	{
		Name:    SourceRelease,
		Subject: SubjectType_SUBJECT_TYPE_TAG,
		Systems: []string{SystemGitHub},
		Needs:   []SourceAccess{SourceAccessContents},
	},
	{
		Name:    SourceGitHub,
		Subject: SubjectType_SUBJECT_TYPE_ARTIFACT,
		Systems: []string{SystemGitHub},
		Needs:   []SourceAccess{SourceAccessAttestations},
	},
	{
		Name:    SourceActions,
		Subject: SubjectType_SUBJECT_TYPE_PIPELINE_RUN,
		Systems: []string{SystemGitHub},
		Needs:   []SourceAccess{SourceAccessRuns},
	},
}

// collection says, for a type of subject, when its sources are asked and
// which of them when an account has not chosen: the platform's part of the
// answer (when), and its default for the account's part (where).
type collection struct {
	subject SubjectType
	// on are the events a subject of the type is learned in, or learned
	// to have something new at its source.
	on []*EventType
	// defaults are the sources asked, in order, when nothing is set.
	defaults []string
}

func on(subject SubjectType, predicates ...Predicate) []*EventType {
	out := make([]*EventType, 0, len(predicates))
	for _, p := range predicates {
		out = append(out, &EventType{Subject: subject, Predicate: p})
	}
	return out
}

var collections = []collection{
	{
		// A commit is learned when it is pushed and when a change brings
		// it: opened, given new commits, merged (which makes a commit of
		// its own). A review or an abandonment brings no commit. It has
		// something new at its source when it is annotated: what a
		// workflow attests of a commit lands after the push that told of
		// it, and a commit a push did not name is told of only then. A
		// system that does not tell of annotations (GitHub sends nothing
		// for a push of notes) leaves one sign that a workflow has
		// written about a commit: a run on it finished.
		subject: SubjectType_SUBJECT_TYPE_REVISION,
		on: slices.Concat(
			on(SubjectType_SUBJECT_TYPE_REVISION, Predicate_PREDICATE_CREATED, Predicate_PREDICATE_ANNOTATED),
			on(SubjectType_SUBJECT_TYPE_CHANGE,
				Predicate_PREDICATE_CREATED, Predicate_PREDICATE_UPDATED, Predicate_PREDICATE_MERGED),
			on(SubjectType_SUBJECT_TYPE_PIPELINE_RUN, Predicate_PREDICATE_FINISHED),
		),
		defaults: []string{SourceNote},
	},
	{
		// A tag has something at its source once it is released, and
		// again whenever the release changes: assets are added to a
		// release after it is made.
		subject: SubjectType_SUBJECT_TYPE_TAG,
		on: on(SubjectType_SUBJECT_TYPE_RELEASE,
			Predicate_PREDICATE_CREATED, Predicate_PREDICATE_UPDATED),
		defaults: []string{SourceRelease},
	},
	{
		// An artifact is learned when a run makes it and when it is put
		// somewhere: what built it attests it at about that time.
		subject: SubjectType_SUBJECT_TYPE_ARTIFACT,
		on: on(SubjectType_SUBJECT_TYPE_ARTIFACT,
			Predicate_PREDICATE_PACKAGED, Predicate_PREDICATE_PUBLISHED),
		defaults: []string{SourceGitHub},
	},
	{
		// A run has left what it will leave once it is finished.
		subject: SubjectType_SUBJECT_TYPE_PIPELINE_RUN,
		on: on(SubjectType_SUBJECT_TYPE_PIPELINE_RUN,
			Predicate_PREDICATE_FINISHED),
		defaults: []string{SourceActions},
	},
}

// AttestationSources returns the catalog of sources, in a stable order.
func AttestationSources() []AttestationSource {
	out := make([]AttestationSource, len(attestationSources))
	for i, s := range attestationSources {
		out[i] = s.clone()
	}
	return out
}

// LookupAttestationSource returns the source of a name.
func LookupAttestationSource(name string) (AttestationSource, bool) {
	for _, s := range attestationSources {
		if s.Name == name {
			return s.clone(), true
		}
	}
	return AttestationSource{}, false
}

func (s AttestationSource) clone() AttestationSource {
	s.Systems = slices.Clone(s.Systems)
	s.Needs = slices.Clone(s.Needs)
	return s
}

// Reads reports whether the source reads a source system, by the
// registry's name.
func (s AttestationSource) Reads(system string) bool {
	return len(s.Systems) == 0 || slices.Contains(s.Systems, system)
}

// CollectedSubjectTypes returns the types of subject that have sources:
// the ones an account's setting has a list for. In a stable order.
func CollectedSubjectTypes() []SubjectType {
	out := make([]SubjectType, 0, len(collections))
	for _, c := range collections {
		out = append(out, c.subject)
	}
	return out
}

// DefaultAttestationSources returns the sources asked about a type of
// subject, in order, when an account has set none. Nil for a type that has
// no sources.
func DefaultAttestationSources(subject SubjectType) []string {
	for _, c := range collections {
		if c.subject == subject {
			return slices.Clone(c.defaults)
		}
	}
	return nil
}

// Collects returns the subjects of an event of the kind whose sources are
// asked when it happens: of what the kind is about (its attestable
// subjects), those of a type that is collected on this event. Where a
// subject came from is never asked about: a change's base was collected
// when it was pushed.
//
// It says when; which sources are asked is the account's setting, or
// DefaultAttestationSources.
func (k EventKind) Collects() []SubjectKind {
	var out []SubjectKind
	for _, s := range k.Attestable() {
		for _, c := range collections {
			if c.subject != s.Type {
				continue
			}
			for _, t := range c.on {
				if t.GetSubject() == k.Subject && t.GetPredicate() == k.Predicate {
					out = append(out, s)
				}
			}
		}
	}
	return out
}

// SourceNeeds returns what reading a list of sources takes of their source
// system, each once, sorted: what a link is to ask its system for. Names
// the catalog does not have are ignored: validating a setting is
// ValidateAttestationSources.
func SourceNeeds(names ...string) []SourceAccess {
	var out []SourceAccess
	for _, name := range names {
		s, ok := LookupAttestationSource(name)
		if !ok {
			continue
		}
		for _, need := range s.Needs {
			if !slices.Contains(out, need) {
				out = append(out, need)
			}
		}
	}
	slices.Sort(out)
	return out
}

// ValidateAttestationSources checks a list of sources set for a type of
// subject in a repository of a source system: every name is in the
// catalog, is asked about that type, reads that system, and is listed
// once. An empty list is valid: it asks nothing about the type. An empty
// system checks the list for any system, as a setting made on something
// that is not in one system would be.
func ValidateAttestationSources(subject SubjectType, system string, names ...string) error {
	if !slices.Contains(CollectedSubjectTypes(), subject) {
		return &InvalidAttestationSourceError{Subject: subject, Reason: "no source is asked about this type of subject"}
	}
	seen := map[string]bool{}
	for _, name := range names {
		s, ok := LookupAttestationSource(name)
		switch {
		case !ok:
			return &InvalidAttestationSourceError{Subject: subject, Name: name, Reason: "is not in the catalog"}
		case s.Subject != subject:
			return &InvalidAttestationSourceError{
				Subject: subject, Name: name, Reason: "is asked about a " + SubjectTypeName(s.Subject),
			}
		case system != "" && !s.Reads(system):
			return &InvalidAttestationSourceError{
				Subject: subject, Name: name, Reason: "does not read " + system + ", it reads " + strings.Join(s.Systems, ", "),
			}
		case seen[name]:
			return &InvalidAttestationSourceError{Subject: subject, Name: name, Reason: "is listed twice"}
		}
		seen[name] = true
	}
	return nil
}

// InvalidAttestationSourceError is the refusal of a list of sources.
type InvalidAttestationSourceError struct {
	Subject SubjectType
	// Name is the source refused; empty when it is the type of subject.
	Name   string
	Reason string
}

func (e *InvalidAttestationSourceError) Error() string {
	if e.Name == "" {
		return "sources of a " + SubjectTypeName(e.Subject) + ": " + e.Reason
	}
	return "source " + e.Name + " for a " + SubjectTypeName(e.Subject) + " " + e.Reason
}
