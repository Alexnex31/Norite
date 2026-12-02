# `backend/internal/voice/` — conventions

Claude Code loads this file when a session works under `backend/internal/voice/`, on top of the repository's
`CLAUDE.md`, whose rules, lessons and git workflow apply here as everywhere. Its blocks were moved verbatim
from that file on 2026-12-01, one per milestone that settled them; each names its milestone, whose roadmap
entry and commits hold the reasoning.

**Kept elsewhere, and also about code here:** the backend's own conventions, gateway dispatch (M18) included,
in `backend/CLAUDE.md`; the worker's side of a call (M28), local mute as the SFU's `drop` (M34) and what an
instance runs (M37) in `daemon/internal/voiceworker/CLAUDE.md`; the SFU's per-connection numbering and
`downlink`/`send` (M36a) in `voiceworker/CLAUDE.md`.

And on the SFU, from M26 (ADR 0023 as amended):

- **The SFU's interface is `voice.Control`**, settled whole because M116 carries it over mTLS: provision
  by connection, and `Evict`, `CloseRoom` and `EvictConnection` each refuse a provision they outran. A
  new method that ends something gets the same memory.
- **No bearer token reaches the SFU.** What admits a connection is `Provision` with the client's offer and
  DTLS against its fingerprint. The offer is checked on structure and never echoed; Pion's own refusals
  are logged, not returned.
- **The forward path never reads a payload** and allocates nothing; `BenchmarkForward` holds it there.
  A slot writes its own header: its SSRC, the sender's source id as CSRC, no extension of the sender's but
  the audio level re-encoded, and no RTCP crosses a hop. Since M36a it adds two of its own, the
  connection's transport-wide number and abs-send-time, written into buffers of the slot's, never through
  Pion's interceptor, which allocates.
- **A selection tick works in the room's own space** (`room.tick`), emptied and filled again ten times a
  second rather than made: a quiet tick allocates nothing, which `TestAQuietTickMakesNothing` holds. Whatever
  outlives a tick, a connection's slot map and speaking list, a source's slots, is a copy made when it
  changed; a new list a tick builds for somebody to keep follows the same rule.
- **Everything a peer sends is bounded against a hostile one**, and each bound has a test that plays it:
  packets and bits per track, RTCP and messages per connection, data channels, SRTP streams against
  the offer, and the remote candidates ICE adds. A rate past its bound is dropped, and past twice it for
  three seconds closed, through `voice/rate`, which TURN shares.
- **The SFU is ICE-lite** (M27) and sends nothing to any address an offer names. It refuses an offer
  claiming lite, which would select a pair unchecked, and is the DTLS server, so it sends nothing first;
  either alone holds. Its remote filter is a second layer on what it pairs with; a new address class to
  refuse is a row in `reachable`.
- **Every goroutine and Pion callback the package runs defers `conn.contain`**, the room's selection
  contains its own on whatever goroutine runs it, and a lock a contained panic could cross is released
  by defer.
- **A connection takes part in its room only once its hello is accepted**, and is counted before `ready`
  goes out, so a client may send the moment it reads it. Anything new that forwards to a connection or
  from it asks `takesPart`. A test client is joined once it has read `ready`, as a real one is.
- **The slot map and the speaking list are sent after the room's lock**, and each send is of the state
  as it is then. Nothing is sent under a lock a close takes.
- **The data channel is `contracts/voice-datachannel.schema.json`**, decoded strictly; a field added is a
  MINOR change. Every test client's messages are held to it.
- **`voicetest`'s harness is never in a release**, and a test reads `.goreleaser.yaml` to hold that.
  M27 and M29 signalled through it until M33, and the worker's tests still do.
- **Testing the SFU**: `join` gives a connected Pion client over loopback, `TonePackets` real Opus, and
  `testPanic` a panic or an eviction at a named point. A sender's sequence numbers continue across sends,
  or SRTP drops the burst. A race between an eviction and a provision is staged with cutoffs and
  `s.now`, never by racing.

And on TURN, from M27:

- **The relay reaches the SFU's media address and nothing else**, IP and port, enforced by the relay
  socket's `WriteTo` and `ReadFrom` (`turn/relay.go`). pion/turn's permission check asks of the IP alone
  and is not the guard. TCP relaying (RFC 6062) stays refused; a new relay shape goes through the same
  generator. **A client names the SFU by what it announced**, `turn.Options.Announced`, and the relay
  sends to the media address whichever it named, answering as that address: a STUN response as the one
  its request went to.
- **No pion/turn default is trusted.** Its auth handler, permission handler, listeners and relay
  generator are all this package's; a new pion/turn option is read in its source before it is used.
- **A credential is the account's, minted by `turn.Mint`**, and since M33 reaches the client with the
  SFU's answer, before the worker gathers.
  Expiry is asked of an Allocate alone; nothing else in a credential is time-bound. Nothing is logged per
  request: a username is a stranger's text, and pion's own lines are sampled, ten a minute.
- **An allocation ends when the SFU stops sending through it** (`Limits.Idle`), which is also how it ends
  with its call. Nothing links an allocation to a connection id, and nothing needs to. **One that binds a
  channel to anything but the SFU's addresses at its port ends too**: pion admits a binding on the IP
  alone and walks every binding for each packet relayed.
- **The relay serves both address families when the SFU listens on every interface**: a client reaching
  TURN over IPv6 asks for an IPv6 relay, Pion's included, and gets one on `::1`. With one family alone,
  pion's `StrictAddressFamily` is set, so a client naming none gets IPv4. What the SFU announces counts
  family by family, and a family nothing is announced in is every address of the host's, read every ten
  seconds off the packet path.
- **On every interface, the SFU answers from whichever address the kernel routes a client by.** A machine
  with several public addresses in one family names one in `media_listen`, and `StartStack` warns when it
  sees the case; one socket per address is M96's to decide.
- **The relay's per-packet path allocates nothing**, both ways: it reads with `ReadFromUDPAddrPort` and
  reports a peer by a `net.Addr` made when the peer changes. `TestTheRelayAllocatesNothingPerPacket`
  holds it there, and `BenchmarkRelayRoundTrip` measures it.
- **Every callback given to pion defers `Server.contain`**, which refuses the request and logs once for
  each place. A loop contains per iteration, or one panic ends it.
- **Replies to unauthenticated requests are rate-limited** per destination and in all, in memory, since
  they are counted per packet. A reply that grows reopens the ledger's amplification entry.
- **`[voice]` is checked whether or not it is on**, and `norite-server` binds its ports before migrating.
  A new setting goes in `config.Voice`, which every error names by setting. The relay address is bound
  once at start, so one this host does not have fails there.
- **TURN's Close closes what pion's leaves**: the connections its listeners accepted. The SFU closes
  before TURN, so its goodbye to a relayed client crosses the relay.
- **Testing TURN**: `newFixture` in `turn/server_test.go` stands a socket in for the SFU, so a test sees
  exactly what the relay delivers; pion's own client plays the peer. Test the configuration the defaults
  produce: an SFU on every interface, and one announcing a public address, are what
  `TestARelayedClientReachesAnSFUByWhatItAnnounces` runs. End to end, `newRelayed` in
  `voice/relay_test.go` runs TURN beside a real SFU, and the voice package's `TestMain` trusts a
  certificate for 127.0.0.1 through `SSL_CERT_FILE`, since Pion verifies TURNS against the system's
  roots and nothing else.

And on voice signaling, from M33:

- **A join is op 4, answered to its session alone**:
  - `VOICE_SERVER_UPDATE` with the answer, the account's TURN credential, the channel's bitrate and the
    account's rights;
  - or `VOICE_JOIN_REFUSED` with a code from a fixed vocabulary, which the daemon words
    (`voiceworker.refusalWords`).

  Both go through the session's sequenced send, so a resume replays them, and neither crosses the bus. The
  gateway client hands both to the voice signaler before the `Sink` (`Options.Voice`), so no attach client
  ever sees a credential. A new reply type is a row there and in `gateway-events.schema.json`.
- **The coordinator is the only thing that decides a call** (`backend/internal/voice/coordinator`), over
  `voice.Control`. It:
  - authorizes with `guildauth.Voice`;
  - counts `user_limit` in accounts under advisory slot 5;
  - registers the join before it provisions, so an eviction's cutoff refuses a provision it outran;
  - rates joins ten a minute per account, charged after the free checks, with one in flight per session.

  The guild comes off the channel row, never from the client.
- **A call ends with its connection, and with its session**. The SFU tells the coordinator whenever it
  closes a connection (`voice.Closes`, which the coordinator subscribes to when its SFU offers it), so a
  dead caller goes within seconds. Dropping the session ends the call too, so a new way to end a sign-in
  needs no voice code, and a session that ended while its join ran ends the call the join then made. The
  resume window is thirty seconds, the most the author allows (`TestTheResumeWindowIsHalfAMinuteAtMost`).
  On the daemon's side:
  - a fresh session (READY, never RESUMED) ends its call and fails a join still waiting
    (`Options.NewSession`, `Gateway.SessionLost`);
  - a join is left on the instance as soon as its op 4 may have gone, whether or not it was answered;
  - a join waits for the previous call's leave (`Voice.last`).
- **The device's newest join wins**, by its connection id, which is minted as the join starts. A join
  cancels the device's older joins under way and ends its older calls; one that finds a newer join or call
  of the device, or cannot read the device's calls, ends nothing and is refused. It reads all of that
  before it cancels or takes anything, so a refused join leaves the books as it found them (Phase E's
  `/code-review`). What the process holds of the device's is found in its books, under the lock, since the
  rows miss an older join that established after they were read: an older join under way is canceled and
  an older call is taken and ended. The rows end every connection the books did not take, an older join
  that has recorded its row included, so that it no longer holds the account's place in the room as the
  newer one provisions (Phase E's third `/code-review`). The coordinator's books are indexed by guild,
  connection and device (`inGuild`, `byConn`, `onDevice`), each kept from `register` to `forgetLocked`, so
  nothing on a join's or a close's path walks every call the process holds.
- **The account's own `VOICE_STATE_UPDATE` can precede the reply it follows**, which goes straight to the
  session while the update goes through the bus. So the signaler keeps them while a join waits
  (`Gateway.early`), and they win over the reply's rights. A join a re-check saw before its row existed
  asks for another once established.
- **A re-check is published only by a mutation that can take a voice right away**, with
  `dispatch.QueueVoiceRecheck` in its transaction, never on the client events: the author's condition, so
  that a busy guild cannot overload the SFU. Today these are `queuePermissions`, `RemoveMember`,
  `UpdateMember` on mute or deafen, `DeleteChannel` and a guild's deletion, and M74 adds a ban and a
  timeout. A new one calls it by name. Re-checks are coalesced per guild, and their reads are written
  against the generic plan (`GetMembersVoiceFlags` in `TestTheFanOutsRoleReadCannotScanTheWholeGuild`).
- **A call the instance ends says why.** `EvictConnection` takes a reason (the coordinator's `ended*`
  constants), which the SFU sends on the data channel before it closes and the worker shows once the call
  is up. A re-check ends its calls, all at once, before it evicts the user or closes the room, which would
  close them saying nothing. A call its client left is told nothing, and since M36 nor is one whose session
  ended, which the daemon takes for a call lost and joins again. The daemon's status says a failed join
  apart from an ended call (`ended_in_call`).
- **Mute, deafen and Speak are applied by the client** (ledger). They are `voiceipc.Rights`:
  - in the answer, then as `OpRights` from the account's own `VOICE_STATE_UPDATE`;
  - in the status as `rights`.

  Not sending keeps the DSP running, and not hearing plays silence. The SFU enforces only who is in the
  call.
- **The bitrate is 128 kbps by default and 16–224 kbps**, one set of bounds in three modules:
  - `TestTheBitrateBoundsAgreeAcrossTheContracts` holds the routes, the gateway's contract and the
    coordinator equal;
  - `voiceipc`'s `TestTheClampIsTheGatewaysBounds` holds the worker's clamp to that contract.

  224 is measured under the SFU's 256 kbps track bound with headers; raising it is a measurement, not an
  edit.
- **`voice_states` is one row per connection** (migration 26), since ADR 0023 lets an account hold two.
  A single process deletes every row at start (`DeleteAllVoiceStates`), from `main` and whatever `[voice]`
  says (M37); the flagship's replicas sweep their own (M112's entry).
- **An SFU bound to loopback announces nothing** outside the harness and the tests, which admit loopback,
  and `StartStack` warns.
- **Testing:**
  - **Backend:** `voice_gateway_test.go`'s `newVoiceFixture` plays the daemon with a raw gateway client and
    the worker with `voicetest`'s Pion client, against real Postgres. `droppedSaying` asserts the reason an
    end gave, whole. The coordinator stages a race with its four hooks, the moments of a join another can
    land between: `beforeReplace`, `afterDeviceRead` inside the replacing, `beforeProvision` and
    `beforeEstablish`. `recordingSFU` keeps each end the coordinator asks for and its reason, and
    `joinOn` joins from a device the test names.
  - **Daemon:** `gateway_test.go`'s `fakeLink` plays the gateway connection.
  - **Manual pass:** QEMU's user networking hands the host a guest's packets from loopback, which the SFU
    refuses. So a pass in such a guest goes through TURN: the SFU on the docker bridge's address, announced
    as `10.0.2.2`, and TURN on loopback. Two OS accounts in one guest, each with its own daemon and null
    sinks, are two callers on one guest's memory.

