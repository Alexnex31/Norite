# `daemon/internal/voiceworker/` — conventions

Claude Code loads this file when a session works under `daemon/internal/voiceworker/`, on top of the
repository's `CLAUDE.md`, whose rules, lessons and git workflow apply here as everywhere. Its blocks were
moved verbatim from that file on 2026-12-01, one per milestone that settled them; each names its milestone,
whose roadmap entry and commits hold the reasoning.

**Kept elsewhere, and also about code here:** the daemon's own conventions, push-to-talk's key (M25, M35) and
`state.json` (M21) included, in `daemon/CLAUDE.md`; the worker's pipeline, its devices and its downlink
(M29–M32, M36a) in `voiceworker/CLAUDE.md`; op 4, the coordinator and the SFU (M26, M27, M33) in
`backend/internal/voice/CLAUDE.md`; the verbs and `ops` in `cli/CLAUDE.md`.

And on the voice-worker, from M28:

- **The worker is the daemon's direct child, started by its path beside the daemon's resolved executable**
  (`voiceworker.ProgramBeside`), never through a shell, `launchctl` or `open`: on macOS TCC charges its
  microphone to its parent (ADR 0034). On Windows it shares the daemon's console and is never given one of
  its own, which would show a window.
- **The protocol is `daemon/voiceipc` on two pipes of its own**, the attach socket's framing, and
  `contracts/voice-worker.schema.json`. Never stdin or stdout: the worker's stdin is the null device, and
  its stdout and stderr are one pipe read into the daemon's log, each line cut, cleaned and quoted as one
  field. A field added to a frame is a MINOR change.
- **Everything from the worker is a stranger's.** Frames are bounded (64 KiB, 50 a second), decoded
  strictly and checked (`Check` on each payload, held to the contract by a test refusing each case through
  both); printing is bounded at 256 KiB a second. The first breach kills it. A reason it carries is
  cleaned and cut with `voiceipc.CutReason` wherever it is shown or kept.
- **Its environment is `env.go`'s allow-list.** A capture library's variable is added there by name, and
  nothing else is. **Its descriptors are its pipes and nothing else**: Go opens its own close-on-exec and
  leaves alone what the daemon inherited from whatever started it, so `closeInherited` marks every descriptor
  from 3 up before each start. CI's runner hands two such pipes down, and they reached the worker until M28's
  first CI run.
- **A crash is a closed pipe the daemon did not ask for, or an exit that is not 0**, logged with the last
  twenty lines. Every worker is reaped; one asked to leave, or that closed its pipe and stayed, is killed
  after 3 s. **The worker exits when its control pipe closes**, from a goroutine that does nothing else.
- **One call at a time** (`Voice`): a join leaves first, `Busy` feeds the updater (a rejoin waiting counts,
  since M36), and `Leave` returns once
  the worker is reaped. Each call ends with the sign-in it was joined under, through the session's own
  `Ended` channel and never the gateway connection's end, which a sign-out made while the instance is
  unreachable does not reach; a join that read a sign-in since ended is refused. The SFU is reached through
  a `Signaler`; since M33 every build's is the gateway's (`voiceworker.Gateway`, op 4), and M26's harness is
  reached only under `norite_voiceharness` with `NORITE_VOICE_HARNESS` set, which no release build passes (a
  test holds it).
- **A join's path carries a channel id**, so a client asks `GET /@daemon/voice` first, M22's answer to
  the ledger's entry on the prefix.
- **The worker ships beside the daemon and updates with it.** It has no release of its own. The updater
  stages and smoke-runs three programs; an install from before M28 has none to keep, and undoing to it
  removes the worker. A worker and a daemon of different versions are refused at the first frame.
- **The worker's offer carries no candidate** (M33): it is created before anything gathers, and the
  worker gathers only once the answer names the TURN servers, since the ICE-lite SFU learns its addresses
  from its checks.
- **What the voice server answers is a stranger's too**, since M33 an instance's. The worker's ICE agent takes
  up only the candidates `session.reachable` admits, never this host, its link or a metadata address unless
  the join admits loopback, and at most `maxRemotes`; it dials the instance's TURN servers through
  `session.guardedNet`, which refuses the same addresses after resolving; and the SRTP streams the server
  can make it open are counted against its slots (`session/streams.go`). The pipe's bounds confine nothing:
  the worker runs as the account, and whether the OS confines it is M29's decision.
- **Testing the worker**: `standin_test.go` re-runs the package's test binary as a worker playing each
  hostile case; wait on a stand-in with `drain`, which fails rather than hangs. `e2e_test.go` builds
  `norite-voice` and M26's harness from the checkout and makes real calls. The worker's own loop is tested
  against a fake `Call` over in-memory pipes, every frame held to the contract.

And on the voice control surface, from M34:

- **What the person sets is the daemon's, per sign-in, in memory** (`voiceworker.prefs`): the self mute and
  deafen, the local mutes and the stream cap. It is set with or without a call, sent with each join, and
  forgotten when the sign-in ends; a different sign-in starts from nothing. On disk only inside M36's
  breadcrumb, while a call is up or being joined again.
- **`push` sends the worker and the voice server only what changed**, ordered by `call.sendMu`, and nothing
  before the worker has its answer (`call.answered`), which carries the instance's raw rights. An update the
  gateway could not send is sent again every `selfRetryEvery` while the call lasts. The worker sends the SFU
  no subscribe before its ready, which follows the hello the SFU requires first. The worker applies the
  instance's rights less the person's switches (`effective`). A new switch is a field there and a line in
  `push`.
- **Op 4's update is spaced 250 ms per session** (`updateEvery`), and one waiting is replaced by a newer one
  only when it is the last request queued, so it never folds across a join or a leave. Anything new a
  session can make the instance fan out gets the same treatment. Every write of a call's row and its event
  run under the coordinator's lock for that connection (`rowLock`), since each event is the whole row and two
  commits otherwise published in either order.
- **A local mute is the SFU's `drop` and a skip in the mix**, of every sender any slot map has named
  (`control.seen`, bounded), since packets of a sender already buffered play after the SFU takes it off the
  map. It is never a report, which is `norite report user`, a separate act (architecture.md §6).
- **A user id the daemon keeps is canonical, nonzero and a signed 64 bits** (`ipc.IsUserID`): compared as
  text, `007` is not user 7, and the SFU refuses a whole subscribe naming an id past a snowflake. The CLI
  refuses the rest as a usage error before attaching.
- **What the worker runs is the worker's to say** (`OpDSP`, `VoiceStatus.dsp`); `processing` is what was
  asked. The worker takes up changes `reconfigureFrames` apart, the newest each time, since each makes a
  chain and a report. A change of processing answers once the worker reports it running or failed, or after
  `processingWithin`, and the text says what was asked when it has not taken.
- **The worker forwards who speaks at most every `speakingEvery`** (200 ms), the newest list, since the
  pipe cuts it off past 50 frames a second.
- **A reported user is routed by a voice channel** (`reports.channel_id`): the filer sees it, the target is
  a member of its guild, or 404. One open report per reporter per target per guild.
- **A stream follows the default device two ways** (`audio/follow.go`): one silent for `followAfter` is
  opened again, and one whose OS names another default (`mover`) is opened at once, the old one closed only
  once the new one is open, so a default that will not open leaves the call where it was. A stream feeds the
  call only while `heard` says it is the one in use, so two never do at once. Each OS answers `Moved` on its
  own terms, outside the follower's lock, and false when it cannot tell. Linux does neither, since
  PulseAudio moves its streams.
- **Testing:** `standin_test.go` echoes `SUBSCRIBE` as a failed DSP whose reason names the drop and the
  cap, and `PROCESSING` as running after 300 ms. `dspsilent` and `dspfails` play a worker that never
  reports, and one whose processing failed. The stand-in refuses `RIGHTS`, `SUBSCRIBE` and `PROCESSING`
  before `ANSWER`, as the worker does. A manual pass measures at the far end:
  - two speakers are told apart by correlating loudness envelopes, each speaking a different passage;
  - white noise shows noise suppression;
  - QEMU's `usb-audio` on its `wav` backend is a headset to unplug, which Windows cannot refuse.

And on rejoining a call, from M36:

- **Four losses are rejoined, and a new one is a decision** (`voiceworker/rejoin.go`): the daemon gone
  (`Voice.Resume` at start), the worker crashed (`Exit.Crashed`), the call's connection lost (`Exit.Lost`,
  from the worker's ended frame) and the gateway session lost (`Answer.Lost`). Every other end is somebody's
  choice and clears the breadcrumb; a new way for a call to end says which it is. An end the instance gave a
  reason for is never rejoined, or a rejoin undoes moderation.
- **What the SFU says decides it.** The worker marks an end lost (`Session.endLost`) when ICE fails or the
  connection or the data channel closes with no `refused` first; the SFU's word is a decision. So the
  coordinator gives a reason only for an end the instance chose, and a session's end says nothing
  (`Coordinator.Ended`). A new eviction with a reason is a call never joined again.
- **A rejoin is a join**: through `Voice.join`, op 4, authorized afresh. `InstanceRefusal.Final` decides what
  gives up at once; a new refusal code is a row there. The person's own join or leave cancels a pending
  rejoin before anything else (`cancelRejoin`), and again where it can lose a race with a call lost: the
  join under the lock it sets the call under, the leave for a rejoin made of the call it read (`from`). An
  attempt checks it is still the rejoin under `Voice.mu` before it is counted. A rejoin is the sign-in's it
  was lost under (`signedIn`), so a sign-out ends it whoever signs in next, and a worker the daemon killed
  (`Exit.Killed`) is the daemon's decision, never rejoined.
- **A change while a rejoin waits is made to the breadcrumb**: from its switches when the daemon started
  again holds none, and written at once, since `note` writes only a call that is up.
- **The breadcrumb is `state.json`'s `voice_call` (`daemon/statefile.VoiceCall`)**, written by the keeper
  goroutine, latest only, never under `Voice.mu` or on a call's loop; a clear is written at once, and `Close`
  keeps it, which is what makes a stop rejoin. A write that fails is tried again every `saveRetry` until one
  is done, or a left call's breadcrumb would outlive the leave. It holds no credential: a new field is an
  id, a switch or a key name, and `breadcrumbHoldsNoSecret` reads the file a real call wrote. Its own
  `UnmarshalJSON` never fails the file, refuses the whole breadcrumb on one bad field (`Refused`), and holds
  each field as a join request is (`Check`). A field added goes in `Check`, `Equal`, `Clone` and the
  hostile-file table.
- **`State` is compared with `Equal`, never `==`**, since the breadcrumb holds a slice. A field added to
  `State` goes in `Equal`.
- **Two bounds, both on purpose**: `rejoinWithin` (60 s) since the stamp, on the wall clock (`wallNow`)
  either way, and `ipc.MaxVoiceRejoins` attempts counted on disk before each. Raising either is the ledger's
  "A rejoin opens the microphone" entry reopening.
- **What wakes a rejoin waiting for the instance is `gatewayclient.Options.Online`**, called after `live` is
  set on READY. `NewSession` runs before a join can be sent, on purpose, so the predecessor's call goes
  first.
- **`norite daemon stop` and `uninstall` leave first** (`daemonctl.socketLeave`), and the stop request is
  unchanged, which keeps the ledger's stop entry closed. Anything new that stops the daemon on the person's
  behalf leaves first too; anything that restarts it does not.
- **Testing:** `rejoin_test.go`'s crumbs fake and `rejoinFast`; the stand-in's `crashlater` and `crashonce`
  modes (`NORITE_VOICE_STANDIN_MARK`). End to end, `voice_rejoin_e2e_test.go` builds the three programs and
  runs them on temporary homes against `serveInstance`, with a session bus that does not exist so no keyring
  is touched, and kills only the PID it started. It never reaches a real service manager: `norite daemon
  stop` is tested against `answerLeave` in `daemonctl`.

And on what an instance runs, from M37:

- **HELLO says what the instance runs** (`features`), and `instance.Features` is its one value, built by the
  gateway from whether it has a voice server (`gateway.Server.Features`), which is what decides a join. A
  new optional part is a field there, a constant in `gatewayproto`, a row in `Wire`, a value in the HELLO
  schema's enum (`TestTheFeatureVocabularyMatchesTheContract`), and a member the daemon learns to keep
  (`knownFeatures`). Anything else that decides from the features (M66's `guilds.MatchmakingHasVoice`)
  reads that value, never `[voice]` again.
- **A daemon keeps only the members it knows, and tells nothing said from nothing run.** A server older than
  M37 sends no list, which is `unknown`, never `off`. What the instance said is kept for the sign-in its
  HELLO came under, in the socket's state and in the voice state alike, and forgotten when that sign-in
  ends.
- **Unknown is drawn as off and joined as on** (`ops.VoiceShown`): nothing voice appears and then vanishes,
  and a join made while the daemon reconnects lets the instance answer. **Off is refused by the daemon**, in
  op 4's words, before a worker starts, and gives up a waiting rejoin without spending an attempt.
- **A voice channel is the one voice element a client draws on an instance without voice**, dim, its call
  unjoinable and its text open; everything else voice is absent (`docs/design/tui/README.md`). The command
  tree never changes with an instance: a voice verb is refused with the reason, exit 4, and `--json` is
  the same on every instance.
- **What ends with a process is cleared whether or not the feature that wrote it is on.** The sweep of
  `voice_states` ran only with voice on, so the restart that turns voice off kept the previous run's calls
  listed for good. A sweep belongs to the table, not to the feature that writes it.
- **Testing:** `TestAServerWithoutVoiceBindsNothingSaysSoAndForgetsTheLastRunsCalls` runs `norite-server`
  itself; `voice_off_e2e_test.go` runs the real daemon and CLI against the harness's gateway, which has no
  voice server; `instance_test.go` in `voiceworker` plays the instance's word with `Voice.Instance`.

