# `daemon/` — conventions

Claude Code loads this file when a session works under `daemon/`, on top of the repository's `CLAUDE.md`,
whose rules, lessons and git workflow apply here as everywhere. Its blocks were moved verbatim from that file
on 2026-12-01, one per milestone that settled them; each names its milestone, whose roadmap entry and commits
hold the reasoning.

**Kept elsewhere, and also about code here:** the attach socket, the relay and its verbs (M20) and the relay's
instance check (the first run) in `cli/CLAUDE.md`; the voice-worker's supervisor and the call (M28, M34, M36,
M37) in `daemon/internal/voiceworker/CLAUDE.md`; the worker's own pipeline (M29–M32, M36a) in
`voiceworker/CLAUDE.md`; the gateway's wire (M18) in `backend/CLAUDE.md` and op 4 (M33) in
`backend/internal/voice/CLAUDE.md`; packages (`daemon/internal/updater/packaged.go`) in the root `CLAUDE.md`.

And on the daemon side, from M3:

- **The service is always user-scoped.** systemd *user* unit, launchd *agent*, Windows logon task at
  `/RL LIMITED` — never a system service. Installing must never need elevation, and the daemon must run as
  the account whose tokens it holds. New platform backends follow the same rule.
- **Every external tool call goes through `daemonctl.Runner`.** That interface is what makes all three
  platform backends assertable from one CI machine — a launchd command line is otherwise only ever tested by
  the first macOS user. A non-zero exit is data, not an error (`systemctl is-active` answers with one); use
  `mustSucceed` when it genuinely is a failure, so the error quotes the command and the tool's own output.
- **Exit codes are load-bearing.** Daemon: 0 for a signal-initiated stop (a non-zero would make every
  service manager treat an ordinary stop as a crash and restart it), 3 for "already running", and since M20
  4 for a configuration no restart fixes (an attach socket it cannot open) — both of which the systemd unit
  is told never to retry (`RestartPreventExitStatus=3 4`; launchd has no per-code equivalent and is
  throttled instead). `norite daemon status`: 0 running, 1 stopped, 2 not installed; since M23 "running"
  is a daemon answering or a service the manager calls running, so one started by hand is 0. Changing
  any of these means changing the unit/plist template in the same commit.
- **Report platform differences, don't paper over them.** launchd starts the agent as part of installing it
  and cannot do otherwise, so `Manager.StartsOnInstall()` exists and `install` prints what actually
  happened — rather than the alternative of starting and immediately stopping the daemon to fake parity
  with systemd. When a platform genuinely differs, surface it through the interface and say so in the
  output; a message that is wrong on one of three platforms is worse than three honest messages.
- **Every backend method must be idempotent**, as `Manager` promises: install replaces, start on a running
  daemon succeeds, stop on a stopped one succeeds. The last is easy to get wrong — `launchctl kill` and
  `schtasks /End` both fail on a stopped service — and it matters because `restart` propagates a stop
  failure, so a non-idempotent stop breaks the command people use to recover a crashed daemon.
- **One daemon per OS user, enforced with `gofrs/flock`** on `<state-dir>/daemon.lock`, taken before
  anything else is opened. Never a PID file — it goes stale on a crash and lies after PID reuse. The lock
  stays in the state directory even when the log is redirected elsewhere, and `install` captures
  `XDG_STATE_HOME` into the systemd unit — otherwise the service and a shell-started daemon resolve
  different state directories, take different locks, and both run.
- **Daemon-owned state lives in `daemon/internal/paths`**, `0700`, per-user, never a system-wide path. It
  will hold plugin capability grants and pinned `.wasm` hashes, so treat the mode as a security boundary.

And on the client-auth side, from M7:

- **The credential format lives in `daemon/credentials`, and the CLI imports it** — the repository's first
  cross-module dependency (`cli` → `daemon`, relative `replace`). It follows from ADR 0011: the daemon is
  the sole holder of its account's tokens, so the daemon module owns what a stored credential is. Two
  implementations of one on-disk shape drift, and the failure mode is a login that appears to work and a
  daemon that cannot find it.
- **The keyring is not assumed to exist.** A headless Linux box has no Secret Service, which is exactly
  where this CLI is meant to run, so storage falls back to a `0600` file in the `0700` state directory
  (ADR 0025). The backend is chosen by *writing* a probe entry, never by reading one — a read of a missing
  entry looks identical on a working keyring and a broken one. Never make the fallback silent.
- **Only the refresh token is persisted.** An access token lives 15 minutes, shorter than the gap between
  the restarts persistence would let it survive. The non-secret record beside it is a separate file so
  `LoadRecord` can answer "who is logged in" without opening a keyring, which on a locked one pops a system
  dialog.
- **A `device_id` is per installation, not per login, and a logout keeps it.** Regenerating it strands the
  previous refresh family until it expires and adds a session-list entry each time; rotating it is what
  reuse detection reads as theft. It lives in its own file rather than in the credential record, because
  `Clear` removes the record — and logging out revokes nothing on the instance, so a fresh ID would leave
  the old family live for its full TTL beside a duplicate session. `Store.DeviceID()` is the only way to
  obtain one; it mints on first use and adopts the ID of a record written before that file existed.
- **Untrusted text goes through `daemon/termsafe` before it reaches a terminal** (rule 19) — in the daemon
  module since M19, outside `internal/` so the CLI imports it, and `cli/internal/termsafe` before that. `Text`
  for a value printed inside a line — it removes newlines too, since a one-line value that can contain one
  can forge a line of output — and `Block` for output meant to span lines. Sanitize where foreign text
  *enters* the program, as the API client and `daemonctl.Runner` do, so the value is safe wherever it goes
  afterwards, including into a file; anything read back out of a file a person can edit is foreign again.
  M7 is where this started to bite: `--instance` is a URL somebody hands you, and its answers are printed.
- **The sanitizer removes what acts on a terminal or reorders it, and nothing else** — category `Cc` plus
  the bidi embeddings/overrides/isolates, each removed run leaving one `U+FFFD` so that a name with an
  override never renders as the name it imitates. It deliberately keeps invisible-but-inert characters:
  the `Cf` category that holds zero-width spaces also holds parts of written Arabic and the joiners Persian,
  Indic and composed emoji need, so filtering by "invisible" corrupts real text. Don't widen it to
  categories; widen the *renderer* if legibility is the problem (`docs/architecture.md` §4).
- **A value that also bounds something is rejected, not sanitized.** `ParseInstanceURL` refuses anything
  unprintable because that string becomes a filename and a request target — altering it silently would
  point a password at a host nobody typed, where refusing costs one retry.
- **Never take a password from a flag.** A flag value is in the process list and the shell history —
  `NORITE_PASSWORD` is the scripted path, matching the wizard's rule for the database password. Read
  interactively with `term.ReadPassword`, and refuse an empty answer locally rather than letting the
  instance's deliberately vague 401 read as "wrong password".
- **A daemon with no session is still a daemon.** No credential, an unreachable instance, and a refused
  token are all logged and survived — refusing to start would mean the daemon cannot be installed before
  its first login, and `norite daemon install` deliberately runs first.
- **A refresh writes back with `ReplaceToken`, never `Save`.** The record is read before a network round
  trip and written after, so a `norite login` or `norite logout` landing in that window already owns the
  store; `Save` would take the stale record as truth and delete the token the login just stored. The lock
  makes each operation atomic and says nothing about a read-modify-write spanning two of them.
- **The record names the backend its secret is in** (`Record.SecretBackend`), and reads and deletes go
  there rather than to whatever this process's probe picks. The probe answers "where would a new secret go
  here", which is not evidence about where an existing one is — a desktop login reaches the keyring, a
  systemd user unit starting before it unlocks does not, and an SSH session has no session bus at all.
- **A 2xx is not one answer.** `apiclient.Do` treated every 2xx as success, which was fine until M11a made
  `POST /auth/login` answer 202 with a second-factor challenge where it answers 200 with a pair — and the
  challenge decoded into an empty `tokenPair`, reported as "the instance returned an incomplete token
  pair", i.e. *this is not a Norite API*. `DoStatus` exists so a caller can branch on the status the
  contract makes load-bearing. Any endpoint the contract gives two success statuses needs it; a body-shape
  guess is the thing to avoid, because the two bodies here share `expires_at` and a struct embedding both
  silently decodes neither (encoding/json drops fields that conflict at equal depth).
- **The factor is answered in one place**, `Run`, not once per sign-in flow — the same reasoning that makes
  the backend's `factorProof` a value rather than a check. Both browser-less flows can come back owing a
  factor; the device-code flow cannot, because the browser already proved it. There is **no environment
  variable for the code**, deliberately, where `NORITE_PASSWORD` exists: a static second factor is a
  password wearing a hat, and `--device-code` is the honest answer for an unattended machine.
- **What the store cannot finish, it says through `Notify`** — a credential left in a backend this session
  cannot reach, a previous record too broken to name one. Failing instead would make `norite login`
  impossible over SSH on any machine that once logged in at its desktop; staying silent would hide a live
  token from the only person who can deal with it. The CLI prints it, the daemon logs it.

Three things M7 deferred are closed: revoking a dropped refresh token (M11, which `POST /auth/logout` had
done since M4), a daemon started before its keyring unlocks (M19, by retrying the read), and `termsafe` in
the daemon (M19, moved rather than copied). Two of the three deferrals were wrong about their cause, and were
believed from a comment until somebody read the code.

And on the daemon as gateway client, from M19:

- **One goroutine owns the refresh token.** Every load, refresh and write-back runs in `session.Source.Run`;
  everything else asks it — `Current`, `Rejected`, `Revoked`, `Reload`. Two presenters of one rotating
  token is what reuse detection reads as theft, and it answers by revoking the device's sign-in.
- **Expiry is judged on the server's clock, never `time.Now()`.** `serverClock` takes samples from HELLO and
  from each refresh's `Date` header and advances them on the monotonic clock. Anything new that compares
  against an instance timestamp goes through it, and its tests inject a `Clock`.
- **A refresh the instance has answered is finished and stored, even while stopping.** The token presented
  is spent the moment the instance answers, and a spent token on disk is what the next start presents —
  reuse detection again. Hence the detached context, and `settleStore` on the way down.
- **The write-back names the token the store holds**, which the source tracks as `stored`, apart from
  `current`. `ReplaceToken` with the wrong one reads as somebody else having logged in. A store that
  refuses a write keeps the session in memory; it is not a sign-out.
- **Every wait in `Run` listens for a reload and a revocation, and re-reads the store before acting.**
  `waitUntilDue`, `waitLive`, `waitForStore` and `throttle` all do. The throttle was the one that did not,
  and a login landing in it waited out the floor and presented a superseded token first.
- **The close-code table is `gatewayclient.Client.after`, and nowhere else.** A new close code or op from
  the server is a row there, not a branch in the read loop.
- **The connection follows the sign-in.** A credential carries its `Generation`; a different one starts a
  fresh session rather than resuming another sign-in's, and `Ended(generation)` closes the connection
  however the sign-in ended. A `Sink` must forget everything on `End`.
- **The instance is not bounded by the server's own validation.** Frames are read-limited, HELLO's interval
  is bounded, a message is charged its whole payload, guild summaries are capped and their names cut.
  Anything new the daemon keeps from the gateway is bounded against a hostile instance, not a correct one.
- **Names are sanitized on arrival; content never is, and is never logged.** Server text that reaches the
  log — close reasons, dial errors, versions, event types — goes through `termsafe.Text` first. No frame is
  logged at any level. Content is the renderer's to make safe (rule 9) and M20's `--json` keeps it
  lossless.
- **A sub-logger adds `subsystem`, never `component`.** The base logger sets `component=daemon`, and
  zerolog appends a field rather than replacing it.
- **The `daemon` → `backend` edge reaches types only**: `gatewayproto`, `apicontract` and, since M28, `voiceproto`. Keep both free of
  anything that decides, or the daemon starts depending on the server's judgement rather than its wire.
- **Testing the session**: `fakeClock` with `advanceUntil`, which steps rather than jumps because `Run`
  arms timers between steps; `settle` before counting refreshes; `waitingWithin` to hold `Run` inside a
  wait. The gateway's fake validates every frame in both directions against
  `gateway-events.schema.json`, and writes its own close reasons — so wording the real server sends is
  checked by a manual pass against the real server, and nothing else.

And on the client config and the daemon's own requests, from M21:

- **A setting is a row in `contracts/client-config.toml` and in `daemon/config`'s key table**, in the same
  commit; a test compares the two in both directions. Each key says whether it is portable and which
  milestone reads it. A key with no reader yet is listed, kept by the loader, and read by nothing. No
  secret is ever a key.
- **Anything outside `daemon/config` writes a setting by client, never by path**: `SetFor`, `UnsetFor`,
  `ImportFor`, all through `UpdateFor`, which asks which file the client reads again once it holds that
  file's lock. The path-based writers are unexported for this reason.
- **An edit is a splice, and many edits are one read.** `setAll` and `unsetAll` plan against one parse of
  the document and read the result back once. Nothing re-serializes a config. A new way to change the file
  goes through them, and a batch must write what the same edits one at a time write.
- **The decoder is quadratic in a table's keys.** `MaxFileSize` is 64 KiB because of it, on read and on
  write. Decode a file once and pass what that found; anything that decodes per key or per frame is the
  cubic import again.
- **A config is a regular file, asked before it is opened** (`config.read`, `statefile.Load`). Opening a
  pipe waits for ever.
- **The lock is in the state directory, named for the real directory and the file's own name.** Never
  beside the config, which roams on Windows and is often a link into a dotfiles repository.
- **An editor takes no lock.** Every writer re-reads before its rename, and the toggle re-reads each file
  after its work and redoes it if somebody saved.
- **What a file says is foreign text.** A `Warning` and a `ParseError` are sanitized where they are made;
  a path in an error is the filesystem's, and goes through `termsafe` where it is drawn or printed.
- **The daemon notices the file and interprets nothing.** `configwatch` watches directories, never files:
  the config's, its parent, and a link target's. A client hears `DAEMON_CONFIG_UPDATE`, carrying nothing,
  and reads the file itself.
- **`DAEMON_` is the daemon's namespace for dispatches, and `Server.Dispatch` drops an instance event that
  uses it.** A new local dispatch is a constant in `daemon/ipc`, a row in `daemon-ipc.schema.json`'s
  `LocalDispatch`, and sent through `Server.Local`.
- **A request the daemon answers itself lives under `/@daemon/`** on the relay's own request frame, so no
  frame changes. It is answered signed in or not, with 200 and a body or with `conflict` or `failed`, never a
  status; since M24 also `unreachable`, when the request cannot be carried out yet: the release host could
  not be read, a check is already under way, or the instance has not been heard from. It takes no body and
  carries nothing of the user's in its path, because a daemon older than the prefix relays the path to its
  instance (ledger). Six exceptions, each sent only after a request that says nothing has shown the daemon
  knows these requests: the port number in `/@daemon/automation/enable/{port}` (M22), the voice join's
  body (M30), which `ipc.DecodeVoiceJoin` decodes strictly, since M34 the user id in
  `/@daemon/voice/local-mute/{user}` and `local-unmute/{user}`, the number in `/@daemon/voice/streams/{n}`
  and the body of `/@daemon/voice/processing`, and since M35 the body of `/@daemon/voice/mode`, which carries
  the push-to-talk key; `norite voice` sends each only after `GET /@daemon/voice`.
  `relay.Target` refuses the prefix, and a test holds `openapi.yaml` to never using it. The CLI side is
  `daemonclient.Local`, `LocalWith` for a body, and `LocalRead`.
- **`state.json` is read through `daemon/statefile` and written only through `daemon/internal/statefile`**,
  which nothing outside the daemon module can import. A write puts back the fields it did not understand.
  A step that must follow the state and not be interleaved with the next update goes in `Update`'s `then`.
- **While split, a client's file is read for `[shared]` and its own section.** Its copy of the other
  client's section is stale. Every verb that lists, exports, imports or sets must leave it out or refuse
  it, and unsplit takes each section from its owner's file as written.
- **The toggle sets aside and never deletes**, and never overwrites an earlier copy.
- **The terminal client builds its styles once per config read** (`look`), never per frame, and keeps the
  last config that loaded. `Options.Config` defaults to the user's file, so the package's `TestMain` points
  every root at a temporary directory; a new test package that starts a daemon or a client needs the same.
- **A yes/no question is `cli/internal/prompt`**, for the verbs and for `norite config import` alike.
- **Hold a cost by counting, not by timing.** `config.decodes` counts runs of the decoder, and the tests
  hold an import, an export and a merge to the same count for two keys as for thousands. A three-second
  limit on a merge failed in CI at 3.04, under the race detector, with nothing wrong.
- **Testing the editor**: compare whole files, not the presence of a comment. For a race with an editor
  or another command, stand inside the handler (`Handler.saved`, `Handler.rename`) rather than race it.

And on the automation port and what a token writes, from M22:

- **Two tiers, two packages, one send path.** The attach socket is the account's own programs; the port
  is anything holding its secret, and is lower (rule 16, ADR 0017). `daemon/internal/automation` imports
  no credential source, and a test holds it to that. Both tiers ask the instance through `relay.Perform`,
  so a bound or a header changes for both.
- **Nothing is said before the port secret.** No frame, no reason: a connection that has not presented it
  is closed, or timed out after five seconds. A wrong secret gets one code and one sentence. Connections
  waiting to present it are counted apart from scripts being served.
- **Only a value shaped like an API token is forwarded** (`ipc.LooksLikeAPIToken`), and only to the
  instance the port was turned on for, compared on every request with `ipc.SameInstance`.
- **A script's paths are `relay.ScriptTarget`'s**: the relay's rules with none of its exceptions. An
  exception added to the relay does not reach the port unless somebody adds it there.
- **The rate is charged last**, after every check that costs nothing, so a refused request spends none of
  a budget all scripts share.
- **A connection closed with bytes unread is reset.** Where a script is owed the reason, send the Close
  frame, half-close, and read what it is still writing, within bounds (`closeAfterReading`).
- **A request the port ended says it may have arrived.** So does a timeout. Never tell a script a write
  is safe to send again unless nothing was sent.
- **The port's file is removed before its connections are waited for**, never left by a clean stop, and
  cleaned at start. `Open` leaves a file it did not write alone: it may be a port still serving.
- **The port's control answers from one moment.** `status`, `enable` and `disable` each report under the
  control's lock; an open port is reported as it was opened, and an enabled one that is not open always
  says why. Lock order: the state file's lock, then the control's mutex. `status` takes only the mutex.
- **Not having read the sign-in yet is not being signed out** (`automation.ErrSignInPending`). Anything
  new that asks the session where it is signed in tells the two apart, or it sends somebody to
  `norite login` over a good sign-in.
- **A secret is never printed and never a flag.** The port secret goes into one program's environment
  (`run`) and nowhere else; the API token is read from `NORITE_API_TOKEN`. A token's value is printed
  once, by `token create`, or written to a new `0600` file by `--out`, claimed before the token is minted.
- **`messages.type` is the instance's.** `typeFor(actor)` on send, `GREATEST` on edit, no request field.
  It only rises. Anything new that writes a message passes its actor's type the same way, and anything
  that shows a message shows the tag: `ops.MessageTypeAutomation` in the client, the last word of the
  header in both front ends.
- **Testing the port**: `raw` in `automation_test.go` speaks frames and holds each to the contract;
  `r.silence` asserts nothing was said. `portFixture` in `daemonproc` boots a control on a temp state
  directory; `updateState` is the seam for a state write that fails. A manual pass uses a second server
  process on the same database as "another instance".

And on the daemon's lifecycle and its log, from M23:

- **Where the log is comes from `daemon/logfile`**, for the daemon and for every reader. Never from a
  service definition: the launchd plist passed the path once, and a daemon started by hand logged
  somewhere else. On macOS it is `~/Library/Logs`; elsewhere the state directory.
- **The log is a file anybody can write to.** The reader bounds a line, a read and a batch, opens without
  waiting and checks the handle is a regular file, and counts only names lumberjack writes as rotated
  copies. Whatever prints an entry cleans every piece of it; `--json` is one object per line through
  `output.WriteJSONLine`.
- **Nothing holds the log between reads.** Rotation is a rename, and Windows refuses to rename an open
  file. A follower knows its file by the identity of the handle it read, never by the path.
- **The daemon does not call `Setrlimit`.** The runtime has already raised the soft limit, and a call of
  the daemon's own would be inherited by the voice-worker. What bounds its handles is its caps
  (`ipc.MaxClients`, `ipc.MaxAutomationConns`, the port's `maxPending`), and
  `TestTheDaemonHoldsEveryCapUnderTheLowestDescriptorLimit` holds them to 256 descriptors. A new
  listener or a raised cap is a reason to run it.
- **A crash file is one run's.** Anything in `daemon.crash.log` at start means the run before crashed: it
  is set aside as `.1.log` and the log says so. Nothing compares dates.
- **A stop is asked of the daemon first** (`ipc.PathStop`), then of the service manager, by `stop`,
  `restart` and `uninstall`, and by `install.ps1` using the `norite` already installed, which is the
  running daemon's version. The answer is queued before the stop begins. Anything new that stops or
  replaces the daemon from outside it goes through `socketStop`. M24's updater is inside the daemon and
  ends its own run with the same cancellation.
- **`norite daemon status`: 0 means a daemon is running, however it was started.** It asks the service
  manager and the socket. A daemon started by hand is running and not installed, and anything that offers
  to install must treat it as running.
- **On Windows the daemon keeps its console, and since M24 the console has no window.** A console program is
  told about a logoff and a shutdown through the console, and Go turns each into the SIGTERM the daemon stops
  on. Letting go of the console (`FreeConsole`) was built and removed at M23: without one the daemon is killed
  where it stands at every logoff. The task runs it in `conhost.exe --headless`, which keeps the console and
  shows nothing, seen to stop it cleanly at a sign-out and a shutdown; the updater's successor gets a hidden
  console of its own. conhost exits 0 whatever its program did, which is why the updater watches the successor
  itself. `norite daemon install --show-console` keeps the window, for testing.
- **A daemon is running when something answered, never when a connection could not be made.** A dial
  that fails for any reason but "nothing is listening" says so as a problem and reports no daemon.
- **Every "it has not stopped" has waited.** `askToStop` waits for the process the daemon named, or for
  its socket to go quiet when it named none, before it says so.
- **What "yes" is lives in `prompt.Yes`**, for `prompt.Confirm` and for a question that is not one.
- **Nothing installs or starts a daemon unasked.** `norite login` offers when somebody is there to
  answer, and the default for installing is no. A failed offer never fails the login. `norite setup`
  (easier-setup) asks too, with yes as the default, because running it is asking to be set up.
- **A service of the account stops at its last logout on Linux.** `install` reports lingering and
  `--linger` asks for it, by numeric id. Never the default.
- **`network-online.target` does not exist in a user manager.** Nothing in a user unit orders itself
  after a system target.
- **A test of these commands replaces the socket as well as the service manager**: `answerStop`,
  `answerStatus`, and a `TestMain` that makes the real ones a panic. `logscmd`'s does the same for the
  log's path.
- **A manual pass that needs an init system, a reboot or a login session runs in a real VM, unprivileged,
  or on a machine the author names, and only after asking.** Never in a privileged container, a container
  whose command is an init system, or anything else that can reach the host's ttys, devices, cgroups or
  logind: one ended the author's whole desktop session at M23. Where no VM is to be had, the clause is
  reported as not walked.

And on the updater, from M24:

- **Nothing the listing says is believed until a signature says it too.** The bundle is verified offline
  against `daemon/internal/updater/trusted_root.json` and the identity for the candidate's own tag; then
  the archive's SHA-256; then three programs by exact name (the voice-worker since M28). Any failure fails closed and the version running
  stays. No flag, file or environment variable changes the root or the identity in a release build.
- **The trusted root ages.** `just trusted-root` regenerates it through TUF, and CI fails when the
  committed copy is behind Sigstore's, like govulncheck, on a PR that changed nothing. Read its diff: it
  decides whose signature the daemon believes.
- **A candidate passes four filters**: the channel, higher SemVer precedence (`gatewayproto`), the
  instance's own `gatewayproto.Check`, and not rolled back from here. Signed in to an instance not yet
  heard from, nothing is chosen.
- **Only a receipted install writes a binary** (`daemon/installreceipt`), and it is `auto` by default on
  Linux and Windows. Any other install checks and says so. macOS checks and does not apply.
- **The record is the updater's own** (`<state>/update/state.json`): the mode, the channel, a version on
  trial, versions rolled back from. Not `config.toml`, which the daemon interprets for nobody (M21). What
  it keeps of a host's words is cut short before it is written; a record that cannot be read is off and
  never written over.
- **A version is on trial for ten minutes of being up.** Two unconfirmed starts, or the previous run's
  crash file, put the previous pair back and mark the version bad. A clean stop gives its start back, so
  reboots inside a trial count against nothing. Nothing is installed over a trial.
- **On Unix the daemon replaces itself (`exec`), keeping its PID; on Windows it starts its successor,
  watches it for twenty seconds and exits 0.** The successor runs outside the task until the next logon,
  and `daemon status` says so rather than "started by hand".
- **`norite_testrelease`** is the one way a daemon believes another signer, for the end-to-end test and a
  manual pass; a test holds a release build to containing none of it. Never ship a build with it.
- **Testing the updater**: `newWorld` in `updater_test.go` serves a listing and a Linux archive, so a test
  that sets `GOOS` to Windows stages nothing — assert the decision, not an install. A manual pass on
  Windows runs in a VM, unprivileged, with SSH on loopback; M23's rule for a pass with an init system.

And on voice input, from M25 (ADR 0034):

- **No attach client opens the microphone.** The worker does, and the outcome reaches the clients as call
  state from the daemon. A client explains a refusal and names the setting; it never asks for the device
  to trigger a prompt.
- **On macOS the daemon is the identity.** The worker's use is charged to it, so the worker never
  disclaims its parent. The worker asks AVFoundation for the outcome; samples arriving prove nothing.
- **The daemon stays cgo-free, and push-to-talk does not change that.** Every mechanism is pure Go. On
  macOS, Carbon needs the main thread's run loop, so the daemon's `main` gives it that thread.
- **A global key is registered at join and released at leave**, never held all day, and never before a
  session exists. Failing to register is call state, not a failed call.
- **A Linux app id needs an installed `.desktop` file.** `install.sh` owns it, and uninstall removes it.
- **A pass that captures audio checks its wiring.** `pw-link -l` before and after every capture in a VM,
  because a virtual source's name is a request PipeWire may not honor.

And on how the microphone is let through, from M35 (ADR 0034 §2–§5):

- **The gate is the worker's (`session/gate.go`) and the key the daemon's (`daemon/internal/hotkey`).** Only
  the mode and whether the key is down cross the pipe (`OpInput`, op 16). The key never lifts a mute.
- **A shut gate encodes nothing, and every frame still goes through the DSP**, which stays converged. With no
  chain the gate is open, as M29 sent every frame; a chain's first `warmFrames` neither open nor hold it.
  A change to its numbers is read against the latency budget and M31's silent-caller test.
- **A `Binder` never waits.** `Bind` returns at once and reports from a goroutine of its own, and a key that
  could not be had is call state. There is one binding per call, made and released by `Voice.rebind`, and a
  report from a binding since released (`bindGen`) reaches nothing.
- **A change of mode answers once the binding has said what became of the key**, or after `keyWithin`, when
  it still says it is being registered. Asking again for a key that could not be had tries it again.
- **On Linux the session is read from the user manager's environment**, never the daemon's own, which a
  daemon started before the login never had. The portal comes first, a shortcut already bound is taken from
  `ListShortcuts` since Plasma 6.3 opens Settings at every `BindShortcuts`, and X through XWayland is never
  used. Only the registry's `Error.Failed` means a missing `.desktop` file.
- **The app id `io.github.alexnex31.Norite` never changes after a release.** Its `.desktop` file is one more
  thing the package definitions restate.
- **On macOS the daemon's `main` gives its main thread to `hotkey.ServeMainThread`**, whose application loop
  starts at the first key wanted, inside a WindowServer session. **The LaunchAgent is `Interactive`** because
  the worker runs at its priority: under `Background` a busy Mac ended a call.
- **Testing:** `fakeBinder` in `input_test.go` plays a key, and `reportingBinder` one that answers a moment
  later. The X11 tests run an Xvfb of their own on a display picked free by path, lock and abstract name,
  never `-displayfd`, which took `:0` beside the author's XWayland. The portal's fake runs on a private
  D-Bus whose configuration names no service directory. A manual pass holds a key with QEMU's `sendkey`,
  which delivers one with a hold time about 4 s late.

