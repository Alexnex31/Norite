// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package guilds

import "github.com/Alexnex31/Norite/backend/internal/instance"

// MatchmakingHasVoice is whether a public matchmaking channel gets its voice half
// (public_channels.voice_channel_id, docs/architecture.md §2): on an instance without voice the pair is its
// text half alone, voice_channel_id NULL, and nothing is created that no call could use (M37). M66 builds
// the pair and calls this when it creates one, with the gateway's features (gateway.Server.Features), so
// the pair and HELLO cannot disagree.
func MatchmakingHasVoice(f instance.Features) bool {
	return f.Voice
}
