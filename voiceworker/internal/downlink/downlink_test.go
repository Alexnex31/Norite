// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package downlink

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
)

// sim is an SFU sending a listener its slots over a downlink: a token bucket with a drop-tail queue, as a
// home router's is, on the test's clock. Each slot sends a 20 ms frame of 128 kbps Opus with its headers,
// 382 bytes and about 153 kbit/s, so three need 458 kbit/s and two 306. The SFU takes up a cap the listener
// asks for after sfuLag, a subscribe's trip and its next tick.
type sim struct {
	t        *testing.T
	c        *Controller
	start    time.Time
	at       time.Duration
	speakers int
	rate     float64 // bits a second, zero unlimited
	maxQueue time.Duration
	loss     float64 // random loss after the queue, a Wi-Fi link's own
	swap     float64 // the share of deliveries swapped with the next, the SFU's goroutines' reordering
	noTimes  bool
	silent   bool // nobody speaks, and the SFU sends nothing: DTX's short packets are never sent (M29)
	rng      *rand.Rand

	sfuCap  int
	pending []capChange
	free    time.Duration
	wide    uint16
	seq     [Slots]uint16
	flight  []delivery

	// What the link did since the last take, counted as the shaper does: packets offered and dropped, and
	// how long the delivered ones waited in its queue, in all.
	offered, dropped, delivered int
	queued                      time.Duration
	// caps is every cap the controller asked for, and when.
	caps []capChange
}

type capChange struct {
	at  time.Duration
	cap int
}

type delivery struct {
	at       time.Duration
	slot     int
	seq      uint16
	wide     uint16
	sendTime uint32
}

const (
	frame    = 20 * time.Millisecond
	slotBits = 382 * 8
	sfuLag   = 60 * time.Millisecond
	travel   = 10 * time.Millisecond
)

func newSim(t *testing.T, speakers, ceiling int, seed uint64) *sim {
	start := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	return &sim{t: t, c: New(ceiling, start), start: start, speakers: speakers, maxQueue: 300 * time.Millisecond,
		rng: rand.New(rand.NewPCG(seed, 1)), sfuCap: ceiling}
}

// run advances the clock by d, a frame at a time.
func (s *sim) run(d time.Duration) {
	for end := s.at + d; s.at < end; s.at += frame {
		for len(s.pending) > 0 && s.pending[0].at <= s.at {
			s.sfuCap, s.pending = s.pending[0].cap, s.pending[1:]
		}
		for slot := range min(s.speakers, s.sfuCap) {
			if !s.silent {
				s.send(slot)
			}
		}
		s.deliver()
		if r := s.c.Report(); len(s.caps) == 0 && r.Cap != s.sfuCap || len(s.caps) > 0 && r.Cap != s.caps[len(s.caps)-1].cap {
			s.caps = append(s.caps, capChange{s.at, r.Cap})
			s.pending = append(s.pending, capChange{s.at + sfuLag, r.Cap})
		}
	}
}

func (s *sim) send(slot int) {
	at := s.at + time.Duration(slot)*time.Millisecond
	sent := s.start.Add(at)
	ns := uint64(sent.UnixNano())
	st := uint32((ns/1e9)<<18|(ns%1e9)<<18/1e9) & 0xffffff
	w, seq := s.wide, s.seq[slot]
	s.wide++
	s.seq[slot]++
	s.offered++
	arrive := at
	if s.rate > 0 {
		begin := max(s.free, at)
		arrive = begin + time.Duration(float64(slotBits)/s.rate*float64(time.Second))
		if arrive-at > s.maxQueue {
			s.dropped++
			return
		}
		s.free = arrive
	}
	queued := arrive - at - time.Duration(float64(slotBits)/max(s.rate, 1)*float64(time.Second))
	if s.rate == 0 {
		queued = 0
	}
	if s.loss > 0 && s.rng.Float64() < s.loss {
		s.dropped++
		return
	}
	s.delivered++
	s.queued += queued
	s.flight = append(s.flight, delivery{at: arrive + travel, slot: slot, seq: seq, wide: w, sendTime: st})
}

func (s *sim) deliver() {
	slices.SortStableFunc(s.flight, func(a, b delivery) int { return int(a.at - b.at) })
	n := 0
	for n < len(s.flight) && s.flight[n].at <= s.at {
		n++
	}
	due := s.flight[:n]
	for i := 0; i+1 < len(due); i++ {
		if s.swap > 0 && s.rng.Float64() < s.swap {
			due[i], due[i+1] = due[i+1], due[i]
			i++
		}
	}
	for _, d := range due {
		s.c.Packet(d.slot, d.seq, d.wide, true, d.sendTime, !s.noTimes, s.start.Add(d.at))
	}
	s.flight = append(s.flight[:0], s.flight[n:]...)
}

// take is the share of what the SFU offered that the link dropped since the last take.
func (s *sim) take() float64 {
	loss, _ := s.takeBoth()
	return loss
}

// takeBoth is take, and the average queue a delivered packet waited in.
func (s *sim) takeBoth() (float64, time.Duration) {
	loss := float64(s.dropped) / float64(max(s.offered, 1))
	q := s.queued / time.Duration(max(s.delivered, 1))
	s.offered, s.dropped, s.delivered, s.queued = 0, 0, 0, 0
	return loss, q
}

// seeds runs f over many seeds: a random link's test is only trusted over many draws (M31).
func seeds(t *testing.T, n int, f func(t *testing.T, seed uint64)) {
	for seed := range uint64(n) {
		f(t, seed+1)
		if t.Failed() {
			t.Fatalf("seed %d", seed+1)
		}
	}
}

// The done-when, on the model: three people speak over a downlink that carries two. Once the cap settles,
// at two, the link loses under 5%, and once the limit lifts every slot is back within ten seconds.
func TestACapSettlesWhereTheLinkFitsAndComesBack(t *testing.T) {
	seeds(t, 20, func(t *testing.T, seed uint64) {
		s := newSim(t, 3, 3, seed)
		s.run(5 * time.Second)
		if s.take() > 0 || s.c.Report().Cap != 3 {
			t.Fatalf("an open link lost or capped: cap %d", s.c.Report().Cap)
		}
		s.rate = 360_000
		s.run(10 * time.Second)
		s.take()
		s.run(10 * time.Second)
		if r := s.c.Report(); r.Cap != 2 || !r.Capped {
			t.Fatalf("on a link that carries two slots, the cap is %d", r.Cap)
		}
		// Measured: 0.14% at worst over twenty seeds. A try is undone as soon as it fills a queue, and judged
		// on its loss alone it lost 3.3%.
		if loss := s.take(); loss >= 0.01 {
			t.Fatalf("once capped the link lost %.2f%%, tries included", 100*loss)
		}
		s.rate = 0
		lifted := s.at
		for s.c.Report().Cap != 3 && s.at-lifted < 15*time.Second {
			s.run(frame)
		}
		if took := s.at - lifted; took > 10*time.Second {
			t.Fatalf("every slot came back %v after the limit lifted", took)
		}
	})
}

// What the test can see: the same link without the controller loses well past 5%.
func TestWithoutACutTheSameLinkLosesPastFivePercent(t *testing.T) {
	s := newSim(t, 3, 3, 1)
	s.rate = 360_000
	s.run(5 * time.Second)
	s.take()
	for range 50 * 10 {
		s.sfuCap, s.pending = 3, nil // the controller's asks never reach the SFU
		s.run(frame)
	}
	if loss := s.take(); loss < 0.15 {
		t.Fatalf("three slots on a link that carries two lost only %.1f%%", 100*loss)
	}
}

// A Wi-Fi link losing 8% at random is not a full one, and fewer slots lose just as much: a cut is undone, and
// every slot is kept for most of the call. Measured over 100 seeds: a minute of three people speaking at
// once held every slot at its end in all of them, and was capped for 12.6 s at worst, two cuts undone.
func TestRandomLossKeepsEverySlot(t *testing.T) {
	seeds(t, 20, func(t *testing.T, seed uint64) {
		s := newSim(t, 3, 3, seed)
		s.loss = 0.08
		s.run(60 * time.Second)
		if r := s.c.Report(); r.Cap != 3 {
			t.Fatalf("random loss left the cap at %d", r.Cap)
		}
		if capped := s.cappedFor(0, 3); capped > 15*time.Second {
			t.Fatalf("random loss kept a slot cut for %v of a minute, over %d changes", capped, len(s.caps))
		}
	})
}

// cappedFor is how long, since from, the cap the controller asked for was under full.
func (s *sim) cappedFor(from time.Duration, full int) time.Duration {
	var capped time.Duration
	cur, since := full, from
	for _, c := range s.caps {
		if c.at > from && cur < full {
			capped += c.at - since
		}
		cur, since = c.cap, max(c.at, from)
	}
	if cur < full {
		capped += s.at - since
	}
	return capped
}

// A deep buffer loses nothing for seconds while its queue grows, which is the delay the person hears: the
// queue cuts before the loss would. Measured: 194 ms of average queue at worst over the first ten seconds,
// against 1.2 s cut on loss alone.
func TestADeepBufferIsCutByItsQueue(t *testing.T) {
	seeds(t, 20, func(t *testing.T, seed uint64) {
		s := newSim(t, 3, 3, seed)
		s.maxQueue = 2 * time.Second
		s.rate = 360_000
		s.run(10 * time.Second)
		if _, q := s.takeBoth(); q > 400*time.Millisecond {
			t.Fatalf("a deep buffer held %v of queue on average over its first ten seconds", q)
		}
		s.takeBoth()
		s.run(30 * time.Second)
		if _, q := s.takeBoth(); q > 150*time.Millisecond {
			t.Fatalf("once capped, a deep buffer held %v of queue on average, tries included", q)
		}
		// A queue draining after a cut is the link catching up, not a link still full: the link carries
		// two slots, and is never cut to one.
		for _, c := range s.caps {
			if c.cap < 2 {
				t.Fatalf("a link that carries two slots was cut to %d at %v: %v", c.cap, c.at, s.caps)
			}
		}
	})
}

// A link losing 2% at random barely cuts: loss alone cuts on two windows' worth. Measured over 100 seeds: a
// minute capped for 5.4 s at worst, against 10.8 s cut on 50 numbers.
func TestLowRandomLossBarelyCuts(t *testing.T) {
	seeds(t, 100, func(t *testing.T, seed uint64) {
		s := newSim(t, 3, 3, seed)
		s.loss = 0.02
		s.run(60 * time.Second)
		if capped := s.cappedFor(0, 3); capped > 8*time.Second {
			t.Fatalf("2%% random loss kept a slot cut for %v of a minute", capped)
		}
	})
}

// Numbers arriving swapped are not lost.
func TestReorderingIsNotLoss(t *testing.T) {
	s := newSim(t, 3, 3, 1)
	s.swap = 0.3
	s.run(30 * time.Second)
	if r := s.c.Report(); r.Cap != 3 || r.Loss != 0 || len(s.caps) != 0 {
		t.Fatalf("a link that reorders and loses nothing: cap %d, loss %.3f, %d changes", r.Cap, r.Loss, len(s.caps))
	}
}

// A link that carries less than one slot keeps one: nobody heard is not a cure.
func TestTheFloorIsOneSlot(t *testing.T) {
	s := newSim(t, 3, 3, 1)
	s.rate = 100_000
	s.run(60 * time.Second)
	for _, c := range s.caps {
		if c.cap < 1 {
			t.Fatalf("the cap went to %d", c.cap)
		}
	}
	if r := s.c.Report(); r.Cap != 1 {
		t.Fatalf("a link that carries less than a slot left the cap at %d", r.Cap)
	}
}

// The person's cap is the ceiling: the controller never asks for more, a ceiling raised is followed when the
// cap only followed it, and one the link set is kept under it.
func TestThePersonsCapIsTheCeiling(t *testing.T) {
	s := newSim(t, 3, 2, 1)
	s.run(20 * time.Second)
	for _, c := range s.caps {
		if c.cap > 2 {
			t.Fatalf("the controller asked for %d slots under a ceiling of 2", c.cap)
		}
	}
	s.c.SetCeiling(3)
	if r := s.c.Report(); r.Cap != 3 || r.Capped {
		t.Fatalf("a ceiling raised over a cap that followed it: cap %d", r.Cap)
	}
	s.rate = 360_000
	s.run(20 * time.Second)
	if s.c.Report().Cap != 2 {
		t.Fatalf("the link did not cap: %d", s.c.Report().Cap)
	}
	s.c.SetCeiling(3)
	if r := s.c.Report(); r.Cap != 2 {
		t.Fatalf("the person's cap set again lifted the link's: cap %d", r.Cap)
	}
	s.c.SetCeiling(1)
	if r := s.c.Report(); r.Cap != 1 || r.Capped {
		t.Fatalf("a ceiling under the link's cap: cap %d, capped %v", r.Cap, r.Capped)
	}
	// Lifted again, the cap is what the link carries, not every slot and an overflow to find it again.
	s.c.SetCeiling(3)
	if r := s.c.Report(); r.Cap != 2 || !r.Capped {
		t.Fatalf("a ceiling lifted over what the link carries: cap %d, capped %v", r.Cap, r.Capped)
	}
}

// A link that stays full is tried again less and less often, never further apart than maxHold: each try
// costs the queue it fills, and a limit lifted must be found within a few seconds.
func TestAFailedTryBacksOffToItsCeiling(t *testing.T) {
	seeds(t, 10, func(t *testing.T, seed uint64) {
		s := newSim(t, 3, 3, seed)
		s.rate = 360_000
		s.run(90 * time.Second)
		var tries []time.Duration
		for i := 1; i < len(s.caps); i++ {
			if s.caps[i].cap > s.caps[i-1].cap {
				tries = append(tries, s.caps[i].at)
			}
		}
		if len(tries) < 5 {
			t.Fatalf("%d tries in 90 s on a link that stays full", len(tries))
		}
		gaps := make([]time.Duration, 0, len(tries))
		for i := 1; i < len(tries); i++ {
			gaps = append(gaps, tries[i]-tries[i-1])
		}
		for _, g := range gaps {
			if g < maxHold || g > maxHold+3*time.Second {
				t.Fatalf("tries %v apart, once the first failed: want the hold's ceiling, %v, and the verdict", gaps,
					maxHold)
			}
		}
	})
}

// Fewer people speaking than the cap allows leave it alone, whatever the link: a cut would relieve nothing.
func TestFewerSpeakersThanTheCapNeverCut(t *testing.T) {
	s := newSim(t, 1, 3, 1)
	s.rate = 100_000
	s.run(30 * time.Second)
	if len(s.caps) != 0 {
		t.Fatalf("one speaker on a slow link changed the cap %d times", len(s.caps))
	}
}

// Without the numbers nothing is measured and nothing adapts; without the send times, loss alone still cuts.
func TestWhatIsNotWrittenIsNotMeasured(t *testing.T) {
	start := time.Now()
	c := New(3, start)
	for i := range 500 {
		c.Packet(i%3, uint16(i/3), 0, false, 0, false, start.Add(time.Duration(i)*7*time.Millisecond))
	}
	if r := c.Report(); r.Measurable || r.Cap != 3 {
		t.Fatalf("no numbers: %+v", r)
	}
	// Without the queue, a try is judged on its loss alone, so each costs its overflow; the cap is still
	// mostly where the link fits.
	s := newSim(t, 3, 3, 1)
	s.noTimes = true
	s.rate = 360_000
	s.run(40 * time.Second)
	if capped := s.cappedFor(20*time.Second, 3); !s.c.Report().Measurable || capped < 14*time.Second {
		t.Fatalf("no send times on a link that carries two: capped for %v of the last 20 s", capped)
	}
}

// abs-send-time wraps every 64 s, and a room where nobody speaks sends nothing. Read from the last send time
// alone, a silence past 32 s read as a queue of 64 s, which cut the first slot three people spoke into
// afterwards (M36a's manual pass), and each silence added 64 s more. A silence is no queue, however long,
// and a queue that comes after one is still seen. The longest silences put the call past ten hours, where
// the send time in nanoseconds once passed int64 and read as a queue of years.
func TestASilenceIsNoQueue(t *testing.T) {
	s := newSim(t, 3, 3, 1)
	s.run(5 * time.Second)
	for _, quiet := range []time.Duration{31, 33, 40, 63, 64, 65, 100, 200, 3600, 10 * 3600, 30 * 3600} {
		s.silent = true
		s.run(time.Second) // what is still in flight arrives
		s.at += (quiet - 1) * time.Second
		s.silent = false
		s.run(3 * time.Second)
		if r := s.c.Report(); len(s.caps) != 0 || r.Queue > 10*time.Millisecond {
			t.Fatalf("after %d s of silence: the cap changed %d times, a queue of %v", quiet, len(s.caps), r.Queue)
		}
	}
	s.rate = 360_000
	s.run(10 * time.Second)
	if r := s.c.Report(); r.Cap != 2 {
		t.Fatalf("after the silences, a link that carries two slots left the cap at %d", r.Cap)
	}
}

// Each change is judged before the next is made. A cut whose queue was deep took longer to settle than the
// spacing, and in between the loss it had acted on cut a second slot before the first was judged. No change
// is made while another awaits its verdict, over links whose queues are deep and lose too. A verdict's own
// change, a cut undone or a try taken back, is made once the judgement is over.
func TestEveryChangeIsJudgedBeforeTheNext(t *testing.T) {
	for _, depth := range []time.Duration{300 * time.Millisecond, 800 * time.Millisecond, 1500 * time.Millisecond} {
		for _, rate := range []float64{300_000, 200_000} {
			for _, loss := range []float64{0.02, 0.08} {
				link := fmt.Sprintf("%.0f kbit/s with a %v queue, losing %.0f%%", rate/1000, depth, 100*loss)
				seeds(t, 20, func(t *testing.T, seed uint64) {
					s := newSim(t, 3, 3, seed)
					changes := 0
					s.c.trace = func(format string, _ ...any) {
						if strings.Contains(format, "->") {
							changes++
							if s.c.judging != judgeNone {
								t.Fatalf("%s: a change made while the one before awaits its verdict", link)
							}
						}
					}
					s.loss = loss
					s.run(5 * time.Second) // open, so the windows are full when the link fills
					s.maxQueue, s.rate = depth, rate
					s.run(40 * time.Second)
					if changes < 2 {
						t.Fatalf("%s: %d changes, too few to judge any", link, changes)
					}
				})
			}
		}
	}
}

// A person's cap changed while a try is judged ends the judgement. Judged on, a try at three that failed
// under a person's new two cut from two, and the link was left at one. The same cap set again, as every
// subscribe sets it, ends nothing.
func TestACeilingChangedUnderATryKeepsTheLink(t *testing.T) {
	seeds(t, 10, func(t *testing.T, seed uint64) {
		s := newSim(t, 3, 3, seed)
		s.rate = 360_000
		s.run(10 * time.Second)
		for end := s.at + 60*time.Second; s.c.judging != judgeTry && s.at < end; {
			s.run(frame)
		}
		if s.c.judging != judgeTry {
			t.Fatalf("no try in a minute on a link that carries two")
		}
		// The same ceiling again, as a local mute's subscribe sets it, is no change.
		s.c.SetCeiling(3)
		if s.c.judging != judgeTry || s.c.link != 3 {
			t.Fatalf("the person's cap set again as it was ended the try")
		}
		// The try settles and fills a queue, which fails it; the person's cap changes first.
		for end := s.at + 5*time.Second; !s.c.judgeSet && s.at < end; {
			s.run(frame)
		}
		s.c.queueSeen = true
		s.c.SetCeiling(2)
		before := len(s.caps)
		s.run(10 * time.Second)
		for _, c := range s.caps[before:] {
			if c.cap != 2 {
				t.Fatalf("a try under a person's two took the cap to %d at %v", c.cap, c.at)
			}
		}
		s.c.SetCeiling(3)
		if r := s.c.Report(); r.Cap != 2 {
			t.Fatalf("the person's cap lifted, the cap is %d where the link carries two", r.Cap)
		}
	})
}

// A number never seen is not one lost: the first the listener hears may come after some the SFU sent.
func TestANumberNeverSeenIsNotLost(t *testing.T) {
	start := time.Now()
	c := New(3, start)
	for n := range 140 {
		c.Packet(n%3, uint16(n/3), uint16(5+n), true, 0, false, start.Add(time.Duration(n)*7*time.Millisecond))
	}
	if r := c.Report(); r.Loss != 0 {
		t.Fatalf("numbers from 5 on, none lost, read as %.3f lost", r.Loss)
	}
}

// A hostile SFU's numbers move only this listener's cap, within its bounds.
func TestForgedNumbersStayWithinTheBounds(t *testing.T) {
	start := time.Now()
	c := New(3, start)
	rng := rand.New(rand.NewPCG(7, 7))
	for i := range 20000 {
		c.Packet(int(rng.Uint32()%5)-1, uint16(rng.Uint32()), uint16(rng.Uint32()), true, rng.Uint32(), true,
			start.Add(time.Duration(i)*time.Millisecond))
		if r := c.Report(); r.Cap < 1 || r.Cap > 3 || r.Loss < 0 || r.Loss > 1 || r.Queue < 0 || r.Queue > maxReported {
			t.Fatalf("after forged packet %d: %+v", i, r)
		}
	}
}
