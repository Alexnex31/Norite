// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"net"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pion/stun/v4"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Alexnex31/Norite/backend/internal/config"
)

// freeVoicePort is a loopback address free on UDP and TCP alike, as TURN's must be.
func freeVoicePort(t *testing.T) string {
	t.Helper()
	for range 20 {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		require.NoError(t, err)
		addr := ln.Addr().String()
		_ = ln.Close()
		if pc, err := net.ListenPacket("udp4", addr); err == nil {
			_ = pc.Close()
			return addr
		}
	}
	t.Fatal("no port free on both")
	return ""
}

func udpFree(addr string) bool {
	pc, err := net.ListenPacket("udp4", addr)
	if err != nil {
		return false
	}
	_ = pc.Close()
	return true
}

// TestVoiceIsUpBeforeTheServerAnswersAndDownAfterItStops: with [voice] on, the media port is held and TURN
// answers a Binding request by the time /healthz answers anything, and on SIGTERM voice is stopped by the
// server rather than by its exit.
func TestVoiceIsUpBeforeTheServerAnswersAndDownAfterItStops(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping container-backed test in -short mode")
	}
	binary := buildServer(t)
	dsn := startPostgres(t)
	addr := reserveLocalAddr(t)
	media, turnAddr := freeVoicePort(t), freeVoicePort(t)

	server := startServer(t, binary, addr, dsn,
		"NORITE_VOICE_ENABLED=true",
		"NORITE_VOICE_MEDIA_LISTEN="+media,
		"NORITE_VOICE_TURN_LISTEN="+turnAddr,
	)
	healthz := "http://" + addr + "/api/v1/healthz"
	waitFor(t, 60*time.Second, "/healthz to answer", func() bool {
		_, _, err := getHealth(healthz)
		return err == nil
	})
	assert.False(t, udpFree(media), "the media port is not held")

	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	target, err := net.ResolveUDPAddr("udp4", turnAddr)
	require.NoError(t, err)
	_, err = conn.WriteTo(stun.MustBuild(stun.TransactionID, stun.BindingRequest).Raw, target)
	require.NoError(t, err)
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, 1500)
	n, _, err := conn.ReadFrom(buf)
	require.NoError(t, err, "TURN did not answer a Binding request; output:\n%s", server.output())
	var msg stun.Message
	require.NoError(t, stun.Decode(buf[:n], &msg))
	assert.Equal(t, stun.BindingSuccess, msg.Type)

	// A stop during migrations is a failed start by design, so the stop waits for ready.
	waitFor(t, 60*time.Second, "/healthz to return 200", func() bool {
		status, _, err := getHealth(healthz)
		return err == nil && status == 200
	})
	require.NoError(t, server.Process.Signal(syscall.SIGTERM))
	select {
	case err := <-server.wait:
		require.NoError(t, err, "output:\n%s", server.output())
	case <-time.After(30 * time.Second):
		t.Fatalf("the server did not stop; output:\n%s", server.output())
	}
	assert.Contains(t, server.output(), "voice stopped", "voice was left to the process's exit")
	assert.True(t, udpFree(media), "the media port is still held")
	assert.True(t, udpFree(turnAddr), "TURN's port is still held")
}

// TestAVoicePortInUseStopsTheStartBeforeMigrating: a voice port in use is a failed start, found before the
// schema is touched, as a taken HTTP port is.
func TestAVoicePortInUseStopsTheStartBeforeMigrating(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping container-backed test in -short mode")
	}
	binary := buildServer(t)
	dsn := startPostgres(t)
	taken, err := net.ListenPacket("udp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = taken.Close() }()

	server := startServer(t, binary, reserveLocalAddr(t), dsn,
		"NORITE_VOICE_ENABLED=true",
		"NORITE_VOICE_MEDIA_LISTEN="+taken.LocalAddr().String(),
		"NORITE_VOICE_TURN_LISTEN="+freeVoicePort(t),
	)
	select {
	case err := <-server.wait:
		require.Error(t, err)
		assert.Contains(t, server.output(), "could not start voice")
	case <-time.After(60 * time.Second):
		t.Fatalf("the server neither failed nor exited; output:\n%s", server.output())
	}
	assert.False(t, schemaMigrationsTableExists(t, dsn), "the schema was migrated by a start that failed")
}

// TestAServerWithoutVoiceBindsNothingSaysSoAndForgetsTheLastRunsCalls is M37's done-when on the binary an
// operator runs: with [voice] off, norite-server binds none of the ports [voice] names, every connection's
// HELLO lists no feature, and a call the previous run recorded is gone before the instance is ready, which
// the sweep did only while voice was on until M37.
func TestAServerWithoutVoiceBindsNothingSaysSoAndForgetsTheLastRunsCalls(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping container-backed test in -short mode")
	}
	binary := buildServer(t)
	dsn := startPostgres(t)
	migrate := exec.Command(binary, "-migrate-only") //nolint:gosec // the binary this test built
	migrate.Env = append(os.Environ(), "NORITE_DATABASE_URL="+dsn,
		"NORITE_JWT_SECRET=test-signing-key-of-at-least-32-bytes", "NORITE_VOICE_ENABLED=false")
	out, err := migrate.CombinedOutput()
	require.NoError(t, err, "%s", out)

	// A call the previous run left: an account, its guild, a voice channel and the row.
	ctx := t.Context()
	conn, err := pgx.Connect(ctx, dsn)
	require.NoError(t, err)
	defer func() { _ = conn.Close(context.Background()) }()
	for _, stmt := range []string{
		`INSERT INTO users (id, username, email, display_name) VALUES (1, 'caller', 'caller@example.com', 'caller')`,
		`INSERT INTO guilds (id, name, owner_id) VALUES (2, 'g', 1)`,
		`INSERT INTO channels (id, guild_id, name, type, position) VALUES (3, 2, 'lounge', 2, 0)`,
		`INSERT INTO voice_states (connection_id, guild_id, channel_id, user_id, session_id, device_id)
		 VALUES (4, 2, 3, 1, 's', 'd')`,
	} {
		_, err := conn.Exec(ctx, stmt)
		require.NoError(t, err, stmt)
	}

	addr := reserveLocalAddr(t)
	media, turnAddr := freeVoicePort(t), freeVoicePort(t)
	server := startServer(t, binary, addr, dsn,
		"NORITE_VOICE_MEDIA_LISTEN="+media,
		"NORITE_VOICE_TURN_LISTEN="+turnAddr,
	)
	waitFor(t, 60*time.Second, "/healthz to return 200", func() bool {
		status, _, err := getHealth("http://" + addr + "/api/v1/healthz")
		return err == nil && status == 200
	})

	var rows int
	require.NoError(t, conn.QueryRow(ctx, `SELECT count(*) FROM voice_states`).Scan(&rows))
	assert.Zero(t, rows, "the previous run's call is still listed; output:\n%s", server.output())

	assert.True(t, udpFree(media), "the media port is held with voice off")
	assert.True(t, udpFree(turnAddr), "TURN's UDP port is held with voice off")
	ln, err := net.Listen("tcp4", turnAddr)
	if assert.NoError(t, err, "TURN's TCP port is held with voice off") {
		_ = ln.Close()
	}
	assert.NotContains(t, server.output(), "voice is on")

	gw := dialGateway(t, "http://"+addr, nil)
	assert.Equal(t, []string{}, gw.hello().Features, "HELLO says voice is on")
}

// TestVoiceOffBindsNothing: with [voice] off, the ports it names stay free.
func TestVoiceOffBindsNothing(t *testing.T) {
	media, turnAddr := freeVoicePort(t), freeVoicePort(t)
	cfg := config.Config{VoiceMediaListen: media, VoiceTURNListen: turnAddr, VoiceTURNTLSListen: ":5349",
		VoiceRelayPerAddress: 64}
	st, err := startVoice(cfg, "dev", zerolog.Nop())
	require.NoError(t, err)
	assert.Nil(t, st)
	assert.True(t, udpFree(media))
	assert.True(t, udpFree(turnAddr))
}
