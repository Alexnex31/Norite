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
// home router's is, on the test's clock. Each speaker sends a 20 ms frame of Opus at the ceiling the SFU
// holds the room to, with 62 bytes of headers: at 128 kbps 382 bytes and about 153 kbit/s, so three need
// 458 kbit/s. The SFU takes up the budget the listener reports after sfuLag, its trip, the SFU's tick and the
// ceiling's trip to each sender, and asks every sender for the budget over the voices it carries the
// listener, within the floor and the channel's bitrate. A cut goes at once; a raise waits raiseLag after the
// last, the worker's spacing and the SFU's one after the other.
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
	silent   bool    // nobody speaks, and the SFU sends nothing: DTX's short packets are never sent (M29)
	ignore   bool    // the SFU never lowers anybody: the call without the controller
	vbr      float64 // the share of its ceiling a sender's frame takes, 1 when zero: Opus's VBR
	starved  int     // a slot, counted from 1, that loses nine packets in ten before the queue: 0 for none
	turns    bool    // each speaker talks in sentences of 1 to 3 s with pauses of 0.5 to 2 s, as people do
	rng      *rand.Rand

	// talks is whether each speaker is in a sentence, until turnEnds, while turns is set.
	talks    [Slots]bool
	turnEnds [Slots]time.Duration

	// ceiling is what the senders send at, which follows the budget after sfuLag.
	ceiling int
	pending []budgetChange
	told    int
	raised  time.Duration
	free    time.Duration
	wide    uint16
	seq     [Slots]uint16
	flight  []delivery

	// What the link did since the last take, counted as the shaper does: packets offered and dropped, and
	// how long the delivered ones waited in its queue, in all.
	offered, dropped, delivered int
	queued                      time.Duration
	// budgets is every budget the controller reported, and when, and lowered how long the senders were held
	// under the channel's bitrate.
	budgets []budgetChange
	lowered time.Duration
}

type budgetChange struct {
	at     time.Duration
	budget int
}

type delivery struct {
	at       time.Duration
	slot     int
	size     int
	seq      uint16
	wide     uint16
	sendTime uint32
}

const (
	frame    = 20 * time.Millisecond
	headers  = 62
	bitrate  = 128_000
	sfuLag   = 300 * time.Millisecond
	raiseLag = 500 * time.Millisecond
	travel   = 10 * time.Millisecond
)

func newSim(t *testing.T, speakers int, seed uint64) *sim {
	start := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	return &sim{t: t, c: New(bitrate, start), start: start, speakers: speakers, maxQueue: 300 * time.Millisecond,
		rng: rand.New(rand.NewPCG(seed, 1)), ceiling: bitrate}
}

// ceilingFor is what the SFU asks every sender for under budget, carrying voices to the listener.
func ceilingFor(budget, voices int) int {
	if budget == 0 {
		return bitrate
	}
	return min(max(budget/max(voices, 1), Floor), bitrate)
}

// report is the controller's report now.
func (s *sim) report() Report { return s.c.Report(s.start.Add(s.at)) }

// run advances the clock by d, a frame at a time.
func (s *sim) run(d time.Duration) {
	for end := s.at + d; s.at < end; s.at += frame {
		for len(s.pending) > 0 && s.pending[0].at <= s.at {
			if !s.ignore {
				s.ceiling = ceilingFor(s.pending[0].budget, s.speakers)
			}
			s.pending = s.pending[1:]
		}
		// In an order of the frame's own, as the SFU's senders' goroutines write: in one order every frame, a
		// full queue dropped the last slot's every packet, which no link does.
		for _, slot := range s.rng.Perm(s.speakers) {
			if !s.silent && s.talking(slot) {
				s.send(slot)
			}
		}
		s.deliver()
		if s.ceiling < bitrate {
			s.lowered += frame
		}
		if b := s.report().Budget; len(s.budgets) == 0 && b != 0 || len(s.budgets) > 0 && b != s.budgets[len(s.budgets)-1].budget {
			s.budgets = append(s.budgets, budgetChange{s.at, b})
		}
		// What the SFU is told, as the worker tells it: a cut at once, anything else raiseLag after the last.
		if len(s.budgets) > 0 {
			b := s.budgets[len(s.budgets)-1].budget
			cut := b != 0 && (s.told == 0 || b < s.told)
			if b != s.told && (cut || s.at-s.raised >= raiseLag) {
				s.pending = append(s.pending, budgetChange{s.at + sfuLag, b})
				s.told, s.raised = b, s.at
			}
		}
	}
}

// talking is whether slot's speaker is in a sentence now. A pause sends nothing, as DTX's short packets are
// never sent (M29).
func (s *sim) talking(slot int) bool {
	if !s.turns {
		return true
	}
	if s.at >= s.turnEnds[slot] {
		s.talks[slot] = !s.talks[slot]
		lo, span := 500*time.Millisecond, 1500*time.Millisecond
		if s.talks[slot] {
			lo, span = time.Second, 2*time.Second
		}
		s.turnEnds[slot] = s.at + lo + time.Duration(s.rng.Int64N(int64(span)))
	}
	return s.talks[slot]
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
	size := s.ceiling / 400 // a 20 ms frame's payload
	if s.vbr > 0 {
		size = int(float64(size) * s.vbr)
	}
	bits := float64((size + headers) * 8)
	arrive := at
	if s.rate > 0 {
		begin := max(s.free, at)
		arrive = begin + time.Duration(bits/s.rate*float64(time.Second))
		if arrive-at > s.maxQueue {
			s.dropped++
			return
		}
		s.free = arrive
	}
	queued := arrive - at - time.Duration(bits/max(s.rate, 1)*float64(time.Second))
	if s.rate == 0 {
		queued = 0
	}
	if s.loss > 0 && s.rng.Float64() < s.loss || slot == s.starved-1 && s.rng.Float64() < 0.9 {
		s.dropped++
		return
	}
	s.delivered++
	s.queued += queued
	s.flight = append(s.flight, delivery{at: arrive + travel, slot: slot, size: size, seq: seq, wide: w, sendTime: st})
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
		s.c.Packet(d.slot, d.size, d.seq, d.wide, true, d.sendTime, !s.noTimes, s.start.Add(d.at))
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

// The done-when, on the model: three people speak over a downlink that carries four fifths of what they
// send at the channel's bitrate. Once the budget settles, every voice is still sent, below the channel's
// bitrate, and the link loses under 5%; once the limit lifts every voice is back at the channel's bitrate
// within ten seconds. Measured over 100 seeds: 0.8% lost at worst once limited, each voice at 102 to 105 kbps,
// and every voice back 2.4 s after the lift.
func TestABudgetSettlesWhereTheLinkFitsAndComesBack(t *testing.T) {
	seeds(t, 20, func(t *testing.T, seed uint64) {
		s := newSim(t, 3, seed)
		s.run(5 * time.Second)
		if r := s.report(); s.take() > 0 || r.Limited || r.Budget != 0 {
			t.Fatalf("an open link lost or limited: %+v", r)
		}
		s.rate = 0.8 * 3 * (bitrate/400 + headers) * 8 * 50
		s.run(10 * time.Second)
		s.take()
		s.run(10 * time.Second)
		r := s.report()
		if !r.Limited || r.PerVoice >= bitrate || r.PerVoice < Floor {
			t.Fatalf("on a link that carries four fifths: %+v", r)
		}
		if loss := s.take(); loss >= 0.05 {
			t.Fatalf("once limited the link lost %.2f%%, climbs included", 100*loss)
		}
		s.rate = 0
		lifted := s.at
		for s.ceiling != bitrate && s.at-lifted < 15*time.Second {
			s.run(frame)
		}
		if took := s.at - lifted; took > 10*time.Second {
			t.Fatalf("every voice was back at the channel's bitrate %v after the limit lifted", took)
		}
	})
}

// Opus sends less than it is asked for, and a tone far less: the done-when's took 85%. A budget measured
// against what arrives alone never climbed back, since what arrives stayed under it whatever the ceiling.
// Measured over 100 seeds: 0.7% lost at worst once limited, every voice back 6.3 s after the lift.
func TestSendersUnderTheirCeilingStillComeBack(t *testing.T) {
	seeds(t, 20, func(t *testing.T, seed uint64) {
		s := newSim(t, 3, seed)
		s.vbr = 0.85
		s.rate = 0.8 * 3 * (0.85*bitrate/400 + headers) * 8 * 50
		s.run(20 * time.Second)
		s.take()
		s.run(10 * time.Second)
		if r := s.report(); !r.Limited {
			t.Fatalf("on a link that carries four fifths: %+v", r)
		}
		if loss := s.take(); loss >= 0.05 {
			t.Fatalf("once limited the link lost %.2f%%", 100*loss)
		}
		s.rate = 0
		lifted := s.at
		for s.ceiling != bitrate && s.at-lifted < 15*time.Second {
			s.run(frame)
		}
		if took := s.at - lifted; took > 10*time.Second {
			t.Fatalf("every voice was back at the channel's bitrate %v after the limit lifted", took)
		}
	})
}

// What the test can see: the same link without the controller loses well past 5%.
func TestWithoutABudgetTheSameLinkLosesPastFivePercent(t *testing.T) {
	s := newSim(t, 3, 1)
	s.ignore = true
	s.rate = 0.8 * 3 * (bitrate/400 + headers) * 8 * 50
	s.run(5 * time.Second)
	s.take()
	s.run(10 * time.Second)
	if loss := s.take(); loss < 0.15 {
		t.Fatalf("three voices on a link that carries four fifths lost only %.1f%%", 100*loss)
	}
}

// A Wi-Fi link losing 8% at random is not a full one, and a lower bitrate loses just as much: a cut is
// undone, the loss is found to be the link's own, and the room's FEC is sized for it instead. Measured over
// 100 seeds: a minute lowered the senders for 4.7 s at worst.
func TestRandomLossKeepsTheBitrate(t *testing.T) {
	seeds(t, 20, func(t *testing.T, seed uint64) {
		s := newSim(t, 3, seed)
		s.loss = 0.08
		s.run(60 * time.Second)
		if r := s.report(); r.Own < 0.05 {
			t.Fatalf("8%% random loss was never found to be the link's own: %+v", r)
		}
		if s.lowered > 15*time.Second {
			t.Fatalf("random loss lowered the senders for %v of a minute, over %d changes", s.lowered, len(s.budgets))
		}
	})
}

// A deep buffer loses nothing for seconds while its queue grows, which is the delay the person hears: the
// queue cuts before the loss would.
func TestADeepBufferIsCutByItsQueue(t *testing.T) {
	seeds(t, 20, func(t *testing.T, seed uint64) {
		s := newSim(t, 3, seed)
		s.maxQueue = 2 * time.Second
		s.rate = 0.8 * 3 * (bitrate/400 + headers) * 8 * 50
		s.run(10 * time.Second)
		if _, q := s.takeBoth(); q > 400*time.Millisecond {
			t.Fatalf("a deep buffer held %v of queue on average over its first ten seconds", q)
		}
		s.takeBoth()
		s.run(30 * time.Second)
		if _, q := s.takeBoth(); q > 150*time.Millisecond {
			t.Fatalf("once limited, a deep buffer held %v of queue on average, climbs included", q)
		}
		// A queue draining after a cut is the link catching up, not a link still full: the link carries four
		// fifths, and is never cut to the floor.
		for _, b := range s.budgets {
			if b.budget != 0 && b.budget <= 3*Floor {
				t.Fatalf("a link that carries four fifths was cut to the floor at %v: %v", b.at, s.budgets)
			}
		}
	})
}

// A link losing 2% at random barely cuts: loss alone cuts on two windows' worth. Measured: 2.3 s lowered at
// worst over 100 seeds, a cut kept that the loss had halved by chance, and climbed back from.
func TestLowRandomLossBarelyCuts(t *testing.T) {
	seeds(t, 100, func(t *testing.T, seed uint64) {
		s := newSim(t, 3, seed)
		s.loss = 0.02
		s.run(60 * time.Second)
		if s.lowered > 8*time.Second {
			t.Fatalf("2%% random loss lowered the senders for %v of a minute", s.lowered)
		}
	})
}

// Numbers arriving swapped are not lost.
func TestReorderingIsNotLoss(t *testing.T) {
	s := newSim(t, 3, 1)
	s.swap = 0.3
	s.run(30 * time.Second)
	if r := s.report(); r.Limited || r.Loss != 0 || len(s.budgets) != 0 {
		t.Fatalf("a link that reorders and loses nothing: %+v, %d changes", r, len(s.budgets))
	}
}

// A link that carries less than every voice at the floor keeps every voice at the floor: nobody is dropped
// to relieve it (M36a's rule), and what is left to lose is the slow link's own.
func TestTheFloorKeepsEveryVoice(t *testing.T) {
	s := newSim(t, 3, 1)
	s.rate = 120_000
	s.run(60 * time.Second)
	for _, b := range s.budgets {
		if b.budget != 0 && b.budget < 3*Floor {
			t.Fatalf("the budget went to %d at %v, under three voices at the floor", b.budget, b.at)
		}
	}
	if r := s.report(); r.PerVoice != Floor || !r.Limited || s.ceiling != Floor {
		t.Fatalf("a link that carries less than the floor: %+v, the senders at %d", r, s.ceiling)
	}
}

// A slot that a full link starves below a speaker's pace is still a voice, and the floor is every voice's:
// counted by its pace alone, the budget fell under three voices at the floor. And from the floor, a limit
// lifted is found, if slowly: measured, 16.8 s, where the hold's loss read across the minute at the floor
// first, 19.8 s.
func TestAStarvedSlotIsStillAVoice(t *testing.T) {
	s := newSim(t, 3, 1)
	s.starved = 3
	s.rate = 120_000
	s.run(60 * time.Second)
	for _, b := range s.budgets {
		if b.budget != 0 && b.budget < 3*Floor {
			t.Fatalf("the budget went to %d at %v, under three voices at the floor", b.budget, b.at)
		}
	}
	s.starved, s.rate = 0, 0
	lifted := s.at
	for s.ceiling != bitrate && s.at-lifted < 30*time.Second {
		s.run(frame)
	}
	if took := s.at - lifted; took > 18*time.Second {
		t.Fatalf("from the floor, every voice was back %v after the limit lifted", took)
	}
}

// More people speaking share the budget, and every one of them is heard: six voices on a link that carries
// them at about half the channel's bitrate are all sent, and the link loses under 5%.
func TestSixVoicesShareTheBudget(t *testing.T) {
	seeds(t, 10, func(t *testing.T, seed uint64) {
		s := newSim(t, 6, seed)
		s.rate = 6 * (64_000/400 + headers) * 8 * 50
		s.run(20 * time.Second)
		s.take()
		s.run(20 * time.Second)
		if loss := s.take(); loss >= 0.05 {
			t.Fatalf("six voices lost %.2f%% once the budget settled", 100*loss)
		}
		if r := s.report(); r.PerVoice < Floor || r.PerVoice > 80_000 {
			t.Fatalf("six voices on a link for six at 64 kbps: %+v", r)
		}
	})
}

// A link that stays full is climbed into less and less often, never further apart than maxHold and the
// climb: each climb costs the queue it fills, and a limit lifted must be found within a few seconds.
func TestAFailedClimbBacksOffToItsCeiling(t *testing.T) {
	seeds(t, 10, func(t *testing.T, seed uint64) {
		s := newSim(t, 3, seed)
		s.rate = 0.8 * 3 * (bitrate/400 + headers) * 8 * 50
		s.run(90 * time.Second)
		var cuts []time.Duration
		for i := 1; i < len(s.budgets); i++ {
			if s.budgets[i].budget < s.budgets[i-1].budget {
				cuts = append(cuts, s.budgets[i].at)
			}
		}
		if len(cuts) < 4 {
			t.Fatalf("%d cuts in 90 s on a link that stays full", len(cuts))
		}
		for i := 2; i < len(cuts); i++ {
			if g := cuts[i] - cuts[i-1]; g < maxHold {
				t.Fatalf("cuts %v apart once a climb had failed: want the hold's ceiling, %v, at least", g, maxHold)
			}
		}
	})
}

// Nobody speaking leaves the budget alone, whatever the link: there is nothing to measure it by.
func TestNobodySpeakingChangesNothing(t *testing.T) {
	s := newSim(t, 3, 1)
	s.rate = 0.8 * 3 * (bitrate/400 + headers) * 8 * 50
	s.run(15 * time.Second)
	before := s.report()
	n := len(s.budgets)
	s.silent = true
	s.run(30 * time.Second)
	if r := s.report(); len(s.budgets) != n || r.Budget != before.Budget {
		t.Fatalf("a silence changed the budget from %d to %d", before.Budget, r.Budget)
	}
}

// Comfort noise is no voice (M29): a silence that sends an update every 400 ms says nothing of what the link
// would carry, and leaves a budget alone, however long. Judged as speech, every voice at the channel's
// bitrate under the budget lifted it after liftAfter of quiet.
func TestComfortNoiseLeavesTheBudgetAlone(t *testing.T) {
	s := newSim(t, 3, 1)
	s.rate = 0.8 * 3 * (bitrate/400 + headers) * 8 * 50
	s.run(15 * time.Second)
	before := s.report().Budget
	if before == 0 {
		t.Fatal("no budget on a link that carries four fifths")
	}
	s.silent = true
	for range 30 * 1000 / 400 {
		for slot := range s.speakers {
			s.send(slot)
		}
		s.run(400 * time.Millisecond)
	}
	if b := s.report().Budget; b != before {
		t.Fatalf("thirty seconds of comfort noise moved the budget from %d to %d", before, b)
	}
}

// What arrived is counted over the last whole second: a payload of 400 bytes every 20 ms is 160 kbps, read
// at any moment. Counted with the second under way as whole, it read up to a tenth less, which made every
// cut deeper than the link.
func TestWhatArrivedIsCountedOverAWholeSecond(t *testing.T) {
	start := time.Now()
	c := New(bitrate, start)
	at := time.Duration(0)
	for ; at < 3*time.Second; at += frame {
		c.count(400, at)
	}
	for step := range 5 {
		now := at + time.Duration(step)*frame
		c.count(400, now)
		if got := c.received(now); got < 158_000 || got > 162_000 {
			t.Fatalf("%v in: %.0f bits a second, want 160000", now, got)
		}
	}
}

// Once every voice is back at the channel's bitrate under the budget for liftAfter, the budget is lifted,
// and the SFU is told nothing applies.
func TestTheBudgetIsLiftedOnceEveryVoiceIsBack(t *testing.T) {
	s := newSim(t, 3, 1)
	s.rate = 0.8 * 3 * (bitrate/400 + headers) * 8 * 50
	s.run(15 * time.Second)
	if s.report().Budget == 0 {
		t.Fatal("no budget on a link that carries four fifths")
	}
	s.rate = 0
	s.run(30 * time.Second)
	if r := s.report(); r.Budget != 0 || r.Limited || r.PerVoice != bitrate {
		t.Fatalf("thirty seconds on an open link: %+v", r)
	}
}

// People pause. Four speak in sentences, so that in any second two or three of them are speaking and
// sometimes all four, over a downlink that carries three fifths of what four send at the channel's bitrate.
// The SFU shares the budget over every voice that spoke in VoicesHold, and the status says what each voice
// reaches the listener at from the same count. Counted over the last second, the voices of the moment, the
// budget left each a voice at the channel's bitrate in most seconds: the listener's status said nothing, or
// 43 kbps a voice at the floor, while the room was lowered for it to 32. Seen in M36a's revised pass; the
// model's speakers never paused. Measured over 20 seeds: 0.1% to 2.7% lost over the 45 s limited.
func TestTheStatusCountsTheVoicesTheSFUShares(t *testing.T) {
	seeds(t, 20, func(t *testing.T, seed uint64) {
		s := newSim(t, 4, seed)
		s.turns = true
		s.rate = 0.6 * 4 * (bitrate/400 + headers) * 8 * 50
		s.run(15 * time.Second)
		if s.report().Budget == 0 {
			t.Fatal("no budget on a link that carries three fifths of four")
		}
		s.take()
		for end := s.at + 45*time.Second; s.at < end; {
			s.run(frame)
			r := s.report()
			if r.Budget == 0 {
				continue
			}
			if want := ceilingFor(r.Budget, 4); r.PerVoice != want || r.Limited != (want < bitrate) {
				t.Fatalf("%v: the status says %d a voice, limited %v, where the SFU asks %d", s.at, r.PerVoice,
					r.Limited, want)
			}
		}
		if loss := s.take(); loss >= 0.05 {
			t.Fatalf("over 45 s limited the link lost %.2f%%", 100*loss)
		}
	})
}

// Without the numbers nothing is measured and nothing adapts; without the send times, loss alone still cuts.
func TestWhatIsNotWrittenIsNotMeasured(t *testing.T) {
	start := time.Now()
	c := New(bitrate, start)
	for i := range 500 {
		c.Packet(i%3, 320, uint16(i/3), 0, false, 0, false, start.Add(time.Duration(i)*7*time.Millisecond))
	}
	if r := c.Report(start.Add(3500 * time.Millisecond)); r.Measurable || r.Budget != 0 {
		t.Fatalf("no numbers: %+v", r)
	}
	// Without the queue, the link is found full on its loss alone, so each climb costs its overflow; the
	// budget still holds where the link fits for most of the time.
	s := newSim(t, 3, 1)
	s.noTimes = true
	s.rate = 0.8 * 3 * (bitrate/400 + headers) * 8 * 50
	s.run(40 * time.Second)
	s.take()
	s.run(20 * time.Second)
	if loss := s.take(); !s.report().Measurable || !s.report().Limited || loss > 0.05 {
		t.Fatalf("no send times on a link that carries four fifths: %+v, %.1f%% lost", s.report(), 100*loss)
	}
}

// abs-send-time wraps every 64 s, and a room where nobody speaks sends nothing. Read from the last send time
// alone, a silence past 32 s read as a queue of 64 s, which cut the first slot three people spoke into
// afterwards (M36a's manual pass), and each silence added 64 s more. A silence is no queue, however long,
// and a queue that comes after one is still seen. The longest silences put the call past ten hours, where
// the send time in nanoseconds once passed int64 and read as a queue of years.
func TestASilenceIsNoQueue(t *testing.T) {
	s := newSim(t, 3, 1)
	s.run(5 * time.Second)
	for _, quiet := range []time.Duration{31, 33, 40, 63, 64, 65, 100, 200, 3600, 10 * 3600, 30 * 3600} {
		s.silent = true
		s.run(time.Second) // what is still in flight arrives
		s.at += (quiet - 1) * time.Second
		s.silent = false
		s.run(3 * time.Second)
		if r := s.report(); len(s.budgets) != 0 || r.Queue > 10*time.Millisecond {
			t.Fatalf("after %d s of silence: the budget changed %d times, a queue of %v", quiet, len(s.budgets), r.Queue)
		}
	}
	s.rate = 0.8 * 3 * (bitrate/400 + headers) * 8 * 50
	s.run(10 * time.Second)
	if r := s.report(); !r.Limited {
		t.Fatalf("after the silences, a link that carries four fifths set no budget: %+v", r)
	}
}

// Each cut is judged before the next is made. A cut whose queue was deep took longer to settle than the
// spacing, and in between the loss it had acted on cut a second time before the first was judged. No cut
// is made while another awaits its verdict, over links whose queues are deep and lose too.
func TestEveryCutIsJudgedBeforeTheNext(t *testing.T) {
	for _, depth := range []time.Duration{300 * time.Millisecond, 800 * time.Millisecond, 1500 * time.Millisecond} {
		for _, rate := range []float64{300_000, 200_000} {
			for _, loss := range []float64{0.02, 0.08} {
				link := fmt.Sprintf("%.0f kbit/s with a %v queue, losing %.0f%%", rate/1000, depth, 100*loss)
				seeds(t, 20, func(t *testing.T, seed uint64) {
					s := newSim(t, 3, seed)
					changes := 0
					s.c.trace = func(format string, _ ...any) {
						if strings.Contains(format, "->") {
							changes++
							if s.c.judging {
								t.Fatalf("%s: a cut made while the one before awaits its verdict", link)
							}
						}
					}
					s.loss = loss
					s.run(5 * time.Second) // open, so the windows are full when the link fills
					s.maxQueue, s.rate = depth, rate
					s.run(40 * time.Second)
					if changes < 2 {
						t.Fatalf("%s: %d cuts, too few to judge any", link, changes)
					}
				})
			}
		}
	}
}

// A number never seen is not one lost: the first the listener hears may come after some the SFU sent.
func TestANumberNeverSeenIsNotLost(t *testing.T) {
	start := time.Now()
	c := New(bitrate, start)
	for n := range 140 {
		c.Packet(n%3, 320, uint16(n/3), uint16(5+n), true, 0, false, start.Add(time.Duration(n)*7*time.Millisecond))
	}
	if r := c.Report(start.Add(time.Second)); r.Loss != 0 {
		t.Fatalf("numbers from 5 on, none lost, read as %.3f lost", r.Loss)
	}
}

// A hostile SFU's numbers, sizes and send times move only this listener's budget, within its bounds: never
// a voice under the floor, never one past the channel's bitrate.
func TestForgedNumbersStayWithinTheBounds(t *testing.T) {
	start := time.Now()
	c := New(bitrate, start)
	rng := rand.New(rand.NewPCG(7, 7))
	for i := range 20000 {
		now := start.Add(time.Duration(i) * time.Millisecond)
		c.Packet(int(rng.Uint32()%(Slots+2))-1, int(rng.Int32()), uint16(rng.Uint32()), uint16(rng.Uint32()), true,
			rng.Uint32(), true, now)
		r := c.Report(now)
		if r.Budget < 0 || r.PerVoice < Floor || r.PerVoice > bitrate || r.Loss < 0 || r.Loss > 1 || r.Own < 0 ||
			r.Own > 1 || r.Queue < 0 || r.Queue > maxReported {
			t.Fatalf("after forged packet %d: %+v", i, r)
		}
	}
}
