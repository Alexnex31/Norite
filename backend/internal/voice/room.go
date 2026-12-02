// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"cmp"
	"fmt"
	"math"
	"runtime/debug"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/Alexnex31/Norite/backend/internal/platform/snowflake"
	"github.com/Alexnex31/Norite/backend/voiceproto"
)

// room is one voice channel's connections.
//
// Lock order: the SFU's mu, then a room's mu, never the reverse.
type room struct {
	sfu *SFU
	id  snowflake.ID

	mu      sync.Mutex
	conns   map[snowflake.ID]*conn
	perUser map[snowflake.ID]int
	// excluded is, per receiving user, the users never forwarded to them (Control.SetExclusion).
	excluded map[snowflake.ID]map[snowflake.ID]bool
	sources  map[uint32]*source
	// nextSource numbers the room's sources; a source id is a CSRC, unique in the room.
	nextSource uint32
	gone       bool
	stop       chan struct{}
	// panicked is set by the first panic in the room's selection, which alone is logged.
	panicked atomic.Bool
	// tick is the selection's working space, under mu, kept from one tick to the next.
	tick tick
}

// tick is what one selection works in: the room's maps and lists, and a receiver's, emptied and filled
// again at every tick rather than made. A selection runs ten times a second in every room, and made afresh
// it was hundreds of allocations a tick in the process REST and the gateway share. Nothing here outlives
// the tick: a slot map, a speaking list or a source's slots kept past it is a copy, made only when it
// changed.
type tick struct {
	inRoom   map[*conn]bool
	sources  []*source
	loudness map[*source]float64
	speaking map[snowflake.ID]string
	conns    []*conn
	// fills is, per source in sources' order, the slots it fills.
	fills [][]*slot

	// A receiver's.
	candidates []*source
	entries    []voiceproto.SlotEntry
	heard      []string
	// choose's and place's.
	chosen, rest         []*source
	taken, holding, want map[*source]bool
	placed               map[*source]bool
	free                 []*slot
	fillOf               map[*source]int
}

// reset empties t for a tick, making what it has not made yet.
func (t *tick) reset() {
	if t.inRoom == nil {
		t.inRoom, t.loudness, t.speaking = map[*conn]bool{}, map[*source]float64{}, map[snowflake.ID]string{}
		t.taken, t.holding, t.want, t.placed = map[*source]bool{}, map[*source]bool{}, map[*source]bool{}, map[*source]bool{}
		t.fillOf = map[*source]int{}
		// Never nil, so that an empty one is sent as empty rather than as none.
		t.entries, t.heard = []voiceproto.SlotEntry{}, []string{}
	}
	clear(t.inRoom)
	clear(t.loudness)
	clear(t.speaking)
	clear(t.fillOf)
	// Emptied as well as shortened, so that nothing keeps a connection or a source that left the room, and up
	// to their capacity: a receiver's lists are as long as the last receiver's, and a longer one's entries
	// stay behind that.
	for _, l := range [...][]*source{t.sources, t.candidates, t.chosen, t.rest} {
		clear(l[:cap(l)])
	}
	clear(t.conns[:cap(t.conns)])
	clear(t.free[:cap(t.free)])
	for i := range t.fills {
		clear(t.fills[i][:cap(t.fills[i])])
		t.fills[i] = t.fills[i][:0]
	}
	t.sources, t.conns = t.sources[:0], t.conns[:0]
}

// kinds are the slot kinds a receiver's cap is spent over, in that order.
var kinds = [...]string{voiceproto.KindAudio, voiceproto.KindVideo}

// selectEvery is how often a room chooses its slots again as loudness changes, and so how quickly a new
// speaker takes a slot and the speaking indicator follows.
const selectEvery = 100 * time.Millisecond

// voicesHold is how long after a source last spoke it still counts among the voices a listener's budget is
// shared over (M36a), the listener's controller's count too. Counted from the speaking list alone, every
// pause between two sentences raised the room's ceiling and the next sentence cut it again, past the slow
// link first.
const voicesHold = voiceproto.VoicesHold

// incumbency is how much louder than a slot's current sender somebody must be to take it, so two voices
// near the boundary do not trade the slot back and forth.
const incumbency = 1.25

func newRoom(s *SFU, id snowflake.ID) *room {
	return &room{
		sfu:      s,
		id:       id,
		conns:    map[snowflake.ID]*conn{},
		perUser:  map[snowflake.ID]int{},
		excluded: map[snowflake.ID]map[snowflake.ID]bool{},
		sources:  map[uint32]*source{},
		stop:     make(chan struct{}),
	}
}

// run chooses the room's slots again every selectEvery until the room is gone.
func (r *room) run() {
	defer r.sfu.wg.Done()
	t := time.NewTicker(selectEvery)
	defer t.Stop()
	for {
		select {
		case <-r.stop:
			return
		case <-t.C:
			r.changed()
		}
	}
}

// admit says whether one more connection for user fits.
func (r *room) admit(user snowflake.ID) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.conns) < r.sfu.lim.ParticipantsPerRoom && r.perUser[user] < r.sfu.lim.ConnsPerUser
}

func (r *room) add(c *conn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.conns[c.id] = c
	r.perUser[c.user]++
}

func (r *room) remove(c *conn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.conns[c.id] != c {
		return
	}
	delete(r.conns, c.id)
	for id, src := range r.sources {
		if src.conn == c {
			delete(r.sources, id)
		}
	}
	if r.perUser[c.user]--; r.perUser[c.user] <= 0 {
		delete(r.perUser, c.user)
		// Kept only while the receiver is here, so the set is bounded by the room's own bound.
		delete(r.excluded, c.user)
	}
}

func (r *room) empty() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.conns) == 0
}

// members is a snapshot of the room's connections.
func (r *room) members() []*conn {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]*conn, 0, len(r.conns))
	for _, c := range r.conns {
		out = append(out, c)
	}
	return out
}

// shut marks the room gone and stops its selection. A room is freed when its last connection leaves.
func (r *room) shut() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.gone {
		r.gone = true
		close(r.stop)
	}
}

// exclude replaces receiver's exclusion set. The receiver must hold a connection in the room: the set lives
// as long as they do, which bounds it. M70 sets it after Provision returns and before the answer reaches
// the client, so no packet can be forwarded before it applies.
func (r *room) exclude(receiver snowflake.ID, users []snowflake.ID) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.perUser[receiver] == 0 {
		return false
	}
	if len(users) == 0 {
		delete(r.excluded, receiver)
		return true
	}
	set := make(map[snowflake.ID]bool, len(users))
	for _, u := range users {
		set[u] = true
	}
	r.excluded[receiver] = set
	return true
}

// addSource admits a track a connection sends. It is refused once the connection is gone, since a track
// can arrive while a connection is being closed.
func (r *room) addSource(c *conn, track *webrtc.TrackRemote, recv *webrtc.RTPReceiver) *source {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.gone || r.conns[c.id] != c {
		return nil
	}
	r.nextSource++
	src := newSource(c, r.nextSource, track, recv)
	r.sources[src.id] = src
	return src
}

func (r *room) removeSource(src *source) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sources[src.id] == src {
		delete(r.sources, src.id)
	}
}

// changed chooses the room's slots again, after anything that can change who fills them, and sends each
// connection whose slot map changed its new one. The sending happens after the room's lock is released:
// a connection too slow to take it is closed, and closing one takes the SFU's lock, which comes first.
//
// It contains a panic itself, because it runs on whatever goroutine changed the room: the room's tick, a
// close (and so every eviction, and the goroutine a contained panic starts), a track ending, a hello, and
// the backend's own SetExclusion. Contained only in the tick, the panic the tick survived came back on the
// next close, in a goroutine nothing recovers, and ended norite-server.
func (r *room) changed() {
	defer r.contain()
	for _, c := range r.assign() {
		c.flushSlots()
		c.flushSpeaking()
	}
	// Every connection's, since one held back by sendEvery goes on a later tick that changed nothing else.
	now := time.Now()
	for _, c := range r.members() {
		c.flushSend(now)
	}
}

// contain recovers a panic in the room's selection. One connection's state is not a reason to end the
// process, and the room goes on as well as it can. The first is logged with its stack and the rest are
// not: a panic on the room's own state recurs on every tick, ten a second, for as long as the room lasts.
func (r *room) contain() {
	v := recover()
	if v == nil || r.panicked.Swap(true) {
		return
	}
	r.sfu.log.Error().Stringer("room", r.id).Str("panic", fmt.Sprint(v)).
		Bytes("stack", debug.Stack()).Msg("a voice room's selection panicked; later panics in it are not logged")
}

// assign runs assignLocked under the room's lock, released by a defer: a panic in it is recovered by
// changed, and a lock it left held would stop the room, then the SFU, whose lock is taken first.
func (r *room) assign() []*conn {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.assignLocked(time.Now())
}

// assignLocked fills every receiver's slots, tells each source which slots it fills, and returns the
// connections whose slot map or speaking list changed.
func (r *room) assignLocked(now time.Time) []*conn {
	t := &r.tick
	t.reset()
	var moved []*conn
	// Every source fills nothing until the selection says otherwise, a room gone included. In id order,
	// which is the order a receiver's candidates are listed in.
	for _, src := range r.sources {
		t.sources = append(t.sources, src)
	}
	slices.SortFunc(t.sources, func(a, b *source) int { return cmp.Compare(a.id, b.id) })
	for len(t.fills) < len(t.sources) {
		t.fills = append(t.fills, nil)
	}
	for i, src := range t.sources {
		t.fillOf[src] = i
	}
	if !r.gone {
		panicHook("selection", nil)
		// Only a connection that has said hello takes part, as a receiver or as a sender (takesPart).
		inRoom := t.inRoom
		for _, c := range r.conns {
			inRoom[c] = c.takesPart()
		}
		// Those that do not take part are skipped rather than removed, so fills keeps its index.
		loudness, speaking := t.loudness, t.speaking
		for _, src := range t.sources {
			if !inRoom[src.conn] {
				continue
			}
			l, sp := src.judge(now)
			loudness[src] = l
			if sp {
				speaking[src.conn.user] = src.conn.userText
				src.spoke = now
			}
		}

		// In id order, not the map's: each source's slots are then listed the same way tick after tick,
		// which is what lets a tick that changed nothing publish nothing.
		for _, c := range r.conns {
			t.conns = append(t.conns, c)
		}
		slices.SortFunc(t.conns, func(a, b *conn) int { return cmp.Compare(a.id, b.id) })
		// What every sender is asked for (M36a): the least any listener's downlink leaves each voice it
		// hears speaking, and the most any listener's own link loses, one figure for the room.
		least, worst, budgeted := 0, 0.0, false
		for _, c := range t.conns {
			sub := c.subscription()
			changed := false
			entries := t.entries[:0]
			// The cap is over the connection's slots of every kind together, as the contract says, so
			// what one kind fills is spent before the next.
			left := sub.cap
			for _, kind := range kinds {
				slots := c.slotsByKind()[kind]
				if len(slots) == 0 {
					continue
				}
				candidates := t.candidates[:0]
				for _, src := range t.sources {
					if inRoom[c] && inRoom[src.conn] && src.kind == kind && r.mayReceive(c, src) &&
						!sub.drop[src.conn.user] {
						candidates = append(candidates, src)
					}
				}
				t.candidates = candidates
				chosen := t.choose(candidates, sub, loudness, slots)
				if n := sub.capOf(kind); n >= 0 {
					chosen = chosen[:min(len(chosen), n)]
				}
				if left >= 0 {
					chosen = chosen[:min(len(chosen), left)]
				}
				for _, s := range t.place(slots, chosen) {
					src := s.current()
					if src == nil {
						continue
					}
					if left > 0 {
						left--
					}
					if i, ok := t.fillOf[src]; ok {
						t.fills[i] = append(t.fills[i], s)
					}
					entries = append(entries, voiceproto.SlotEntry{
						Slot: s.index, Kind: s.kind, Source: src.id,
						User: src.conn.userText, Conn: src.conn.idText,
					})
				}
			}
			t.entries = entries
			if c.setSlotMap(entries) {
				changed = true
			}
			if budget, loss := c.downlinkOf(); inRoom[c] && (budget > 0 || loss > 0) {
				voices := 0
				for _, e := range entries {
					if src := r.sources[e.Source]; src != nil && now.Sub(src.spoke) < voicesHold {
						voices++
					}
				}
				if budget > 0 {
					if per := budget / max(voices, 1); !budgeted || per < least {
						least, budgeted = per, true
					}
				}
				worst = max(worst, loss)
			}
			heard := t.heard[:0]
			for user, text := range speaking {
				if !r.excluded[c.user][user] {
					heard = append(heard, text)
				}
			}
			slices.Sort(heard)
			t.heard = heard
			if c.setSpeaking(heard) {
				changed = true
			}
			if changed {
				moved = append(moved, c)
			}
		}
		want := voiceproto.Send{Op: voiceproto.OpSend,
			FECLoss: math.Round(min(worst, voiceproto.MaxRoomLoss)*1000) / 1000}
		// Never under the floor: nothing a listener reports drops a voice, or makes it worse than that.
		// One at or past the most a channel's bitrate may be asks nothing of anybody.
		if budgeted && least < voiceproto.MaxSendBitrate {
			want.MaxBitrate = max(least, voiceproto.SendFloor)
		}
		for _, c := range t.conns {
			c.setWant(want)
		}
	}
	for i, src := range t.sources {
		slots := t.fills[i]
		// Only when it changed, and then a copy: most ticks change nothing, and fills is the next tick's.
		if old := src.slots.Load(); old != nil && slices.Equal(*old, slots) {
			continue
		}
		var kept []*slot
		if len(slots) > 0 {
			kept = slices.Clone(slots)
		}
		src.slots.Store(&kept)
	}
	return moved
}

// choose orders the candidates for a receiver's slots: the users it pinned first, in the order it pinned
// them, then everybody else from the loudest down. Whoever already holds one of these slots counts as
// louder by incumbency and wins a tie; otherwise equal loudness keeps the order sources arrived in.
//
// What it returns is the tick's, and holds until it is next called.
func (t *tick) choose(candidates []*source, sub subscription, loudness map[*source]float64, slots []*slot) []*source {
	if t.taken == nil {
		t.reset()
	}
	chosen, taken, holding := t.chosen[:0], t.taken, t.holding
	clear(taken)
	clear(holding)
	for _, user := range sub.pin {
		for _, src := range candidates {
			if src.conn.user == user && !taken[src] {
				chosen = append(chosen, src)
				taken[src] = true
			}
		}
	}
	for _, s := range slots {
		if src := s.current(); src != nil {
			holding[src] = true
		}
	}
	score := func(src *source) float64 {
		if holding[src] {
			return loudness[src] * incumbency
		}
		return loudness[src]
	}
	rest := t.rest[:0]
	for _, src := range candidates {
		if !taken[src] {
			rest = append(rest, src)
		}
	}
	// Stable, over candidates already in arrival order. A tie goes to the holder first: in silence every
	// score is zero, and without that the slot would move to the earliest arrival each time the room
	// went quiet.
	slices.SortStableFunc(rest, func(a, b *source) int {
		if c := cmp.Compare(score(b), score(a)); c != 0 {
			return c
		}
		switch {
		case holding[a] && !holding[b]:
			return -1
		case holding[b] && !holding[a]:
			return 1
		}
		return 0
	})
	t.rest = rest
	t.chosen = append(chosen, rest...)
	return t.chosen
}

// mayReceive says whether c may be sent src at all: never its own user's tracks, and never a user the
// server has excluded for it. Neither is the client's to override.
func (r *room) mayReceive(c *conn, src *source) bool {
	return src.conn.user != c.user && !r.excluded[c.user][src.conn.user]
}

// place puts the first len(slots) of chosen, in order of preference, into slots. A source already in a slot
// stays in it, so a receiver's slots change only as much as the choice does; a source no longer chosen
// leaves its slot, and newcomers fill the slots left free in order.
func (t *tick) place(slots []*slot, chosen []*source) []*slot {
	if len(chosen) > len(slots) {
		chosen = chosen[:len(slots)]
	}
	if t.want == nil {
		t.reset()
	}
	want, placed := t.want, t.placed
	clear(want)
	clear(placed)
	for _, src := range chosen {
		want[src] = true
	}
	t.free = t.free[:0]
	for _, s := range slots {
		if cur := s.current(); cur != nil && want[cur] && !placed[cur] {
			placed[cur] = true
			continue
		}
		t.free = append(t.free, s)
	}
	free := t.free
	for _, src := range chosen {
		if placed[src] {
			continue
		}
		free[0].assign(src)
		free = free[1:]
	}
	for _, s := range free {
		s.assign(nil)
	}
	return slots
}
