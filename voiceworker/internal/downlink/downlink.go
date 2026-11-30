// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package downlink finds how much audio a listener's downlink carries (M36a). M31's congestion package
// adapts what a caller sends to its uplink; this finds a listener's budget, which the SFU turns into a
// ceiling on what every sender in the room sends, so that a slow link lowers the call's bitrate and never
// drops a voice: everyone in a call who speaks is heard.
//
// It measures the SFU → listener hop alone, from what the SFU writes on every packet it sends (since M36a):
// a transport-wide number counted over all of the listener's slots, and abs-send-time. A gap in the numbers
// is a packet this hop lost, since a packet a speaker's uplink lost never reached the SFU to take one; the
// sequence numbers a slot rewrites add both hops' losses together and cannot be used. Arrival minus send
// time, against the smallest seen in the last ten seconds, is how long a packet waited in a queue on the way,
// as congestion reads its uplink's: only differences count, so the two clocks need not agree.
//
// The budget is cut when the downlink is full, loss past cutLoss or a queue standing, to a share of what
// arrived over the last second, which is what the link carried. Random loss is not a full link, and a lower
// bitrate cannot fix it, so a cut is also the test of which it was: if loss does not fall after it and no
// queue stood, the cut is undone, and that much loss is the link's own until it rises past it; the room's
// FEC is sized for it instead. After a clean hold the budget climbs, a share a second, until the link fills
// again or every voice heard is at the channel's bitrate, where the budget is lifted.
//
// Loss is noisy over the windows a call can wait for, and a rule judged at every packet meets its noise
// often: every window here was lengthened after a model of the link, downlink_test.go's sim, cut on random
// loss over many seeds. Random loss near the cut line itself, 3% to 5%, is the case it decides worst: the
// line cannot tell 5% random from 5% overflow.
//
// Nothing here matters while nobody speaks: a slot nobody speaks into sends nothing, and the budget waits.
// A slot is filled while its own sequence numbers advance at a speaker's pace, which they do on a lossy link
// as on a clean one.
//
// Every time it reads is handed to it, so a test drives it on a clock of its own.
package downlink

import (
	"math"
	"sync"
	"time"

	"github.com/Alexnex31/Norite/backend/voiceproto"
)

const (
	// lossWindow is how many numbers of known outcome the loss is counted over, three seconds of one slot's
	// speech and one of three slots': congestion's window, for congestion's reason.
	lossWindow = 150
	// cutWindow is how many numbers of known outcome loss alone cuts on: two seconds of three slots.
	cutWindow = 2 * lossWindow
	// reorder is how far the newest number must be past one missing for it to count as lost. The SFU writes
	// each slot from its sender's goroutine, so two numbers can arrive swapped; one arriving after it was
	// counted lost is taken back.
	reorder = 50
	// decided is the fewest numbers of known outcome a hold's loss is judged on: a second of one slot's
	// speech. A cut is judged on lossWindow of them, and loss alone cuts on cutWindow.
	decided = 50
	// cutLoss is the loss past which the budget is cut: the done-when's 5%. rise is the least loss must rise
	// past what was found to be the link's own before it cuts again; more when a window's noise is more
	// (risen). At 8% random loss, five points is two standard deviations of a window of 150, and judged at
	// every packet it cut every ten seconds.
	cutLoss = 0.05
	rise    = 0.05
	// forgetOwn is how long a link must stay clean for the loss found to be its own to be forgotten.
	forgetOwn = 10 * time.Second
	// cleanLoss is the loss a whole window must stay under for forgetOwn before the link's own loss is
	// forgotten, and cleanQueue the queue a hold must stay under for the budget to climb.
	cleanLoss  = 0.02
	cleanQueue = 30 * time.Millisecond
	// fullQueue is the queue that, standing for standFor without draining, cuts: a person notices 100 ms
	// added to a call. A queue that drains is a link catching up, which a cut a moment ago is what makes it.
	// draining is how much it must have fallen to be draining.
	fullQueue = 100 * time.Millisecond
	standFor  = time.Second
	draining  = 10 * time.Millisecond
	// standingOver is how long the queue is read over to say it stands: the least any packet waited.
	standingOver = 500 * time.Millisecond
	// settle is how long after a cut its packets start: the budget reaching the SFU, the SFU's ceiling
	// reaching each sender and their next frame crossing back, on top of the queue that held packets sent
	// before it. The worker and the SFU each send a change at once when the last was a second ago.
	settle = time.Second
	// spacing is the least time between two cuts: the SFU bounds a connection's messages at twenty a
	// second, and a cut needs its packets to be judged.
	spacing = time.Second
	// cutTo is the share of what arrived over the last second a cut leaves: what a full link carried, less
	// room for the queue it built to drain.
	cutTo = 0.85
	// climb is how much the budget grows a second while the link stays clean, and headroom how far past what
	// arrives it may grow, over the share of the budget the senders were using when the climb began. A queue
	// grows slowly while the senders are a little past the link, and is seen standing seconds later: at
	// GCC's half more, the model's budget had climbed a quarter past the link by then. Against what arrives
	// alone, the done-when's tones, which Opus encodes at about 85% of what it is asked for, never climbed
	// at all. From the floor back to 128 kbps a voice takes under ten seconds, the done-when's.
	climb    = 0.15
	headroom = 1.15
	// leastUse bounds the share a climb measures the senders' use by: under it, nobody speaks loudly enough
	// to say what the link would carry.
	leastUse = 0.5
	// minHold and maxHold bound the clean hold before the budget climbs after a cut; it doubles at each cut
	// a climb ran into, and is back at minHold after forgiveAfter without one.
	minHold      = 3 * time.Second
	maxHold      = 6 * time.Second
	forgiveAfter = 30 * time.Second
	// liftAfter is how long every voice heard must stay at the channel's bitrate under the budget before the
	// budget is lifted.
	liftAfter = 10 * time.Second
	// active is how far a slot's sequence numbers must have advanced in the last activeOver for it to count
	// as filled: a speaker sends fifty packets a second, a silence a comfort-noise update every 400 ms.
	active     = 20
	activeOver = time.Second
	// heardOver is how long a slot anything arrived on counts as a voice for the floor: the SFU's own hold
	// on a voice that paused (voiceproto.VoicesHold), and long enough that a slot a full link starves to a
	// packet every few hundred milliseconds is never missed.
	heardOver = voiceproto.VoicesHold
	// slotRing is how many of each slot's arrivals are kept to read that by.
	slotRing = 64
	// baseWindow is how long the smallest delay is remembered, in two halves as congestion keeps it.
	baseWindow = 10 * time.Second
	// ring is how many numbers are remembered, past the window and the margin with room for a burst.
	ring = 1024
	// recent is how many arrivals the standing queue is read over: more than standingOver of every slot
	// speaking at once.
	recent = 1024
	// buckets and bucket are the second what arrived is counted over.
	buckets = 10
	bucket  = 100 * time.Millisecond
	// Slots is the most slots a listener has (session.Slots, which a test holds equal).
	Slots = voiceproto.ListenerSlots
	// Floor is the least a voice is sent at for a slow listener (voiceproto.SendFloor).
	Floor = voiceproto.SendFloor
	// maxReported bounds the queue a Report gives.
	maxReported = 10 * time.Second
)

// Report is what the controller has decided, and what it decided on, for the call's status.
type Report struct {
	// Budget is the audio this downlink carries, in bits a second of payload, or 0 while no budget applies:
	// the link never filled, or every voice was back at the channel's bitrate for liftAfter. It is what the
	// SFU is told.
	Budget int
	// PerVoice is what the budget leaves each voice heard now, Floor at least and the channel's bitrate at
	// most, and Limited whether that is under the channel's bitrate: the downlink lowers the call.
	PerVoice int
	Limited  bool
	// Loss is the downlink's loss over its window, Own the share of it found to be the link's own, which a
	// lower bitrate does not help and the room's FEC is sized for, and Queue the queue standing on it.
	Loss  float64
	Own   float64
	Queue time.Duration
	// Measurable is whether the SFU writes what the controller reads. Without it nothing adapts.
	Measurable bool
}

type number struct {
	n        int64
	received bool
}

type slotArrival struct {
	at  time.Duration
	seq uint16
}

type arrival struct {
	at    time.Duration
	queue time.Duration
}

// Controller is one call's. Packet is called by each slot's reader, and the rest by anyone.
type Controller struct {
	mu      sync.Mutex
	base    time.Time
	bitrate int

	// budget is what the downlink was found to carry, while limited.
	budget  float64
	limited bool

	// The numbers: newest is the highest seen, extended past the 16 bits' wrap.
	nums      [ring]number
	newest    int64
	numbered  bool
	measuring bool

	// The send times, extended past abs-send-time's 64 s wrap, in its 2^-18 s units, and when the last arrived.
	sentExt int64
	timedAt time.Duration
	timed   bool
	// The smallest delay in each half of baseWindow, and the arrivals' queues, newest last.
	minNow, minPrev time.Duration
	half            time.Duration
	haveBase        bool
	arrivals        [recent]arrival
	arrN, arrNext   int
	// standingSince is when the queue last stood past fullQueue without draining, and standingAt what it
	// stood at then.
	standingSince, standingAt time.Duration
	standing                  bool
	// least is the standing queue as the last send time left it, which decide reads rather than scan again.
	least time.Duration

	// What arrived, in payload bits, in each bucket of the last second, and which bucket each counts.
	bits   [buckets]int64
	bucket [buckets]int64

	// Slot activity: each slot's newest arrivals, with their sequence numbers, and when each slot was last
	// at a speaker's pace, if ever.
	slotAt  [Slots][slotRing]slotArrival
	slotN   [Slots]int
	pacedAt [Slots]time.Duration
	paced   [Slots]bool

	// A cut in effect: when it was made, and the first number that arrived once settled, which it is judged
	// from. judging is set while it awaits its verdict; before is the budget it cut from, and wasLimited
	// whether there was one.
	changedAt  time.Duration
	changed    bool
	settledAt  time.Duration
	judgeFrom  int64
	judgeSet   bool
	judging    bool
	before     float64
	wasLimited bool
	causeLoss  float64
	queueCut   bool
	queueSeen  bool
	ownLoss    float64
	ownSeen    time.Duration
	// The climb: whether the link has been clean since cleanSince, from number cleanFrom, and when the
	// budget last grew. climbed is
	// whether it grew since the last cut, which a cut then charges to the hold.
	cleanSince time.Duration
	cleanFrom  int64
	clean      bool
	grewAt     time.Duration
	climbed    bool
	use        float64
	hold       time.Duration
	lastFail   time.Duration
	failed     bool
	// atBitrate is since when every voice heard has been at the channel's bitrate under the budget.
	atBitrate time.Duration
	lifting   bool

	// trace, a test's, hears each change and each verdict.
	trace func(format string, args ...any)
}

// New starts with no budget, a call as it would be without the controller; bitrate is the channel's, which
// no voice is sent past.
func New(bitrate int, now time.Time) *Controller {
	c := &Controller{base: now, bitrate: max(bitrate, Floor), hold: minHold}
	c.forget()
	return c
}

// forget empties the ring of numbers. An entry holds no number until one is written there: the zero value
// would read as number 0, lost.
func (c *Controller) forget() {
	for i := range c.nums {
		c.nums[i] = number{n: math.MinInt64}
	}
}

// Report is the decision as it stands, at now.
func (c *Controller) Report(now time.Time) Report {
	c.mu.Lock()
	defer c.mu.Unlock()
	at := now.Sub(c.base)
	loss, _ := c.lossOver(c.newest-reorder-lossWindow+1, c.newest-reorder)
	// The queue is the SFU's send times read against arrivals, which a hostile one can make anything: it is
	// reported within maxReported.
	r := Report{PerVoice: c.bitrate, Loss: loss, Own: c.ownLoss, Queue: min(c.standingQueue(), maxReported),
		Measurable: c.measuring}
	if c.limited {
		r.Budget = int(c.budget)
		r.PerVoice = c.perVoice(c.voices(at))
		r.Limited = r.PerVoice < c.bitrate
	}
	return r
}

// perVoice is what the budget leaves each of voices.
func (c *Controller) perVoice(voices int) int {
	return min(max(int(c.budget)/max(voices, 1), Floor), c.bitrate)
}

// Packet is one packet received on slot, with its payload's size, the slot's sequence number, the
// transport-wide number and the send time the SFU wrote, each with whether it was there, and when it
// arrived.
func (c *Controller) Packet(slot, size int, seq uint16, wide uint16, hasWide bool, sendTime uint32, hasTime bool,
	now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	at := now.Sub(c.base)
	if slot >= 0 && slot < Slots {
		c.slotAt[slot][c.slotN[slot]%slotRing] = slotArrival{at: at, seq: seq}
		c.slotN[slot]++
		if c.atPace(slot, at) {
			c.pacedAt[slot], c.paced[slot] = at, true
		}
	}
	c.count(size, at)
	if !hasWide {
		return
	}
	c.measuring = true
	c.number(wide)
	if hasTime {
		c.delay(sendTime, at)
	}
	if c.changed && !c.judgeSet && at-c.changedAt >= c.settledAt {
		c.judgeFrom, c.judgeSet = c.newest, true
	}
	c.decide(at)
}

// count adds a payload of size bytes to what arrived at at.
func (c *Controller) count(size int, at time.Duration) {
	if at < 0 {
		return
	}
	b := int64(at / bucket)
	i := b % buckets
	if c.bucket[i] != b {
		c.bucket[i], c.bits[i] = b, 0
	}
	c.bits[i] += int64(max(size, 0)) * 8
}

// received is the payload that arrived over the last buckets-1 whole buckets before at's, in bits a second:
// the bucket at is in has not filled yet, and counted as whole it read a tenth less than arrived, which held
// the climb back.
func (c *Controller) received(at time.Duration) float64 {
	now := int64(at / bucket)
	var sum int64
	for i := range buckets {
		if d := now - c.bucket[i]; d >= 1 && d < buckets {
			sum += c.bits[i]
		}
	}
	return float64(sum) * float64(time.Second) / float64((buckets-1)*bucket)
}

// number takes one transport-wide number in.
func (c *Controller) number(wide uint16) {
	if !c.numbered {
		c.numbered, c.newest = true, int64(wide)
		c.nums[idx(c.newest)] = number{n: c.newest, received: true}
		return
	}
	n := c.newest + int64(int16(wide-uint16(c.newest))) //nolint:gosec // the 16 bits' signed distance
	switch {
	case n > c.newest+ring/2:
		// A jump forward nothing explains: the numbering started again. Everything before is forgotten,
		// rather than counted as half a ring lost.
		c.forget()
		c.newest = n
		c.nums[idx(n)] = number{n: n, received: true}
		c.judgeSet = false
	case n > c.newest:
		for k := c.newest + 1; k < n; k++ {
			c.nums[idx(k)] = number{n: k}
		}
		c.nums[idx(n)] = number{n: n, received: true}
		c.newest = n
	default:
		// Late, not lost, when the ring still holds it; older than the ring, nothing.
		if e := &c.nums[idx(n)]; e.n == n {
			e.received = true
		}
	}
}

// idx is where number k is kept.
func idx(k int64) int64 { return ((k % ring) + ring) % ring }

// delay takes one send time in, and the queue the packet waited in.
func (c *Controller) delay(sendTime uint32, at time.Duration) {
	// The 24 bits wrap every 64 s, and a room where nobody speaks sends nothing, so the distance from the last
	// send time alone is 64 s wrong after any silence past 32 s: M36a's manual pass read a minute's silence as
	// a 64 s queue, and cut. A send time is read nearest to where the arrivals put it, the last one plus the
	// time since it arrived, which is right while the queue moves by less than 32 s between two packets.
	if !c.timed {
		c.timed, c.sentExt, c.timedAt = true, int64(sendTime), at
	}
	expect := c.sentExt + int64((at-c.timedAt).Seconds()*(1<<18))
	d := int32((sendTime-uint32(expect))<<8) >> 8 //nolint:gosec // abs-send-time's 24 bits' signed distance
	c.sentExt, c.timedAt = expect+int64(d), at
	// Whole seconds and the fraction apart: in one product the nanoseconds pass int64 after 9.8 hours.
	sent := time.Duration(c.sentExt>>18)*time.Second + time.Duration((c.sentExt&(1<<18-1))*int64(time.Second)>>18)
	oneWay := at - sent
	if !c.haveBase || at-c.half > baseWindow/2 {
		c.minPrev, c.minNow, c.half = c.minNow, oneWay, at
		if !c.haveBase {
			c.minPrev = oneWay
		}
		c.haveBase = true
	}
	c.minNow = min(c.minNow, oneWay)
	q := max(oneWay-min(c.minNow, c.minPrev), 0)
	c.arrivals[c.arrNext] = arrival{at: at, queue: q}
	c.arrNext = (c.arrNext + 1) % recent
	c.arrN = min(c.arrN+1, recent)
	// Until a change has settled, what stands is the queue from before it, still arriving.
	sq := c.standingQueue()
	c.least = sq
	if sq > fullQueue && (!c.changed || at-c.changedAt >= c.settledAt) {
		if !c.standing || sq < c.standingAt-draining {
			c.standing, c.standingSince, c.standingAt = true, at, sq
		}
	} else {
		c.standing = false
	}
}

// standingQueue is the least any packet waited over standingOver: a queue every packet waited in stands.
func (c *Controller) standingQueue() time.Duration {
	least, _ := c.queues()
	return least
}

// queues is the least and the most any packet waited over standingOver.
func (c *Controller) queues() (least, most time.Duration) {
	if c.arrN == 0 {
		return 0, 0
	}
	newest := c.arrivals[(c.arrNext-1+recent)%recent].at
	least = -1
	for i := range c.arrN {
		a := c.arrivals[(c.arrNext-1-i+recent)%recent]
		if newest-a.at > standingOver {
			break
		}
		if least < 0 || a.queue < least {
			least = a.queue
		}
		most = max(most, a.queue)
	}
	return max(least, 0), most
}

// lossOver is the share of numbers from..to lost, and how many of them are known.
func (c *Controller) lossOver(from, to int64) (float64, int) {
	from = max(from, c.newest-ring+1)
	lost, known := 0, 0
	for k := from; k <= to; k++ {
		e := c.nums[idx(k)]
		if e.n != k {
			continue
		}
		known++
		if !e.received {
			lost++
		}
	}
	if known == 0 {
		return 0, 0
	}
	return float64(lost) / float64(known), known
}

// filled is how many slots are at a speaker's pace now.
func (c *Controller) filled(at time.Duration) int {
	n := 0
	for s := range Slots {
		if c.atPace(s, at) {
			n++
		}
	}
	return n
}

// atPace is whether slot s's sequence numbers advanced by active in the last activeOver.
func (c *Controller) atPace(s int, at time.Duration) bool {
	kept := min(c.slotN[s], slotRing)
	if kept < 2 {
		return false
	}
	newest := c.slotAt[s][(c.slotN[s]-1)%slotRing]
	if at-newest.at > activeOver {
		return false
	}
	span := 0
	for i := 1; i < kept; i++ {
		a := c.slotAt[s][(c.slotN[s]-1-i)%slotRing]
		if at-a.at > activeOver {
			break
		}
		span = max(span, int(int16(newest.seq-a.seq))) //nolint:gosec // the 16 bits' signed distance
	}
	return span >= active
}

// voices is how many slots were at a speaker's pace in the last VoicesHold: the voices the SFU shares a
// budget over, which a conversation's pauses do not take from it.
func (c *Controller) voices(at time.Duration) int {
	n := 0
	for s := range Slots {
		if c.paced[s] && at-c.pacedAt[s] < voiceproto.VoicesHold {
			n++
		}
	}
	return n
}

// heard is how many slots anything arrived on in the last heardOver.
func (c *Controller) heard(at time.Duration) int {
	n := 0
	for s := range Slots {
		if c.slotN[s] > 0 && at-c.slotAt[s][(c.slotN[s]-1)%slotRing].at <= heardOver {
			n++
		}
	}
	return n
}

// decide is the controller's one step, after each packet.
func (c *Controller) decide(at time.Duration) {
	queue := c.least
	// A cut is judged before anything else is decided. Until it has settled there is nothing to judge it
	// on, and what arrives is still the queue and the loss it acted on: read again, they cut a second time
	// before the first was judged, once a queue past 600 ms made settling outlast the spacing.
	if c.judging {
		if !c.judgeSet {
			return
		}
		if queue > fullQueue {
			c.queueSeen = true
		}
		// Judged on a window's worth, which random loss needs to be told from a full link: on 50 numbers 8%
		// random loss reads anywhere from 2% to 14%.
		if loss, known := c.lossOver(c.judgeFrom, c.newest-reorder); known >= lossWindow {
			c.verdict(loss, at)
		}
		return
	}
	if c.changed && at-c.changedAt < spacing {
		return
	}
	speaking, voices := c.filled(at), c.voices(at)
	// What arrived since the last cut settled, never what it acted on: cutWindow numbers of it. On 50, 3%
	// random loss read past 5% one window in four, and on 150, 2% random loss cut every half minute. A full
	// link with a queue is cut by its queue, within a second.
	from := c.newest - reorder - cutWindow + 1
	if c.judgeSet {
		from = max(from, c.judgeFrom)
	}
	loss, known := c.lossOver(from, c.newest-reorder)
	// The link's own loss is gone once a whole window has stayed clean for forgetOwn. Forgotten on one
	// clean window, 8% random loss read clean often enough to be forgotten every few seconds.
	if known < lossWindow || loss > cleanLoss {
		c.ownSeen = at
	} else if c.ownLoss > 0 && at-c.ownSeen >= forgetOwn {
		c.ownLoss = 0
	}
	if c.failed && at-c.lastFail > forgiveAfter {
		c.failed, c.hold = false, minHold
	}
	full := c.standing && at-c.standingSince >= standFor
	lossy := known >= cutWindow && loss > max(cutLoss, risen(c.ownLoss))
	got := c.received(at)
	if full || lossy {
		// A budget never asks a voice for less than the floor: nothing below it relieves the link without
		// dropping somebody, and at the floor what is left to lose is this link's alone. Every slot anything
		// arrived on counts here, since a link this full starves one of them below a speaker's pace, and
		// counted by its pace alone the budget fell under three voices' floor and climbed back the longer.
		to := max(cutTo*got, float64(Floor*max(c.heard(at), 1)))
		if c.limited {
			to = min(to, c.budget)
		}
		if c.limited && to >= c.budget {
			return
		}
		if c.climbed {
			c.failed, c.lastFail = true, at
			c.hold = min(2*c.hold, maxHold)
		}
		c.before, c.wasLimited = c.budget, c.limited
		c.change(to, at)
		c.judging, c.causeLoss, c.queueCut, c.clean, c.climbed, c.lifting = true, loss, full, false, false, false
		return
	}
	if !c.limited {
		return
	}
	// Nobody speaking at a speaker's pace, comfort noise alone, says nothing of what the link would carry,
	// and every voice heard is at the channel's bitrate whatever the budget: a minute of quiet lifted it.
	if queue > cleanQueue || speaking == 0 {
		c.clean = false
		return
	}
	if !c.clean {
		c.clean, c.cleanSince, c.cleanFrom, c.grewAt = true, at, c.newest+1, at
		return
	}
	// The hold is counted from the cut, and minHold of it was clean: the loss over it is judged once, since
	// judged at every packet random loss never stayed under any line for three seconds.
	if at-c.cleanSince < minHold || at-c.changedAt < c.hold {
		c.grewAt = at
		return
	}
	if !c.climbed {
		if held, n := c.lossOver(c.cleanFrom, c.newest-reorder); n >= decided && held > max(cutLoss, risen(c.ownLoss)) {
			c.clean = false // not clean after all: the hold starts again
			return
		}
		c.use = min(max(got/c.budget, leastUse), 1)
	}
	// Every voice at the channel's bitrate under the budget for liftAfter: the budget is lifted.
	if c.perVoice(voices) >= c.bitrate {
		if !c.lifting {
			c.lifting, c.atBitrate = true, at
		} else if at-c.atBitrate >= liftAfter {
			c.lift(at)
			return
		}
	} else {
		c.lifting = false
	}
	grown := c.budget * (1 + climb*(at-c.grewAt).Seconds())
	c.grewAt = at
	ceiling := max(c.budget, headroom*got/c.use)
	c.budget = min(grown, ceiling, float64(c.bitrate*Slots))
	c.climbed = true
}

// verdict judges the cut in effect on the loss since it settled.
func (c *Controller) verdict(loss float64, at time.Duration) {
	if c.trace != nil {
		c.trace("%v: verdict on %.0f, loss %.3f against %.3f, queue %v/%v, own %.3f", at, c.budget, loss,
			c.causeLoss, c.queueCut, c.queueSeen, c.ownLoss)
	}
	c.judging = false
	// Loss that did not halve, or that is still past half the cut line, with no queue to say the link was
	// full, was the link's own: a lower bitrate carried just as badly. The cut is undone, and that much loss
	// no longer cuts. A window that read high made a cause that halved by chance, and 3% random loss kept a
	// cut it did not need.
	if !c.queueCut && !c.queueSeen && (loss >= c.causeLoss/2 || loss > cutLoss/2) {
		// Measured over everything the ring holds, a thousand numbers, the most found so far: a window of
		// 150 read 8% random loss as anywhere from 5% to 11%, and the next window reading high cut again.
		long, _ := c.lossOver(c.newest-ring+reorder+1, c.newest-reorder)
		c.ownLoss = max(c.ownLoss, loss, long)
		if c.trace != nil {
			c.trace("%v: undone, own %.3f", at, c.ownLoss)
		}
		c.budget, c.limited = c.before, c.wasLimited
	}
	c.queueSeen = false
}

// risen is the loss past which a link losing own of its own is losing more: three standard deviations of a
// window's count, and rise at least.
func risen(own float64) float64 {
	if own <= 0 {
		return 0
	}
	return own + max(rise, 3*math.Sqrt(own*(1-own)/lossWindow))
}

// change sets the budget, starting the wait for its packets.
func (c *Controller) change(to float64, at time.Duration) {
	if c.trace != nil {
		c.trace("%v: %.0f -> %.0f, own %.3f", at, c.budget, to, c.ownLoss)
	}
	c.budget, c.limited = to, true
	c.changed, c.changedAt, c.judgeSet = true, at, false
	// Packets sent before the cut are still in the queue: they arrive within settle and the longest any
	// packet has just waited.
	_, most := c.queues()
	c.settledAt = settle + most
}

// lift ends the budget: every voice was back at the channel's bitrate under it.
func (c *Controller) lift(at time.Duration) {
	if c.trace != nil {
		c.trace("%v: %.0f lifted", at, c.budget)
	}
	c.budget, c.limited, c.lifting, c.climbed, c.clean = 0, false, false, false, false
}
