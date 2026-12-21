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

func TestActorOfPlatform(t *testing.T) {
	t.Parallel()
	const principal = "serviceAccount:carabiner-source@acme.auth.carabiner.dev"
	// The platform acting through a source account has both faces.
	bot := &Actor{System: otherSystem, Id: "99", Username: "binerbot", Type: ActorType_ACTOR_TYPE_BOT, Principal: principal}
	if !bot.OfPlatform() || !bot.Identified() || bot.Handle() != "binerbot@"+otherSystem {
		t.Errorf("bot = %v / %v / %q, want both faces", bot.OfPlatform(), bot.Identified(), bot.Handle())
	}
	// Something done in the platform itself has the principal alone.
	if own := (&Actor{Principal: principal}); !own.OfPlatform() || own.Identified() || own.Handle() != "" {
		t.Errorf("platform actor = %v / %v / %q, want the principal alone", own.OfPlatform(), own.Identified(), own.Handle())
	}
	var nobody *Actor
	if (&Actor{System: otherSystem, Id: "1", Username: "someone"}).OfPlatform() || nobody.OfPlatform() {
		t.Error("an outsider is taken for a principal of the platform")
	}
}
