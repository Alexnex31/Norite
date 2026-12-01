# `voiceworker/` — conventions

Claude Code loads this file when a session works under `voiceworker/`, on top of the repository's `CLAUDE.md`,
whose rules, lessons and git workflow apply here as everywhere. Its blocks were moved verbatim from that file
on 2026-12-01, one per milestone that settled them; each names its milestone, whose roadmap entry and commits
hold the reasoning.

**Kept elsewhere, and also about code here:** the supervisor, the pipes, the worker's environment and its
protocol (M28), the person's switches and local mute (M34) and rejoining (M36) in
`daemon/internal/voiceworker/CLAUDE.md`; the gate's key and the input mode (M35) in `daemon/CLAUDE.md`; the
SFU and TURN the worker reaches (M26, M27, M33) in `backend/internal/voice/CLAUDE.md`.

And on the audio pipeline, from M29 (ADR 0036):

- **Opus is `voiceworker/internal/opus`'s `Codec`.**
  - Its default is libopus 1.6.1 in WebAssembly under wazero.
  - The native twin is cgo, from the same `shim.c`, behind `norite_opusnative`. No release passes that
    tag, and the tests run against both.
  - Switching the default is ADR 0036's measurement, `BenchmarkFrame` unpaced, and nothing else.
- **`opus.wasm` is a build of what it claims to be.**
  - `scripts/build-opus-wasm.sh` builds it from wasi-sdk 34 and the libopus tarball, both pinned by hash.
  - It is committed. CI rebuilds it and fails on a different byte; locally that is `just opus-wasm` and
    `just opus-wasm-check`.
  - It imports nothing and runs with no host module, capped at 64 pages. A test holds both.
  - A change to its flags is a change to what every caller runs.
- **One instance per encoder and per decoder.**
  - A trap discards that instance alone.
  - A slot's new sender gets a new instance, never a reset of the old one, which a sender that took the
    instance over could ignore.
  - The compiled module is never cached on disk, since a cache would be native code the account writes
    (ledger).
- **A call into an instance cannot be interrupted.**
  - `WithCloseOnContextDone` cost five times a frame.
  - What bounds a stuck decode or encode is the session's watchdog, on the monotonic clock: past
    `stuckDecode` it ends the call.
- **wazero's compiler is held to its interpreter, byte for byte**, by
  `TestTheCompilerAgreesWithTheInterpreter`, on amd64 and on `test-arm64`.
  - `silk/NSQ_del_dec.c` is built at `-Os` until a wazero release carries its #2508.
  - Anything else compiled to WASM gets the same test.
- **The frame is 20 ms of 48 kHz mono s16 everywhere.** `TestTheFrameIsOneSizeEverywhere` pins the
  constants the devices, the codec, the jitter buffer, the DSP and, since M31, the controller repeat.
- **The device clock drives both directions**: `Device.Capture(ctx, frame)` and `Device.Play(ctx, fill)`.
  - Each OS has a pure-Go backend: PulseAudio on Linux, WASAPI over COM through `syscall`, and
    AudioQueue through `purego`.
  - A backend nobody has run says so (M23).
  - A capture library's variable goes in the worker's environment allow-list by name, as `PULSE_COOKIE`
    did.
- **No test opens the developer's devices.**
  - The tests use `audiotest`'s device.
  - The daemon's end-to-end test points Linux at no PulseAudio server and uses `norite_noaudio`
    elsewhere.
  - `release_test.go` holds every release to passing neither tag.
- **A device is not the call; the codec is.**
  - A device that fails to open is logged, and the call goes on.
  - A codec failure ends the call.
  - Close is bounded at `closeWithin` as a whole.
  - Devices open outside `devMu`. One opened after close closes itself, outside the lock.
- **The jitter buffer is bounded and answers to the sender**, and `FuzzSlot` plays it.
  - It is a fixed ring of 64. Every sequence and timestamp comparison is a signed difference, so it holds
    across the wrap.
  - A payload is copied out under the lock.
  - It starts from packets that arrived, or are timestamped, within the target delay of the newest, which
    skips a stale DTX update. The timestamp is M31's, for a link slower than the sender.
  - A backlog drains in DTX gaps (M31).
  - Its delay:
    - it starts at `MinDelay`, one frame;
    - it deepens to `fecDelay` on its first concealed loss, which FEC needs;
    - it deepens at once on a late packet;
    - it shrinks after `shrinkAfter` without one;
    - it is capped at `MaxDelay`.
  - It resets only on a change of sender.
- **What is sent:**
  - every packet carries the RFC 6464 audio level, whose id is read once from the answer;
  - a DTX packet of two bytes or fewer is not sent.
- **The notices are each OS's.** `gen-third-party-notices.sh` reads the release targets from
  `.goreleaser.yaml`. It builds each with cgo off, takes the union, and adds the C components in
  `internal/notices/embedded/`. A C library compiled into a module goes there by hand (rule 22).
- **Latency has a budget**: 38–44 ms mouth to ear in process at M29, 69–73 ms with M30's DSP, whose 28.9 ms
  is `dsp.Delay`. `TestMouthToEarStaysWithinItsBudget` fails past 120 ms, and past 160 with loss and
  jitter: M30 raised it from 90 by the DSP's delay, and runs it without `-race`. A change on the path is
  read against it.
  - Its clicks are stamped at their own sample, inside their frame, never at the frame.
  - Its quiet is dithered.
- **Measuring**: `BenchmarkFrame`, `BenchmarkStart` and `BenchmarkReset` in `internal/opus`, and
  `NORITE_MEASURE=1` for what a whole call costs. Pin the run to one core.

And on the audio DSP, from M30 (ADR 0036 as amended):

- **The DSP is `voiceworker/internal/dsp`'s `Module` and `Chain`**, one `dsp.wasm` holding RNNoise 0.2, the
  APM 2.1 and abseil, built by `scripts/build-dsp-wasm.sh` from pinned tarballs and a committed source list.
  - It imports nothing: `wasi_stubs.c` defines every libc wrapper, a clock that never moves included.
    `importsNothing` holds it, with an 8 MiB cap.
  - CI rebuilds it byte for byte (`just dsp-wasm-check`), holds RNNoise's `vec_wasm.h` to plain C byte for
    byte (`just dsp-simd-check`), and the compiler to the interpreter on amd64 and arm64.
  - A change to its sources, patches or flags is a change to what every call runs.
- **The order is the worker's, in Go**: AEC, then RNNoise, then AGC, each a separate export. The APM's own
  chain has no place for RNNoise. `TestEchoIsCanceledBeforeRNNoise` fails when two are swapped.
- **The DSP runs in `send` alone**, and is fed what the speakers played through `refRing`.
  - Each captured frame carries the ring's count, and `send` renders up to it and no further: AEC3 resets
    when a sender behind renders ahead.
  - **Nothing is dropped before the DSP**: AEC3 pairs the two directions by count, and a frame lost
    shifts the rest. A sender behind skips the encode, never twice in a row.
  - The RTP timestamp is the frame's capture number, so a skip is a gap the far end reads as DTX.
- **What fails drops the chain for the rest of the call and never ends it**: a trap, an error, a DSP
  too slow for real time (`slowDSP` frames behind). The reference is a stranger's audio. The frame
  goes as captured.
- **A call into the instance that never returns ends the call**, the chain's construction included,
  through the watchdog's `dspCall`.
- **It compiles at every call start, beside the codec, and nothing waits for it**: `send` takes it up
  with `takeDSP` when it is ready. It is never cached on disk.
- **Its delay is `dsp.Delay`, 28.9 ms**, which the latency budget counts. A change on the path is read
  against `TestMouthToEarStaysWithinItsBudget`.
- **The settings are `voice.*` in `contracts/client-config.toml`.**
  - The client reads them and the join's body carries them, strictly decoded by `ipc.DecodeVoiceJoin`.
  - `voiceipc.Join.Processing` takes them to the worker, and `session.New` reads them from the join.
  - `VoiceStatus.processing` is what was asked, not what runs.
  - All off still runs RNNoise, for the V flag.
- **The level is computed after AGC2, and V follows RNNoise's probability at 0.5.**
- **AGC2 starts from no gain**, not its default 15 dB, which raised the echo canceller's residue while
  nobody spoke. A change to AGC2's settings is read against `TestAGC2StartsFromNoGain`, whose room's delay
  wanders as a real loopback's does.
- **No native twin.** Adding one is a tag and a `native.go`, and it reopens the ledger's confinement entry.
- **wazero's runtimes are made after `wasmrt.Warm`**: v1.12.0 races on its own version cache.
- **Testing**:
  - `audiotest.Room` and `audiotest.Echoing` are a synthetic room and a device that hears its own
    speakers, with a noise floor;
  - `recordings` holds the CC0 and public-domain speech and rain, stored as Opus;
  - `harness.joinWith` sets a call's DSP through its join, as the daemon does.
- **Measuring**: `BenchmarkChain` and `BenchmarkStart` in `internal/dsp`, pinned to one core.

And on adaptive bitrate, from M31:

- **The controller is `voiceworker/internal/congestion`'s, not pion's GCC.**
  - It reads the queue on the uplink from the SFU's transport-wide feedback: each packet's arrival minus
    its departure, against a ten-second minimum.
  - Loss is its second signal: past 10% with a queue standing, the queue overflowing, or past 25%
    without one, a policer. Either cuts the bitrate by half the loss measured.
  - A buffer under about two packets shows no queue, so its overflow below 25% reads as the link's own
    (architecture.md §17). M31's fourth and fifth reviews tried a baseline, a risen rule and a
    confidence bound for it, and each round found how they interacted badly: the fix is a signal that
    sees it, the delivered rate, which the roadmap carries.
  - Loss below that sizes the FEC (`Encoder.SetLoss`), never the bitrate.
  - pion v0.1.51's GCC clamps its loss half to 100 kbps and lets a full queue stand. A pion upgrade is not
    a reason to switch back unless it has been measured against the shaper.
- **The sender numbers its own packets.**
  - The transport-cc extension is written in `send`, beside the audio level, and each departure is noted
    there before a test's `Lossy` drops the packet, so the feedback sees the loss.
  - No congestion interceptor is registered.
- **Loss is counted in packets, off the departures the controller keeps**, never in feedbacks and never
  as a faded sum: the window is the newest 150 packets of known outcome, however long the silences between
  them, since a window of seconds never held enough of a conversation's short sentences to judge.
  - The FEC is sized from the window once it holds ten packets of known outcome, and keeps the last loss
    judged that way. A call that never got that far has measured nothing, and its close line says so.
  - **A decrease on loss is judged on 50 packets sent since the last decrease**, of either kind. Ten
    could not tell 15% random loss from a policer's 25%, and each cut left ten to judge the next on. A
    test's fixed seed hid it: run a test of a random link over many seeds before trusting it.
  - **The climb is judged on the current talk-spurt alone**, its newest 25 packets, at most 10% lost. A
    window across a silence let clean speech before it hide loss after it.
  - A packet counted lost and then reported received was reordered, and is unmarked.
  - The FEC is sized for at least `MinLossPercent`, which equals the encoder's starting 5%: libopus
    turns FEC off at 0%.
  - Symbol 3 (received, no delta) takes no delta, and says nothing of the queue.
- **The bitrate climbs only while packets flow, by the packets received.** Through DTX the feedback carries
  a comfort-noise update every 400 ms, which says nothing about what speech needs. The spike watched GCC
  climb into a link it did not fit. A climb measured in time since the last feedback credited each
  sentence with the pause before it; fifty packets received are a second of speech, and one feedback is
  credited with `settle` at most, or a batch of 256 doubles the bitrate. `congestion.Frame` is held to the
  codec's by `TestTheFrameIsOneSizeEverywhere`.
- **The controller is applied in `send`, read from the controller by polling.** `adapt` sets the bitrate
  and the loss on a change, under `clocked`, as an encode is. Nothing pushes a target from another
  goroutine: GCC's callback ran each change on a goroutine of its own, out of order.
- **The SFU's RTCP is bounded before Pion parses it,** by `session.rtcpGuard`. The guard is first in the
  interceptor chain, so it is the innermost reader. Pion's report interceptors parse every packet in full
  inside the read, and a feedback claiming 8,191 received packets in two bytes allocates a delta for each.
  - **What the guard lets through:**
    - `maxRTCP` packets a second per stream;
    - only feedback that carries the bytes its deltas need.
  - **What the controller reads:** `congestion.MaxStatuses` packets of one feedback, and each departure it
    recorded only once. A departure it did not record is ignored, so forged feedback moves nothing.
  - **A packet Pion cannot parse is dropped by the guard**, whose parse Pion's interceptors and
    `readRTCP` then take from the attributes. So a read that fails is the stream's, and `readRTCP` stops,
    saying so in the log unless the call closed it.
  - `TestTheGuardIsUnderPionsInterceptors` holds the guard's place in the chain.
- **20 ms frames need about 41 kbps of link at the 16 kbps floor** (architecture.md §17). Nothing here
  serves a slower link.
- **The jitter buffer drains a backlog in DTX gaps, and judges freshness by timestamp as well as arrival**
  (M31's two fixes to M29's buffer). What M31 leaves at the far end is the buffer's depth after a burst of
  late packets: it sheds a frame every ten seconds.
- **Testing:**
  - `congestion_test.go`'s `link` is a token bucket with a drop-tail queue, on the test's clock, whose
    feedback pion's own `twcc.Recorder` builds as the SFU does.
  - End to end, `shaper_test.go` is a UDP hop between one caller and the SFU, reached by rewriting the
    answer's candidate port (`through`).
  - `TestTheBitrateFollowsAConstrainedLink` runs it with the controller and without (`fixedBitrate`), and
    asserts at the far end.

And on the call's devices, from M32 (ADR 0034 §1):

- **The worker opens the devices and says how they are doing; nobody else asks.** `OpDevices` carries both,
  each a state and a reason, on every change, the latest only. The worker words no setting: the client knows
  its OS, and its words live in `cli/internal/ops`, for the TUI and the GUI to take. A reason is the
  worker's, cleaned and cut wherever it is shown or kept (rule 19).
- **A device is open at its first frame, and failed after 2 s of silence**, open again when it resumes.
  Silence is reported and never judged: only what a backend answered ends a call.
- **The start is judged in the worker (`session/devices.go`), and the worker says what it judged.** Both
  first answers failing and both still failing on a backend's answer end the call, the microphone's
  outcome in the reason. Each device's window runs from its own open returning (`devices.open`), so a slow
  driver or a person answering macOS's question is never the start's; past 10 s without a first answer the
  call goes on. The ended state names the devices that ended it, and every report's `decided` is whether
  the start is judged with the call going on, which is the worker's `goesOn`, never `startJudged`.
- **The daemon keeps the devices after the end that names them, and nothing else past an end.** A failure
  that is the daemon's own (a timeout, a protocol breach, a leave) names none, and `fail` keeps only what
  its caller hands it. A leave with no call clears them and keeps the reason.
- **A join answers once the microphone is past opening**, at most `micWithin` after ready; macOS's question
  is past opening, so the join never waits on the person.
- **Each OS's decision is a pure function in a file every OS compiles** (`audio/outcome.go`): CI runs Linux
  alone. A new outcome is a row there, a state in both `voiceipc` and `daemon/ipc` (a test holds them and
  the contracts equal) and a sentence in `ops`.
- **On Linux, the stand-in is `auto_null`**, read from the stream's own sink or source in one request;
  another sink's monitor is somebody's microphone. Where keeps one PulseAudio client a stream, and logind
  is asked over one kept system-bus connection, bounded, its answer kept 5 s. Only logind's own words make
  a session or the account gone (`errorNamed`, per question); an answer that cannot be read keeps the
  connection.
- **Close stops the media, then gives up macOS's question, then waits.** Giving it up stops the worker
  waiting and nothing else: the prompt stays until answered. `Session.halted` stages a yes between the two.
- **Testing:** `audiotest.Device` plays each failure an OS returns, `audiotest.Asking` macOS's question;
  `standin_test.go`'s `dev*` modes play a worker's reports to the daemon. A manual pass needs a seat
  session, so a graphical login in a VM (`loginctl terminate-session` and an SDDM restart move it), and
  undoes any stream it moves: WirePlumber keeps a moved stream's target in
  `~/.local/state/wireplumber/stream-properties`.

And on what a listener's downlink carries, from M36a:

- **Everyone who speaks is heard (rule 25).** A room holds `voiceproto.MaxRoom` connections and a listener
  receives on `ListenerSlots`, everybody else; the SFU's limits, the worker's offer, `voiceipc.MaxSlots`,
  `ipc.MaxStreams` and the coordinator's count all read those two. Raising the room is a measurement of the
  offer (`TestTheLargestOfferFitsTheBound`, `TestTheOfferFitsTheSFUsBound`, about 500 bytes a slot) and of the
  decoders, never an edit. A slot's decoder is made at its first packet to decode and closed after
  `idleDecoder` frames of silence, in the mix, as a Reset is. **Anything a slot costs whether or not it
  carries anybody is multiplied by nineteen**: Pion's receiver reports, one a second per slot the answer
  names, took a sixth of a 64 kbit/s uplink, so the worker registers sender reports alone
  (`session.interceptors`); the SFU reads no receiver report. And the mix leaves a silent slot out
  (`media.next` reports whether it has sound), since a frame of silence added and moved for each, in the
  speakers' callback, broke a relayed call's tone under `-race`.
- **The downlink is measured on its own hop, never from the jitter buffers.** A slot's rewritten sequence
  numbers add the speaker's uplink loss to the listener's downlink loss. The SFU numbers every packet it sends
  a connection, over all its slots, and stamps when it sent it (`slot.write`); a gap in that number is the
  downlink's, and arrival minus send time against a ten-second minimum is its queue. Anything new that judges
  a receiver's link reads those, and a number is taken only by a packet written. **A send time is read
  nearest to where the arrivals put it**, never from the last one alone: abs-send-time wraps every 64 s and a
  silent room sends nothing, so a minute's quiet read as a 64 s queue (`TestASilenceIsNoQueue`).
- **The controller is `voiceworker/internal/downlink`'s**, pure and on the caller's clock, and finds a budget
  in bits a second of audio: cut to `cutTo` of what arrived over the last whole second on a queue standing
  or loss past 5%, never under the floor for every slot heard, a cut that changed nothing undone, and a
  climb after the hold held to `headroom` times what arrives over the senders' use. It counts the voices a
  budget is shared over as the SFU does, every slot at a speaker's pace within `voiceproto.VoicesHold`, and
  keeps the second's count only for whether anybody speaks now. A change to its numbers
  is read against `downlink_test.go`'s model over many seeds, whose senders follow the SFU's ceiling with
  its lag and its spacing, and against the done-when: random loss near the cut line is what it decides
  worst, and a climb from the floor what it does slowest.
- **What the downlink carries goes to the SFU as `downlink` and comes back to every sender as `send`**: one
  ceiling for the room, the least any listener's budget leaves each voice it heard speak in `voicesHold`,
  never under `voiceproto.SendFloor`, and FEC for the most any listener's own link loses, within
  `MaxRoomLoss`. Each side sends a cut at once and a raise `raiseEvery`/`sendEvery` after the last. The
  sender's `media.adapt` takes the lower of M31's bitrate and the ceiling; M31's controller is not told.
  Nothing sends `caps.audio`, which stays for M107. The person's `cap` is theirs, and nothing of the budget
  is kept past the call.
- **The worker says it as `DOWNLINK` (op 7) and `SENDING` (op 8) on a change**, and the daemon keeps
  `VoiceStatus.downlink` and `sending` only while each lowers the call, cleared by `clearCall`. The words are
  `ops.VoiceDownlink`'s and `ops.VoiceSending`'s.
- **Testing:** the session's `shaper` shapes either direction (`up`, `down`), each a lane with its bucket,
  its queue and a share dropped at random. `Options.fixedDownlink` is a call without the controller. The
  SFU's `voicetest` client offers the two extensions with `Downlink`, sends a `downlink` with
  `SendMessage`, and loses a share of its own sends with `SendOptions.Lost`. `TestSixVoicesAreHeardAtOnce`
  hears every tone in the mix by Goertzel's algorithm.

