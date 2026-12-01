// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package gatewayclient

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/rs/zerolog"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Alexnex31/Norite/backend/gatewayproto"
	"github.com/Alexnex31/Norite/daemon/internal/session"
)

// The client is driven against a fake gateway written with the same wire format, and every frame in either
// direction is validated against contracts/gateway-events.schema.json — the document the real server's
// tests validate its frames against. So the fake cannot drift from the server without failing here, and
// the daemon cannot send what the server would refuse to decode.

// ---------- the contract ----------

const gatewaySchemaID = "https://norite.example/contracts/gateway-events.schema.json"

var (
	schemaOnce              sync.Once
	serverSchema, clientSch *jsonschema.Schema
	schemaErr               error
)

func schemas(t *testing.T) (server, client *jsonschema.Schema) {
	t.Helper()
	schemaOnce.Do(func() {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "contracts", "gateway-events.schema.json"))
		if err != nil {
			schemaErr = err
			return
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			schemaErr = err
			return
		}
		c := jsonschema.NewCompiler()
		c.AssertFormat()
		if schemaErr = c.AddResource(gatewaySchemaID, doc); schemaErr != nil {
			return
		}
		if serverSchema, schemaErr = c.Compile(gatewaySchemaID + "#/$defs/ServerFrame"); schemaErr != nil {
			return
		}
		clientSch, schemaErr = c.Compile(gatewaySchemaID + "#/$defs/ClientFrame")
	})
	require.NoError(t, schemaErr)
	return serverSchema, clientSch
}

func validate(t *testing.T, s *jsonschema.Schema, data []byte, what string) {
	t.Helper()
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	require.NoError(t, err)
	require.NoErrorf(t, s.Validate(inst), "%s does not match the contract: %s", what, data)
}

// ---------- a fake gateway ----------

type fakeGateway struct {
	t       *testing.T
	srv     *httptest.Server
	conns   chan *fakeConn
	version string
	// rest answers every path but /gateway, so one server can stand in for a whole instance.
	rest http.Handler
}

func newFakeGateway(t *testing.T) *fakeGateway {
	t.Helper()
	g := &fakeGateway{t: t, conns: make(chan *fakeConn, 16), version: gatewayproto.DevVersion}
	g.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/gateway" {
			if g.rest != nil {
				g.rest.ServeHTTP(w, r)
				return
			}
			http.NotFound(w, r)
			return
		}
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		fc := &fakeConn{t: t, ws: ws, frames: make(chan gatewayproto.Frame, 64), done: make(chan struct{})}
		go fc.readLoop()
		g.conns <- fc
		<-fc.done
	}))
	t.Cleanup(g.srv.Close)
	return g
}

// next waits for the daemon's next connection.
func (g *fakeGateway) next() *fakeConn {
	g.t.Helper()
	select {
	case c := <-g.conns:
		return c
	case <-time.After(5 * time.Second):
		g.t.Fatal("the daemon did not connect")
		return nil
	}
}

// noConnectionWithin asserts the daemon stays away for d.
func (g *fakeGateway) noConnectionWithin(d time.Duration) {
	g.t.Helper()
	select {
	case <-g.conns:
		g.t.Fatal("the daemon connected when it should have waited")
	case <-time.After(d):
	}
}

type fakeConn struct {
	t       *testing.T
	ws      *websocket.Conn
	frames  chan gatewayproto.Frame
	done    chan struct{}
	seq     int64
	closeMu sync.Mutex
	status  websocket.StatusCode
}

func (c *fakeConn) readLoop() {
	defer close(c.done)
	_, client := schemas(c.t)
	for {
		_, data, err := c.ws.Read(context.Background())
		if err != nil {
			c.closeMu.Lock()
			c.status = websocket.CloseStatus(err)
			c.closeMu.Unlock()
			close(c.frames)
			return
		}
		validate(c.t, client, data, "a frame the daemon sent")
		var f gatewayproto.Frame
		require.NoError(c.t, json.Unmarshal(data, &f))
		c.frames <- f
	}
}

func (c *fakeConn) send(op gatewayproto.Opcode, d any, s *int64, eventType *string) {
	c.t.Helper()
	raw, err := json.Marshal(d)
	require.NoError(c.t, err)
	frame, err := json.Marshal(gatewayproto.Frame{Op: op, D: raw, S: s, T: eventType})
	require.NoError(c.t, err)
	server, _ := schemas(c.t)
	validate(c.t, server, frame, "a frame the fake gateway sent")
	_ = c.ws.Write(context.Background(), websocket.MessageText, frame)
}

func (c *fakeConn) hello(serverTime time.Time, version string, interval time.Duration) {
	c.send(gatewayproto.OpHello, gatewayproto.Hello{
		HeartbeatInterval: interval.Milliseconds(), ServerTime: serverTime, Version: version,
		Features: []string{gatewayproto.FeatureVoice},
	}, nil, nil)
}

func (c *fakeConn) dispatch(eventType string, d any) {
	c.seq++
	s, t := c.seq, eventType
	c.send(gatewayproto.OpDispatch, d, &s, &t)
}

func (c *fakeConn) ready(sessionID string) {
	c.dispatch("READY", map[string]any{
		"session_id": sessionID,
		"user": map[string]any{
			"id": "1", "username": "ada", "display_name": "Ada", "email": "ada@example.com",
			"created_at": "2026-01-01T00:00:00Z",
		},
		"guilds": []any{},
	})
}

// guild and message are payloads the contract accepts: the schema validates every frame the fake sends, so
// a test cannot get away with an empty object where the server would send a whole one.
func guild(id string) map[string]any {
	return map[string]any{
		"id": id, "name": "Guild " + id, "owner_id": "1", "icon_hash": nil, "description": nil,
		"message_audit_enabled": false, "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
	}
}

func message(id, channelID, content string) map[string]any {
	return map[string]any{
		"id": id, "channel_id": channelID, "author_id": "1", "content": content, "type": 0,
		"author":      map[string]any{"id": "1", "username": "alice", "display_name": "Alice"},
		"reply_to_id": nil, "edited_at": nil, "created_at": "2026-01-01T00:00:00Z", "tags": nil,
	}
}

// expect waits for the next frame with op, skipping heartbeats unless that is what is asked for.
func (c *fakeConn) expect(op gatewayproto.Opcode) gatewayproto.Frame {
	c.t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case f, ok := <-c.frames:
			require.True(c.t, ok, "the connection closed while waiting for op %d", op)
			if f.Op == gatewayproto.OpHeartbeat && op != gatewayproto.OpHeartbeat {
				continue
			}
			require.Equalf(c.t, op, f.Op, "expected op %d", op)
			return f
		case <-timeout:
			c.t.Fatalf("no op %d arrived", op)
		}
	}
}

func (c *fakeConn) closeWith(code websocket.StatusCode, reason string) {
	_ = c.ws.Close(code, reason)
}

// closedWith waits for the daemon to close the connection and reports the code.
func (c *fakeConn) closedWith() websocket.StatusCode {
	c.t.Helper()
	select {
	case <-c.done:
	case <-time.After(5 * time.Second):
		c.t.Fatal("the daemon did not close the connection")
	}
	c.closeMu.Lock()
	defer c.closeMu.Unlock()
	return c.status
}

// handshake does HELLO, expects IDENTIFY and answers READY, returning the IDENTIFY.
func (c *fakeConn) handshake(sessionID string) gatewayproto.Identify {
	c.t.Helper()
	c.hello(time.Now(), gatewayproto.DevVersion, time.Minute)
	f := c.expect(gatewayproto.OpIdentify)
	var id gatewayproto.Identify
	require.NoError(c.t, json.Unmarshal(f.D, &id))
	c.ready(sessionID)
	return id
}

// ---------- fakes for the daemon's side ----------

type fakeCreds struct {
	mu   sync.Mutex
	cred session.Credential
	// ended closes when the test ends the sign-in; signedOut then makes Current wait, as the real one does.
	ended     chan struct{}
	signedOut bool
	rejected  []string
	revoked   int
	observed  []time.Time
	// order records Observe and Current calls, to assert HELLO's clock is sampled before the token.
	order []string
}

func newFakeCreds(instanceURL string) *fakeCreds {
	return &fakeCreds{cred: session.Credential{
		InstanceURL: instanceURL, Username: "ada", AccessToken: "eyJ.access.1", Generation: 1,
	}, ended: make(chan struct{})}
}

func (f *fakeCreds) Ended(generation uint64) <-chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	if generation != f.cred.Generation {
		c := make(chan struct{})
		close(c)
		return c
	}
	return f.ended
}

// signOut ends the sign-in, as a logout does.
func (f *fakeCreds) signOut() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.signedOut = true
	close(f.ended)
}

// signInAgain ends the sign-in and starts another, as a logout and a login to some instance do.
func (f *fakeCreds) signInAgain(instanceURL string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	close(f.ended)
	f.ended = make(chan struct{})
	f.cred.Generation++
	f.cred.InstanceURL = instanceURL
}

func (f *fakeCreds) Current(ctx context.Context) (session.Credential, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.order = append(f.order, "current")
	if f.signedOut {
		f.mu.Unlock()
		<-ctx.Done()
		f.mu.Lock()
		return session.Credential{}, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return session.Credential{}, err
	}
	return f.cred, nil
}

func (f *fakeCreds) Rejected(token string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rejected = append(f.rejected, token)
	f.cred.AccessToken = "eyJ.access.renewed"
}

func (f *fakeCreds) Revoked() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revoked++
}

func (f *fakeCreds) ObserveServerTime(t time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.observed = append(f.observed, t)
	f.order = append(f.order, "observe")
}

func (f *fakeCreds) set(fn func(f *fakeCreds)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

func (f *fakeCreds) get() fakeCreds {
	f.mu.Lock()
	defer f.mu.Unlock()
	return fakeCreds{
		cred: f.cred, rejected: append([]string(nil), f.rejected...), revoked: f.revoked,
		observed: append([]time.Time(nil), f.observed...), order: append([]string(nil), f.order...),
	}
}

type recordingSink struct {
	mu     sync.Mutex
	events []string // "begin:N" or the event type
	panics string   // an event type that makes Dispatch panic
}

func (s *recordingSink) Begin(generation uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, "begin")
}

func (s *recordingSink) End() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, "end")
}

func (s *recordingSink) Dispatch(eventType string, _ json.RawMessage) {
	s.mu.Lock()
	panics := s.panics
	s.events = append(s.events, eventType)
	s.mu.Unlock()
	if eventType == panics {
		panic("a sink that cannot apply " + eventType)
	}
}

func (s *recordingSink) seen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.events...)
}

type syncBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type harness struct {
	g      *fakeGateway
	creds  *fakeCreds
	sink   *recordingSink
	logs   *syncBuffer
	client *Client
	cancel context.CancelFunc
	done   chan struct{}
}

func start(t *testing.T, tweak ...func(*Options)) *harness {
	t.Helper()
	h := &harness{g: newFakeGateway(t), sink: &recordingSink{}, logs: &syncBuffer{}}
	h.creds = newFakeCreds(h.g.srv.URL)
	opts := Options{
		Credentials: h.creds, Sink: h.sink, Version: "dev",
		Log:      zerolog.New(h.logs).Level(zerolog.DebugLevel),
		RetryMin: 5 * time.Millisecond, RetryMax: 20 * time.Millisecond,
		RateLimitedFloor: 50 * time.Millisecond, ProtocolFloor: 50 * time.Millisecond,
		VersionHold: time.Hour, HelloTimeout: 2 * time.Second,
	}
	for _, f := range tweak {
		f(&opts)
	}
	ctx, cancel := context.WithCancel(t.Context())
	h.cancel, h.done = cancel, make(chan struct{})
	client := New(opts)
	h.client = client
	go func() { defer close(h.done); client.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-h.done:
		case <-time.After(5 * time.Second):
			t.Error("Run did not return after its context was canceled")
		}
	})
	return h
}

// ---------- the handshake ----------

func TestItIdentifiesWithTheSessionsTokenAndItsVersion(t *testing.T) {
	h := start(t, func(o *Options) { o.Version = "0.1.0" })
	c := h.g.next()
	c.hello(time.Now(), "0.1.0", time.Minute)
	f := c.expect(gatewayproto.OpIdentify)

	var id gatewayproto.Identify
	require.NoError(t, json.Unmarshal(f.D, &id))
	assert.Equal(t, "eyJ.access.1", id.Token)
	assert.Equal(t, "0.1.0", id.Properties.Version, "an empty version is refused by the server")
	assert.Equal(t, "daemon", id.Properties.Client)
	assert.Equal(t, runtime.GOOS, id.Properties.OS)
	assert.Nil(t, id.Intents, "intents are reserved")

	c.ready("sess-1")
	require.Eventually(t, func() bool { return len(h.sink.seen()) == 2 }, time.Second, time.Millisecond)
	assert.Equal(t, []string{"begin", "READY"}, h.sink.seen(), "a fresh session is announced before its READY")
}

// ADR 0010: the token is checked against the instance's clock, and HELLO is the sample. Asked for after
// it, so a laptop that slept past its token's expiry does not IDENTIFY with it.
func TestHellosClockIsSampledBeforeTheTokenIsChosen(t *testing.T) {
	h := start(t)
	c := h.g.next()
	serverTime := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	c.hello(serverTime, gatewayproto.DevVersion, time.Minute)
	c.expect(gatewayproto.OpIdentify)

	got := h.creds.get()
	require.Len(t, got.observed, 1)
	assert.WithinDuration(t, serverTime, got.observed[0], time.Second)
	last := strings.Join(got.order, ",")
	assert.True(t, strings.HasSuffix(last, "observe,current"), "order was %s", last)
}

// HELLO's features reach the daemon as the members it knows, with the sign-in the connection is for (M37):
// a member it does not know is dropped and the HELLO kept, a repeated one is one, and an instance that said
// nothing is told apart from one that runs nothing.
func TestHelloSaysWhatTheInstanceRuns(t *testing.T) {
	type said struct {
		generation uint64
		features   []string
	}
	heard := make(chan said, 8)
	h := start(t, func(o *Options) {
		o.Hello = func(generation uint64, features []string) { heard <- said{generation, features} }
	})
	next := func() said {
		t.Helper()
		select {
		case s := <-heard:
			return s
		case <-time.After(5 * time.Second):
			t.Fatal("the daemon was not told what HELLO said")
			return said{}
		}
	}
	c := h.g.next()
	c.hello(time.Now(), gatewayproto.DevVersion, time.Minute)
	c.expect(gatewayproto.OpIdentify)
	assert.Equal(t, said{1, []string{gatewayproto.FeatureVoice}}, next())

	// Written raw: the fake holds what it sends to the contract, whose enum refuses a later member, which is
	// the point.
	for _, tc := range []struct {
		features string
		want     []string
	}{
		{`["voice","video","voice"]`, []string{gatewayproto.FeatureVoice}},
		{`["video"]`, []string{}},
		{`[]`, []string{}},
		{``, nil},
	} {
		c.closeWith(websocket.StatusCode(gatewayproto.CloseUnknownError), "")
		c = h.g.next()
		field := ""
		if tc.features != "" {
			field = `,"features":` + tc.features
		}
		frame := `{"op":10,"d":{"heartbeat_interval":60000,"server_time":"` + time.Now().UTC().Format(time.RFC3339Nano) +
			`","version":"dev"` + field + `},"s":null,"t":null}`
		require.NoError(t, c.ws.Write(context.Background(), websocket.MessageText, []byte(frame)))
		c.expect(gatewayproto.OpIdentify)
		assert.Equal(t, said{1, tc.want}, next(), "features %s", tc.features)
	}
}

// ---------- staying connected ----------

func TestADroppedConnectionIsResumedFromTheLastSequence(t *testing.T) {
	h := start(t)
	c := h.g.next()
	c.handshake("sess-1")
	c.dispatch("GUILD_UPDATE", guild("10"))
	c.dispatch("GUILD_UPDATE", guild("10"))
	require.Eventually(t, func() bool { return len(h.sink.seen()) == 4 }, time.Second, time.Millisecond)
	c.closeWith(websocket.StatusCode(gatewayproto.CloseUnknownError), "")

	c2 := h.g.next()
	c2.hello(time.Now(), gatewayproto.DevVersion, time.Minute)
	f := c2.expect(gatewayproto.OpResume)
	var r gatewayproto.Resume
	require.NoError(t, json.Unmarshal(f.D, &r))
	assert.Equal(t, "sess-1", r.SessionID)
	assert.Equal(t, int64(3), r.Seq, "READY was 1, the two updates 2 and 3")
	assert.Equal(t, "eyJ.access.1", r.Token, "RESUME carries the token as well as the session id (M18)")

	c2.seq = 3
	c2.dispatch("RESUMED", map[string]any{})
	require.Eventually(t, func() bool { return len(h.sink.seen()) == 5 }, time.Second, time.Millisecond)
	assert.NotContains(t, h.sink.seen()[1:], "begin", "a resumed session is the same session")
}

func TestAnInvalidSessionIdentifiesAfreshOnTheSameConnection(t *testing.T) {
	h := start(t)
	c := h.g.next()
	c.handshake("sess-1")
	c.closeWith(websocket.StatusCode(gatewayproto.CloseUnknownError), "")

	c2 := h.g.next()
	c2.hello(time.Now(), gatewayproto.DevVersion, time.Minute)
	c2.expect(gatewayproto.OpResume)
	c2.send(gatewayproto.OpInvalidSess, false, nil, nil)
	c2.expect(gatewayproto.OpIdentify)
	c2.ready("sess-2")

	require.Eventually(t, func() bool { return len(h.sink.seen()) == 4 }, time.Second, time.Millisecond)
	assert.Equal(t, []string{"begin", "READY", "begin", "READY"}, h.sink.seen(),
		"the sink hears the session was lost before the new READY")
}

func TestReconnectOpResumes(t *testing.T) {
	h := start(t)
	c := h.g.next()
	c.handshake("sess-1")
	c.send(gatewayproto.OpReconnect, nil, nil, nil)
	assert.NotEqual(t, websocket.StatusNormalClosure, c.closedWith(),
		"closing with 1000 would tell the server the session may go")

	c2 := h.g.next()
	c2.hello(time.Now(), gatewayproto.DevVersion, time.Minute)
	c2.expect(gatewayproto.OpResume)
}

func TestHeartbeatsCarryTheLastSequence(t *testing.T) {
	h := start(t)
	c := h.g.next()
	c.hello(time.Now(), gatewayproto.DevVersion, 40*time.Millisecond)
	c.expect(gatewayproto.OpIdentify)
	c.ready("sess-1")

	// The first beat can leave before READY has been read, carrying null. Each is acknowledged, or the next
	// would end the connection.
	for range 10 {
		f := c.expect(gatewayproto.OpHeartbeat)
		c.send(gatewayproto.OpHeartbeatAck, nil, nil, nil)
		var last *int64
		require.NoError(t, json.Unmarshal(f.D, &last))
		if last != nil {
			assert.Equal(t, int64(1), *last, "READY was sequence 1")
			return
		}
	}
	t.Fatalf("no heartbeat carried a sequence number; sink saw %v", h.sink.seen())
}

// A heartbeat that goes unanswered means a connection TCP has not noticed is dead: close it, and resume.
func TestAnUnansweredHeartbeatEndsTheConnectionAndResumes(t *testing.T) {
	h := start(t)
	c := h.g.next()
	c.hello(time.Now(), gatewayproto.DevVersion, 40*time.Millisecond)
	c.expect(gatewayproto.OpIdentify)
	c.ready("sess-1")
	c.expect(gatewayproto.OpHeartbeat) // never acknowledged

	c.closedWith()
	c2 := h.g.next()
	c2.hello(time.Now(), gatewayproto.DevVersion, time.Minute)
	c2.expect(gatewayproto.OpResume)
	assert.Contains(t, h.logs.String(), "stopped acknowledging heartbeats")
}

func TestAnAnsweredHeartbeatKeepsTheConnection(t *testing.T) {
	h := start(t)
	c := h.g.next()
	c.hello(time.Now(), gatewayproto.DevVersion, 30*time.Millisecond)
	c.expect(gatewayproto.OpIdentify)
	c.ready("sess-1")
	for range 5 {
		c.expect(gatewayproto.OpHeartbeat)
		c.send(gatewayproto.OpHeartbeatAck, nil, nil, nil)
	}
	h.g.noConnectionWithin(50 * time.Millisecond)
}

// ---------- what each close code asks for ----------

func TestEachCloseCodeGetsItsAnswer(t *testing.T) {
	cases := []struct {
		code     int
		next     gatewayproto.Opcode // what the next connection opens with
		rejected bool
		revoked  bool
	}{
		{gatewayproto.CloseUnknownError, gatewayproto.OpResume, false, false},
		{gatewayproto.CloseSessionTimedOut, gatewayproto.OpResume, false, false},
		{gatewayproto.CloseTooSlow, gatewayproto.OpResume, false, false},
		{int(websocket.StatusServiceRestart), gatewayproto.OpResume, false, false},
		{4999, gatewayproto.OpResume, false, false}, // a code this build has no name for
		{gatewayproto.CloseInvalidSeq, gatewayproto.OpIdentify, false, false},
		{gatewayproto.CloseAuthenticationFailed, gatewayproto.OpResume, true, false},
		{gatewayproto.CloseSessionRevoked, gatewayproto.OpIdentify, false, true},
		{gatewayproto.CloseRateLimited, gatewayproto.OpResume, false, false},
		{gatewayproto.CloseDecodeError, gatewayproto.OpIdentify, false, false},
		{gatewayproto.CloseUnknownOpcode, gatewayproto.OpIdentify, false, false},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprint(tc.code), func(t *testing.T) {
			h := start(t)
			c := h.g.next()
			c.handshake("sess-1")
			c.closeWith(websocket.StatusCode(tc.code), "closing")

			c2 := h.g.next()
			c2.hello(time.Now(), gatewayproto.DevVersion, time.Minute)
			f := c2.expect(tc.next)
			got := h.creds.get()
			if tc.rejected {
				assert.Equal(t, []string{"eyJ.access.1"}, got.rejected, "the refused token is reported")
				var r gatewayproto.Resume
				require.NoError(t, json.Unmarshal(f.D, &r))
				assert.Equal(t, "eyJ.access.renewed", r.Token, "and the next attempt uses its successor")
			} else {
				assert.Empty(t, got.rejected)
			}
			if tc.revoked {
				assert.Equal(t, 1, got.revoked, "the session is told the sign-in ended")
				assert.Contains(t, h.sink.seen(), "end", "and the state forgets the account at once")
			} else {
				assert.Zero(t, got.revoked)
			}
		})
	}
}

// 4010, and a HELLO naming a version this daemon cannot talk to, are not retried soon: neither changes
// until somebody upgrades something.
func TestAVersionMismatchIsNotRetriedSoon(t *testing.T) {
	t.Run("the daemon refuses the server", func(t *testing.T) {
		var refused atomic.Int32
		h := start(t, func(o *Options) { o.Version = "0.1.0"; o.OnVersionRefused = func() { refused.Add(1) } })
		c := h.g.next()
		c.hello(time.Now(), "0.2.0", time.Minute)
		// Whoever looks for a newer release is told now (M24).
		require.Eventually(t, func() bool { return refused.Load() == 1 }, 2*time.Second, 5*time.Millisecond)
		assert.Equal(t, websocket.StatusNormalClosure, c.closedWith(), "and no IDENTIFY was sent")
		h.g.noConnectionWithin(200 * time.Millisecond)
		assert.Contains(t, h.logs.String(), "upgrade the client")
		// The version of the instance that refused it is the one the updater needs (M24).
		assert.Equal(t, "0.2.0", h.client.ServerVersion())
	})
	t.Run("a version too long to be one is not kept", func(t *testing.T) {
		h := start(t, func(o *Options) { o.Version = "0.1.0" })
		assert.Empty(t, h.client.ServerVersion(), "before any HELLO")
		c := h.g.next()
		c.hello(time.Now(), strings.Repeat("9", 65), time.Minute)
		c.closedWith()
		assert.Empty(t, h.client.ServerVersion())
	})
	t.Run("the server refuses the daemon", func(t *testing.T) {
		h := start(t)
		c := h.g.next()
		c.handshake("sess-1")
		c.closeWith(gatewayproto.CloseVersionMismatch, "upgrade the client")
		h.g.noConnectionWithin(200 * time.Millisecond)
	})
}

// The hold after a refused version is for the instance that refused. A sign-in to another instance ends
// it: slept through, the daemon stayed off the new instance for an hour and went on reporting the old
// one's version, by which the updater chose (M24 /code-review).
func TestAVersionHoldEndsWithItsSignIn(t *testing.T) {
	h := start(t, func(o *Options) { o.Version = "0.1.5" })
	c := h.g.next()
	c.hello(time.Now(), "0.2.0", time.Minute)
	c.closedWith()
	require.Equal(t, "0.2.0", h.client.ServerVersion())
	h.g.noConnectionWithin(100 * time.Millisecond)

	h.creds.signInAgain(h.g.srv.URL)
	c2 := h.g.next()
	assert.Empty(t, h.client.ServerVersion(), "the instance left still spoke for the one signed in to")
	c2.hello(time.Now(), "0.1.5", time.Minute)
	c2.expect(gatewayproto.OpIdentify)
}

// And so does every other wait: a backoff or a floor slept through kept the instance left as the one the
// updater chose by, for as long as it lasted.
func TestAnyWaitEndsWithItsSignIn(t *testing.T) {
	h := start(t, func(o *Options) { o.Version = "0.1.5"; o.RateLimitedFloor = time.Hour })
	c := h.g.next()
	c.hello(time.Now(), "0.1.5", time.Minute)
	c.expect(gatewayproto.OpIdentify)
	c.closeWith(gatewayproto.CloseRateLimited, "slow down")
	h.g.noConnectionWithin(100 * time.Millisecond)
	require.Equal(t, "0.1.5", h.client.ServerVersion())

	h.creds.signInAgain(h.g.srv.URL)
	c2 := h.g.next()
	assert.Empty(t, h.client.ServerVersion(), "the instance left still spoke for the one signed in to")
	c2.hello(time.Now(), "0.1.5", time.Minute)
	c2.expect(gatewayproto.OpIdentify)
}

// ---------- the daemon's own discipline ----------

func TestASignInThatChangesStartsAFreshSession(t *testing.T) {
	h := start(t)
	c := h.g.next()
	c.handshake("sess-1")

	h.creds.set(func(f *fakeCreds) { f.cred.Generation, f.cred.AccessToken = 2, "eyJ.grace" })
	c.closeWith(websocket.StatusCode(gatewayproto.CloseUnknownError), "")

	c2 := h.g.next()
	// The new sign-in may be to another instance, which has said nothing yet: what the last one reported
	// as its version is not this one's, and the updater must not choose by it (M24 /security-sweep).
	assert.Empty(t, h.client.ServerVersion(), "the previous sign-in's instance still spoke for this one")
	c2.hello(time.Now(), gatewayproto.DevVersion, time.Minute)
	f := c2.expect(gatewayproto.OpIdentify)
	var id gatewayproto.Identify
	require.NoError(t, json.Unmarshal(f.D, &id))
	assert.Equal(t, "eyJ.grace", id.Token, "a RESUME would name the previous sign-in's session")

	// And within one sign-in, a version too long to be one replaces the last with nothing.
	require.Eventually(t, func() bool { return h.client.ServerVersion() != "" }, time.Second, time.Millisecond)
	c2.closeWith(websocket.StatusCode(gatewayproto.CloseUnknownError), "")
	c3 := h.g.next()
	c3.hello(time.Now(), strings.Repeat("9", 65), time.Minute)
	require.Eventually(t, func() bool { return h.client.ServerVersion() == "" }, time.Second, time.Millisecond)
}

// A logout whose hand-back never reached the instance leaves the server no reason to close the connection,
// and the daemon would go on streaming, and storing, an account nobody is signed in as (M19 /code-review).
func TestASignInThatEndsClosesTheConnectionAndIsForgotten(t *testing.T) {
	h := start(t)
	c := h.g.next()
	c.handshake("sess-1")
	require.Eventually(t, func() bool { return len(h.sink.seen()) == 2 }, time.Second, time.Millisecond)

	h.creds.signOut()
	assert.Equal(t, websocket.StatusNormalClosure, c.closedWith())
	require.Eventually(t, func() bool { s := h.sink.seen(); return s[len(s)-1] == "end" },
		time.Second, time.Millisecond, "the sink must forget the account")
	h.g.noConnectionWithin(100 * time.Millisecond)
}

func TestAPanickingSinkCostsTheConnectionNotTheDaemon(t *testing.T) {
	h := start(t)
	h.sink.mu.Lock()
	h.sink.panics = "GUILD_UPDATE"
	h.sink.mu.Unlock()
	c := h.g.next()
	c.handshake("sess-1")
	c.dispatch("GUILD_UPDATE", guild("10"))

	c2 := h.g.next()
	c2.hello(time.Now(), gatewayproto.DevVersion, time.Minute)
	c2.expect(gatewayproto.OpIdentify) // not RESUME: that would replay the event that panicked
	assert.Contains(t, h.logs.String(), "panicked")
}

func TestStoppingClosesNormally(t *testing.T) {
	h := start(t)
	c := h.g.next()
	c.handshake("sess-1")
	h.cancel()
	code := c.closedWith()
	assert.True(t, code == websocket.StatusNormalClosure || code == websocket.StatusGoingAway || code == -1,
		"closed with %d", code)
}

// Rule 8: IDENTIFY and RESUME carry the access token. No frame reaches the log, at any level.
func TestNoTokenReachesTheLog(t *testing.T) {
	h := start(t)
	c := h.g.next()
	c.handshake("sess-1")
	c.dispatch("MESSAGE_CREATE", message("20", "30", "hello"))
	c.closeWith(websocket.StatusCode(gatewayproto.CloseAuthenticationFailed), "invalid token")
	c2 := h.g.next()
	c2.hello(time.Now(), gatewayproto.DevVersion, time.Minute)
	c2.expect(gatewayproto.OpResume)

	assert.NotContains(t, h.logs.String(), "eyJ.")
}

// Rule 19: a close reason is the server's text, and the daemon's log is read in a terminal.
func TestACloseReasonIsSanitizedBeforeItIsLogged(t *testing.T) {
	h := start(t)
	c := h.g.next()
	c.handshake("sess-1")
	c.closeWith(gatewayproto.CloseDecodeError, "bad\x1b[2K\u202eframe")
	h.g.next()

	logs := h.logs.String()
	assert.Contains(t, logs, "the gateway closed the connection")
	assert.NotContains(t, logs, "\x1b")
	assert.NotContains(t, logs, "\\u001b", "an escape survives as zerolog's own escaping of it")
	assert.NotContains(t, logs, "\u202e")
}

// A connection that never got as far as a HELLO says why, because "could not reach" is the same words for a
// refused port, a timeout and a certificate for the wrong host. The cause can quote the server, so it is
// sanitized first: here a handshake answers with extensions it was never offered, and the library's error
// repeats them unquoted (M19 manual pass). Not with an escape sequence, which net/http already refuses in a
// header; a bidi override is legal UTF-8 there and reorders whatever line it lands in.
func TestAFailedDialSaysWhyInTheServersWordsSanitized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sum := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
		conn, buf, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = buf.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n" +
			"Sec-WebSocket-Accept: " + base64.StdEncoding.EncodeToString(sum[:]) + "\r\n" +
			"Sec-WebSocket-Extensions: x-one, x-\u202eowt\r\n\r\n")
		_ = buf.Flush()
	}))
	t.Cleanup(srv.Close)

	logs := &syncBuffer{}
	client := New(Options{
		Credentials: newFakeCreds(srv.URL), Sink: &recordingSink{}, Version: "dev",
		Log: zerolog.New(logs), RetryMin: time.Hour, RetryMax: time.Hour,
	})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); client.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })

	require.Eventually(t, func() bool { return strings.Contains(logs.String(), "could not reach the gateway") },
		5*time.Second, time.Millisecond)
	var line struct{ Error string }
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(logs.String())), &line))
	assert.Contains(t, line.Error, "unsupported extensions", "the cause is logged")
	assert.Contains(t, line.Error, "owt", "the server's own words are kept")
	assert.NotContains(t, line.Error, "\u202e")
}

func TestGatewayURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://chat.example.com":      "wss://chat.example.com/gateway",
		"http://127.0.0.1:8080":         "ws://127.0.0.1:8080/gateway",
		"https://chat.example.com:8443": "wss://chat.example.com:8443/gateway",
		// An instance behind a path prefix: REST is under it, and so is the gateway. Dropping the prefix sent
		// the token to whatever else the host serves at /gateway.
		"https://example.com/norite":  "wss://example.com/norite/gateway",
		"https://example.com/norite/": "wss://example.com/norite/gateway",
	} {
		got, err := gatewayURL(in)
		require.NoError(t, err)
		assert.Equal(t, want, got)
	}
	_, err := gatewayURL("ftp://chat.example.com")
	assert.Error(t, err)
}

// HELLO's heartbeat_interval is an integer the schema bounds only below. One large enough overflowed the
// Duration it became, went negative, and panicked the heartbeat goroutine — which nothing recovered, so the
// daemon died, restarted, reconnected and died again (M19 /code-review). It is now refused as a protocol
// error, and the goroutine recovers its own panics besides.
func TestAnAbsurdHeartbeatIntervalIsRefusedNotFatal(t *testing.T) {
	h := start(t)
	c := h.g.next()
	c.send(gatewayproto.OpHello, map[string]any{
		"heartbeat_interval": int64(1e13), "server_time": time.Now(), "version": gatewayproto.DevVersion,
		"features": []string{},
	}, nil, nil)
	assert.NotEqual(t, websocket.StatusNormalClosure, c.closedWith())
	assert.Contains(t, h.logs.String(), "heartbeat interval")
}
