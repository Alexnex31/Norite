// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package session is the voice-worker's connection to the SFU: one Pion peer connection, shaped as M26's
// SFU admits (one audio track sent, N slots received, one data channel with the label voiceproto.Label).
//
// It is backend/internal/voice/voicetest's client made the worker's, and the two are held to one protocol by
// contracts/voice-datachannel.schema.json rather than shared: the SFU's tests run that client in process,
// and the backend cannot import a client module, which may take copyleft (rule 22).
//
// From M29 it carries the call's audio (media.go), once the SFU says ready, and from M30 processes what
// the microphone records before it is sent: echo canceled, noise suppressed, gain set (internal/dsp).
//
// Its DTLS certificate is Pion's, made for each peer connection and never kept, so every call has its own
// keypair (ADR 0023): nothing a worker held outlives its call.
package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/ice/v4"
	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/report"
	"github.com/pion/logging"
	"github.com/pion/rtcp"
	"github.com/pion/sdp/v3"
	"github.com/pion/transport/v5/stdnet"
	"github.com/pion/webrtc/v4"

	"github.com/Alexnex31/Norite/backend/voiceproto"
	"github.com/Alexnex31/Norite/daemon/voiceipc"
	"github.com/Alexnex31/Norite/voiceworker/internal/audio"
	"github.com/Alexnex31/Norite/voiceworker/internal/congestion"
	"github.com/Alexnex31/Norite/voiceworker/internal/dsp"
	"github.com/Alexnex31/Norite/voiceworker/internal/opus"
)

// Slots is how many audio slots the worker receives on: everybody else in a full room, so that everyone
// who speaks is heard (M36a). M34's subscription is where the person asks for fewer.
const Slots = voiceproto.ListenerSlots

// Options configures a session.
type Options struct {
	// Version is what the data channel's hello names.
	Version string
	// Log receives Pion's own lines at warning and above, and the session's. Pion's default writes to
	// stdout.
	Log io.Writer
	// Device is the microphone and speakers. Nil carries no audio, and drops what the slots receive.
	Device audio.Device
	// Codec makes the call's codec, opus.New unless set. It starts compiling as the session is made, so
	// that its ~100 ms run while ICE connects.
	Codec func(context.Context) (opus.Codec, error)
	// DSP makes the call's audio processing, dsp.New unless set. It compiles beside the codec, in about
	// 180 ms, while ICE connects.
	DSP func(context.Context) (dsp.Module, error)
	// Lossy, when set, is asked before each packet is sent and drops it on true: a test's loss.
	Lossy func() bool
	// RelayOnly gathers relayed candidates alone, so the call crosses TURN: a test's network that refuses
	// UDP to the SFU.
	RelayOnly bool

	// stall, when set, is called by the sender before each captured frame: a test's busy machine, which
	// leaves the encoder behind the microphone.
	stall func()
	// fixedBitrate leaves the encoder at its starting bitrate and loss whatever the feedback says: a test's
	// call without M31's controller, to measure what the controller buys.
	fixedBitrate bool
	// bitrate is what a test's harness names in the answer, as an instance names its channel's; zero is the
	// worker's default, as the harness's answer is. muted answers without the right to send.
	bitrate int
	muted   bool
	// subscribe is what a test's harness subscribes to as soon as the answer is applied, before the SFU says
	// ready, as the daemon does with the local mutes it keeps from call to call.
	subscribe *voiceipc.Subscribe
	// fixedDownlink tells the SFU nothing of what the downlink carries: a test's call without M36a's
	// controller, as fixedBitrate is one without M31's.
	fixedDownlink bool
}

// Session is one call's connection.
type Session struct {
	opts Options
	pc   *webrtc.PeerConnection
	// processing is which of the DSP's three components process the microphone, as the join said. All off
	// still runs RNNoise, for the voice probability the audio level's V flag follows (M30). M34's
	// PROCESSING changes it during the call, through ctl.
	processing dsp.Settings
	// ctl is what the call says beside its media (M34, control.go).
	ctl *control

	ready   chan struct{}
	ended   chan string
	endOnce sync.Once
	// endedBy is the devices that ended the call, when the end Ended delivers was theirs, stored before it is
	// delivered.
	endedBy atomic.Pointer[voiceipc.Devices]
	// lost is whether that end was the connection lost, with nobody having chosen it (M36): ICE gave up, or
	// the voice server closed the connection saying nothing. Stored before the end is delivered.
	lost     atomic.Bool
	readyOne sync.Once

	track  *webrtc.TrackLocalStaticRTP
	sender *webrtc.RTPSender
	level  atomic.Uint32 // the audio level's extension id, once negotiated; zero before
	twcc   atomic.Uint32 // the transport-wide sequence number's, likewise
	// cc sets the encoder's bitrate and loss from the SFU's transport-wide feedback (M31), never above
	// bitrate, the channel's (M33), which the encoder starts at. Both are set by Accept, before the media
	// starts.
	cc      *congestion.Controller
	bitrate int
	// offer is the offer made and not yet set, which Accept sets once the answer names the servers.
	offer webrtc.SessionDescription
	// mayNotSend and mayNotHear are the account's rights in the call, negated so the zero value is a call
	// that sends and hears (Rights).
	mayNotSend, mayNotHear atomic.Bool
	// ptt is whether the input is push-to-talk, held whether its key is down, and presses how many times it
	// has gone down in the call (M35, Input): the sender's gate reads all three.
	ptt, held atomic.Bool
	presses   atomic.Uint64

	codecDone chan struct{}
	codec     opus.Codec
	codecErr  error
	dspDone   chan struct{}
	dsp       dsp.Module
	dspErr    error

	// devs is what the call's devices are doing (M32), nil with no device. authDone is closed once an
	// audio.Authorizer has answered, authErr; stopAuth gives up the question when the call closes.
	devs     *devices
	authDone chan struct{}
	authErr  error
	stopAuth context.CancelFunc
	// halted, a test's, runs in Close between stopping the media and giving the question up, where an
	// answer would race the two.
	halted func()

	mediaMu       sync.Mutex
	media         *media
	mediaStarting bool
	closing       bool
	pending       []remote
}

// remote is a slot's track and the receiver it arrived on, whose parameters say which id the audio level
// came under.
type remote struct {
	tr  *webrtc.TrackRemote
	rcv *webrtc.RTPReceiver
}

// opusCapability is the codec both ends register, the SFU's own.
var opusCapability = webrtc.RTPCodecCapability{
	MimeType:    webrtc.MimeTypeOpus,
	ClockRate:   voiceproto.ClockRateAudio,
	Channels:    2,
	SDPFmtpLine: "minptime=10;useinbandfec=1",
}

// New builds a session's peer connection from a JOIN. Nothing is sent until Offer.
func New(join voiceipc.Join, opts Options) (*Session, error) {
	if opts.Log == nil {
		opts.Log = os.Stderr
	}
	engine := &webrtc.MediaEngine{}
	if err := engine.RegisterCodec(webrtc.RTPCodecParameters{RTPCodecCapability: opusCapability, PayloadType: 111},
		webrtc.RTPCodecTypeAudio); err != nil {
		return nil, err
	}
	// The transport-wide sequence number, which the SFU's feedback reports each packet's arrival by (M31).
	// The sender writes it itself, as it writes the audio level, and notes when each packet left: there is
	// one stream, so the number is the stream's own count. The SFU writes its own, and abs-send-time, on what
	// it sends the slots, which the downlink is measured by (M36a): the same id in both directions, each
	// hop's own count.
	for _, uri := range []string{voiceproto.AudioLevelURI, sdp.TransportCCURI, sdp.ABSSendTimeURI} {
		if err := engine.RegisterHeaderExtension(
			webrtc.RTPHeaderExtensionCapability{URI: uri}, webrtc.RTPCodecTypeAudio,
		); err != nil {
			return nil, err
		}
	}
	reg, err := interceptors()
	if err != nil {
		return nil, err
	}

	logs := logging.NewDefaultLoggerFactory()
	logs.Writer = opts.Log
	logs.DefaultLogLevel = logging.LogLevelWarn

	se := webrtc.SettingEngine{LoggerFactory: logs}
	se.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4, webrtc.NetworkTypeUDP6})
	se.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
	se.SetIncludeLoopbackCandidate(join.Loopback)
	se.SetRemoteIPFilter((&remotes{loopback: join.Loopback}).admit)
	// What the agent dials, the instance's TURN servers among it, is judged where it is dialed (dialnet.go).
	host, err := stdnet.NewNet()
	if err != nil {
		return nil, err
	}
	se.SetNet(guardedNet{Net: host, loopback: join.Loopback})
	// Every SRTP stream's buffer is counted against what the call accounts for (streams.go).
	st := &streams{}
	se.BufferFactory = st.buffer

	api := webrtc.NewAPI(webrtc.WithMediaEngine(engine), webrtc.WithInterceptorRegistry(reg),
		webrtc.WithSettingEngine(se))
	// No ICE server yet: the answer names them, and Accept sets them before anything gathers.
	cfg := webrtc.Configuration{}
	if opts.RelayOnly {
		cfg.ICETransportPolicy = webrtc.ICETransportPolicyRelay
	}
	pc, err := api.NewPeerConnection(cfg)
	if err != nil {
		return nil, err
	}
	s := &Session{opts: opts, pc: pc, processing: dsp.Settings(join.Processing),
		ctl:   newControl(dsp.Settings(join.Processing)),
		ready: make(chan struct{}), ended: make(chan string, 1),
		codecDone: make(chan struct{}), dspDone: make(chan struct{}),
		bitrate: opus.DefaultEncoderOptions().Bitrate,
		cc:      newController(time.Now(), opus.DefaultEncoderOptions().Bitrate)}
	s.ctl.fixed = opts.fixedDownlink
	s.Input(join.Input)
	if opts.Device != nil {
		s.devs = newDevices(func(why string, by voiceipc.Devices) { s.endFor(why, &by) })
		if a, ok := opts.Device.(audio.Authorizer); ok {
			var ctx context.Context
			ctx, s.stopAuth = context.WithCancel(context.Background())
			s.authDone = make(chan struct{})
			go s.authorize(ctx, a)
		}
		mk := opts.Codec
		if mk == nil {
			mk = opus.New
		}
		mkDSP := opts.DSP
		if mkDSP == nil {
			mkDSP = dsp.New
		}
		go func() {
			defer close(s.codecDone)
			s.codec, s.codecErr = mk(context.Background())
		}()
		go func() {
			defer close(s.dspDone)
			s.dsp, s.dspErr = mkDSP(context.Background())
		}()
	} else {
		close(s.codecDone)
		close(s.dspDone)
	}
	st.over = func() { s.end("the voice server sent on more streams than the call has slots") }
	pc.OnTrack(func(tr *webrtc.TrackRemote, rcv *webrtc.RTPReceiver) { s.trackArrived(remote{tr, rcv}) })
	pc.OnConnectionStateChange(func(st webrtc.PeerConnectionState) {
		switch st {
		case webrtc.PeerConnectionStateFailed:
			s.endLost("the connection to the voice server failed")
		case webrtc.PeerConnectionStateClosed:
			s.endLost("the connection to the voice server closed")
		}
	})
	return s, nil
}

// interceptors is the call's interceptor chain: rtcpGuard, then Pion's sender reports. The guard is first,
// so the innermost reader, and reads what the SFU sends before anything above it parses it.
//
// No receiver reports (M36a): the SFU terminates RTCP per hop and reads none (M26), and Pion sends one a
// second for every slot the answer names, packets or not. Nineteen slots made them a sixth of a 64 kbit/s
// uplink, and M31's shaped-link test held its caller at 17 kbps where three slots left it 31.
func interceptors() (*interceptor.Registry, error) {
	reg := &interceptor.Registry{}
	reg.Add(rtcpGuard{})
	sender, err := report.NewSenderInterceptor()
	if err != nil {
		return nil, err
	}
	reg.Add(sender)
	return reg, nil
}

// trackArrived is a slot's first packet. Before the audio has started it waits, a slot's worth at most.
func (s *Session) trackArrived(tr remote) {
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	switch {
	case s.media != nil:
		go s.media.attach(tr)
	case s.opts.Device == nil || s.closing || len(s.pending) >= Slots:
		go drain(tr.tr)
	default:
		s.pending = append(s.pending, tr)
	}
}

// adopt makes m the call's audio, unless the call closed while it started, and gives it the slots that
// arrived first.
func (s *Session) adopt(m *media) bool {
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	if s.closing {
		return false
	}
	s.media = m
	for _, tr := range s.pending {
		go m.attach(tr)
	}
	s.pending = nil
	return true
}

func (s *Session) slotCount() int { return Slots }

// runMedia starts the audio once the SFU has said ready.
func (s *Session) runMedia() {
	s.mediaMu.Lock()
	if s.closing {
		s.mediaMu.Unlock()
		return
	}
	s.mediaStarting = true
	s.mediaMu.Unlock()
	if err := s.startMedia(context.Background()); err != nil {
		s.end(voiceipc.CutReason("the call's audio could not start: " + err.Error()))
	}
}

// awaitDSP returns the compiled DSP. Its failure is not the call's: the caller goes on without it.
func (s *Session) awaitDSP(ctx context.Context) (dsp.Module, error) {
	select {
	case <-s.dspDone:
		return s.dsp, s.dspErr
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Session) awaitCodec(ctx context.Context) (opus.Codec, error) {
	select {
	case <-s.codecDone:
		if s.codecErr != nil {
			return nil, s.codecErr
		}
		return s.codec, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// resolveLevel reads the audio level's extension id from the sender once the answer is in, so a frame
// never asks Pion for it: GetParameters builds the sender's parameters afresh under a lock, and an answer
// that left the extension out would otherwise have had every frame ask again.
func (s *Session) resolveLevel() {
	if s.sender == nil {
		return
	}
	exts := s.sender.GetParameters().HeaderExtensions
	s.level.Store(uint32(audioLevelID(exts)))
	s.twcc.Store(uint32(extensionID(exts, sdp.TransportCCURI)))
}

// audioLevelID is the id RFC 6464's audio level was negotiated under, zero if it was not.
func audioLevelID(exts []webrtc.RTPHeaderExtensionParameter) uint8 {
	return extensionID(exts, voiceproto.AudioLevelURI)
}

// extensionID is the id the extension named uri was negotiated under, zero if it was not.
func extensionID(exts []webrtc.RTPHeaderExtensionParameter, uri string) uint8 {
	for _, e := range exts {
		if e.URI == uri && e.ID > 0 && e.ID < 256 {
			return uint8(e.ID) //nolint:gosec // checked above
		}
	}
	return 0
}

// levelID is the audio level's extension id as negotiated, zero if the answer left it out.
func (s *Session) levelID() uint8 {
	return uint8(s.level.Load()) //nolint:gosec // an extension id, at most 255
}

// twccID is the transport-wide sequence number's extension id as negotiated, zero if the answer left it
// out, which leaves the controller with no feedback and the bitrate where it started.
func (s *Session) twccID() uint8 {
	return uint8(s.twcc.Load()) //nolint:gosec // an extension id, at most 255
}

func (s *Session) logf(format string, args ...any) {
	_, _ = fmt.Fprintf(s.opts.Log, "norite-voice: "+format+"\n", args...)
}

// drain reads a slot's packets and drops them, so they do not pile up in Pion's buffers: a session with
// no audio, or a slot past the mix's.
func drain(tr *webrtc.TrackRemote) {
	buf := make([]byte, 1500)
	for {
		if _, _, err := tr.Read(buf); err != nil {
			return
		}
	}
}

// end reports the call over, once, with why.
func (s *Session) end(reason string) { s.endFor(reason, nil) }

// endFor reports the call over, once, with why, and the devices that are why, or nil: an end that comes
// second is no end, so endedBy is kept by the one that delivers.
func (s *Session) endFor(reason string, by *voiceipc.Devices) {
	s.endOnce.Do(func() {
		s.endedBy.Store(by)
		s.ended <- reason
	})
}

// endLost reports the call over because its connection was lost, which nobody chose (M36).
func (s *Session) endLost(reason string) {
	s.endOnce.Do(func() {
		s.lost.Store(true)
		s.ended <- reason
	})
}

// EndedLost is whether the end Ended delivered was the connection lost, asked once Ended has delivered.
func (s *Session) EndedLost() bool { return s.lost.Load() }

// Offer adds the call's sections and returns the offer, which carries no candidate.
func (s *Session) Offer(ctx context.Context) (string, error) {
	track, err := webrtc.NewTrackLocalStaticRTP(opusCapability, "audio", "norite-voice")
	if err != nil {
		return "", err
	}
	tr, err := s.pc.AddTransceiverFromTrack(track, webrtc.RTPTransceiverInit{
		Direction: webrtc.RTPTransceiverDirectionSendonly,
	})
	if err != nil {
		return "", err
	}
	s.track, s.sender = track, tr.Sender()
	go s.readRTCP(tr.Sender())
	for range Slots {
		if _, err := s.pc.AddTransceiverFromKind(webrtc.RTPCodecTypeAudio, webrtc.RTPTransceiverInit{
			Direction: webrtc.RTPTransceiverDirectionRecvonly,
		}); err != nil {
			return "", err
		}
	}
	dc, err := s.pc.CreateDataChannel(voiceproto.Label, nil)
	if err != nil {
		return "", err
	}
	s.ctl.mu.Lock()
	s.ctl.dc = dc
	s.ctl.mu.Unlock()
	dc.OnOpen(func() {
		b, err := voiceproto.Encode(voiceproto.Hello{Op: voiceproto.OpHello, Version: s.opts.Version})
		if err == nil {
			err = dc.SendText(string(b))
		}
		if err != nil {
			s.end("the voice server's channel could not be greeted")
		}
	})
	dc.OnMessage(func(m webrtc.DataChannelMessage) { s.message(m.Data) })
	// Closed with no word first: the SFU says why whenever the instance chose the end (OpRefused), so this
	// is the connection lost, a session's end or the instance stopping (M36).
	dc.OnClose(func() { s.endLost("the voice server closed the call") })

	// Created and not yet set: setting it starts gathering, which waits for the answer's servers (M33). The
	// offer carries no candidate, since the SFU is ICE-lite and learns the client's addresses from its
	// checks; S1 measured a join with TURN over UDP blackholed at 10 ms this way against 8 s gathering
	// first.
	offer, err := s.pc.CreateOffer(nil)
	if err != nil {
		return "", err
	}
	if len(offer.SDP) > voiceproto.MaxOffer {
		return "", fmt.Errorf("the offer is %d bytes, past the SFU's %d", len(offer.SDP), voiceproto.MaxOffer)
	}
	s.offer = offer
	return offer.SDP, ctx.Err()
}

// newController is the call's: its ceiling is the encoder's starting bitrate, the channel's since M33, so the
// first frame's adapt moves nothing until the feedback says to.
func newController(now time.Time, bitrate int) *congestion.Controller {
	return congestion.New(bitrate, now)
}

// rtcpReader is what readRTCP reads, a sender's RTCP: an RTPSender, or a test's.
type rtcpReader interface {
	Read(b []byte) (int, interceptor.Attributes, error)
}

// readRTCP reads what the SFU sends about the call's track, and hands its transport-wide feedback to the
// controller. It must keep reading whatever arrives, or the packets pile up in Pion's buffers. rtcpGuard,
// at the bottom of the interceptor chain, has already bounded what reaches this far, and dropped what does
// not parse.
//
// So a read that fails is the stream's, not a packet's, and reading stops. M28's drain stopped on any
// error too, and one malformed packet then ended the feedback for the call (M31's /code-review), which
// the guard now drops. Reading on past every error instead woke a thousand times a second on a stream
// that could never be read, such as one whose transport closed before it opened (the third).
func (s *Session) readRTCP(r rtcpReader) {
	buf := make([]byte, 1500)
	for {
		n, attr, err := r.Read(buf)
		if err != nil {
			// A stream closed, or one the call's close ended before it opened, which srtp reports as a
			// failed type assertion, ends quietly. Any other end is the controller's last feedback, which
			// the log says, or the close's line reads as a controller that ran throughout.
			s.mediaMu.Lock()
			closing := s.closing
			s.mediaMu.Unlock()
			if !closing && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrClosedPipe) && !errors.Is(err, net.ErrClosed) {
				s.logf("the voice server's RTCP could not be read (%v); the bitrate stays where it is", err)
			}
			return
		}
		// What the guard parsed, kept in the attributes, is not parsed again.
		pkts, err := attr.GetRTCPPackets(buf[:n])
		if err != nil {
			continue
		}
		now := time.Now()
		for _, p := range pkts {
			if fb, ok := p.(*rtcp.TransportLayerCC); ok {
				s.cc.Feedback(fb, now)
			}
		}
	}
}

// message reads one message from the SFU. Ready starts the media; a refusal ends the call with the SFU's
// reason, which is a stranger's text and is cut to what a STATE carries here and cleaned by the daemon
// where it is shown. The slot map and the speaking list are control's (M34).
func (s *Session) message(b []byte) {
	op, err := voiceproto.OpOf(b)
	if err != nil {
		return
	}
	switch op {
	case voiceproto.OpReady:
		s.readyOne.Do(func() {
			s.ctl.onReady()
			close(s.ready)
			if s.opts.Device != nil {
				go s.runMedia()
				// Without a device the slots are drained and nothing is measured (trackArrived).
				go s.ctl.watch()
			}
		})
	case voiceproto.OpSlots:
		s.ctl.onSlots(b)
	case voiceproto.OpSpeaking:
		s.ctl.onSpeaking(b)
	case voiceproto.OpSend:
		s.ctl.onSend(b)
	case voiceproto.OpRefused:
		// The SFU's last word. Once the call is up it is why the instance ended the call, a kick or a lost
		// right (M33), which is said as it is; before, it is why the call was refused.
		var m voiceproto.Refused
		if voiceproto.Decode(b, &m) != nil || m.Reason == "" {
			s.end("the voice server ended the call")
			return
		}
		select {
		case <-s.ready:
			s.end(voiceipc.CutReason(m.Reason))
		default:
			s.end(voiceipc.CutReason("the voice server refused the call: " + m.Reason))
		}
	}
}

// Accept gathers with the answer's servers and applies the answer, which starts ICE: each candidate is paired
// as it is gathered, and a TURN server that cannot be reached holds back nothing else. The bitrate and the
// rights are taken before the media starts, which is once the call is ready.
func (s *Session) Accept(a voiceipc.Answer) error {
	s.bitrate = voiceipc.ClampBitrate(a.Bitrate, opus.DefaultEncoderOptions().Bitrate)
	s.cc = newController(time.Now(), s.bitrate)
	s.ctl.setBitrate(s.bitrate)
	s.Rights(a.Rights)
	cfg := s.pc.GetConfiguration()
	cfg.ICEServers = make([]webrtc.ICEServer, 0, len(a.ICEServers))
	for _, srv := range a.ICEServers {
		cfg.ICEServers = append(cfg.ICEServers, webrtc.ICEServer{URLs: srv.URLs, Username: srv.Username,
			Credential: srv.Credential})
	}
	if err := s.pc.SetConfiguration(cfg); err != nil {
		return fmt.Errorf("the voice server's TURN servers: %w", err)
	}
	if err := s.pc.SetLocalDescription(s.offer); err != nil {
		return err
	}
	if err := s.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: a.SDP}); err != nil {
		return err
	}
	s.resolveLevel()
	return nil
}

// Rights is what the account may do in the call (M33). Not sending keeps the microphone's processing
// running, so the echo canceller is converged when sending resumes; not hearing plays silence, which is
// then the echo canceller's reference, so nothing stale is canceled (M34's entry). The SFU enforces
// neither, and a client that ignored them would be heard: the security ledger says so.
func (s *Session) Rights(r voiceipc.Rights) {
	s.mayNotSend.Store(!r.Send)
	s.mayNotHear.Store(!r.Hear)
}

// Speaking delivers who the SFU says is speaking, the newest list only and a few a second at most (M34).
func (s *Session) Speaking() <-chan voiceipc.Speaking { return s.ctl.speakingOut }

// DSP delivers what the audio processing is doing each time it changes, the newest only (M34). A session
// with no device processes nothing and says nothing.
func (s *Session) DSP() <-chan voiceipc.DSP {
	if s.opts.Device == nil {
		return nil
	}
	return s.ctl.dspOut
}

// Downlink delivers what the downlink carries each time that changes, the newest only (M36a). A session with
// no device measures nothing and says nothing.
func (s *Session) Downlink() <-chan voiceipc.Downlink {
	if s.opts.Device == nil {
		return nil
	}
	return s.ctl.downOut
}

// Sending delivers what the voice server asks this call to send at each time that changes, the newest only
// (M36a). A session with no device sends nothing and says nothing.
func (s *Session) Sending() <-chan voiceipc.Sending {
	if s.opts.Device == nil {
		return nil
	}
	return s.ctl.sendingOut
}

// Subscribe is whom the person does not want to hear, and how many people at once (M34).
func (s *Session) Subscribe(sub voiceipc.Subscribe) { s.ctl.subscribe(sub) }

// Processing is how the person wants the microphone processed now (M34). The sender applies it at its next
// frame, making the chain again with the new stages, so an echo canceller turned back on starts converging
// from nothing.
func (s *Session) Processing(p voiceipc.Processing) {
	settings := dsp.Settings(p.Processing)
	s.ctl.want.Store(&settings)
}

// Input is how the microphone is let through now (M35): by voice, the gate reading RNNoise, or by
// push-to-talk, the gate open while the key is down and for tailFrames after. A press is counted as it
// arrives, so one released before the sender's next frame still opens the gate for its tail: M25 saw the
// portal deliver a press and its release at the same instant.
func (s *Session) Input(in voiceipc.Input) {
	ptt := in.Mode == voiceipc.InputPushToTalk
	held := ptt && in.Held
	if held && !s.held.Load() {
		s.presses.Add(1)
	}
	s.held.Store(held)
	s.ptt.Store(ptt)
}

// Ready is closed once the SFU has said ready, which it does only once connected.
func (s *Session) Ready() <-chan struct{} { return s.ready }

// Ended delivers why the call ended by itself, once.
func (s *Session) Ended() <-chan string { return s.ended }

// Close closes the peer connection. The SFU sees the data channel and DTLS close at once rather than
// waiting out ICE's timeout.
func (s *Session) Close() {
	s.ctl.stop()
	s.mediaMu.Lock()
	s.closing = true
	m, starting := s.media, s.mediaStarting
	s.mediaMu.Unlock()
	// The question is given up once the media is told to stop, and before anything waits, so a microphone
	// waiting on it sees the stop and is never opened, whatever the answer: a yes given as the call is left
	// would otherwise open it for a moment. An answer that comes once it is given up is no refusal, whatever
	// it says (authorize). Giving it up stops the worker waiting and nothing else: AVFoundation's request
	// has no cancel, so macOS's prompt stays on the screen until the person answers it or the worker exits,
	// which nobody has watched on a Mac.
	if m != nil {
		m.halt()
	}
	if s.halted != nil {
		s.halted()
	}
	if s.stopAuth != nil {
		s.stopAuth()
	}
	if m != nil {
		m.close()
	} else if !starting {
		// The codec and the DSP compiled for a call that never got as far as its audio.
		go func() {
			<-s.codecDone
			if s.codec != nil {
				_ = s.codec.Close(context.Background())
			}
			<-s.dspDone
			if s.dsp != nil {
				_ = s.dsp.Close(context.Background())
			}
		}()
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = s.pc.GracefulClose()
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
	}
}

// The worker is a full ICE agent and the controlling one, so it sends connectivity checks to every
// candidate the answer names, and the answer is the voice server's: from M33 an instance's, a stranger's
// server (M19). Unfiltered, an answer naming this machine's loopback, its link or a cloud's metadata
// service turns every client in a call into a sender of checks to that address, on the instance's
// say-so; and with no count, an answer near its 64 KiB names hundreds, each checked up to seven times,
// with a peer-reflexive candidate added for every further address a check arrives from. M27 found the
// same in the SFU, from the other side (backend/internal/voice/streams.go). Found by /security-sweep.
//
// Private ranges stay: a self-hosted instance on a LAN is in one, which is what its clients reach.

// maxRemotes is how many times the filter says yes: Pion asks about each signaled candidate twice, once as
// the answer is applied and once as ICE starts, and once about each peer-reflexive one. An SFU announces a
// candidate an address; voiceproto.MaxCandidates of them is more than any announces.
const maxRemotes = 3 * voiceproto.MaxCandidates

// metadata are cloud instance-metadata services: two sit in ranges the filter otherwise admits, AWS's
// IPv6 address in fc00::/7 and Alibaba's in 100.64/10. The SFU's list, which the backend's internal
// package keeps and this module cannot import.
var metadata = []netip.Addr{
	netip.MustParseAddr("169.254.169.254"),
	netip.MustParseAddr("fd00:ec2::254"),
	netip.MustParseAddr("100.100.100.200"),
}

// remotes is a call's remote IP filter. Pion calls it on ICE's own goroutines.
type remotes struct {
	loopback bool
	mu       sync.Mutex
	admitted int
}

// admit is whether a remote candidate's address is one a voice server can have, and the bound is not
// spent.
func (r *remotes) admit(ip net.IP) bool {
	if !reachable(ip, r.loopback) {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.admitted >= maxRemotes {
		return false
	}
	r.admitted++
	return true
}

// reachable refuses what is never a voice server: an unspecified, multicast or broadcast address, this
// host's link, a metadata service, and loopback unless the join admits it (M26's harness, and tests).
func reachable(ip net.IP, loopback bool) bool {
	a, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	a = a.Unmap()
	switch {
	case a.IsLoopback():
		return loopback
	case a.IsUnspecified(), a.IsMulticast(), a.IsLinkLocalUnicast(), a.IsLinkLocalMulticast(),
		a.IsInterfaceLocalMulticast():
		return false
	case a.Is4() && (a.As4()[0] == 0 || a == netip.AddrFrom4([4]byte{255, 255, 255, 255})):
		return false
	}
	return !slices.Contains(metadata, a)
}
