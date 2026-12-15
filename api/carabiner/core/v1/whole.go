// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// A statement about a repository or a branch as a whole (when it last
// released, how a branch is protected) is about no content: there are no
// bytes to hash. Its subject is the thing's name, and the digest evidence
// about it is looked up by is the sha256 of that name. Anyone who knows what
// a repository is called can compute it, on any forge:
//
//	<host>/<path>            a repository
//	<host>/<path>@<branch>   a branch of it
//
// The host is the forge's, in lower case, with its port when the forge is
// not on the scheme's own. The path is everything the forge puts after the
// host to reach the repository, as the forge spells it:
//
//	github.com/acme/widgets                      GitHub
//	acme.ghe.com/acme/widgets                    GitHub Enterprise Cloud, own host
//	github.example.com/acme/widgets              GitHub Enterprise Server
//	gitlab.com/acme/platform/widgets             GitLab, nested groups
//	example.com:8443/gitlab/acme/widgets         GitLab, self-hosted under a path
//	codeberg.org/acme/widgets                    Forgejo, Gitea
//	git.sr.ht/~acme/widgets                      sourcehut
//
// It is the repository's web address without its scheme, which is also the
// platform's repository name (repository://<host>/<path>) without its own,
// and what snappy hashes for the same subjects. A name is not an identity:
// a repository renamed or moved is, to its evidence, another repository.

// DigestSHA256 is the digest key under which a resource descriptor carries
// a sha256: of an artifact's bytes, or of the name of a subject that is a
// name and no content (RepositorySubject, BranchSubject).
const DigestSHA256 = "sha256"

// RepositoryURIScheme is the scheme of the platform's name for a
// repository: repository://<host>/<path>.
const RepositoryURIScheme = "repository"

// ErrInvalidRepositoryName says a string does not name a repository on a
// forge: it has no host, no path, or parts a repository's address has not.
var ErrInvalidRepositoryName = errors.New("invalid repository name")

// ErrInvalidBranchName says a string does not name a branch.
var ErrInvalidBranchName = errors.New("invalid branch name")

// RepositoryName returns the name a repository as a whole is attested
// under, <host>/<path>, from any of the ways the repository is written:
// the platform's name for it (repository://github.com/acme/widgets), its
// web or clone address over http or https, or the name itself. The host is
// lowered and a default port dropped; the path keeps the forge's spelling,
// without the slashes around it or a trailing ".git".
func RepositoryName(repository string) (string, error) {
	raw := strings.TrimSpace(repository)
	if !strings.Contains(raw, "://") {
		raw = RepositoryURIScheme + "://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%w: %q: %w", ErrInvalidRepositoryName, repository, err)
	}
	switch u.Scheme {
	case RepositoryURIScheme, "https", "http":
	default:
		return "", fmt.Errorf("%w: %q: scheme %q", ErrInvalidRepositoryName, repository, u.Scheme)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%w: %q: more than a host and a path", ErrInvalidRepositoryName, repository)
	}

	if u.Hostname() == "" {
		return "", fmt.Errorf("%w: %q: no host", ErrInvalidRepositoryName, repository)
	}
	host := strings.ToLower(u.Host)
	if port := u.Port(); port != "" && defaultPort(u.Scheme, port) {
		host = strings.TrimSuffix(host, ":"+port)
	}

	p := strings.TrimSuffix(strings.Trim(u.Path, "/"), ".git")
	if p == "" {
		return "", fmt.Errorf("%w: %q: no path", ErrInvalidRepositoryName, repository)
	}
	for seg := range strings.SplitSeq(p, "/") {
		if seg == "" || seg == "." || seg == ".." || strings.ContainsAny(seg, " \t\r\n") {
			return "", fmt.Errorf("%w: %q: path segment %q", ErrInvalidRepositoryName, repository, seg)
		}
	}
	return host + "/" + p, nil
}

// defaultPort reports whether a port is the one its scheme implies, which
// a name leaves out. The platform's own scheme implies https.
func defaultPort(scheme, port string) bool {
	if scheme == "http" {
		return port == "80"
	}
	return port == "443"
}

// BranchName returns the name a branch as a whole is attested under,
// <host>/<path>@<branch>: the repository's name (RepositoryName) and the
// branch's short name. A full ref (refs/heads/main) is taken for its short
// name.
func BranchName(repository, branch string) (string, error) {
	repo, err := RepositoryName(repository)
	if err != nil {
		return "", err
	}
	short := strings.TrimPrefix(strings.TrimSpace(branch), "refs/heads/")
	if short == "" || strings.ContainsAny(short, " \t\r\n") {
		return "", fmt.Errorf("%w: %q", ErrInvalidBranchName, branch)
	}
	return repo + "@" + short, nil
}

// RepositorySubject returns the subject of a statement about a repository
// as a whole: its name (RepositoryName), the platform's uri for it and the
// sha256 of the name.
func RepositorySubject(repository string) (*ResourceDescriptor, error) {
	name, err := RepositoryName(repository)
	if err != nil {
		return nil, err
	}
	return namedSubject(name, name), nil
}

// BranchSubject returns the subject of a statement about a branch as a
// whole: its name (BranchName), the uri of the repository it is a branch of
// and the sha256 of the name.
func BranchSubject(repository, branch string) (*ResourceDescriptor, error) {
	name, err := BranchName(repository, branch)
	if err != nil {
		return nil, err
	}
	repo, err := RepositoryName(repository)
	if err != nil {
		return nil, err
	}
	return namedSubject(name, repo), nil
}

// namedSubject describes a subject that is a name: the name, the uri of the
// repository it is or is in, and the name's digest.
func namedSubject(name, repository string) *ResourceDescriptor {
	return &ResourceDescriptor{
		Name:   name,
		Uri:    RepositoryURIScheme + "://" + repository,
		Digest: map[string]string{DigestSHA256: NameDigest(name)},
	}
}

// NameDigest is the sha256 of a subject's name, in hex: the digest of a
// subject that is a name and no content.
func NameDigest(name string) string {
	sum := sha256.Sum256([]byte(name))
	return hex.EncodeToString(sum[:])
}
