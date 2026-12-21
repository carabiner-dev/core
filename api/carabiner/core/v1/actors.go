// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

// Handle names the actor as people read it: "<username>@<system>"
// ("puerco@github"). Without a system it is the username alone, and without
// a username it is empty: a name or an email is not a handle.
func (a *Actor) Handle() string {
	if a.GetUsername() == "" {
		return ""
	}
	if a.GetSystem() == "" {
		return a.GetUsername()
	}
	return a.GetUsername() + "@" + a.GetSystem()
}

// Identified reports whether the actor is an account its source system
// vouches for: it says which system and the id the system keeps for it. An
// actor known by a username, a name or an email alone is a claim, as the
// author of a commit is, and is never taken for anyone's account.
func (a *Actor) Identified() bool {
	return a.GetSystem() != "" && a.GetId() != ""
}

// OfPlatform reports whether the actor is, or acts for, a principal of the
// platform: a user or a service account.
func (a *Actor) OfPlatform() bool {
	return a.GetPrincipal() != ""
}
