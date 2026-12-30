// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// A policy is named by its address (blueprint docs/policies, "A policy by
// its address"): a URI that says where the policy is, in the store or in a
// repository, and which revision of it. An address is a policy and a pin:
//
//	stash://<org>/policies/<namespace>/<lineage>@<revision>
//	git+https://<host>/<owner>/<repo>@<commit>#<path>
//
// The policy is the address without its pin; the pin is the revision in the
// store, or the commit in a repository. Two addresses of the same policy
// differ only in the pin, and moving to a newer revision is rewriting it.

// ErrInvalidPolicyAddress is returned for a URI that is not a policy
// address.
var ErrInvalidPolicyAddress = errors.New("invalid policy address")

// PolicyAddressKind says where an address points.
type PolicyAddressKind int

const (
	// PolicyAddressOther is an address the platform reads no structure in:
	// it has no pin it knows how to read.
	PolicyAddressOther PolicyAddressKind = iota
	// PolicyAddressStore is a policy in the store, pinned by its revision.
	PolicyAddressStore
	// PolicyAddressRepository is a policy in a repository, pinned by a
	// commit.
	PolicyAddressRepository
)

const (
	storeScheme       = "stash://"
	storePoliciesPath = "policies"
	// defaultStoreNamespace names the store's default namespace in an
	// address.
	defaultStoreNamespace = "_"
	repositoryPrefix      = "git+"
)

// PolicyAddress is a parsed policy address.
type PolicyAddress struct {
	// Kind is where the address points.
	Kind PolicyAddressKind
	// Policy is the address without its pin: what two revisions of one
	// policy have in common.
	Policy string
	// Pin is the revision (a store address) or the ref (a repository
	// address) the address names; empty when it names none.
	Pin string

	// Of a store address: the organization, the namespace ("" is the
	// default one), the lineage, and the revision, -1 when the address
	// names none.
	Org, Namespace, Lineage string
	Revision                int64
}

// ParsePolicyAddress reads a policy address. Any URI with a scheme is one;
// the store's and a repository's are read into their policy and their pin.
func ParsePolicyAddress(uri string) (*PolicyAddress, error) {
	uri = strings.TrimSpace(uri)
	switch {
	case uri == "":
		return nil, fmt.Errorf("%w: it is empty", ErrInvalidPolicyAddress)
	case strings.HasPrefix(uri, storeScheme):
		return parseStoreAddress(uri)
	case strings.HasPrefix(uri, repositoryPrefix):
		return parseRepositoryAddress(uri)
	}
	scheme, rest, ok := strings.Cut(uri, "://")
	if !ok || scheme == "" || rest == "" || strings.ContainsAny(scheme, " /") {
		return nil, fmt.Errorf("%w: %q is not a URI", ErrInvalidPolicyAddress, uri)
	}
	return &PolicyAddress{Kind: PolicyAddressOther, Policy: uri, Revision: -1}, nil
}

// parseStoreAddress reads stash://<org>/policies/<namespace>/<lineage>[@<revision>],
// the grammar the store's own fetcher reads.
func parseStoreAddress(uri string) (*PolicyAddress, error) {
	const want = storeScheme + "<org>/" + storePoliciesPath + "/<namespace>/<lineage>@<revision>"
	parts := strings.Split(strings.TrimPrefix(uri, storeScheme), "/")
	if len(parts) != 4 || parts[0] == "" || parts[1] != storePoliciesPath || parts[2] == "" || parts[3] == "" {
		return nil, fmt.Errorf("%w: %q is not %s", ErrInvalidPolicyAddress, uri, want)
	}
	a := &PolicyAddress{Kind: PolicyAddressStore, Org: parts[0], Namespace: parts[2], Revision: -1}
	if a.Namespace == defaultStoreNamespace {
		a.Namespace = ""
	}
	lineage, pin, pinned := strings.Cut(parts[3], "@")
	if lineage == "" {
		return nil, fmt.Errorf("%w: %q names no policy: want %s", ErrInvalidPolicyAddress, uri, want)
	}
	a.Lineage = lineage
	a.Policy = StorePolicyAddress(a.Org, a.Namespace, a.Lineage, -1)
	if pinned {
		revision, err := strconv.ParseInt(pin, 10, 64)
		if err != nil || revision < 0 {
			return nil, fmt.Errorf("%w: the revision %q of %q is not a number", ErrInvalidPolicyAddress, pin, uri)
		}
		a.Pin, a.Revision = strconv.FormatInt(revision, 10), revision
	}
	return a, nil
}

// parseRepositoryAddress reads git+<transport>://<host>/<path>[@<ref>][#<file>].
// The ref is what follows the first "@" after the host, so a user in the
// host part (git+ssh://git@host/…) is not taken for one.
func parseRepositoryAddress(uri string) (*PolicyAddress, error) {
	scheme, rest, ok := strings.Cut(uri, "://")
	if !ok || len(scheme) <= len(repositoryPrefix) || rest == "" {
		return nil, fmt.Errorf("%w: %q is not git+<transport>://<host>/<repository>@<commit>#<path>", ErrInvalidPolicyAddress, uri)
	}
	rest, file, hasFile := strings.Cut(rest, "#")
	host, path, ok := strings.Cut(rest, "/")
	if !ok || host == "" || path == "" {
		return nil, fmt.Errorf("%w: %q names no repository", ErrInvalidPolicyAddress, uri)
	}
	path, ref, _ := strings.Cut(path, "@")
	if path == "" {
		return nil, fmt.Errorf("%w: %q names no repository", ErrInvalidPolicyAddress, uri)
	}
	policy := scheme + "://" + host + "/" + path
	if hasFile {
		policy += "#" + file
	}
	return &PolicyAddress{Kind: PolicyAddressRepository, Policy: policy, Pin: ref, Revision: -1}, nil
}

// StorePolicyAddress writes the address of a policy in the store at a
// revision; a negative revision writes the policy alone, without a pin.
func StorePolicyAddress(org, namespace, lineage string, revision int64) string {
	if namespace == "" {
		namespace = defaultStoreNamespace
	}
	address := storeScheme + org + "/" + storePoliciesPath + "/" + namespace + "/" + lineage
	if revision >= 0 {
		address += "@" + strconv.FormatInt(revision, 10)
	}
	return address
}

// String writes the address back, with its pin when it has one.
func (a *PolicyAddress) String() string {
	return a.WithPin(a.Pin)
}

// WithPin writes the address of the same policy at another pin: how a use of
// the policy is moved to a newer revision. An empty pin writes the policy
// alone.
func (a *PolicyAddress) WithPin(pin string) string {
	if pin == "" {
		return a.Policy
	}
	switch a.Kind {
	case PolicyAddressStore:
		return a.Policy + "@" + pin
	case PolicyAddressRepository:
		// The pin sits between the repository and the file.
		repository, file, hasFile := strings.Cut(a.Policy, "#")
		if hasFile {
			return repository + "@" + pin + "#" + file
		}
		return repository + "@" + pin
	case PolicyAddressOther:
	}
	return a.Policy
}

// CheckPinned reports why an address is not pinned, nil when it is. What
// uses a policy names it pinned, so that it changes only when someone
// moves it: a store address by its revision, a repository address by a
// commit's full hash, never by a branch or a tag, which move. The platform
// knows no pin for any other address.
func (a *PolicyAddress) CheckPinned() error {
	switch a.Kind {
	case PolicyAddressStore:
		if a.Pin == "" {
			return fmt.Errorf("%w: %s names no revision: end it with @<revision>", ErrInvalidPolicyAddress, a.Policy)
		}
		return nil
	case PolicyAddressRepository:
		switch {
		case a.Pin == "":
			return fmt.Errorf("%w: %s names no commit: put @<commit> after the repository", ErrInvalidPolicyAddress, a.Policy)
		case !isCommitHash(a.Pin):
			return fmt.Errorf("%w: %q is not a commit's full hash; a branch or a tag moves, so it cannot pin a policy", ErrInvalidPolicyAddress, a.Pin)
		}
		return nil
	case PolicyAddressOther:
	}
	return fmt.Errorf("%w: %s cannot be pinned: only a policy in the store (stash://) or in a repository (git+…) can", ErrInvalidPolicyAddress, a.Policy)
}

// ClosureKey is the closure key of a target that requires the policy at
// this address: the policy without its pin, so two revisions of one policy
// are the same policy and the nearer target replaces the farther.
func (a *PolicyAddress) ClosureKey() string {
	return PolicyClosureKeyPrefix + a.Policy
}

// isCommitHash reports whether a ref is a full commit hash: 40 hexadecimal
// digits (SHA-1) or 64 (SHA-256).
func isCommitHash(ref string) bool {
	if len(ref) != 40 && len(ref) != 64 {
		return false
	}
	for _, c := range ref {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
