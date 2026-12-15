// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"errors"
	"testing"
)

const (
	widgetsName       = "github.com/acme/widgets"
	gitlabWidgetsName = "gitlab.example.com/acme/widgets"
	mainBranch        = "main"
)

// A repository has one name however it is written, on every forge.
func TestRepositoryName(t *testing.T) {
	for in, want := range map[string]string{
		// The platform's name, the web address, the clone address and the
		// name itself are the same repository.
		widgetsRepoURI:                        widgetsName,
		"https://github.com/acme/widgets":     widgetsName,
		"https://github.com/acme/widgets.git": widgetsName,
		"https://github.com/acme/widgets/":    widgetsName,
		widgetsName:                           widgetsName,
		"GitHub.com/Acme/Widgets":             "github.com/Acme/Widgets",
		// GitHub Enterprise, on its own host in the cloud or self-hosted.
		"https://acme.ghe.com/acme/widgets":       "acme.ghe.com/acme/widgets",
		"https://github.example.com/acme/widgets": "github.example.com/acme/widgets",
		// GitLab: nested groups, and a self-hosted one under a path and on
		// a port of its own.
		"https://gitlab.com/acme/platform/widgets":         "gitlab.com/acme/platform/widgets",
		"https://example.com:8443/gitlab/acme/widgets.git": "example.com:8443/gitlab/acme/widgets",
		"repository://example.com:8443/gitlab/acme/w":      "example.com:8443/gitlab/acme/w",
		// The scheme's own port is no part of the name.
		"https://gitlab.example.com:443/acme/widgets":      gitlabWidgetsName,
		"http://gitlab.example.com:80/acme/widgets":        gitlabWidgetsName,
		"http://gitlab.example.com:8080/acme/widgets":      "gitlab.example.com:8080/acme/widgets",
		"repository://gitlab.example.com:443/acme/widgets": gitlabWidgetsName,
		// Other forges.
		"https://codeberg.org/acme/widgets": "codeberg.org/acme/widgets",
		"https://git.sr.ht/~acme/widgets":   "git.sr.ht/~acme/widgets",
		"https://[2001:DB8::1]:3000/a/b":    "[2001:db8::1]:3000/a/b",
		"https://[2001:db8::1]:443/a/b":     "[2001:db8::1]/a/b",
	} {
		got, err := RepositoryName(in)
		if err != nil || got != want {
			t.Errorf("RepositoryName(%q) = %q, %v; want %q", in, got, err, want)
		}
	}

	// Space around a name is not part of it.
	if got, err := RepositoryName(" " + widgetsName + "\n"); err != nil || got != widgetsName {
		t.Errorf("a name with space around it: %q, %v", got, err)
	}

	for _, in := range []string{
		"", "github.com", "github.com/", "https:///acme/widgets",
		"ssh://git@github.com/acme/widgets", "git@github.com:acme/widgets.git",
		"https://token@github.com/acme/widgets", "https://github.com/acme/widgets?tab=readme",
		"https://github.com/acme/widgets#readme", "github.com/acme//widgets",
		"github.com/acme/../widgets", "github.com/acme/wid gets",
	} {
		if got, err := RepositoryName(in); !errors.Is(err, ErrInvalidRepositoryName) {
			t.Errorf("RepositoryName(%q) = %q, %v; want ErrInvalidRepositoryName", in, got, err)
		}
	}
}

func TestBranchName(t *testing.T) {
	for _, tc := range []struct{ repo, branch, want string }{
		{widgetsRepoURI, mainBranch, "github.com/acme/widgets@main"},
		{"https://github.com/acme/widgets.git", "refs/heads/main", "github.com/acme/widgets@main"},
		{"gitlab.com/acme/platform/widgets", "release/1.2", "gitlab.com/acme/platform/widgets@release/1.2"},
		{widgetsName, "dependabot/npm/@types/node-20", "github.com/acme/widgets@dependabot/npm/@types/node-20"},
	} {
		got, err := BranchName(tc.repo, tc.branch)
		if err != nil || got != tc.want {
			t.Errorf("BranchName(%q, %q) = %q, %v; want %q", tc.repo, tc.branch, got, err, tc.want)
		}
	}
	if _, err := BranchName(widgetsName, ""); !errors.Is(err, ErrInvalidBranchName) {
		t.Errorf("no branch: %v", err)
	}
	if _, err := BranchName(widgetsName, "refs/heads/"); !errors.Is(err, ErrInvalidBranchName) {
		t.Errorf("a ref with no branch: %v", err)
	}
	if _, err := BranchName("github.com", mainBranch); !errors.Is(err, ErrInvalidRepositoryName) {
		t.Errorf("a branch of no repository: %v", err)
	}
}

// The subjects carry the sha256 of their name: the digests are what snappy
// computes for the same repository and branch (sha256 of the spec's id).
func TestWholeSubjects(t *testing.T) {
	repo, err := RepositorySubject("repository://github.com/carabiner-dev/snappy")
	if err != nil {
		t.Fatal(err)
	}
	if repo.GetName() != "github.com/carabiner-dev/snappy" || repo.GetUri() != "repository://github.com/carabiner-dev/snappy" ||
		len(repo.GetDigest()) != 1 || repo.GetDigest()[DigestSHA256] != "f27a34d348db02c2bf591788571b99034a5aaadebb10de898caf17c4805d66c9" {
		t.Errorf("repository subject: %v", repo)
	}

	branch, err := BranchSubject("https://github.com/carabiner-dev/snappy.git", "refs/heads/main")
	if err != nil {
		t.Fatal(err)
	}
	if branch.GetName() != "github.com/carabiner-dev/snappy@main" || branch.GetUri() != "repository://github.com/carabiner-dev/snappy" ||
		len(branch.GetDigest()) != 1 || branch.GetDigest()[DigestSHA256] != "1099acc7f7efbf8678e4ca7d2588ff59565340d891215c7c79b71defac7b7b12" {
		t.Errorf("branch subject: %v", branch)
	}

	// A branch whose name carries an @ still belongs to its repository.
	scoped, err := BranchSubject(widgetsName, "dependabot/npm/@types/node-20")
	if err != nil || scoped.GetUri() != widgetsRepoURI {
		t.Errorf("a branch with an @ in its name: %v, %v", scoped, err)
	}

	if _, err := RepositorySubject("widgets"); !errors.Is(err, ErrInvalidRepositoryName) {
		t.Errorf("a repository with no host: %v", err)
	}
	if got := NameDigest("gitlab.example.com:8443/gitlab/group/sub/project"); got != "db71970259a8264a623bd57849f3f599c9e9043f21e9f1c44975ddd269a50511" {
		t.Errorf("NameDigest = %s", got)
	}
}
