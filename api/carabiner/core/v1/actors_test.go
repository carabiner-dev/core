// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import "testing"

func TestActorHandleAndIdentity(t *testing.T) {
	t.Parallel()
	const login = "puerco"
	for name, tc := range map[string]struct {
		actor      *Actor
		handle     string
		identified bool
	}{
		"an account of a system":   {&Actor{System: otherSystem, Id: "1234", Username: login}, login + "@" + otherSystem, true},
		"a login the source added": {&Actor{System: otherSystem, Username: login, Email: "p@example.com"}, login + "@" + otherSystem, false},
		"no system":                {&Actor{Id: "1234", Username: login}, login, false},
		"a name and an email":      {&Actor{System: otherSystem, Name: "Puerco", Email: "p@example.com"}, "", false},
		"an id without a username": {&Actor{System: otherSystem, Id: "1234"}, "", true},
		"nobody":                   {nil, "", false},
	} {
		if got := tc.actor.Handle(); got != tc.handle {
			t.Errorf("%s: Handle() = %q, want %q", name, got, tc.handle)
		}
		if got := tc.actor.Identified(); got != tc.identified {
			t.Errorf("%s: Identified() = %v, want %v", name, got, tc.identified)
		}
	}
}
