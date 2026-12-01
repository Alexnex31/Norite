// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package voiceworker

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/Alexnex31/Norite/daemon/ipc"
)

// The done-when, end to end: the daemon's calls start the real norite-voice, which connects to M26's SFU
// through M27's harness, with TURN beside it; leaving ends it; killing it is seen. Both programs are built
// from this checkout.

func buildProgram(t *testing.T, moduleDir, pkg, name string, flags ...string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	out := filepath.Join(t.TempDir(), name)
	cmd := exec.Command("go", append(append([]string{"build"}, flags...), "-o", out, pkg)...) //nolint:gosec // fixed arguments
	cmd.Dir = moduleDir
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building %s: %v\n%s", pkg, err, b)
	}
	return out
}

func freePort(t *testing.T, network string) int {
	t.Helper()
	if network == "udp" {
		c, err := net.ListenPacket("udp", "127.0.0.1:0")
		require.NoError(t, err)
		defer func() { _ = c.Close() }()
		return c.LocalAddr().(*net.UDPAddr).Port
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port
}

// harness is M26's harness running, its log kept to read.
type harness struct {
	url string
	mu  sync.Mutex
	log strings.Builder
}

func (h *harness) logged(s string) bool { return strings.Contains(h.output(), s) }

func (h *harness) output() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.log.String()
}

func startHarness(t *testing.T) *harness {
	t.Helper()
	sfu := buildProgram(t, filepath.Join("..", "..", "..", "backend"), "./internal/voice/voicetest/cmd/voice-sfu", "voice-sfu")
	httpAddr := fmt.Sprintf("127.0.0.1:%d", freePort(t, "tcp"))
	cmd := exec.Command(sfu, "-loopback", //nolint:gosec // the harness just built
		"-media", fmt.Sprintf("127.0.0.1:%d", freePort(t, "udp")),
		"-turn", fmt.Sprintf("127.0.0.1:%d", freePort(t, "tcp")),
		"-http", httpAddr)
	out, err := cmd.StderrPipe()
	require.NoError(t, err)
	cmd.Stdout = io.Discard
	require.NoError(t, cmd.Start())
	h := &harness{url: "http://" + httpAddr}
	go func() {
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			h.mu.Lock()
			h.log.WriteString(sc.Text() + "\n")
			h.mu.Unlock()
		}
	}()
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	require.Eventually(t, func() bool {
		res, err := http.Post(h.url+"/credentials", "application/json", strings.NewReader(`{"user":"1"}`))
		if err != nil {
			return false
		}
		_ = res.Body.Close()
		return res.StatusCode == http.StatusOK
	}, 30*time.Second, 50*time.Millisecond, "the harness did not come up")
	return h
}

type statuses struct {
	mu   sync.Mutex
	seen []ipc.VoiceStatus
}

func (s *statuses) add(st ipc.VoiceStatus) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen = append(s.seen, st)
}

// states is the states seen, each run of one state once: the devices' changes publish within a state.
func (s *statuses) states() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, st := range s.seen {
		if len(out) == 0 || out[len(out)-1] != st.State {
			out = append(out, st.State)
		}
	}
	return out
}

func TestJoiningVoiceStartsTheWorkerAndLeavingEndsIt(t *testing.T) {
	if testing.Short() {
		t.Skip("builds norite-voice and M26's harness, and makes real calls")
	}
	// The worker opens the system's microphone and speakers from M29, and a test must not open the
	// developer's: on a Mac it would prompt, on Windows and Linux record. So the worker is built with
	// norite_noaudio, which carries the call with no devices at all. voiceworker's own tests carry audio,
	// on a test device, and TestACallWithNoAudioServerEndsSayingSo runs the release's worker on Linux.
	worker := buildProgram(t, filepath.Join("..", "..", "..", "voiceworker"), "./cmd/norite-voice", Program,
		"-tags", "norite_noaudio")
	// A worker without audio says nothing of its devices, and each join waits for its microphone to the
	// bound (M32): a short one, so the test's four joins do not take 3 s each.
	defer func(d time.Duration) { micWithin = d }(micWithin)
	micWithin = 100 * time.Millisecond
	h := startHarness(t)
	seen := &statuses{}
	logged := &logBuffer{}
	v := NewVoice(VoiceOptions{
		Program: worker, Version: "dev", Signaler: Harness{URL: h.url},
		Account: func() (SignIn, error) { return SignIn{Account: "42", Instance: testInstance}, nil },
		Changed: seen.add, Log: zerolog.New(logged),
	})
	t.Cleanup(v.Close)

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	// The settings a client sent, as the call's state reports them (M30).
	st, err := v.Join(ctx, "1001", ipc.VoiceJoin{EchoCancellation: true, AutoGain: true})
	require.NoError(t, err)
	// The harness says nothing of rights, so the account may send and hear, as it says in the answer.
	require.Equal(t, ipc.VoiceStatus{State: ipc.VoiceInCall, Channel: "1001", Available: true, InstanceVoice: ipc.VoiceInstanceUnknown, LocalMutes: []string{}, Speaking: []string{},
		Processing: &ipc.VoiceJoin{EchoCancellation: true, AutoGain: true},
		Rights:     &ipc.VoiceRights{Send: true, Hear: true},
		Input:      &ipc.VoiceInputStatus{Mode: ipc.VoiceInputVoice, Key: ipc.DefaultPushToTalkKey}}, st)
	require.True(t, h.logged("provisioned"), "the SFU provisioned the worker's connection")
	require.True(t, v.Busy())

	st = v.Leave()
	require.Equal(t, ipc.VoiceStatus{State: ipc.VoiceIdle, Reason: "left", EndedInCall: true, Available: true, InstanceVoice: ipc.VoiceInstanceUnknown, LocalMutes: []string{}, Speaking: []string{}}, st)
	require.False(t, v.Busy())
	require.Equal(t, []string{ipc.VoiceJoining, ipc.VoiceInCall, ipc.VoiceIdle}, seen.states())

	// A crash, seen through the closed pipe, ends the worker, and the call is joined again with a new one
	// (M36). The SFU counts the killed worker's connection until ICE gives up on it, and holds two per user in
	// a room, so the rejoin is admitted beside it. Each step takes a room of its own for the same reason.
	_, err = v.Join(ctx, "1002", ipc.VoiceAllOn())
	require.NoError(t, err)
	v.mu.Lock()
	killed := v.current.worker
	v.mu.Unlock()
	p, err := os.FindProcess(killed.PID())
	require.NoError(t, err)
	require.NoError(t, p.Kill())
	require.Eventually(t, func() bool {
		st := v.Status()
		return st.State == ipc.VoiceInCall && st.Rejoin != nil
	}, 20*time.Second, 10*time.Millisecond, "the call was not joined again: %+v", v.Status())
	st = v.Status()
	require.Equal(t, ipc.VoiceRejoin{Cause: ipc.VoiceRejoinWorkerCrashed, Attempt: 1}, *st.Rejoin)
	require.Equal(t, "1002", st.Channel)
	v.mu.Lock()
	require.NotSame(t, killed, v.current.worker, "the call runs on a new worker")
	v.mu.Unlock()

	// Joining another channel while in a call leaves the first.
	_, err = v.Join(ctx, "1003", ipc.VoiceAllOn())
	require.NoError(t, err)
	st, err = v.Join(ctx, "1004", ipc.VoiceAllOn())
	require.NoError(t, err)
	require.Equal(t, "1004", st.Channel)
	require.Equal(t, ipc.VoiceInCall, st.State)
}

// On Linux the release's worker runs, pointed at a PulseAudio server that does not exist: its codec
// compiles, and both its devices fail to open, which ends the call saying so (M32, ADR 0034 §4). Until
// M32 the call stayed up, sending and hearing nothing. WASAPI and AudioQueue have no such switch.
func TestACallWithNoAudioServerEndsSayingSo(t *testing.T) {
	if testing.Short() {
		t.Skip("builds norite-voice and M26's harness, and makes real calls")
	}
	if runtime.GOOS != "linux" {
		t.Skip("only PulseAudio can be pointed at no server")
	}
	t.Setenv("PULSE_SERVER", "unix:"+filepath.Join(t.TempDir(), "no-server"))
	worker := buildProgram(t, filepath.Join("..", "..", "..", "voiceworker"), "./cmd/norite-voice", Program)
	h := startHarness(t)
	logged := &logBuffer{}
	v := NewVoice(VoiceOptions{
		Program: worker, Version: "dev", Signaler: Harness{URL: h.url},
		Account: func() (SignIn, error) { return SignIn{Account: "42", Instance: testInstance}, nil },
		Log:     zerolog.New(logged),
	})
	t.Cleanup(v.Close)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	// The join waits for the microphone, and answers with the call's end (M32).
	st, err := v.Join(ctx, "1001", ipc.VoiceAllOn())
	if err == nil {
		t.Fatalf("a call with neither device was joined: %+v\n%s", st, logged.String())
	}
	const why = "neither the microphone nor the speakers can be used: no PulseAudio or PipeWire server answered " +
		"for the microphone"
	require.True(t, strings.HasPrefix(err.Error(), why), "%v", err)
	require.Equal(t, ipc.VoiceIdle, st.State)
	require.Equal(t, err.Error(), st.Reason)
	for _, d := range []*ipc.VoiceDevice{st.Microphone, st.Speakers} {
		require.NotNil(t, d, "the devices that ended the call were not kept")
		require.Equal(t, ipc.VoiceDeviceFailed, d.State)
		require.Contains(t, d.Reason, "no PulseAudio or PipeWire server answered")
	}
	require.Contains(t, logged.String(), "could not be opened")
}
