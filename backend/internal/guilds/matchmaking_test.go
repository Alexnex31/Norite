// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package guilds

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Alexnex31/Norite/backend/internal/instance"
)

// A matchmaking pair degrades to its text half on an instance without voice (M37, for M66).
func TestAMatchmakingPairHasVoiceOnlyWhereTheInstanceRunsIt(t *testing.T) {
	assert.True(t, MatchmakingHasVoice(instance.Features{Voice: true}))
	assert.False(t, MatchmakingHasVoice(instance.Features{}))
}
