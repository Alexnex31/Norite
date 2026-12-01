# `cli/` — conventions

Claude Code loads this file when a session works under `cli/`, on top of the repository's `CLAUDE.md`, whose
rules, lessons and git workflow apply here as everywhere. Its blocks were moved verbatim from that file on
2026-12-01, one per milestone that settled them; each names its milestone, whose roadmap entry and commits
hold the reasoning.

**Kept elsewhere, and also about code here:** `daemonctl` and `norite daemon` (M3, M23), `norite login` and
the credential store (M7), `norite config` (M21), `norite automation` and `norite token` (M22) and `norite
update` (M24) in `daemon/CLAUDE.md`; the CLI halves of the OAuth loopback (M8) and the device-code fallback
(M9) in `backend/CLAUDE.md`; the wording of voice in `ops` and `norite voice` (M32 in `voiceworker/CLAUDE.md`;
M34, M36 and M37's `ops.VoiceShown` in `daemon/internal/voiceworker/CLAUDE.md`); the installers in `scripts/`
and the packages in the root `CLAUDE.md` and M20a below.

And on the CLI side, from M2:

- **Command tree** lives in `cli/internal/cliapp`, never in `cmd/app` — that keeps it constructible in a
  test without spawning a process, which is how help output and flag plumbing are covered. `cmd/app/main.go`
  owns process lifetime and nothing else. Mount a new command group by adding it to `New`'s `Commands`.
- **A mistyped command must exit non-zero.** urfave/cli's default prints help and returns nil, so the root
  `Action` explicitly errors on an unconsumed argument (with a "did you mean" via `cli.SuggestCommand`).
  Don't remove it — `norite instnace init && echo ok` printing "ok" is exactly the silent success a scriptable
  CLI must never produce.
- **Terminal output goes through `prompter.printf`/`println`**, not bare `fmt.Fprintf` — the ignored write
  error is justified once, in one place, rather than at every call site (and errcheck enforces this).
- **Anything interactive must degrade**: check `term.IsTerminal` and fail with an actionable message rather
  than blocking on input that will never arrive, or reading EOF and silently accepting every default.
  **Return `cli/internal/clierr`'s `ErrNoTerminal`** — wrapped, so the message can name the flag or
  environment variable that would have answered — and never a new sentinel of your own. `main` matches that
  one value and maps it to exit code 2, printed without the `norite: ` prefix that makes a usage problem
  read like a crash. Three packages declared their own before this was one value, `main` matched two of
  them by name, and `norite instance bootstrap` shipped exiting 1 with the prefix.
- **`main` adds the `norite: ` prefix, so a message must not carry one.** A `cli.Exit(...)` string that
  includes it prints as `norite: norite: …`. `cliapp`'s `TestUsageMessagesDoNotCarryThePrefixMainAdds`
  walks the tree and catches it.
- **Never echo a secret.** Passwords are read with `term.ReadPassword` and summaries print
  `url.URL.Redacted()`, never the raw DSN (rule 8 applies to the CLI too). Prefer an env-var source over a
  flag for any credential — a flag value is visible in the process list to every user on the machine.
- **Instance config**: TOML, discovery/precedence per `docs/architecture.md` §4 (**environment overrides
  file overrides default**). `contracts/instance-config.toml` is the source of truth listing every key: the
  backend tests that it loads, the CLI tests that the wizard writes nothing outside it. Adding a setting
  means touching that file, `backend/internal/config` (struct field, `envVarFor`, `fileKeyFor`), the
  wizard's template, and `.env.example` — the tests fail if you miss one.
- **`main` owns exit codes, not urfave/cli.** `cliapp.New` sets a no-op `ExitErrHandler` because the
  library's default prints the error and calls `os.Exit` from *inside* `Run` — which would bypass
  `cmd/app/main.go` and make any command that reports through an exit code untestable. Commands still
  return `cli.Exit(msg, code)`; `main` unwraps the `cli.ExitCoder` and exits. Don't remove that handler.

And on the attach socket and the relayed verbs, from M20:

- **The token never crosses the socket.** An attach client names a method, a path and a body; the relay
  performs the call with the daemon's token and returns the status and body. Nothing in `daemon/ipc` has a
  field that could carry a token, and IDENTIFY is decoded strictly.
- **A field added to any frame on the socket is a MINOR change, never a PATCH one.** Frames are decoded
  strictly, and the version rule lets a PATCH-different daemon and client talk, so a field added in a patch
  release would be refused as malformed instead of answered with "restart the daemon". The version is read
  leniently first, so a MINOR mismatch always reports as one.
- **Frames are encoded with `ipc.Marshal`**, which does not HTML-escape: `json.Marshal` rewrites `<` `>` `&`
  as six-byte escapes inside a relayed body too, which let a hostile instance's answer outgrow the bounds.
- **The relay's reach is a decision per route.** It refuses `/auth/*`, `/instance/*` and
  `/users/@me/sessions`, with one exception since M22: `/auth/tokens` and `/auth/tokens/{id}`, two exact
  shapes, so a first-party client can mint the tokens scripts use (ledger). `TestEveryContractPathIsDecided`
  fails on any path in `openapi.yaml` without an explicit relay-or-refuse entry. A new route gets one in the
  same commit.
- **The fan-out never waits on a client.** Queuing is non-blocking and bounded in frames and bytes; a full
  queue drops the client with 4012. The fan-out runs on the gateway connection's read loop, so a blocking
  write there stops the daemon reading the gateway. The payload is encoded once and shared.
- **A watching client is closed with resync (4100)** whenever the state it was built from is cleared: a
  fresh session, its READY, the sign-in ending. A client that asked for no events is left alone.
- **A verb is ids in, a typed result out.** Ids are digits, checked before anything is attached to. The
  result is a view of the verb's own, filled field by field from `backend/apicontract`'s types, rendered
  by `output.Render` as text or JSON from one value — the shape M48 extends. Its schema goes in
  `contracts/cli-json/` in the same commit (rule 15), and a verb returning no object prints `done`.
- **Every relayed outcome's exit code is decided in `daemonclient.Call`**, never in a verb (since M22 its
  non-2xx half is `daemonclient.Refusal`, which `norite automation request` shares): 4xx is 4,
  except 401 and 429, which are 3 like a stopped daemon, a signed-out one or an unreachable instance; 5xx
  is 1; a 2xx without the body it owed is an error, never an empty object reported as success. Every call
  and every attach is bounded, so a hung daemon is exit 3, not a hang. Usage errors are `clierr.Usage`,
  exit 2, and so is every flag urfave/cli refuses, through the `OnUsageError` the tree walk sets. 2 and 4
  print without the `norite: ` prefix.
- **A verb attaches on its first request**, after every flag check and confirmation, so a usage error is
  exit 2 on a machine with no daemon running.
- **Destructive verbs go through `confirm`** (since M21 a wrapper over `cli/internal/prompt`): `--yes`
  answers it, the question goes to stderr, and with no terminal and no `--yes` it is `ErrNoTerminal`
  naming the flag.
- **Text output passes every instance value through `termsafe`**, ids included; `--json` goes through
  `output.WriteJSON`, which escapes what `termsafe.Block` would remove and is lossless to a parser. Never
  `json.Marshal` straight to stdout.
- **Testing a verb**: add a case to `verbCases`, which `TestEveryVerbHasACase` holds to the tree. The fake
  daemon validates the request and your scripted answer against `openapi.yaml`, so a fixture missing a field
  the instance always sends fails, and the output is validated against its `contracts/cli-json/`
  definition.

And on guild invites and the first client, from M20a:

- **An invite code travels in a body, never a path**, on all three routes that take one (ADR 0029's reasoning:
  a path is in every log line). Unknown, malformed, expired, revoked and used up are one 404. Codes are M10's
  format, from `auth.NewInviteCode`. **Joining is a person's act, never a token's**: redemption takes
  `RequireUserActor`, as an ownership transfer does, since a delegated credential choosing its owner's company
  is an escalation. A token may still create invites.
- **Redemption's order is the lock order**: the account's slot-4 advisory lock, the guild `FOR SHARE`,
  then membership, the joined ceiling and a single-statement spend with every guard in its `WHERE`. A
  member redeeming again spends nothing and writes nothing. Anything new that locks a guild and an invite
  takes the guild first.
- **A rejoin is a clean slate.** `RemoveMember` deletes the departing member's overwrites, so
  leave-and-rejoin sheds a member-tier deny; accepted and carried to M74, with guild bans, in the ledger.
- **A new client action goes through `cli/internal/ops`**, which the verbs use too: the request's shape,
  the instance's bounds and every outcome's exit code exist once. `ops` checks every id it puts into a path,
  whoever supplied it, because the client's ids come from the instance.
- **What the client holds is bounded against the instance**: `maxHomeGuilds`, `maxHomeRows`, and `hold()`
  for a message. Anything new it keeps from an event or a listing gets a bound a correct instance never
  reaches.
- **A sign-in that ends clears the screen.** A sign-out or a different account drops home and the pane,
  draft included (`Model.forget`); a resync rereads the open channel rather than merging into it. The daemon
  forgets on a sign-in's end, and a client that kept drawing would undo it where it matters.
- **An answer names what asked for it.** Every command's result carries the attachment's generation, and a
  send's answer carries its pane, so an answer arriving after the thing it answers has gone is dropped.
- **Draw the tail.** A frame lays out only the newest messages that fill it (`paneModel.tail`); anything
  that needs the whole layout per keystroke is the 59 ms this replaced.
- **A root-only flag is `Local: true`.** urfave/cli v3 hands a root flag to every subcommand, which then
  accepts it and does nothing.
- **Testing the client**: drive `Update` and `View` at a fixed size with the harness in `tui_test.go`
  (teatest has never been tagged), against `daemontest`'s contract-checked fake; play a hostile instance
  with `bounds_test.go`'s stub, which the fake cannot be, since it holds every answer to the contract.
- **The installers in `scripts/` restate what a release publishes**: the archive names, `checksums.txt`,
  and the cosign identity pinned to `release.yml` at the tag. A change to any of those in
  `.goreleaser.yaml` changes `install.sh` and `install.ps1` in the same commit. `install-server.sh` gets its
  programs through `install.sh`, so downloading and checking exist once. Test them against `dist/` served
  over HTTP with `NORITE_RELEASE_BASE_URL`, and **never run `install-server.sh` in a test without `--dir`
  and `--bin-dir`**: its defaults are a real instance and a real `~/.local/bin`, and a run without them
  once registered a second server on a live one's port.
- **A release is proved by `just release-dry-run`** before a tag. Builds run with `GOWORK=off`, there is no
  `go work sync` hook, and the release footer, which carries the `cosign verify-blob` command pinned to
  `release.yml` at the tag, is configuration.

And on the first run, from the `easier-setup` branch:

- **The first run is `norite setup`**, in `cli/internal/login` beside the commands it runs: register, login,
  the daemon, then the invite's guild, with the daemon first when a sign-in is already stored, since it is
  what can say whether the instance still takes it. It calls those flows rather than copies of them, and a
  step already done is said and skipped, a guild by the list of the account's guilds (`ops.InGuild`), since
  redeeming again answers as a first join does. `install.sh` and `install.ps1` run it for their account step
  when there is a terminal to ask on, which `install.ps1` asks of the console and never of
  `[Environment]::UserInteractive`, false over SSH; and a package's note names it. A new first-run question
  goes in it, never back into a script.
- **An invite link is the instance's address, `/join`, and the guild invite code after `#`.** The code is
  a fragment because a browser never sends one, so a link opened in a browser keeps it out of every log.
  `norite invite create` and `list` print it, on the instance that answered (`Response.instance_url`,
  `daemonclient.CallFrom`), never READY's, which names none while the daemon starts; one naming this
  machine alone is printed with a warning.
- **A link is read in one place, `ops.ParseInvite`**, which refuses whatever a link does not need: a
  query, a path not ending at `/join`, a dot segment, a username, and before the `#` any character an
  address is not written with (`linkChar`), since its instance is printed back unquoted in commands to
  paste and `url.Parse` takes `$(…)` in a host. Its instance goes through `ParseInstanceURL`.
- **A code is sent only to the instance its link names, and the daemon checks it.** The request names the
  instance (`ipc.Request.instance_url`, sent by `ipc.Client.DoFor`, which `daemonclient.CallFor` calls for
  `PreviewInvite`, `JoinInvite` and `RevokeInvite`), and the relay compares it with the credential it is
  about to send, after waiting for a daemon still starting, answering `other_instance` with nothing sent
  when they differ. The instance is a parameter, never a value on the context: a connection that cannot
  carry it has no `DoFor`, and `CallFor` refuses it with nothing sent (`ErrCannotNameInstance`), where a
  context dropped on the way would lose it silently. A client checking against READY refused good links
  while the daemon started and could not see a sign-in that changed after it. A bare code in `setup` names
  the instance set up for. Instances are compared by `ipc.SameInstance`, the one comparison, which the
  automation port uses too: scheme, host without case or a final dot, the port a connection uses (`:443`
  is none), and path.
- **Both new frame fields are MINOR changes (M20), and the answer's is on every relayed answer**, so a
  client a PATCH behind fails every request against a daemon carrying it. The release carrying them is
  `v0.2.0`, and until it no PATCH is cut from `main`: one comes from a branch off the last tag (ADR 0033
  §3). **Until `v0.2.0` exists, the installers' account step fails**: they install the newest release,
  which has no `norite setup`. Accepted by the author rather than worked around; the alpha guides are
  written for `v0.2.0`, which the author cuts as Phase E ends, and say nothing of the gap.
- **A link's instance is confirmed before anything is sent there**, since it decides where a password
  goes. Signing a machine in to another instance than the one stored is asked, default no. A link that
  writes the stored instance, or `--instance`, another way (a final dot, `:443`) is that instance, and
  `setup` then uses the stored or typed spelling: the comparison that skips the question, or accepts the
  pair, is no reason to send a password to an address nobody typed.
- **A guild invite never creates an account on an `invite` instance.** The two codes stay apart, and
  `setup` asks for the instance's when the instance asks for one or refuses the one given
  (`invite_required`, `invite_invalid`).
- **A sign-in straight after registering waits for Enter.** One refused on an unconfirmed account mails a
  new link and spends the one registration sent (M10), so trying at once kills the link the person is
  about to open. After a refusal the account exists, so the way on is `norite login`, never `setup` again.
- **A stored record is not a sign-in the instance accepts.** `setup` asks the daemon, by a relayed
  `GET /users/@me` naming the instance: a 2xx carrying the record's own account id is accepted, a 401 or a
  daemon signed out for a moment (`settle`) refused, and anything else, a 503, a 429, a proxy's 502, a
  portal's 200 the relay dropped as not JSON, another account, or a record naming no account id, which a
  sign-in whose own `/users/@me` failed writes, says nothing, and joins nothing. With no daemon to ask it
  claims nothing either way. Where the join goes is the socket's answer, never the service manager's. The
  join waits on one attachment, asking again while the daemon answers signed out, signed in elsewhere or
  without a session from the instance yet, and while the instance answers anything but the account or a
  401; anything else, or the wait running out, leaves the join for later with the command to run. With
  `--no-daemon` the socket is asked once. **A sign-in the instance refuses reaches the client as signed
  out**, not as a 401: the relay renews on a 401 and answers a renewal refused that way, which is also a
  daemon that has not read a sign-in stored a moment ago. So `standing` asks again for a moment before it
  signs in again, and the wait's message names both causes, and no length of time, since a probe may
  outlast the deadline. A command to join later is the invite as checked (`ops.Invite.Canonical`), a bare
  code as a link to the instance set up for, never the bytes typed.
- **A command to paste quotes what came from a person or a link** with `output.ShellWord`, POSIX quoting
  and on Windows PowerShell's: `norite setup`, `norite register`, `norite instance bootstrap` and
  `norite invite show`, which rebuilds the link it was given from the link's instance and the code the
  instance issues, so a link keeps its instance, and nothing typed is repeated through termsafe. The
  installers quote the link they were given the same way, and refuse one holding what termsafe removes,
  since quoting keeps a link from the shell and not from the terminal. Pasted into Windows PowerShell 5.1
  at the manual pass, every word read back as quoted; 5.1 passes a program a `"` inside a word, or a `\`
  ending one that holds a space, wrongly, which only an email's quoted local part can hold.
- **`GET /join` reads nothing from the request.** It says how to install and run `norite setup`, names the
  instance by `public_base_url` alone, and is mounted unconditionally, with HEAD and `/join/` beside it.
  Its installer commands pin the instance's own release (`releaseTag(meta.Version)`), and fetch the
  scripts at its tag: the newest release is otherwise what they install, before 1.0 an instance refuses
  another MINOR, and a later script on `main` may expect archives the release lacks. Every page shares
  `httpx.PageStyle`.
- **A code the instance would not issue is refused, in `ops`** (`IssuedCode`, `ErrNotAnIssuedCode`):
  `CreateInvite` and `PreviewInvite` refuse the answer, and `ListInvites` leaves the row out and counts it,
  which `invite list` says beside the rows, or on stderr with `--json`, so one bad row hides no good one.
  Sixteen letters of its alphabet, which `openapi.yaml`'s `GuildInvite.code` pattern states and a test on each
  side holds the CLI's copy and the backend's codes to, the two modules being unable to import each other. **A
  link is returned only when `ParseInvite` reads it back** as its instance and its code (`ops.InviteLink`),
  written as it read the instance back, so an instance whose path no link holds gets `link: null`.
- **`ParseInstanceURL` refuses a percent-encoded path, a query and a fragment.** It rebuilt the instance
  from the decoded path, so a `%3F` came back a query: requests went to the path before it, and
  `SameInstance` called the two one instance. A query or a fragment was dropped without a word, so a link
  pasted for an address became an instance at `/join`. A record written before holds the decoded `?` or
  `#`, and `Validate` refuses it when it is next read: the M7 rule for a value that also bounds something.
- **Testing setup**: `setupInstance` in `setup_test.go` registers and signs in over loopback, and its
  `Connect` attaches to `daemontest`'s daemon, which `SignInFrom` makes answer each request as signed in to
  whatever the store holds then, as the real daemon is a moment after a sign-in, checking a named instance
  as the relay does, bound included (`ipc.CheckInstanceURL`, which both ask). `AsOlderDaemon` answers
  without naming the instance, one of the two ways to `link: null`, the other an instance whose address no
  link holds. An answer the contract forbids,
  which the fake refuses to script, is played by a `Caller` of the test's own (`answering` in
  `invite_test.go`). The package's `TestMain` clears `NORITE_INSTANCE` and `NORITE_PASSWORD`.

