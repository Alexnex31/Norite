// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"math"
	"math/rand/v2"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Alexnex31/Norite/daemon/voiceipc"
	"github.com/Alexnex31/Norite/voiceworker/internal/audio"
	"github.com/Alexnex31/Norite/voiceworker/internal/audio/audiotest"
	"github.com/Alexnex31/Norite/voiceworker/internal/dsp"
)

// M36a's done-when: three people speak at once, and a listener hears them over a downlink shaped to four
// fifths of what three take at the channel's bitrate, between the listener and M26's SFU. Every voice is
// heard throughout, every second of the limit: a slow link lowers the call's bitrate and never drops a
// voice. Once the budget settles the downlink loses under 5%, measured by the shaper, the far end of the
// hop, with every speaker sent below the channel's bitrate; once the shaping is lifted, every speaker is
// back at it within ten seconds. Without the controller the same link loses well past 5%, which is what
// shows the test can see it.
//
// And the case the roadmap entry's design got wrong: a speaker whose own uplink loses 15% makes no listener
// lower anybody, since that loss never reaches the SFU to take a downlink number. A downlink losing 8% at
// random lowers nobody for long, and the speakers' FEC is sized for it instead.
//
// The speakers hold push-to-talk on a tone each, so that three slots stay filled with nothing for DTX to
// skip and nothing for the voice gate to judge.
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

	if with.silentSecond != 0 {
		t.Errorf("a voice went unheard for a second of the limit, from second %d", with.silentSecond)
	}
	if with.ceiling == 0 || with.ceiling >= 128_000 || with.perVoice >= 128_000 {
		t.Errorf("on a downlink that carries four fifths, the speakers were asked for %d and the listener "+
			"reported %d a voice", with.ceiling, with.perVoice)
	}
	if with.limitedLoss >= 0.05 {
		t.Errorf("once limited, the downlink lost %.1f%% over the limit's last ten seconds, climbs included",
			100*with.limitedLoss)
	}
	if with.back > 10*time.Second {
		t.Errorf("every speaker was back at the channel's bitrate %v after the shaping lifted", with.back)
	}
	if without.limitedLoss < 0.10 {
		t.Errorf("without the controller the same downlink lost only %.1f%%", 100*without.limitedLoss)
	}
	if upLoss.everLimited || upLoss.ceiling != 0 {
		t.Errorf("a speaker's own uplink loss lowered the call: limited at some point %v, the speakers asked for %d",
			upLoss.everLimited, upLoss.ceiling)
	}
	// What makes that case the one it claims: the speaker's loss did reach the listener's jitter buffer, as
	// a gap its sequence numbers show, and the downlink lost nothing.
	if upLoss.concealed < 50 || upLoss.limitedLoss > 0.005 {
		t.Errorf("the speaker's uplink loss left the listener %d frames to conceal, and the downlink lost %.1f%%",
			upLoss.concealed, 100*upLoss.limitedLoss)
	}
	if random.limited > 8*time.Second || random.ceiling != 0 {
		t.Errorf("8%% random loss on the downlink limited the call for %v of the last twenty seconds, ending at %d",
			random.limited, random.ceiling)
	}
	if random.roomLoss < 6 {
		t.Errorf("8%% random loss on the downlink sized the speakers' FEC for %d%%", random.roomLoss)
	}
}

// downCase is one run: the downlink shaped from the sixth second to the thirtieth, the SFU told nothing of
// the downlink, one speaker's uplink losing a share at random, or the downlink losing one.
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
	// ceiling is what the SFU asked the speakers for at the limit's end, or the run's end unshaped, 0 for
	// nothing, and perVoice what the listener's downlink left a voice then; back how long after the lift
	// every speaker was back at the channel's bitrate; limited how long the listener's downlink limited the
	// call over the last twenty seconds, and everLimited whether it ever did. roomLoss is the loss the
	// speakers' FEC was sized for from the listeners at the end, in percent.
	ceiling     int
	perVoice    int
	back        time.Duration
	limited     time.Duration
	everLimited bool
	roomLoss    int
	// silentSecond is the first second of the limit in which one of the listener's three slots received
	// less than half a second of packets, 0 for none.
	silentSecond int
	// concealed is what the listener's jitter buffers concealed or recovered.
	concealed int
}

func runDownlink(t *testing.T, c downCase) downRun {
	h := startHarness(t)
	var sh *shaper
	listener := h.joinVia(t, "1", "9", &audiotest.Device{}, dsp.Settings{}, Options{bitrate: 128000, fixedDownlink: c.fixed},
		through(t, &sh))
	var mu sync.Mutex
	rng := rand.New(rand.NewPCG(3, 4))
	var speakers []*Session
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
		speakers = append(speakers, s)
	}
	if c.random > 0 {
		sh.down.lossy(c.random)
	}
	// ceiling is the highest any speaker is asked for, 0 when none is asked for anything.
	ceiling := func() (most int) {
		for _, s := range speakers {
			if b, _ := s.ctl.sendLimits(); b == 0 {
				return 0
			} else {
				most = max(most, b)
			}
		}
		return most
	}
	start := time.Now()
	var r downRun
	var open []float64
	var lost, offered int
	heard := make([]int64, 3)
	end := 42
	if !c.shaped {
		end = 30
	}
	for sec := 1; sec <= end; sec++ {
		// Read ten times a second, for when every speaker came back and how long the call was limited.
		for k := range 10 {
			time.Sleep(time.Until(start.Add(time.Duration(sec-1)*time.Second + time.Duration(k+1)*100*time.Millisecond)))
			rep := listener.ctl.down.Load().Report(time.Now())
			if rep.Limited {
				r.everLimited = true
				if sec > end-20 {
					r.limited += 100 * time.Millisecond
				}
			}
			if b := ceiling(); c.shaped && sec > 30 && r.back == 0 && (b == 0 || b >= 128_000) {
				r.back = time.Since(start.Add(30 * time.Second))
			}
		}
		for i, sl := range mediaOf(listener).slots[:3] {
			n := sl.levels.Load()
			if c.shaped && sec > 8 && sec <= 30 && n-heard[i] < 25 && r.silentSecond == 0 {
				r.silentSecond = sec
			}
			heard[i] = n
		}
		d := sh.down.take(time.Second)
		switch {
		case c.shaped && sec == 6:
			// Three voices at the channel's bitrate overflow it by a quarter.
			r.openKbps = median(open)
			sh.down.limit(0.8 * r.openKbps * 1000)
		case c.shaped && sec == 30:
			r.ceiling, r.perVoice = ceiling(), listener.ctl.down.Load().Report(time.Now()).PerVoice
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
		r.ceiling = ceiling()
		_, r.roomLoss = speakers[1].ctl.sendLimits()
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

// Everyone who speaks is heard (M36a): six people speak at once on a tone each, and one listener's
// speakers play all six. Until M36a a worker received on three slots, and the fourth voice waited for a
// slot.
func TestSixVoicesAreHeardAtOnce(t *testing.T) {
	if testing.Short() {
		t.Skip("builds M26's harness and makes real calls")
	}
	h := startHarness(t)
	out := &audiotest.Device{}
	h.join(t, "1", "9", out, Options{})
	tones := []float64{300, 450, 600, 750, 900, 1050}
	for i, hz := range tones {
		s := h.join(t, "1", strconv.Itoa(i+1), &audiotest.Device{Source: audiotest.Tone(hz, 3000)}, Options{})
		s.Input(voiceipc.Input{Mode: voiceipc.InputPushToTalk, Held: true})
	}
	time.Sleep(6 * time.Second)
	played, _ := out.Heard()
	last := played[max(0, len(played)-3*audio.SampleRate):]
	floor := toneAt(last, 375) // between two tones, none of them
	for _, hz := range tones {
		if p := toneAt(last, hz); p < 100*floor {
			t.Errorf("the tone at %.0f Hz is %.1f dB over the floor between two tones", hz, 10*math.Log10(p/floor))
		}
	}
}

// toneAt is x's power at hz, by Goertzel's algorithm.
func toneAt(x []int16, hz float64) float64 {
	w := 2 * math.Pi * hz / audio.SampleRate
	coeff := 2 * math.Cos(w)
	var s1, s2 float64
	for _, v := range x {
		s1, s2 = float64(v)+coeff*s1-s2, s1
	}
	return (s1*s1 + s2*s2 - coeff*s1*s2) / float64(max(len(x), 1))
}
