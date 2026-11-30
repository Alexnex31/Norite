// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package voiceproto is the protocol a voice connection speaks on its data channel (M26): the slot map,
// subscription and the active speaker, plus what the offer must look like for the SFU to admit it.
//
// It lives outside backend/internal for gatewayproto's reason: the voice-worker (M28–M29) speaks exactly
// this protocol, from another module, and two copies of a wire format drift. Everything that decides
// anything (who is admitted, who fills a slot) stays in backend/internal/voice.
//
// contracts/voice-datachannel.schema.json is the source of truth for every message. This package is its Go
// form, and the SFU's tests validate every message both ends send against that document.
//
// Decoding is strict: an unknown field is refused, so a field added to a message is a MINOR change and
// never a PATCH one, the attach socket's rule (M20). The hello's version check is what turns a mismatch
// into a reason a person can act on rather than a refusal for malformed input.
package voiceproto

import "time"

// MaxOffer is the largest SDP offer the SFU accepts, in bytes. The worker's offer grows by about 500 bytes
// a slot: with ListenerSlots it measured 10,087 bytes on Pion v4.2.26 (M36a), and this is that and a third.
// Op 4 carries it over the gateway from M33, whose inbound frame is 24 KiB: JSON escapes each line's CRLF
// as four bytes, about a twentieth more on an SDP's short lines, which leaves the frame's other fields room.
const MaxOffer = 16 << 10

// MaxRoom is the most connections one room holds, and ListenerSlots the audio slots a listener receives
// on: everybody else in a full room, so that everyone who speaks is heard (M36a). A slot costs about 500
// bytes of offer and a decoder while its sender speaks, and 20 is the author's bound for now, raised when
// a room needs more. The SFU's limits, the worker's offer and the coordinator's count all read these.
const (
	MaxRoom       = 20
	ListenerSlots = MaxRoom - 1
)

// SendFloor is the least bitrate the SFU asks a sender for when a listener's downlink is slow (M36a), in
// bits a second: speech stays good at it, and it bounds what one listener can do to a room. Nothing a
// listener reports drops a voice; at the floor, the slow listener's own link is what loses.
const SendFloor = 32_000

// VoicesHold is how long after a voice last spoke it still counts among the voices a listener's budget is
// shared over (M36a). The SFU divides a budget by those voices, and the listener's controller counts them
// the same way to say what each voice reaches it at and to judge when its budget is lifted: counted over the
// last second, the voices of the moment, a conversation's pauses left each voice at the channel's bitrate
// in most seconds, and the listener's status silent while the room was lowered for it.
const VoicesHold = 5 * time.Second

// MaxRoomLoss is the most loss the SFU passes a sender to size its FEC for, from the listeners' own links
// (M36a): M31's bound on what a caller's own uplink may ask.
const MaxRoomLoss = 0.25

// MaxCandidates is the most ICE candidate lines an offer may carry, counted across every media section (M26).
// The SFU refuses an offer past it, and the voice-worker trims what it gathered to it (M28): a machine with
// a few interfaces in both families, docker's bridges or a VPN among them, gathers more.
const MaxCandidates = 16

// Kinds of track. A connection's offer has its sending sections and its receiving slots counted per kind.
const (
	KindAudio = "audio"
	KindVideo = "video"
)

// Label is the data channel's label. A connection has exactly one data channel and it carries this label;
// the SFU closes any other the peer opens.
const Label = "norite-voice"

// AudioLevelURI is RFC 6464's header extension, the one extension the SFU reads and the one it forwards.
const AudioLevelURI = "urn:ietf:params:rtp-hdrext:ssrc-audio-level"

// ClockRateAudio is Opus's RTP clock, the only audio codec at M26.
const ClockRateAudio = 48000

// MaxMessage is the largest data-channel message either end sends or accepts, in bytes. The largest is a
// subscribe naming every participant of a full room, a few kilobytes.
const MaxMessage = 8 << 10

// MaxSubscribeList is the most users a subscribe's pin or drop names: a full room's.
const MaxSubscribeList = 64
