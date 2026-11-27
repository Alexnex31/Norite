// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Alexnex31/Norite/backend/voiceproto"
	"github.com/Alexnex31/Norite/daemon/voiceipc"
	"github.com/Alexnex31/Norite/voiceworker/internal/downlink"
	"github.com/Alexnex31/Norite/voiceworker/internal/dsp"
	"github.com/Alexnex31/Norite/voiceworker/internal/opus"
)

// What the call says beside its media (M34): who the SFU says is speaking, who fills each slot, whom the
// person has muted for themselves and how many people they hear at once, and what the audio processing is
// doing. The SFU is an instance's, a stranger's: what it says is bounded here, where it is kept, and an id
// that is not one drops the message.
//
// Since M36a, also what the downlink carries and what the room asks this call to send: the downlink
// controller's budget goes to the SFU as a downlink message, the SFU answers every sender with one ceiling
// for the room, the least any listener's budget leaves a voice, and send applies it. Nothing here makes
// the person hear fewer people: the subscribe's cap is theirs alone.

// speakingEvery spaces the speaking lists the worker hands the daemon. The SFU sends one each time the list
// changes, up to ten a second, and the daemon kills a worker past fifty frames a second: a talkative room
// would otherwise be the SFU's way to end the call. A list waiting its turn is replaced by a newer one.
const speakingEvery = 200 * time.Millisecond

// maxSlotMap bounds a slot map taken: the SFU fills at most the slots this worker receives on. maxSources
// bounds the senders remembered past the map that named them: four full rooms' worth.
const (
	maxSlotMap = Slots
	maxSources = 4 * voiceproto.MaxSubscribeList
)

// downlinkEvery is how often the call reads its downlink's controller, which spaces its own cuts a second
// apart: a cut waits this long at most to be told. raiseEvery spaces a budget climbing, to the SFU, which
// spaces what it asks the senders the same way: the climb is held to what arrives, so each hop's wait
// slows it, and a second each way held the done-when's to 5% a second. reportEvery spaces the bitrate it
// leaves a voice, to the daemon.
const (
	downlinkEvery = 100 * time.Millisecond
	raiseEvery    = 250 * time.Millisecond
	reportEvery   = time.Second
)

// textSender is the data channel as a subscribe is sent on it: *webrtc.DataChannel.
type textSender interface{ SendText(string) error }

type control struct {
	mu sync.Mutex
	// dc is the data channel, which a subscribe is sent on, and ready the SFU's ready having been read on it.
	// Nothing is sent before ready: Pion calls a channel open as soon as it is dialed and greets on a
	// goroutine of its own afterwards, so a subscribe could precede the hello, and the SFU closes a call whose
	// first message is not hello (M34's /code-review). What is set before is sent at ready.
	dc    textSender
	ready bool
	// sources is who fills each slot by source id, the CSRC on their packets, and drop whom the person
	// muted for themselves. muted is the source ids of the dropped, which the mix reads without the lock.
	//
	// seen remembers every sender a slot map named, in order, past the map: the SFU takes a muted sender
	// off the map within a tick, and their packets already buffered are still theirs, which a muted set
	// built from the current map alone would play.
	sources map[uint32]string
	seen    map[uint32]string
	order   []uint32
	drop    map[string]bool
	cap     *int
	muted   atomic.Pointer[map[uint32]bool]

	// speaking is the SFU's newest list; sentAt is when one was last handed over, and timer, when set, hands
	// over the newest once speakingEvery has passed. speakingOut holds the newest not yet taken.
	speaking    []string
	sentAt      time.Time
	timer       *time.Timer
	speakingOut chan voiceipc.Speaking

	// want is how the person wants the microphone processed now, which send applies; dspOut holds the
	// newest report of what the processing is doing, not yet taken.
	want   atomic.Pointer[dsp.Settings]
	dspOut chan voiceipc.DSP

	// down finds what the downlink carries (M36a), and bitrate is the channel's, which the call starts at.
	// budget is the last downlink message the SFU was sent, once one has, and budgetAt when. downOut holds
	// the newest report of it not yet taken, and reported the last one handed over, at reportedAt. fixed
	// tells the SFU nothing whatever the controller says: a test's call without M36a.
	down       atomic.Pointer[downlink.Controller]
	bitrate    int
	budget     voiceproto.Downlink
	budgetSent bool
	budgetAt   time.Time
	downOut    chan voiceipc.Downlink
	reported   *voiceipc.Downlink
	reportedAt time.Time
	fixed      bool
	// ceiling is what the SFU asks this call to send at most, in bits a second, 0 for the channel's own,
	// and roomLoss the loss it asks the FEC to be sized for, in percent: send reads both without the lock.
	// sendingOut holds the newest report of them not yet taken.
	ceiling    atomic.Int64
	roomLoss   atomic.Int64
	sendingOut chan voiceipc.Sending
	// watching is closed by stop, which ends watch.
	watching chan struct{}
	stopOnce sync.Once
}

func newControl(processing dsp.Settings) *control {
	c := &control{sources: map[uint32]string{}, seen: map[uint32]string{}, drop: map[string]bool{},
		speakingOut: make(chan voiceipc.Speaking, 1), dspOut: make(chan voiceipc.DSP, 1),
		bitrate: opus.DefaultEncoderOptions().Bitrate,
		downOut: make(chan voiceipc.Downlink, 1), sendingOut: make(chan voiceipc.Sending, 1),
		watching: make(chan struct{})}
	c.down.Store(downlink.New(c.bitrate, time.Now()))
	c.want.Store(&processing)
	c.muted.Store(&map[uint32]bool{})
	return c
}

// latest puts v in ch, replacing what was not yet taken, so the side reporting never waits on the pipe.
func latest[T any](ch chan T, v T) {
	select {
	case <-ch:
	default:
	}
	ch <- v
}

// onReady is the SFU's ready: a subscription made before it, which the daemon makes with the local mutes it
// keeps from call to call, is sent again, since one sent before the channel opened was lost.
func (c *control) onReady() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ready = true
	if len(c.drop) > 0 || c.cap != nil {
		c.sendSubscribeLocked()
	}
}

// setBitrate is the channel's bitrate, as the answer named it: the downlink's controller measures from it.
// Called before the call is ready, which is when anything starts reading the controller.
func (c *control) setBitrate(bitrate int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bitrate = bitrate
	c.down.Store(downlink.New(bitrate, time.Now()))
}

// watch reads the downlink's controller every downlinkEvery until the call stops, and tells the SFU and the
// daemon what it found.
func (c *control) watch() {
	t := time.NewTicker(downlinkEvery)
	defer t.Stop()
	for {
		select {
		case <-c.watching:
			return
		case now := <-t.C:
			c.onDownlink(c.down.Load().Report(now), now)
		}
	}
}

// onDownlink takes what the controller found at now. The SFU is told the budget and the link's own loss:
// at once when the budget comes down or the loss rises, since each moment more is this link's queue, and
// raiseEvery after the last otherwise. The daemon is told when the limit or whether it can be measured
// changes, and the bitrate a voice reaches us at reportEvery after the last.
func (c *control) onDownlink(r downlink.Report, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	rep := voiceipc.Downlink{Bitrate: r.PerVoice, Limited: r.Limited, Loss: math.Round(r.Loss*1000) / 1000,
		QueueMs: int(r.Queue / time.Millisecond), Measurable: r.Measurable}
	if c.fixed {
		rep.Bitrate, rep.Limited = c.bitrate, false
	}
	if c.reported == nil || c.reported.Limited != rep.Limited || c.reported.Measurable != rep.Measurable ||
		c.reported.Bitrate != rep.Bitrate && now.Sub(c.reportedAt) >= reportEvery {
		c.reported, c.reportedAt = &rep, now
		latest(c.downOut, rep)
	}
	if c.fixed || c.dc == nil || !c.ready {
		return
	}
	m := voiceproto.Downlink{Op: voiceproto.OpDownlink, Budget: r.Budget, Loss: math.Round(r.Own*1000) / 1000}
	if c.budgetSent && m == c.budget || !c.budgetSent && m.Budget == 0 && m.Loss == 0 {
		return
	}
	lowers := !c.budgetSent || m.Loss > c.budget.Loss || m.Budget != 0 && (c.budget.Budget == 0 ||
		m.Budget < c.budget.Budget)
	if !lowers && now.Sub(c.budgetAt) < raiseEvery {
		return
	}
	if b, err := voiceproto.Encode(m); err == nil && c.dc.SendText(string(b)) == nil {
		c.budget, c.budgetSent, c.budgetAt = m, true, now
	}
}

// onSend takes what the SFU asks this call to send (M36a). A ceiling outside the floor and what a channel may
// send, or a loss past the room's bound, drops the message: the SFU is a stranger's.
func (c *control) onSend(b []byte) {
	if c == nil {
		return
	}
	var m voiceproto.Send
	if voiceproto.Decode(b, &m) != nil || m.MaxBitrate != 0 && (m.MaxBitrate < voiceproto.SendFloor ||
		m.MaxBitrate > voiceproto.MaxSendBitrate) || !(m.FECLoss >= 0 && m.FECLoss <= voiceproto.MaxRoomLoss) {
		return
	}
	c.ceiling.Store(int64(m.MaxBitrate))
	c.roomLoss.Store(int64(math.Round(m.FECLoss * 100)))
	c.mu.Lock()
	bitrate := c.bitrate
	c.mu.Unlock()
	rep := voiceipc.Sending{Bitrate: bitrate}
	if m.MaxBitrate != 0 && m.MaxBitrate < bitrate {
		rep = voiceipc.Sending{Bitrate: m.MaxBitrate, Lowered: true}
	}
	latest(c.sendingOut, rep)
}

// sendLimits is the most the SFU asks this call to send at, 0 for no limit of the room's, and the loss in
// percent it asks the FEC to be sized for: send's to read, as adapt does, on a test's media with no control
// too.
func (c *control) sendLimits() (ceiling, lossPercent int) {
	if c == nil {
		return 0, 0
	}
	return int(c.ceiling.Load()), int(c.roomLoss.Load())
}

// onSlots takes the SFU's slot map, whole.
func (c *control) onSlots(b []byte) {
	if c == nil {
		return
	}
	var m voiceproto.Slots
	if voiceproto.Decode(b, &m) != nil || len(m.Map) > maxSlotMap {
		return
	}
	sources := make(map[uint32]string, len(m.Map))
	for _, e := range m.Map {
		if !voiceipcID(e.User) {
			return
		}
		sources[e.Source] = e.User
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sources = sources
	for src, user := range sources {
		if _, known := c.seen[src]; !known {
			c.order = append(c.order, src)
		}
		c.seen[src] = user
	}
	for len(c.order) > maxSources {
		delete(c.seen, c.order[0])
		c.order = c.order[1:]
	}
	c.remuteLocked()
}

// onSpeaking takes the SFU's speaking list, and hands it over now or once speakingEvery has passed.
func (c *control) onSpeaking(b []byte) {
	if c == nil {
		return
	}
	var m voiceproto.Speaking
	if voiceproto.Decode(b, &m) != nil || (voiceipc.Speaking{Users: m.Users}).Check() != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.speaking = slices.Clone(m.Users)
	if c.timer != nil {
		return // the timer hands over the newest
	}
	if wait := speakingEvery - time.Since(c.sentAt); wait > 0 {
		// Assigned under the lock its callback takes (M27), so the callback always sees it set.
		c.timer = time.AfterFunc(wait, func() {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.timer = nil
			c.handSpeakingLocked()
		})
		return
	}
	c.handSpeakingLocked()
}

func (c *control) handSpeakingLocked() {
	c.sentAt = time.Now()
	latest(c.speakingOut, voiceipc.Speaking{Users: slices.Clone(c.speaking)})
}

// subscribe is the daemon's local mutes and cap, whole.
func (c *control) subscribe(s voiceipc.Subscribe) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.drop = make(map[string]bool, len(s.Drop))
	for _, u := range s.Drop {
		c.drop[u] = true
	}
	c.cap = s.Cap
	c.remuteLocked()
	c.sendSubscribeLocked()
}

// remuteLocked works out which source ids are muted from the slot map and the drop list.
func (c *control) remuteLocked() {
	muted := map[uint32]bool{}
	for src, user := range c.seen {
		if c.drop[user] {
			muted[src] = true
		}
	}
	c.muted.Store(&muted)
}

// sendSubscribeLocked asks the SFU for the subscription. A send that fails is a channel closing, which ends
// the call by itself.
func (c *control) sendSubscribeLocked() {
	if c.dc == nil || !c.ready {
		return
	}
	// Never Caps: the downlink lowers the room's bitrate, and only the person hears fewer people (M36a).
	m := voiceproto.Subscribe{Op: voiceproto.OpSubscribe, Pin: []string{}, Drop: make([]string, 0, len(c.drop)),
		Cap: c.cap}
	for u := range c.drop {
		m.Drop = append(m.Drop, u)
	}
	slices.Sort(m.Drop)
	if b, err := voiceproto.Encode(m); err == nil {
		_ = c.dc.SendText(string(b))
	}
}

// The media's reads, each safe on a test's media made without a session's control, as devices' are.

// isMuted reports whether packets from source are the person's to not hear.
func (c *control) isMuted(source uint32) bool { return c != nil && (*c.muted.Load())[source] }

// reportDSP hands over what the processing is doing.
func (c *control) reportDSP(d voiceipc.DSP) {
	if c == nil {
		return
	}
	d.Reason = voiceipc.CutReason(d.Reason)
	latest(c.dspOut, d)
}

// wanted is how the person wants the microphone processed now, or def with no control.
func (c *control) wanted(def dsp.Settings) dsp.Settings {
	if c == nil {
		return def
	}
	return *c.want.Load()
}

// running is the report of a chain processing with settings.
func running(settings dsp.Settings) voiceipc.DSP {
	return voiceipc.DSP{State: voiceipc.DSPRunning, EchoCancellation: settings.EchoCancellation,
		NoiseSuppression: settings.NoiseSuppression, AutoGain: settings.AutoGain}
}

func (c *control) stop() {
	if c == nil {
		return
	}
	c.stopOnce.Do(func() { close(c.watching) })
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
}

// voiceipcID is whether s is a user id, as voiceipc checks one.
func voiceipcID(s string) bool { return (voiceipc.Speaking{Users: []string{s}}).Check() == nil }
