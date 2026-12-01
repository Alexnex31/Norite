// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package verbs

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Alexnex31/Norite/backend/apicontract"
	"github.com/Alexnex31/Norite/cli/internal/daemonclient"
	"github.com/Alexnex31/Norite/daemon/ipc"
)

// On an instance that said it runs no voice server, a voice channel is listed and says its call is off
// (M37's D13): a moderator still sees in text what they can rename or delete, and its text is still there.
// Nothing is claimed before the instance has said, and --json is unchanged.
func TestAVoiceChannelSaysItsCallIsOffWhereTheInstanceRunsNoVoice(t *testing.T) {
	f := newFake(t).On("listGuildChannels", ok([]apicontract.Channel{
		apiChannel("20", "10", "general", 0), apiChannel("21", "10", "lounge", 2)}))
	run := func(features []string, argv ...string) ran {
		ready := ipc.Ready{Standing: ipc.StandingSignedIn, Guilds: []ipc.GuildSummary{}, Features: features,
			Account: &ipc.Account{InstanceURL: "https://chat.example.com", UserID: "1", Username: "alice"}}
		return runWith(t, func(context.Context) (daemonclient.Caller, func(), error) {
			return f.Attach(ready, false), func() {}, nil
		}, "", argv...)
	}

	off := run([]string{}, "channel", "list", "10")
	require.NoError(t, off.err)
	assert.Contains(t, off.out, "21  voice (off) lounge\n")
	assert.Contains(t, off.out, "20  text        general\n")

	for _, features := range [][]string{nil, {ipc.FeatureVoice}} {
		r := run(features, "channel", "list", "10")
		require.NoError(t, r.err)
		assert.Contains(t, r.out, "21  voice       lounge\n", "features %v", features)
	}

	js := run([]string{}, "--json", "channel", "list", "10")
	require.NoError(t, js.err)
	matchesCLISchema(t, js.out, "channel.schema.json", "channelList")
	var listed []map[string]any
	require.NoError(t, json.Unmarshal([]byte(js.out), &listed))
	assert.Equal(t, "voice", listed[1]["type"])
	assert.NotContains(t, js.out, "(off)")
}
