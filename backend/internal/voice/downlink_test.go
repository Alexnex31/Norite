// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Alexnex31/Norite/backend/internal/voice/voicetest"
	"github.com/Alexnex31/Norite/backend/voiceproto"
)

// M36a: what the SFU sends a listener carries a transport-wide number, counted over all its slots, and when
// it was sent. A gap in the numbers is then a packet the downlink lost, and never one a speaker's uplink
// did, which never reached the SFU to take a number: the sequence numbers a slot rewrites cannot tell the two
// apart. Two speakers fill the listener's two slots, and one of them loses every fifth packet on the way up.
func TestADownlinkIsNumberedOverItsSlotsAndNotForAnUplinksLoss(t *testing.T) {
	s := newSFU(t, nil)
	room := ids.MustNext()
	listener := joinWith(t, s, room, ids.MustNext(), voicetest.Options{Slots: 2, Downlink: true})
	a := join(t, s, room, ids.MustNext(), 1)
	b := join(t, s, room, ids.MustNext(), 1)

	tone := voicetest.TonePackets()[:50]
	everyFifth := func(i int) bool { return i%5 == 4 }
	start := time.Now()
	sendEach(t, map[*voicetest.Client]voicetest.SendOptions{
		a.client: {Level: voicetest.Loud},
		b.client: {Level: voicetest.Loud, Lost: everyFifth},
	}, tone)
	took := time.Since(start)

	got := listener.client.ReceivedAll()
	if len(got) != 50+40 {
		t.Fatalf("the listener received %d packets, want the 90 the two speakers' uplinks delivered", len(got))
	}
	wide := make([]int, 0, len(got))
	for i, p := range got {
		if p.Wide < 0 || p.SendTime < 0 {
			t.Fatalf("packet %d carries a transport-wide number %d and a send time %d", i, p.Wide, p.SendTime)
		}
		wide = append(wide, p.Wide)
	}
	slices.Sort(wide)
	for i := 1; i < len(wide); i++ {
		if wide[i] != wide[i-1]+1 {
			t.Fatalf("the listener's numbers skip from %d to %d over %d packets: a gap the downlink did not lose",
				wide[i-1], wide[i], len(wide))
		}
	}

	// The send times of one slot advance as the speaker sent, a frame apart, across 50 frames: abs-send-time
	// is seconds in 6.18 fixed point, wrapping every 64 s.
	first := listener.client.Received(listener.client.SlotMids()[0])
	span := time.Duration(float64((first[len(first)-1].SendTime-first[0].SendTime)&0xffffff) / (1 << 18) *
		float64(time.Second))
	if span <= 0 || span > took+100*time.Millisecond {
		t.Fatalf("one slot's send times span %v, over a send that took %v", span, took)
	}
}

// A listener that offered neither extension gets neither, as every client did before M36a: the slot writes
// only what was negotiated.
func TestAListenerOfferingNoDownlinkExtensionGetsNone(t *testing.T) {
	s := newSFU(t, nil)
	room := ids.MustNext()
	listener := join(t, s, room, ids.MustNext(), 1)
	a := join(t, s, room, ids.MustNext(), 1)
	send(t, map[*voicetest.Client][][]byte{a.client: voicetest.TonePackets()[:10]},
		voicetest.SendOptions{Level: voicetest.Loud})
	got := listener.client.ReceivedAll()
	if len(got) == 0 {
		t.Fatal("nothing arrived")
	}
	for i, p := range got {
		if p.Wide >= 0 || p.SendTime >= 0 || p.Extensions != 1 {
			t.Fatalf("packet %d: %d extensions, number %d, send time %d", i, p.Extensions, p.Wide, p.SendTime)
		}
	}
}

// Only a packet written takes a number: one the slot drops, from a sender that no longer holds it, takes
// none, or the listener would count it lost.
func TestAPacketTheSlotDropsTakesNoNumber(t *testing.T) {
	w := &written{}
	s := testSlot(w)
	s.track.b.wideID = 2
	a := &source{id: 1, codec: "audio/opus"}
	b := &source{id: 2, codec: "audio/opus"}
	at := time.Now()
	s.assign(a)
	s.write(a, pkt(1, 0), nil, at)
	s.write(b, pkt(9, 0), nil, at) // not the slot's sender
	s.write(a, pkt(2, 960), nil, at.Add(20*time.Millisecond))
	if len(w.out) != 2 {
		t.Fatalf("%d packets written, want 2", len(w.out))
	}
	for i, h := range w.out {
		got := h.GetExtension(2)
		if len(got) != 2 || int(got[0])<<8|int(got[1]) != i {
			t.Fatalf("packet %d carries the number %v, want %d", i, got, i)
		}
	}
}

// sendEach sends packets from each client with its own options, at once, and waits for them to arrive.
func sendEach(t *testing.T, sends map[*voicetest.Client]voicetest.SendOptions, packets [][]byte) {
	t.Helper()
	var wg sync.WaitGroup
	errs := make(chan error, len(sends))
	for c, opts := range sends {
		wg.Go(func() { errs <- c.Send(t.Context(), packets, opts) })
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(300 * time.Millisecond)
}

// The room asks every sender for one figure (M36a): the least any listener's budget leaves each voice it
// hears speaking, never under the floor, and FEC for the most any listener's own link loses. A cut goes at
// a room nobody limits asks nothing.
func TestTheRoomIsSentItsSlowestListenersShare(t *testing.T) {
	s := newSFU(t, nil)
	room := ids.MustNext()
	slow := join(t, s, room, ids.MustNext(), 3)
	fast := join(t, s, room, ids.MustNext(), 3)
	a := join(t, s, room, ids.MustNext(), 3)
	b := join(t, s, room, ids.MustNext(), 3)
	require := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	require(slow.client.SendMessage(voiceproto.Downlink{Op: voiceproto.OpDownlink, Budget: 100_000, Loss: 0.08}))
	require(fast.client.SendMessage(voiceproto.Downlink{Op: voiceproto.OpDownlink, Budget: 300_000, Loss: 0.02}))

	speaking := make(chan struct{})
	go func() {
		defer close(speaking)
		tone := voicetest.TonePackets()
		for range 3 {
			sendEach(t, map[*voicetest.Client]voicetest.SendOptions{
				a.client: {Level: voicetest.Loud}, b.client: {Level: voicetest.Loud},
			}, tone)
		}
	}()
	// Two voices speak to the slow listener: 50 kbps each, under the fast one's 150.
	for _, c := range []*voicetest.Client{a.client, b.client} {
		waitSend(t, c, voiceproto.Send{Op: voiceproto.OpSend, MaxBitrate: 50_000, FECLoss: 0.08})
	}
	// Under the floor, the floor: nothing the slow listener says drops a voice.
	require(slow.client.SendMessage(voiceproto.Downlink{Op: voiceproto.OpDownlink, Budget: 20_000, Loss: 0.08}))
	waitSend(t, a.client, voiceproto.Send{Op: voiceproto.OpSend, MaxBitrate: voiceproto.SendFloor, FECLoss: 0.08})
	// Nobody limited, nothing asked; the loss past MaxRoomLoss is cut to it.
	require(slow.client.SendMessage(voiceproto.Downlink{Op: voiceproto.OpDownlink, Budget: 0, Loss: 0.5}))
	require(fast.client.SendMessage(voiceproto.Downlink{Op: voiceproto.OpDownlink, Budget: 0, Loss: 0}))
	waitSend(t, a.client, voiceproto.Send{Op: voiceproto.OpSend, FECLoss: voiceproto.MaxRoomLoss})
	<-speaking
}

// waitSend waits for c to be asked for want.
func waitSend(t *testing.T, c *voicetest.Client, want voiceproto.Send) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := c.WaitFor(ctx, func(op string, raw []byte) bool {
		var m voiceproto.Send
		return op == voiceproto.OpSend && voiceproto.Decode(raw, &m) == nil && m == want
	}); err != nil {
		var last []string
		for _, m := range c.Messages() {
			if op, _ := voiceproto.OpOf(m); op == voiceproto.OpSend {
				last = append(last, string(m))
			}
		}
		t.Fatalf("no %+v: %v; sends %v", want, err, last)
	}
}

// A downlink past its bounds is not one: the connection is refused, as a malformed subscribe is.
func TestADownlinkPastItsBoundsIsRefused(t *testing.T) {
	for name, raw := range map[string]string{
		"a budget under zero":   `{"op":"downlink","budget":-1,"loss":0}`,
		"a budget past slots'":  fmt.Sprintf(`{"op":"downlink","budget":%d,"loss":0}`, voiceproto.MaxBudget+1),
		"a loss past the whole": `{"op":"downlink","budget":0,"loss":1.5}`,
		"a loss under zero":     `{"op":"downlink","budget":0,"loss":-0.1}`,
	} {
		t.Run(name, func(t *testing.T) {
			s := newSFU(t, nil)
			c := join(t, s, ids.MustNext(), ids.MustNext(), 1)
			if err := c.client.SendRawUnchecked([]byte(raw)); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			m, err := c.client.WaitFor(ctx, func(op string, _ []byte) bool { return op == voiceproto.OpRefused })
			if err != nil || !strings.Contains(string(m), "downlink is malformed") {
				t.Fatalf("%s: %s, %v", raw, m, err)
			}
		})
	}
}

// A pause between two sentences is not a voice gone (voicesHold): the budget stays shared over those who
// spoke, and the ceiling stays where it was. Counted from the speaking list alone, every pause raised it
// and the next sentence came in at the raise, over the slow link first.
func TestAPauseKeepsTheCeiling(t *testing.T) {
	s := newSFU(t, nil)
	room := ids.MustNext()
	slow := join(t, s, room, ids.MustNext(), 3)
	a := join(t, s, room, ids.MustNext(), 3)
	b := join(t, s, room, ids.MustNext(), 3)
	if err := slow.client.SendMessage(voiceproto.Downlink{Op: voiceproto.OpDownlink, Budget: 100_000}); err != nil {
		t.Fatal(err)
	}
	both := map[*voicetest.Client]voicetest.SendOptions{a.client: {Level: voicetest.Loud}, b.client: {Level: voicetest.Loud}}
	sendEach(t, both, voicetest.TonePackets()[:50])
	waitSend(t, a.client, voiceproto.Send{Op: voiceproto.OpSend, MaxBitrate: 50_000})
	before := len(a.client.Messages())
	time.Sleep(2500 * time.Millisecond)
	for _, m := range a.client.Messages()[before:] {
		if op, _ := voiceproto.OpOf(m); op == voiceproto.OpSend {
			t.Fatalf("a pause of two seconds changed the ceiling: %s", m)
		}
	}
}

// A cut goes at once and a raise sendEvery after the last, a loss risen at once and one fallen spaced: each
// moment more of a ceiling too high is the slow link's queue, and a climb sent at every tick would be ten
// messages a second to every sender.
func TestACutIsSentAtOnceAndARaiseIsSpaced(t *testing.T) {
	c := &conn{helloed: true}
	at := time.Now()
	ask := func(after time.Duration, maxBitrate int, loss float64) voiceproto.Send {
		c.setWant(voiceproto.Send{Op: voiceproto.OpSend, MaxBitrate: maxBitrate, FECLoss: loss})
		c.flushSend(at.Add(after))
		return c.sent
	}
	at10 := 10 * time.Millisecond
	if got := ask(0, 64_000, 0.05); got.MaxBitrate != 64_000 {
		t.Fatalf("the first ceiling waited: %+v", got)
	}
	if got := ask(at10, 80_000, 0.05); got.MaxBitrate != 64_000 {
		t.Fatalf("a raise went before sendEvery: %+v", got)
	}
	if got := ask(2*at10, 40_000, 0.05); got.MaxBitrate != 40_000 {
		t.Fatalf("a cut waited: %+v", got)
	}
	if got := ask(3*at10, 40_000, 0.08); got.FECLoss != 0.08 {
		t.Fatalf("a loss risen waited: %+v", got)
	}
	if got := ask(4*at10, 40_000, 0.02); got.FECLoss != 0.08 {
		t.Fatalf("a loss fallen went before sendEvery: %+v", got)
	}
	if got := ask(3*at10+sendEvery, 0, 0.02); got.MaxBitrate != 0 || got.FECLoss != 0.02 {
		t.Fatalf("a lift sendEvery after the last: %+v", got)
	}
	if got := ask(4*at10+sendEvery, 32_000, 0.02); got.MaxBitrate != 32_000 {
		t.Fatalf("a ceiling after none waited: %+v", got)
	}
}
