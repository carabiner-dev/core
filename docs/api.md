# Carabiner Core API

The Carabiner Core API defines the foundational data model for representing
CI/CD systems, their organizational structure, and execution events. Types are
defined as Protocol Buffers in the `carabiner.core.v1` package.

## Go Import

```go
import core "github.com/carabiner-dev/core/api/carabiner/core/v1"
```

## Objects

Objects represent the static entities that make up a CI/CD system. They are
defined in [`objects.proto`](../proto/carabiner/core/v1/objects.proto).

### System

A System abstracts a platform capable of handling one or more stages of the
SDLC (e.g. a CI/CD system like GitHub Actions or GitLab CI).

| Field | Type   | Description                                      | Validation                          |
|-------|--------|--------------------------------------------------|-------------------------------------|
| ID    | string | Unique identifier for the system.                | UUID                                |
| Name  | string | Human-readable name of the system.               |                                     |
| Type  | string | Type of the system platform.                     | One of: `github`, `gitlab`          |

### Namespace

A Namespace abstracts an organizational unit inside of a System (e.g. a GitHub
organization or GitLab group).

| Field  | Type   | Description                                      | Validation                                    |
|--------|--------|--------------------------------------------------|-----------------------------------------------|
| ID     | string | Unique identifier for the namespace.             | UUID                                          |
| system | System | The system this namespace belongs to.            |                                               |
| name   | string | Name of the namespace.                           | Pattern `^[-_a-zA-Z0-9]$`, max 200 characters |
| labels | map<string, string> | The namespace's own labels. Its repositories inherit them. | See [Labels](#labels), max 64 |
| effective_labels | map<string, string> | The labels selectors match; equal to `labels`. Output only. | |

### Repository

A Repository represents a code repository within a Namespace.

| Field     | Type      | Description                                      | Validation                                    |
|-----------|-----------|--------------------------------------------------|-----------------------------------------------|
| ID        | string    | Unique identifier for the repository.            | UUID                                          |
| name      | string    | Name of the repository.                          | Pattern `^[-_a-zA-Z0-9]$`, max 200 characters |
| namespace | Namespace | The namespace this repository belongs to.        |                                               |
| labels    | map<string, string> | The repository's own labels.           | See [Labels](#labels), max 64                 |
| effective_labels | map<string, string> | The labels selectors match: its own with its namespace's laid over them. Output only. | |
| inherited_label_keys | repeated string | The keys of `effective_labels` that come from the namespace, sorted. Output only. | |

### Pipeline

A Pipeline abstracts a collection of steps within a Repository (e.g. a GitHub
Actions workflow or GitLab CI pipeline).

| Field      | Type       | Description                                      | Validation                                    |
|------------|------------|--------------------------------------------------|-----------------------------------------------|
| ID         | string     | Unique identifier for the pipeline.              | UUID                                          |
| name       | string     | Name of the pipeline.                            | Pattern `^[-_a-zA-Z0-9]$`, max 200 characters |
| repository | Repository | The repository this pipeline belongs to.         |                                               |

### Step

A Step is a single CI/CD operation that is part of a Pipeline (e.g. a job in a
GitHub Actions workflow).

| Field    | Type     | Description                                      | Validation                                    |
|----------|----------|--------------------------------------------------|-----------------------------------------------|
| ID       | string   | Unique identifier for the step.                  | UUID                                          |
| name     | string   | Name of the step.                                | Pattern `^[-_a-zA-Z0-9]$`, max 200 characters |
| pipeline | Pipeline | The pipeline this step belongs to.               |                                               |

### Object Hierarchy

The objects form a hierarchy that models a CI/CD environment:

```
System
  └── Namespace
        └── Repository
              └── Pipeline
                    └── Step
```

## Labels

Labels are key/value pairs on resources that rules select resources by. They
are the platform's own, unrelated to labels in a source system. They are
defined in [`labels.proto`](../proto/carabiner/core/v1/labels.proto), with the
fields that carry them on the objects above.

### Syntax

- A **key** is an optional prefix and a name: `tier`, `example.com/team`. The
  name is 1 to 63 characters of `[A-Za-z0-9_.-]`, starting and ending with a
  letter or digit. The prefix is a lowercase DNS subdomain of at most 253
  characters. Keys are case-sensitive.
- A **value** is empty, which makes the label a tag, or follows the rules of
  a name.
- A resource carries at most 64 labels of its own.
- The `carabiner.dev/` prefix and its subdomains are **reserved** for labels
  the platform sets itself. Users can select on them but not set them.

### Inheritance

A repository inherits its namespace's labels. Its **effective** labels are its
own with the namespace's laid over them, and on a key both set the namespace
wins: a key set on a namespace is locked on its repositories, and a
repository's own value under such a key is shadowed.

### LabelSelector

A LabelSelector selects resources by their effective labels. All of its
requirements must hold. A selector with no requirements is invalid and
matches nothing.

| Field             | Type                      | Description                                                    |
|-------------------|---------------------------|----------------------------------------------------------------|
| match_labels      | map<string, string>       | Each key is set with exactly this value (an empty value matches a tag). |
| match_expressions | repeated LabelRequirement | Further requirements.                                          |

A LabelRequirement has a `key`, an `operator` and `values`:

| Operator                        | Holds when                                   |
|---------------------------------|----------------------------------------------|
| `LABEL_OPERATOR_IN`             | The key is set and its value is one of `values`. |
| `LABEL_OPERATOR_NOT_IN`         | The key is not set, or its value is none of `values`. |
| `LABEL_OPERATOR_EXISTS`         | The key is set, with any value.              |
| `LABEL_OPERATOR_DOES_NOT_EXIST` | The key is not set.                          |

### Go helpers

The Go package is the one implementation of the syntax and of matching, so
every service agrees:

```go
err := core.ValidateLabels(labels)          // syntax and the limit
reserved := core.IsReservedLabelKey(key)    // carabiner.dev/… keys
effective := core.EffectiveLabels(own, inherited)
shadowed := core.ShadowedLabelKeys(own, inherited)

err = selector.Validate()                   // can it be evaluated?
ok := selector.Matches(effective)           // nil and empty match nothing
```

`ValidateLabels` and `Validate` wrap `core.ErrInvalidLabel` and
`core.ErrInvalidSelector`.

## Project members

A project's members are the repositories and codebases placed in its
folders, related by typed edges. The vocabulary is in
[`members.proto`](../proto/carabiner/core/v1/members.proto); keystone stores
the placements and the edges, and the platform derives each member's role
and evaluates selectors in one place, so every service agrees. The
design is the blueprint repo's `docs/projects/README.md`.

### Relationship types

An edge's type is a string drawn from SPDX 3.0.1's `RelationshipType`
vocabulary, spelled as SPDX spells it, so a project renders as an SPDX
document: `describes` (the project marks a root, a deliverable), `dependsOn`
and `hasOptionalDependency` (a dependency), `hasTest`, `hasDocumentation`,
`hasExample`, `configures`, `packagedBy`, `usesTool`, `hasVariant`,
`descendantOf` (a supporting member), and `other` with a comment; plus
`component`, our own, for a part the source is assembled from that lives in
its own repository or codebase (main → component; a supporting member).
`ProjectRelationshipTypes` lists them. `describes` goes from the project to
a member; every other type goes between two different members
(`ValidateProjectRelationship`).

### ElementRef

Names one end of an edge or one member: the project itself (only ever a
source), a repository by id, or a codebase by id. `Validate` requires
exactly one, `Key` renders it (`project`, `repository:<id>`,
`codebase:<id>`) and `Same` compares two.

### Roles and MemberSelector

A member's role is derived from the edges (by the platform, given the
members, the edges and any implicit root): **root** (described by the
project, or the sole member of a single-repository project), **dependency**
(a root reaches it through dependency edges alone, transitively),
**supporting** (a root reaches it through at least one other edge type),
**dependent** (it reaches a root through dependency edges: a consumer of a
deliverable), **unrelated** (none of those). A root is a root whatever else
holds. A `MemberSelector` admits the
members every set field allows: `roles`, `relationship_types` (reached by one
of these: by a root, or in a project with no root by any other member, which
there also makes it a dependency or a supporting member), `folder_path_prefix` (`/build` reaches `/build` and below, `/`
everything), `kinds` (repository, codebase) and `labels` (a `LabelSelector`
over effective labels). One with no field set is invalid and matches
nothing. `Validate` is the Go helper here; a selector is evaluated by the
platform against a member's id and kind, for a codebase its repository id,
its role, how it is reached, its folder path and its effective labels.

### Compliance targets

A `TargetAnchor` is where a compliance target is set: the `project`, a
`folder_path` (it and everything below), a `repository_id` (it and its
codebases and artifacts), a `codebase_id` or an `artifact_id` (one artifact
the repository published, `MemberKind` `ARTIFACT` when resolved: already
out, so the target asks about it as it is). `Validate` and `Key` are its
helpers. A target (anchor, optional `MemberSelector`, framework id,
`replaces`) reaches a member when its anchor contains it and its selector,
if set, matches it. Inheritance is resolved by walking the
member's anchors from the nearest out (codebase or artifact, repository,
folders from the deepest up, project), the targets reaching it at an anchor apply unless
their framework is closed; after the anchor their frameworks close, and so
do the ones they list in `replaces` (`ReplacesAll`, `"*"`, closes everything
and ends the walk). Every target at one anchor applies. Targets themselves
are nomos's, and resolving them is the platform's: this package holds the
shapes and what makes one well formed.

### Codebases

A codebase is a buildable unit inside a repository as unpack finds it, named
`<language>:<path>`. `CodebaseSourceID` and `ParseCodebaseSourceID` fix the
canonical form (`CanonicalCodebasePath`: forward slashes, no leading `./`,
no trailing slash, `.` for the root; `ValidateCodebaseLanguage`: lowercase,
the label value syntax), so unpack and keystone key the same codebase by the
same string. The platform labels every codebase with
`carabiner.dev/language` (`CodebaseLanguageLabelKey`); its path is not a
label, since label values cannot hold a slash.

A **codebase URI** names a codebase in the platform's registry, with an
optional revision, so every place that mentions one spells it the same way:

```
codebase://<system>/<slug>[@<revision>]#<language>:<path>
codebase://github/acme/widgets#golang:backend
codebase://gitlab/platform/tools/widgets@3f2a9c#npm:web
```

The system is keystone's registry name (`github`, not `github.com`), the
slug the repository's under it (as many segments as the system needs), the
revision a commit when the URI is taken at one, and the fragment the
canonical codebase identifier, which is why it comes last: everything before
the last `#` is the repository. An attestation subject names a codebase
without the revision (its digest carries the commit); an SBOM package name
or a policy may carry it. `CodebaseURI`, `NewCodebaseURI`, `ParseCodebaseURI`,
`String` and `WithoutRevision` are the Go helpers.

## Events

Events capture execution data from CI/CD runs. They are defined in
[`events.proto`](../proto/carabiner/core/v1/events.proto).

### EventType

An event's type is a `SubjectType` (what the event is about: a revision, a
tag, a pipeline run, a change, …) and a `Predicate` (the lifecycle verb:
created, queued, started, finished, merged, …). An event carries one
principal `Subject` of that type with its full data, and `related` subjects:
coordinate-only descriptors of the objects reachable from it, each in a
`SubjectRole` (`inRepository`, `onBranch`, `head`, `base`, `tagged`,
`merge`, `builtFrom`, `producedBy`, `releasedAs`, `inRelease`, `publishedArtifact`, `about`, …). An attester chooses what to sign over by selecting from the
principal and the related subjects.

### Event kinds

Not every subject and predicate form an event, and each event carries a
neighborhood. The catalog of **event kinds** (`kinds.go`) is the contract
between the system links that build events and the consumers that select
subjects from them: a link emits an event of a kind with the related
subjects the kind lists, and a rule may only attest over the subjects the
kind offers.

**The neighborhood belongs to the subject, not to the predicate**
(2026-11-30): every event about a change relates to the same things,
whatever happened to it, so the catalog is kept by subject and the kinds
are each subject's predicates. It says what connects to what, which is
what guides what gets built; it is not a promise that an event carries all
of it. A related subject may be absent because it does not exist (a change
not merged has no merge revision, a nightly artifact no release) or
because its producer does not attach it yet (a release's artifacts).

A kind **yields** its principal subject (its subject type, in the
unspecified role) and every related subject (type and role). Of those, a
rule may **attest** over the principal, the related subjects the event is
about and the ones it happened in (its repository, its branches: a
statement about the repository or a branch as a whole, not about a
revision of it); the ones that only say where it came from or what it was
compared with (the run that produced an artifact, the release it is in, a
change's base revision) are context, yielded and never attestable.

A repository or a branch attested over **as a whole** is a name and no
content, so its subject carries the sha256 of its name, which anyone who
knows what the repository is called can compute, on any forge:
`<host>/<path>` for a repository and `<host>/<path>@<branch>` for a branch
(`github.com/acme/widgets`, `gitlab.com/acme/platform/widgets@main`,
`example.com:8443/gitlab/acme/widgets` for a GitLab self-hosted under a
path). The host is the forge's in lower case, with its port when it is not
the scheme's own; the path is everything the forge puts after the host, as
the forge spells it, without a trailing `.git`; the branch is its short
name. It is the repository's web address without the scheme, the
platform's `repository://<host>/<path>` without its own, and what snappy
hashes for the same subjects. A name is not an identity: a repository
renamed or moved is, to its evidence, another repository. Go helpers:
`RepositoryName` and `BranchName` normalize, `RepositorySubject` and
`BranchSubject` build the descriptor (`name`, the repository's `uri`,
`sha256`), `NameDigest` hashes a name.

| Subject | Predicates | Related subjects (role → type) | A rule may attest over |
|---------|------------|--------------------------------|------------------------|
| revision | created, annotated | inRepository → repository, onBranch → branch | the revision, inRepository → repository, onBranch → branch |
| tag | created | inRepository → repository, tagged → revision | the tag, inRepository → repository, tagged → revision |
| release | created, updated | inRepository → repository, releasedAs → tag, tagged → revision, publishedArtifact → artifact | the release, inRepository → repository, releasedAs → tag, tagged → revision, publishedArtifact → artifact |
| pipelineRun | queued, started, finished | inRepository → repository, head → revision | the run, inRepository → repository, head → revision |
| taskRun | queued, started, finished | inRepository → repository, head → revision | the run, inRepository → repository, head → revision |
| change | created, updated, reviewed, merged, abandoned | inRepository → repository, head → revision, base → revision, sourceBranch → branch, targetBranch → branch, merge → revision | the change, inRepository → repository, head → revision, sourceBranch → branch, targetBranch → branch, merge → revision |
| artifact | packaged, published | inRepository → repository, builtFrom → revision, producedBy → pipelineRun, releasedAs → tag, inRelease → release | the artifact, inRepository → repository, builtFrom → revision, releasedAs → tag |
| attestation | received | inRepository → repository, about → resourceDescriptor | the attestation, inRepository → repository, about → resourceDescriptor |

A revision is **annotated** (`revision.annotated`, a carabiner extension,
2026-12-18; CDEvents has no word for it) when something is written about it
at its source, beside it and without changing it: a git note. It is how the
platform learns that a commit has evidence it did not have when it was
pushed, which is the usual order: a workflow attests a commit after the push
that started it. One event per commit annotated. A note is on no branch, so
the event names one only when its source knows.

A **task run** (the CDEvents subject; `TaskRun` in the proto) is one unit
of work run by a runner. It is in the catalog since 2027-01-01, with a
*queued* predicate CDEvents gives only to a pipeline run: a task run is
queued when it exists and waits for a runner. It need not be part of a
pipeline run: a job the platform queues itself (a promotion's) is one. Its
`runs_on` says which runners may take it, as selector terms
(`repository:github/acme/app`; `ParseRunnerSelector` reads them), so
whoever can start a runner where the terms say knows one is wanted. The
related repository is the one the task runs for and the head revision the
commit it runs at or works on, when its producer knows them.

An **artifact** (the CDEvents subject; `Artifact` in the proto) is a product
of a repository: a binary, a package, an image, known by its content
`digest` (`sha256` at least, required) and identified by its purl, which is
the subject's `id`. It is *packaged* when a run produces it and *published*
when it is available somewhere: a release asset (one event per asset, the
tag riding along as `releasedAs`), a package or an image in a registry, or
whatever Secure Publishing moved. CDEvents has no release subject; core
adds one as a carabiner extension (`Release`, 2026-10-28): a named
publication cut at a tag, addressed by the tag's name, with the moment it
is cut as `release.created`, the tag riding along as `releasedAs` and the
tagged revision as `tagged`. Its artifacts are their own published events,
each naming the release as `inRelease`, since assets arrive after the
release is cut; the release relates to them too, as `publishedArtifact`
(as many as it carries, not held to be all of them), so a rule on a
release can attest over its artifacts. A release carries its own dates,
`published_at` and `modified_at`, as the source system gives them. When
its artifacts or its fields change it is told again as `release.updated`
(2026-12-15), whole: the release as it now is, with every artifact it
then has and a later `modified_at`. An artifact need not belong to a
release at all. The platform's model of artifacts is `docs/artifacts` in
the blueprint repo.

An **attestation** (`Attestation` in the proto, a carabiner extension,
2026-12-10) is evidence the platform received for a repository:
`attestation.received` says what arrived and not what it means. The subject
carries where the attestation is (the organization and the namespace of its
store, its id there as the subject's `id`, its digest), the type of its
predicate and the signers its store verified. What it is about are the
subjects of its statement, each a related subject in the `about` role and
as the statement has it (name, URI, digests, media type, annotations),
without inline content.

Those are of type **`resourceDescriptor`**, the one type that does not say
what its subject is: a hash and what the author wrote beside it. Whoever
receives the event decides if one is a commit or an artifact, by its own
rules: from the descriptor (tools name a commit's digest `gitCommit`,
`sha1` or both), the predicate type, or the predicate itself, read with the
subject's coordinates. A consumer that only looks evidence up needs the
hash and nothing else. Three things follow:

- A `resourceDescriptor` is only ever a related subject, must carry a
  digest, and has no object reference: nothing is indexed by it until
  someone decides what it is.
- It is the author's word. It is not checked, and not held to belong to
  the repository the attestation was received for.
- An event carries at most 64 of them (`MaxAboutSubjects`). The subject's
  `subject_count` says how many the statement has; when it is more, the
  attestation has the rest.

A related subject's `ResourceDescriptor` names the object for humans
(`name`, `uri`: `repository://github.com/<owner>/<repo>` for a repository)
and, when the object is a platform object, identifies it by its platform
identity in `id` (the keystone UUID). A related **repository must carry its
`id`**: consumers route, authorize and match by it, and a rename or a
transfer changes the `uri` without changing what the event is about. The
link that emits the event is the only party that resolves the source's
coordinates to that identity.

Go helpers: `EventKinds()` lists the catalog in a stable order;
`LookupEventKind(type)` finds a kind; `kind.Subjects()` lists what it yields
as `SubjectKind{Type, Role}` values and `kind.Yields(subject)` checks one;
`kind.Attestable()` lists what a rule on it may attest over and
`kind.Attests(subject)` checks one; `ValidateSubjectSelection(type,
subjects...)` refuses a rule's subjects its event does not offer
(`UnattestableSubjectError`, which names what the kind does offer);
`ValidateEvent(event)` refuses an event whose type is not a kind, whose
related subjects its kind does not list, whose related repository has no
`id`, or whose artifact subject has no digest (`UnknownEventKindError`,
`UnexpectedSubjectError`, `MissingIdentityError`, `MissingDigestError`).

### Attestation sources

Other systems leave attestations about a subject at its source: in a
commit's notes, among a release's assets. The platform copies them into the
store so that an evaluation has one place to look. The catalog of
**attestation sources** (`sources.go`) is the contract for it, as the event
kinds are for events: whoever fetches runs the sources it lists, whoever
keeps an account's choice checks it against the catalog, and a system link
reads in it what a source needs of its system. An account chooses among the
catalog's sources; it does not define one.

| Source | Asked about | Reads | Systems | Needs |
|---|---|---|---|---|
| `note` | a revision | the attestations in the commit's git notes | any | contents |
| `release` | a tag | the attestations among its release's assets, and the one the system makes of an immutable release | `github` | contents |
| `github` | an artifact | the attestations GitHub keeps in its own store, by the artifact's digest | `github` | attestations |
| `actions` | a pipeline run | the attestations among the artifacts the workflow run uploaded | `github` | runs |

A source is named as the attestation repository that reads it is in the
collector library. Everything a fetch needs is taken from the event: the
subject and the repository it is in. What a source **needs** is said without
a system's words (`SourceAccess`, always read access); each link turns it
into its own permissions and asks for those and no more.

**When** a subject's sources are asked is the platform's, and it follows the
events: a subject is asked about when an event tells of it, or tells that
there is something new at its source.

| Subject | Asked on | Which subject of the event | Default sources |
|---|---|---|---|
| revision | `revision.created`, `revision.annotated` | the revision | `note` |
| | `change.created`, `change.updated`, `change.merged` | its head and its merge revision | |
| | `pipelineRun.finished` | the revision the run ran at | |
| tag | `release.created`, `release.updated` | the tag it is released as | `release` |
| artifact | `artifact.packaged`, `artifact.published` | the artifact | `github` |
| pipeline run | `pipelineRun.finished` | the run | `actions` |

Only what an event is about is asked about (its attestable subjects), never
where something came from: a change's base and the commit a release tags
were asked about when they were pushed. A review or an abandonment brings no
commit, and a tag has nothing at its source until it is released. Assets are
added to a release after it is made, which is why it is asked again when it
changes. A run is asked about once it is finished, when it has left what it
will leave, and an artifact when a run makes it and when it is put
somewhere.

The commit a run ran at is asked about again when the run finishes
(2026-12-18). What a workflow attests of a commit lands after the push that
told of it, and `revision.annotated` says when only where the system tells:
GitHub sends nothing for a push of notes. A finished run is the one sign
left that something may have been written. Every run of a commit asks, so
whoever fetches is to make the fetch once for all of them.

What a source needs is one of three things (2026-12-18): **contents** (the
code and what is kept with it: git objects and references, releases and
their assets), **runs** (the runs of the system's pipelines and what they
leave behind) and **attestations** (the ones the system keeps itself, in a
store of its own).

**Where** is the account's: for each type of subject a list of sources, in
order, the defaults above when it sets none. An empty list asks nothing.

Go helpers: `AttestationSources()` lists the catalog and
`LookupAttestationSource(name)` finds one; `source.Reads(system)` says
whether it applies to a source system; `CollectedSubjectTypes()` lists the
types a setting has a list for and `DefaultAttestationSources(type)` the
default list; `kind.Collects()` lists the subjects of an event kind whose
sources are asked when it happens; `SourceNeeds(names...)` is what a list of
sources takes of its system; `ValidateAttestationSources(type, system,
names...)` refuses a list with a name the catalog lacks, of another type,
that does not read the system or listed twice
(`InvalidAttestationSourceError`).

### PipelineRun

Captures the data of a single pipeline execution.

| Field     | Type                       | Description                                      | Validation                                    |
|-----------|----------------------------|--------------------------------------------------|-----------------------------------------------|
| type      | EventType                  | The lifecycle state of the run.                  |                                               |
| pipeline  | Pipeline                   | The pipeline being executed.                     |                                               |
| name      | string                     | Name of the pipeline run.                        | Pattern `^[-_a-zA-Z0-9]$`, max 200 characters |
| timestamp | google.protobuf.Timestamp  | When the event occurred.                         |                                               |
| payload   | google.protobuf.Struct     | Arbitrary additional data about the run.         |                                               |

### StepRun

Captures the data of a single step execution within a pipeline run.

| Field        | Type                       | Description                                      |
|--------------|----------------------------|--------------------------------------------------|
| type         | EventType                  | The lifecycle state of the run.                  |
| step         | Step                       | The step being executed.                         |
| pipeline_run | PipelineRun                | The parent pipeline run.                         |
| timestamp    | google.protobuf.Timestamp  | When the event occurred.                         |
| payload      | google.protobuf.Struct     | Arbitrary additional data about the run.         |

## Interfaces

The Go package also defines two interfaces in
[`interfaces.go`](../api/carabiner/core/v1/interfaces.go) for categorizing
the protobuf types:

- **`Object`** -- implemented by static entity types (`System`, `Namespace`,
  `Repository`, `Pipeline`, `Step`). Requires a `Kind() string` method.
- **`Event`** -- implemented by execution event types (`PipelineRun`,
  `StepRun`). Requires a `Kind() string` method.
