// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package voiceworker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/Alexnex31/Norite/backend/gatewayproto"
	"github.com/Alexnex31/Norite/daemon/ipc"
	"github.com/Alexnex31/Norite/daemon/voiceipc"
)

// The stand-in worker is this test binary, started again with standinVariable naming what to play: a
// correct worker, or each way a hostile or broken one could behave. The daemon's half under test is the
// real one; only the worker is played.
const standinVariable = "NORITE_VOICE_STANDIN"

// standinMarkVariable names the file crashonce and lostonce mark their first call in.
const standinMarkVariable = "NORITE_VOICE_STANDIN_MARK"

func TestMain(m *testing.M) {
	if mode := os.Getenv(standinVariable); mode != "" {
		os.Exit(standin(mode))
	}
	os.Exit(m.Run())
}

// standinOptions starts the stand-in playing mode.
func standinOptions(t *testing.T, mode string, log io.Writer) Options {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if log == nil {
		log = io.Discard
	}
	return Options{Program: exe, Version: "0.4.0", Log: zerolog.New(log),
		Env: []string{standinVariable + "=" + mode}}
}

// standin plays mode on the pipes -pipes names, and returns its exit code.
func standin(mode string) int {
	if mode == "parent" {
		return standinParent()
	}
	if mode == "linger" {
		time.Sleep(10 * time.Second)
		return 0
	}
	fds := listFDs() // before anything here opens one
	fs := flag.NewFlagSet("standin", flag.ContinueOnError)
	pipes := fs.String(voiceipc.PipesFlag, "", "")
	if err := fs.Parse(os.Args[1:]); err != nil {
		return 9
	}
	r, w, err := voiceipc.ParsePipes(*pipes)
	if err != nil {
		return 9
	}
	in, out := os.NewFile(r, "control"), os.NewFile(w, "events")
	send := func(op gatewayproto.Opcode, v any) { _ = voiceipc.Write(out, op, v) }
	version := "0.4.7"

	switch mode {
	case "silent":
		time.Sleep(time.Minute)
		return 0
	case "badversion":
		version = "9.0.0"
	case "newerhello":
		// A newer MINOR whose HELLO says more, as a MINOR change may.
		_ = ipc.WriteEncoded(out, []byte(`{"op":1,"d":{"version":"0.5.0","capabilities":["video"]},"s":null,"t":null}`))
		time.Sleep(time.Minute)
		return 0
	case "extrahello":
		_ = ipc.WriteEncoded(out, []byte(`{"op":1,"d":{"version":"0.4.7","token":"x"},"s":null,"t":null}`))
		time.Sleep(time.Minute)
		return 0
	case "heir":
		// Leaves behind a process holding its events pipe and its output, as a library's helper might, and
		// exits once it has said who it is.
		exe, err := os.Executable()
		if err != nil {
			return 9
		}
		heir := exec.Command(exe) //nolint:gosec // this test binary
		heir.Env = append(os.Environ(), standinVariable+"=linger")
		heir.Stdout, heir.Stderr = os.Stdout, os.Stderr
		// Its pipes as the daemon hands them over, which works on Windows too, where ExtraFiles does not.
		if _, err := inherit(heir, in, out); err != nil || heir.Start() != nil {
			return 9
		}
		send(voiceipc.OpHello, voiceipc.Hello{Version: version})
		return 0
	case "longversion":
		// A version no release has, as long as a frame allows.
		version = "1." + strings.Repeat("9", 60<<10)
	case "longfield":
		// A HELLO naming a field nobody declared, as long as a frame allows: strict decoding quotes it.
		_ = ipc.WriteEncoded(out, []byte(`{"op":1,"d":{"version":"0.4.7","`+strings.Repeat("x", 60<<10)+
			`":1},"s":null,"t":null}`))
		time.Sleep(time.Minute)
		return 0
	case "fds":
		fmt.Println("fds " + strings.Join(fds, " "))
	case "env":
		for _, kv := range os.Environ() {
			name, _, _ := strings.Cut(kv, "=")
			fmt.Println("env " + name)
		}
	case "noise":
		// What a C library's printf does: straight to descriptor 1, mid-protocol.
		fmt.Print("\x00\x00\x00\x05hello not a frame\n")
	}
	send(voiceipc.OpHello, voiceipc.Hello{Version: version})

	switch mode {
	case "oversized":
		_ = ipc.WriteEncoded(out, append([]byte(`{"op":3,"d":{"state":"ready","reason":"`),
			bytes.Repeat([]byte("a"), voiceipc.MaxWorkerFrame)...))
	case "garbage":
		_, _ = out.Write([]byte("\x00\x00\x00\x08not json"))
	case "unknownop":
		send(99, struct{}{})
	case "daemonop":
		send(voiceipc.OpJoin, byVoice)
	case "badstate":
		send(voiceipc.OpState, voiceipc.State{State: "dancing"})
	case "baddevices":
		send(voiceipc.OpDevices, voiceipc.Devices{Microphone: voiceipc.Device{State: "deaf"},
			Speakers: voiceipc.Device{State: voiceipc.DeviceOpen}})
	case "flood":
		for range 10 * framesPerSecond {
			send(voiceipc.OpState, voiceipc.State{State: voiceipc.StateConnecting})
		}
	case "printflood":
		line := strings.Repeat("x", 4096) + "\n"
		for range 4096 {
			if _, err := os.Stderr.WriteString(line); err != nil {
				break
			}
		}
	case "exit3":
		return 3
	case "deaf":
		// Says who it is, then never reads its control pipe again.
		time.Sleep(time.Minute)
		return 0
	case "nonewline":
		chunk := strings.Repeat("x", 64<<10)
		for range 1 << 12 {
			if _, err := os.Stderr.WriteString(chunk); err != nil {
				break
			}
		}
		time.Sleep(time.Minute)
	case "shortlines":
		// Under the byte bound, and a log entry each. Empty lines make none.
		for range 20000 {
			_, _ = os.Stdout.WriteString("x\n")
		}
	case "closepipe":
		// Closes its pipe and stays: the daemon must not wait on it for ever.
		_ = out.Close()
		time.Sleep(time.Minute)
		return 0
	}

	// A correct worker from here, with a few modes that break it at a step. Like the real one, it takes no
	// RIGHTS, SUBSCRIBE, PROCESSING or INPUT before its ANSWER, and says the daemon broke the protocol.
	answered := false
	for {
		f, err := voiceipc.Read(in, voiceipc.MaxDaemonFrame)
		if err != nil {
			if mode == "stubborn" {
				time.Sleep(time.Minute)
			}
			return 0
		}
		switch f.Op {
		case voiceipc.OpJoin:
			switch mode {
			case "processing":
				// Says what the join asked of its audio processing, into the daemon's log.
				var j voiceipc.Join
				if ipc.Decode(f, &j) != nil {
					return 9
				}
				fmt.Printf("processing %t %t %t\n", j.Processing.EchoCancellation, j.Processing.NoiseSuppression,
					j.Processing.AutoGain)
			case "inputs":
				// Says how the join lets the microphone through (M35), into the daemon's log.
				var j voiceipc.Join
				if ipc.Decode(f, &j) != nil {
					return 9
				}
				fmt.Printf("input %s %t\n", j.Input.Mode, j.Input.Held)
			case "panic":
				panic("a decoder fed something that is not Opus")
			case "endearly":
				send(voiceipc.OpState, voiceipc.State{State: voiceipc.StateEnded, Reason: "no route to the voice server"})
				return 0
			case "stateFirst":
				send(voiceipc.OpState, voiceipc.State{State: voiceipc.StateConnecting})
				continue
			}
			send(voiceipc.OpOffer, voiceipc.Offer{SDP: "v=0\r\nstandin\r\n"})
		case voiceipc.OpRights, voiceipc.OpSubscribe, voiceipc.OpProcessing, voiceipc.OpInput:
			if !answered {
				send(voiceipc.OpState, voiceipc.State{State: voiceipc.StateEnded, Reason: "the daemon broke the protocol"})
				return 1
			}
		}
		switch f.Op {
		case voiceipc.OpAnswer:
			answered = true
			send(voiceipc.OpState, voiceipc.State{State: voiceipc.StateConnecting})
			if mode == "neverready" || mode == "endsasleft" {
				continue
			}
			if mode == "devasking" { // macOS's question, asked as the call starts, before it is up
				send(voiceipc.OpDevices, voiceipc.Devices{Microphone: voiceipc.Device{State: voiceipc.DeviceAsking},
					Speakers: voiceipc.Device{State: voiceipc.DeviceOpening}})
			}
			send(voiceipc.OpState, voiceipc.State{State: voiceipc.StateReady})
			dev := func(mic, spk, why string) voiceipc.Devices {
				return voiceipc.Devices{Microphone: voiceipc.Device{State: mic, Reason: why},
					Speakers: voiceipc.Device{State: spk}}
			}
			switch mode {
			case "devopen": // the microphone's first frame a moment after ready, then unplugged mid-call
				send(voiceipc.OpDevices, dev(voiceipc.DeviceOpening, voiceipc.DeviceOpening, ""))
				time.Sleep(300 * time.Millisecond)
				send(voiceipc.OpDevices, dev(voiceipc.DeviceOpen, voiceipc.DeviceOpen, ""))
				time.Sleep(300 * time.Millisecond)
				send(voiceipc.OpDevices, dev(voiceipc.DeviceFailed, voiceipc.DeviceOpen,
					"it stopped delivering audio \x1b[31m"))
			case "devneither":
				// The ended state names the devices, which the DEVICES before it need not have reached the daemon.
				none := voiceipc.Device{State: voiceipc.DeviceNoSession, Reason: "nobody is logged in"}
				send(voiceipc.OpState, voiceipc.State{State: voiceipc.StateEnded,
					Reason:  "neither the microphone nor the speakers can be used: nobody is logged in",
					Devices: &voiceipc.Devices{Microphone: none, Speakers: none}})
				return 0
			case "devfailedlate": // both failing, the speakers only after their first frame: the call goes on
				d := dev(voiceipc.DeviceNoDevice, voiceipc.DeviceNoDevice, "a stand-in")
				send(voiceipc.OpDevices, d)
				time.Sleep(300 * time.Millisecond)
				d.Decided = true
				send(voiceipc.OpDevices, d)
			case "devclaims": // the devices working, and the status's devices failing as an end comes from elsewhere
				send(voiceipc.OpDevices, dev(voiceipc.DeviceOpen, voiceipc.DeviceOpen, ""))
				time.Sleep(100 * time.Millisecond)
				send(voiceipc.OpDevices, dev(voiceipc.DeviceNoSession, voiceipc.DeviceNoSession, "a stand-in"))
				send(voiceipc.OpState, voiceipc.State{State: voiceipc.StateEnded, Reason: "their end"})
				return 0
			case "endsilently": // ended as the microphone is waited for, saying nothing
				send(voiceipc.OpState, voiceipc.State{State: voiceipc.StateEnded})
				return 0
			}
			if mode == "devdropped" {
				// The devices working, then both on the stand-in as the session ends mid-call, which leaves the
				// call up, then the voice server ending it, saying why as it does for an end the instance chose.
				send(voiceipc.OpDevices, dev(voiceipc.DeviceOpen, voiceipc.DeviceOpen, ""))
				time.Sleep(200 * time.Millisecond)
				send(voiceipc.OpDevices, dev(voiceipc.DeviceNoSession, voiceipc.DeviceNoSession, "nobody is logged in"))
				time.Sleep(100 * time.Millisecond)
				send(voiceipc.OpState, voiceipc.State{State: voiceipc.StateEnded,
					Reason: "you may no longer join this voice channel"})
				return 0
			}
			if mode == "lostonce" {
				// Its first call's connection is lost a moment after it is up, as ICE giving up or a voice
				// server closing it saying nothing ends a real one (M36): the file named marks that one ran.
				mark := os.Getenv(standinMarkVariable)
				if _, err := os.Stat(mark); err != nil {
					_ = os.WriteFile(mark, nil, 0o600)
					time.Sleep(100 * time.Millisecond)
					send(voiceipc.OpState, voiceipc.State{State: voiceipc.StateEnded,
						Reason: "the connection to the voice server failed", Lost: true})
					return 0
				}
			}
			if mode == "dropcall" {
				send(voiceipc.OpState, voiceipc.State{State: voiceipc.StateEnded,
					Reason: "the voice server closed the call \x1b[31m"})
				return 0
			}
			if mode == "crashincall" {
				os.Exit(2)
			}
			if mode == "crashlater" {
				// Crashes in every call, a moment after it is up.
				time.Sleep(100 * time.Millisecond)
				os.Exit(2)
			}
			if mode == "crashonce" {
				// Crashes in its first call alone, a moment after it is up: the file named marks that one ran.
				mark := os.Getenv(standinMarkVariable)
				if _, err := os.Stat(mark); err != nil {
					_ = os.WriteFile(mark, nil, 0o600)
					time.Sleep(100 * time.Millisecond)
					os.Exit(2)
				}
			}
			if mode == "speaksbadly" { // a speaker that is no user id, a moment after the call is up
				time.Sleep(200 * time.Millisecond)
				send(voiceipc.OpSpeaking, voiceipc.Speaking{Users: []string{"seven"}})
			}
			if mode == "dspbadly" { // a stage running in a processing that failed
				time.Sleep(200 * time.Millisecond)
				send(voiceipc.OpDSP, voiceipc.DSP{State: voiceipc.DSPFailed, Reason: "r", AutoGain: true})
			}
			if mode == "downlink" || mode == "downlinklifts" { // the downlink lowering the call once it is up (M36a)
				// Its devices first, so that the join answers at once rather than after its wait for them.
				send(voiceipc.OpDevices, dev(voiceipc.DeviceOpen, voiceipc.DeviceOpen, ""))
				time.Sleep(100 * time.Millisecond)
				send(voiceipc.OpDownlink, voiceipc.Downlink{Bitrate: 128_000, Measurable: true})
				send(voiceipc.OpDownlink, voiceipc.Downlink{Bitrate: 40_000, Limited: true, Loss: 0.09, QueueMs: 140,
					Measurable: true})
				send(voiceipc.OpSending, voiceipc.Sending{Bitrate: 40_000, Lowered: true})
				if mode == "downlinklifts" { // and lifting the limit a moment later
					time.Sleep(time.Second)
					send(voiceipc.OpDownlink, voiceipc.Downlink{Bitrate: 128_000, Loss: 0.01, Measurable: true})
					send(voiceipc.OpSending, voiceipc.Sending{Bitrate: 128_000})
				}
			}
			if mode == "downlinklost" {
				// Its first call is lowered for its downlink, then its connection is lost (M36a's /code-review):
				// the file named marks that one ran.
				mark := os.Getenv(standinMarkVariable)
				if _, err := os.Stat(mark); err != nil {
					_ = os.WriteFile(mark, nil, 0o600)
					send(voiceipc.OpDevices, dev(voiceipc.DeviceOpen, voiceipc.DeviceOpen, ""))
					send(voiceipc.OpDownlink, voiceipc.Downlink{Bitrate: 40_000, Limited: true, Loss: 0.09,
						Measurable: true})
					send(voiceipc.OpSending, voiceipc.Sending{Bitrate: 40_000, Lowered: true})
					time.Sleep(500 * time.Millisecond)
					send(voiceipc.OpState, voiceipc.State{State: voiceipc.StateEnded,
						Reason: "the connection to the voice server failed", Lost: true})
					return 0
				}
			}
			if mode == "downlinkbadly" { // a limit that nothing measured
				time.Sleep(100 * time.Millisecond)
				send(voiceipc.OpDownlink, voiceipc.Downlink{Bitrate: 40_000, Limited: true})
			}
			if mode == "sendingbadly" { // a voice lowered under the voice server's floor
				time.Sleep(100 * time.Millisecond)
				send(voiceipc.OpSending, voiceipc.Sending{Bitrate: 16_000, Lowered: true})
			}
			if mode == "dspfails" { // a processing that failed, which stays off for the rest of the call
				send(voiceipc.OpDSP, voiceipc.DSP{State: voiceipc.DSPFailed, Reason: "the chain trapped"})
			}
			if mode == "speaks" || mode == "dspsilent" || mode == "micfails" { // who speaks, and the processing as the join asked it, once up (M34)
				// Its devices, as a worker with some says them: in micfails, a microphone that failed, so no
				// frame takes a change of processing up (M34's second /code-review).
				mic := voiceipc.Device{State: voiceipc.DeviceOpen}
				if mode == "micfails" {
					mic = voiceipc.Device{State: voiceipc.DeviceFailed, Reason: "unplugged"}
				}
				send(voiceipc.OpDevices, voiceipc.Devices{Microphone: mic, Speakers: voiceipc.Device{State: voiceipc.DeviceOpen}})
				send(voiceipc.OpSpeaking, voiceipc.Speaking{Users: []string{"7"}})
				send(voiceipc.OpDSP, voiceipc.DSP{State: voiceipc.DSPRunning, EchoCancellation: true,
					NoiseSuppression: true, AutoGain: true})
			}
		case voiceipc.OpRights:
			// Says the rights it was sent as its microphone's reason, which the daemon keeps in the status:
			// the test's way of seeing what reached the worker (M33).
			var r voiceipc.Rights
			if ipc.Decode(f, &r) != nil {
				return 9
			}
			send(voiceipc.OpDevices, voiceipc.Devices{
				Microphone: voiceipc.Device{State: voiceipc.DeviceOpen, Reason: fmt.Sprintf("send=%t hear=%t", r.Send, r.Hear)},
				Speakers:   voiceipc.Device{State: voiceipc.DeviceOpen}})
		case voiceipc.OpSubscribe:
			// Says the subscription it was sent as a processing that failed, which the daemon keeps in the
			// status: the test's way of seeing what reached the worker, as RIGHTS has the microphone (M34).
			var sub voiceipc.Subscribe
			if ipc.Decode(f, &sub) != nil {
				return 9
			}
			cap := "none"
			if sub.Cap != nil {
				cap = fmt.Sprint(*sub.Cap)
			}
			send(voiceipc.OpDSP, voiceipc.DSP{State: voiceipc.DSPFailed,
				Reason: fmt.Sprintf("drop=%s cap=%s", strings.Join(sub.Drop, ","), cap)})
		case voiceipc.OpProcessing:
			// The processing it was asked for, as running, after a moment's rebuilding as the worker's is
			// (M34); never, as a worker whose report is lost, with dspsilent, or one whose processing failed and
			// stays off, with dspfails.
			var p voiceipc.Processing
			if ipc.Decode(f, &p) != nil {
				return 9
			}
			// With micfails no frame comes to take it up, as with a worker whose microphone failed.
			if mode == "dspsilent" || mode == "dspfails" || mode == "micfails" {
				continue
			}
			time.Sleep(300 * time.Millisecond)
			send(voiceipc.OpDSP, voiceipc.DSP{State: voiceipc.DSPRunning, EchoCancellation: p.Processing.EchoCancellation,
				NoiseSuppression: p.Processing.NoiseSuppression, AutoGain: p.Processing.AutoGain})
		case voiceipc.OpInput:
			// Says every input it was sent, in order, into the daemon's log (M35).
			var in voiceipc.Input
			if ipc.Decode(f, &in) != nil || in.Check() != nil {
				return 9
			}
			fmt.Printf("input %s %t\n", in.Mode, in.Held)
		case voiceipc.OpLeave:
			if mode == "stubborn" {
				continue
			}
			if mode == "endsasleft" { // its devices ending the call as the daemon gives up on it
				none := voiceipc.Device{State: voiceipc.DeviceNoSession}
				send(voiceipc.OpState, voiceipc.State{State: voiceipc.StateEnded,
					Reason:  "neither the microphone nor the speakers can be used",
					Devices: &voiceipc.Devices{Microphone: none, Speakers: none}})
				return 0
			}
			send(voiceipc.OpState, voiceipc.State{State: voiceipc.StateEnded, Reason: "left"})
			return 0
		}
	}
}

// listFDs is the open descriptors on Linux, each as number=target, but two this process opened itself: the
// one reading the list, closed by the time its link is read, and the cgroup file Go's runtime keeps open
// from start to follow the CPU limit (GOMAXPROCS, since Go 1.25). Elsewhere it is nothing.
func listFDs() []string {
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		target, err := os.Readlink(filepath.Join("/proc/self/fd", e.Name()))
		if err != nil || strings.HasPrefix(target, "/sys/fs/cgroup/") {
			continue
		}
		out = append(out, e.Name()+"="+target)
	}
	num := func(s string) int { n, _ := strconv.Atoi(s[:strings.IndexByte(s, '=')]); return n }
	sort.Slice(out, func(i, j int) bool { return num(out[i]) < num(out[j]) })
	return out
}

// standinParent is a daemon in miniature: it starts a correct stand-in worker, prints its pid, and waits to
// be killed. The orphan test kills it and watches the worker go.
func standinParent() int {
	exe, err := os.Executable()
	if err != nil {
		return 9
	}
	w, err := Start(context.Background(), Options{Program: exe, Version: "0.4.0", Log: zerolog.Nop(),
		Env: []string{standinVariable + "=good"}})
	if err != nil {
		fmt.Println("error " + err.Error())
		return 9
	}
	fmt.Println("worker " + strconv.Itoa(w.PID()))
	time.Sleep(time.Minute)
	return 0
}

// logBuffer is a log the test reads while the worker writes it.
type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

// String is the log as written.
func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// lines are the log's entries, decoded.
func (l *logBuffer) lines() []map[string]any {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []map[string]any
	for _, raw := range bytes.Split(l.buf.Bytes(), []byte("\n")) {
		var m map[string]any
		if json.Unmarshal(raw, &m) == nil {
			out = append(out, m)
		}
	}
	return out
}

// workerLines are the lines the worker printed, as the daemon logged them.
func (l *logBuffer) workerLines() []string {
	var out []string
	for _, m := range l.lines() {
		if m["message"] == "voice worker" {
			s, _ := m["line"].(string)
			out = append(out, s)
		}
	}
	return out
}

var errTimeout = errors.New("timed out")

func within(d time.Duration, ch <-chan struct{}) error {
	select {
	case <-ch:
		return nil
	case <-time.After(d):
		return errTimeout
	}
}
