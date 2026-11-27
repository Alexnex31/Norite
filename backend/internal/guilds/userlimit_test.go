// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package guilds

import (
	"reflect"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Alexnex31/Norite/backend/voiceproto"
)

// A channel's user_limit is bounded by the SFU's room (M36a), which the coordinator enforces whatever the
// channel says: a limit the API accepts past it would promise places nobody can take. The tag is a literal,
// so this holds it to the constant.
func TestUserLimitIsBoundedByTheRoom(t *testing.T) {
	want := "omitempty,min=0,max=" + strconv.Itoa(voiceproto.MaxRoom)
	for _, v := range []any{createChannelRequest{}, updateChannelRequest{}} {
		f, ok := reflect.TypeOf(v).FieldByName("UserLimit")
		require.True(t, ok)
		require.Equal(t, want, f.Tag.Get("validate"), "%T", v)
	}
}
