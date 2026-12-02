// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"errors"
	"strings"
	"testing"
)

const (
	testCommit          = "0123456789abcdef0123456789abcdef01234567"
	testCommunityPolicy = "git+https://github.com/carabiner-dev/policies#slsa/slsa-build-1.json"
	testOtherAddress    = "https://example.com/policy.json"
	testStorePolicy     = "stash://acme/policies/_/7c1e"
)

// An address is a policy and a pin, for a policy in the store and for one
// in a repository alike.
func TestParsePolicyAddress(t *testing.T) {
	for name, c := range map[string]struct {
		uri, policy, pin string
		kind             PolicyAddressKind
		pinned           bool
	}{
		"the store, at a revision": {
			testStorePolicy + "@2", testStorePolicy, "2", PolicyAddressStore, true,
		},
		"the store, in a namespace": {
			"stash://acme/policies/project:widgets/7c1e@10", "stash://acme/policies/project:widgets/7c1e", "10", PolicyAddressStore, true,
		},
		"the store, revision 0": {
			"stash://acme/policies/_/7c1e@0", testStorePolicy, "0", PolicyAddressStore, true,
		},
		"the store, no revision": {
			testStorePolicy, testStorePolicy, "", PolicyAddressStore, false,
		},
		"a repository, at a commit": {
			"git+https://github.com/carabiner-dev/policies@" + testCommit + "#slsa/slsa-build-1.json",
			testCommunityPolicy, testCommit, PolicyAddressRepository, true,
		},
		"a repository, at a branch": {
			"git+https://github.com/carabiner-dev/policies@main#slsa/slsa-build-1.json",
			testCommunityPolicy, "main", PolicyAddressRepository, false,
		},
		"a repository, no ref": {
			testCommunityPolicy,
			testCommunityPolicy, "", PolicyAddressRepository, false,
		},
		"a repository over ssh, a user in the host": {
			"git+ssh://git@github.com/acme/policies@" + testCommit + "#gate.json",
			"git+ssh://git@github.com/acme/policies#gate.json", testCommit, PolicyAddressRepository, true,
		},
		"a repository, no file": {
			"git+https://github.com/acme/policy@" + testCommit, "git+https://github.com/acme/policy", testCommit, PolicyAddressRepository, true,
		},
		"anything else": {
			testOtherAddress, testOtherAddress, "", PolicyAddressOther, false,
		},
	} {
		a, err := ParsePolicyAddress(c.uri)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if a.Kind != c.kind || a.Policy != c.policy || a.Pin != c.pin {
			t.Errorf("%s: kind %d, policy %q, pin %q; want %d, %q, %q", name, a.Kind, a.Policy, a.Pin, c.kind, c.policy, c.pin)
		}
		if got := a.CheckPinned() == nil; got != c.pinned {
			t.Errorf("%s: pinned = %v (%v), want %v", name, got, a.CheckPinned(), c.pinned)
		}
		// It writes back as it was read, and its key is the policy's.
		if a.String() != c.uri {
			t.Errorf("%s: written back as %q", name, a.String())
		}
		if a.ClosureKey() != "policy:"+c.policy {
			t.Errorf("%s: closure key = %q", name, a.ClosureKey())
		}
	}
}

func TestStorePolicyAddress(t *testing.T) {
	a, err := ParsePolicyAddress(testStorePolicy + "@2")
	if err != nil {
		t.Fatal(err)
	}
	if a.Org != "acme" || a.Namespace != "" || a.Lineage != "7c1e" || a.Revision != 2 {
		t.Errorf("parts = %+v", a)
	}
	if got := StorePolicyAddress("acme", "", "7c1e", 2); got != testStorePolicy+"@2" {
		t.Errorf("written = %q", got)
	}
	if got := StorePolicyAddress("acme", "project:widgets", "7c1e", -1); got != "stash://acme/policies/project:widgets/7c1e" {
		t.Errorf("written without a revision = %q", got)
	}
	if bare, err := ParsePolicyAddress(testStorePolicy); err != nil || bare.Revision != -1 {
		t.Errorf("an address with no revision = %+v, %v; want revision -1", bare, err)
	}
}

// Moving a use of a policy to a newer revision is rewriting the pin: the
// policy, and so the closure key, stays.
func TestPolicyAddressWithPin(t *testing.T) {
	newer := strings.Repeat("a", 40)
	for uri, want := range map[string][2]string{
		testStorePolicy + "@2": {"3", "stash://acme/policies/_/7c1e@3"},
		"git+https://github.com/carabiner-dev/policies@" + testCommit + "#slsa/build.json": {newer, "git+https://github.com/carabiner-dev/policies@" + newer + "#slsa/build.json"},
		"git+https://github.com/acme/policy@" + testCommit:                                 {newer, "git+https://github.com/acme/policy@" + newer},
	} {
		a, err := ParsePolicyAddress(uri)
		if err != nil {
			t.Fatal(err)
		}
		moved := a.WithPin(want[0])
		if moved != want[1] {
			t.Errorf("%s moved to %s = %q, want %q", uri, want[0], moved, want[1])
		}
		b, err := ParsePolicyAddress(moved)
		if err != nil || b.ClosureKey() != a.ClosureKey() {
			t.Errorf("%s moved: key %q, %v; want the same policy, %q", uri, b.ClosureKey(), err, a.ClosureKey())
		}
	}
}

func TestParsePolicyAddressRefusals(t *testing.T) {
	for name, uri := range map[string]string{
		"nothing":                       "",
		"not a URI":                     "slsa/slsa-build-1.json",
		"a bare id":                     "7c1e2d3f",
		"the store, no policy":          "stash://acme/policies/_",
		"the store, not policies":       "stash://acme/attestations/_/7c1e@2",
		"the store, an empty lineage":   "stash://acme/policies/_/@2",
		"the store, a revision not one": "stash://acme/policies/_/7c1e@latest",
		"the store, a negative one":     "stash://acme/policies/_/7c1e@-1",
		"the store, too deep":           "stash://acme/policies/_/7c1e/extra@2",
		"a repository, no repository":   "git+https://github.com",
		"a repository, no transport":    "git+://github.com/acme/policies",
	} {
		if a, err := ParsePolicyAddress(uri); !errors.Is(err, ErrInvalidPolicyAddress) {
			t.Errorf("%s: %+v, %v; want ErrInvalidPolicyAddress", name, a, err)
		}
	}
	// What is wrong with a pin is said in words a person can act on.
	for uri, want := range map[string]string{
		testStorePolicy: "names no revision",
		"git+https://github.com/acme/policies#gate.json":         "names no commit",
		"git+https://github.com/acme/policies@v1.2#gate.json":    "a branch or a tag moves",
		"git+https://github.com/acme/policies@0123abc#gate.json": "full hash",
		testOtherAddress: "cannot be pinned",
	} {
		a, err := ParsePolicyAddress(uri)
		if err != nil {
			t.Fatalf("%s: %v", uri, err)
		}
		if err := a.CheckPinned(); !errors.Is(err, ErrInvalidPolicyAddress) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want it to say %q", uri, err, want)
		}
	}
}
