// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// M37's done-when, as the processes run it: a real daemon and the real CLI, built from this checkout, signed in
// to an instance that runs no voice server. The daemon hears it from HELLO and says it; a join is refused by
// the daemon, exit 4, before the instance is asked; a voice channel is listed with its call off; and its text
// is there to send to and read. The server side, the binary binding nothing, is
// TestAServerWithoutVoiceBindsNothingSaysSoAndForgetsTheLastRunsCalls.
func TestAnInstanceWithoutVoiceIsSaidAndRefusedByTheRealClient(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the client and starts a real daemon")
	}
	if runtime.GOOS != "linux" {
		t.Skip("starts a daemon outside any service manager, which only Linux runs without a session")
	}
	// The harness's gateway has no voice server, as norite-server's has none with [voice] off.
	f := newGuildFixture(t)
	require.False(t, f.api.gateway.Features().Voice)
	instance := serveGateway(t, f.api.handler)
	lounge := (&voiceFixture{guildFixture: f}).createChannel(t, map[string]any{"name": "lounge", "type": 2})

	c := newClientHome(t, buildClient(t), instance)
	c.norite(t, "login", "--instance", instance, "--email", "owner@example.com", "--device-name", "voice-off")
	c.startDaemon(t)

	st := c.waitStatus(t, "the instance to say it runs no voice server", func(st voiceStatus) bool {
		return st.InstanceVoice == "off"
	})
	assert.False(t, st.Available)
	assert.Equal(t, "the instance runs no voice server", st.Unavailable)
	assert.Contains(t, c.norite(t, "voice", "status"),
		"This instance runs no voice server: its administrator has turned calls off.\n")

	out, err := c.try("voice", "join", lounge)
	var exit *exec.ExitError
	require.True(t, errors.As(err, &exit), "the join was not refused: %v\n%s", err, out)
	assert.Equal(t, 4, exit.ExitCode(), out)
	assert.Contains(t, out, "the instance runs no voice server")
	st = c.status(t)
	assert.Equal(t, "idle", st.State)
	assert.Empty(t, st.Reason, "the join reached the instance, whose refusal the status keeps")

	listed := c.norite(t, "channel", "list", f.guildID)
	assert.Contains(t, listed, lounge+"  voice (off) lounge\n")

	c.norite(t, "message", "send", lounge, "--content", "the call's chat stays")
	assert.True(t, strings.Contains(c.norite(t, "message", "list", lounge), "the call's chat stays"),
		"the voice channel's text did not keep the message")
}
