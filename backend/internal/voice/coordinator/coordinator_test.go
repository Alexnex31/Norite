// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package coordinator

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Alexnex31/Norite/backend/gatewayproto"
	"github.com/Alexnex31/Norite/backend/internal/dispatch"
	"github.com/Alexnex31/Norite/backend/internal/platform/database"
	"github.com/Alexnex31/Norite/backend/internal/platform/dbtest"
	"github.com/Alexnex31/Norite/backend/internal/platform/events"
	"github.com/Alexnex31/Norite/backend/internal/platform/ratelimit"
	"github.com/Alexnex31/Norite/backend/internal/platform/snowflake"
	"github.com/Alexnex31/Norite/backend/internal/roles"
	"github.com/Alexnex31/Norite/backend/internal/voice"
	"github.com/Alexnex31/Norite/backend/internal/voice/voicetest"
	"github.com/Alexnex31/Norite/backend/migrations"
	"github.com/Alexnex31/Norite/backend/voiceproto"
)

func TestMain(m *testing.M) { dbtest.Main(m) }

type fixture struct {
	c     *Coordinator
	sfu   *recordingSFU
	pool  *pgxpool.Pool
	ctx   context.Context
	ids   *snowflake.Generator
	guild snowflake.ID
	// channel is a voice channel; everyone is the guild's @everyone role.
	channel, everyone snowflake.ID
	owner, member     snowflake.ID
}

// voiceGrant is what @everyone holds here: enough to see, join and speak in the channel.
const voiceGrant = roles.PermViewChannel | roles.PermConnectVoice | roles.PermSpeakVoice

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dsn := dbtest.FreshDatabase(t)
	ctx := t.Context()
	require.NoError(t, database.Migrate(ctx, database.MigrateOptions{
		DatabaseURL: dsn, Source: migrations.FS, SourceDir: ".", LockTimeout: 30 * time.Second,
	}))
	pool, err := database.New(ctx, database.PoolOptions{
		DatabaseURL: dsn, MaxConns: 4, MinConns: 1, ConnectTimeout: 10 * time.Second,
	})
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	ids, err := snowflake.NewGenerator(0)
	require.NoError(t, err)

	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	require.NoError(t, err)
	inner, err := voice.New(voice.Options{Conn: conn, Loopback: true, Version: gatewayproto.DevVersion,
		Logger: zerolog.Nop()})
	require.NoError(t, err)
	t.Cleanup(func() { _ = inner.Close() })
	sfu := &recordingSFU{SFU: inner}

	// No bus: the tests deliver re-checks themselves, so they know when one has been taken.
	c, err := New(Options{Pool: pool, SFU: sfu, IDs: ids, Events: dispatch.NewPublisher(nil, nil),
		RateLimitBackend: ratelimit.MemoryBackend(), Logger: zerolog.Nop()})
	require.NoError(t, err)
	t.Cleanup(c.Close)

	f := &fixture{c: c, sfu: sfu, pool: pool, ctx: ctx, ids: ids}
	f.owner, f.member, f.guild, f.channel, f.everyone = ids.MustNext(), ids.MustNext(), ids.MustNext(),
		ids.MustNext(), ids.MustNext()
	for _, u := range []struct {
		id   snowflake.ID
		name string
	}{{f.owner, "owner"}, {f.member, "member"}} {
		f.exec(t, `INSERT INTO users (id, username, email, display_name, created_at, updated_at)
		           VALUES ($1,$2::text,$2::text||'@example.test',$2::text,now(),now())`, int64(u.id), u.name)
	}
	f.exec(t, `INSERT INTO guilds (id, name, owner_id, created_at, updated_at) VALUES ($1,'g',$2,now(),now())`,
		int64(f.guild), int64(f.owner))
	f.exec(t, `INSERT INTO channels (id, guild_id, name, type, position, created_at, updated_at)
	           VALUES ($1,$2,'lounge',2,0,now(),now())`, int64(f.channel), int64(f.guild))
	f.exec(t, `INSERT INTO roles (id, guild_id, name, permissions, position, is_default, created_at, updated_at)
	           VALUES ($1,$2,'@everyone',$3,0,true,now(),now())`, int64(f.everyone), int64(f.guild),
		voiceGrant.Int64())
	for _, u := range []snowflake.ID{f.owner, f.member} {
		f.exec(t, `INSERT INTO guild_members (guild_id, user_id, joined_at) VALUES ($1,$2,now())`,
			int64(f.guild), int64(u))
	}
	return f
}

// recordingSFU is the real SFU, keeping each end the coordinator asks of a connection and its reason.
type recordingSFU struct {
	*voice.SFU
	mu     sync.Mutex
	evicts map[snowflake.ID][]string
}

func (s *recordingSFU) EvictConnection(ctx context.Context, conn snowflake.ID, reason string) error {
	s.mu.Lock()
	if s.evicts == nil {
		s.evicts = map[snowflake.ID][]string{}
	}
	s.evicts[conn] = append(s.evicts[conn], reason)
	s.mu.Unlock()
	return s.SFU.EvictConnection(ctx, conn, reason)
}

// endsOf is the reasons each end of conn gave, in the order asked.
func (s *recordingSFU) endsOf(conn snowflake.ID) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.evicts[conn]...)
}

func (f *fixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	_, err := f.pool.Exec(f.ctx, sql, args...)
	require.NoError(t, err)
}

func (f *fixture) offer(t *testing.T) string {
	t.Helper()
	c, err := voicetest.New(voicetest.Options{Slots: 1, Loopback: true})
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sdp, err := c.Offer(ctx)
	require.NoError(t, err)
	return sdp
}

func (f *fixture) join(t *testing.T, user snowflake.ID, session string, sdp string) (string, any) {
	t.Helper()
	ch, no := f.channel.String(), false
	return f.c.Join(f.ctx, user, session, "device-"+session, gatewayproto.VoiceStateUpdate{
		Nonce: "n", ChannelID: &ch, Offer: sdp, SupportsVideo: &no, SelfMute: &no, SelfDeaf: &no,
	})
}

// joinOn joins the fixture's channel as the member, from a session of the device named.
func (f *fixture) joinOn(t *testing.T, session, device, sdp string) (string, any) {
	t.Helper()
	ch, no := f.channel.String(), false
	return f.c.Join(f.ctx, f.member, session, device, gatewayproto.VoiceStateUpdate{
		Nonce: "n", ChannelID: &ch, Offer: sdp, SupportsVideo: &no, SelfMute: &no, SelfDeaf: &no,
	})
}

// update sends the session's update for channel.
func (f *fixture) update(user snowflake.ID, session string, channel snowflake.ID, mute, deaf bool) {
	ch := channel.String()
	f.c.Update(f.ctx, user, session, gatewayproto.VoiceStateUpdate{ChannelID: &ch, SelfMute: &mute, SelfDeaf: &deaf})
}

// selfFlags reads what the session's row says the caller set on themselves.
func (f *fixture) selfFlags(t *testing.T, session string) (mute, deaf bool) {
	t.Helper()
	require.NoError(t, f.pool.QueryRow(f.ctx,
		`SELECT self_mute, self_deaf FROM voice_states WHERE session_id = $1`, session).Scan(&mute, &deaf))
	return mute, deaf
}

// recheck delivers a re-check of the fixture's guild and waits for it to have run.
func (f *fixture) recheck(t *testing.T) {
	t.Helper()
	payload, err := json.Marshal(dispatch.VoiceRecheck{GuildID: f.guild})
	require.NoError(t, err)
	f.c.onRecheck(payload)
	require.Eventually(t, func() bool {
		f.c.mu.Lock()
		defer f.c.mu.Unlock()
		return f.c.rechecks[f.guild] == nil
	}, 10*time.Second, 5*time.Millisecond)
}

func (f *fixture) rows(t *testing.T) int {
	t.Helper()
	var n int
	require.NoError(t, f.pool.QueryRow(f.ctx, `SELECT count(*) FROM voice_states`).Scan(&n))
	return n
}

// A permission change committed after a join was authorized, and before it was provisioned, is seen by the
// re-check it publishes: the join is registered before it is authorized, and the re-check's cutoff refuses
// the provision. Staged with a hook between the two, never raced.
func TestARecheckLandingMidJoinRefusesTheProvision(t *testing.T) {
	f := newFixture(t)
	sdp := f.offer(t)

	authorized, release := make(chan struct{}), make(chan struct{})
	beforeProvision = func() {
		close(authorized)
		<-release
	}
	t.Cleanup(func() { beforeProvision = nil })

	type reply struct {
		event   string
		payload any
	}
	done := make(chan reply, 1)
	go func() {
		event, payload := f.join(t, f.member, "s1", sdp)
		done <- reply{event, payload}
	}()
	<-authorized

	f.exec(t, `UPDATE roles SET permissions = $1 WHERE id = $2`,
		(voiceGrant &^ roles.PermConnectVoice).Int64(), int64(f.everyone))
	f.recheck(t)
	close(release)

	r := <-done
	require.Equal(t, gatewayproto.EventVoiceJoinRefused, r.event, "%+v", r.payload)
	assert.Equal(t, gatewayproto.VoiceForbidden, r.payload.(gatewayproto.VoiceJoinRefused).Code)
	assert.Zero(t, f.rows(t), "a refused join left a voice state")
}

// An Instance Admin who is not a member passes the channel's authorization on layer 1 and is refused the
// call, as the re-check would evict them: a call is not an act rule 14 records.
func TestAnInstanceAdminWhoIsNoMemberIsRefusedTheCall(t *testing.T) {
	f := newFixture(t)
	admin := f.ids.MustNext()
	f.exec(t, `INSERT INTO users (id, username, email, display_name, created_at, updated_at)
	           VALUES ($1,'admin','admin@example.test','admin',now(),now())`, int64(admin))
	f.exec(t, `INSERT INTO instance_admins (user_id) VALUES ($1)`, int64(admin))
	event, payload := f.join(t, admin, "s1", f.offer(t))
	require.Equal(t, gatewayproto.EventVoiceJoinRefused, event, "%+v", payload)
	assert.Equal(t, gatewayproto.VoiceForbidden, payload.(gatewayproto.VoiceJoinRefused).Code)
}

// A session's end and a join still under way: the join ends what it provisioned rather than leave a call
// nobody holds.
func TestASessionEndedMidJoinLeavesNoCall(t *testing.T) {
	f := newFixture(t)
	sdp := f.offer(t)
	authorized, release := make(chan struct{}), make(chan struct{})
	beforeProvision = func() {
		close(authorized)
		<-release
	}
	t.Cleanup(func() { beforeProvision = nil })
	done := make(chan string, 1)
	go func() {
		event, _ := f.join(t, f.member, "s1", sdp)
		done <- event
	}()
	<-authorized
	f.c.Ended(f.member, "s1")
	close(release)
	assert.Equal(t, gatewayproto.EventVoiceJoinRefused, <-done)
	require.Eventually(t, func() bool { return f.rows(t) == 0 }, 5*time.Second, 10*time.Millisecond)
	f.c.mu.Lock()
	defer f.c.mu.Unlock()
	assert.Empty(t, f.c.calls)
	f.assertNoBooksLocked(t)
}

// assertNoBooksLocked asserts that no index of the coordinator's still holds a call, with its lock held: a
// call forgotten in one is a guild re-checked for nothing, a close or a replacing that finds a call gone.
func (f *fixture) assertNoBooksLocked(t *testing.T) {
	t.Helper()
	assert.Empty(t, f.c.inGuild, "the guild still counts a call this process does not hold")
	assert.Empty(t, f.c.byConn, "a connection still names a call this process does not hold")
	assert.Empty(t, f.c.onDevice, "a device still names a call this process does not hold")
}

// A re-check of a guild with no call here reads nothing, and re-checks of a guild coalesce.
func TestRechecksOfAGuildCoalesce(t *testing.T) {
	f := newFixture(t)
	payload, err := json.Marshal(dispatch.VoiceRecheck{GuildID: f.guild})
	require.NoError(t, err)
	f.c.onRecheck(payload)
	f.c.mu.Lock()
	assert.Empty(t, f.c.rechecks, "a guild with no call here was re-checked")
	f.c.mu.Unlock()

	event, payloadJoin := f.join(t, f.member, "s1", f.offer(t))
	require.Equal(t, gatewayproto.EventVoiceServerUpdate, event, "%+v", payloadJoin)
	f.c.mu.Lock()
	f.c.rechecks[f.guild] = &recheckState{} // one running
	f.c.mu.Unlock()
	for range 50 {
		f.c.onRecheck(payload)
	}
	f.c.mu.Lock()
	st := f.c.rechecks[f.guild]
	f.c.mu.Unlock()
	assert.True(t, st.again, "a re-check arriving while one runs is not kept for after it")
}

// Two joins that both read one place left under user_limit cannot both take it: the row is written under
// the channel's lock, and counted again there. Both are held after the first count, then let go together.
func TestTwoJoinsRacingForTheLastPlaceGetOne(t *testing.T) {
	f := newFixture(t)
	f.exec(t, `UPDATE channels SET user_limit = 1 WHERE id = $1`, int64(f.channel))
	offers := []string{f.offer(t), f.offer(t)}

	held, release := make(chan struct{}, 2), make(chan struct{})
	beforeProvision = func() {
		held <- struct{}{}
		<-release
	}
	t.Cleanup(func() { beforeProvision = nil })
	events := make(chan string, 2)
	for i, user := range []snowflake.ID{f.owner, f.member} {
		go func() {
			event, _ := f.join(t, user, "s"+string(rune('a'+i)), offers[i])
			events <- event
		}()
	}
	<-held
	<-held
	close(release)
	got := []string{<-events, <-events}
	assert.ElementsMatch(t, []string{gatewayproto.EventVoiceServerUpdate, gatewayproto.EventVoiceJoinRefused}, got)
	assert.Equal(t, 1, f.rows(t))
}

// A SPEAK removed while a join is provisioned is seen by a re-check that has no row to write yet: the join
// asks for another once it is established, which writes suppress (M33's /code-review). Staged with the hook.
func TestASpeakLostMidJoinReachesTheCall(t *testing.T) {
	f := newFixture(t)
	sdp := f.offer(t)
	authorized, release := make(chan struct{}), make(chan struct{})
	beforeProvision = func() {
		close(authorized)
		<-release
	}
	t.Cleanup(func() { beforeProvision = nil })
	done := make(chan string, 1)
	go func() {
		event, _ := f.join(t, f.member, "s1", sdp)
		done <- event
	}()
	<-authorized
	f.exec(t, `UPDATE roles SET permissions = $1 WHERE id = $2`,
		(voiceGrant &^ roles.PermSpeakVoice).Int64(), int64(f.everyone))
	f.recheck(t)
	close(release)
	require.Equal(t, gatewayproto.EventVoiceServerUpdate, <-done)
	require.Eventually(t, func() bool {
		var suppress bool
		err := f.pool.QueryRow(f.ctx, `SELECT suppress FROM voice_states WHERE user_id = $1`,
			int64(f.member)).Scan(&suppress)
		return err == nil && suppress
	}, 10*time.Second, 10*time.Millisecond, "a SPEAK removed mid-join never reached the call's row")
}

// The device's newest join wins: an older one that reaches its replacing after a newer one has
// established ends nothing of it, and is refused (M33's /code-review).
func TestAnOlderJoinOfTheDeviceEndsNothingOfANewerOne(t *testing.T) {
	f := newFixture(t)
	older, newer := f.offer(t), f.offer(t)
	held, release := make(chan struct{}), make(chan struct{})
	// The first join is held, and the second passes: a sync.Once would hold the second until the first
	// returned.
	var first atomic.Bool
	beforeReplace = func() {
		if first.CompareAndSwap(false, true) {
			close(held)
			<-release
		}
	}
	t.Cleanup(func() { beforeReplace = nil })
	join := func(session, sdp string) string {
		event, _ := f.joinOn(t, session, "one-device", sdp)
		return event
	}
	old := make(chan string, 1)
	go func() { old <- join("old", older) }()
	<-held
	require.Equal(t, gatewayproto.EventVoiceServerUpdate, join("new", newer))
	close(release)
	assert.Equal(t, gatewayproto.EventVoiceJoinRefused, <-old, "the replaced join established a call")
	require.Eventually(t, func() bool { return f.rows(t) == 1 }, 5*time.Second, 10*time.Millisecond)
	f.c.mu.Lock()
	defer f.c.mu.Unlock()
	assert.NotContains(t, f.c.calls, "old")
	assert.Contains(t, f.c.calls, "new")
}

// A join of the device's past its replacing when a newer one comes is canceled by it, and never
// establishes (M33's /code-review).
func TestAJoinUnderWayOnAnotherSessionOfTheDeviceIsReplaced(t *testing.T) {
	f := newFixture(t)
	older, newer := f.offer(t), f.offer(t)
	held, release := make(chan struct{}), make(chan struct{})
	// The first join is held, and the second passes: a sync.Once would hold the second until the first
	// returned.
	var first atomic.Bool
	beforeProvision = func() {
		if first.CompareAndSwap(false, true) {
			close(held)
			<-release
		}
	}
	t.Cleanup(func() { beforeProvision = nil })
	join := func(session, sdp string) string {
		event, _ := f.joinOn(t, session, "one-device", sdp)
		return event
	}
	old := make(chan string, 1)
	go func() { old <- join("old", older) }()
	<-held
	require.Equal(t, gatewayproto.EventVoiceServerUpdate, join("new", newer))
	close(release)
	assert.Equal(t, gatewayproto.EventVoiceJoinRefused, <-old, "the replaced join established a call")
	require.Eventually(t, func() bool { return f.rows(t) == 1 }, 5*time.Second, 10*time.Millisecond)
	f.c.mu.Lock()
	defer f.c.mu.Unlock()
	assert.NotContains(t, f.c.calls, "old")
	assert.Contains(t, f.c.calls, "new")
}

// A session joining again ends the call it holds once, saying nothing, as a leave does. Its own call was
// also read back from its row and ended a second time, saying it was replaced, and the two ends raced to
// tell the client why (Phase E's /code-review).
func TestASessionJoiningAgainEndsItsCallOnce(t *testing.T) {
	f := newFixture(t)
	event, payload := f.join(t, f.member, "s1", f.offer(t))
	require.Equal(t, gatewayproto.EventVoiceServerUpdate, event, "%+v", payload)
	first := payload.(gatewayproto.VoiceServer).ConnectionID
	event, payload = f.join(t, f.member, "s1", f.offer(t))
	require.Equal(t, gatewayproto.EventVoiceServerUpdate, event, "%+v", payload)
	conn, err := snowflake.Parse(first)
	require.NoError(t, err)
	assert.Equal(t, []string{""}, f.sfu.endsOf(conn), "the session's previous call was not ended once, saying nothing")
	assert.Equal(t, 1, f.rows(t))
}

// heldCall is the session's established call, read under the coordinator's lock.
func (f *fixture) heldCall(session string) *call {
	f.c.mu.Lock()
	defer f.c.mu.Unlock()
	return f.c.calls[session]
}

// A join that finds a newer call of its device's on another replica is refused, and leaves the call its
// session holds as it was: held, recorded and not ended. It took that call off the books before it looked,
// and then refused, so the call was never ended and its row stayed listed until the next start (Phase E's
// /code-review). The other replica's call is a row written while the join is held before its replacing.
func TestAJoinReplacedElsewhereLeavesItsSessionsCall(t *testing.T) {
	f := newFixture(t)
	event, payload := f.join(t, f.member, "s1", f.offer(t))
	require.Equal(t, gatewayproto.EventVoiceServerUpdate, event, "%+v", payload)
	held := f.heldCall("s1")
	require.NotNil(t, held)
	sdp := f.offer(t)
	beforeReplace = func() {
		f.exec(t, `INSERT INTO voice_states (connection_id, guild_id, channel_id, user_id, session_id, device_id)
		           VALUES ($1,$2,$3,$4,'elsewhere','device-s1')`, int64(f.ids.MustNext()), int64(f.guild),
			int64(f.channel), int64(f.member))
	}
	t.Cleanup(func() { beforeReplace = nil })
	event, payload = f.join(t, f.member, "s1", sdp)
	require.Equal(t, gatewayproto.EventVoiceJoinRefused, event, "%+v", payload)
	assert.Equal(t, gatewayproto.VoiceUnavailable, payload.(gatewayproto.VoiceJoinRefused).Code)
	assert.Same(t, held, f.heldCall("s1"), "the refused join took its session's call off the books")
	assert.Empty(t, f.sfu.endsOf(held.conn), "the refused join ended its session's call")
	assert.Equal(t, 2, f.rows(t))
}

// A join that cannot read its device's calls is refused before it ends or cancels anything: going on would
// leave an older call up beside the new one, or end a newer one on another replica. The read fails on a
// context canceled while the join is held before its replacing.
func TestAJoinThatCannotReadItsDevicesCallsEndsNothing(t *testing.T) {
	f := newFixture(t)
	event, payload := f.join(t, f.member, "s1", f.offer(t))
	require.Equal(t, gatewayproto.EventVoiceServerUpdate, event, "%+v", payload)
	held := f.heldCall("s1")
	require.NotNil(t, held)
	sdp := f.offer(t)
	ctx, cancel := context.WithCancel(f.ctx)
	defer cancel()
	beforeReplace = cancel
	t.Cleanup(func() { beforeReplace = nil })
	ch, no := f.channel.String(), false
	event, payload = f.c.Join(ctx, f.member, "s1", "device-s1", gatewayproto.VoiceStateUpdate{
		Nonce: "n", ChannelID: &ch, Offer: sdp, SupportsVideo: &no, SelfMute: &no, SelfDeaf: &no})
	require.Equal(t, gatewayproto.EventVoiceJoinRefused, event, "%+v", payload)
	assert.Equal(t, gatewayproto.VoiceUnavailable, payload.(gatewayproto.VoiceJoinRefused).Code)
	assert.Same(t, held, f.heldCall("s1"), "the refused join took its session's call off the books")
	assert.Empty(t, f.sfu.endsOf(held.conn), "the refused join ended its session's call")
	assert.Equal(t, 1, f.rows(t))
}

// An older join of the device's that reaches its replacing while a newer one is under way, with no row yet
// for the read of the device's calls to find, ends nothing of it and is refused: what this process holds
// answers what the database cannot yet. The older join is held before its replacing, the newer before its
// provision, past its own replacing.
func TestAnOlderJoinEndsNothingOfANewerOneUnderWay(t *testing.T) {
	f := newFixture(t)
	older, newer := f.offer(t), f.offer(t)
	heldOld, releaseOld := make(chan struct{}), make(chan struct{})
	heldNew, releaseNew := make(chan struct{}), make(chan struct{})
	var first atomic.Bool
	beforeReplace = func() {
		if first.CompareAndSwap(false, true) {
			close(heldOld)
			<-releaseOld
		}
	}
	var firstProvision atomic.Bool
	beforeProvision = func() {
		if firstProvision.CompareAndSwap(false, true) {
			close(heldNew)
			<-releaseNew
		}
	}
	t.Cleanup(func() { beforeReplace, beforeProvision = nil, nil })
	join := func(session, sdp string) string {
		event, _ := f.joinOn(t, session, "one-device", sdp)
		return event
	}
	old, fresh := make(chan string, 1), make(chan string, 1)
	go func() { old <- join("old", older) }()
	<-heldOld
	go func() { fresh <- join("new", newer) }()
	<-heldNew
	close(releaseOld)
	assert.Equal(t, gatewayproto.EventVoiceJoinRefused, <-old, "the older join established a call")
	close(releaseNew)
	assert.Equal(t, gatewayproto.EventVoiceServerUpdate, <-fresh, "the older join ended the newer one")
	assert.Equal(t, 1, f.rows(t))
}

// An older join of the device's that establishes between a newer join's read of the device's rows and its
// replacing is ended by it: its row was not there to read, and it is no longer a join to cancel, so only
// the books this process holds can find it (Phase E's second /code-review). The older join is held before
// its provision, past its own replacing, and the newer one between its read and its lock.
func TestAnOlderJoinEstablishingDuringANewerOnesReplacingIsEnded(t *testing.T) {
	f := newFixture(t)
	older, newer := f.offer(t), f.offer(t)
	heldOld, releaseOld := make(chan struct{}), make(chan struct{})
	heldNew, releaseNew := make(chan struct{}), make(chan struct{})
	var first atomic.Bool
	beforeProvision = func() {
		if first.CompareAndSwap(false, true) {
			close(heldOld)
			<-releaseOld
		}
	}
	t.Cleanup(func() { beforeProvision, afterDeviceRead = nil, nil })
	type reply struct {
		event   string
		payload any
	}
	join := func(session, sdp string) reply {
		event, payload := f.joinOn(t, session, "one-device", sdp)
		return reply{event, payload}
	}
	old, fresh := make(chan reply, 1), make(chan reply, 1)
	go func() { old <- join("old", older) }()
	<-heldOld
	afterDeviceRead = func() {
		close(heldNew)
		<-releaseNew
	}
	go func() { fresh <- join("new", newer) }()
	<-heldNew
	close(releaseOld)
	r := <-old
	require.Equal(t, gatewayproto.EventVoiceServerUpdate, r.event, "%+v", r.payload)
	oldConn, err := snowflake.Parse(r.payload.(gatewayproto.VoiceServer).ConnectionID)
	require.NoError(t, err)
	close(releaseNew)
	r = <-fresh
	require.Equal(t, gatewayproto.EventVoiceServerUpdate, r.event, "%+v", r.payload)
	assert.Equal(t, []string{endedReplaced}, f.sfu.endsOf(oldConn), "the older call was not ended as replaced")
	assert.Equal(t, 1, f.rows(t), "the device holds two calls")
	assert.Nil(t, f.heldCall("old"))
	assert.NotNil(t, f.heldCall("new"))
}

// A row of the device's that no call this process holds still stands for, here one left by an end whose
// delete failed, is ended by the next join and goes, the joining session's own included: it was skipped by
// its session, and stayed listed until the next start (Phase E's second /code-review).
func TestAJoinEndsARowItsCallOutlived(t *testing.T) {
	f := newFixture(t)
	stale := f.ids.MustNext()
	f.exec(t, `INSERT INTO voice_states (connection_id, guild_id, channel_id, user_id, session_id, device_id)
	           VALUES ($1,$2,$3,$4,'s1','device-s1')`, int64(stale), int64(f.guild), int64(f.channel), int64(f.member))
	event, payload := f.join(t, f.member, "s1", f.offer(t))
	require.Equal(t, gatewayproto.EventVoiceServerUpdate, event, "%+v", payload)
	assert.Equal(t, []string{endedReplaced}, f.sfu.endsOf(stale))
	var n int
	require.NoError(t, f.pool.QueryRow(f.ctx, `SELECT count(*) FROM voice_states WHERE connection_id = $1`,
		int64(stale)).Scan(&n))
	assert.Zero(t, n, "the stale row stayed")
}

// An older join of the device's that has recorded its row and not yet established is ended by a newer one
// before the newer one provisions, as its row says, not only canceled to end itself later: until it does,
// its connection counts against the account's place in the room, which a third machine of the account then
// finds full (Phase E's third /code-review). The older join is held between its record and its
// establishing.
func TestARecordedOlderJoinIsEndedBeforeTheNewerProvisions(t *testing.T) {
	f := newFixture(t)
	held, release := make(chan struct{}), make(chan struct{})
	var first atomic.Bool
	beforeEstablish = func() {
		if first.CompareAndSwap(false, true) {
			close(held)
			<-release
		}
	}
	t.Cleanup(func() { beforeEstablish = nil })
	old := make(chan string, 1)
	sdp := f.offer(t)
	go func() {
		event, _ := f.joinOn(t, "old", "one-device", sdp)
		old <- event
	}()
	<-held
	f.c.mu.Lock()
	oldConn := f.c.joining["old"].conn
	f.c.mu.Unlock()
	event, payload := f.joinOn(t, "new", "one-device", f.offer(t))
	require.Equal(t, gatewayproto.EventVoiceServerUpdate, event, "%+v", payload)
	assert.Equal(t, []string{endedReplaced}, f.sfu.endsOf(oldConn),
		"the older join's connection was not ended before the newer one provisioned")
	close(release)
	assert.Equal(t, gatewayproto.EventVoiceJoinRefused, <-old)
	require.Eventually(t, func() bool { return f.rows(t) == 1 }, 5*time.Second, 10*time.Millisecond)
}

// A connection the SFU closes while its join is still under way ends the join, which removes what it
// recorded rather than leave a call nobody holds. Staged with the join held before its provision.
func TestAConnectionClosedMidJoinLeavesNoCall(t *testing.T) {
	f := newFixture(t)
	sdp := f.offer(t)
	held, release := make(chan struct{}), make(chan struct{})
	beforeProvision = func() {
		close(held)
		<-release
	}
	t.Cleanup(func() { beforeProvision = nil })
	done := make(chan string, 1)
	go func() {
		event, _ := f.join(t, f.member, "s1", sdp)
		done <- event
	}()
	<-held
	f.c.mu.Lock()
	conn := f.c.joining["s1"].conn
	f.c.mu.Unlock()
	f.c.ConnectionClosed(conn)
	close(release)
	assert.Equal(t, gatewayproto.EventVoiceJoinRefused, <-done)
	require.Eventually(t, func() bool { return f.rows(t) == 0 }, 5*time.Second, 10*time.Millisecond)
	f.c.mu.Lock()
	defer f.c.mu.Unlock()
	assert.Empty(t, f.c.calls)
	assert.Empty(t, f.c.joining)
	f.assertNoBooksLocked(t)
}

// A full channel is refused before the join's budget is charged: somebody retrying until a place frees is
// never rate limited out of it (M33's /code-review).
func TestAFullChannelSpendsNoBudget(t *testing.T) {
	f := newFixture(t)
	f.exec(t, `UPDATE channels SET user_limit = 1 WHERE id = $1`, int64(f.channel))
	event, _ := f.join(t, f.owner, "owner", f.offer(t))
	require.Equal(t, gatewayproto.EventVoiceServerUpdate, event)
	sdp := f.offer(t)
	for i := range 12 {
		event, payload := f.join(t, f.member, "member", sdp)
		require.Equal(t, gatewayproto.EventVoiceJoinRefused, event)
		require.Equal(t, gatewayproto.VoiceFull, payload.(gatewayproto.VoiceJoinRefused).Code, "retry %d", i)
	}
}

// A call holds no more than the SFU's room whatever the channel says (M36a): every listener receives on
// one slot fewer than the room, so a 21st caller would go unheard by somebody. A channel with no limit and
// one stored at 99 before M36a both refuse the account past it, and take it once a place frees.
func TestACallHoldsNoMoreThanTheRoom(t *testing.T) {
	for name, limit := range map[string]any{"no limit": nil, "a limit stored past the room": 99} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.exec(t, `UPDATE channels SET user_limit = $2 WHERE id = $1`, int64(f.channel), limit)
			// The room's other callers, as rows: what the count reads.
			for i := range voiceproto.MaxRoom {
				u := f.ids.MustNext()
				f.exec(t, `INSERT INTO users (id, username, email, display_name, created_at, updated_at)
				           VALUES ($1,$2::text,$2::text||'@example.test',$2::text,now(),now())`, int64(u),
					fmt.Sprintf("caller%d", i))
				f.exec(t, `INSERT INTO voice_states (connection_id, guild_id, channel_id, user_id, session_id,
				           device_id) VALUES ($1,$2,$3,$4,$5,$5)`, int64(f.ids.MustNext()), int64(f.guild),
					int64(f.channel), int64(u), fmt.Sprintf("s%d", i))
			}
			event, payload := f.join(t, f.member, "member", f.offer(t))
			require.Equal(t, gatewayproto.EventVoiceJoinRefused, event)
			require.Equal(t, gatewayproto.VoiceFull, payload.(gatewayproto.VoiceJoinRefused).Code)
			f.exec(t, `DELETE FROM voice_states WHERE session_id = 's0'`)
			event, payload = f.join(t, f.member, "member", f.offer(t))
			require.Equal(t, gatewayproto.EventVoiceServerUpdate, event, "%+v", payload)
		})
	}
}

// A connection the SFU closed by itself ends its call: the row and the channel's view go then, not when
// the session does (M33's /code-review). The client here never connects, and the SFU gives up on it.
func TestAConnectionTheSFUClosesEndsItsCall(t *testing.T) {
	f := newFixture(t)
	event, payload := f.join(t, f.member, "s1", f.offer(t))
	require.Equal(t, gatewayproto.EventVoiceServerUpdate, event, "%+v", payload)
	conn, err := snowflake.Parse(payload.(gatewayproto.VoiceServer).ConnectionID)
	require.NoError(t, err)
	require.Equal(t, 1, f.rows(t))
	f.c.ConnectionClosed(conn)
	require.Eventually(t, func() bool { return f.rows(t) == 0 }, 5*time.Second, 10*time.Millisecond)
	f.c.mu.Lock()
	defer f.c.mu.Unlock()
	assert.Empty(t, f.c.calls)
	f.assertNoBooksLocked(t)
}

// An update reaches the call its own session holds and nothing else: another session's update, one for
// another channel, and one from another account change nothing (M34).
func TestAnUpdateReachesOnlyItsSessionsCall(t *testing.T) {
	f := newFixture(t)
	event, _ := f.join(t, f.member, "a", f.offer(t))
	require.Equal(t, gatewayproto.EventVoiceServerUpdate, event)
	event, _ = f.join(t, f.owner, "b", f.offer(t))
	require.Equal(t, gatewayproto.EventVoiceServerUpdate, event)

	f.update(f.member, "b", f.channel, true, true)
	f.update(f.owner, "a", f.channel, true, true)
	f.update(f.member, "a", f.ids.MustNext(), true, true)
	for _, session := range []string{"a", "b"} {
		mute, deaf := f.selfFlags(t, session)
		assert.False(t, mute, session)
		assert.False(t, deaf, session)
	}

	f.update(f.member, "a", f.channel, true, false)
	mute, deaf := f.selfFlags(t, "a")
	assert.True(t, mute)
	assert.False(t, deaf)
	mute, _ = f.selfFlags(t, "b")
	assert.False(t, mute, "another session's call changed")
}

// heldBus records what is published, in order, and holds the first publish once hold is set, until
// released.
type heldBus struct {
	hold     atomic.Bool
	held     chan struct{}
	release  chan struct{}
	mu       chan struct{}
	payloads [][]byte
}

func newHeldBus() *heldBus {
	b := &heldBus{held: make(chan struct{}), release: make(chan struct{}), mu: make(chan struct{}, 1)}
	b.mu <- struct{}{}
	return b
}

func (b *heldBus) Publish(_ context.Context, _ string, payload []byte) error {
	if b.hold.CompareAndSwap(true, false) {
		close(b.held)
		<-b.release
	}
	<-b.mu
	b.payloads = append(b.payloads, append([]byte(nil), payload...))
	b.mu <- struct{}{}
	return nil
}

func (b *heldBus) Subscribe(string, func([]byte)) (events.Subscription, error) { return nil, nil }
func (b *heldBus) Close() error                                                { return nil }

func (b *heldBus) selfMutes(t *testing.T) []bool {
	t.Helper()
	<-b.mu
	defer func() { b.mu <- struct{}{} }()
	var out []bool
	for _, p := range b.payloads {
		var ev struct {
			Type string `json:"type"`
			Data struct {
				SelfMute bool `json:"self_mute"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(p, &ev))
		if ev.Type == gatewayproto.EventVoiceStateUpdate {
			out = append(out, ev.Data.SelfMute)
		}
	}
	return out
}

// Two writes of one call's row publish in the order they committed, so the channel's viewers end on the
// newer (M34's /code-review): each event carries the whole row. Staged: the first write's publish is held,
// and the second, committing behind it, must not publish first.
func TestWritesOfACallsRowPublishInTheOrderTheyCommitted(t *testing.T) {
	f := newFixture(t)
	event, _ := f.join(t, f.member, "a", f.offer(t))
	require.Equal(t, gatewayproto.EventVoiceServerUpdate, event)
	bus := newHeldBus()
	f.c.opts.Events = dispatch.NewPublisher(bus, nil)
	bus.hold.Store(true)
	first := make(chan struct{})
	go func() {
		defer close(first)
		f.update(f.member, "a", f.channel, true, false)
	}()
	select {
	case <-bus.held:
	case <-time.After(10 * time.Second):
		t.Fatal("the first update never published")
	}
	second := make(chan struct{})
	go func() {
		defer close(second)
		f.update(f.member, "a", f.channel, false, false)
	}()
	time.Sleep(300 * time.Millisecond)
	close(bus.release)
	for _, done := range []chan struct{}{first, second} {
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("an update never returned")
		}
	}
	assert.Equal(t, []bool{true, false}, bus.selfMutes(t), "the viewers were left on the older row")
	mute, _ := f.selfFlags(t, "a")
	assert.False(t, mute)
}

// A call's row lock is its own. Holding it, as a join does across its wait for a busy channel's advisory
// lock, holds up no other call's: a stripe of 64 made connection 65's leave wait on connection 1's join
// (M34's second /code-review). One call's writers still wait for each other, and a lock nobody holds or
// waits for is not kept.
func TestARowLockHoldsUpNoOtherCall(t *testing.T) {
	c := &Coordinator{}
	held, release, first := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(first)
		c.rowLock(1, func() {
			close(held)
			<-release
		})
	}()
	<-held
	other := make(chan struct{})
	go c.rowLock(65, func() { close(other) })
	select {
	case <-other:
	case <-time.After(5 * time.Second):
		t.Fatal("another call's row waited on this one's")
	}
	same := make(chan struct{})
	go c.rowLock(1, func() { close(same) })
	select {
	case <-same:
		t.Fatal("two writers of one row ran at once")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	for _, ch := range []chan struct{}{same, first} {
		select {
		case <-ch:
		case <-time.After(5 * time.Second):
			t.Fatal("the row's second writer never ran")
		}
	}
	require.Eventually(t, func() bool {
		c.rowsMu.Lock()
		defer c.rowsMu.Unlock()
		return len(c.rows) == 0
	}, 5*time.Second, time.Millisecond, "locks nobody holds were kept")
}
