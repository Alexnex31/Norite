// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/sdp/v3"
	"github.com/pion/webrtc/v4"

	"github.com/Alexnex31/Norite/daemon/voiceipc"
	"github.com/Alexnex31/Norite/voiceworker/internal/audio"
	"github.com/Alexnex31/Norite/voiceworker/internal/congestion"
	"github.com/Alexnex31/Norite/voiceworker/internal/dsp"
	"github.com/Alexnex31/Norite/voiceworker/internal/jitter"
	"github.com/Alexnex31/Norite/voiceworker/internal/opus"
)

// The call's audio, from the moment the SFU says ready (M29):
//
//	microphone → AEC → RNNoise → AGC → encode → RTP with the audio level → the track
//	each slot → jitter buffer → its decoder, reset when the slot changes sender, made at its first packet
//	and closed after ten seconds of silence → mix → speakers
//	                                                                                 ↳ the AEC's reference
//
// The device's clock drives both directions (internal/audio), so the speakers' requests are what pace
// the jitter buffers and nothing here keeps time of its own.
//
// The DSP (M30) runs in send, the one goroutine that enters its instance, and is fed both directions there:
// what the speakers played reaches it through a ring the mix writes, and each captured frame is stamped
// with how much had been played when it was recorded. Before processing a frame, send hands the echo
// canceller what was played up to its stamp. AEC3 queues what it is handed and takes one played frame per
// recorded frame, in order, so what pairs the two directions is the order and the count, not when the
// calls are made.
//
// The stamp is what keeps a sender running behind from handing over more: rendering everything played so
// far put what it was behind by in AEC3's render buffer, and AEC3 resets its delay estimate when that
// stays above 32 ms for a second (DetectExcessRenderBlocks), two frames (M30 /code-review). The stamp was
// in the plan, was removed when no test could see it, and is back with the test that does
// (TestASenderBehindRendersOnlyUpToTheFrame).
//
// What would lose the pairing is a recorded frame dropped on the way, which shifts every later one against
// its reference until AEC3 reconverges: measured, starving the sender with M29's queue left 13 dB of echo
// canceled where this design cancels 57 (TestEchoStaysCanceledWhenTheSenderFallsBehind). So no frame is
// dropped before the DSP. A sender that falls behind runs the DSP on every frame and leaves the encoder to
// skip, which is what keeps what is sent close to the microphone.

const (
	// stuckDecode is how long one decode may run before the call ends. libopus's work per packet is
	// bounded by the format, so only a bug reaches it, and a call into WebAssembly cannot be interrupted
	// (ADR 0036): ending the call ends the worker, which is what frees the core.
	stuckDecode = time.Second
	// idleDecoder is how many frames of silence close a slot's decoder: ten seconds, a starting point
	// (M36a's D8), so its 1 MiB follows who speaks and not the room, and a pause for breath keeps it.
	idleDecoder = 500
	// captureQueue is how far behind the microphone the encoder may fall: a frame with this many others
	// waiting behind it is processed and not encoded, which bounds what is sent to 80 ms behind once the
	// queue drains. M29 dropped the oldest frame from the queue instead, which the DSP cannot afford
	// (above). Never two frames in a row: a sender too slow for real time keeps the queue full, and would
	// otherwise skip every frame and send nothing.
	captureQueue = 4
	// slowDSP is how many frames in a row the sender may take with captureQueue others waiting before the
	// DSP is judged too slow for this machine and dropped for the rest of the call. Skipping cannot drain a
	// queue the DSP alone keeps full: it filled to captureBacklog, 320 ms behind the microphone, and the far
	// end, sent half the frames, heard nothing (M30 /code-review). Half a second, which a sender that
	// merely stalled has drained long before.
	slowDSP = 25
	// captureBacklog is how many captured frames wait for send before the oldest is dropped after all: as
	// much as the reference ring holds, past which the reference is lost anyway.
	captureBacklog = refFrames
	// refFrames is how much of what the speakers played the ring keeps for the echo canceller: 320 ms, four
	// times the queue's depth. A sender further behind than that renders from the oldest it still holds.
	refFrames = 16
	// voiceProbability is the probability from RNNoise past which a frame is a voice, for RFC 6464's V flag.
	// M35's gate opens at it, and keeps the hysteresis this does not (gate.go).
	voiceProbability = 0.5
	// closeWithin bounds closing the audio, so the connection's goodbye still fits in the worker's 2 s
	// after it: half a second here, then GracefulClose's one.
	closeWithin = 500 * time.Millisecond
)

type media struct {
	s      *Session
	codec  opus.Codec
	enc    opus.Encoder
	track  interface{ WriteRTP(*rtp.Packet) error } // the session's track; a test's recorder
	lossy  func() bool
	frames chan captureFrame
	// free holds the buffers of frames send is done with, for captured to fill again rather than allocate one
	// a frame on the device's callback.
	free chan []int16
	// captures counts the frames the microphone delivered, which numbers each; captured alone writes it.
	captures uint64
	stop     chan struct{}
	sent     sync.WaitGroup

	// The DSP, all of it send's but ref. send takes the module up once it has compiled (taken), and makes
	// the chain then; until it has, and once the chain has failed or if it could not start, the call goes on
	// with its audio unprocessed. ref is what the mix played; rendered is how much of it send has handed the
	// chain; raw is the frame as captured, put back when the chain fails partway through it.
	module   dsp.Module
	chain    dsp.Chain
	taken    bool
	ref      refRing
	rendered uint64
	raw      [audio.FrameSamples]int16
	overruns atomic.Int64
	// noRef is set once the call will have no chain, so the speakers stop writing a reference nobody reads.
	noRef atomic.Bool
	// settings is which stages the chain runs, send's, and echo whether that includes the echo canceller,
	// which the speakers read (M34: a PROCESSING makes a new chain, and never brings back one that failed).
	settings dsp.Settings
	echo     atomic.Bool
	// frame counts the frames send has processed, and remadeAt is the one the chain was last made again at
	// for a change, once remade is set: changes are taken up reconfigureFrames apart. Counted here, never off
	// the reference's stamp, which stands still while echo cancellation is off: spaced by it, a change after
	// turning echo cancellation off was never taken up (M34's Mac pass).
	frame, remadeAt uint64
	remade          bool
	// chainFrames counts the frames the chain in use has processed, so the gate knows RNNoise's warm-up from
	// its judgment (M35).
	chainFrames int
	// gate decides which frames are sent, and lead holds the ones it kept back last, for an opening to send
	// ahead of itself; leadN is how many it holds, the newest last (M35, gate.go).
	gate  gate
	lead  [leadFrames]leadFrame
	leadN int
	// seq and twseq number the packets sent, and talking is whether the last frame was sent, so the next
	// after a gap starts a talk-spurt.
	seq, twseq uint16
	talking    bool
	out        []byte
	// skipped counts the frames send processed and did not encode for being behind, dropped those the
	// queue lost before send took them; gated those the gate kept back (M35).
	skipped, dropped, gated atomic.Int64
	// The bitrate and the loss the encoder is set to, send's alone, and what the bitrate was over the
	// frames sent, for the close's log line.
	bitrate, lossPercent    int
	rateMin, rateMax, rateN int
	rateSum                 int64

	// mu is held by every decode and by the mix, so that closing the codec never pulls an instance out
	// from under a call in progress.
	mu       sync.Mutex
	closed   bool
	slots    []*slot
	attachMu sync.Mutex
	attached int

	devMu             sync.Mutex
	capture, playback io.Closer
	// capHeard and playHeard are when each device last called back, and capFirst and playFirst are closed
	// at its first frame, for its watch (devices.go).
	capHeard, playHeard atomic.Int64
	capFirst, playFirst chan struct{}
	stopOnce, closeOnce sync.Once
	// decoding, encoding and dspCall are when the call into the codec or the DSP in progress started, as
	// nanoseconds past base plus one, or zero. Measured from base so the watchdog runs on the monotonic clock: a wall
	// clock stepped by NTP or a resume would end a healthy call, or never end a stuck one.
	base                        time.Time
	decoding, encoding, dspCall atomic.Int64
	mix                         [audio.FrameSamples]int32
}

type slot struct {
	buf *jitter.Buffer
	// dec is the slot's decoder while somebody speaks into it, made by receive at the slot's first packet
	// and closed by the mix after idleDecoder frames of silence (M36a): a slot is one per other person in a
	// full room, nineteen, and an instance holds 1 MiB. decMu guards the field and nothing longer; only the
	// mix decodes, under mu. idle counts the silent frames, the mix's.
	decMu sync.Mutex
	dec   opus.Decoder
	idle  int
	pcm   []int16 // decoded and not yet played; at most one packet's worth past a frame
	// from is whose samples pcm holds, and fromOK whether anybody's: every one of them is one sender's,
	// since a change of sender empties it.
	from   uint32
	fromOK bool
	tmp    []int16
	errs   int
	// resets counts the decoder's resets, one per sender the slot changed to; levels the packets that
	// arrived with an audio level, voiced those of them whose V flag was set, and loudness the sum of their
	// levels, in -dBov.
	resets           int
	levels           atomic.Int64
	voiced, loudness atomic.Int64
}

// startMedia starts both directions. A codec that cannot start ends the call, since it is a bug and no
// audio can cross either way. A device that cannot open does not by itself: the call goes on without that
// direction, and the devices' state says why (devices.go).
func (s *Session) startMedia(ctx context.Context) error {
	codec, err := s.awaitCodec(ctx)
	if err != nil {
		go func() { // the call ends, and the DSP compiled for it goes with it
			if d, _ := s.awaitDSP(context.Background()); d != nil {
				_ = d.Close(context.Background())
			}
		}()
		return err
	}
	// The DSP is not awaited: it compiles in about 200 ms, twice the codec, and send takes it up when it is
	// ready, so it never holds back a call's first words.
	m := &media{s: s, codec: codec, track: s.track, lossy: s.opts.Lossy,
		frames: make(chan captureFrame, captureBacklog), free: make(chan []int16, captureBacklog+2),
		stop: make(chan struct{}), base: time.Now(), capFirst: make(chan struct{}), playFirst: make(chan struct{}),
		settings: s.ctl.wanted(s.processing)}
	m.echo.Store(m.settings.EchoCancellation)
	if s.dspDone != nil {
		s.ctl.reportDSP(voiceipc.DSP{State: voiceipc.DSPStarting})
	}
	eo := opus.DefaultEncoderOptions()
	// The channel's bitrate, as Accept clamped it (M33), which the controller never exceeds.
	eo.Bitrate = s.bitrate
	m.bitrate, m.lossPercent = eo.Bitrate, eo.LossPercent
	if m.enc, err = codec.NewEncoder(ctx, eo); err != nil {
		m.closeDSP()
		_ = codec.Close(ctx)
		return err
	}
	for range s.slotCount() {
		m.slots = append(m.slots, &slot{buf: jitter.New(),
			pcm: make([]int16, 0, opus.MaxDecodeSamples+audio.FrameSamples), tmp: make([]int16, opus.MaxDecodeSamples)})
	}
	m.sent.Add(2)
	go m.send()
	go m.watch()
	if !s.adopt(m) {
		m.close() // the call closed while the codec compiled
		return nil
	}
	m.openDevices(ctx, s.opts.Device)
	return nil
}

// openDevices opens the speakers and the microphone, keeps each only if the call has not closed
// meanwhile, and watches each it kept. The microphone waits for an audio.Authorizer's answer first, which
// authorize has reported. close stops the call before it reads them under devMu, and a device opened
// after that sees the stop and closes itself here. So no device is opened for a call already left, and a
// leave never waits on a driver that is slow to open. A device whose Close outruns close's bound is closed
// by the worker's exit, which follows its call, and the daemon reports the call left once the worker is
// reaped.
func (m *media) openDevices(ctx context.Context, dev audio.Device) {
	keep := func(c io.Closer, at *io.Closer) bool {
		m.devMu.Lock()
		late := m.stopped()
		if !late {
			*at = c
		}
		m.devMu.Unlock()
		// Closed outside devMu: a device's Close can wait on a callback a stuck decode holds, and close
		// takes devMu before anything it bounds.
		if late {
			_ = c.Close()
		}
		return !late
	}
	if m.stopped() {
		return
	}
	if p, err := dev.Play(ctx, m.fill); err != nil {
		m.s.logf("the speakers could not be opened, so nothing will be heard: %v", err)
		m.s.devs.set(speakers, deviceOf(err), true)
	} else if keep(p, &m.playback) {
		m.s.devs.open(speakers)
		go m.watchDevice(speakers, p, &m.playHeard, m.playFirst)
	}
	if m.s.authDone != nil {
		select {
		case <-m.s.authDone:
		case <-m.stop:
			return
		}
		if m.s.authErr != nil {
			return // refused, and said so, or the question given up with the call
		}
	}
	if m.stopped() {
		return
	}
	if c, err := dev.Capture(ctx, m.captured); err != nil {
		m.s.logf("the microphone could not be opened, so nothing will be sent: %v", err)
		m.s.devs.set(microphone, deviceOf(err), true)
	} else if keep(c, &m.capture) {
		m.s.devs.open(microphone)
		go m.watchDevice(microphone, c, &m.capHeard, m.capFirst)
	}
}

func (m *media) stopped() bool {
	select {
	case <-m.stop:
		return true
	default:
		return false
	}
}

// attach gives a slot's track the next slot of the mix, and drains one past them, which an SFU offering
// more slots than were asked for would send.
func (m *media) attach(tr remote) {
	// Not under mu, which a stuck decode holds: a track arriving then would wait for ever, unread.
	m.attachMu.Lock()
	var sl *slot
	index := m.attached
	if m.attached < len(m.slots) {
		sl = m.slots[m.attached]
		m.attached++
	}
	m.attachMu.Unlock()
	if sl == nil {
		drain(tr.tr)
		return
	}
	exts := tr.rcv.GetParameters().HeaderExtensions
	m.receive(tr.tr, receivedIDs{level: audioLevelID(exts), wide: extensionID(exts, sdp.TransportCCURI),
		sendTime: extensionID(exts, sdp.ABSSendTimeURI)}, index, sl)
}

// receivedIDs are the extensions a slot's packets carry, each zero when the answer left it out: the audio
// level, and the downlink's transport-wide number and send time (M36a).
type receivedIDs struct{ level, wide, sendTime uint8 }

// leadFrame is a frame the gate kept back, processed, with its place and whether it held a voice.
type leadFrame struct {
	pcm   [audio.FrameSamples]int16
	n     uint64
	voice bool
}

// captureFrame is a frame as the microphone delivered it, which one it was, and how many frames the
// speakers had played when it was.
type captureFrame struct {
	pcm    []int16
	n      uint64
	played uint64
}

// captured hands a frame to send without ever waiting on it: the device's goroutine must not stall, so
// past captureBacklog the oldest frame waiting is dropped, and the echo canceller reconverges across it. The
// frame is copied into a buffer send gave back, and one is made only when none is free, which after the
// call's first frames is never.
func (m *media) captured(pcm []int16) {
	m.heard(&m.capHeard, m.capFirst)
	var buf []int16
	select {
	case buf = <-m.free:
	default:
	}
	f := captureFrame{pcm: append(buf[:0], pcm...), n: m.captures, played: m.ref.count()}
	m.captures++
	for {
		select {
		case <-m.stop:
			return
		case m.frames <- f:
			return
		default:
			select {
			case old := <-m.frames:
				m.dropped.Add(1)
				m.giveBack(old.pcm)
			default:
			}
		}
	}
}

// giveBack hands a frame's buffer back for captured to fill again, once nothing reads it.
func (m *media) giveBack(pcm []int16) {
	if pcm == nil {
		return
	}
	select {
	case m.free <- pcm:
	default:
	}
}

// send encodes each captured frame and writes it to the track. A frame DTX reduced to a packet of two
// bytes or fewer is not sent, as WebRTC's own Opus sender does not: the timestamp moves on, the sequence
// number does not, and the far end's jitter buffer reads the gap as silence rather than loss.
//
// The timestamp is the frame's place in what the microphone delivered, so a frame skipped or dropped
// leaves the same gap. Counting only the frames sent made a sender slower than real time send a stream
// whose timestamps ran at half the clock's speed: the far end's buffer, playing it at the clock's speed,
// found every packet late and played silence (M30 /code-review).
func (m *media) send() {
	defer m.sent.Done()
	skipped, behind := false, 0
	m.out = make([]byte, opus.MaxPacket)
	// The frame before this one, whose buffer is given back as the next arrives: every way out of an
	// iteration is done with it by then, a lead-in included, which keep copies.
	var done []int16
	for {
		var f captureFrame
		select {
		case <-m.stop:
			return
		case f = <-m.frames:
		}
		m.giveBack(done)
		pcm := f.pcm
		done = pcm
		if m.s.opts.stall != nil {
			m.s.opts.stall()
		}
		voice, judged := m.process(pcm, f.played)
		// Every frame is decided, sent or not, so the gate's hang-over counts the frames as they came.
		send, opened := m.gate.step(gateInput{ptt: m.s.ptt.Load(), held: m.s.held.Load(),
			presses: m.s.presses.Load(), voice: voice, judged: judged,
			warming: m.chain != nil && m.chainFrames <= warmFrames})
		// Read once, so that the DSP's judgment and the skip below agree on this frame.
		waiting := len(m.frames)
		// Counted only while a chain runs: a backlog from before the DSP was taken up is not the DSP's.
		if waiting < captureQueue || m.chain == nil {
			behind = 0
		} else if behind++; behind >= slowDSP {
			why := "the audio processing is slower than real time on this machine, so the rest of the call " +
				"goes unprocessed"
			m.s.logf("%s", why)
			m.dropChain(why)
			behind = 0
		}
		if waiting >= captureQueue && !skipped {
			// Behind: this frame has been through the DSP, which keeps it in step, and is not sent: no
			// packet, and a gap in the timestamps the far end hears as silence.
			skipped = true
			m.skipped.Add(1)
			continue
		}
		skipped = false
		// Not allowed to send (M33): a server mute, no SPEAK, or the person's own mute. The frame has been
		// through the DSP, which stays converged, and nothing is encoded; the far end hears the gap as
		// silence, and the next packet starts a talk-spurt. Nor is it kept for a lead-in, which would send it
		// once the mute lifts.
		if m.s.mayNotSend.Load() {
			m.talking = false
			continue
		}
		voiced := voice >= voiceProbability || !judged
		if !send {
			m.keep(pcm, f.n, voiced)
			m.gated.Add(1)
			m.talking = false
			continue
		}
		if err := m.adapt(); err != nil {
			m.s.end(voiceipc.CutReason("the encoder could not be adjusted to the network: " + err.Error()))
			return
		}
		if opened {
			// The frames just before the opening, oldest first, if they lead up to it without a gap: a frame
			// skipped for being behind or captured under a mute is never kept, so what is kept from before
			// one is never sent across it.
			for i := range m.leadN {
				l := &m.lead[i]
				if l.n+uint64(m.leadN-i) != f.n {
					continue
				}
				if !m.emit(l.pcm[:], l.n, l.voice) {
					return
				}
			}
		}
		m.leadN = 0
		if !m.emit(pcm, f.n, voiced) {
			return
		}
	}
}

// keep holds a frame the gate kept back, for an opening to send ahead of itself.
func (m *media) keep(pcm []int16, n uint64, voice bool) {
	if m.leadN == leadFrames {
		copy(m.lead[:], m.lead[1:])
		m.leadN--
	}
	l := &m.lead[m.leadN]
	copy(l.pcm[:], pcm)
	l.n, l.voice = n, voice
	m.leadN++
}

// emit encodes frame n and writes it to the track, unless DTX made it a packet of two bytes or fewer. It
// reports false once the call has ended on an encoder that failed.
func (m *media) emit(pcm []int16, n uint64, voice bool) bool {
	var size int
	err := m.clocked(&m.encoding, func() (e error) { size, e = m.enc.Encode(pcm, m.out); return })
	if err != nil {
		m.s.end(voiceipc.CutReason("the microphone's audio could not be encoded: " + err.Error()))
		return false
	}
	frameTS := uint32(n * audio.FrameSamples) //nolint:gosec // RTP's timestamp wraps, as it is meant to
	if size <= 2 {
		m.talking = false
		return true
	}
	p := rtp.Packet{Header: rtp.Header{Version: 2, Marker: !m.talking, SequenceNumber: m.seq, Timestamp: frameTS},
		Payload: m.out[:size]}
	m.seq++
	m.talking = true
	if id := m.s.levelID(); id != 0 {
		// Both read the frame as processed, which is what is sent: the level after AGC2.
		if b, err := (rtp.AudioLevelExtension{Level: Level(pcm), Voice: voice}).Marshal(); err == nil {
			_ = p.SetExtension(id, b)
		}
	}
	// Numbered and noted as sent before a test's loss drops it, so that the feedback sees the gap, as it
	// would a packet the network lost.
	if id := m.s.twccID(); id != 0 {
		_ = p.SetExtension(id, []byte{byte(m.twseq >> 8), byte(m.twseq)})
		m.s.cc.Sent(m.twseq, time.Now())
		m.twseq++
	}
	m.noteRate()
	if m.lossy != nil && m.lossy() {
		return true
	}
	// An error is a track not yet bound or already closed; the call's own state says which.
	_ = m.track.WriteRTP(&p)
	return true
}

// adapt sets the encoder to the bitrate and the loss the controller asks for, when either has changed.
// Each is a call into the codec's instance, so the watchdog bounds it as it bounds an encode.
//
// Since M36a the room has its say too: the SFU's ceiling, for the slowest listener's downlink, and the
// loss their own links lose, which the FEC is sized for when it is more than this uplink's. M31's
// controller is left as it is, and never sees the ceiling: it climbs as the uplink allows, and what is sent
// is the lower of the two.
func (m *media) adapt() error {
	if m.s.opts.fixedBitrate {
		return nil
	}
	b, l := m.s.cc.Target()
	ceiling, room := m.s.ctl.sendLimits()
	if ceiling > 0 {
		b = min(b, ceiling)
	}
	l = min(max(l, room), congestion.MaxLossPercent)
	if b != m.bitrate {
		if err := m.clocked(&m.encoding, func() error { return m.enc.SetBitrate(b) }); err != nil {
			return err
		}
		m.bitrate = b
	}
	if l != m.lossPercent {
		if err := m.clocked(&m.encoding, func() error { return m.enc.SetLoss(l) }); err != nil {
			return err
		}
		m.lossPercent = l
	}
	return nil
}

// noteRate counts the bitrate of a frame sent, for the close's log line.
func (m *media) noteRate() {
	if m.rateN == 0 || m.bitrate < m.rateMin {
		m.rateMin = m.bitrate
	}
	m.rateMax = max(m.rateMax, m.bitrate)
	m.rateSum += int64(m.bitrate)
	m.rateN++
}

// process runs the DSP on a captured frame in place, after rendering what the speakers had played by the
// time it was recorded, its stamp, and returns RNNoise's probability that the frame holds a voice, and
// whether it judged at all. With no chain, the frame goes as it was and nothing judges it, which the gate
// takes for a voice, as M29 sent every frame.
//
// A failed call into the chain drops it for the rest of the call (M30's plan, D1). The reference is other
// people's decoded audio, so an input that makes the DSP fail is one a stranger can send: ending the call
// on it would let anybody end everybody's, where this lets them switch off one caller's processing.
// Starting it again would hand them the same lever on every frame. A call that never returns is the
// watchdog's.
func (m *media) process(pcm []int16, stamp uint64) (voice float32, judged bool) {
	m.takeDSP(stamp)
	m.reconfigure(stamp)
	if m.chain == nil {
		return 0, false
	}
	copy(m.raw[:], pcm)
	err := m.clocked(&m.dspCall, func() error {
		played := stamp
		if !m.settings.EchoCancellation {
			m.rendered = played // nothing reads the reference
		} else if behind := played - m.rendered; behind > refFrames {
			m.overruns.Add(int64(behind - refFrames)) //nolint:gosec // at most the frames played
			m.rendered = played - refFrames
		}
		var ref [audio.FrameSamples]int16
		for ; m.rendered < played; m.rendered++ {
			if !m.ref.get(m.rendered, ref[:]) {
				m.overruns.Add(1) // written over between the count and the copy
				continue
			}
			for h := 0; h < audio.FrameSamples; h += dsp.ChunkSamples {
				if err := m.chain.Render(ref[h : h+dsp.ChunkSamples]); err != nil {
					return err
				}
			}
		}
		for h := 0; h < audio.FrameSamples; h += dsp.ChunkSamples {
			p, err := m.chain.Capture(pcm[h : h+dsp.ChunkSamples])
			if err != nil {
				return err
			}
			voice = max(voice, p)
		}
		return nil
	})
	if err != nil {
		why := voiceipc.CutReason("the audio processing failed, so the rest of the call goes unprocessed: " +
			err.Error())
		m.s.logf("%s", why)
		m.dropChain(why)
		// A failure on the frame's second half leaves its first processed: half delayed and gained, half
		// not, which would click. The frame goes as it was captured.
		copy(pcm, m.raw[:])
		return 0, false
	}
	m.chainFrames++
	return voice, true
}

// dropChain ends the chain for the rest of the call, saying why.
func (m *media) dropChain(why string) {
	_ = m.chain.Close()
	m.chain = nil
	m.noRef.Store(true)
	m.s.ctl.reportDSP(voiceipc.DSP{State: voiceipc.DSPFailed, Reason: why})
}

// reconfigureFrames spaces the changes of processing a call takes up: 200 ms, five a second at most.
const reconfigureFrames = 10

// reconfigure makes the chain again when the person has changed which stages process the microphone
// (M34). The new chain starts from nothing, its echo canceller converging again from the stamp, as a call's
// first does. A chain that failed stays off: the input that failed it is a stranger's to send again.
func (m *media) reconfigure(stamp uint64) {
	m.frame++
	want := m.s.ctl.wanted(m.settings)
	if want == m.settings {
		return
	}
	// Spaced, the newest change taken up: each makes a chain and reports it, and changes sent faster than
	// frames, from several attach clients at once, rebuilt the chain at every frame and put the worker
	// past the daemon's fifty frames a second with their reports (M34's /code-review).
	if m.remade && m.frame-m.remadeAt < reconfigureFrames {
		return
	}
	m.remade, m.remadeAt = true, m.frame
	m.settings = want
	m.echo.Store(want.EchoCancellation)
	if m.chain == nil {
		return // not taken up yet, which takes up the new settings, or gone for good
	}
	_ = m.chain.Close()
	m.chain = nil
	var c dsp.Chain
	err := m.clocked(&m.dspCall, func() (e error) {
		c, e = m.module.NewChain(context.Background(), want)
		return
	})
	if err != nil {
		why := voiceipc.CutReason("the audio processing could not start again, so the rest of the call goes " +
			"unprocessed: " + err.Error())
		m.s.logf("%s", why)
		m.noRef.Store(true)
		m.s.ctl.reportDSP(voiceipc.DSP{State: voiceipc.DSPFailed, Reason: why})
		return
	}
	m.chain, m.rendered, m.chainFrames = c, stamp, 0
	m.s.ctl.reportDSP(running(want))
}

// takeDSP makes the chain once the module has compiled, without waiting for it. The reference starts at
// the stamp of the frame it first processes: AEC3 pairs the two directions by count, so starting further
// back would make it estimate a delay that is not there, on top of the devices' own.
//
// It is made with the processing wanted now, a change reconfigure is still spacing out included: made with
// the settings before it, it was reported running and made again a few frames later, a second instance on
// the sender's path and a report of processing nobody wanted any more.
func (m *media) takeDSP(stamp uint64) {
	if m.taken || m.s.dspDone == nil {
		return
	}
	select {
	case <-m.s.dspDone:
	default:
		return
	}
	m.taken = true
	m.module = m.s.dsp
	m.settings = m.s.ctl.wanted(m.settings)
	m.echo.Store(m.settings.EchoCancellation)
	if m.s.dspErr != nil {
		why := voiceipc.CutReason("the audio processing could not start, so the microphone goes unprocessed: " +
			m.s.dspErr.Error())
		m.s.logf("%s", why)
		m.noRef.Store(true)
		m.s.ctl.reportDSP(voiceipc.DSP{State: voiceipc.DSPFailed, Reason: why})
		return
	}
	// Making the chain runs the module's own C++ constructors and dsp_new in WebAssembly, so the watchdog
	// bounds it as it bounds every call into the instance (M30 /code-review).
	var c dsp.Chain
	err := m.clocked(&m.dspCall, func() (e error) {
		c, e = m.module.NewChain(context.Background(), m.settings)
		return
	})
	if err != nil {
		why := voiceipc.CutReason("the audio processing could not start, so the microphone goes unprocessed: " +
			err.Error())
		m.s.logf("%s", why)
		m.noRef.Store(true)
		m.s.ctl.reportDSP(voiceipc.DSP{State: voiceipc.DSPFailed, Reason: why})
		return
	}
	m.chain, m.rendered, m.chainFrames = c, stamp, 0
	m.s.ctl.reportDSP(running(m.settings))
}

// Level is RFC 6464's audio level of a frame: its power in -dBov, 0 the loudest and 127 silence.
func Level(pcm []int16) uint8 {
	var sum float64
	for _, v := range pcm {
		x := float64(v) / 32768
		sum += x * x
	}
	if sum == 0 {
		return 127
	}
	db := -10 * math.Log10(sum/float64(len(pcm)))
	return uint8(min(127, max(0, math.Round(db))))
}

// receive reads slot index's packets into its jitter buffer until the track ends, counting the packets that
// carry an audio level, and hands what the SFU wrote for the downlink to its controller (M36a).
func (m *media) receive(tr *webrtc.TrackRemote, ids receivedIDs, index int, sl *slot) {
	buf := make([]byte, 1500)
	var p rtp.Packet
	for {
		n, _, err := tr.Read(buf)
		if err != nil {
			return
		}
		if p.Unmarshal(buf[:n]) != nil || len(p.CSRC) == 0 {
			// The SFU writes every packet's sender as its CSRC; one without is not the SFU's.
			continue
		}
		now := time.Now()
		var lvl rtp.AudioLevelExtension
		if ids.level != 0 && lvl.Unmarshal(p.GetExtension(ids.level)) == nil {
			sl.levels.Add(1)
			sl.loudness.Add(int64(lvl.Level))
			if lvl.Voice {
				sl.voiced.Add(1)
			}
		}
		if c := m.s.ctl; c != nil {
			wide, hasWide := extension(&p, ids.wide, 2)
			sent, hasSent := extension(&p, ids.sendTime, 3)
			c.down.Load().Packet(index, len(p.Payload), p.SequenceNumber, uint16(wide), hasWide, sent, hasSent, //nolint:gosec // two bytes
				now)
		}
		m.ensureDecoder(sl)
		sl.buf.Push(p.CSRC[0], p.SequenceNumber, p.Timestamp, p.Payload, now)
	}
}

// extension reads the big-endian value of extension id from p, when it is there and size bytes long.
func extension(p *rtp.Packet, id uint8, size int) (uint32, bool) {
	if id == 0 {
		return 0, false
	}
	b := p.GetExtension(id)
	if len(b) != size {
		return 0, false
	}
	var v uint32
	for _, x := range b {
		v = v<<8 | uint32(x)
	}
	return v, true
}

// fill is the speakers asking for the next frame: each slot's, mixed.
func (m *media) fill(out []int16) {
	m.heard(&m.playHeard, m.playFirst)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		clear(out)
		return
	}
	clear(m.mix[:])
	for _, sl := range m.slots {
		// A slot nobody speaks into adds nothing, and costs nothing past asking its buffer: a worker has
		// nineteen, and adding and moving a frame of silence for each, in the speakers' callback, played a
		// lossy relayed call's tone back broken under -race where three slots never did (M36a).
		if !m.next(sl) {
			continue
		}
		// Somebody the person muted for themselves (M34) is not played: the SFU stops forwarding them within
		// a tick of the subscribe, and what is already on its way, buffered or decoded, is decoded all the
		// same, so the slot keeps up with whoever fills it next. Judged by whose samples these are, never by
		// whom the slot holds now, which a packet of another sender's changes between next and here (M34's
		// /code-review: the muted sender's leftovers played under the next one's name).
		if !sl.fromOK || !m.s.ctl.isMuted(sl.from) {
			for i := range audio.FrameSamples {
				m.mix[i] += int32(sl.pcm[i])
			}
		}
		sl.pcm = append(sl.pcm[:0], sl.pcm[audio.FrameSamples:]...)
	}
	for i, v := range m.mix {
		out[i] = int16(max(math.MinInt16, min(math.MaxInt16, v)))
	}
	// Not allowed to hear (M33), a server deafen: the slots are still decoded, so each keeps up with its
	// sender, and the speakers play silence, which is then the echo canceller's reference.
	if m.s.mayNotHear.Load() {
		clear(out)
	}
	// Nothing reads the reference with echo cancellation off, or once the call has no chain for good, so
	// the speakers' callback is spared the copy.
	if m.echo.Load() && !m.noRef.Load() {
		m.ref.put(out)
	}
}

// refRing is the last refFrames frames the speakers played, for the echo canceller. The mix writes it under
// m.mu, and send reads it; its own lock is held to copy a frame and for nothing else, never across a call
// into WebAssembly, so a stuck DSP cannot hold up the speakers. A send more than refFrames behind skips
// what was written over, and counts it.
type refRing struct {
	mu     sync.Mutex
	frames [refFrames][audio.FrameSamples]int16
	played uint64 // frames written since the call began
}

func (r *refRing) put(f []int16) {
	r.mu.Lock()
	defer r.mu.Unlock()
	copy(r.frames[r.played%refFrames][:], f)
	r.played++
}

func (r *refRing) count() uint64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.played
}

// get copies frame n, and reports false when the ring no longer holds it.
func (r *refRing) get(n uint64, out []int16) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if n >= r.played || r.played-n > refFrames {
		return false
	}
	copy(out, r.frames[n%refFrames][:])
	return true
}

// next decodes until the slot holds a frame.
func (m *media) next(sl *slot) (sound bool) {
	// What the previous sender's last packet decoded to and has not played yet is theirs, not the new
	// sender's: a 120 ms packet leaves 100 ms behind. It is dropped when a change is pending, and again on
	// the step that carries the reset, which the jitter buffer sets under the same lock as the change: a
	// packet of the new sender's arriving between the two is decoded after the drop, never before it.
	if sl.buf.ResetPending() {
		sl.pcm = sl.pcm[:0]
	}
	for len(sl.pcm) < audio.FrameSamples {
		st := sl.buf.Next()
		sl.from, sl.fromOK = st.Sender, st.HasSender
		ctx := context.Background()
		dec := sl.decoder()
		if st.Reset {
			sl.pcm = sl.pcm[:0]
			sl.resets++
			if dec != nil {
				_ = m.timed(func() error { return dec.Reset(ctx) })
			}
		}
		var n int
		var err error
		if st.Kind == jitter.Silence {
			sl.buf.Done(0)
			if sl.idle++; sl.idle >= idleDecoder && dec != nil {
				// Under mu, so no decode has it; a packet receive takes in meanwhile finds none, and makes
				// another.
				sl.setDecoder(nil)
				_ = dec.Close()
			}
			if len(sl.pcm) == 0 {
				return false // a frame of silence, which the mix leaves out
			}
			sl.pcm = append(sl.pcm, silence[:]...)
			continue
		}
		sl.idle = 0
		// receive made it before the packet: here only when the mix closed it as that packet arrived, and
		// then made here, as a Reset makes an instance at each new sender. One that cannot be made costs this
		// packet, as a decode that failed does.
		if dec == nil {
			if err = m.timed(func() (e error) { dec, e = m.codec.NewDecoder(ctx); return }); err == nil {
				sl.setDecoder(dec)
			}
		}
		switch {
		case err != nil:
		case st.Kind == jitter.Play:
			err = m.timed(func() (e error) { n, e = dec.Decode(ctx, st.Payload, sl.tmp); return })
		case st.Kind == jitter.Recover:
			err = m.timed(func() (e error) { n, e = dec.Recover(ctx, st.Payload, sl.tmp); return })
		case st.Kind == jitter.Conceal:
			err = m.timed(func() (e error) { n, e = dec.Conceal(ctx, sl.tmp); return })
		}
		if err != nil || n <= 0 {
			// A packet that does not decode costs that packet: it is concealed, and a decoder that trapped
			// was replaced already (internal/opus).
			sl.errs++
			if errors.Is(err, opus.ErrReplaced) || dec == nil ||
				m.timed(func() (e error) { n, e = dec.Conceal(ctx, sl.tmp); return }) != nil || n <= 0 {
				n = audio.FrameSamples
				clear(sl.tmp[:n])
			}
		}
		sl.pcm = append(sl.pcm, sl.tmp[:n]...)
		sl.buf.Done(n)
	}
	return true
}

// decoder is the slot's decoder, nil while nobody speaks into it.
func (sl *slot) decoder() opus.Decoder {
	sl.decMu.Lock()
	defer sl.decMu.Unlock()
	return sl.dec
}

func (sl *slot) setDecoder(d opus.Decoder) {
	sl.decMu.Lock()
	defer sl.decMu.Unlock()
	sl.dec = d
}

// ensureDecoder makes the slot's decoder for a packet about to be buffered, on receive's goroutine and never
// in the mix: an instance takes about 2 ms, much more under -race, and the speakers' callback has a frame
// for every slot. Nothing bounds it: its context cannot interrupt a call into an instance (internal/opus),
// and the watchdog watches the mix's calls alone, so one that never returned would leave this slot's reader
// stuck, its sender unheard, where a stuck call in the mix ends the call.
func (m *media) ensureDecoder(sl *slot) {
	if sl.decoder() != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), stuckDecode)
	defer cancel()
	d, err := m.codec.NewDecoder(ctx)
	if err != nil {
		return // the mix makes one, or conceals the packet
	}
	sl.decMu.Lock()
	defer sl.decMu.Unlock()
	if sl.dec != nil {
		_ = d.Close()
		return
	}
	sl.dec = d
}

// timed runs one call into a decoder under the watchdog's eye.
func (m *media) timed(f func() error) error { return m.clocked(&m.decoding, f) }

// clocked runs one call into the codec, noting when it started in at for the watchdog.
func (m *media) clocked(at *atomic.Int64, f func() error) error {
	at.Store(int64(time.Since(m.base)) + 1)
	defer at.Store(0)
	return f()
}

// stuck is whether the call noted in at has run past stuckDecode.
func (m *media) stuck(at *atomic.Int64) bool {
	since := at.Load()
	return since != 0 && time.Since(m.base)-time.Duration(since-1) > stuckDecode
}

// watch ends the call when a decode has run past stuckDecode.
func (m *media) watch() {
	defer m.sent.Done()
	t := time.NewTicker(stuckDecode / 4)
	defer t.Stop()
	for {
		select {
		case <-m.stop:
			return
		case <-t.C:
			if m.stuck(&m.decoding) {
				m.s.end("an audio decoder stopped responding, so the call was ended")
				return
			}
			if m.stuck(&m.encoding) {
				m.s.end("the audio encoder stopped responding, so the call was ended")
				return
			}
			if m.stuck(&m.dspCall) {
				m.s.end("the audio processing stopped responding, so the call was ended")
				return
			}
		}
	}
}

// halt tells everything the call runs to stop, and waits for nothing: what waits on m.stop sees it at once.
func (m *media) halt() { m.stopOnce.Do(func() { close(m.stop) }) }

// close stops both directions and closes the codec. A decode that never returns holds mu; the codec is
// then left to the worker's exit, which follows the call's end.
func (m *media) close() {
	m.halt()
	first := false
	m.closeOnce.Do(func() { first = true })
	if !first {
		return
	}
	m.devMu.Lock()
	devices := []io.Closer{m.capture, m.playback}
	m.capture, m.playback = nil, nil
	m.devMu.Unlock()
	// What each slot's jitter buffer refused or covered for, once per call: the daemon's log is where a
	// call that sounded late or broken is looked into. Counts and a target only, nothing of the audio.
	for i, sl := range m.slots {
		if st := sl.buf.Stats(); st.Senders > 0 {
			m.s.logf("slot %d: %d senders, delay %d frames, %d late, %d concealed, %d recovered, %d oversize, "+
				"%d resyncs, %d frames of DTX skipped", i, st.Senders, sl.buf.Target(), st.Late, st.Concealed,
				st.Recovered, st.Oversize, st.Resyncs, st.Skipped)
		}
	}
	if n := m.overruns.Load(); n > 0 {
		m.s.logf("the audio processing fell %d frames of the speakers' audio behind, and skipped them", n)
	}
	if skipped, dropped := m.skipped.Load(), m.dropped.Load(); skipped+dropped > 0 {
		m.s.logf("the sender fell behind the microphone: %d frames processed and not sent, %d lost before "+
			"processing", skipped, dropped)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		// WASAPI's and AudioQueue's Close wait for a callback in progress, and a mix stuck in a decode is
		// one. So is a sender stuck in an encode. Everything here waits on something a stuck call could
		// hold, which is why the whole of it is bounded below rather than each step.
		for _, c := range devices {
			if c != nil {
				_ = c.Close()
			}
		}
		m.sent.Wait()
		// What the network made of the call's bitrate (M31), read once send has stopped, which writes it.
		if m.rateN > 0 {
			loss := "the loss was never measured"
			if l, measured := m.s.cc.Loss(); measured {
				loss = fmt.Sprintf("the loss was last measured at %.1f%%", 100*l)
			}
			m.s.logf("the bitrate was %d to %d kbps, %d on average, over %d packets; %s, and the FEC sized for %d%%",
				m.rateMin/1000, m.rateMax/1000, m.rateSum/int64(m.rateN)/1000, m.rateN, loss, m.lossPercent)
		}
		m.mu.Lock()
		m.closed = true
		m.mu.Unlock()
		_ = m.codec.Close(context.Background())
		m.closeDSP()
	}()
	select {
	case <-done:
	case <-time.After(closeWithin):
		// Left to the worker's exit, which follows the call's end. The bound leaves the connection's own
		// close room for its goodbye inside the worker's two seconds (cmd/norite-voice).
	}
}

// closeDSP closes the chain and the module, once send has stopped or never started. A module send never
// took up is closed when it has compiled, which the call no longer waits for.
func (m *media) closeDSP() {
	if m.chain != nil {
		_ = m.chain.Close()
		m.chain = nil
	}
	if m.module != nil {
		_ = m.module.Close(context.Background())
		m.module = nil
	}
	if !m.taken && m.s.dspDone != nil {
		m.taken = true
		go func() {
			<-m.s.dspDone
			if m.s.dsp != nil {
				_ = m.s.dsp.Close(context.Background())
			}
		}()
	}
}

var silence [audio.FrameSamples]int16
