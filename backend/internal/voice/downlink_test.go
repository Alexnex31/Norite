// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Alexnex31/Norite/backend/internal/voice/voicetest"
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
