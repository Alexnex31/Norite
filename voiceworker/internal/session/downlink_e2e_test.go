// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"math/rand/v2"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Alexnex31/Norite/daemon/voiceipc"
	"github.com/Alexnex31/Norite/voiceworker/internal/audio/audiotest"
	"github.com/Alexnex31/Norite/voiceworker/internal/dsp"
)

// M36a's done-when: three people speak at once, and a listener hears them over a downlink shaped below what
// three need and above what two do, between the listener and M26's SFU. Once the listener has capped
// itself, the downlink loses under 5%, measured by the shaper, the far end of the hop; once the shaping is
// lifted, the listener is back on three slots within ten seconds. Without the controller the same link
// loses well past 5%, which is what shows the test can see it.
//
// And the case the roadmap entry's design got wrong: a speaker whose own uplink loses 15% makes no listener
// cap itself, since that loss never reaches the SFU to take a downlink number. A downlink losing 8% at
// random keeps every slot.
//
// The speakers hold push-to-talk on a tone each, so that three slots stay filled with nothing for DTX to
// skip and nothing for the voice gate to judge: a reading's pauses would leave the cap binding by chance.
func TestTheListenerFollowsAConstrainedDownlink(t *testing.T) {
	if testing.Short() {
		t.Skip("builds M26's harness and makes real calls through a shaped link")
	}
	var with, without, upLoss, random downRun
	t.Run("shaped", func(t *testing.T) {
		t.Run("with the controller", func(t *testing.T) { t.Parallel(); with = runDownlink(t, downCase{shaped: true}) })
		t.Run("without", func(t *testing.T) {
			t.Parallel()
			without = runDownlink(t, downCase{shaped: true, fixed: true})
		})
	})
	t.Run("unshaped", func(t *testing.T) {
		t.Run("a speaker's uplink losing 15%", func(t *testing.T) {
			t.Parallel()
			upLoss = runDownlink(t, downCase{speakerLoss: 0.15})
		})
		t.Run("a downlink losing 8% at random", func(t *testing.T) {
			t.Parallel()
			random = runDownlink(t, downCase{random: 0.08})
		})
	})
	if t.Failed() {
		return
	}
	t.Logf("with: %+v", with)
	t.Logf("without: %+v", without)
	t.Logf("a speaker's uplink losing: %+v", upLoss)
	t.Logf("random loss: %+v", random)

	if with.cap != 2 {
		t.Errorf("on a downlink that carries two slots the listener's cap settled at %d", with.cap)
	}
	if with.limitedLoss >= 0.05 {
		t.Errorf("once capped, the downlink lost %.1f%% over the limit's last ten seconds, tries included",
			100*with.limitedLoss)
	}
	if with.back > 10*time.Second {
		t.Errorf("every slot came back %v after the shaping lifted", with.back)
	}
	if without.limitedLoss < 0.10 {
		t.Errorf("without the controller the same downlink lost only %.1f%%", 100*without.limitedLoss)
	}
	if upLoss.everCapped || upLoss.cap != 3 {
		t.Errorf("a speaker's own uplink loss capped the listener: %d slots, capped at some point %v", upLoss.cap,
			upLoss.everCapped)
	}
	// What makes that case the one it claims: the speaker's loss did reach the listener's jitter buffer, as
	// a gap its sequence numbers show, and the downlink lost nothing.
	if upLoss.concealed < 50 || upLoss.limitedLoss > 0.005 {
		t.Errorf("the speaker's uplink loss left the listener %d frames to conceal, and the downlink lost %.1f%%",
			upLoss.concealed, 100*upLoss.limitedLoss)
	}
	if random.cap != 3 || random.capped > 8*time.Second {
		t.Errorf("8%% random loss on the downlink left %d slots, capped for %v of the last twenty seconds",
			random.cap, random.capped)
	}
}

// downCase is one run: the downlink shaped from the sixth second to the thirtieth, the SFU filling every slot
// whatever it carries, one speaker's uplink losing a share at random, or the downlink losing one.
type downCase struct {
	shaped      bool
	fixed       bool
	speakerLoss float64
	random      float64
}

type downRun struct {
	// openKbps is what three slots took on the wire before the shaping; limitedLoss what the downlink lost
	// in the limit's last ten seconds, or over the last twenty unshaped.
	openKbps    float64
	limitedLoss float64
	// cap is the listener's cap at the limit's end, or the run's end unshaped; back how long after the lift
	// every slot came back; capped how long the listener was capped over the last twenty seconds, and
	// everCapped whether it ever was.
	cap        int
	back       time.Duration
	capped     time.Duration
	everCapped bool
	// concealed is what the listener's jitter buffers concealed or recovered.
	concealed int
}

func runDownlink(t *testing.T, c downCase) downRun {
	h := startHarness(t)
	var sh *shaper
	listener := h.joinVia(t, "1", "9", &audiotest.Device{}, dsp.Settings{}, Options{fixedCap: c.fixed}, through(t, &sh))
	var mu sync.Mutex
	rng := rand.New(rand.NewPCG(3, 4))
	for i, hz := range []float64{330, 550, 770} {
		opts := Options{bitrate: 128000}
		if i == 0 && c.speakerLoss > 0 {
			opts.Lossy = func() bool {
				mu.Lock()
				defer mu.Unlock()
				return rng.Float64() < c.speakerLoss
			}
		}
		s := h.join(t, "1", strconv.Itoa(i+1), &audiotest.Device{Source: audiotest.Tone(hz, 6000)}, opts)
		s.Input(voiceipc.Input{Mode: voiceipc.InputPushToTalk, Held: true})
	}
	if c.random > 0 {
		sh.down.lossy(c.random)
	}
	start := time.Now()
	var r downRun
	var open []float64
	var lost, offered int
	end := 42
	if !c.shaped {
		end = 30
	}
	capOf := func() int { return listener.ctl.down.Report().Cap }
	for sec := 1; sec <= end; sec++ {
		// Read ten times a second, for when every slot came back and how long the listener was capped.
		for k := range 10 {
			time.Sleep(time.Until(start.Add(time.Duration(sec-1)*time.Second + time.Duration(k+1)*100*time.Millisecond)))
			rep := listener.ctl.down.Report()
			if rep.Capped {
				r.everCapped = true
				if sec > end-20 {
					r.capped += 100 * time.Millisecond
				}
			}
			if c.shaped && sec > 30 && r.back == 0 && rep.Cap == 3 {
				r.back = time.Since(start.Add(30 * time.Second))
			}
		}
		d := sh.down.take(time.Second)
		switch {
		case c.shaped && sec == 6:
			// Between what two slots and three take: three overflow it by a fifth, two use four fifths.
			r.openKbps = median(open)
			sh.down.limit(0.8 * r.openKbps * 1000)
		case c.shaped && sec == 30:
			r.cap = capOf()
			sh.down.limit(0)
		}
		switch {
		case sec > 2 && sec <= 6:
			open = append(open, d.wireKbps)
		case c.shaped && sec > 20 && sec <= 30, !c.shaped && sec > end-20:
			lost += d.dropped
			offered += d.packets + d.dropped
		}
	}
	if !c.shaped {
		r.cap = capOf()
	}
	if c.shaped && r.back == 0 {
		r.back = time.Duration(end-30) * time.Second
	}
	r.limitedLoss = float64(lost) / float64(max(offered, 1))
	for _, sl := range mediaOf(listener).slots {
		st := sl.buf.Stats()
		r.concealed += st.Concealed + st.Recovered
	}
	return r
}
