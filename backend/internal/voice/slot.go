// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/sdp/v3"
	"github.com/pion/webrtc/v4"

	"github.com/Alexnex31/Norite/backend/voiceproto"
)

// slot is one of a receiver's pre-allocated receiving sections. It keeps one SSRC towards its receiver
// whoever fills it, so a join, a leave or a speaker change is a slot-map message and never a renegotiation
// (ADR 0023).
//
// When the sender in a slot changes, sequence numbers and timestamps are rewritten so the stream stays
// continuous, and every packet carries its sender's source id as its CSRC. The data channel and the media
// are separate transports with no order between them, so the slot map says who a source id is and the CSRC
// says which packets are theirs, exact to the packet.
type slot struct {
	conn  *conn
	index int
	kind  string
	codec string
	mid   string
	track *slotTrack

	// mu serializes everything a packet does to the slot: the sender check, the rewrite and the write.
	mu  sync.Mutex
	src *source

	// fresh is true until the current sender's first packet has gone out.
	fresh bool
	// first is the current sender's first sequence number; anything older predates the switch. It is
	// only a guard while guarding: sequence numbers wrap, and once the sender is past half the space
	// from first, every packet would look older than it.
	first    uint16
	guarding bool
	seqOff   uint16
	tsOff    uint32

	// sent is whether anything has gone out, and last* describe the newest packet that has. lastStep is
	// the timestamp advance from the packet before it, within one sender's run: how long its frames are.
	sent     bool
	lastSeq  uint16
	lastTS   uint32
	lastAt   time.Time
	lastStep uint32

	hdr  rtp.Header
	csrc [1]uint32
	// The downlink's two extensions as this packet carries them (M36a), in buffers of the slot's own so a
	// packet allocates nothing: the header holds them until WriteRTP returns, under mu.
	wide     [2]byte
	sendTime [3]byte
}

// assign puts src in the slot, or empties it for nil. A packet already past the sender check finishes
// first, since it holds mu.
func (s *slot) assign(src *source) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.src == src {
		return
	}
	s.src = src
	s.fresh = true
}

// current is the slot's sender.
func (s *slot) current() *source {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.src
}

// write forwards one packet from src, if src is the slot's sender. It never reads the payload.
func (s *slot) write(src *source, p *rtp.Packet, level []byte, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.src != src {
		return
	}
	b := s.track.binding()
	if b.ws == nil || b.codec != src.codec {
		return
	}

	marker := p.Marker
	switched := s.fresh
	if s.fresh {
		s.fresh = false
		s.first = p.SequenceNumber
		s.guarding = true
		if s.sent {
			// Continue from the last packet out: the next sequence number, and the timestamp advanced by
			// the time that has passed, so the receiver's jitter buffer sees one stream with a gap in it
			// rather than a jump back.
			s.seqOff = s.lastSeq + 1 - p.SequenceNumber
			// Capped, since a float past uint32's range converts to whatever the platform makes of it, and
			// a gap of minutes needs no more precision than a gap of seconds.
			// And floored: the new sender's goroutine can read its clock before the old sender's last write
			// does, which makes the gap negative, and a negative float converted to uint32 is the
			// platform's to decide.
			gap := max(min(now.Sub(s.lastAt), maxGap), 0)
			adv := uint32(gap.Seconds() * float64(b.clockRate))
			// At least the last packet's own length, so the new sender's first frame starts where the old
			// sender's last one ends. Floored at one tick, a switch a few milliseconds after the last
			// packet put the new frame inside the old one, and a jitter buffer drops or overlaps it: that
			// is most switches, since two people are talking when one takes the slot from the other.
			frame := s.lastStep
			if frame == 0 {
				frame = b.clockRate / 50
			}
			s.tsOff = s.lastTS + max(adv, frame, 1) - p.Timestamp
		} else {
			s.seqOff, s.tsOff = 0, 0
		}
		// The start of a talkspurt (RFC 3551 §4.1), which is what a receiver resets its playout on.
		marker = true
	} else if s.guarding {
		since := int16(p.SequenceNumber - s.first)
		if since < 0 {
			// Reordered from before the switch; its rewritten number would collide with one already sent.
			return
		}
		// A thousand packets on, twenty seconds of audio, nothing from before the switch is still in
		// flight, and the guard stops before the wrap could make it drop everything.
		if since > switchGuard {
			s.guarding = false
		}
	}

	seq := p.SequenceNumber + s.seqOff
	ts := p.Timestamp + s.tsOff
	if !s.sent || int16(seq-s.lastSeq) > 0 {
		// A step is measured between two packets of one sender in a row, at most 120 ms, Opus's longest
		// packet: not across a switch, which is the gap, nor across a loss.
		if step := ts - s.lastTS; s.sent && !switched && seq == s.lastSeq+1 && step <= b.clockRate*120/1000 {
			s.lastStep = step
		}
		s.sent, s.lastSeq, s.lastTS, s.lastAt = true, seq, ts, now
	}

	// A header of the slot's own: its SSRC and payload type, the sender's source id as the CSRC, and no
	// extension of the sender's but the audio level, under this hop's id. Nothing else the sender put in
	// its header reaches the receiver.
	s.csrc[0] = src.id
	s.hdr = rtp.Header{
		Version:          2,
		Marker:           marker,
		PayloadType:      b.payloadType,
		SequenceNumber:   seq,
		Timestamp:        ts,
		SSRC:             b.ssrc,
		CSRC:             s.csrc[:],
		Extensions:       s.hdr.Extensions[:0],
		ExtensionProfile: 0,
	}
	if level != nil && b.levelID != 0 {
		_ = s.hdr.SetExtension(b.levelID, level)
	}
	// What the listener measures its downlink by (M36a): a transport-wide number counted over every packet
	// the SFU sends this connection, whichever slot, and when it was sent. A packet a speaker's uplink lost
	// never reaches here, so it takes no number, and a gap in them is this hop's alone, where the sequence
	// numbers rewritten above add both hops' losses together. Taken last, past every check that drops a
	// packet, so that a packet dropped here takes none. A write that then fails has spent its number, which
	// the listener reads as its downlink's loss: it cannot be taken after, since it is in the header written.
	// Slots are written from their senders' goroutines, so two numbers can reach the listener swapped, which
	// it allows for.
	if b.wideID != 0 {
		n := uint16(s.conn.downlink.Add(1) - 1) //nolint:gosec // the extension's 16 bits wrap, as they are meant to
		s.wide = [2]byte{byte(n >> 8), byte(n)}
		_ = s.hdr.SetExtension(b.wideID, s.wide[:])
	}
	if b.sendTimeID != 0 {
		t := sendTime(now)
		s.sendTime = [3]byte{byte(t >> 16), byte(t >> 8), byte(t)}
		_ = s.hdr.SetExtension(b.sendTimeID, s.sendTime[:])
	}
	if _, err := b.ws.WriteRTP(&s.hdr, p.Payload); err != nil {
		s.conn.log.Debug().Err(err).Msg("writing to a slot")
	}
}

// sendTime is abs-send-time's 24 bits for t: seconds in 6.18 fixed point, wrapping every 64 s. A listener
// reads only the difference between two, so the clocks at either end need not agree.
func sendTime(t time.Time) uint32 {
	ns := uint64(t.UnixNano()) //nolint:gosec // after 1970; the format wraps, and the mask keeps 24 bits
	return uint32((ns/1e9)<<18|(ns%1e9)<<18/1e9) & 0xffffff
}

// maxGap is the most time a switch's timestamp advance stands for.
const maxGap = 10 * time.Second

// switchGuard is how many packets after a switch the slot still drops one from before it.
const switchGuard = 1000

// slotTrack is the TrackLocal behind a slot: Pion binds it once the connection is negotiated, and the
// slot writes through the binding.
type slotTrack struct {
	id       string
	kind     webrtc.RTPCodecType
	codecCap webrtc.RTPCodecCapability

	mu sync.Mutex
	b  binding
}

// binding is what negotiation settled for one slot.
type binding struct {
	ws          webrtc.TrackLocalWriter
	ssrc        uint32
	payloadType uint8
	clockRate   uint32
	codec       string
	levelID     uint8
	// wideID and sendTimeID are the downlink's extensions (M36a), zero when the peer did not negotiate them.
	wideID, sendTimeID uint8
}

func newSlotTrack(kind string, index int, codecCap webrtc.RTPCodecCapability) *slotTrack {
	return &slotTrack{
		id:       kind + "-" + strconv.Itoa(index),
		kind:     mediaKind(kind),
		codecCap: codecCap,
	}
}

func (t *slotTrack) binding() binding {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.b
}

// Bind implements webrtc.TrackLocal.
func (t *slotTrack) Bind(ctx webrtc.TrackLocalContext) (webrtc.RTPCodecParameters, error) {
	for _, codec := range ctx.CodecParameters() {
		if !strings.EqualFold(codec.MimeType, t.codecCap.MimeType) {
			continue
		}
		var levelID, wideID, sendTimeID uint8
		for _, e := range ctx.HeaderExtensions() {
			switch e.URI {
			case voiceproto.AudioLevelURI:
				levelID = uint8(e.ID)
			case sdp.TransportCCURI:
				wideID = uint8(e.ID)
			case sdp.ABSSendTimeURI:
				sendTimeID = uint8(e.ID)
			}
		}
		t.mu.Lock()
		t.b = binding{
			ws:          ctx.WriteStream(),
			ssrc:        uint32(ctx.SSRC()),
			payloadType: uint8(codec.PayloadType),
			clockRate:   codec.ClockRate,
			codec:       strings.ToLower(codec.MimeType),
			levelID:     levelID,
			wideID:      wideID,
			sendTimeID:  sendTimeID,
		}
		t.mu.Unlock()
		return codec, nil
	}
	return webrtc.RTPCodecParameters{}, webrtc.ErrUnsupportedCodec
}

// Unbind implements webrtc.TrackLocal.
func (t *slotTrack) Unbind(webrtc.TrackLocalContext) error {
	t.mu.Lock()
	t.b = binding{}
	t.mu.Unlock()
	return nil
}

func (t *slotTrack) ID() string                { return t.id }
func (t *slotTrack) RID() string               { return "" }
func (t *slotTrack) StreamID() string          { return "norite" }
func (t *slotTrack) Kind() webrtc.RTPCodecType { return t.kind }
