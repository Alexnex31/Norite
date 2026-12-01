// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package instance holds what this instance runs of its optional parts (M37): one value, built from the
// configuration once, read by everything that tells a client or decides a shape from it, so that two of
// them can never disagree about whether voice is on.
package instance

import "github.com/Alexnex31/Norite/backend/gatewayproto"

// Features is what the instance runs of the parts an operator may turn off.
//
// The gateway builds it from whether it has a voice server (gateway.Server.Features), which is the one
// thing that decides whether a call can be joined, and HELLO says it to every connection. A new member is a
// field here, a constant in gatewayproto, a row in Wire and a value in the HELLO schema's enum.
type Features struct {
	// Voice is whether the instance runs the SFU and TURN, [voice] enabled.
	Voice bool
}

// Wire is the features as HELLO lists them: never nil, so an instance running none says an empty list
// rather than nothing.
func (f Features) Wire() []string {
	out := []string{}
	if f.Voice {
		out = append(out, gatewayproto.FeatureVoice)
	}
	return out
}
