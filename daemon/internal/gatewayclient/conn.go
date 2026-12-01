// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package gatewayclient

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"runtime"
	"slices"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/Alexnex31/Norite/backend/gatewayproto"
	"github.com/Alexnex31/Norite/daemon/internal/session"
	"github.com/Alexnex31/Norite/daemon/termsafe"
)

// One connection's life: HELLO, IDENTIFY or RESUME, then events until it ends.
//
// Nothing here logs a frame, at any level. IDENTIFY and RESUME carry the access token, a dispatch carries
// message content, and a log is the artifact that gets pasted into a bug report (rule 8). What is logged is
// the op, the event type, the sequence number and the close code.

// converse runs one connection to its end.
func (c *Client) converse(ctx context.Context, ws *websocket.Conn, cred session.Credential) (out outcome) {
	// Reads run on their own context, which stopping the daemon does not cancel. coder/websocket answers a
	// canceled read by tearing the connection down itself; a daemon stopping should instead say so with a
	// 1000, and then read until the server's close comes back.
	readCtx, cancelRead := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelRead()
	go func() {
		select {
		case <-ctx.Done():
			_ = ws.Close(websocket.StatusNormalClosure, "daemon stopping")
		case <-readCtx.Done():
		}
	}()

	// A panic is this connection's, not the daemon's: the session, and from M20 every attached client, go on.
	// The session is not resumed afterwards — resuming would replay the event that caused it.
	defer func() {
		if p := recover(); p != nil {
			c.log.Error().Interface("panic", p).Msg("the gateway connection panicked; identifying afresh")
			_ = ws.Close(websocket.StatusInternalError, "client error")
			out = outcome{ending: endIdentify}
		}
	}()

	hello, ending, ok := c.readHello(readCtx, ws)
	if !ok {
		return outcome{ending: ending}
	}

	// Bounded before it is kept: a version is a few bytes, and this is a stranger's text. One that is too
	// long replaces what an earlier HELLO said with nothing, since the earlier one no longer holds.
	c.serverVersion.Store(nil)
	if reported := hello.Version; len(reported) <= 64 {
		c.serverVersion.Store(&reported)
	}
	compat := gatewayproto.Check(hello.Version, c.version)
	if !compat.Compatible {
		c.log.Error().Str("server_version", termsafe.Text(hello.Version)).Str("client_version", c.version).
			Str("reason", termsafe.Text(compat.Reason)).
			Msg("this daemon cannot talk to the instance's gateway; upgrade the side the reason names")
		_ = ws.Close(websocket.StatusNormalClosure, "incompatible version")
		return outcome{ending: endVersion}
	}
	if !compat.Checked {
		c.log.Warn().Str("server_version", termsafe.Text(hello.Version)).Str("client_version", c.version).
			Msg("gateway version check skipped: a development build is on one side")
	}
	if c.hello != nil {
		c.hello(cred.Generation, knownFeatures(hello.Features))
	}

	// The token is asked for now, after HELLO's clock has been sampled, rather than when dialing. A laptop
	// that slept past its token's expiry has a stale estimate of the instance's clock until this sample,
	// and would otherwise IDENTIFY with a token the server considers expired (ADR 0010).
	token, again := c.tokenFor(ctx, cred.Generation)
	if again {
		_ = ws.Close(websocket.StatusNormalClosure, "signing in again")
		return outcome{ending: endAgain}
	}
	out.token = token

	var (
		seq    atomic.Int64
		acked  atomic.Bool
		missed atomic.Bool
	)
	seq.Store(c.seq)
	acked.Store(true)

	// The sign-in this connection streams can end while it is open — a logout whose hand-back did not reach
	// the instance leaves the server no reason to close it. So the client closes it, and the sink forgets.
	var signedOut atomic.Bool
	go func() {
		select {
		case <-c.creds.Ended(cred.Generation):
			signedOut.Store(true)
			_ = ws.Close(websocket.StatusNormalClosure, "signed out")
		case <-readCtx.Done():
		}
	}()

	if err := c.open(ctx, ws, token); err != nil {
		return outcome{ending: endResume, token: token}
	}

	// Not live until READY or RESUMED says so, and never past this connection's end.
	defer c.live.Store(nil)

	interval := time.Duration(hello.HeartbeatInterval) * time.Millisecond
	// On the connection's context, not the daemon's: it ends with this connection rather than outliving it
	// until its next tick, holding a closed socket (M19 /code-review).
	go c.heartbeat(readCtx, ws, interval, &seq, &acked, &missed)

	for {
		_, data, err := ws.Read(readCtx)
		if err != nil {
			c.seq = seq.Load()
			if signedOut.Load() {
				c.log.Info().Msg("the account signed out; closed the gateway connection")
				c.sink.End()
				c.sessionID, c.seq = "", 0
				out.ending = endAgain
				return out
			}
			if missed.Load() {
				c.log.Warn().Msg("the gateway stopped acknowledging heartbeats; reconnecting")
				out.ending = endResume
				return out
			}
			out.ending = c.closed(err)
			return out
		}

		var f gatewayproto.Frame
		if err := json.Unmarshal(data, &f); err != nil {
			c.log.Error().Msg("the gateway sent a frame that is not JSON; reconnecting")
			_ = ws.Close(websocket.StatusUnsupportedData, "not a gateway frame")
			c.seq = seq.Load()
			out.ending = endResume
			return out
		}

		switch f.Op {
		case gatewayproto.OpDispatch:
			if f.S != nil {
				seq.Store(*f.S)
				c.seq = *f.S
			}
			eventType := ""
			if f.T != nil {
				eventType = *f.T
			}
			switch eventType {
			case "READY":
				var ready struct {
					SessionID string `json:"session_id"`
				}
				if err := json.Unmarshal(f.D, &ready); err == nil {
					c.sessionID = ready.SessionID
				}
				out.established = true
				// Before the connection is live, so a join can only be sent on the new session once its
				// predecessor's call has been let go.
				if c.newSession != nil {
					c.newSession()
				}
				c.live.Store(ws)
				c.log.Info().Int64("seq", seq.Load()).Msg("connected to the gateway")
				if c.online != nil {
					c.online()
				}
			case "RESUMED":
				out.established = true
				c.live.Store(ws)
				c.log.Info().Int64("seq", seq.Load()).Msg("resumed the gateway session")
				if c.resumed != nil {
					c.resumed()
				}
			case gatewayproto.EventVoiceServerUpdate, gatewayproto.EventVoiceJoinRefused:
				// A reply to this daemon's op 4, which nothing attached is told (Options.Voice).
				if c.voice != nil {
					c.voice(eventType, f.D)
				}
				continue
			case gatewayproto.EventVoiceStateUpdate, gatewayproto.EventVoiceStateDelete:
				if c.voice != nil {
					c.voice(eventType, f.D)
				}
			default:
				c.log.Debug().Str("type", termsafe.Text(eventType)).Int64("seq", seq.Load()).Msg("gateway event")
			}
			c.sink.Dispatch(eventType, f.D)

		case gatewayproto.OpHeartbeatAck:
			acked.Store(true)

		case gatewayproto.OpReconnect:
			// The server is going away and will close with 1012. Closing first, and not with 1000, keeps the
			// session resumable from this side's point of view as well.
			c.log.Info().Msg("the gateway asked for a reconnect")
			_ = ws.Close(websocket.StatusCode(gatewayproto.CloseUnknownError), "reconnecting")
			c.seq = seq.Load()
			out.ending = endResume
			return out

		case gatewayproto.OpInvalidSess:
			// The RESUME could not be honored. IDENTIFY afresh on this connection, as the contract says, and
			// tell the sink first: the events between the old session and the new one are gone.
			c.log.Info().Msg("the gateway session could not be resumed; identifying afresh")
			c.sessionID, c.seq = "", 0
			seq.Store(0)
			if err := c.open(ctx, ws, token); err != nil {
				out.ending = endIdentify
				return out
			}

		default:
			c.log.Debug().Int("op", int(f.Op)).Msg("ignoring a gateway op this client does not know")
		}
	}
}

// readHello waits for the server's first frame and samples its clock.
func (c *Client) readHello(ctx context.Context, ws *websocket.Conn) (gatewayproto.Hello, ending, bool) {
	helloCtx, cancel := context.WithTimeout(ctx, c.helloTimeout)
	defer cancel()

	_, data, err := ws.Read(helloCtx)
	if err != nil {
		c.log.Warn().Msg("the gateway did not say hello; reconnecting")
		return gatewayproto.Hello{}, endResume, false
	}
	// Sampled at receipt, before anything else is decoded or decided.
	received := time.Now()

	var f gatewayproto.Frame
	var hello gatewayproto.Hello
	if err := json.Unmarshal(data, &f); err != nil || f.Op != gatewayproto.OpHello ||
		json.Unmarshal(f.D, &hello) != nil || hello.HeartbeatInterval <= 0 {
		c.log.Error().Msg("the gateway's first frame was not a HELLO; reconnecting")
		_ = ws.Close(websocket.StatusProtocolError, "expected HELLO")
		return gatewayproto.Hello{}, endProtocol, false
	}
	// The schema bounds the interval only below. One past this overflowed the Duration it became and
	// panicked the heartbeat — the daemon's, not the connection's, since nothing recovered there — so a
	// hostile or broken instance could crash-loop the daemon with one frame (M19 /code-review).
	if hello.HeartbeatInterval > maxHeartbeatInterval.Milliseconds() {
		c.log.Error().Int64("interval_ms", hello.HeartbeatInterval).
			Msg("the gateway asked for an impossible heartbeat interval; refusing it")
		_ = ws.Close(websocket.StatusProtocolError, "heartbeat interval out of range")
		return gatewayproto.Hello{}, endProtocol, false
	}
	// Dated from when the frame arrived, so the time spent decoding it does not count against the estimate.
	c.creds.ObserveServerTime(hello.ServerTime.Add(time.Since(received)))
	return hello, endResume, true
}

// knownFeatures is the members of HELLO's features this daemon knows, each once: nil when the instance
// sent no list, which is not the empty list an instance running none sends. The rest is a stranger's text,
// kept nowhere, so a hostile instance's list costs a pass over a frame already read-limited.
func knownFeatures(said []string) []string {
	if said == nil {
		return nil
	}
	out := []string{}
	for _, f := range said {
		if f == gatewayproto.FeatureVoice && !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	return out
}

// tokenFor gets an access token for IDENTIFY or RESUME. again is true when the sign-in changed meanwhile —
// a login, a logout — and the connection should be started over for the new one.
func (c *Client) tokenFor(ctx context.Context, generation uint64) (token string, again bool) {
	tokenCtx, cancel := context.WithTimeout(ctx, identifyBudget)
	defer cancel()
	cred, err := c.creds.Current(tokenCtx)
	if err != nil || cred.Generation != generation {
		return "", true
	}
	return cred.AccessToken, false
}

// open sends RESUME when there is a session to resume, and IDENTIFY when there is not — telling the sink a
// fresh session is beginning before its READY can arrive.
func (c *Client) open(ctx context.Context, ws *websocket.Conn, token string) error {
	if c.sessionID != "" {
		return c.send(ctx, ws, gatewayproto.OpResume, gatewayproto.Resume{
			Token: token, SessionID: c.sessionID, Seq: c.seq,
		})
	}
	c.sink.Begin(c.generation)
	return c.send(ctx, ws, gatewayproto.OpIdentify, gatewayproto.Identify{
		Token: token,
		Properties: gatewayproto.IdentifyProperties{
			OS: runtime.GOOS, Client: "daemon", Version: c.version,
		},
	})
}

// heartbeat keeps the connection alive, and ends it when the server stops answering.
//
// The first beat comes after a random fraction of the interval, so daemons reconnecting together after a
// rollout do not heartbeat in step for the rest of their lives. A beat whose predecessor was never
// acknowledged means the connection is dead in a way TCP has not noticed yet: it is closed, and resumed.
func (c *Client) heartbeat(ctx context.Context, ws *websocket.Conn, interval time.Duration,
	seq *atomic.Int64, acked, missed *atomic.Bool,
) {
	// Its own recover: converse's covers converse's goroutine and not this one, and a panic here would
	// otherwise be the daemon's.
	defer func() {
		if p := recover(); p != nil {
			c.log.Error().Interface("panic", p).Msg("the gateway heartbeat panicked; closing the connection")
			_ = ws.Close(websocket.StatusInternalError, "client error")
		}
	}()
	timer := time.NewTimer(time.Duration(rand.Int64N(int64(interval)) + 1)) //nolint:gosec // jitter
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if !acked.Swap(false) {
			missed.Store(true)
			_ = ws.Close(websocket.StatusCode(gatewayproto.CloseUnknownError), errHeartbeatMissed.Error())
			return
		}
		var last *int64
		if n := seq.Load(); n > 0 {
			last = &n
		}
		if err := c.send(ctx, ws, gatewayproto.OpHeartbeat, last); err != nil {
			return
		}
		timer.Reset(interval)
	}
}

// ErrNotConnected is a frame asked for while no connection is established: the instance is unreachable,
// or the daemon is between connections.
var ErrNotConnected = errors.New("the daemon is not connected to its instance")

// Connected reports whether a connection is established now.
func (c *Client) Connected() bool { return c.live.Load() != nil }

// SendVoice sends op 4 on the established connection, from any goroutine: coder/websocket allows writes
// alongside the heartbeat's. It never waits for a connection, since a join that waited on a reconnect would
// outlast its asker.
func (c *Client) SendVoice(ctx context.Context, v gatewayproto.VoiceStateUpdate) error {
	ws := c.live.Load()
	if ws == nil {
		return ErrNotConnected
	}
	return c.send(ctx, ws, gatewayproto.OpVoiceStateUpdate, v)
}

// send writes one client frame.
func (c *Client) send(ctx context.Context, ws *websocket.Conn, op gatewayproto.Opcode, payload any) error {
	d, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	frame, err := json.Marshal(gatewayproto.Frame{Op: op, D: d})
	if err != nil {
		return err
	}
	return ws.Write(ctx, websocket.MessageText, frame)
}

// closed reads how a connection ended and logs it.
func (c *Client) closed(err error) ending {
	code := websocket.CloseStatus(err)
	if code == -1 {
		// No close frame: a dropped network, a timeout, a process that died.
		c.log.Warn().Msg("the gateway connection dropped; reconnecting")
		return endResume
	}
	reason := ""
	var ce websocket.CloseError
	if errors.As(err, &ce) {
		reason = ce.Reason
	}
	end := closeEnding(code)
	ev := c.log.Info()
	if end == endProtocol || end == endVersion {
		ev = c.log.Error()
	}
	// The reason is the server's text, and this log is read in a terminal (rule 19).
	ev.Int("code", int(code)).Str("reason", termsafe.Text(reason)).Msg("the gateway closed the connection")
	return end
}
