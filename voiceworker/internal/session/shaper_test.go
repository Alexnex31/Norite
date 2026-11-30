// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"errors"
	"math/rand/v2"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// shaper is a constrained link between one caller and the SFU (M31): in each direction a token bucket with a
// drop-tail queue, as a home router's is. It is a UDP hop of its own, so what it drops and delays is what
// each end measures, where Options.Lossy drops a packet before it is ever numbered or sent. M31 shaped the
// uplink, the caller's audio to the SFU; M36a shapes the downlink too, the slots the SFU sends a listener,
// and may drop a share of it at random after the queue, as a Wi-Fi link does.
//
// The caller reaches it by the SFU's answer, rewritten to name its port (through); the SFU, which is
// ICE-lite, answers whatever address the checks come from, which is the shaper's own socket. M27's
// public_addresses would announce it instead, but refuses a loopback address, rightly.
type shaper struct {
	ln  *net.UDPConn
	sfu *net.UDPAddr

	mu     sync.Mutex
	client *net.UDPAddr
	upConn *net.UDPConn
	// up is the caller's audio towards the SFU, down the SFU's towards the caller.
	up, down *lane
}

// lane is one direction: its bucket, its queue, and what it delivered of the audio since the last take.
type lane struct {
	out chan shaped

	mu       sync.Mutex
	rate     float64 // bits a second, counted on the UDP payload and IPv4's 28 bytes; zero is unlimited
	maxQueue time.Duration
	random   float64 // the share dropped at random after the queue
	rng      *rand.Rand
	free     time.Time
	// What was delivered of the audio since the last take, and dropped by the queue or at random.
	bytes, wire, packets, dropped int
	queued                        time.Duration
}

type shaped struct {
	b     []byte
	at    time.Time
	audio bool
	queue time.Duration
}

func newLane() *lane {
	return &lane{out: make(chan shaped, 4096), maxQueue: 300 * time.Millisecond, rng: rand.New(rand.NewPCG(1, 2))}
}

func newShaper(t *testing.T, sfu *net.UDPAddr) *shaper {
	t.Helper()
	ln, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	s := &shaper{ln: ln, sfu: sfu, up: newLane(), down: newLane()}
	t.Cleanup(func() {
		_ = ln.Close()
		s.mu.Lock()
		if s.upConn != nil {
			_ = s.upConn.Close()
		}
		s.mu.Unlock()
	})
	go s.uplink()
	go s.up.deliver(func(b []byte) error {
		s.mu.Lock()
		up := s.upConn
		s.mu.Unlock()
		_, err := up.Write(b)
		return err
	})
	go s.down.deliver(func(b []byte) error {
		s.mu.Lock()
		to := s.client
		s.mu.Unlock()
		_, err := s.ln.WriteToUDP(b, to)
		return err
	})
	return s
}

var hostCandidate = regexp.MustCompile(`(a=candidate:\S+ \d+ udp \d+ 127\.0\.0\.1 )(\d+)( typ host)`)

// through makes the SFU's answer name the shaper, which then forwards to the port it named. Every
// candidate must be the SFU's one media port on loopback, once for each component, or the call would go
// around the shaper.
func through(t *testing.T, sh **shaper) func(string) string {
	return func(sdp string) string {
		m := hostCandidate.FindAllStringSubmatch(sdp, -1)
		if len(m) == 0 || strings.Count(sdp, "a=candidate:") != len(m) {
			t.Fatalf("the answer has %d loopback candidates of %d:\n%s", len(m), strings.Count(sdp, "a=candidate:"), sdp)
		}
		for _, c := range m {
			if c[2] != m[0][2] {
				t.Fatalf("the answer names two ports:\n%s", sdp)
			}
		}
		port, _ := strconv.Atoi(m[0][2])
		*sh = newShaper(t, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
		at := strconv.Itoa((*sh).ln.LocalAddr().(*net.UDPAddr).Port)
		return hostCandidate.ReplaceAllString(sdp, "${1}"+at+"${3}")
	}
}

// isAudio is an RTP packet of the call's Opus payload type, whose header SRTP leaves in the clear.
func isAudio(b []byte) bool { return len(b) > 12 && b[0]>>6 == 2 && b[1]&0x7f == 111 }

// uplink reads what the caller sends, and opens the socket towards the SFU at its first packet. It is the
// only sender on the up lane, and closes it when the listener closes, so the lane's deliver returns.
func (s *shaper) uplink() {
	defer close(s.up.out)
	buf := make([]byte, 2048)
	for {
		n, from, err := s.ln.ReadFromUDP(buf)
		if err != nil {
			return
		}
		s.mu.Lock()
		if s.upConn == nil {
			up, err := net.DialUDP("udp", nil, s.sfu)
			if err != nil {
				s.mu.Unlock()
				return
			}
			s.client, s.upConn = from, up
			go s.downlink(up)
		}
		s.mu.Unlock()
		s.up.offer(buf[:n])
	}
}

// downlink reads what the SFU sends back, feedback and the slots, and is the only sender on the down lane.
func (s *shaper) downlink(up *net.UDPConn) {
	defer close(s.down.out)
	buf := make([]byte, 2048)
	for {
		n, err := up.Read(buf)
		if err != nil {
			return
		}
		s.down.offer(buf[:n])
	}
}

// offer takes one packet into the lane: queued behind the bucket, or dropped when the queue is past its
// depth, or at random after it.
func (l *lane) offer(b []byte) {
	p := shaped{b: append([]byte(nil), b...), audio: isAudio(b)}
	now := time.Now()
	l.mu.Lock()
	p.at = now
	if l.rate > 0 {
		start := l.free
		if start.Before(now) {
			start = now
		}
		p.at = start.Add(time.Duration(float64((len(b)+28)*8) / l.rate * float64(time.Second)))
		if p.at.Sub(now) > l.maxQueue {
			if p.audio {
				l.dropped++
			}
			l.mu.Unlock()
			return
		}
		l.free = p.at
	}
	if l.random > 0 && p.audio && l.rng.Float64() < l.random {
		l.dropped++
		l.mu.Unlock()
		return
	}
	p.queue = p.at.Sub(now)
	l.mu.Unlock()
	l.out <- p
}

func (l *lane) deliver(write func([]byte) error) {
	for p := range l.out {
		time.Sleep(time.Until(p.at))
		l.mu.Lock()
		if p.audio {
			l.bytes += len(p.b)
			l.wire += len(p.b) + 28
			l.packets++
			l.queued += p.queue
		}
		l.mu.Unlock()
		if err := write(p.b); errors.Is(err, net.ErrClosed) {
			return
		}
	}
}

func (l *lane) limit(rate float64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.rate = rate
}

// deep sets how long a packet may wait before the lane drops it.
func (l *lane) deep(d time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.maxQueue = d
}

// lossy sets the share of the audio the lane drops at random.
func (l *lane) lossy(share float64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.random = share
}

// delivered is what a lane delivered of the audio since the last take: kbps of RTP, and wireKbps as the
// bucket counts it, with IPv4's and UDP's 28 bytes.
type delivered struct {
	kbps, wireKbps   float64
	packets, dropped int
	queue            time.Duration // the average a delivered packet waited
}

func (l *lane) take(over time.Duration) delivered {
	l.mu.Lock()
	defer l.mu.Unlock()
	d := delivered{kbps: float64(l.bytes*8) / over.Seconds() / 1000, wireKbps: float64(l.wire*8) / over.Seconds() / 1000,
		packets: l.packets, dropped: l.dropped}
	if l.packets > 0 {
		d.queue = l.queued / time.Duration(l.packets)
	}
	l.bytes, l.wire, l.packets, l.dropped, l.queued = 0, 0, 0, 0, 0
	return d
}

// The uplink's, which M31's test drives.
func (s *shaper) limit(rate float64)                { s.up.limit(rate) }
func (s *shaper) deep(d time.Duration)              { s.up.deep(d) }
func (s *shaper) take(over time.Duration) delivered { return s.up.take(over) }
