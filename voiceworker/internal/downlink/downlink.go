// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package downlink decides how many people a listener hears at once from what its own downlink carries
// (M36a). M31's congestion package adapts what a caller sends to the uplink; this adapts what the SFU sends
// a listener, which a listener can only make smaller by asking for fewer slots.
//
// It measures the SFU → listener hop alone, from what the SFU writes on every packet it sends (since M36a):
// a transport-wide number counted over all of the listener's slots, and abs-send-time. A gap in the numbers
// is a packet this hop lost, since a packet a speaker's uplink lost never reached the SFU to take one; the
// sequence numbers a slot rewrites add both hops' losses together and cannot be used. Arrival minus send
// time, against the smallest seen in the last ten seconds, is how long a packet waited in a queue on the way,
// as congestion reads its uplink's: only differences count, so the two clocks need not agree.
//
// A slot is cut when the downlink is full: loss past cutLoss, or a queue standing. Random loss is not a full
// link, and a cut cannot fix it, so a cut is also the test of which it was: if loss does not fall after it
// and no queue stood, the cut is undone, and that much loss is the link's own until it rises past it. Once
// cut, the only way to learn the link carries more is to try more, so after a clean hold a slot is tried
// again, the hold doubling at each failed try up to maxHold, so that a lifted limit is found within a few
// seconds. A try that fills a queue is undone at once.
//
// Loss is noisy over the windows a call can wait for, and a rule judged at every packet meets its noise
// often: every window here was lengthened after a model of the link, downlink_test.go's sim, cut on random
// loss over many seeds. Random loss near the cut line itself, 3% to 5%, is the case it decides worst: the
// line cannot tell 5% random from 5% overflow, and a minute of three people speaking at once was capped for
// up to 26 s of it in the model.
//
// Nothing here matters while fewer people speak than the cap allows: a slot nobody speaks into sends
// nothing. So the controller acts only while the cap binds, every slot it allows filled. A slot is filled
// while its own sequence numbers advance at a speaker's pace, which they do on a lossy link as on a clean
// one, where counting what arrived would call a slot losing most of its packets empty.
//
// Every time it reads is handed to it, so a test drives it on a clock of its own.
package downlink

import (
	"math"
	"sync"
	"time"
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
	// speech. A change is judged on lossWindow of them, and loss alone cuts on cutWindow.
	decided = 50
	// cutLoss is the loss past which the cap comes down a slot: the done-when's 5%. rise is the least loss
	// must rise past what was found to be the link's own before it cuts again; more when a window's noise is
	// more (risen). At 8% random loss, five points is two standard deviations of a window of 150, and judged
	// at every packet it cut every ten seconds.
	cutLoss = 0.05
	rise    = 0.05
	// forgetOwn is how long a link must stay clean for the loss found to be its own to be forgotten.
	forgetOwn = 10 * time.Second
	// cleanLoss is the loss a whole window must stay under for forgetOwn before the link's own loss is
	// forgotten, and cleanQueue the queue a hold must stay under for a slot to be tried again.
	cleanLoss  = 0.02
	cleanQueue = 30 * time.Millisecond
	// fullQueue is the queue that, standing for standFor without draining, cuts: a person notices 100 ms
	// added to a call. A queue that drains is a link catching up, which a cut a moment ago is what makes it:
	// counted as standing, a try that failed drained over two seconds at two slots and cut a second slot.
	// draining is how much it must have fallen to be draining.
	fullQueue = 100 * time.Millisecond
	standFor  = time.Second
	draining  = 10 * time.Millisecond
	// standingOver is how long the queue is read over to say it stands: the least any packet waited.
	standingOver = 500 * time.Millisecond
	// settle is how long after a change its packets start: the subscribe reaching the SFU and its next tick,
	// on top of the queue that held packets sent before it.
	settle = 400 * time.Millisecond
	// spacing is the least time between two changes: the SFU bounds a connection's messages at twenty a
	// second, and the person's own changes are folded into the same subscribe (M36a's plan, finding 10).
	spacing = time.Second
	// minHold and maxHold bound the clean hold before a slot is tried again; it doubles at each failed try
	// and is back at minHold after forgiveAfter without one. With one failed try in hand, a limit lifted is
	// found within ten seconds: the done-when's few seconds.
	minHold      = 3 * time.Second
	maxHold      = 6 * time.Second
	forgiveAfter = 30 * time.Second
	// active is how far a slot's sequence numbers must have advanced in the last activeOver for it to count
	// as filled: a speaker sends fifty packets a second, a silence a comfort-noise update every 400 ms.
	active     = 20
	activeOver = time.Second
	// slotRing is how many of each slot's arrivals are kept to read that by.
	slotRing = 64
	// baseWindow is how long the smallest delay is remembered, in two halves as congestion keeps it.
	baseWindow = 10 * time.Second
	// ring is how many numbers are remembered, past the window and the margin with room for a burst.
	ring = 1024
	// recent is how many arrivals the standing queue is read over, a second at three slots' rate and more.
	recent = 256
	// Slots is the most slots a listener has (session.Slots, which a test holds equal).
	Slots = 3
	// maxReported bounds the queue a Report gives.
	maxReported = 10 * time.Second
)

// Report is what the controller has decided, and what it decided on, for the call's status.
type Report struct {
	// Cap is how many slots the downlink carries, at most the ceiling; Capped whether that is fewer.
	Cap    int
	Capped bool
	// Loss is the downlink's loss over its window, and Queue the queue standing on it.
	Loss  float64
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
	mu   sync.Mutex
	base time.Time

	// cap is what is asked for: the fewer of the person's ceiling and link, what the link was found to carry.
	// The link's is kept apart, so that a person who caps lower and then lifts their cap comes back to what
	// the link carries, not to every slot and the overflow that finds it again.
	ceiling, cap, link int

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

	// Slot activity: each slot's newest arrivals, with their sequence numbers.
	slotAt [Slots][slotRing]slotArrival
	slotN  [Slots]int

	// A change in effect: when it was made, and the first number that arrived once settled, which it is
	// judged from. judging is set while a cut or a try awaits its verdict; kind says which.
	changedAt  time.Duration
	changed    bool
	settledAt  time.Duration
	judgeFrom  int64
	judgeSet   bool
	judging    int // judgeNone, judgeCut or judgeTry
	causeLoss  float64
	queueCut   bool
	queueSeen  bool
	ownLoss    float64
	ownSeen    time.Duration
	cleanSince time.Duration
	cleanFrom  int64
	clean      bool
	hold       time.Duration
	lastFail   time.Duration
	failed     bool

	// trace, a test's, hears each change and each verdict.
	trace func(format string, args ...any)
}

const (
	judgeNone = iota
	judgeCut
	judgeTry
)

// New starts at ceiling, every slot the person allows: a call starts as it would without the controller.
func New(ceiling int, now time.Time) *Controller {
	ceiling = min(max(ceiling, 0), Slots)
	c := &Controller{base: now, ceiling: ceiling, cap: ceiling, link: Slots, hold: minHold}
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

// SetCeiling is the person's cap changing: the cap is the fewer of it and what the link carries.
func (c *Controller) SetCeiling(ceiling int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ceiling = min(max(ceiling, 0), Slots)
	if ceiling == c.ceiling {
		// Every subscribe the person sends sets it, a local mute's too: one that leaves it alone leaves the
		// controller alone.
		return
	}
	c.ceiling = ceiling
	// A change still being judged is judged no further: its verdict would move the cap from the person's,
	// not from what was tried, and a try at three under a person's two that failed left the link at one. A
	// try is taken back, since nothing showed the link carries it; a cut stands, until a try finds otherwise.
	if c.judging == judgeTry {
		c.link--
	}
	c.judging, c.queueSeen, c.clean = judgeNone, false, false
	c.cap = min(c.link, c.ceiling)
}

// Report is the decision as it stands.
func (c *Controller) Report() Report {
	c.mu.Lock()
	defer c.mu.Unlock()
	loss, _ := c.lossOver(c.newest-reorder-lossWindow+1, c.newest-reorder)
	// The queue is the SFU's send times read against arrivals, which a hostile one can make anything: it is
	// reported within maxReported.
	return Report{Cap: c.cap, Capped: c.cap < c.ceiling, Loss: loss, Queue: min(c.standingQueue(), maxReported),
		Measurable: c.measuring}
}

// Packet is one packet received on slot, with the slot's sequence number, the transport-wide number and the
// send time the SFU wrote, each with whether it was there, and when it arrived.
func (c *Controller) Packet(slot int, seq uint16, wide uint16, hasWide bool, sendTime uint32, hasTime bool,
	now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	at := now.Sub(c.base)
	if slot >= 0 && slot < Slots {
		c.slotAt[slot][c.slotN[slot]%slotRing] = slotArrival{at: at, seq: seq}
		c.slotN[slot]++
	}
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

// filled is how many slots' sequence numbers advanced by active in the last activeOver.
func (c *Controller) filled(at time.Duration) int {
	n := 0
	for s := range Slots {
		kept := min(c.slotN[s], slotRing)
		if kept < 2 {
			continue
		}
		newest := c.slotAt[s][(c.slotN[s]-1)%slotRing]
		if at-newest.at > activeOver {
			continue
		}
		span := 0
		for i := 1; i < kept; i++ {
			a := c.slotAt[s][(c.slotN[s]-1-i)%slotRing]
			if at-a.at > activeOver {
				break
			}
			span = max(span, int(int16(newest.seq-a.seq))) //nolint:gosec // the 16 bits' signed distance
		}
		if span >= active {
			n++
		}
	}
	return n
}

// decide is the controller's one step, after each packet.
func (c *Controller) decide(at time.Duration) {
	if c.ceiling == 0 {
		return
	}
	queue := c.least
	// A change is judged before anything else is decided. Until it has settled there is nothing to judge
	// it on, and what arrives is still the queue and the loss it acted on: read again, they cut a second slot
	// before the first was judged, once a queue past 600 ms made settling outlast the spacing.
	if c.judging != judgeNone {
		if !c.judgeSet {
			return
		}
		if queue > fullQueue {
			c.queueSeen = true
		}
		loss, known := c.lossOver(c.judgeFrom, c.newest-reorder)
		// A try that fills a queue has failed, and is undone at once: each moment more is the queue's.
		// Otherwise a change is judged on a window's worth, which random loss needs to be told from a full
		// link: on 50 numbers 8% random loss reads anywhere from 2% to 14%.
		if (c.judging == judgeTry && c.queueSeen) || known >= lossWindow {
			c.verdict(loss, at)
		}
		return
	}
	if c.changed && at-c.changedAt < spacing {
		return
	}
	binds := c.filled(at) >= c.cap
	// What arrived since the last change settled, never what it acted on: cutWindow numbers of it. On 50,
	// as the plan had it, 3% random loss read past 5% one window in four, and on 150, 2% random loss cut
	// every half minute. A full link with a queue is cut by its queue, within a second.
	from := c.newest - reorder - cutWindow + 1
	if c.judgeSet {
		from = max(from, c.judgeFrom)
	}
	loss, known := c.lossOver(from, c.newest-reorder)
	enough := cutWindow
	// The link's own loss is gone once a whole window has stayed clean for forgetOwn. Forgotten on one
	// clean window, 8% random loss read clean often enough to be forgotten every few seconds.
	if known < lossWindow || loss > cleanLoss {
		c.ownSeen = at
	} else if c.ownLoss > 0 && at-c.ownSeen >= forgetOwn {
		c.ownLoss = 0
	}
	full := c.standing && at-c.standingSince >= standFor
	lossy := known >= enough && loss > max(cutLoss, risen(c.ownLoss))
	if binds && c.cap > 1 && (full || lossy) {
		c.change(c.cap-1, at)
		c.judging, c.causeLoss, c.queueCut, c.clean = judgeCut, loss, full, false
		return
	}
	if c.failed && at-c.lastFail > forgiveAfter {
		c.failed, c.hold = false, minHold
	}
	// A slot is tried again once the hold has passed since the last change, and minHold of it was clean
	// while the cap bound: no queue throughout, and loss over the whole of it under what would cut. The plan
	// had 2%: a cut kept on a link losing 3% at random then never tried a slot again. The hold is counted from the change, not from when the link came clean, which a queue a
	// failed try filled takes seconds to drain to: counted from there, a limit lifted after a failed try
	// took 11 s to find. The loss is judged once, over the whole clean stretch, since judged at every packet
	// random loss never stayed under any line for three seconds.
	if !binds || c.cap >= c.ceiling || queue > cleanQueue {
		c.clean = false
		return
	}
	if !c.clean {
		c.clean, c.cleanSince, c.cleanFrom = true, at, c.newest+1
		return
	}
	if at-c.cleanSince < minHold || (c.changed && at-c.changedAt < c.hold) {
		return
	}
	if held, n := c.lossOver(c.cleanFrom, c.newest-reorder); n >= decided && held > max(cutLoss, risen(c.ownLoss)) {
		c.clean = false // not clean after all: the hold starts again
		return
	}
	c.change(c.cap+1, at)
	c.judging, c.clean = judgeTry, false
}

// verdict judges the change in effect on the loss since it settled.
func (c *Controller) verdict(loss float64, at time.Duration) {
	if c.trace != nil {
		c.trace("%v: verdict %d on %d, loss %.3f against %.3f, queue %v/%v, own %.3f", at, c.judging, c.cap, loss,
			c.causeLoss, c.queueCut, c.queueSeen, c.ownLoss)
	}
	kind := c.judging
	c.judging = judgeNone
	switch kind {
	case judgeCut:
		// Loss that did not halve, or that is still past half the cut line, with no queue to say the link was
		// full, was the link's own: fewer slots carried just as badly. The cut is undone, and that much loss no
		// longer cuts. A window that read high made a cause that halved by chance, and 3% random loss kept a
		// cut it did not need.
		if !c.queueCut && !c.queueSeen && (loss >= c.causeLoss/2 || loss > cutLoss/2) {
			// Measured over everything the ring holds, a thousand numbers, the most found so far: a window of
			// 150 read 8% random loss as anywhere from 5% to 11%, and the next window reading high cut again.
			long, _ := c.lossOver(c.newest-ring+reorder+1, c.newest-reorder)
			c.ownLoss = max(c.ownLoss, loss, long)
			c.change(c.cap+1, at)
		}
	case judgeTry:
		if c.queueSeen || loss > max(cutLoss, risen(c.ownLoss)) {
			c.change(c.cap-1, at)
			c.failed, c.lastFail = true, at
			c.hold = min(2*c.hold, maxHold)
		}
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

// change sets the cap, starting the wait for its packets.
func (c *Controller) change(to int, at time.Duration) {
	if c.trace != nil {
		c.trace("%v: %d -> %d, own %.3f", at, c.cap, to, c.ownLoss)
	}
	c.cap = min(max(to, 1), c.ceiling)
	c.link = c.cap
	c.changed, c.changedAt, c.judgeSet = true, at, false
	// Packets sent before the change are still in the queue: they arrive within settle and the longest any
	// packet has just waited.
	_, most := c.queues()
	c.settledAt = settle + most
}
