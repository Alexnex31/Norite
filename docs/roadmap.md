# Milestone roadmap

The authoritative, dependency-ordered build sequence: `M0` through `M125`, plus suffixed insertions
(`M11a`, `M20a`, …), phase-grouped. This file is the single source of truth for milestone numbering, scope,
and "done when" criteria — `docs/architecture.md` §13 points here rather than restating it, so a milestone
only ever needs editing in one place.

Read it alongside `docs/architecture.md` (what the system *is*) and `docs/adr/` (why the contested
decisions went the way they did). Completion status lives in `CLAUDE.md` and `README.md`, not here: this
file describes the plan, not the progress.

---

**Numbering, and why some milestones carry a letter.** `M<N>a` means "inserted after `M<N>`", and it exists
so a milestone can be added at its dependency position without renumbering everything below it. The
alternative was renumbering, and the cost is not the roadmap: `M18`, `M43`, `M72`, `M101` and two dozen
others are referenced by number throughout `CLAUDE.md`, `docs/architecture.md`, the ADRs and a good
many code comments, and the tags `m0`–`m11` would go on meaning what they meant regardless — so renumbering
buys a clean sequence and pays for it with two schemes that disagree. A suffixed milestone is an ordinary
milestone in every other respect: same scope discipline, same "done when", same place in the dependency
order. Letters run `a`, `b`, `c` in insertion order after the same number.

**Releases.** Norite follows Semantic Versioning 2.0.0, with tags `vMAJOR.MINOR.PATCH` and always three
numeric components. **`v0.1.0-alpha` is cut when M20a is done**, the first milestone a person can use.
**`v0.1.0` is cut at the end of Phase D**, and **each later sequential feature phase ends with a MINOR
bump**: Phase E → `v0.2.0` and so on, through Phase O → `v0.12.0`. Phase P, and M124–M125 alongside it, move
no version; their work ships inside whatever version is current.

Between those points:
- PATCH releases may be cut at any time.
- An alpha, beta or rc of the next version is the author's option at any milestone, and never a schedule
  this file assigns.

**The version stays `0.x` until every milestone is done, however large a breaking change is**, and while
MAJOR is 0 any MINOR may be incompatible with the one before it. When the last milestone is done, a
`1.0.0` pre-release stage (`v1.0.0-rc.N`, optionally preceded by `v1.0.0-beta.N`) carries the full review
and test. **`v1.0.0` follows that stage and means one thing: the planned scope exists.** This is what
`architecture.md`'s "no scope described in this document is removable" means in practice: the sequence is
the plan, the `0.x` releases are how it gets exercised on the way, and `1.0.0` waits for all of it.

**Self-hosting is open from the first release, with no support or stability commitment before `1.0.0`.**
Testers are not gated. **The public flagship stays closed to non-developer accounts** until the feature set
is well advanced and the Phase P deployment track is ready. See ADR 0033.

**Milestone tags are not versions.** `m<N>` marks a completed milestone and stays; release automation fires
only on `v*`.

**Packages** ([ADR 0035](adr/0035-package-managers.md)). From v0.1.1, every release that is not a
pre-release also reaches the project's own APT, RPM and pacman repositories, the AUR, a Homebrew tap,
winget, a Scoop bucket, and nixpkgs by pull request. Flatpak is M78a and Snap M78b. **A distribution's
own repository** (Arch `extra`, homebrew-core, Debian, Ubuntu, Fedora) gets a suffixed milestone when its
condition holds, and not before: an adopter or sponsor in that project, and for a distribution that freezes
versions, a handshake that tolerates an older MINOR, which ADR 0033 gives MAJOR ≥ 1. ADR 0035 states each
condition.

**The first run** (the `easier-setup` branch, after M30, not a milestone). `norite setup` takes a machine from
a fresh install to a guild, and the installers run it; an invite link (`https://…/join#CODE`) names its
instance, so it is all a newcomer is sent, and `GET /join` answers it in a browser. The command tree's half
of first run is therefore built; screen `5a` (M55) draws it in the client, and `5b`'s box (M57) takes a link.

Read as a long-term, dependency-ordered critical path, not a near-term v1 promise — the accumulated scope
(custom SFU, custom crypto, native GUI, plugin sandbox, a Kubernetes deployment) is realistically multi-year
work. Every milestone is scoped to one coherent deliverable, states what it depends on when that is not simply
"the previous milestone," and ends with a concrete, checkable "done when" condition. Milestones are numbered
continuously across the whole roadmap; Phase headers are for orientation only, not separate tracks, except
Phase P (the Kubernetes deployment track), which is explicitly parallel — see the dependency notes at the end
of this section.

#### Phase A — Foundation

- **M0 — Monorepo scaffolding**: create the directory layout (`backend/`, `cli/`, `gui/`, `daemon/`,
  `internal/voice`, `contracts/`, `docker/`), Go module setup, CI skeleton (lint, build, and test jobs, no
  content yet), and a `goreleaser` config skeleton (build/package multiple binaries, no signing wired in
  yet). Done when: a `just dev`-equivalent boots an empty backend, and CI runs green on an empty test suite.
- **M1 — Backend skeleton**: `chi` router, `sqlc` plus `pgx` wiring, Postgres connection pooling (sized per
  `architecture.md` §11's "Database connection management" guidance), `golang-migrate` wiring (an empty
  initial migration) that auto-runs on startup guarded by a Postgres advisory lock and blocks `/healthz`
  until it completes (`architecture.md` §2), `zerolog` structured logging wired in, base `ulule/limiter`
  rate-limiting middleware (in-memory store, global `/64` IPv6 subnet grouping per `architecture.md` §11's
  "Rate limiting" paragraph), a `/healthz` endpoint. Done when: the backend binary starts, blocks on a
  pending migration until it completes, connects to Postgres, and `/healthz` returns 200; a burst of
  requests from one IPv6 `/64` block is throttled as a single source.
- **M2 — CLI skeleton and `norite instance init`, infrastructure config only**: the `norite` binary builds
  and runs on a `urfave/cli` v3 command tree, with `--json`/`--help` flag plumbing and shell completions
  wired once for every command that follows (`architecture.md` §4) — no functional client commands yet. On
  that foundation, the setup wizard: DB-connection, storage-backend (local disk vs. any S3-compatible service), ACME on/off
  (plus the LAN-only opt-out), and registration-gating prompts — plain sequential stdin/stdout prompts, not
  a full-screen TUI — writing a valid config file. **This milestone also decides and documents the instance
  config file's format, path, and precedence relative to the backend's `NORITE_*` environment variables**,
  writing the outcome into `architecture.md` §4; nothing before M2 fixes that choice. Explicitly does not
  include first-admin-account creation yet (no `users` table exists until M4) — that step is added at M10.
  Both quick-start and `--full` modes are stubbed now, fleshed out as later milestones add more prompts (the
  SMTP prompt at M5, the voice opt-out at M37, the public-matchmaking toggle at M66). Done when:
  `norite --help` lists the command tree, and running the wizard produces an instance config the backend
  actually loads.
- **M3 — Daemon lifecycle stub**: a daemon stub that installs itself as an OS-level service
  (systemd/launchd/ Windows task) but does nothing beyond starting and stopping cleanly, plus the `norite`
  subcommands that drive that install/start/stop. Depends on M2 for the CLI command tree those subcommands
  mount into. Done when: `norite` installs and starts a daemon that appears as a running OS service.

  Built as `norite daemon install | uninstall | start | stop | restart | status` over a per-platform
  `Manager` (`cli/internal/daemonctl`), always installing a *user*-scoped service so no step needs
  elevation, plus the daemon's own startup/shutdown sequence: single-instance `flock`, `RLIMIT_NOFILE`
  raise, rotating log, clean signal-initiated stop that exits 0 so no service manager mistakes it for a
  crash. See `architecture.md` §3 for the settled details.

#### Phase B — Auth

- **M4 — Backend auth core**: `users` table, `argon2id` password hashing, JWT access-token issuance
  (`golang-jwt`, 15-minute TTL), refresh-token issuance/hashing/rotation scoped per `device_id` (rotating one
  device's token must never invalidate another device's refresh-token family), the `api_tokens` (scoped) table
  plus validation middleware. Done when: a REST call with a valid password can obtain an access-plus-refresh
  token pair, a scoped `api_tokens` row can authenticate a request restricted to its granted scope only, and
  rotating one device's refresh token leaves a second device's own token family valid.
- **M5 — Transactional email (SMTP) and password reset**: `norite instance init` gains the SMTP prompt
  (skipped by default in quick-start, prompted explicitly in `--full`), the `password_reset_tokens` table, and
  reset-request/confirm endpoints with anti-enumeration and rate-limiting, using `wneessen/go-mail` for
  sending. Email sending is asynchronous/backgrounded, never synchronous in the request path. Depends on M4
  (the `users` table). Done when: a password reset completes end-to-end via a real SMTP relay; a reset request
  for a non-existent email returns a response identical to one for a real email; and email sending never
  blocks the HTTP response even against a deliberately slow SMTP relay in a test.
- **M6 — OAuth backend flow**: `golang.org/x/oauth2` wiring for Google and GitHub, an account-linking table,
  callback handling. Done when: completing a Google or GitHub OAuth flow against the backend issues a valid
  token pair.
- **M7 — CLI `norite login`, password plus keychain**: a direct in-terminal password prompt, storing the
  resulting tokens via `zalando/go-keyring` — and, where the machine has no keyring at all, in a `0600` file
  in the daemon's `0700` per-user state directory instead, since a headless Linux server has no Secret
  Service and that is precisely the kind of machine this CLI exists for
  ([ADR 0025](adr/0025-credential-storage-without-a-keyring.md)). Done when: `norite login` with a password
  succeeds, and the daemon can use the stored token on next launch without re-prompting.
- **M8 — CLI OAuth loopback flow**: the system-browser-plus-loopback-listener login. The client binds a
  local port, names it at `/authorize`, and the **instance's** callback returns the one-time exchange code
  there instead of rendering it. Requires a backend half M6 did not build — an optional `client_redirect_uri`
  validated by host, carried on the `oauth_states` row and across the sign-up form inside the signed
  continuation token (ADR 0027). What is registered with Google and GitHub is unchanged and stays the
  instance's own callback; the fixed primary port plus fallback list is a client-side convention, which is
  the correction ADR 0027 records. Done when: `norite login --provider` opens a browser, completes Google or
  GitHub OAuth, and stores the resulting token via the same keychain path as M7 — including for an account
  that does not exist yet, where the sign-up form still returns to the listener; if the primary port is
  occupied the CLI falls back to the next one and only fails with a clear "free this port and retry" error
  naming every port tried once the list is exhausted; and a declined consent is reported promptly rather
  than waited out. The listener mints a `flow_verifier` and passes its challenge to `/authorize`, exactly as
  any other client must (M6, ADR 0024) — that binding is what stops a crafted callback URL delivering
  somebody else's exchange code into a listener that would otherwise redeem it without the user doing
  anything at all, and it is also what makes validating the return URI by host alone sufficient.
- **M9 — CLI headless device-code fallback**: done (tag `m9`). The `device_codes` table, the
  server-rendered verification page at `/device`, and CLI headless-context detection plus polling logic.
  Depends on M6 (OAuth) and M8 (loopback, to detect when to fall back from it).

  **`--no-browser` is not the trigger, and this is the correction M8 forces.** That flag means "do not
  launch anything, print the URL, keep listening", which is a working flow for SSH with a forwarded port
  and is what M8 ships; overloading it to mean "use a device code instead" would give one flag two
  incompatible behaviours. The device code is what a machine with **no browser reachable at all** falls
  back to — detected, not asked for — which is the case M8 currently fails fast on. This refines ADR 0011,
  which named `--no-browser` as the trigger before either flow existed. Give the deliberate choice its own
  flag if one is wanted — it is `--device-code`. Done when: a login on a host with no browser displays a
  code instead of binding a listener, and completing it on a separate device with a browser finishes the
  login on the original CLI session.

  **The verification page offers providers, not only a password**, and that is the scope call worth
  recording. `norite login` already does headless password sign-in, so a password-only page would add
  almost nothing — while an account that signs in only with Google or GitHub had no way onto a server at
  all, since M8's listener binds `127.0.0.1` and the phone completing the flow cannot reach it. Decisions
  in ADR 0028, including why approval is a separate explicit step, why the user code is the one
  credential-shaped value stored in plaintext, and why the poll is a POST where §2 sketched a GET.
- **M10 — `norite instance init` finish, and registration hardening**: adds the first-admin-account-creation
  step (now that M4 exists) and wires up instance-level registration gating (the `instance_invites` table
  plus enforcement at registration). Depends on M2 and M4.

  **Also closes the two registration gaps M6 surfaced and could not fix from where it sat**, both of which
  come down to this instance having no way to verify an address itself — `users.email_verified_at` has
  existed since M4 and only the OAuth path ever sets it:

  - *Registration is an account-existence oracle.* `POST /auth/register` answers 409 "that email is already
    registered", so anyone can probe any address. That is the whole reason M6 had to merge its two
    unverified-address refusals into one message (ADR 0024) — an OAuth-side fix would have closed the
    smaller hole while this one stayed open. The answer is the same shape M5 already uses for reset: accept
    the registration identically either way, send mail that differs (a verification link, or a "someone
    tried to register with your address; you already have an account" notice), and let the account become
    usable only once the link is followed. Anti-enumeration then holds across register, reset *and* OAuth
    rather than two of the three.
  - *An address a provider will not vouch for is refused outright.* M6 has no alternative, since it cannot
    verify anything itself. GitHub in particular lets an account hold entirely unverified addresses, so
    those users cannot sign in at all today. With verification here, the refusal becomes a detour: create
    the account against our own verification instead of the provider's, and the linking rule (ADR 0024) is
    satisfied by evidence we gathered rather than evidence we were denied.

  Depends on M5 for the mail queue. Done when: a fresh instance can only be bootstrapped via the wizard,
  ending with one working admin account; normal registration requires a valid instance invite code if
  gating is on; **registering an address that already has an account is indistinguishable, in status, body
  and timing, from registering a new one**; an account created by password cannot sign in until its address
  is verified; and a provider identity whose address is unverified completes through this instance's own
  verification rather than being refused.

  **Done** (tag `m10`). Decisions in ADR 0029. First-administrator creation landed as a sibling command,
  `norite instance bootstrap`, rather than a step inside the wizard — when `init` finishes there is no
  running server to create an account on. It is authorized by an **operator token**: an unsubjected JWT
  signed with the instance's own key, which makes filesystem access to `instance.toml` the authority, so
  there is no window in which whoever reaches a fresh instance first becomes its administrator.
  `instance_admins` therefore lands here rather than at M71, which keeps grant/revoke and the last-admin
  rail.

  Two limitations are accepted and recorded rather than hidden: an instance with **no SMTP relay** creates
  accounts already verified, so the enumeration hole stays open there (it cannot verify an address by any
  route); and an **invite-only instance is password-registration-only**, there being nowhere to carry a
  code through a provider redirect.
- **M11 — Session revocation primitive**: the general-purpose "revoke all sessions/tokens for account X"
  mechanism (force-close live gateway connections, revoke refresh plus scoped tokens), exposed now as a
  self-service "log out all other devices" account-security feature. Ban-triggered use of this same
  primitive comes later at M72, once Instance Admin exists — the primitive itself is built now.

  **The single-token form turned out to exist already**, and this entry used to ask M11 to build it. `POST
  /auth/logout` has revoked exactly the session a presented refresh token belongs to since M4. What M11
  actually adds is `DELETE /users/@me/sessions/{id}`, which revokes a whole *device family* rather than one
  rotating record — a different operation, and the one a person listing their devices is asking for.

  So M7's dropped-token case needed no backend work at all: when a `norite login` lands while the daemon is
  mid-refresh, the daemon discards the pair it just obtained and that token stayed live for its full TTL
  with nobody holding it. It hands it back here, with the client it already has. The comment in
  `daemon/internal/daemonproc/session.go` that said this needed M19's gateway connection was wrong on both
  counts, and this paragraph repeated it.

  **Also make the sessions table sweepable.** Nothing had ever deleted from it: every refresh inserts a
  successor and revokes its predecessor, so it grows with traffic rather than sign-ins, and `RunSweeper`
  did not know it existed. Migration `000012` measures what that costs — see the migration, particularly
  the unindexed self-referencing FK, which spent four hundred times as long in its trigger as the delete it
  was guarding.

  Done when: a user can see the devices signed in to their account and sign out all the others from one
  action, previously-issued refresh tokens immediately stop working, one device can be signed out without
  disturbing the rest, and expired sessions are swept.

  **Done** (tag `m11`). Decisions in ADR 0030. `auth.revokeEverything` is the primitive, and it carries its
  two unbuilt steps — M18's connection close, M101's E2E trust — as named gaps inside the function rather
  than as interfaces nothing implements, so each is a line added in one place. A session is a *device* to a
  person and a rotating row to the schema, which is the decision every endpoint here follows from.

- **M11a — Two-factor authentication**: TOTP enrollment and verification (RFC 6238), single-use recovery
  codes, and the second factor wired into every path that establishes a session — `POST /auth/login`, the
  OAuth exchange, and the device-code approval page. Depends on M11: changing or disabling a factor must
  revoke sessions through the primitive rather than through a second cleanup path (rule 17).

  **Placed here rather than later, and the reason is not that it is urgent.** There are no users to protect
  yet. It is that the five paths a second factor has to be threaded through — login, refresh, device-code
  approval, OAuth linking, password reset — took M4 through M11 to get right, and each carries an
  anti-enumeration property a factor prompt can undo without anyone noticing. A prompt that appears only
  for accounts that exist is a new oracle on top of the one M10 spent a milestone closing; a factor step
  that skips `verifyCredentials` re-opens the unverified-account gate the same way the device page nearly
  did. Building it against code that is still the newest in the repository is the cheap version of this
  milestone. Building it at M100 is the expensive one.

  **What makes it more than a checkbox is ADR 0014.** Device linking is authorized by the primary device,
  and the primary device is reached by signing in — so an account takeover carries the E2E device-trust
  chain with it, and E2E is the one feature in this plan whose whole promise is that the operator cannot
  read the messages. `architecture.md` §17 already accepts that E2E's risk is compounding rather than
  additive across two custom protocol surfaces; the factor model underneath is the third input to that
  compounding, and until now it was "a password, or a provider's word".

  **Must precede M71 (Instance Admin tier) and M100 (E2E device linking)** — see the dependency notes. An
  Instance Admin can ban platform-wide, resolve reports, and read whisper content attached to a report;
  that authority reachable with one factor is the gap worth closing before the tier exists rather than
  after.

  TOTP plus recovery codes rather than WebAuthn: it is the smallest thing that changes the picture, it
  works on the headless and SSH-administered machines this CLI is built for, and it needs no browser — a
  passkey flow needs one, which is the same constraint that produced M9's device-code fallback. WebAuthn
  is a later addition on top, not a replacement, and nothing here forecloses it.

  Recovery codes are stored as hashes, like every other credential in this package, and are the one path
  that must work when the authenticator is lost. Enrollment, disabling, and regenerating codes are all
  session-state changes, so they sit behind `RequireLiveSession` with the endpoints M11 put there.

  Done when: an account with TOTP enabled cannot complete a password login, an OAuth exchange, or a
  device-code approval without a valid code; a recovery code works exactly once; disabling the factor
  revokes every other session through `revokeEverything`; and **every way a login can fail answers
  identically** whether or not the account has a factor.

  **That last clause is a correction.** It originally read "the timing and response shape of a login
  against a 2FA-enabled account are indistinguishable from one against an account without it", which is
  unachievable as written — one returns a token pair and the other returns a challenge, and that difference
  *is* the feature. The property that is both achievable and the one worth having is the one above: the
  factor is asked about strictly after `verifyCredentials` succeeds, so every failure path is byte-identical
  to an instance with no second factor anywhere. Whether an account has one is observable only to somebody
  who already holds its password, which is not a disclosure worth defending against.

  **Done** (tag `m11a`). Decisions in ADR 0031. The enforcement is a type rather than a check:
  `factorProof` is constructible only through `factorSatisfied` and `proveFactor`, and the two functions
  that finish an authentication both require one — `startSession` and `issueDeviceApprovalToken`. Adding
  the parameter is what located the OAuth exchange and the device page; the compiler found them, not a
  reviewer.

  **Two limits on that guarantee, stated because "cannot forget" is the kind of claim that decays.** The
  type is package-scoped, not file-scoped, so any file in `internal/auth` can write the literal — what the
  unexported fields buy is that nothing *outside* the package can, and that every construction is greppable
  by type name. And `startSession` is not the only way a session is minted: `RedeemDeviceCode` and
  `Refresh` both reach `writeSession`/`issuePair` directly, neither of which takes a proof. Both are
  deliberate (the first has nobody at the terminal, the second rotates a session that was already
  established), but a fourth sign-in path copying either shape would compile with no factor question asked.
  The guarantee is "callers of the two gated functions cannot forget", not "session minting cannot forget".

  `RedeemDeviceCode` is ungated because the waiting client has nobody at it; the device flow's factor is
  proved in the browser and enforced where the approval token is minted.

  **The client half is built too, and nearly was not.** The first cut of this milestone was backend-only:
  `apiclient.Do` treated every 2xx as success, so `norite login` decoded the challenge into an empty token
  pair and reported `the instance returned an incomplete token pair` — "this is not a Norite API", blaming
  the instance for the client's missing step. A review found it, and it was built rather than deferred,
  because a milestone that makes the primary client unusable for anyone who takes its advice is not done.
  `apiclient.DoStatus` exposes the status the contract makes load-bearing; the prompt sits once in `Run`
  rather than once per flow; and there is no environment variable for the code, `--device-code` being the
  answer for a machine with nobody at it.

#### Phase C — Guild/channel/permission core

- **M12 — Guilds/channels/roles schema plus CRUD**: the core guild/channel/role tables and REST endpoints.
  `oapi-codegen` against `openapi.yaml` is wired up starting here — every REST endpoint from this point on is
  generated, not just documented.

  **This entry used to open by saying the contract does not generate, and that is no longer true.** The
  claim was that `openapi.yaml`'s 3.1 type unions (`type: [string, "null"]`) would make `oapi-codegen` v2
  warn that 3.1 is unimplemented and fail on the first one, so M12 would first have to choose between
  downgrading the document to 3.0.x with `nullable: true` and staying on 3.1 and waiting. Measured against
  `oapi-codegen` v2.8.0 the document generates in all four modes — `types`, `chi-server`, `client`, `spec`
  — with no warnings on stderr, and each of the **six** unions (not four; the original count was wrong too)
  comes out as a correct pointer. `ip_address` even keeps its missing `omitempty`, which is what its schema
  asks for. So there is no version decision to make and no blocker to clear: the project stays on 3.1 and
  M12 starts by wiring the generator up.

  Two things that were true and remain worth knowing. Nothing had noticed either way, because no milestone
  generates from the document yet — `cmd/server/contract_test.go` checks routes against the router rather
  than schemas, and `contract_payload_test.go` reads real responses for the two payload properties that
  were actually being got wrong rather than validating whole schemas. And the moment M12 generates, that
  gap closes on its own.

  **It took scope from M13 and M14, and both of their entries below are rewritten to say so.** Neither was
  visible from this entry when it was written; both are ordering problems that only appear once you try to
  satisfy rules 1 and 2 on the first guild-scoped mutation that exists.

  Rule 2 requires every guild-scoped mutation to write an audit entry in the mutation's transaction, and
  `audit_log_entries` was M14's. Reordering the two milestones was not available — the table references
  `guilds(id)` — so M12 creates it. The alternative was two milestones during which rule 2 was false,
  followed by a retrofit across every handler written in between.

  Rule 1 requires resolution through `roles.Resolve`, which was M13's. Four of ADR 0008's six layers have
  data at M12 and the fifth reads a table M12 creates, so a `Resolve` written here is not a placeholder: it
  is complete, and the overwrite layer runs against an empty table and correctly contributes nothing. M13's
  endpoints fill that table and this code does not change.

  **Two dead ends it leaves, closed at M13a.** Deletion is owner-only and the owner cannot be removed from
  their own guild by any route — both deliberate, and together they mean an inactive owner leaves a guild
  nobody but an Instance Admin can delete and which its owner cannot leave. Ownership transfer is the fix
  and it is scheduled rather than assumed.

  Done when: a guild, its channels, its roles and its membership can be created, read, updated and deleted
  via the REST API; every mutating route resolves permissions through one chokepoint; and every mutation
  writes exactly one audit entry in its own transaction.
- **M13 — Permission overwrites, role hierarchy, and role assignment**: the `permission_overwrites`
  endpoints, position-based hierarchy enforcement — who may manage whom — and the role-assignment
  endpoints without which neither is reachable.

  **This entry used to open by saying it was smaller than it was, and that is no longer true.** M12 built
  the resolution engine, so `roles.Resolve` already implements ADR 0008's layers 2 through 5: owner
  bypass, `PermAdministrator` short-circuit, the OR of role bits, and overwrite precedence (`@everyone` →
  the union of role overwrites → member). The bitfield exists and its bit order is pinned by a test. What
  grew the milestone is three things that were invisible from here until the code was read against the
  done-when.

  **Nothing writes `guild_member_roles`.** The table is read in two places and written in none — there is
  no assignment endpoint in M12, in §2's endpoint list, or in any milestone through M125. So every
  non-owner's highest role position is permanently 0, and a hierarchy check landed without assignment is a
  check whose interesting branch cannot be reached through the API — the same debt M12 handed forward on
  layer 5, one milestone later and on the rule that decides who may act on whom. Worse, "give yourself a
  role above your own" is the attack the position rule exists to refuse, and it cannot be attempted.
  `PUT`/`DELETE /guilds/{guild_id}/members/{user_id}/roles/{role_id}`, one role per request.

  **`position` needs a writer, and it cannot be the single-role `PATCH`.** Reordering is a multi-row swap
  — which is why 000015 declines a unique constraint on `(guild_id, position)` — so N single-role updates
  leave two roles briefly sharing a position, and two roles at one position are neither above nor below
  each other. That dissolves the ordering every check in this milestone rests on. `PATCH
  /guilds/{guild_id}/roles` takes `[{id, position}]` and does the swap in one transaction under the
  advisory lock `CreateRole` already holds.

  **A channel created under a category must inherit its permissions**, and M12's `CreateChannel` copies
  nothing — so a channel created inside a locked-down category is readable by everyone the moment it
  exists. Invisible at M12 because no overwrite could exist; live the moment this milestone ships. Discord
  copies the category's overwrites at creation and the channel does not follow later changes, so "sync" is
  a client-side re-copy through these same endpoints and needs no server state. The same reading found
  that `CreateChannel` authorizes `PermManageChannels` at guild level while `UpdateChannel` and
  `DeleteChannel` resolve per-channel, so a member denied that permission *inside* a category can still
  create channels in it — a fix to M12 that belongs here because here is where it stops being theoretical.

  **Two decisions that outlive the milestone.** A new role is created at the **bottom** of the hierarchy,
  immediately above `@everyone`, as Discord does — top placement leaves a non-owner unable to edit, delete,
  assign or reposition the role they just made. And **assignment is escalation-checked**: a role may only
  be assigned by somebody who holds every permission it carries. That is the one deliberate departure from
  Discord in this milestone, and the reason is that Discord gates assignment on hierarchy alone and relies
  on powerful roles being placed high — a configuration assumption a public flagship should not rest on,
  where "a delegated authority never exceeds its delegator" is a principle this project holds everywhere
  else. It needs no owner branch: `decision.allows` already exempts the owner and the Instance Admin.

  **Two items M12 deferred here explicitly**, both still in scope: the channel listing does not yet hide
  channels the caller cannot view, because nothing can write an overwrite to hide one with; and M12 tests
  layer 5 by inserting rows directly, so "an overwrite created through the API behaves as documented" is
  still this milestone's to demonstrate.

  **The hierarchy gap is wider than roles.** A security review of M12 found the same missing check on the
  member operations: `RemoveMember` lets a `PermKickMembers` holder kick an administrator, and
  `UpdateMember` lets a `PermMuteMembers` holder server-mute one — and `nickname`, the fourth field, which
  the review did not name. The shape is identical everywhere: the permission is checked and the *relative
  standing* of actor and target never is. A milestone landing the role check alone produces the worse
  outcome of the two, a hierarchy that holds for roles and silently does not for people.

  **What "standing" means, decided once here rather than at nine call sites.** The target's highest role
  position against the actor's, **strictly greater** — equal standing must not permit acting, or two
  members holding the same role can kick each other. The owner and an Instance Admin are above everyone and
  are never compared positionally. `PermAdministrator` **does not confer standing**: it short-circuits
  permissions at layer 3 and says nothing about position, which is the detail most likely to be implemented
  the other way round. `@everyone` is position 0, so a member holding no role is at the floor and can be
  acted on by anybody with the permission — correct, and stated so it is not later filed as a bug.

  **Leaving a guild is the only self-exemption, and shedding a role is not.** Removing a role from yourself
  looked like a demotion and stopped being one in this very milestone: with overwrites, a role can
  *restrict*, and the commonest use of one is a `muted` role denying `PermSendMessages`. Self-removal takes
  `PermManageRoles` and the strictly-below check like any other unassignment. That binds the members it is
  aimed at and not a moderator, because **a positional hierarchy cannot protect a restriction placed low** —
  which is the argument for M74's timeout existing at all.

  **Considered and rejected: splitting overwrites and hierarchy into two milestones.** They are separable
  on paper and the split is worse in both orderings. Overwrites first leaves a milestone whose role-targeted
  rows are inert, because nothing can hold a role yet; hierarchy first inverts the entry's own title and
  still cannot demonstrate the interactions. And the interactions are where the value is: three of this
  milestone's escalation findings exist only because overwrites and hierarchy are both present. M12
  absorbing scope from two later milestones is the precedent.

  **Four things the build learned that this entry could not have.** Each was found by measuring or by a
  review rather than by planning, and each is the kind of thing the next milestone would otherwise
  rediscover.

  *Removing is not the safe direction.* The entry above reasons about who may *take* a role or write an
  overwrite. Taking one away turned out to be the harder half: removing a role lifts whatever its channel
  overwrites imposed, and blanking an overwrite removes what it carried exactly as deleting it does. So
  the escalation check covers the union of what a request *changes* rather than what it writes, and three
  deletion paths needed it. `RemoveMember` deliberately did not get it — guarding a kick would let a
  member become unkickable by holding an overwrite whose bits the moderator lacks.

  *An oracle appears the moment a listing starts hiding things.* M12's 403-for-a-member and
  404-for-a-stranger split was right while every channel in a guild was listed to its members. Once the
  listing filters, the pair confirms a hidden channel to anybody holding its id — so every channel-scoped
  route now answers 404 to somebody who cannot view it. **Adding a filter to any listing is a reason to
  re-examine the status codes of every route that names the same object.**

  **And it was only half done, which M14 corrected.** The status codes were fixed; the *permission* was
  not. A channel-scoped route still gated on its own bit alone, so a moderator holding `PermManageChannels`
  and denied `PermViewChannel` — an `@everyone` view-deny removes only the view bit — got the channel
  omitted from their listing and could still rename it, delete it and write its overwrites. Two code paths
  disagreeing about whether the same object existed. M14 folds `PermViewChannel` into every
  channel-scoped `need`, which is recorded here as well as there because a correction filed only under the
  milestone that made it is one this entry's reader never sees.

  It needed a real guild to surface, and that is the part worth keeping: every M13 test that hid a channel
  hid it from somebody holding nothing else, and every test that managed one managed a visible channel.
  The divergence requires an actor who holds a management permission *and* lacks view in the same channel,
  which no unit test constructed and four review passes did not think to ask for.

  *Ordering within a milestone can ship a hole.* The overwrite endpoints landed before the category-copy
  and the parent authorization that make a locked category mean anything, so for four commits a channel
  created inside a private category was readable by everyone. Nothing was released, but the branch was
  pushed in that state.

  *Four claims that were measured and three that were wrong.* A suspected missing index did not exist;
  the guild-wide overwrite read needed a different query shape (0.536 ms against 13.682 ms); the listing
  needed to group rows once rather than per channel (130 us against 757 us); and the role renumber
  sequentially scanned every role on the instance without a predicate on its outer relation.

  Done when: an overwrite can be created, updated and deleted through the API and changes what
  `roles.Resolve` returns; a role can be assigned and unassigned, and cannot be assigned by somebody who
  does not hold its permissions; roles can be reordered atomically and no two ever share a position; a
  member cannot manage a role positioned above their own highest, **nor kick, mute, deafen or rename a
  member whose highest role is above their own**; a channel created under a category inherits that
  category's overwrites and cannot be created there by somebody the category denies; and the channel
  listing reflects per-channel view permission.
- **M13a — Guild ownership transfer**: done. `POST /guilds/{guild_id}/owner`, moving ownership to
  another member. Small, and scheduled here because M12 left two dead ends that only this closes. Built
  after M17 rather than here: it was skipped when M14–M17 were built, and found when M17a's retirement
  left it as Phase C's one open entry.

  **A guild whose owner is gone is stuck.** M12 makes deletion owner-only — deliberately, because it
  cascades with no undo and is not a permission an owner should be able to delegate — and refuses to
  remove the owner from their own guild by any route, because ADR 0008's layer 2 is the tier that bypasses
  permission checks and a guild without one has no layer 2 at all. Both are right, and together they mean
  an inactive or departed owner leaves a guild nobody but an Instance Admin can delete, and which its owner
  cannot leave. On a self-hosted instance with no active admin there is no path at all.

  Owner-only and undelegable stay: this milestone does not widen who may delete, it gives the owner
  somewhere to hand the guild to. The transfer is the owner's own action, to an existing member, and it is
  guild-scoped so it writes an audit entry like every other mutation (rule 2).

  Placed after M13 rather than inside M12 because it is a new endpoint rather than a correction, and after
  the hierarchy work because "who may become owner" reads naturally alongside "who may manage whom" — but
  it depends on neither, and could move earlier if the dead end starts to matter.

  **What building it settled.** The owner or an Instance Admin, never a `PermManageGuild` or
  `PermAdministrator` holder — ownership is layer 2 and no permission reaches it. Never an API token and
  never a signed-out session: deletion only destroys, while a transfer hands layer 2 to somebody, and a
  delegated credential able to do that can hand it to its attacker. The recipient is a current,
  undeleted member below the owned-guild ceiling, which a transfer would otherwise be the one way past;
  a non-member answers 404. The recipient is **not asked** — a direct transfer, with the consent question
  in the ledger. And `RemoveMember` now reads the guild row `FOR SHARE`, because its owner check was safe
  only while `owner_id` never changed, and this milestone is what changes it: unlocked, a kick could land
  on the member a concurrent transfer had just made owner.

  **The review passes found that guard was one of four.** `Delete` and `Update` now decide from the
  locked row too, and the ceiling is counted under a per-account advisory lock shared with `Create`,
  because two transfers from two guilds each locked only their own and both slipped under it. Every
  path refuses on unlocked data before locking, so a refused caller cannot stall the guild's writes, and
  the transfer's own lock is `FOR NO KEY UPDATE` for the same reason. Two defects reaching past the
  transfer were fixed on the branch: the member list's generic plan scanned a large guild's every role
  grant (3,382 µs a call under load), and every refusal the guild handler mapped had carried its internal
  error text since M12. `CLAUDE.md` carries the reasoning.

  Done when: an owner can transfer to another member of the same guild and not to a non-member; the former
  owner becomes an ordinary member and can then leave; the new owner passes ADR 0008 layer 2; and an
  Instance Admin can perform the transfer for a guild whose owner is gone, which is the case that motivates
  the milestone.
- **M14 — Guild audit log**: `GET /guilds/{guild_id}/audit-log`, and the `changes` diffing behind it.

  **M12 created the table and writes to it, so this entry no longer introduces either.** Every mutation in
  M12 already writes an entry in its own transaction, with the actor, the action and the target, and a
  table-driven test asserts exactly one entry per mutation type. What M14 adds is the read surface, the
  before/after diff that fills `changes` with more than the flat map M12 writes, and the pagination the
  listing needs.

  One state M12 recorded rather than fixed: `audit_log_entries.guild_id` cascades from `guilds`, so a
  guild's own deletion entry is removed by the cascade it records. Rule 2 is satisfied and nothing can read
  the entry afterwards. The durable record of an instance-level action is rule 14's `instance_audit_log`,
  at M72 — M14 should not try to solve it here.

  **Two coverage tests here claim to enumerate the route surface and one of them actually does.** M14
  inherits the job of making that true of both, because it is the milestone that needs the same walk
  anyway — rule 2's "exactly one audit entry per mutation" is a property over *every* mutating route, and
  a hand-written list of them is the same shape as the problem below.

  `cmd/server/contract_test.go` calls `chi.Walk` on the real router, so a route mounted without a contract
  entry fails the build — which is how M13's overwrite endpoints were caught the instant they mounted.
  `TestEveryMutatingGuildRouteRefusesANonMember` said in its own doc comment that it exercised "every
  non-GET route the guild handler registers", and iterated a slice of literals somebody typed by hand. It
  asked the router nothing. During M13 it needed routes adding twice — the overwrite pair, then the role
  reorder — and both times a person noticed rather than the test. It is
  `TestEveryGuildRouteRefusesANonMember` now: derived from the walk, and widened past non-GET, because the
  reads disclose what the writes do and the old limit was an argument about where `authorize` gets
  forgotten rather than about what the property covers.

  That is the more dangerous of the two to have wrong. A missing contract entry is a documentation bug; a
  missing entry there means a mutating route was never checked for the anti-enumeration property, on a
  test whose entire stated purpose is that this cannot happen.

  The fix is `chi.Walk` plus a body-per-route map, and the load-bearing part is not the walk: it is that
  an unknown route must **fail** rather than be skipped. A walk that silently ignores routes it has no
  body for is the hand-written table again, wearing a mechanism's clothes.

  Done when: a guild's audit log can be read back, cursor-paginated, with a `changes` diff naming what
  actually changed; the coverage test extends M12's to assert the diff rather than only the entry; and
  both route-surface tests derive their route list from the router rather than from a literal, failing on
  a route they have no case for.

  **What it took beyond that, and why each was not optional.**

  *It opened with a bug M13 shipped and no test on that branch was shaped to catch.* A channel-scoped
  route gated on its own permission while the listing gated on `PermViewChannel`, so a moderator could
  administer a channel their own sidebar refused to mention. Found by driving a real guild by hand after
  the tag. `PermViewChannel` now joins every channel-scoped `need`; M13's entry carries the detail.

  *`PermViewAuditLog` is a new bit, position 19.* Its own bit rather than a shape of `PermManageGuild`,
  which is the split Discord makes and the one M12's `UpdateMember` had to be corrected into: a permission
  only ever OR'd into a base is not grantable on its own, so folding it in would mean the only way to let
  somebody audit a guild is to let them rename it. Adding it required editing the constant-pinning test by
  hand, which is what that test is for.

  *The disclosure question is the one this milestone turns on.* Entries name channels, and M13 taught the
  listing to hide channels. The log does not filter to match — the permission is the boundary. Recorded in
  `docs/security-ledger.md` with the condition that would reopen it, because filtering on *present*
  visibility would let somebody hide their tracks after the fact, and half the interesting entries name
  objects that no longer exist to resolve a permission against.

  *The `changes` diff had to be built in every writer, not in the reader.* A diff needs the state being
  written over and it exists exactly once, inside the transaction that replaces it; a reader cannot
  reconstruct `from`. Two kinds of key, told apart by the value: a changed field is an object carrying
  `from`/`to`, a context field is a scalar, because `target_id` is one column and some actions name a
  pair. It closed two gaps on the way — `role.update` recorded two of the five fields it accepts, and
  permissions were being written as JSON numbers rather than the quoted decimal strings the contract says
  they are.

  *Both coverage tests were worse than this entry knew.* The anti-enumeration one is as described above.
  The audit one had ten cases against sixteen actions and twenty-one routes; the six it never reached were
  the whole of M13's surface. Both derive from the walk now, failing in both directions — a route with no
  case, and a case naming a route that no longer exists.

  *Two audit-completeness gaps are recorded rather than closed*, both in `docs/security-ledger.md` with the
  condition that would reopen them: deleting a category re-parents its children and names none of them, and a
  kick or a role deletion destroys permission overwrites without recording their bits. Both are questions
  about entry *volume* — the counts are unbounded — rather than about the diff shape this milestone settled,
  and the second is the rejoin question M57 and M72a already carry (M20a took M57's, 2026-10-02).

  *Three query plans were measured rather than assumed.* The optional cursor was written
  `$n IS NULL OR id < $n`, which cannot become an index qual under a generic plan; `COALESCE` is sargable
  in every plan and costs a keyword. And the `actor_id` filter shipped with no index that serves it inside
  a guild — harmless for a rare actor and for a prolific one, and 14.7 ms against 0.04 ms for an actor
  rare *here* and prolific elsewhere, which is an ordinary shape on a single global instance. Migration
  `000018` is that index. The `action` filter turned out to have the same gap, found by measuring it after
  a review asked why only one of the two public filters had been looked at — 2,682 buffers against 4 for a
  selective action — and `000019` is its index. That makes four on the table rule 2 writes to on every
  guild mutation, which is stated in `000019` as the reason a *third* filter should be weighed against
  consolidating rather than simply added.
- **M15 — Core messaging CRUD**: send/edit/delete REST endpoints for channel messages, permission-checked via
  the engine from M13 and audit-logged per the mechanism from M14. Depends on M13 and M14.

  **It owns `message_edit_history` as well**, settled 2026-09-15. That table has sat in
  `docs/architecture.md` §2 since the schema was first written and no milestone had ever claimed it — the
  same shape M14 found with account deletion and closed as M76a, and found the same way, by reading the
  DDL against the roadmap rather than by anything failing. It belongs here rather than in a later
  milestone because the edit endpoint is what writes it: adding the table afterwards means a second
  migration and an edit path that silently recorded nothing in between. An edit therefore appends the
  *previous* content in the same transaction as the update, which is the discipline rule 2 already imposes
  on the audit write beside it.

  **M15 writes that table and nothing reads it back, which is deliberate and is a shape this project has
  run before**: `audit_log_entries` was written under rule 2 from M12 and had no reader until M14. The
  reader here is **M16a**, assigned the same day rather than left open, and placed after M16 because that
  is where its consumer is. M15 owes it nothing beyond writing rows an order can be reconstructed from —
  which is what `edited_at` and the index on `(message_id, edited_at DESC)` are for.

  **It deliberately does not build the search indexes.** `architecture.md`'s DDL for `messages` carries a
  `content_search` `tsvector` column and GIN indexes including `pg_trgm`, and every one of those is
  **M65's** — copying the block wholesale is the easy mistake, and it would pull a Postgres extension
  dependency forward into a milestone that has no query needing it. M15 ships `(channel_id, id DESC)` and
  nothing else. The `is_e2e` column *is* M15's, because it is what the generated column will later key its
  exclusion off and because rule 13 is cheaper to design in than to retrofit.

  **It lands before M57 and M72a, which is worth knowing rather than discovering.** Those two carry the rejoin
  question M13 routed to them (M57's moved to M20a with the invites, 2026-10-02) — a kick clears a member's
  channel-tier overwrites, and nothing restores them if that member comes back. M15 makes channels carry
  conversations, so from here the residual stops being about access to an empty room. Neither milestone moves:
  there is still no join path before M57, so the question remains unreachable rather than merely unanswered.

  **It audits administrative message actions only, and that narrowed rule 2** (settled 2026-09-15). Taken
  literally the old wording made every send an audit row, which doubles the write volume of the hottest
  path in the product, buries the moderation signal M14 built a reader for, and quietly removes the basis
  of an accepted risk: the ledger's unbounded-growth entry rests on the write path being "rate-limited and
  permission-gated", and `defaultEveryonePermissions` grants `PermSendMessages` to `@everyone` in every
  new guild. So a moderator acting on somebody else's message is audited and a member posting, editing or
  deleting their own is not. Rule 2 now says "administrative" in `CLAUDE.md` and `architecture.md` §14
  both; guilds that want everything recorded opt in at **M16b**, to a separate table.

  M14's audit diff also starts mattering more here than it does for guild settings. A `message.*` action
  would put content into `changes`, and rule 13 forbids reading E2E DM content on any server-side path —
  see the audit-log entry in `docs/security-ledger.md`, whose *reopens if* names exactly this. The
  narrowing above reduces which verbs exist; it does not answer the question, because a moderator
  deletion is exactly the entry that would want to record what was deleted.

  **Built as planned, with one addition the entry did not anticipate: `PermReadMessageHistory`** (bit 20).
  Seeing a channel and reading what was said in it before you arrived are separate grants, as they are in
  Discord — an announcements channel is view+history without send, a support thread opened to a reporter is
  view+send without history. It is in `@everyone`'s default grant, so withholding it is the deliberate act
  rather than the default.

  Done when: a permitted member can send/edit/delete a message via the REST API, an unpermitted one is
  rejected, a moderator acting on somebody else's message produces an audit entry while an author acting on
  their own does not, and an edited message's previous content is readable
  from `message_edit_history` — written in the same transaction as the edit, so a successful edit that
  recorded no history is not a state the code can reach.
- **M16 — Guild-level reports**: the `reports` table (reporter, target type/id, reason category plus free
  text, status workflow), a file-a-report endpoint, and a guild-moderator triage view gated by
  `PermManageMessages`. This is the guild-scoped half of the eventual unified reports system — the
  Instance-Admin-facing half does not exist until M74. Report filing is rate-limited now (reuses existing
  REST rate limiting). Depends on M15 (a message must exist to report). Done when: a guild member can file a
  report against a message, and a `PermManageMessages` holder can see and resolve it.

  **The table as `architecture.md` §2 drew it could not answer this milestone's own done-when**, and that
  was found by reading the DDL against this entry rather than by anything failing — the third time that
  has worked, after M76a and M16a. There was no `guild_id` anywhere in `reports`, so a per-guild queue
  would have had to reach the guild by joining `reports` → `messages` → `channels`: no index serves it, it
  breaks outright for three of the four target types the column's own vocabulary reserves, and it makes
  routing depend on a row a channel deletion can cascade away. Measured at 6.593 ms and 3,617 buffers
  against 0.098 ms and 21 with the column. §2 is corrected and annotated per line, as M15 did for
  `messages`, because that block is what somebody copies.

  **Two disclosure decisions, both in `docs/security-ledger.md` with their reopening conditions.** The
  reported message is readable by a `PermManageMessages` holder whether or not they can currently view the
  channel it came from — M14's audit-log answer applied to content, because filtering on present
  visibility lets somebody hide what they did by locking a channel afterwards. And **a guild moderator is
  never told who filed a report**: the field is absent from the wire struct entirely, not stripped per
  handler. That one is a one-way door and the reversible direction is to withhold, so it was taken
  deliberately rather than by default.

  **Content is resolved at read time and never snapshotted into the reports table**, which is also what
  makes M16a worth building: a moderator triaging a report on a message edited after it was filed sees the
  current text, and the prior versions are that milestone's surface. A snapshot would have answered the
  question confidently and wrongly. The queue listing carries no content at all — two facts about the
  target instead — so rule 13's exclusion has exactly one place to be right.

  **Rule 2 is asserted in both directions.** Closing a report writes `report.resolve` or `report.dismiss`;
  filing writes nothing, and that negative had no home until it was written as a test. Two verbs rather
  than one because the outcome is the whole content of a triage decision — `member.role_add`'s split, not
  `overwrite.set`'s.

  **Scope reserved beyond the message target, and refused rather than stranded.** `target_type` stores
  four values and accepts one; `under_review` is a real status nothing writes. Both are reserved so M61
  and M74 do not renumber, and both are refused at the boundary — an accepted-but-unroutable report is
  filed into a queue that never shows it, which is M14's unknown-filter lesson pointed at a write.

  The client half is **M20's**, assigned during this milestone's planning (to M17a, folded into M20 on
  2026-09-25): nothing anywhere gave a client a way to file or read a report, and the only report surface
  in `docs/design/tui/` is `6c`, which is M74's instance queue. A guild-moderator triage *screen* remains
  unassigned and M20's entry says so rather than leaving the gap looking closed.
- **M16a — Message edit history read surface**: done. `GET /channels/{channel_id}/messages/{message_id}/history`
  over the `message_edit_history` table M15 writes and nothing read, migration `000022`,
  `backend/internal/messages/history.go`, the `messages.moderate` scope, and
  `guildauth.AuthorizeChannelIgnoringVisibility` — a third channel entry point, added because this is the
  first caller that must reach content without the `PermViewChannel` fold. Decisions are in this entry, in
  `000022`, and in `docs/security-ledger.md`.

  **Three findings came out of reading the documents against each other, and all three changed what was
  built.** §2 already carried the route and the permission, so unlike M16 there was no DDL to correct —
  what was wrong was elsewhere.

  **There is no single-message `GET` anywhere in this API.** `/channels/{channel_id}/messages/{message_id}`
  serves PATCH and DELETE only, and the sole read is the paginated backlog behind
  `PermReadMessageHistory`. So a history endpoint returning prior versions alone would hand a moderator
  every version a message used to have and no route that says what it says now — which is the question a
  report about an edited message actually asks. The response carries the current version for that reason,
  the same way M16's report detail resolves target content at read time. The missing `GET` is not this
  milestone's to add and is named here rather than fixed in passing.

  **The index 000020 shipped was measured for an ordering this milestone does not use.** It quoted a
  figure for "M16a's read" taken against `ORDER BY edited_at`, and M14 settled that a cursor is an id —
  nothing constrains a timestamp, `edited_at` is transaction time, and a page boundary that loses a row
  rarely is one nobody reproduces from a report. That is M16's optimization-review finding one milestone
  later, both being a measurement describing a query that does not ship, and this one was caught at
  planning. `000022` **replaces** the index rather than adding one: both lead with `message_id` so both
  serve the cascade identically, insert cost differs by 2%, and the id shape is the one the shipped query
  uses without a sort node. The two are indistinguishable in *time* and the migration says so rather than
  claiming a speed-up.

  **Nothing bounds how many times a message may be edited**, so the read paginates. M12's rule is that a
  list which cannot be paginated is bounded at creation instead, and this table has neither half — there
  is no edit ceiling and deliberately none, because a message that stops being editable after N
  corrections is the worse product and the worse privacy story on the one table whose rows can never be
  erased.

  **The disclosure decision is the milestone, and it is wider than it first looked.** A
  `PermManageMessages` holder reads the history whether or not they can currently view the channel —
  M16's answer applied one step later, whose own reopening condition says a narrower gate here would be a
  bug in whichever came second. What a code review then found is that the *reach* is not M16's: that
  disclosure is bounded by a report existing, and this one takes a bare message id, so a moderator denied
  view on a channel can read any message's current text in it with nobody having reported anything. It is
  accepted, and it has its own ledger entry rather than inheriting one that does not fit.

  **The author reads their own**, decided explicitly because this entry asked for that rather than letting
  it fall out by omission. It discloses nothing to anybody new and widens only who may read, which is the
  safe direction for a carve-out to be wrong in.

  **Rule 13 is satisfied twice and tested both ways** — the exclusion in the SQL as a join predicate, and
  the shape argument that makes it unreachable today, because M11a's lesson is that "closed by
  construction" stops being true quietly.

  Depended on M15 (the table and its writer) and M16 (the triage flow and its permission gate). Done
  when: a `PermManageMessages` holder can read a message's prior versions in order, somebody without it
  cannot, an E2E-encrypted DM's history is never returned by any caller, and the disclosure decision is
  recorded in the ledger — all four met, the last by two entries rather than one, because the reach of the
  first decision turned out not to be M16's to lend.
- **M16b — Opt-in per-guild message audit**: a guild setting, owner-only, that records every message
  create/edit/delete to a table of its own — `message_audit_entries`, never `audit_log_entries` — plus the
  read surface for it. Off by default and documented as the expensive choice. Assigned 2026-09-15, from
  M15's planning.

  **It exists because rule 2 was narrowed rather than broken.** M15 settled that content mutations are not
  administrative and so are not audited, which is the right default and is not what every operator wants:
  a small private guild under a compliance obligation, or one that has had an incident, may genuinely want
  every message recorded. The answer is an opt-in that pays its own cost, not a default everybody pays.

  **A separate table, and that is the whole performance argument.** Folding this into `audit_log_entries`
  would put the product's highest-volume write on the table `GET /guilds/{id}/audit-log` pages through,
  and M14's cursor and three indexes are sized for moderation traffic. A separate table keeps the default
  log's shape unchanged whether or not anybody opts in, and lets this one carry a retention policy the
  audit log deliberately refuses (M125 owns pruning).

  **Turning it off is an administrative mutation and is audited in the normal log.** Without that it is the
  one setting an abusive owner or a compromised session could flip, act under, and flip back — and the
  ordinary audit log would show nothing. Turning it *on* is audited too, for symmetry and because a
  member's expectations about who reads their messages just changed.

  **It is the second surface to inherit rule 13**, after M16a, and the more dangerous one because it stores
  content rather than reading it: the exclusion of E2E DMs must be explicit and tested, not inferred from
  the setting being guild-scoped.

  **Members are told, and the surface is `6e`** — settled 2026-09-15, because recording conversations
  without notice is a different product from recording them with it. That screen states the guild's
  recording status in *both* directions, so the absence of a warning is never the thing a member has to
  interpret; it belongs to **M62a**, which also owns the remaining question of whether somebody is told at
  the moment they join rather than only when they look. M16b's own obligation is narrower and structural:
  the flag has to be readable by any member of the guild, not only by somebody holding a permission, or
  the screen cannot state either case honestly.

  **The read's gate was specified nowhere, and one document had already promised an answer.** §2 settled
  the *toggle*'s authority in the same breath as the route and said nothing about who may read; the
  entry above says nothing; and screen `6e` tells every member their messages are "kept in a log its
  moderators can read". So the milestone's central question arrived unowned, found by reading the three
  against each other — the fourth milestone running where that was the productive move. The answer is
  `PermViewMessageAudit` at bit 21, M14's argument for `PermViewAuditLog` one surface later, and the
  three bits it could have reused are each wrong differently: `VIEW_AUDIT_LOG`'s own ledger entry names
  "the log ever carries message content" as its reopening condition, so reusing it would satisfy that
  condition's letter while doing exactly what it names.

  **M125 forbade what three documents promised it would do.** Its entry scoped pruning to
  `audit_log_entries` and `instance_audit_log` and required all message data untouched unconditionally,
  while this entry, §2's DDL comment and the ledger each said `message_audit_entries` would take a
  retention policy there. A deferral is not deferred until the entry inheriting it says so; this one had
  three pointers and no destination, and it survived because nothing reads a done-when against the
  entries pointing at it. M125 names the table now.

  **The design the plan called for was measured and dropped.** It put the whole thing in one statement —
  an `INSERT ... SELECT` joining messages to channels to guilds with the opt-in as a join predicate — on
  the argument that a guard which can be raced belongs in the statement. It costs 62–90% of the message
  insert in guilds that have *not* opted in, which is all of them until somebody does, against 9% for
  reading the boolean and branching. And the unraceability it was buying is illusory: both shapes read
  the flag after the message is written, so neither makes "sent while recording" well-defined. What the
  statement form was genuinely buying is kept — the flag is still a join predicate on the insert that
  runs, so no row can exist for a guild whose flag is false whatever the caller believes.

  **§2's DDL was missing an index worth 530x.** `actor_id` references `users(id)` with no `ON DELETE`,
  which is `messages_author_id_idx`'s exact shape: 71.5 ms per account deletion against 0.135 ms. The
  fourth unindexed foreign key this project has found and the third it has paid for.

  **An Instance Admin may not flip the switch**, which is the first place in the codebase where layer 1
  is narrower than layer 2. Rule 14 wants the action in `instance_audit_log` and that is M72's, so until
  then the tier could start recording a guild it never joined and leave no trace. Taken the other way
  first and reversed on reversibility: lifting a refusal later is additive, withdrawing a capability
  operators rely on is not. The tier still *reads* any recording guild's log — M16a's gap, unchanged.

  Depends on M15 (messages) and M16a (the moderation-read-over-content pattern and its disclosure
  decision). Done when: a guild with the setting off writes nothing to `message_audit_entries`, one with it
  on records every create/edit/delete, both toggles appear in the ordinary audit log, an E2E DM is never
  recorded, and the notice decision is in the ledger — all five met, the last by four entries, one of
  which records that members are told nothing until M62a draws the screen.
- **M17 — Message tagging**: done. `message_tags` and `message_tag_applications` (migration `000024`),
  `backend/internal/tags`, six REST routes, and the `tags.read`/`tags.write` scope pair. Guild-wide scope,
  not per-channel; private tags need no permission, shared tags require `PermManageMessages`.

  **This entry was four lines and the milestone was not.** That is M13's shape, where the entry said the
  opposite of what the work turned out to be, and the reasons were again found by reading the documents
  against each other rather than by anything failing.

  **§2 drew both tables and no indexes at all** — every other table in that document carries explicit
  `CREATE INDEX` lines. Six ship: the two partial unique indexes, `created_by`, `message_id`, `applied_by`,
  and `guild_id` — which was retired by a measurement on too few rows and restored by M17's optimization
  review at 600,000 (56 ms against 0.7 ms on the cascade from `guilds`). The costly one is the least
  visible: the applications table's primary key is `(tag_id, message_id)`, so nothing serves `message_id`
  alone, which is both the cascade from `messages` and the only way to render a tagged message. 23.5 ms
  against 961.7 ms on 500 message deletions.

  **§2 cited an ADR for the scope decision that was never written** — unnumbered, and no ADR mentions
  message tags at all. Corrected to point at this entry and `000024` rather than satisfied with a new ADR:
  CLAUDE.md's test is whether a decision contradicts an existing one, and guild-wide scope contradicts
  nothing. A dangling citation is worse than none, because it reads as though the argument has been had.

  **Nothing tied a tag application to the tag's guild**, so the schema as drawn permitted guild A's tag on
  guild B's message while the done-when spoke only of the intra-guild case. Third milestone running for
  that shape after M16's missing `reports.guild_id` and M16b's channel tie, and closed the same way — a
  join predicate in the statement rather than a check in Go.

  **The entry named one permission and the milestone has four verbs.** Applying needs
  `PermReadMessageHistory` and deliberately not the moderation bit — plus `PermSendMessages` for a
  *shared* tag, so a muted member cannot label messages in front of everybody; removing an application
  takes whoever applied it or a moderator; a private tag may be deleted only by its creator, and a shared
  one only by a moderator, its creator included. The last three were settled by the milestone's
  `/security-sweep`, which found each looser rule reproducible — see CLAUDE.md's M17 entry. And
  "private" needed defining: a private tag is invisible to everybody else, refused as **404** rather than
  403 so a tag id cannot become a probe — the oracle M12, M13 and M16a each closed elsewhere.

  **`C-c t` was a global reserved chord for a feature with no client.** `KEYMAP.md` binds it to "tag
  message" and M74's timeout verb sits at `C-c C-t` *because* tag already held the shorter one — so
  tagging had displaced another milestone's binding while no screen drew it and no milestone built a
  caller. The verbs went to M17a on this branch's first commit, and with M17a to M20 on 2026-09-25.

  Depended on M15 (messages). Done when: a tag created in one channel can be applied to a message in a
  different channel of the same guild, and permission gating on shared-tag creation is enforced — both
  met, and the cross-guild refusal that the done-when did not ask for is enforced in the statement and
  proved in three runs, because it is guarded twice.
#### Phase D — Real-time gateway and daemon

- **M18 — Gateway protocol core (backend)**: done. `/gateway` over `coder/websocket`, with the HELLO /
  IDENTIFY / READY handshake (HELLO carrying the server's time and version), heartbeats, RESUME, DISPATCH and
  Reconnect; the wire format in `backend/gatewayproto`, outside `internal/` because the daemon imports it at
  M19; `internal/dispatch` (the event and its after-commit publisher), `internal/gateway`,
  `guildauth.Audience` and `roles.ResolveMany`; `database.AfterCommit`; the event bus and the rate-limit
  store on Redis as well as in process; and `gateway-events.schema.json` describing every frame, with its
  REST shapes generated from `openapi.yaml`. Decisions are in this entry, in `architecture.md` §2 and in
  `docs/security-ledger.md`.

  **Planning corrected the design before building it** (2026-09-30), from reading `architecture.md` §2
  against this entry. RESUME carried only the session id, so a session id read from a log resumed
  somebody else's stream; it carries the token now. IDENTIFY accepted any unexpired token, which outlives its
  session by up to fifteen minutes. READY sent every guild's channels, ~12.5 MB at the joined-guild cap; it
  sends a summary per guild, ~20 KB. And the permission cache M12 deferred here stays unbuilt: its
  invalidation would cross replicas on an at-most-once bus, so a demotion would take effect eventually.
  Fan-out resolves every event against fresh rows instead.

  **The revocation close is one of five paths, not the one this entry named.** Logout, revoking a device,
  refresh-token reuse and a sign-in superseding a device each end a sign-in without going through
  `revokeEverything`, and each closes its connections now (4011). The closes are queued after commit and
  carry a cutoff, so a device that signs in again inside the delivery lag is not closed by the revocation it
  outran; a heartbeat re-checks liveness every five minutes, because the bus may drop the close.

  **Liveness is the sign-in's, not the device's**, which the review passes found and the first build got
  wrong. After a device signs out and in again it is live, so a token stolen from the sign-in that ended
  passed again: on the gateway it opened a stream with no end, and on REST it passed `RequireLiveSession`
  and minted an API token, reproduced at 201. That was M11's check, and it is fixed there too.

  **Who receives an event is decided at fan-out, in `guildauth`, never by the publisher.** An event names an
  audience; membership and channel view are read per event. Three gaps came out of the reviews:
  - an edit reached members who cannot read history, so `MESSAGE_UPDATE` needs that bit too;
  - a guild deletion reached an account that happened to be mid-IDENTIFY;
  - an event about a channel deleted while it waited reached the whole guild.

  `/security-review` then found REST stricter than the gateway on three guild reads, against a contract that
  said membership; REST was corrected.

  **Measured, then changed.**
  - **Finding an event's candidates scanned every session on the process**: 3.2 ms at 50,000 sessions, for
    a hundred recipients. An index by guild and account makes it about a microsecond.
  - **The audience check ran one event at a time for the whole process**, capping it near 1,300 events a
    second. It now runs in lanes keyed by guild, a quarter of the pool's size.
  - **Each recipient's frame re-encoded the payload**: 6.1 µs against 1.5 µs.

  **Three choices to revisit with a reason, not by default**:
  - MinorWindow is 2 for `1.x`.
  - Role changes send the whole role list (`GUILD_ROLES_UPDATE`), because creating or reordering one role
    moves the others.
  - Messages carry `tags` as null on the gateway, because private tags differ per reader.

  Done when: a raw WebSocket client can complete the handshake, receive DISPATCH events for guild activity,
  and RESUME after a disconnect without losing events; an account in many guilds gets a bounded-size initial
  payload; revoking an account's sessions drops its live connections; and the gateway fan-out and
  rate-limit integration tests pass against `inproc` and `redis` both. All met. The last was found missing
  when this entry was checked before marking it done: the bus and the limiter were each tested on both
  backends, the gateway itself never on Redis. `TestTheGatewayWorksAcrossReplicasOverRedis` runs two
  replicas on separate Redis connections now, and fails with the second taken off Redis.
- **M19 — Daemon as gateway client**: done. The daemon holds its account's one gateway connection, keeps
  its session live by refreshing ahead of expiry on an estimate of the server's clock, and builds an
  in-memory state from what arrives: the account, the guild summaries, and a bounded buffer of recent
  messages per channel. `daemon/internal/session` (the token source and the credential watch),
  `daemon/internal/gatewayclient`, `daemon/internal/state` and `daemon/internal/backoff`; `daemon/termsafe`,
  moved from the CLI; `backend/apicontract`, moved out of `internal/`; and `daemon` → `backend`, the
  repository's third cross-module edge. Decisions are in this entry and in `docs/security-ledger.md`.

  **Presence is not here; it is M38's.** This entry asked for "in-memory scrollback/presence state", and the
  gateway carries no presence: M18 reserved op 3 and READY's `presences` for M38, whose entry built only
  the persistence of an "in-memory-only original design" no milestone owned. Found at M19's close by
  reading the entries against each other, and M38 now builds presence whole.

  **Refreshing is this milestone's, not M20's.** M7 spends the refresh token once, at startup, and a
  connection that outlives fifteen minutes cannot work that way: IDENTIFY and RESUME each authenticate an
  access token, so the first reconnect needs a fresh one, and a refresh token unused for thirty days
  expires (`auth.RefreshTokenTTL`), so a daemon connected for a month would reconnect signed out. M20's
  relay reuses what is built here. M20's entry said it built this until M19's planning found M19 could
  not meet its own done-when without it.

  **It does not stream-decode READY, which this entry asked for until M19's planning.** That requirement was
  written for a READY carrying every guild's channels — about 12.5 MB at the joined-guild cap — and M18
  shipped summaries instead, about 20 KB at the same cap. Streaming it would also have to know the type
  before the payload, and the envelope sends `d` ahead of `t`. A read limit bounds every inbound frame
  instead.

  **Two things M7 deferred came due here, because this is the milestone whose changes made them real**, and
  both are closed. (A third, handing back the refresh token a colliding login makes unkeepable, was closed
  at M11 instead — it needed no gateway connection, only the HTTP client the daemon already had.)

  - **`termsafe` moved to a package both modules import — and was not copied.** It lived in
    `cli/internal/termsafe`, which the daemon module cannot reach. That was fine only while every untrusted
    string the daemon handled had been sanitized by the `norite login` that stored it, which
    `daemon/internal/daemonproc/session.go` said in a comment beside the one log line that printed one.
    Here the daemon fetches names of its own from DISPATCH events, and rule 19 lands on its side of the
    line. Two copies of a sanitizer drift, and this one decides whether a stranger's display name can
    rewrite a log or a pane. It is `daemon/termsafe` now, outside `internal/` so the CLI imports it.
  - **The daemon reaches a keyring that unlocks after it starts.** A daemon started by a systemd user
    unit before the session keyring is unlocked fails to read its credential, logs it, and runs for its
    whole life with no session, because `Load` is tried once. The fix is retrying the read, **not
    re-probing**, which is what this bullet said until M19's planning read the store: the `sync.Once`
    probe decides only where `Save` puts a *new* secret, and the daemon never saves. Its reads and
    write-backs go to the backend the record names (`Record.SecretBackend`, ADR 0025), which every record
    has carried since M7 itself. The deferral was copied from a code comment into two documents and
    believed in both — M11's dropped-token note again. The read is retried with backoff now, for as long
    as it takes.

  **What M18's gateway asks of its client**, so the daemon is written against it rather than discovering it:
  IDENTIFY within ten seconds of HELLO, always sending `properties.version` (an empty one is refused, and
  only `dev` skips the check); RESUME with the token as well as the session id, and identify afresh on op 9;
  on 4011 the sign-in is over and the daemon must sign in again rather than reconnect; on op 7 reconnect,
  resuming if it can. A daemon that reconnects by identifying rather than resuming supersedes its own
  detached sessions, so it cannot lock itself out, but loses what they buffered.

  **Expiry is judged on the server's clock, never the machine's.** Each refresh's `Date` header and each
  HELLO's `server_time` is a sample, advanced on the monotonic clock, so an NTP step or a hand-set clock
  while the daemon runs changes nothing. The `Date` header matters because the first refresh is decided
  before any HELLO arrives, and a refresh's sample is dated from the request's start, so a slow answer errs
  toward refreshing early. HELLO is sampled before the token is chosen, so a laptop that slept past its
  token's expiry does not present it.

  **One goroutine owns every load, refresh and write-back**, because two presenters of one rotating token is
  what reuse detection reads as theft. Three things M7's startup-only handling got wrong for a daemon that
  stays up, each fixed: a store it cannot write to keeps the session in memory and is written at the next
  renewal (and once more on the way down, or a restart would present a spent token); the write names the
  token the store holds as the one being replaced, not the one last presented; and a refresh the instance
  has answered finishes even when the daemon is stopping.

  **A login or a logout reaches a running daemon when it happens.** A logout revokes nothing at the
  instance, so the daemon went on streaming the account's messages until its next renewal found no record.
  It watches the credential record with `fsnotify` (the directory, since the record is replaced by an atomic
  rename), hands its live token back on a logout, closes its connection itself and forgets the account; a
  login is adopted. A login superseding a running sign-in arrives in the wrong order — the server's 4011
  before the CLI has written the store — and the refresh that settles it no longer waits out the floor
  behind the watch's reload (manual pass).

  **What the client does with each close code lives in one table** (`gatewayclient.Client.after`): a drop,
  op 7 and the timeout-shaped codes resume; op 9 and 4007 identify afresh; 4004 asks the session to renew;
  4011 reads the store; a version refusal waits an hour; a close saying this client sent something malformed
  waits a minute and does not resume. The backoff is shared with the session's refresh retries, so one fix
  reaches both.

  **The state.** READY carries summaries, so a channel, role or member list built from events alone would
  look complete and not be; those lists are M20's relay, loaded when a client opens a guild. A fresh
  IDENTIFY clears everything, because a buffer is only worth showing if it has no hole nobody can see; a
  RESUME keeps it. A `Message` names its channel and not its guild, so a permissions update or a guild
  removal clears every buffer rather than the guild's — rare, and an empty buffer refilled over REST is
  correct where one keeping a message a moderator removed is not. Names a stranger's instance chose go
  through `termsafe.Text` as they arrive; content is kept as sent and never logged, because sanitizing it
  here would destroy what M20's lossless `--json` preserves.

  **The instance is a stranger's server, and the reviews held the daemon to that.** `/security-sweep` found
  the state's limits held only while the instance behaved: a message charged its content alone, guild
  summaries unbudgeted. A message is charged its whole payload, summaries stop at 1,000 with names cut at
  100 runes, and eviction is an LRU list rather than a scan. It also found an instance served under a path
  (`https://example.com/norite`) losing the prefix, which sent its access token to `example.com/gateway`,
  possibly a different application. `/code-review` found a HELLO whose heartbeat interval overflowed the
  `Duration` it became and crash-looped the daemon, reproduced as a panic of the test binary itself; it is
  refused now, and the heartbeat recovers its own panics.

  **The byte budget was measured against the heap rather than trusted.** 64 MiB means at most about 76: real
  heap is 0.76–1.02 of the charge, and 1.18 once full channels trim, since a slice trimmed from the front
  keeps dead slots until append reallocates. Written where the limit is defined.

  **Not proved by hand: the six-hour skew.** A Go binary reads the clock through the vDSO, so `libfaketime`
  cannot skew it; the injected-clock tests carry it instead.

  Done when: the daemon alone (no CLI/TUI/GUI attached) stays connected and accumulates state correctly; a
  deliberately skewed system clock does not cause spurious auth failures; a display name carrying terminal
  escapes is sanitized by the daemon rather than by whoever logged in; and a daemon started before its
  keyring unlocks reaches the keyring afterwards. All met. The first is an end-to-end test assembling the
  three pieces as `daemonproc` does, and a manual pass against a real backend through a network that could
  be killed silently: it resumed and received what it missed, identified afresh when it could not, and
  noticed `norite login` and `norite logout` within the second. The second runs a simulated day six hours
  behind and six hours ahead, and replacing the estimate with the wall clock fails both — one handing out
  expired tokens, the other refreshing in a loop. The third and fourth each have a test that fails with
  the guard removed.
- **M20 — Daemon↔client local IPC**: done. The daemon serves an attach socket: the gateway's DISPATCH
  stream fanned out to every client that asks, and a relay that performs a client's REST call with the
  daemon's own token, which never crosses the socket. On top of it the command tree gains forty verbs over
  everything M12–M17 built, folded in from M17a. `daemon/ipc` (the protocol and the client half, outside
  `internal/` for the CLI and the GUI), `daemon/internal/attach` (the server half), `daemon/internal/relay`,
  `contracts/daemon-ipc.schema.json`; `cli/internal/verbs`, `daemonclient` and `output`, and nine new schemas in
  `contracts/cli-json/`; and `GET /users/@me/guilds`. Decisions are in this entry, in `docs/architecture.md`
  §3 and §4, and in `docs/security-ledger.md`.

  As planned, which the rest of this entry records: the Unix domain socket / named pipe, 4-byte-length-
  prefixed JSON framing, reusing the gateway's op-code/DISPATCH shape and one shared client-side event
  parser, and the semver MAJOR-must-match/MINOR-window version-compatibility handshake (read with the `0.x`
  rule below). The daemon's write path to each attach client is asynchronous and bounded (a per-connection
  outbound channel with fixed capacity, fed by its own writer goroutine); a client whose socket buffer
  fills gets dropped rather than blocking the daemon.

  **While MAJOR is 0, MINOR is the breaking component, specified 2026-09-30 with ADR 0033.** "MAJOR must
  match" protects nothing during `0.x`, because every version has MAJOR 0 and SemVer lets any `0.y`
  change break the one before it. So the handshake compares the release versions the two sides report
  (the same `vMAJOR.MINOR.PATCH` a binary is tagged with):
  - **MAJOR ≥ 1**: MAJOR must match exactly, and the defined MINOR-back window is tolerated, as before.
  - **MAJOR = 0**: MAJOR *and* MINOR must match exactly, and any PATCH difference is tolerated, since a
    PATCH carries fixes only. There is no MINOR window before `1.0.0`.
  - **A pre-release** (`0.2.0-alpha.1`, `1.0.0-rc.2`) is compatible only with the **identical** version
    string, pre-release identifiers included. SemVer §9 says a pre-release does not have to satisfy the
    compatibility its core version promises, and two alphas of one MINOR may differ in exactly the way
    this handshake exists to catch.
  - **Build metadata is ignored**, as SemVer §10 requires.
  - **`0.x` against `1.x`** fails the MAJOR check like any other MAJOR mismatch.

  A refusal names both versions and which side to upgrade, because this is the error a self-hoster
  meets after upgrading one binary and not the other. The same rule governs the gateway's handshake
  (M18/M19), where the two sides are the backend and the daemon, and M24's updater relies on it.

  **The socket also relays authenticated requests, which this entry did not say until 2026-09-25.** ADR
  0011 makes the daemon the sole holder of its account's tokens and says every authenticated action an
  attach client triggers "is relayed through the daemon over the local IPC socket" — and this entry
  described only DISPATCH flowing *to* clients, with nothing letting one ask the daemon to *perform* a
  request. No milestone owned that operation, and every client that sends anything needs it: M20a's
  composer, and every verb below. Found by M17a's planning: a requirement an ADR states and no milestone
  owns, which is the shape M76a and M16a each were. So the socket carries a request/response operation: the
  attach client names a method, a path and a body; the daemon attaches the account's access token,
  performs the call, and returns the status and body. The token never crosses the socket. This is the
  OS-permission-protected tier (rule 16), and the relay spends the access token M19's daemon already keeps
  live — refreshed ahead of expiry against the clock offset. This sentence assigned that refresh to M20
  until M19's planning found M19 cannot keep a connection without it.

  **And Phase C's command-tree verbs, folded in 2026-09-25 from M17a, which is retired rather than
  renumbered.** M17a assigned six command groups over the 37 routes M12–M17 built and placed them in
  Phase C "because this is where its dependencies complete" — and its planning found they could not be
  built there: every verb needs an account's access token, the only designed way to get one is the relay
  above, and the shortcut of the CLI refreshing the stored token itself would sign an account out of its
  device the first time a script ran two verbs at once (M4's reuse detection reads a token presented
  twice as theft). So the verbs live where their transport is. `M17a` is no longer a milestone; its
  number is not reused.

  The groups, each a one-action-and-exit verb relayed through the daemon, each a `--json` structured
  result from the start (ADR 0026 — a verb without one is a verb the TUI's `M-x` cannot run), each with its
  schema in `contracts/cli-json/` (rule 15):

  - **`norite guild`** — create, show, rename, delete, transfer (M13a), and the audit-log read (M12,
    M14); **`channel`**, **`role`**, **`member`** and **`overwrite`** over the rest of M12 and M13, role
    reorder included.
    These close the largest client gap in the plan: twenty-one routes that no screen and no verb could
    call, found at M15's planning by reading one document against another rather than by anything
    failing.
  - **`norite report`** — file, list, show, resolve, dismiss (M16). The reporter is absent from every
    triage output because M16's API never sends it. A report's `detail` is a stranger's free text and its
    excerpt is content the instance holds under a moderation permission, so rule 19 bites harder here than
    on the names above.
  - **`norite message`** — list, send, edit, delete, and `history` for M16a's moderation read. Distinct from
    M20a, not redundant with it: M20a draws a pane over a page of history and the live stream; these are
    pipeable one-shot calls, and because the CLI and TUI share one command tree (ADR 0026) they are verbs
    M20a's client inherits rather than reimplements. `history` prints what somebody deliberately edited out,
    the one output whose value depends on being shown exactly as stored.
  - **M16b's recording**: the toggle is a flag on the guild update verb rather than a group of its own —
    one boolean on an existing endpoint, where `norite guild record on|off` would be a second way to spell
    a field — and the log is read under `norite guild`. The toggle is owner-only and refused to an Instance
    Admin until M72, so it is the first verb whose refusal the highest tier on the instance can hit; the
    log prints every message in the guild, channels the caller cannot view included, and has no ceiling,
    so its paging matters more than any other list's.
  - **`norite tag`** — create, list, apply, unapply, delete (M17), with `C-c t` already reserved for it in
    `KEYMAP.md` at global scope.

  Rule 19 applies throughout: every guild, channel and role name, audit entry, report, message and tag
  name these print is text a stranger's instance chose, so it goes through `termsafe`. That now includes
  `--json`: `encoding/json` writes C1 controls and bidi overrides raw, so a JSON listing printed to a
  terminal can drive it; every rune `termsafe` would remove is written as a `\u` escape instead, which is
  lossless and inert. Four more questions M17a's planning raised are this milestone's to settle rather
  than settled here: an exit code for an instance's refusal distinct from a crash; one confirmation helper
  for the six verbs that destroy something (guild, channel, role, member, tag, message); ids rather than
  names, since names are not unique and matching them can pick the wrong object silently; and paging
  without an unbounded `--all`, because the recording log has no ceiling.

  **It builds `GET /users/@me/guilds`, which §2 lists and nothing owned.** Without it no verb can tell a
  person which guilds they are in, and every other verb takes a guild id. Uncursored and bounded, like the
  channel and role lists: accounts own at most 50 guilds (M12), joining does not exist until M20a's invites,
  and M72a's joined cap of 100 is already the READY payload bound. **The membership query already exists by
  then**: M18's READY needs "which guilds is this account in" first, so M18 writes the query and this
  milestone adds the REST route over it. This line called READY the query's second consumer until M18's
  planning noticed M18 comes first.

  **The screen half stays open and is named here rather than left implied.** These are command-tree verbs;
  a guild-moderator triage *screen* has no id in `SCREENS.md` and no milestone, and adding one is a
  `docs/design/tui/` change subject to §16's check that a screen id is claimed by exactly one milestone.

  **Planning settled where the socket lives, which nothing had said.** `<state-dir>/daemon.sock` on Unix,
  inside the `0700` directory that already holds the single-instance lock, so a socket file found there
  after the lock is taken is stale by construction; the peer's uid is checked as well, and a path past
  `sun_path`'s 107 bytes (104 on macOS) is refused naming the limit. On Windows a named pipe protects
  nothing by default — its DACL lets Everyone read it, and any account can claim its name first — so the
  daemon creates it as the first instance with an owner-only DACL, and the client refuses a pipe another
  account owns before writing a byte. `$XDG_RUNTIME_DIR` was considered and not taken: macOS has none,
  and a lingering user service can outlive the session that owns it.

  **`norite login` keeps writing the store, which `architecture.md` §2 said it would stop doing here.** A
  login has to work with no daemon running, so crossing the socket would need the store write as its
  fallback — two writers for one credential — and M19's watch already delivers a login to a running daemon
  within the second. §2 is corrected. What the CLI never does is read a token back.

  **The relay refuses three surfaces, not two.** `/auth/*` and `/instance/*` as planned (B1), and
  `/users/@me/sessions`, which lists every device and signs them out: the same credential management by
  another path. `TestEveryContractPathIsDecided` walks `openapi.yaml` and needs an explicit relay-or-refuse
  decision for every path, so the next route is a decision rather than a default. A 401 goes to the
  session and is retried once, only as the same sign-in.

  **The four questions M17a left, answered.** Ids only, digits only, checked before anything is attached
  to, since an id goes into a request path. One confirmation helper for every verb that destroys something
  or gives a guild away, answered by `--yes` and failing as `ErrNoTerminal` without a terminal. Paging by
  `--limit`, `--before` and `--after`, each page carrying the cursor for the next, and no `--all`. And the
  exit codes (C2): 2 a local usage error, 3 the daemon unavailable — not running, not signed in, the
  instance unreachable or throttling — 4 the instance's refusal, 1 anything else. 2 and 4 print without
  the `norite: ` prefix.

  **A verb that prints no object prints `done`**, naming what it did and to what, after `instance invite
  revoke`'s precedent. M48's entry asked whether such a verb should emit JSON at all; for the verbs
  built here it does, and M48 settles the two older commands that still ignore the flag.

  **`--json` is lossless and inert.** One writer escapes, as `\uXXXX`, every rune `termsafe.Block`
  removes, and `termsafe` exports that predicate so the two cannot disagree. `instance invite` moved onto
  it; with `json.MarshalIndent` restored its test fails on a raw override.

  **Every verb is held to two contracts by its tests.** A fake daemon answers through `openapi.yaml`: the
  route and method must exist, the query parameters must be declared, the body must match the request
  schema, and every scripted answer must match the response schema for its status. Each verb's `--json`
  output is validated against its definition, and `TestEveryVerbHasACase` walks the tree in both
  directions. Writing that fake found the CLI decoding an instance's refusal from the top level rather than
  its `error` envelope, which had lost every refusal's message.

  **The review passes, and what each found.** `/security-sweep`: a dispatch with no payload made the
  fan-out's spliced frame invalid JSON and disconnected every watching client, on every such frame a
  hostile instance chose to send; five rejections went to the ledger. `/optimization-review` measured the
  fan-out at about 330 ns and four allocations a client per event, the payload never copied, and changed
  nothing. `/code-review` found fifteen; the ones a script would meet:
  - a mistyped subcommand exited 3 through urfave/cli's help path, which since this milestone means
    "unavailable";
  - a bad flag with no daemon running said the daemon was not running;
  - a daemon still signing in was reported as signed out, inviting a login that would supersede a good
    sign-in — READY now carries `standing`;
  - a socket that could not be opened restarted every five seconds for ever — it exits 4 and the unit does
    not retry it;
  - a READY could pair a new login's account with the old one's guilds.

  `/security-review` reported nothing.

  **The manual pass ran two accounts on two daemons against a real backend**, the whole command-line journey
  below included. It found one thing: killing the daemon under a verb whose request was in flight printed
  one sentence twice and did not say the request might have arrived anyway.

  Depends on M14, M15, M16, M16a, M16b and M17 (the endpoints) as well as M19. Done when: a CLI-side test
  client attaches to the daemon's socket and receives the same DISPATCH events the daemon itself gets from
  the real gateway; a deliberately frozen test client gets dropped without stalling delivery to a second,
  healthy attached client; an attach client's request is performed with the daemon's credential and
  answered, with no token ever crossing the socket, and two verbs run concurrently leave the account signed
  in; and, entirely from the command line, a guild can be created, renamed, given a role and a channel,
  have an overwrite written and its audit log read — a report filed and triaged with the reporter absent
  from every triage output — a channel's backlog read, posted to, edited and deleted, and a message's prior
  versions read by a moderator — a guild's recording switched on and off by its owner and its log paged —
  a tag created, applied to a message in another channel of the same guild, and removed; with `--json`
  output validated against `contracts/cli-json/` and a non-member's refusal reported as a usage error
  rather than a crash. All met:
  - **The first**: `TestAnAttachedClientReceivesWhatTheGatewaySends` runs the real session, gateway client
    and attach server against the schema-validating stand-in gateway, with `daemon/ipc`'s client on the
    socket. The manual pass streamed the real gateway's events to a client the same way.
  - **The second**: `TestAFrozenClientIsDroppedWithoutStallingAHealthyOne`, which with a blocking enqueue
    stalls at 306 of 2,000 events. By hand, 1,500 messages reached the healthy client, none missing, while
    the frozen one was dropped with 4012.
  - **The third**: `TestTwoVerbsAtOnceLeaveTheAccountSignedInAndNoTokenCrossesTheSocket`, against a
    stand-in doing M4's reuse detection, records every byte both sockets carried. By hand, 1,500 sends ran
    eight at a time without a refusal.
  - **The command-line journey**: walked by hand, step by step, and each step has a test against the
    contract-checked fake.
  - **"Reported as a usage error, not a crash"** is met as the presentation: printed without the crash
    prefix, under its own exit code, 4, rather than 2. 4 keeps "the instance said no" apart from "my
    arguments were wrong", which a script retrying or reporting needs to tell apart (C2, decided at
    planning).
- **M20a — First usable client, end to end**: done. Bare `norite` on a terminal opens the client
  (`cli/internal/tui`): home with the account's guilds and channels and a two-step invite redeem, and one
  channel pane drawn live over the attach socket. Guild invites (five routes, migration `000025`, three audit
  verbs, `GUILD_MEMBER_ADD`), `Message.author`, `cli/internal/ops` shared by the verbs and the client,
  `norite invite`, `norite register`, `norite about`, and the first release's pipeline: goreleaser pinned,
  one client archive, cosign keyless over `checksums.txt`. Decisions are in this entry, in
  `docs/architecture.md`, and in `docs/security-ledger.md`.

  **`norite register` was not in this entry**, and writing "Trying the alpha" found it was needed: on an
  instance without a configured provider, the second person this milestone is for could only be created
  with curl. It talks to the instance directly, as `norite login` does, and stores nothing.

  **Neither were the installers.** `scripts/install.sh` and `scripts/install.ps1` set a client up in one
  command, and `scripts/install-server.sh` an instance, after the first person to try the alpha on a second
  machine met an older build with no `register`. They restate the release's archive names and signing
  identity, so they change with `.goreleaser.yaml`. M24's updater and M96's self-hosting documentation
  inherit them rather than replace them.

  What follows is the entry as planned. It describes the smallest thing two people can actually hold a
  conversation in. Bare `norite` on a terminal opens a home screen naming the signed-in account, listing
  its guilds with their text channels, and offering a box to redeem an invite; opening a channel shows one
  pane with a message list, a composer and quit, and ESC returns home. No guild rail, no panes or splits,
  no chords beyond quit, no theming, no scrollback search. Depends on M20 (the socket the client attaches
  to and the `message` verbs it inherits), M15's message endpoints, and M18–M19's dispatch reaching the
  daemon.

  **This is a scheduling change, not a design one.** The screens are already specified in
  `docs/design/tui/SCREENS.md`, and this milestone draws reduced forms of two of them, the shape the
  "screens are drawn finished; milestones are not" rule already governs: the channel pane is a strict
  subset of `1a`, and home is `5b`'s redeem box with `1a`'s channel column folded into one list beneath
  it. `SCREENS.md` gains no screen. M41–M43 then *replace* a working thing rather than introducing the
  first one. This entry said "no channel list" until its planning (2026-10-02): something has to list the
  channels a person can open, and a list is not the rail and channel column M41 draws.

  **Why it exists at all.** The roadmap is ordered by architectural layer, and until this entry the first
  point at which anybody could read a message in a real interface was M43 — with Phase E's thirteen voice
  milestones, a custom SFU and a DSP chain, built entirely before it. The highest-variance work in the
  plan was scheduled before any loop that could tell whether it was worth the cost, and `M25` is openly a
  time-boxed spike to find out whether the phase is feasible at all. Under a layered plan partial
  completion demonstrates nothing; this milestone is what makes partial completion a working, narrow
  product. For a multi-year solo build that difference is not aesthetic.

  **It carries guild invites, moved from M57 on 2026-10-02.** Planning found that no route adds a guild
  member: M20's manual pass made the second account a member with `psql`. So a client two people could
  talk in needs a way for the second person in, and the alpha stays at this milestone rather than waiting
  for M57's DMs. What it builds, and what follows from decisions already taken:
  - **Routes.** `POST /channels/{channel_id}/invites` creates one, needing `PermCreateInvite` on that
    channel, resolved with its overwrites, since the channel is where the joiner lands.
    `GET /guilds/{guild_id}/invites` lists a guild's, needing `PermManageGuild`. Preview, redemption and
    revocation are `POST /invites/preview`, `POST /invites/redeem` and `POST /invites/revoke`, **the code
    in the body, never in a path**. §2 listed them as `/invites/{code}`, and a path is written to every log
    line: ADR 0029's reasoning for M10's instance invites, and ADR 0028's for M9's poll. Revoking is the
    creator's or a `PermManageGuild` holder's.
  - **A signed-in account previews and redeems.** An unauthenticated preview is a browser's concern, for
    Phase O to open; opening it later is additive. The three routes taking a code share a rate-limit
    bucket of their own.
  - **M10's code**: random, from the unambiguous alphabet, normalized as typed, and stored in plaintext for
    M10's reasons. An unknown, expired, revoked and exhausted code all answer one 404.
  - **Redemption is one statement** with every guard in its `WHERE`, sharing a transaction with the
    membership, the joined-guild ceiling and the audit entry. The ceiling is M72a's 100, already READY's
    bound, counted under the per-account advisory lock (slot 4) that guild creation and the ownership
    transfer take. A current member redeeming changes nothing, and does not spend a use.
  - **Ceilings at creation**: live invites per guild, set by the backend part.
  - **Audit (rule 2)**: `invite.create`, `invite.revoke`, and `member.join`, since leaving is already
    audited and a log of departures without arrivals is half a record.
  - **Events (rule 6)**: `GUILD_MEMBER_ADD` to the guild, and `GUILD_CREATE` to the joiner, which adds the
    guild to their live sessions.
  - **Not built**: §2's `temporary`, which needs presence (M38's), and bans, which do not exist for guilds
    yet (M74).
  - **Verbs (rule 15)**: `norite invite create`, `list`, `show`, `join` and `revoke`.

  **Rejoining, M57's clause until this milestone took the join path.** M13 made `RemoveMember` delete the
  departing member's own overwrites so that a rejoin would not silently restore a deny nothing explained.
  Answered at planning: **the deletion stands, and a rejoin is a clean slate.** That makes
  leave-and-rejoin a way to shed a member-tier restriction, since leaving needs no permission; M74, which
  owns timeouts and is where a restriction meant to outlive a departure belongs, inherits it.

  **Messages name their authors.** Nothing could name another account before this: `Message` carried
  `author_id` alone and there is no `GET /users/{id}`. `Message` gains `author` (`id`, `username`,
  `display_name`) in REST and on the gateway, joined by primary key, and the channel listing, one of rule
  7's hot paths, is measured under the generic plan.

  **History comes over the relay.** M20's entry said this client draws a pane over the daemon's scrollback,
  and the socket has no operation that reads it. The pane fetches one page through the relay, the call
  `norite message list` makes, after attaching for events, and merges the two by id, so a message arriving
  during the fetch is neither lost nor shown twice. Whether a pane reads the daemon's buffer first is
  M43's.

  **Its completion cuts `v0.1.0-alpha`**, the first release (ADR 0033): from here on there is something to
  hand a tester and something a self-hoster can run by name. It is the only milestone the release policy
  fixes to a pre-release label. The release pipeline has never run, so it is dry-run first with
  goreleaser pinned, ships one client archive of `norite` and `norite-daemon` and no GUI stub, and signs
  `checksums.txt` with cosign, keyless, under the release workflow's identity (moved here from M24 on
  2026-10-02; M24 keeps the updater's verification). Every release's notes say how to verify it and that
  the binaries are not OS code-signed. The README gains "Trying the alpha". Its `pre-alpha` status badge
  changes when that tag ships, not before.

  **It also carries the license notice, in its plain-text form.** This is the first milestone at which a
  person can open a client at all, so it is the first at which AGPL §5(d)'s notice has anywhere to go —
  and `6d`, the full About screen, does not arrive until M44's help surfaces exist. What lands here is the
  minimum that is honest: `norite about` printing **this build's** version, revision and source URL,
  stamped at build time so a fork's own build names its own source, and the Appropriate Legal Notices —
  the copyright, the licence, the absence of warranty and where the terms are. Beside them it prints **your
  instance's** §13 offer from `GET /api/v1/meta` when a daemon is signed in. The two are different
  obligations about different programs, and this entry once took the first from the second. `norite
  licenses` has printed the third-party set since the relicensing. §5(d) obliges a notice where the
  *original* displays one, so this is Norite setting that baseline deliberately rather than satisfying a
  constraint imposed on it — a client that showed nothing would leave every downstream fork free to show
  nothing too.

  Done when: with the daemon running and signed in, `norite` opens home and a channel opens from it; the
  channel's recent messages render through `termsafe`, each named by its author; a message sent from the
  pane is received live by a second attached client; and the client quits cleanly. A second account,
  invited by the first, redeems the invite from its own home screen and the two hold a conversation.
  Rejoining a guild has a stated, tested answer for member-tier overwrites: a deny is gone after
  leave-and-rejoin. And `norite about` reports a revision that resolves in the repository it names.

- **M21 — Config file**: the shared TOML config at `~/.config/norite/config.toml`
  (on Linux and macOS, under `$XDG_CONFIG_HOME` instead when that is set; on Windows always
  `%APPDATA%\Norite\`, where `XDG_CONFIG_HOME` is not read), namespaced `[shared]` / `[tui]` /
  `[gui]` — there is no `[cli]` section, because the scriptable command tree has nothing to style and the
  section that once carried that name was always about chords and colours (ADR 0026).

  **Programmatic writes keep hand-written comments by editing byte ranges, not by re-serializing.** This
  entry, `architecture.md` §3 and ADR 0010 named "`go-toml` v2 document-editing mode", which v2 does not
  have. What v2 has is `unstable.Parser`, whose nodes carry the byte range they came
  from: a `set` replaces exactly the value's bytes, so everything outside them survives by construction,
  and the result is parsed again before it is written.

  **One atomic-write helper, `daemon/atomicfile`**: temp file, fsync, rename, and an fsync of the parent
  directory. There were two implementations to unify, `instanceinit.writeAtomically` (M2) and
  `credentials.writeFileAtomically` (M7), and neither fsynced the directory, so the rename itself was not
  durable across a crash. It lives in the `daemon` module because every writer can reach it there, as
  `credentials` already is. For `config.toml` it follows a symlink to the real file and keeps the file's
  mode, because a config meant to be riced is one people keep in a dotfiles repository.

  **`gofrs/flock` around each read-modify-write cycle from every writer**, on a lock file in the state
  directory named for the config's path — never beside the config, whose directory roams on Windows and
  is often a link into a dotfiles repository — plus a
  re-check immediately before the rename that the file is still what was read: an editor takes no lock,
  and a person's save is the edit that must not be lost.

  **`fsnotify` hot-reload**: the daemon watches directories, never files — the config's, the one that is
  in, and the real file's when the config is a link — and sends attach clients a local
  `DAEMON_CONFIG_UPDATE` carrying no data, signed in or not; each client reads the file again. Every
  dispatch the daemon originates is named `DAEMON_…`, which the gateway never is. The daemon interprets
  nothing on a client's behalf. `norite daemon install` captures `XDG_CONFIG_HOME` into the service
  definition, as M3 does the state home, or the service watches one file while a shell writes another.

  **`contracts/client-config.toml`** lists every key the file may hold, each marked portable or
  machine-local and with the milestone that gives it a consumer. Two keys are live here, both read by the
  M20a client: `[tui.colors]`, overrides for its five colour roles as an ANSI index or `#rrggbb` — the
  shared theme spec, proved by a consumer, with theme files, glyphs, borders and density left to M45 — and
  `[shared] clock`. The keys later milestones use (`[tui.keys]`, the theme name, layout) are listed so the
  format is settled, and nothing reads them until M44, M45 and M41 do. An unknown key is kept and warned
  about, never refused, because an export from a newer client is read by an older one.

  **`norite config path|get|set|unset|export|import`**, working with no daemon running. Export covers
  `config.toml`'s portable keys only. An imported file is text from a stranger: bounded before it is
  parsed, shown and confirmed before anything is written, refused if it sets a machine-local key, and
  merged key by key keeping the target's value unless `--overwrite`.

  **The daemon-owned state file**, `state.json` in the state directory, never hand-edited and never
  exported. It holds the same-machine toggle here; the voice breadcrumb (M36, `voice_call`) and plugin
  grants and hashes (M89) join it. **The same-machine TUI/GUI separate-config toggle** is
  `norite config split` / `unsplit`, requests to the daemon, which is the state file's only writer: split
  copies `config.toml` to one file per client, and unsplit reconciles them onto it: each client's own
  section from its own file, and `[shared]` key by key, the more recently written file winning a conflict
  there and neither client's other settings dropped. Nothing is deleted: the split files and
  the `config.toml` they replace are kept as `*.before-unsplit`. While split the config verbs mean the
  terminal client's file, and `--client gui` the other. The two requests are the first the daemon answers
  itself rather than relaying, under `/@daemon/` on the existing request frame (`architecture.md` §3). The
  GUI that reads the second file is Phase K's.

  Done when: hand-editing the config file in a text editor while the daemon runs changes an open client
  without a restart; `norite config set` leaves every byte outside the value it changed as it was; two
  near-simultaneous writers do not race, and a save from an editor between a writer's read and its rename
  is not lost; a `set` through a symlinked `config.toml` changes the file the link points at; flipping the
  same-machine toggle on and off preserves both files' customization; and `norite config export` on one
  machine followed by `norite config import` on another carries the portable keys over without disturbing
  the target's own settings.
- **M22 — Local bot-automation port**: a second listener in the daemon, TCP on `127.0.0.1` only, for
  scripts that are not first-party clients. Its trust tier is a secret, never the OS account (rule 16,
  ADR 0017): a script presents the port's per-session secret and a scoped `api_tokens` value (M4), and
  what it may do is what that token may do. The daemon forwards the script's token and never its own, so
  the port lends nobody first-party reach.

  **Two secrets answer two questions.** The port secret, minted for each run of the daemon and kept in
  `automation.json` in the state directory (`0600`), says this process may use this daemon's port. It
  grants nothing on the instance. The API token says what the script may do there, and the daemon neither
  stores nor logs it. A script gets the address and the secret from that file, or from its environment
  when started with `norite automation run -- <command>`; neither is ever printed or passed as a flag.

  **The port speaks the attach socket's framing**, 4-byte-length-prefixed JSON (ADR 0010), with frames of
  its own: one that carries the secret and the token, then requests and responses naming a method, a
  path and a body, as the relay's do. The paths are the REST API's, under the relay's own rules and
  refusals, and `/@daemon/` is refused: the daemon answers none of its own requests to a script.
  `norite automation request <method> <path>` speaks it for a shell script, taking the token from
  `NORITE_API_TOKEN`. A browser cannot speak it at all, since an HTTP request's first four bytes read as
  a frame length far past the bound.

  **The instance writes the tag, from the actor.** Planning found nothing said who does, and that a tag
  the daemon asked for is one a script avoids by sending the same request to the instance directly, which
  an API token has been able to do since M15. So a message sent by an API token is `messages.type` 1
  whichever way it arrived, an edit by a token marks the message, and nothing unmarks one. A client that
  signs in as its user, first-party or not, is a user actor and is never tagged. What the tag cannot
  say: an account's owner can script their own signed-in session, and that reads as typed.

  **Bots get no event stream**, here or later. The gateway refuses API tokens (M18) and the daemon's
  stream is everything the account sees; a script reads over REST.

  **Closed until asked for.** `norite automation enable|disable|status`, requests to the daemon under
  `/@daemon/`, which keeps the switch, the port number and the instance it was enabled for in `state.json`
  (M21). The port serves that instance only: a token is a credential for the instance that minted it, the
  daemon cannot tell which that was, and a sign-in to a second instance must not send it the first one's
  tokens. The port is 7717 unless
  `enable --port` says otherwise. A port already taken is not walked past: the listener stays closed and
  the log and `status` say why, because a script would not find a port the daemon moved to.

  **`norite token create|list|revoke`**, because nobody could mint a token from this client: there was no
  verb, and the relay refused all of `/auth/*` (M20). It now reaches the three `/auth/tokens` routes and
  nothing else there. The value is shown once.

  **The M20a client draws `AUTO`** as the last word of a type-1 message's header, after the time, and
  `norite message list` ends its line with the same word. Not straight after the author: a display name
  is the account's to choose, and `Bob AUTO` typed by hand would read as Bob's script. The author colour
  `TOKENS.md` gives bots and webhooks is M60's.

  Done when: a shell script holding a scoped token minted with `norite token create` sends a message
  through the local port, and it is drawn tagged as automated in another account's client; the same token
  sent straight to the instance is tagged the same; a wrong port secret, a token lacking the scope and a
  request while the port is disabled are each refused; and a message the same account types in its own
  client is not tagged.
- **M23 — Daemon lifecycle polish**: the service, the log and the stop, finished. M3 built the service
  definitions, the rotating log and a limit raise; what was missing was a way to read the log, a stop the
  daemon performs itself, a service that works on Windows, and proof of any of it.

  **Planning corrected four claims** (2026-10-09), by reading M3's code against this entry.
  - *The `RLIMIT_NOFILE` raise never raised anything.* Go's runtime has raised the soft limit to the hard
    one at start since 1.19, so M3's `raiseFileLimit` returned early on every platform. Measured: a program
    started under `ulimit -Sn 256` saw 524287. The "256 on macOS" hazard does not exist for this binary.
    The function is removed, and deliberately not repaired: a program that calls `Setrlimit` itself makes
    Go stop restoring the original limit for children, and the voice-worker (M28) would inherit the raise.
    What bounds the daemon's handles is its own caps.
  - *"Auto-install" was defined nowhere.* It means: the installers register and start the service (on
    Linux and macOS; on Windows only when asked, see below), and `norite login` on a terminal, finding no
    daemon and no service, offers to. Never without asking, and no command starts a daemon by itself.
  - *The unit's `After=network-online.target` did nothing.* The user manager has no such target. Removed.
  - *"Survives a reboot" means "is back at the next login"*, as ADR 0010's "running from login" says. On a
    machine used only over SSH the systemd user manager stops at the last logout, and the daemon with it.
    `norite daemon install` says whether the account lingers; `--linger` asks `loginctl` for it. Not the
    default.

  **`norite logs tail`**: the last lines of the daemon's log (`-n`, default 50), `--follow`, `--level`,
  text or `--json`. It works with no daemon running, which is when the log is wanted, reads into the newest
  backup, and never holds the file open between reads, because rotation is a rename and Windows refuses to
  rename an open file. The log is a file a person can edit: every line is bounded and sanitized (rule 19).
  One exported function says where the log is, for the daemon and the CLI alike; on macOS that is
  `~/Library/Logs` however the daemon was started. A fatal crash is written to `daemon.crash.log` beside it
  (`debug.SetCrashOutput`). The file is one run's: the next start sets it aside as `daemon.crash.1.log` and
  says in the log that the previous run crashed, which is where `logs tail` shows it.

  **A stop the daemon performs**: `POST /@daemon/stop` on the attach socket, first-party tier only (rule 16;
  the automation port refuses `/@daemon/`). The daemon stops as it does on SIGTERM and exits 0. `norite
  daemon stop` and `restart` ask the socket first and the service manager second. On Windows the only other
  stop is a kill, and a kill between a refresh's answer and its write leaves a spent token on disk (M19).
  M24's binary swap needs the same request.

  **Windows**: the task is an XML definition with a logon trigger for this user, no battery condition, no
  time limit and a restart on failure, where `schtasks /SC ONLOGON` took a laptop's defaults for a short
  job. **It has not been run on Windows from this branch unless the PR says so**: the definition and the
  command lines are asserted through `Runner`, and `install.ps1` therefore still registers the task only
  with `-AutoStart`. Making that the default is one line, owed once somebody has watched it work.
  **M24's pass in a Windows VM watched it, and made it the default.**

  **The console window is left as it was**, open while the task runs. Two ways of removing it were written
  and neither kept. A windowless build stops the daemon printing in a tab. Letting go of the console
  (`FreeConsole`) was built and then taken out by `/code-review`: Windows tells a program that the user is
  logging off through its console, so a daemon without one is killed at every logoff and shutdown where
  it now gets to stop, which is the spent-token kill the stop request exists to prevent, on the commonest
  path there is. Hiding the window and keeping the console is the candidate, and needs a Windows machine.
  **Done at M24**, which had one in a VM: the task runs the daemon in `conhost.exe --headless`, a console
  with no window, and a sign-out and a shutdown were both seen to stop it cleanly.

  **`norite daemon status` also asks the socket**: version, standing, and "running, started by hand" where
  the service manager knows nothing. A daemon that answers is exit 0 however it was started. `--json`.

  Done when: on Linux, the daemon is running after a real reboot and login with nothing typed; a log driven
  past its size limit leaves the configured number of backups and no more, and a `logs tail --follow` held
  across the rotation keeps printing; the real binary, started with the hard descriptor limit at 256 (a
  soft limit alone constrains nothing, since the runtime raises it), with every connection cap filled and
  pushed past (attach clients, the automation port's served and pending connections), keeps answering, and
  the test fails if a cap is removed; a daemon stopped through the socket exits 0 and is not
  restarted; and `norite logs tail` on a log holding escape sequences and an over-long line prints neither.
  macOS and Windows are covered by command-line tests, and by a manual pass only where the PR says one ran.
- **M24 — Client auto-update mechanism**: the daemon finds, verifies, installs and if need be undoes a
  release of the client. Depends on M23. Rewritten at planning on 2026-10-10; what the entry said before,
  and why it could not be built as written, is the list under "Corrected at planning".

  **Finding one.** Once a day, with jitter, and on `norite update check`, the daemon reads this
  repository's release listing from GitHub: the listing `install.sh` has used since M20a. There is no
  version-check endpoint of the project's own, and an instance cannot be one, since it knows its own
  version and not what has been released. The listing is a hint and nothing more: it is bounded, its tags
  are parsed strictly, and nothing it says is believed until a signature says it too. The request carries
  a `norite-daemon/<version>` user agent and nothing else, and `norite update mode off` stops it.

  **Choosing one.** A candidate must pass all four:
  - **Channel.** A stable install is never offered a pre-release unless it opts in
    (`norite update channel prerelease`). An install that is itself a pre-release is offered them unless
    told `stable`, since the installer installs the newest release of any kind. Either takes the highest
    precedence the instance rule allows, stable releases included. Signed out, a daemon updates by
    itself all the same, a pre-release too. The cost is accepted: an install pinned to an instance's
    release candidate can be moved past it before its first sign-in, and is then reinstalled at that
    version with `norite update mode notify` set.
  - **Order.** Higher precedence than what runs, under SemVer §11: a pre-release sorts below its release,
    build metadata is ignored. The comparison lives in `gatewayproto`, beside the parser.
  - **The instance.** `gatewayproto.Check(instance, candidate)` must pass, the handshake's own function
    (M20's rule): while MAJOR is 0 that is the instance's MINOR, and for a pre-release instance the
    identical version. The daemon knows the instance's version from HELLO, including when HELLO refused
    it, which is the case where the update is needed, and a refused HELLO asks for a check at once
    rather than at the next daily one. Signed in to an instance not yet heard from in this run, nothing
    is chosen. Signed out, the daemon's own version stands in for the instance's, so only patches are
    taken.
  - **Not known bad.** A version this installation rolled back from is not offered again.

  **Verifying it.** `checksums.txt`, its Sigstore bundle and this platform's client archive are
  downloaded into the state directory, each bounded. The bundle is verified with `sigstore-go`, offline,
  against a trusted root embedded in the binary and the identity
  `release.yml@refs/tags/<the candidate's tag>` under GitHub's OIDC issuer: the identity names the tag,
  so one version's bundle cannot stand for another. Then the archive's SHA-256 against `checksums.txt`,
  then `norite` and `norite-daemon` are taken from the archive by exact name. Any failure deletes what
  was downloaded, leaves the current version running, and is reported (fail closed). A release that
  cannot be staged is given up on for that run of the daemon, at once when its signature or its programs
  are refused and after three failed downloads otherwise, so the next check falls back to the newest of
  the others. It is not remembered past the run: the cause may be this install's own root, or its
  network. No flag, file or environment variable changes the root or the
  identity in a release build.

  **Installing it.** The staged daemon is first run with `-version` and must report the candidate's
  version, which stops a binary that cannot start. The daemon then ends its run as a stop request does
  (M23), so an answered token renewal is stored; with its lock still held it sets the current pair aside,
  renames the new pair in, and writes an update record. On Unix the process replaces itself with the new
  binary, keeping its PID. On Windows, where a process cannot do that, it starts the installed version as
  a process of its own, with a hidden console, watches it for twenty seconds, starting it again up to
  twice if it fails in them, and exits 0: a daemon started by hand has nothing else to start it, and the
  task's restart-on-failure cannot see a crash through the console host it runs the daemon in. The task
  does not count that process as its own, so it runs outside the task until the next logon, and
  `norite daemon status` says so. A swap interrupted half-way is finished or undone from the record at
  the next start. Once Phase E exists, applying is deferred while a voice session is active
  (`architecture.md` §6); the seam is built here.

  **What a restart costs a script.** The port for scripts mints its secret per run (M22), so a daemon
  that restarts to install a release closes every script's connection and opens the port under a new
  secret: a bot started with `norite automation run` has to be started again, as after any restart of
  the daemon, and with the mode on `auto` that moment is the updater's to choose. Accepted for M24:
  `norite update mode notify` puts the moment back in a person's hands. Deferring an update while a
  script is connected would let one long-running bot hold every release off for good.

  **Undoing it.** The first thing the daemon does at start is read the update record. A start that finds
  two unconfirmed starts before it, or the previous run's crash file (M23), restores the pair set aside,
  records the version as bad and starts that. A run that stays up ten minutes confirms the update, and
  until one has, no other release is installed over it: the pair set aside is its predecessor's.
  Rollback is not an exception to the order rule, because it is not an update: it restores what this
  installation already ran and never accepts an offered version.

  **Which installs.** Only one the installer scripts made, which leave a receipt naming where the two
  programs are. Any other install, a package manager's or a checkout's, checks and says so and never
  writes a binary. A `dev` build does neither. `auto` is the default for a receipted install, said by the
  installer with how to change it; `notify` checks and waits for `norite update apply`; `off` asks
  nobody. The mode and the channel are set with `norite update mode|channel` and kept in the updater's
  own record in the state directory, not in `config.toml`: they are this machine's and the daemon's own,
  as the port for scripts' switch is, and the daemon interprets nobody's config file (M21).

  **Platforms.** Linux and Windows are each walked in a VM. The Windows walk was to be the author's on a
  real machine, and the first try there found the guide written for it hard to follow, so it ran in a
  Windows 11 VM instead, with M23's task, which that milestone never ran. It passed, so `auto` is the
  default there as everywhere, which had waited on it, and `install.ps1` registers the task by default.
  macOS checks and notifies and does not apply, no Mac being available; its guide says so.

  **Surface.** `norite update status|check|apply` with `--json`; a line in `norite daemon status`; five
  requests under `/@daemon/update`, the attach socket's tier and refused by the port for scripts
  (rule 16); a `DAEMON_UPDATE` dispatch; one line in the terminal client (`7a`'s health block, and until
  M42 draws that, home). The GUI's half is M78's.

  Done when: against a real signed pre-release cut from this branch, a daemon one version lower installs
  it and is running it, with no network call beyond the listing and the downloads; an unsigned release
  and a downgrade are each refused and the current version keeps running; and a release that crashes at
  start is rolled back to the previous pair and not offered again. The last three are walked by a test
  with real daemon binaries on a signer of the test's own, which only a build tag reaches
  (`norite_testrelease`), since a crashing release signed by the real workflow would be a public one; a
  test holds a build without the tag to containing none of it. The real verifier is tested against the
  published alpha's bundle and against an authority made in the test.

  **Corrected at planning.**
  - "Version-check endpoint polling" named an endpoint nobody serves. It is GitHub's listing, a daily
    call to a third party, which ADR 0020's "no phone-home dependency" was written about Sigstore and had
    not considered for the check itself. ADR 0020 is amended.
  - `gatewayproto` parsed versions and could not order them.
  - Nothing said who rolls back, and a binary that crashes at start cannot be trusted with all of it:
    hence the run with `-version` before the swap. A crash before `main` after that run passed is not
    covered (ledger).
  - The note inherited from M23 had "the old binary" ask through `POST /@daemon/stop`, which fits an
    updater outside the daemon. The daemon updates itself (ADR 0020) and ends its own run with the same
    cancellation. The rule that note protects holds: never the service manager's stop.
  - The embedded root goes stale when Sigstore rotates a key. `just trusted-root` regenerates it, CI
    fails when it is behind, and an install that outlives a rotation without updating fails closed and is
    told to reinstall (ledger).
  - "Surfaced in CLI/TUI/GUI" had no screen and no GUI.

  **This is the last milestone of Phase D, so its completion cuts `v0.1.0`** (ADR 0033), after
  `v0.1.0-rc.1` from this branch. Release signing itself moved to M20a on 2026-10-02; what is here is the
  updater verifying against that same identity.

#### Phase E — Voice

- **M25 — Mic-permission and global-hotkey spike (throwaway, time-boxed)**: a prototype determining whether a
  headless voice-worker process can reuse a foreground CLI/TUI/GUI's OS mic-permission grant (especially macOS
  TCC), and whether the headless daemon process can register an OS-wide global hotkey on each target OS
  (including the macOS Input Monitoring entitlement). This produces a written finding, not shippable code —
  its answer determines the exact shape of M32 and the daemon's hotkey-registration approach in M35. Do not
  proceed to M28–M32's detailed design before this completes.

  Done when: the written finding exists and answers both questions per OS — can a headless voice-worker
  reuse a foreground client's mic grant, and can the daemon register a global hotkey — each recorded as
  yes, no, or conditional-on-what, with M32's and M35's shapes chosen from those answers. A spike whose
  output is a document still needs a completion condition, and gating five milestones is the reason.

  **The finding is [ADR 0034](adr/0034-mic-permission-and-global-hotkey.md).** Each answer there says
  whether it was run or read. Answered, in the done-when's terms:

  | | Can a headless worker use the mic, and whose grant is it? | Can the daemon register a global hotkey? |
  | --- | --- | --- |
  | Linux | **Yes, conditional on a seat session**: no gate, no prompt; no device before login | **Yes, conditional on a session**: the portal on Wayland (app id via a `.desktop` file), a grab on X11 |
  | Windows | **Yes**: no prompt today; one device-wide switch; the worker's exe is the one named | **Yes, conditional on an interactive session**: the logon task can, a service cannot |
  | macOS | **Yes, after one prompt naming the daemon**: the worker's use is charged to its parent; a new daemon build is asked again | **Yes, with no permission**: Carbon `RegisterEventHotKey` from the LaunchAgent |

  **No client's grant is reused anywhere**, which is the question as the entry asked it: there is nothing
  to reuse on Linux and Windows, and on macOS a TUI's grant is the terminal emulator's. M32's and M35's
  entries are rewritten from these answers.

  It ran on Linux (the author's Hyprland session, a Fedora 44 KDE VM, Xvfb), on a Windows 11 Pro 26H2
  VM, and on the author's Mac (macOS 27.0, Apple silicon), with throwaway pure-Go probes kept outside the
  repository.

  **Corrected at planning**, by reading this entry, §6, §17 and ADR 0012 against the hotkey library's
  source and the release configuration:
  - **The library M35 named cannot build into the daemon.** `golang.design/x/hotkey` keeps its Linux and
    macOS halves in cgo files, and the release builds the daemon with `CGO_ENABLED=0`. A program using it
    compiles for Windows and fails to compile for the other two.
  - **On Linux it is X11 only**, and the commonest Linux desktops are Wayland, the author's among them.
  - **On macOS it needs Accessibility, not Input Monitoring.** It uses a `CGEventTap`; the documents named
    the other permission.
  - **"The foreground client triggers the prompt" names the wrong program on two OSes.** On Windows the
    program attributed is the one that opens the device; on macOS, TCC asks about the responsible process.
    A terminal's TUI would put the prompt on the terminal emulator.
  - **A daemon started at boot has no session.** With M23's `--linger`, the daemon starts before anybody
    logs in, and neither the audio devices nor a desktop's shortcut service exist yet.
  - **KEYMAP's `C-space (hold)` assumes a key release a terminal does not send.**
  - **M29 names a codec as the capture library.**
- **M26 — Pion SFU core**: the SFU's room and connection model, admission by DTLS fingerprint, and
  codec- and track-kind-agnostic RTP forwarding over pre-allocated slots, built generically from day one
  so M105–M107's video is additive, not a redesign. In `backend/internal/voice`, which `norite-server` does
  not start until M33. Rewritten at planning on 2026-11-02; what the entry said before, and why it could
  not be built as written, is the list under "Corrected at planning".

  **The control interface.** The SFU's half of ADR 0023's control channel, which M116 carries over mTLS,
  settled whole here because changing it after that changes a wire protocol:
  - `Provision(room, user, conn, issued, offer)` returns the SDP answer. `conn` is an id the backend mints
    per connection, so one user may hold two (a second machine, M105's video connection); `issued` is a
    snowflake taken when the backend authorized it.
  - `Evict(room, user, cutoff)` closes that user's connections provisioned at or before `cutoff`, and
    refuses a `Provision` issued before it and delivered after it: M18's cutoff, for a kick and a join
    resolved concurrently and delivered in the wrong order. A cutoff is kept for the provision timeout,
    after which the late provision is refused anyway.
  - `EvictConnection(conn)` and `CloseRoom(room, cutoff)`, each refusing a provision it outran, as
    `Evict` does; and `SetExclusion(room, receiver, users)`: a per-receiver
    set the server controls, which wins over the client's own pin, empty until M70.

  **Admission.** The client's SDP offer is relayed whole (ADR 0023, amended here) and validated on its
  structure: under 12 KiB, so op 4 fits the gateway's 16 KiB inbound frame at M33; media sections by kind
  within their bounds and one data channel; one fingerprint; `a=setup:actpass`; bounded candidates.
  Attributes the SFU does not act on are ignored and never echoed, since the answer is built from the SFU's
  own configuration. DTLS refuses a peer whose certificate is not the offer's fingerprint. A provision not
  connected within about 30 seconds is dropped.

  **Forwarding.**
  - **Tracks, not participants.** A connection sends a bounded number of tracks, each of a kind; at M26
    the one kind admitted is audio, one track. Nothing is keyed by "the participant's track", and the loop
    moves RTP without reading a payload.
  - **Slots.** A receiver gets N pre-allocated slots per kind plus one data channel, N chosen by the client
    within a bound and echoed back, so a join, a leave or a speaker change is a message and never a
    renegotiation. A slot keeps one SSRC towards its receiver; when its sender changes, sequence numbers
    and timestamps are rewritten to stay continuous, and the sender's source id is put in the packet's
    CSRC. The data channel and the media are not ordered against each other, so attribution is by CSRC,
    exact to the packet.
  - **RTCP is terminated per hop**, in each hop's own SSRC and clock; nothing from one hop is forwarded
    into another. Header extensions are stripped on forward except the audio level. Congestion control is
    per hop, which is the shape M31 needs.
  - **The data channel** opens with a versioned hello (gatewayproto's rule), then carries the slot map,
    pin, drop and cap, each a row in `contracts/voice-datachannel.schema.json`. A connection takes no
    part in its room, sending or receiving, until its hello is accepted, and one that never says hello
    is closed at the provision timeout.
  - **Selection.** When senders outnumber slots, the loudest recent speakers fill them, behind the
    server's exclusion and the client's pins and drops. The **active speaker** is the RFC 6464 level,
    believed only while packets flow and only within the sender's rate bound.

  **One UDP port.** Pion's ICE UDP mux carries every connection on the SFU's one port. TURN's listeners are
  M27's.

  **Bounds**, each with a test that plays the hostile peer: participants per room, rooms per process,
  connections per user per room, tracks per connection, slots per receiver, packets per second and bitrate
  per sender, RTCP per peer, one data channel per peer, data-channel message size and rate, offer size and
  candidates, the remote candidates ICE adds for addresses the offer never named, and the provision
  timeout. **Containment**: the self-hosted SFU shares `norite-server`'s
  process, so every goroutine the package starts recovers a panic and closes that one peer, and the offer
  validator, the data-channel decoder and the rewrite path are fuzzed.

  **A harness** in `backend/internal/voice/voicetest`, never in a release: a program hosting the SFU behind a
  plain HTTP endpoint that calls `Provision`, and a client that sends an Ogg/Opus file and writes what it
  receives. The same interface the tests call, so M33 removes nothing. M27 and M29 signal through it,
  being before M33.

  Done when: two test clients exchange real Opus through the SFU, over ICE, DTLS and SRTP, payload-identical
  and continuous, from a committed Ogg/Opus fixture read with Pion's pure-Go `oggreader` (no cgo); a third
  joining costs no renegotiation; a slot changing hands keeps sequence numbers and timestamps continuous
  and the CSRC changes at exactly the new sender's first packet; an unprovisioned peer, another
  fingerprint, an expired provision and a provision older than an eviction's cutoff are all refused; each
  bound holds; and a manual pass between two VMs on one network segment, with no NAT, plays back audio a
  person listened to. A committed benchmark gives packets per second per core and allocations per packet.

  **Corrected at planning**, by reading this entry, §6, ADR 0012 and ADR 0023 against each other and the
  code, then by `/code-review` on the plan:
  - **ADR 0023 settles a forwarding model no milestone built**: slots, the data channel, client-driven
    subscription, speaker-based selection and active speaker. M34's done-when consumed active-speaker
    updates nothing produced, and the obvious reading of this entry, a track per participant forwarded to
    every peer, is the design ADR 0023 rejects by name.
  - **Admission had no shape before M33**, and two test clients admitted any other way would build a path
    M33 must remove. The SFU's half is here; the backend's half (resolving `PermConnectVoice`, op 4) is
    M33's.
  - **Eviction and the control channel were unowned.** The SFU side is here, the callers are M33's, and
    the mTLS transport is M116's.
  - **The documents described a seam that does not exist.** No `MediaCoordinator` and no stub exist in
    the code; op 4 is reserved and closed as an unknown opcode. `MediaCoordinator.AllocateSession` stays
    the backend's seam, choosing an SFU and calling its `Provision`; it gains the offer and keeps
    `supports_video`.
  - **Nothing bounded what the SFU parses**, in a process every user of the instance depends on.
  - **Admission keyed by user, one track per participant, and a slot map alone for attribution** were
    each in the first plan, and each would have been a redesign at M105–M107 or wrong at every speaker
    change.
  - **"Real audio needs cgo" was false**: Pion reads and writes Ogg/Opus in pure Go, so the done-when is
    real Opus rather than bytes shaped like it.
  - **"A UDP range"** in §6, §17 and ADR 0012 is the SFU's one port, with TURN's left to M27.
- **M27 — Embedded TURN plus STUN**: `pion/turn` embedded in the backend (server-side, not the daemon),
  in `backend/internal/voice/turn`, serving TURN over UDP, TCP and TLS and plain STUN Binding, and relaying
  to the SFU and nothing else. Rewritten at planning on 2026-11-03, after a review of the plan; what the
  entry said before, and why it was not the milestone, is under "Corrected at planning". The author's
  direction for this milestone: what can be built now is built now, even unused until later, so it takes
  `norite-server` starting the stack from M33 and the "never start when off" half of M37.

  **What a relay is for.** The SFU has an address the client can reach, and a client behind any NAT,
  symmetric included, reaches it directly: it sends first, and the SFU learns its address from the check.
  A relay serves a network that refuses UDP to the SFU's port, so TCP and TLS are the transports that
  matter. TLS takes its certificate from two files, read again when they change, which are the files a
  reverse proxy or certbot already renews; 443 is where it helps most.

  **The relay reaches the SFU and nothing else.** Its sockets are bound on the SFU's host, report the
  address they are bound to, and send to the SFU's media address alone, IP and port, whatever pion's
  IP-only permission check admits. A client names the SFU by what it announced, a public address or each
  interface's, and the relay sends to the media address whichever it named, answering as that address.
  RFC 6062's TCP relaying is refused, being an open proxy by construction.

  **Credentials** are the TURN REST shape, `expiry:user`, signed with a secret HKDF-derived from the
  instance signing key, so nothing new is configured. They are scoped to the account, not the connection:
  the client gathers its relayed candidate before it makes the offer, and the connection id is minted when
  the offer arrives. Expiry is asked of an Allocate alone, so a credential lives ten minutes while the
  allocation lives as long as it is refreshed. An allocation the SFU sends nothing through for 30 s
  is closed, which is also how one ends after its SFU connection does.

  **The SFU is ICE-lite**: it answers checks and sends none, so no address an offer names is ever sent
  anything. Its remote filter refuses unspecified, multicast, link-local and named metadata addresses,
  loopback outside tests, and admits the relay's own. Its public addresses are configured.

  **Bounds**, each played by a test: allocations in total, per account and per source (IPv6 /64, through
  `ratelimit.AddrKey`; `relay_per_address`, since an organization behind one NAT is many people at one
  source); relay packets and bits per allocation, with M26's strikes; TCP and TLS connections in total and
  per source, both listeners together, with deadlines to authenticate, to finish a handshake and to write;
  and replies to unauthenticated requests, per destination and in total, since each is larger than its
  request.

  **Configuration**: a `[voice]` section, `enabled` off by default until M33. `norite-server` binds the
  media, TURN and TLS ports before migrating when it is on, and none when it is off.

  Done when:
  - a client offering only a relayed candidate, over UDP, TCP and TLS each, exchanges real Opus with a
    client reaching the SFU directly, every payload intact;
  - a relayed client reaches an SFU announcing a public address, and one listening on every interface;
  - the relay reaches no other port of the SFU's host, no other host, and grants no TCP allocation;
  - an expired or forged credential starts no allocation, an allocation outlives its credential, and a
    refused credential writes nothing to the log;
  - the SFU sends nothing to an address an offer names;
  - each bound holds against a test playing the peer;
  - `norite-server` holds the voice ports when it answers its first request and releases them on stop;
  - and a manual pass in unprivileged VMs, one client behind a NAT VM refusing all outbound UDP, relayed
    over TCP and then TLS, the other on an open network. Run in four: the SFU and TURN, the open client,
    the router and the client behind it.

  **Corrected at planning** (2026-11-03), by reading pion/turn, pion/ice and M26's code against the entry:
  - **"A client behind simulated NAT, via TURN alone" tested a relay nobody needs.** Any NAT reaches this
    SFU without one; a network that refuses UDP does not, and that is the test.
  - **pion/turn's default relays to anything**: every peer admitted, a TCP allocation to any port, and its
    REST handler logging every refused username at error level, quoting it.
  - **A credential scoped to the connection could not exist in time**, and one checked for expiry on every
    request would have had to outlive the call.
  - **The SFU sent connectivity checks to every address an offer named**, loopback and the cloud
    metadata address included; ICE-lite removes the sending rather than filtering it.
  - **A Binding response is twice its request and an Allocate's challenge 2.4 times**, measured, which the
    first plan called non-amplifying.
  - **Nothing owned `[acme]`**: its setting said the milestone wiring certmagic would read it, and none
    does. M96 owns it now.

  **Found by `/code-review` on the finished branch**, fifteen findings, every one fixed:
  - **The relay worked only where the SFU announced the address it was bound to.** A permission had to
    name the SFU's media address, and the SFU announces its public address, or each interface's when it
    listens on all of them, the default. Every test and the manual pass had bound one address and
    announced it.
  - **One host could spend every client's unauthenticated replies**, the total being charged before the
    destination's bound refused.
  - **pion logs some of a stranger's packets at error level** before anything here sees them; its lines
    are sampled.
  - **A stream whose allocation ended stayed open**, the check being made once; **TCP and TLS were
    bounded apart**, twice the bound; **a write to a client that stopped reading had no deadline**; and
    **closing the server left accepted streams open**.
  - **Closing TURN before the SFU** kept the SFU's goodbye from reaching a relayed client.
  - **A relay address this host does not have started cleanly** and failed every allocation.
  - **A panic was logged once per server**, not per place; **one in the stream listener's loop ended it**;
    **the allocation events contained none**.
  - **The per-source bounds were fixed in code**, at about ten people behind one address.
  - A UDP allocation counted for a stream from the same address and port, and the harness read a variable
    in an order the spec leaves open.

  **A second `/code-review`, after the security passes, found nine more**, every one fixed: the relay
  served one address family while pion, and Pion's client, choose an allocation's family from how TURN
  was reached, so a client over IPv6 was refused every allocation (it relays in both now, on the
  default); public addresses in one family made the other family's announced addresses unknown;
  unauthenticated replies stayed at twenty a second whatever `relay_per_address` said; the stop on an
  address the host lacks never matched on Windows; the host's addresses were reread on a packet's path;
  closing waited a fixed time rather than for the relays to fall quiet; a certificate reload held every
  TLS handshake behind it; the harness advertised TLS it had not bound; and the README promised the
  relay closes after ten minutes, which a refreshed allocation does not.
- **M28 — Voice-worker subprocess and IPC**: the daemon spawns the worker on demand (via `os/exec`) when
  joining a voice channel, and tears it down on leave. Daemon↔worker control-plane IPC uses pipes the
  child inherits, framed with the 4-byte-length-prefix-plus-JSON scheme of the daemon↔CLI/TUI/GUI socket
  (M20). Done when: joining voice spawns the worker, leaving voice cleanly tears it down, and the daemon
  detects a worker crash via the closed pipe.

  **Planning (2026-11-03) found the entry had no caller and a stdout a C library could write into.**
  - Nothing could ask the daemon to join before op 4 (M33) and the verbs (M34), so this milestone takes
    M34's join, leave and the call state's first shape.
  - The worker connects to the SFU now. A WebRTC connection is pure Go, so it is built here, and M29 adds
    the audio.
  - Before M33 the daemon reaches the SFU through a `Signaler` seam, whose one implementation is M26's
    harness. It is compiled in only under the `norite_voiceharness` build tag. Without it, a join is
    refused before anything is spawned.
  - **The protocol is on two pipes of its own, not stdin and stdout.** From M29 the worker links C
    libraries, and a `printf` in one would land mid-frame. On Windows, rerouting descriptor 1 afterwards
    does not move the C runtime's. `ExtraFiles` on Unix and `AdditionalInheritedHandles` on Windows hand
    the child two more. Its stdin is the null device, and its stdout and stderr go to the daemon's log.
  - **The worker is the daemon's least trusted peer.** From M29 it decodes a stranger's audio in C, so
    every frame it sends is bounded, rated and strictly decoded, and the first violation kills it. A
    third trust tier, beside ADR 0017's two.
  - **It gets an allow-listed environment**, since a daemon started by hand holds its shell's.
  - **It exits when its control pipe closes**, which every way the daemon ends produces. A worker left
    behind would hold the microphone.
  - **It has no release of its own.** `norite-voice` is in the client archive beside `norite-daemon`, it
    goes wherever the daemon goes, and the daemon's updater stages, smoke-runs and installs it with the
    other two.
  - **What its reviews found.** Its `/security-sweep` found that the pipe's bounds do not confine an
    exploited worker, which runs as the account, so M29 owes the decision on OS confinement. Its second
    `/code-review` found that a call must end with the session's sign-in and not the gateway connection's,
    which a sign-out made while the instance is unreachable never reached.
- **M29 — Opus audio pipeline**: capture, encode, decode and playback in the voice-worker, with Opus in
  WebAssembly and no cgo ([ADR 0036](adr/0036-opus-in-webassembly.md)); the entry named `hraban/opus` (cgo)
  until planning.
  Depends on M25's finding for how mic access is actually obtained. Done when: two voice-worker instances can
  exchange intelligible audio through the SFU from M26. Being before M33, they signal through M26's harness.
  The worker attributes received audio by CSRC, as M26 sends it, and resets its decoder and FEC state when
  a slot's CSRC changes. **What it decodes is a stranger's**: the SFU never reads a payload, so whatever
  another participant sends reaches this decoder as they sent it. The decode path is fuzzed here, with
  payloads that are not Opus. **Crash isolation (rule 11) bounds a crash, not an exploit** (M28's
  `/security-sweep`): the worker runs as the account, so a decoder bug that runs code reaches what the
  account reaches, the daemon's attach socket and the credential store included, and the pipe's bounds do
  not stand in the way. This milestone decides, before it decodes anybody's audio, whether the OS confines
  the worker (on Linux, Landlock and seccomp; on macOS a sandbox profile, which must leave TCC's
  attribution to the daemon intact, ADR 0034; on Windows a restricted token or a lower integrity level,
  which must still reach the audio service), or records the risk as accepted in the security ledger with
  the condition that reopens it. Building the confinement may be a milestone of its own, inserted here.

  **From M25 ([ADR 0034](adr/0034-mic-permission-and-global-hotkey.md)):**
  - **`hraban/opus` is a codec and captures nothing.** This milestone chooses the capture library
    (miniaudio through `malgo`, PortAudio, or the OS APIs directly), and that choice decides which OS API
    opens the device.
  - **The worker opens the device in its own process**, and nothing is handed to it. That is the program
    each OS attributes the use to.
  - **The worker's cgo cannot be built where every other binary is.** The release cross-compiles all OSes
    on one Linux runner with `CGO_ENABLED=0`, and cgo for darwin does not cross-compile there without
    Apple's SDK. How the worker is built for each OS is decided here. M28 left it because the answer
    depends on what is linked. M28 builds the worker as a goreleaser build of its own, pure Go, so this
    changes how one build is made, not where the program goes. Check first whether goreleaser OSS takes
    binaries built on other runners.
  - **From M28:**
    - The worker already holds its WebRTC connection to the SFU, signalled by the daemon, and sends
      nothing on its track. This milestone adds capture, encoding, decoding and playback.
    - The worker's environment is an allow-list in `daemon/internal/voiceworker`. The capture library
      chosen here adds what it needs to that list, and nothing else.
    - A C library writing to stdout or stderr reaches the daemon's log and never the protocol.

  **Planned at M29 (ADR 0036):**
  - **Opus is libopus 1.6.1 compiled to `wasm32-wasip1` and run under wazero**, and the worker is built
    with `CGO_ENABLED=0` like every other binary.
    - This answers the release question above: nothing about the release changes.
    - It answers the confinement question for the one piece of C that reads strangers' bytes:
      - the module imports nothing and runs with no host module;
      - its memory is capped;
      - each decoder is its own instance, and a trap discards that instance alone.
    - The `.wasm` is built by a pinned wasi-sdk, committed, embedded, and rebuilt by CI, which fails on a
      different hash. libopus goes in the notices by hand.
  - **Measured before deciding**, on one performance core of a Core Ultra 7 258V, with the same source and
    flags on both sides. The work is 1 encode (64 kbps, complexity 10, FEC, DTX), 3 decodes and a mix per
    20 ms frame.
    - Native: 229 µs at p50 and 270 at p99.
    - WASM with SIMD128: 599 and 678, which is 3.0% of a core against a threshold of 5%.
    - At a call's cadence, WASM adds 0.9 ms at p50 and 1.4 ms at p99 of latency.
    - Compiling the module takes 97 ms, once per call, overlapped with ICE and never cached on disk.
  - **Native stays within reach.**
    - A cgo implementation of the same interface, built from the same shim, sits behind a build tag no
      release passes.
    - The tests run against both implementations.
    - ADR 0036 states the measurement that would switch the default.
  - **Capture is pure Go, one backend per OS:**
    - the PulseAudio protocol on Linux, which PipeWire serves through `pipewire-pulse`;
    - WASAPI on Windows;
    - AudioQueue through `purego` on macOS.

    The test device lives behind a build tag that no release passes, and a test holds `.goreleaser.yaml`
    to that.
  - **Confinement is recorded, not built.** The ledger says the worker runs as the account and the OS
    confines nothing. It reopens:
    - if C or C++ reads network bytes outside wazero;
    - if a native APM arrives (M30);
    - if the module is given a host module that reaches the system;
    - if the compiled module is cached on disk.
  - **Done when, in addition:**
    - **Audio:**
      - Tones cross both ways with an envelope correlation of at least 0.9.
      - The same holds relayed through M27's TURN.
      - With 5% loss injected, it holds at 0.8 or more.
    - **What is sent:** every packet carries the RFC 6464 audio level.
    - **Native against WASM** is measured again on the finished pipeline, in µs per frame at p50 and p99,
      with the start cost and the memory.
    - **Latency:** an automated test measures mouth to ear. The test source emits a click, and the far
      side's test sink stamps when it plays it, on one monotonic clock: on loopback, then with loss and
      jitter, against a budget set from the first run.
    - **The manual pass:**
      - On Linux, this machine against a VM, `pw-link -l` before and after each capture, with latency
        measured through real PipeWire buffers.
      - Windows in M24's VM.
      - macOS on the author's Mac.

  **Built as planned, and each done-when measured.**
  - **Two calls hear each other**: tone 1.000 and envelope 1.000 in process. Relayed through TURN with 5%
    loss, 0.998 and 0.997.
  - **A new sender gets a new decoder instance**, not a reset of the old one (from `/security-sweep`).
  - **Every packet carries its audio level.**
  - **The codec costs, per 20 ms frame and per caller:**

    | | Codec, unpaced | Whole call, at its cadence | Module compile |
    | --- | --- | --- | --- |
    | WASM | 584 µs, 2.9% of one core | 8.6–8.9% | 97 ms |
    | Native | 259 µs | 4.1–4.3% | — |

    ADR 0036's switch threshold reads the first column.
  - **Mouth to ear is 38–44 ms in process.** The test fails past 90 ms, and past 130 with loss and
    jitter.

  **The manual pass found what no test had:**
  - **Every talk-spurt played 440 ms late.** A real microphone's quiet is not digital silence, so DTX
    sends comfort noise, and the jitter buffer started on a stale update. Playing now starts from what
    arrived within the target delay of the newest packet.
  - **Jitter during a sentence was not absorbed** until the next silence. The buffer now deepens at once.
  - **The latency test counted too little**, stamping a click at its frame rather than its sample.
  - **On the Mac, a call was silent: wazero's arm64 compiler mistranslated the encoder.** The cause is
    wazero's, fixed by its #2508 after v1.12.0 and not yet released. Meanwhile:
    - the one file is built at `-Os`;
    - `TestTheCompilerAgreesWithTheInterpreter` holds the compiler's bytes to the interpreter's;
    - CI gained `test-arm64`.
  - **Measured one way, device buffers included:**

    | Setting | One way |
    | --- | --- |
    | Under a VM's PipeWire rules | about 104 ms |
    | Under bare-metal rules | 50–58 ms |

    The one-frame jitter buffer was adopted. 10 ms device buffers were measured worse and rejected.

  **Four `/code-review` rounds raised 36 findings.** 33 were fixed. One was accepted in the ledger, one was
  declined, and one was already fixed. Among them:
  - **A leave could hang or leave the microphone open**: on a stuck decode or encode, or on a device that
    opened late. Close is bounded at 500 ms as a whole.
  - **The jitter buffer handed the decoder a slice of its own ring.**
  - **The watchdog compared on the wall clock.**
  - **A previous sender's tail was played as the next sender's.**
  - **The notices described this machine's build** rather than each OS's. They now read the release
    targets from `.goreleaser.yaml`.
  - **M28's end-to-end test reached the developer's devices** off Linux.

  `/optimization-review` found the audio level's id asked of Pion on every frame. `/security-sweep` found
  the decoder reset above, and put four entries in the ledger. **Confinement is recorded, not built.**
- **M30 — Audio DSP**: RNNoise (noise suppression) plus WebRTC's Audio Processing Module (AEC3 echo
  cancellation plus AGC2 — replacing `libspeexdsp`, ADR 0023), contained entirely to the voice-worker
  binary, wired in this exact order: Mic Capture → AEC → RNNoise → AGC
  → Opus Encode. Done when: a recorded test with background noise/echo shows measurable suppression versus the
  unprocessed pipeline from M29, and a two-party echo test confirms AEC correctly cancels far-end audio (i.e.
  it runs on the linear signal, before RNNoise's non-linear processing touches it).

  **From M29 ([ADR 0036](adr/0036-opus-in-webassembly.md)):**
  - **The worker has no cgo**, since Opus runs in WebAssembly, and the release cross-compiles it with the
    rest. Where the DSP runs is this milestone's decision, and it is spiked before it is designed:
    - RNNoise is C, and compiles to WASM the way libopus did.
    - The APM is C++ with abseil.
  - **Measure each in WASM against native**, as M29 did, before choosing.
  - **A native component brings back what ADR 0036 avoided:**
    - the release problem, which is building cgo for darwin from a Linux runner;
    - the ledger's confinement entry, which names a native APM as its reopening condition.
  - **A module in WASM is only as correct as wazero's compiler on each architecture**, which M29 found
    wrong on arm64. Any module this milestone adds gets the codec's differential test, compiler against
    interpreter, byte for byte, and runs on `test-arm64`.
  - **When a wazero release carries its #2508**, the worker moves to it and `NSQ_del_dec.c` loses its `-Os`
    (ADR 0036). Whichever milestone is open then does it.
  - **The DSP adds latency to a path measured at 38–44 ms in process.** The e2e test's budget is weighed
    against the sum.

  **What M30 found and decided** ([ADR 0036](adr/0036-opus-in-webassembly.md) as amended):
  - **Both run in WebAssembly, in one module that imports nothing**, and the worker still has no cgo. The
    threshold set before measuring was 10% of one core, unpaced; the chain costs 5.05%, after a SIMD128
    port of RNNoise's kernels that is bit-exact against its plain C and held to it in CI.
  - **The order lives in Go**: the APM's own chain has no place for RNNoise between AEC3 and AGC2, so the
    module exports each component and the worker calls them in the entry's order. A test fails when two
    are swapped: far end alone, AEC first removes 42–45 dB, the other order 21–29.
  - **The DSP adds 28.9 ms**, RNNoise 20 of it. Mouth to ear in process is 69–73 ms, so the budget went
    from 90 ms to 120 ms, and 160 ms with loss, and its test runs without `-race` beside the two
    differential tests, which the race detector slows eighteenfold.
  - **Nothing may be dropped before the DSP**, since AEC3 pairs the two directions by count: M29's
    drop-oldest queue left 13 dB of echo canceled under a starved sender. The encoder skips instead, and
    each captured frame is stamped with what had been played, so a sender behind never renders ahead,
    which AEC3 answers by resetting.
  - **What fails drops the DSP for the call and does not end it**, because the reference is a stranger's
    audio: a trap, an error, and a DSP too slow for real time. A call that never returns ends the call,
    as for the codec.
  - **The settings are three `client-config.toml` keys**, on by default, carried in the join's body (the
    ledger's prefix entry, reopened at M30) and the worker's `Join`. `VoiceStatus` says what the join
    asked.
  - **The audio level is computed after AGC2, and V follows RNNoise's voice probability**, which runs
    whatever the settings.
  - **AGC2 starts from no gain.** Its default 15 dB raised the echo canceller's residue while nobody
    spoke, which the manual pass found in two VMs whose loopback delay wanders: with everything on, the
    echo was 17 to 21 dB below what was played where AEC and RNNoise left it 92 dB below. From no gain it
    is 59 to 81, and `TestAGC2StartsFromNoGain` holds it in a room whose delay jumps.
  - **The pass also found the help naming keys `norite config` refuses**: `voice.echo_cancellation` where
    the verbs take `shared.voice.echo_cancellation`. The help and the warnings now name them as the verbs
    do.
  - **The manual pass ran in two VMs only.** A real room, with real speakers and a microphone, has not
    been walked.
- **M31 — Adaptive bitrate and congestion control**: the SFU's transport-wide (TWCC) feedback wired into
  the encoder's runtime bitrate control through M29's shim, audio-only, no simulcast. It named REMB beside
  TWCC until M31, which found nothing that produces one.
  Depends on M26, M29, and M30. Done when:
  a simulated packet-loss/bandwidth-constrained test shows the encoder's bitrate measurably drop and recover
  in response, rather than staying fixed regardless of network conditions. M26 terminates RTCP per hop, so
  the feedback the encoder reads is the SFU's on the sender's hop, not a receiver's forwarded through it.

  **From M29:**
  - **10 ms frames would save about 10 ms each way**, at twice the packets. M29 measured 10 ms *device*
    buffers alone and rejected them: two device blocks per 20 ms frame make packets leave unevenly, and
    the jitter buffer paid 20 ms for the 10 saved. Frame size is weighed here, with the bitrate.
  - **Complexity is the cheaper CPU lever.** Complexity 6 brought a call from 8.6% to 7.3% of a core,
    while 8 changed nothing (ADR 0036).

  **As built:**
  - **The controller is the worker's own** (`voiceworker/internal/congestion`), not pion's GCC.
    - **How it reads the queue:** it reads the queue each packet waited in, as the packet's arrival minus
      its departure, against the smallest such delay in the last ten seconds.
    - **How it moves:**
      - past 60 ms of queue, it backs off 15%;
      - under 20 ms, it climbs 15% a second of speech, credited per packet, while the current
        talk-spurt loses at most 10%;
      - loss brings it down when a queue is standing, or past 25% with none, judged on the 50 packets
        sent since the last decrease;
      - loss below that sizes the FEC instead, through the shim's new `shim_set_loss`.
    - **Bounds:** the floor is 16 kbps, and the ceiling is the call's 64.
    - **Where the numbering lives:** the sender writes the transport-cc extension itself and notes each
      departure. No interceptor is added.
  - **The spike measured GCC against a UDP shaper and found it unusable for audio** in pion/interceptor
    v0.1.51.
    - **Its loss half is inert.** It clamps its own rate to a hardcoded 100 kbps floor, so no loss moved an
      audio target.
    - **Its delay half lets a queue stand.** It reads a trend, and a full drop-tail queue has none: under
      a 64 kbps bucket it left 190 ms of queue, against 214 with no loop.
    - **Its callback is unordered.** It fires on a new goroutine for each change.
    - **And the fear that started the spike was wrong the other way round.** GCC's target did not collapse
      in DTX; it *rose* in silence, from 41 to 70 kbps, into a link carrying 40. So the controller climbs
      only while packets flow.
  - **The done-when is `TestTheBitrateFollowsAConstrainedLink`.**
    - **The setup:** an uplink is shaped to 64 kbps for 20 s and then lifted, through a UDP shaper that
      the SFU's answer is rewritten to name. M27's `public_addresses` refuses loopback, rightly. The
      speaker reads M30's recording aloud.
    - **With the controller:**
      - the encoder comes down to 35–37 kbps;
      - the queue stays at 31–45 ms, with nothing dropped;
      - the bitrate is back at 64 once the link lifts.
    - **Without it:** 279 ms of queue and 13% dropped. That run is the proof that the test can see the
      property.
    - **At the far end:**

      | | Delay added | Frames concealed |
      |---|---|---|
      | With the controller | 180–200 ms | 36–38 |
      | Without | 280 ms | 280–370 |

  - **It found two bugs in M29's jitter buffer, both fixed here.**
    - **A backlog stayed for the rest of the call.** The packets a draining queue delivered bunched stayed
      in the buffer, since DTX's comfort-noise updates keep it from running dry: the far end heard the
      reading 420 ms late. A DTX gap is now cut to the buffer's target.
    - **A buffer at ten frames never started again on a slow link.** On a link carrying 36 packets a
      second, it waited for ten arrivals inside eleven frames. Freshness is now judged by timestamp too.
  - **What the controller leaves is the far end's jitter buffer.** The late packets of the queue's first
    seconds deepen it a frame each, and it sheds one frame every ten seconds (`shrinkAfter`). That is most
    of the 180–200 ms.
  - **20 ms frames cannot go below about 41 kbps on the wire.** Each packet carries 62 bytes that are not
    Opus (architecture.md §17). Longer frames are the lever for slower links, and they are not built.
  - **The SFU's RTCP is a stranger's.**
    - **What is let through:** a guard under Pion's interceptors lets through 50 packets a second, and
      only feedback whose deltas fit its bytes. Pion would otherwise allocate a delta per claimed packet
      before refusing it.
    - **What the controller reads:** 256 statuses of one feedback.
    - **When a packet is malformed,** the reader goes on.
    - The feedback costs 20 µs per packet, about nine a second. The whole call's CPU did not move.
  - **A buffer under about two packets shows no queue** (architecture.md §17): one dropping what queues
    past 35 ms at 64 kbit/s is cut on its heavy loss at the ceiling, then left losing about 17%, which
    reads as random. M31's fourth and fifth `/code-review` rounds tried rules on the loss alone for it,
    and each round found them interacting badly. **What would see it is the delivered rate**: arrivals
    spaced wider than departures mean the link is full at any buffer depth, and the feedback's deltas
    already carry it. That is a design of its own, with its tests and a review, and it is carried to
    M34 beside the downlink, or to an entry of its own.
  - **The downlink adapts to nothing**, by this entry's own scope. A receiver still gets every slot at its
    sender's bitrate. M34's client-driven subscription is its home (architecture.md §17).
  - **The manual pass ran in two unprivileged VMs**, the caller's uplink shaped in its own kernel by a
    `tbf` at 64 kbit/s with a drop-tail queue of about 500 ms.
    - **For the whole call:**

      | | With the controller | `main`'s worker |
      |---|---|---|
      | Opus bitrate | 16–64 kbps, 27 on average | 64 kbps |
      | Queue | 28 ms on average, 280 at worst | 380 ms on average, 498 at worst |
      | Dropped | 0 | 651 packets |
      | Heard at the far end | | about 600 ms later than with it |

    - **Shaped for 20 s and lifted:** the queue reached 486 ms and drained within 3 s, then held at
      0–80 ms. The rate was back after about 12 s of speech.
    - **`netem` loss with no queue** left the bitrate at 64 at 5%, and at 55–64 at 15%, where the FEC was
      sized for the 12% measured.
    - **Not walked:** a real network such as Wi-Fi under load, macOS and Windows.
    - **It found the echo canceller keeping a silent caller sending** while another speaks, which is M30's
      and carried to M35.
- **M32 — Mic permission, real implementation**: built per M25's finding
  ([ADR 0034](adr/0034-mic-permission-and-global-hotkey.md) §1). There is no handoff: the worker opens the
  device itself and no client ever does. The worker reports the outcome of opening it, and the daemon
  carries it as call state (M34). The outcomes:
  - capturing;
  - waiting on the OS's question;
  - refused, with the setting that changes it;
  - no input device;
  - on Linux, no session yet.

  The clients word each one. On macOS the worker asks AVFoundation for the outcome explicitly, because
  samples arriving and a status read once both misled the spike. Titled "Mic-permission handoff" until
  M25, which withdrew the handoff.

  Done when, per OS:
  - **Linux**: first voice use captures with no prompt. With no seat session, joining says so instead of
    failing silently.
  - **Windows**: first voice use captures with no prompt. With "Let desktop apps access your microphone"
    off, the client names that setting. If the per-app prompt Microsoft is testing has shipped by then, it
    names the worker and comes once.
  - **macOS**: first voice use prompts once, naming `norite-daemon`, and the worker captures afterward. A
    refusal names System Settings → Privacy & Security → Microphone.

  **Carried from M25, the author's decision: an Apple Developer ID.** An ad-hoc signed daemon is asked again
  after every new daemon build (run at M25), so without one "exactly once" holds per build, not per install.

  **As built** (planned from a spike in a VM without a seat session, and built as planned except where a
  bullet says otherwise):
  - **The call state is M28's**, not M34's: `ipc.VoiceStatus`, `GET /@daemon/voice` and `DAEMON_VOICE`
    exist. This milestone adds the devices to it, and M34 widens it further.
  - **The speakers are covered too.** With no seat session on Linux they fail as the microphone does, and a
    call that can neither send nor hear would otherwise be joined and silent.
  - **The worker reports through a new op, `OpDevices`**, sent on every change: `microphone` and
    `speakers`, each a state and a reason. The states are `opening`, `open`, `asking`, `refused`,
    `no_device`, `no_session` and `failed`. `refused` names no setting: the client words it for its OS.
  - **A device is `open` at its first frame**, and one that delivers nothing for 2 s is `failed`.
  - **One device failing lets the call go on; both failing at the join end it**, with the microphone's
    outcome as the reason (ADR 0034 §4). Both first answers count, and both must still be failing when the
    second comes. A device that has opened has 10 s from its open returning to give its first answer, past
    which the call goes on whatever comes; an open that fails, and a refusal of macOS's question, are first
    answers whenever they come, and a microphone allowed has its window from its own open, so a slow driver
    or a person slow to answer is never the start's. The worker's ended state names the devices that ended
    the call, which the daemon keeps in its status after that end alone, and each DEVICES report says
    whether the start has been judged with the call going on, which a join waiting on a failing microphone
    answers on.
  - **`norite voice join` waits, at most 3 s, for the microphone to be past `opening`**, and on macOS
    prints that the question is being asked without waiting for the answer. The worker asks AVFoundation
    at its start, beside ICE.
  - **Each OS's decision is a pure function over the OS's answer**, in a file every OS compiles, since CI
    runs Linux alone: an HRESULT, an `AVAuthorizationStatus`, logind's sessions.
  - **Linux, from a spike in a VM** (PipeWire 1.4.2, under `--linger`):
    - With no seat session, the PulseAudio protocol says yes to everything. The default source is the
      monitor of a "Dummy Output", recording delivers zeros, and today's worker sends silence with no
      error.
    - What tells the cases apart is where the worker's stream went: `auto_null`'s monitor is no
      microphone, and `auto_null` itself no output. Another sink's monitor is somebody's choice, desktop
      audio shared or a virtual cable, and counts as a microphone (M32's second `/code-review`). The
      samples decide nothing, since an idle card's are zeros too.
    - The stream moves silently both ways when a session ends or begins, so the worker reads its stream's
      source once a second and reports the change, recovery included. A session ending mid-call changes
      the state and ends nothing.
    - "No session" is asked of logind over D-Bus (`godbus`, BSD-2-Clause, new in `voiceworker`): a
      session with a seat, active, of class `user`. The user's `State` is `active` over SSH alone and
      decides nothing.
  - **A device lost mid-call** is `failed` once it has delivered nothing for 2 s, since no backend surfaces
    an error mid-call (WASAPI's invalidation stops the callbacks), and `open` again if it resumes.
    Following a new default device is carried to M34.
  - **The Developer ID is not taken now** (the author's decision). It is more than a signature, and the
    entry that takes it inherits all five parts:
    - notarizing needs the hardened runtime;
    - under it, the microphone needs the `com.apple.security.device.audio-input` entitlement;
    - wazero's compiler writes executable memory, which needs `allow-jit` or
      `allow-unsigned-executable-memory`, or the codec fails every call;
    - the usage description goes in an `Info.plist` embedded in an `__info_plist` section, which Go's
      linker does not write;
    - **from M34's Mac pass:** macOS's Local Network privacy refuses the daemon under launchd an instance
      on the LAN (`connect: no route to host`), while the same Mac's Terminal reaches it, and switching
      norite-daemon on under Local Network changed nothing. The `Info.plist` needs
      `NSLocalNetworkUsageDescription`, and whether that is enough is to be seen on a Mac. Until then a LAN
      instance on macOS needs the daemon started in a terminal, and `norite setup` says only that the
      instance may be unreachable.

    No macOS runner exists, so signing would be `rcodesign` on the Linux runner. Until then the question
    comes once per daemon build, as ADR 0034 says.
  - **Seven `/code-review` rounds, a `/security-sweep` and an `/optimization-review` shaped the rest.**
    Three rounds patched how the daemon guessed what the worker had decided, each opening the next case, so
    the worker says it:
    - **the ended state names the devices that ended the call**, and the daemon keeps those, never the
      last DEVICES it read;
    - **each report says whether the start is judged with the call going on**, which a join waiting on a
      failing microphone answers on.

    The rest:
    - **The start is judged only on what the backends answered**, never on silence, and each device's window
      runs from its own open returning.
    - **Where keeps one PulseAudio client a stream**, where it made one each second; logind is asked over one
      kept system-bus connection, its answer shared and kept 5 s, and only logind's own words for a session or
      an account gone count as gone.
    - **A question given up as the call is left is no refusal**, and the media stops before it is given up,
      so a yes then opens no microphone. Giving it up does not take macOS's prompt off the screen:
      AVFoundation's request has no cancel.
    - **An inactive session of the account** is no device, not no session, and macOS's restricted is worded
      as a policy, not a setting.

    The sweep's three rejections are in the ledger: the system bus the account's environment names, a
    worker publishing the call state at the pipe's rate, and another client of the account claiming the
    worker's process id, which was judged again once the stream's place came to decide a call's end.
  - **The manual pass ran in two unprivileged VMs.** A KDE Plasma guest on PipeWire 1.4.2, after the build
    and again after the second, third and seventh reviews, and Windows 11 build 26300.9457:
    - **Linux:** joined at the desktop with no prompt, wired to the card; with the seat session ended, the
      join fails saying the account is not logged in at the machine; logged out mid-call, the call stays up
      and says so, and logging in again brings both devices back; a capture moved to another sink's monitor
      stays a microphone, and one moved to a null sink named `auto_null` does not.
    - **Windows:** joined with no prompt, `norite-voice` listed by Settings; with "Let desktop apps access
      your microphone" off, the join names it and the call listens. The refusal is `IAudioClient::Initialize`
      answering `E_ACCESSDENIED`, and the per-app prompt Microsoft is testing has not reached that build.
    - **A gotcha for the next pass:** WirePlumber keeps a moved stream's target
      (`~/.local/state/wireplumber/stream-properties`), so a pass that moves a stream undoes the move, or the
      next call opens where the last test left it.
    - **Not walked:** macOS, on the author's Mac with the AVFoundation spike (S2), until M34's end, where
      the kit's legs A to E passed (M34's entry); a PulseAudio server rather
      than PipeWire, and a desktop other than KDE; a device unplugged on real hardware.
    - **Left:** after a call ended for want of a session, `norite voice status` says the reason twice, in
      "The last call ended" and the line after it. On Windows a refusal names the desktop-apps switch
      alone; a build with the device-wide switch above it on that page would need the wording widened.
- **M33 — Voice signaling, real**: op 4 (Voice State Update) and `VOICE_SERVER_UPDATE`, which do not
  exist yet: op 4 is reserved and a client sending it is closed as an unknown opcode. `norite-server`
  has started the SFU and TURN since M27, when `[voice] enabled` is set; this milestone turns that
  default on. **The TURN credential reaches the client before its offer** (M27): the client gathers its
  relayed candidate with it and the offer carries that candidate, so it cannot ride in
  `VOICE_SERVER_UPDATE`, which answers the offer. It is `turn.Mint` for the account, ten minutes, and this
  milestone chooses the carrier: a first step of the join, before the offer, is the shape the harness's
  `/credentials` follows. `MediaCoordinator` is built as `PionMediaCoordinator`, the backend's seam over
  M26's control interface: it resolves `PermConnectVoice` against fresh data, mints the connection id and
  the `issued` snowflake, and calls `Provision` with the client's offer, which op 4 carries under M26's
  12 KiB bound. A kick, a ban and a lost `PermConnectVoice` call `Evict` with a cutoff, after the
  transaction commits, and a deleted voice channel calls `CloseRoom` with one. **So does the end of a
  sign-in** (from M27's `/security-sweep`): `revokeEverything` and the other four closes evict the
  sign-in's voice connections as they close its gateway ones, since the TURN credential it holds is a
  stateless HMAC no revocation reaches, valid ten minutes; and the credential is minted only for a live
  sign-in (`RequireLiveSignIn`). **From M28:** the daemon already joins through
  `daemon/internal/voiceworker`'s `Signaler` (`Credentials`, then `Join` with the offer, returning the
  answer), whose one implementation is M26's harness behind the `norite_voiceharness` tag. This milestone
  writes the gateway's implementation and makes it the default, and a daemon built without the tag stops
  refusing to join. **M28's Windows pass found a join waiting about 8 s** for the offer's candidates, while
  Pion waited out a TURN allocation that could not succeed. A network that refuses UDP waits the same way
  for TURN over UDP to fail, so this milestone weighs trickle ICE: sending candidates as they come rather
  than with the offer. **From M28's `/security-sweep`, the worker's peer becomes the instance's here**,
  and two bounds the SFU has against a hostile client the worker lacks against a hostile server:
  - The ICE servers in the route are the instance's words, and the worker dials whatever host and port
    they name, over TCP too, resolving a name when it dials. Bound them at connect time, as rule 18 does a
    fetch: the worker's dialer refuses this host, its link and metadata addresses, which the remote
    candidate filter M28 added (`session.reachable`) already refuses for the answer's candidates.
  - Pion opens an SRTP read stream, with a buffer of its own, for every SSRC the SFU sends that was not
    negotiated, and keeps it unread until the call ends: M26's finding in the SFU
    (`backend/internal/voice/streams.go`), from the other side. The worker's buffer factory counts them
    against its slots. The worker's memory is the machine's, though not the daemon's.

  **From M31:** the channel's bitrate (`channels.bitrate`, since M12) rides in the join to the worker and
  becomes the controller's ceiling, where M31 can only use the default 64 kbps. The value is the
  instance's, so the worker clamps it: under Opus's 510 kbps, which `SetBitrate` refuses past and a refusal
  ends the call, and under what the SFU's per-track bound (256 kbps, `limits.go`) carries with its headers,
  past which the SFU drops the caller's track (M31's `/security-sweep`). The worker's RTCP read is
  already bounded (`session.rtcpGuard`, `congestion.MaxStatuses`), against the instance's SFU as much as
  the harness's.

  The `supports_video: bool` capability field is added to the voice-join payload now
  (the terminal clients always send `false`) even though nothing consumes it until M105. Done
  when: joining a voice channel via the real gateway path (not a test harness) triggers real SFU allocation
  end to end, and a kick mid-call drops the connection.

  **As built** (planned by reading the entry against the code and from a spike on loopback, S1, and built
  as planned except where a bullet says otherwise):
  - **The TURN credential comes with the answer, not before the offer** (S1). The SFU is ICE-lite and
    learns the client's addresses from its checks, so the worker's offer carries no candidate. Once
    `VOICE_SERVER_UPDATE` names the TURN servers, the worker sets them, then its local description, then the
    answer, and gathers. With TURN over UDP blackholed a join took 10 ms on loopback, against 8.02 s in the
    old order, so M28's 8 s wait goes without trickle ICE. ADR 0023 is amended. The credential is minted on
    a connection whose sign-in the gateway checks on every heartbeat.
  - **`PionMediaCoordinator` is `backend/internal/voice/coordinator`.** It:
    - authorizes with `guildauth.Voice` (view, `PermConnectVoice`, membership, and `PermSpeakVoice` for
      the rights);
    - counts `user_limit` in accounts, under advisory lock slot 5 per channel;
    - registers the join before it provisions, so an eviction's cutoff refuses a provision it outran;
    - then provisions, writes the row and publishes `VOICE_STATE_UPDATE` after the commit.

    Joins are rated ten a minute per account, charged after the checks that cost nothing, with one in
    flight per session (`busy`).
  - **Two replies, to the joining session alone:** `VOICE_SERVER_UPDATE` and `VOICE_JOIN_REFUSED`, the
    second with a code from a fixed vocabulary. Both are sequenced, so a resume replays them, and neither
    crosses the bus. The daemon routes both to its signaler before the `Sink`, so no attach client sees the
    credential.
  - **A call belongs to its gateway session.** A join replaces the session's call and any call the same
    device left on an older session, which is the half of M36's question taken here. Dropping the session,
    by a revocation or the resume window, ends the call. So the end of a sign-in reaches the call with no
    path of its own, where the entry had `revokeEverything` evict.
  - **Re-checks travel on a topic of their own** (`dispatch.VoiceTopic`), never on the client events,
    which a busy guild sends far more of: the author's condition, so as not to overload the SFU. They are
    published by `queuePermissions`, `RemoveMember`, `UpdateMember` when mute or deafen change,
    `DeleteChannel` and a guild's deletion. Each guild's are coalesced, one running and one waiting. A
    lost one is accepted in the ledger.
  - **Who is in a voice channel is `voice_states`** (migration 26), one row per connection, since ADR 0023
    lets an account hold two. `VOICE_STATE_UPDATE` and `VOICE_STATE_DELETE` reach the channel's viewers,
    and `GET /channels/{id}/voice-states` is what a client connecting later reads. `self_mute` and
    `self_deaf` are M34's.
  - **Speak and the server mute and deafen are applied by the client** (the ledger). Not sending keeps
    the DSP running, and not hearing plays silence:
    - they reach the worker in the answer and then as `OpRights` (`voiceipc.Rights`);
    - they reach the CLI as the status's `rights`.

    A kick, a lost `PermConnectVoice` and a deleted channel evict on the server.
  - **128 kbps by default, 16 to 224 kbps.** Measured on speech, 224 kbps is 239 kbit/s on the wire at its
    worst second, under the SFU's 256 kbps track bound. The worker clamps whatever the instance names.
  - **`[voice] enabled` is on by default.** The alpha guide names the ports.
  - **The worker bounds its instance's voice server:**
    - it dials TURN and STUN through `session.guardedNet`, which refuses after resolving what `reachable`
      refuses for a candidate;
    - its SRTP streams are counted against its slots (`session/streams.go`), past which the call ends.
  - **One `/code-review` ran, at xhigh, once the pass's fixes were in**, at the author's request and with
    no round after it. All fifteen findings were fixed, each guard removed and a named test watched fail:
    - **A call the instance held that nobody did:**
      - a join given up after its op 4 went (a leave, the bound) is now left on the instance;
      - a call the SFU drops by itself (ICE, a provision never connected, a peer gone) ends at once:
        the SFU tells the coordinator (`voice.Closes`), and a dead caller goes within seconds rather
        than the resume window;
      - a session ended while its join ran ends the call the join then made;
      - the device's newest join wins over an older one still under way.
    - **Rights a join could miss:**
      - a SPEAK removed as the join was provisioned (the join asks for another re-check once it is
        established);
      - a mute whose update reached the daemon before its reply.
    - **The daemon's order:** the old call's leave could reach the instance after the next join, and
      a join now waits for it.
    - **Contained and bounded:**
      - an eviction's goodbye on the coordinator's goroutine, which a panic would have taken the server
        down from;
      - a TURN URL from a host name past about 235 bytes, now held to 512.
    - **Smaller:**
      - a full channel no longer spends the join budget;
      - a re-check reads the guild's rows once, not once per channel;
      - `replace` ends calls at once;
      - the loopback check and the voice state's wire shape (`voice/voicestate`) exist once.
    - **Kept by the author:** the thirty-second resume window, which the review called a voice symptom
      treated in shared code, as the most a session may wait to be resumed.
  - **The manual pass ran in one unprivileged VM** (memory allowed one guest), with two OS accounts, each
    with its own daemon and virtual devices, against a real `norite-server`. QEMU's user networking hands
    the host a guest's packets from loopback, which the SFU refuses, so every call went through TURN.
    - **What worked:**
      - joins in 2.2 s, each caller heard by the other;
      - a server mute, a deafen and a lost SPEAK applied by the client;
      - a lost CONNECT and a kick ending the call within a second;
      - a restarted daemon's rejoin replacing its predecessor;
      - TURN over UDP dropped, joining over TCP in 2.2 s;
      - a channel set to 48 kbps encoding at 48.
    - **Its four findings were fixed the same day,** each fix proved by removal and walked again in the VM:
      - an SFU bound to loopback announced nothing, so `norite-server` now warns;
      - a client that died stayed listed for the two-minute resume window, which is now thirty seconds;
      - after the instance restarted, a daemon kept a dead call for 32 s, and now ends it when its
        connection begins a fresh session (1 s);
      - every end read "the voice server closed the call". `EvictConnection` now takes a reason, which
        the SFU sends before closing, and the status's `ended_in_call` tells a failed join from an ended
        call.
    - **Not walked:**
      - the direct path, which the tests cover;
      - Windows, macOS and a real network;
      - `VOICE_STATE_UPDATE` as an attach client sees it.
    - **Left:**
      - A relayed join takes about 2 s in either order (S1, and 2.2 s in the pass): Pion's pacing of a
        relayed pair's checks or the permission's creation, not measured further.
      - A channel's bitrate or `user_limit` changed mid-call reaches its callers at their next join, since
        neither publishes a re-check.
- **M34 — Voice control surface (command tree and daemon)**: join/leave/mute/deafen as verbs on the command
  tree, the daemon holding call state, and active-speaker plus per-participant local-mute and report exposed
  over the IPC protocol — everything a client needs to drive and display a call, with no client drawing it
  yet. The chords, the status-line indicator and the call UI belong to the TUI and arrive with it: bindings
  at M44, `4b`'s strip and `4a`'s full view at M54. Splitting it this way is ADR 0026's rule applied
  backwards — this milestone sits in Phase E, seven milestones before a terminal application exists, so a
  done-when phrased as "control a voice session from the TUI" could not be checked when it is built. The
  active speaker comes from M26's data channel. **M28 took join and leave**: `norite voice join
  <channel>`, `norite voice leave`, `/@daemon/voice` and its join and leave requests, and the
  `DAEMON_VOICE` dispatch carrying the call's state. What is left here is mute and deafen, the active
  speaker, local mute and report, and widening the call state to carry them. Done
  when: `norite voice join/leave/mute/deafen` fully control a session; a test client attached to the daemon
  receives active-speaker updates and can local-mute and report a participant independently of each other.

  **From M31: an uplink buffer too shallow to show a queue.** The controller reads the queue as delay
  past the smallest seen, which holds one packet's time at the bottleneck, so a buffer under about two
  packets never shows one and its overflow below 25% reads as random loss. The delivered rate, arrival
  spacing against departure spacing, sees it at any depth (M31's entry, architecture.md §17). It is built
  here with the downlink's subscription, or given an entry of its own.

  **From M32:** a device lost mid-call is reported `failed`, by its silence, and `open` again only if the
  same stream resumes, which an unplugged device's does not. Following the new default device
  is built here with the rest of the call's control: on Windows, reopening after
  `AUDCLNT_E_DEVICE_INVALIDATED`, and on macOS after the queue stops. PulseAudio moves a stream itself, and
  M32 already reports where it went.

  **From M31:** a receiver's downlink adapts to nothing. The sender's controller follows its own uplink,
  per hop, and the SFU forwards every slot at its sender's bitrate. Subscription is where a receiver on a
  weak link asks for fewer slots (ADR 0023), so it is built here or given an entry of its own
  (architecture.md §17).

  **From M33:** the worker already stops sending while keeping the DSP running, and plays silence, for a
  moderator's server mute, a channel without `SPEAK` and a server deafen (`voiceipc.Rights`, `OpRights`),
  which reach the call as `VoiceStatus.rights` and are worded by `ops.VoiceRights`. Self-mute and
  self-deafen are the same two switches set by the person, and `voice_states` gains `self_mute` and
  `self_deaf` with them, which op 4 then carries (a MINOR change to the frame).

  **From M30:**
  - **Mute keeps the DSP running and stops only the sending**, or AEC3 loses its convergence and the first
    words after unmuting echo. **Deafen makes the mix play silence**, which is then the reference, so
    nothing stale is cancelled.
  - **The DSP's settings get their verbs here**; M30 built the keys, the join's body and the worker's
    field.
  - **The call state should say what the DSP is doing, not only what was asked.** `VoiceStatus.processing`
    is the join's request; a DSP that could not start, or was dropped for a failure or for being too slow,
    is in the worker's log alone.

  **As built** (planned by reading the entry against the code, with the author's choices: local mutes in
  the daemon's memory, a reported user routed by a voice channel, the DSP's verbs on the running call and
  the default, and all three carried items here):
  - **Op 4 gains a third shape, the update**: the call's channel and the two self flags, with no offer and
    no reply. Migration 27 adds `self_mute` and `self_deaf` to `voice_states`, written only when a value
    changes, and `VOICE_STATE_UPDATE` carries them. Each is a write and an event to the channel's viewers,
    so a session's updates are spaced 250 ms apart. One still waiting is replaced by a newer one when it is
    the last request queued, and is never folded across a join.
  - **The person's switches are the daemon's**, for the sign-in they were set under, and are never written
    to disk:
    - `norite voice mute`, `unmute`, `deafen` and `undeafen`, each idempotent. Deafening mutes too,
      undeafening puts back the mute from before, and unmuting while deafened undeafens;
    - `local-mute ID` and `local-unmute ID`, at most 64, in every call until the sign-in ends;
    - `streams 1|2|3|all`, which `voice.max_streams` keeps for the next join.

    The worker applies the self switches as M33's rights, less what the person set (`effective`), and the
    voice server is told them through op 4. A local mute is the SFU's `drop` (ADR 0023) plus a skip in the
    mix. That skip is of every sender a slot map has named, since a muted sender's packets already buffered
    played once the SFU took it off the map: a hole found by proving the guard. It is never a report. The
    status shows ids; names are the TUI's, from its member list (M54).
  - **The active speaker reaches the status**: the worker reads the SFU's `slots` and `speaking` and
    forwards the speaking list at most every 200 ms (`OpSpeaking`), under the pipe's 50 frames a second.
  - **The DSP's verbs**: `norite voice processing --echo-cancellation/--noise-suppression/--auto-gain
    on|off` changes the running call through `OpProcessing`, where the worker rebuilds its chain, and
    writes `voice.*` for the next. What runs is the worker's to say (`OpDSP`, `VoiceStatus.dsp`: starting,
    running or failed with its reason), apart from what was asked (`processing`).
  - **A participant is reported from a voice channel**: `target_type` 3 with a `channel_id` naming a voice
    channel, which routes the report to its guild. The filer must see the channel and the target be a guild
    member, or it is 404; a text channel or oneself is 400. Migration 28 adds `reports.channel_id`, kept
    NULL when the channel is deleted, and one open report per reporter per target **per guild**.
    `norite report user USER CHANNEL`. Filing writes no audit entry, as M16's does not. It reopens the
    ledger's entry on `reports` growing, a user target not being created behind a rate limit: re-judged
    there, with M74's filing limit still its answer.
  - **(a) The delivered rate**, in `congestion`: pairs of packets sent back to back and both received
    within a talk-spurt, judged from 20 of the last 50. Past a spread of 1.03 the link is full, and it is cut
    on loss past 5%; the bitrate climbs only at 1.02 or below. A gap that arrives negative is kept, since
    dropping it biased the spread under jitter. On a 35 ms buffer at 64 kbit/s, a real call lost 5 to 7%,
    against 16% without it (architecture.md §17).
  - **(b) The downlink, by hand**: the SFU's `cap` (M26), set by `streams`. The receiver capping itself from
    what its downlink loses is **M36a**.
  - **(c) Following the default device** (`audio/follow.go`), on WASAPI and AudioQueue. PulseAudio moves a
    stream itself (M32). A stream that has not called back for 1 s is opened again on the default, tried
    every 250 ms. Since the manual pass, so is one still running once another device is the default
    (`mover`): WASAPI's thread compares the default endpoint's id with its own, and AudioQueue asks
    CoreAudio.
  - **Rule 20 has nothing to check yet**: `blocks` is M70's, whose entry now carries the voice half.
  - **The manual pass ran in two unprivileged VMs, one at a time**, against a real `norite-server`, every
    call through TURN as at M33.
    - **Linux:** three OS accounts in one guest, each measured at the far end:
      - mute, deafen and their combinations, and a server mute over a self-unmute;
      - the speaking list;
      - a local mute surviving a rejoin;
      - `streams 1` hearing one of two speakers (0.00 of the other, against 0.16 uncapped), and a join
        taking the cap from the file;
      - noise suppression turned off mid-call letting white noise through (0.83 a second, against 0);
      - a report reaching the queue unnamed, and refused where it should be.
    - **Windows 11:** a USB headset pulled out mid-call moved the call to the card about 2 s later, the
      speakers on throughout.
    - **Its findings were fixed the same day**, each fix proved by removal and walked again in the
      Windows VM:
      - `processing` answered with the processing from before the change, which read as the change not
        having taken. It now answers once the worker runs it, 2 s at most, and the status says what was
        asked when it has not taken;
      - a headset plugged back in became Windows' default and the call stayed on the card; it now follows
        a new default, within about 2 s;
      - `local-mute 0` was taken; a user id is now canonical and nonzero (`ipc.IsUserID`), since `007`
        would never have matched user 7.
    - **macOS, on the author's Mac** (macOS 27, arm64), with M32's kit, never run before, on loopback:
      - M32's legs A to E: the question names norite-daemon, the join does not wait on it, a refusal names
        the setting, and leaving while it is asked opens nothing;
      - with bob from a daemon started in Terminal, since launchd's cannot reach a LAN instance (M32's
        entry, the Developer ID): audio both ways, echo cancellation in a real room (nothing back, against
        0.80 of bob's own voice without it), mute, deafen, local mute, and the output following a headset
        and back. The worker costs about a quarter of a core;
      - it found echo cancellation turned back on mid-call never taking: the spacing of changes counted the
        reference's frames, which stop with it off. Fixed, counting the frames processed.
    - **Not walked:**
      - the microphone's following: on Windows QEMU's USB audio has no microphone and Windows would not
        unplug the HDA cards, and on the Mac no second microphone was at hand;
      - `VOICE_STATE_UPDATE` as an attach client sees it, which no verb prints.
- **M35 — Voice input mode**: voice-activity-detection is the default (from M30: RNNoise's voice
  probability, which runs whatever the settings and sets the audio level's V flag at 0.5, with no
  hysteresis yet); push-to-talk is a true OS-wide global hotkey registered by the daemon, per M25's
  finding ([ADR 0034](adr/0034-mic-permission-and-global-hotkey.md) §2–§5):
  - **Pure Go, per OS:**
    - Windows: `RegisterHotKey`;
    - Linux Wayland: the `GlobalShortcuts` portal (`godbus/dbus`);
    - Linux X11: a root-window grab (`jezek/xgb`);
    - macOS: Carbon's `RegisterEventHotKey` (`ebitengine/purego`), on an application run loop that the
      daemon's main thread gives itself to.
  - **Held only during a call**, since on Windows and X11 a registered key is taken from every other
    program.
  - **Registered once a session exists.** A failure is reported in the call state, never fatal to the call.
  - **`install.sh` writes the `.desktop` file** the portal needs for an app id; this milestone chooses the id.

  `golang.design/x/hotkey`, which this entry named until M25, cannot build into the cgo-free daemon on
  Linux or macOS, and is X11-only on Linux. The macOS Input Monitoring flow it implied is not needed:
  Carbon needs no permission.

  Done when: push-to-talk works while the TUI/GUI is unfocused (e.g. alt-tabbed into another app), on
  Windows, on a Wayland desktop through the portal, on X11, and on macOS from the installed LaunchAgent
  with no permission granted; and registering the hotkey from a TUI and a GUI attach session
  simultaneously does not double-register or double-trigger.

  **What the terminal's own push-to-talk becomes** is settled here with M44. KEYMAP's `C-space (hold)`
  needs a key release, which a terminal sends only with the kitty keyboard protocol's event types.

  **From M31's manual pass: AEC3 keeps a silent caller sending while somebody else speaks.**
  - **What was seen:** a caller whose microphone gave digital silence sent 87% of its frames in a 42 s
    call, at about −80 dBFS, which Opus does not take for silence.
  - **What causes it:** with echo cancellation alone on, it sent 526 packets in 13 s. With it off, or with
    only noise suppression or gain, it sent 41, DTX's ordinary updates.
  - **What it costs:** every silent participant sends about 64 kbps while anybody speaks.
  - **Why no test sees it:** the tests' far end is a tone, under which a silent caller sends 23–37 packets
    in 6 s with any setting. Speech shows it.
  - **The likely cause is AEC3's comfort noise.** That was not read.
  - **This milestone's voice detection is the natural gate:** send on RNNoise's probability, or turn
    AEC3's comfort noise off. Done when a silent caller in a call with somebody speaking sends no more
    than DTX's updates, with a far end that is speech and not a tone.

  **As built** (planned by reading the entry against the code and by measuring RNNoise on the signals the
  tests use, with the author's choices: Ctrl+Shift+Space everywhere, and the app id
  `io.github.alexnex31.Norite`):
  - **The gate is the worker's** (`session/gate.go`). It opens at a voice probability of 0.5 and closes
    below 0.3, holds 300 ms after the last voiced frame, and sends the 40 ms before an opening.
    - A shut gate encodes nothing, and the far end hears the gap as DTX.
    - A chain's first four frames are RNNoise warming up, and neither open it nor keep it open.
    - With no chain, not yet taken up or dropped, every frame counts as a voice, as M29 sent them.
    - By push-to-talk the key decides, with a 200 ms tail. Presses are counted, so a tap no frame saw still
      opens the gate, and the key never lifts a mute.
  - **M31's carried done-when holds once AEC3 has converged.** In the pass, a silent caller whose speakers
    were looped into its microphone sent 127 packets in the first 2.6 s of the other's speech, then none for
    27 s, DTX included.
  - **The mode** is `voice.input_mode` and `voice.push_to_talk_key`, carried in the join's body, and
    `norite voice mode voice|push-to-talk [--key KEY]` changes the running call through
    `/@daemon/voice/mode`, the sixth body under the prefix. The worker hears it as `INPUT` (op 16).
  - **The key is the daemon's** (`daemon/internal/hotkey`), held only while a call by push-to-talk lasts.
    What became of it is call state (`input`), never a failed call, and a change of mode answers once the
    key's fate is known, 2 s at most.
    - Windows: `RegisterHotKey`, with `GetAsyncKeyState` polled while it is down, since Windows does not say
      when it goes up.
    - Linux: the `GlobalShortcuts` portal through the host registry (xdg-desktop-portal 1.19.4), taking a
      shortcut already bound from `ListShortcuts`; otherwise a root-window grab on a local X server, never
      XWayland.
    - macOS: Carbon through purego, on an `NSApplication` loop the daemon's main thread runs from the first
      key wanted.
    - The `.desktop` file is written by `install.sh` and installed by the deb, rpm, pacman and AUR packages.
  - **The terminal's own `C-space`** is settled in KEYMAP and M44's entry, and built there.
  - **M34's `/code-review`, run on its merge at this branch's start**, found seven things, all fixed here:
    a self mute lost in a dying connection, op 4 sent on the call's loop, a local mute judged by the slot
    rather than the samples, a striped row lock held across a wait, `processing` waiting where no report
    could come, its comment, and WASAPI's "moved" flag that never cleared.
  - **The manual pass ran in unprivileged VMs, one at a time, against a real `norite-server`, and on the
    author's Mac.**
    - **Windows 11:** the key held over Notepad, which received nothing; refused to another program in a
      call and given back at the leave.
    - **KDE Plasma 6.3, Wayland and X11:** the portal from a daemon started before the login, and the grab
      with NumLock and Caps Lock.
    - **The gate, Linux:** three accounts, measured at the far end, each word's onset within ±10 ms of the
      source.
    - **macOS 27, arm64, from the LaunchAgent:** the key registered with nothing asked but the microphone,
      read while held over TextEdit, which received nothing, and released at the leave; keys macOS cannot
      take refused; `restart` and `stop` exiting 0.
    - **It found six things, all fixed and proved by removal:**
      - a key another program let go after the join was not taken up when asked for again;
      - `voice mode` with no call said nothing of the mode;
      - a portal that could not start read as one that did not know Norite;
      - Plasma 6.3 opened System Settings at every join;
      - `voice mode --key` answered "being registered" for a key already refused;
      - **the LaunchAgent was `Background` since M3, and its worker runs at its priority** (4, against 31).
        A busy Mac held the DSP past its 1 s watchdog and ended a call. Twelve 20 s calls on the same
        programs, by voice and by push-to-talk, idle and with every core busy, skipped 21 frames and lost a
        call under `Background`, skipped 24 under `Standard`, and none under `Interactive`, which it now is.
    - **Not walked:**
      - GNOME's and Hyprland's portals;
      - a TUI and a GUI attached at once, which do not exist yet: a test holds that asking for the key the
        call has binds nothing;
      - a gateway resume during a self mute, and a default device changing back within one poll, by hand;
      - the plist as `norite daemon install` now writes it: the Mac ran the same value set by hand.
  - **Left for the release that carries voice:** an agent installed before this keeps `Background` until
    `norite daemon install` runs again, since nothing rewrites the plist. Its notes must say so.
- **M36 — Voice auto-rejoin**: the "last active voice channel" breadcrumb (the one exception to in-memory
  daemon state), the daemon respawns the worker and rejoins on crash/restart. The respawn is
  `daemon/internal/voiceworker`'s join (M28), and a worker that crashed is already reported as the call's
  end with its reason. **M28 found a rejoin can be refused**: the SFU counts a killed worker's connection
  until ICE gives up on it, and holds two per user in a room (`ConnsPerUser`), so two crashes in quick
  succession leave a third join refused for some seconds. This milestone decides whether M33's provision
  replaces an account's oldest connection in the room or the rejoin waits. **M33 took that half**: a call
  belongs to its gateway session, a join from a device replaces the call any older session of the same
  device left, and the daemon tells the instance (op 4 with no channel) whenever its call ends, a worker's
  crash included, which evicts the connection at once. So a restarted daemon's rejoin is not refused by
  its previous run's call. What is left here is the breadcrumb and the respawn. Done when: killing the
  daemon process mid-call results in automatic rejoin within a few seconds of restart.

  **From M34: the person's switches live in the daemon's memory**: the self mute and deafen, the local
  mutes and the streams cap, for the sign-in they were set under. A daemon restarted mid-call loses them,
  so a rejoin would put a person who had muted themselves back in the call heard. The breadcrumb carries
  them with the channel, or the rejoin comes back muted; this milestone decides which, and the done-when
  includes a muted caller rejoining muted.

  **As built** (planned by reading the entry against the code, every decision taken as recommended):
  - **A call is joined again after four losses nobody chose**, and no other:
    - the daemon went away mid-call, whatever ended it, at its next start;
    - the worker crashed, at once;
    - the call's connection to the voice server was lost, at once: ICE gave up, as a network cut leaves it,
      or the SFU closed the connection saying nothing, as it does when the session ends or the instance
      stops. The worker says so in its ended frame (`lost`). The manual pass found these two, the ones
      people will meet most, ending a call for good, and they are what the fix below is for;
    - the gateway session was lost under a call still up, once a new session is live.

    The entry named the first two. The person's leave or join elsewhere, the sign-in's end, a refused join, a
    call lost before it was up, and every end the instance or the worker gave a reason for are not undone: a
    rejoin after a moderator's disconnect would undo the moderation.
  - **A rejoin is an ordinary join**: op 4, authorized afresh by the coordinator (rule 1). An instance's
    refusal for good (no such channel, not a voice channel, no right, full, a bad offer, voice off) gives up
    at once and says why; anything that passes is tried again after 1, 2 and 4 s.
  - **The breadcrumb is `state.json`'s `voice_call`** (`daemon/statefile.VoiceCall`): the instance, the
    account, the channel, the last moment the call was known up, the attempts, the processing and the input,
    and the person's switches. It holds no credential. It is written while the call is up, by one goroutine
    of its own, latest state only, its stamp every 15 s, and removed by every end that is not rejoined. Read
    back it is foreign: decoded strictly and held to what a join request is held to, field by field. One bad
    field discards it whole, the log saying why, and never fails reading the rest of the file. The field is
    additive, so the file's version did not move.
  - **A muted caller rejoins muted**, and an unmuted one unmuted: the switches travel with the breadcrumb,
    so the call comes back as it was. Outside a call they stay in memory, as M34 built them.
  - **Two bounds, since a rejoin opens the microphone without being asked.** Nothing is joined past 60 s
    since the call was last known up, measured on the wall clock either way, so a machine suspended mid-call
    and woken the next morning joins nothing. And each attempt is counted on disk before it is made, three at
    most, so a rejoin that takes the daemon down stops after three starts. The count starts again once a
    rejoined call has stayed up a minute.
  - **The person wins.** A join or a leave while a rejoin waits cancels it, and the updater counts a
    pending rejoin as a call. `norite daemon stop` and `uninstall` leave the call before they stop the
    daemon, so somebody who stops it on purpose comes back in no call. The stop request itself is unchanged
    (the ledger's stop entry), so a signal, `norite daemon restart` and a logoff followed within the minute by
    a login all rejoin.
  - **The status says it**: `VoiceStatus.rejoin`, the cause and the attempt, from the moment the call is lost
    until the person's next join or leave, with no new state value. `norite voice status` says "Joining it
    again after the daemon restarted: attempt 1 of 3", then "Joined again after …".
  - **The gateway client tells the daemon a new session is live** (`Options.Online`, after the connection
    is marked live on READY), since the hook M33 used runs before a join can be sent.
  - **The done-when's test runs the processes**: `backend/cmd/server`'s `voice_rejoin_e2e_test.go` builds
    `norite`, `norite-daemon` and `norite-voice` from the checkout and runs them on temporary directories
    against the real instance. After a `kill -9` mid-call the restarted daemon was back in the call, muted,
    3.1 to 3.3 s after it started, 3 s of it the wait for a microphone a worker without audio never opens; the
    channel never saw the caller unmuted. Beside it, a SIGTERM rejoins, a leave does not, and a right lost
    while the daemon was down refuses the rejoin with its reason, tried once.
  - **Windows rejoins only after a start within the minute.** The logon task never restarts a crashed
    daemon, since conhost exits 0 whatever it ran (M23), so the restart is the person's `norite daemon start`
    or the next logon. systemd restarts a crashed daemon after 5 s, launchd at once, or 30 s after a start
    that crashed sooner.
  - **A session's end says nothing to its call.** The coordinator ended a dropped session's call saying
    "this device's session with the instance ended", which a client must take for a decision; it now ends
    it as the connection lost. A revoked sign-in cannot join again, and the daemon words its own end.
  - **The manual pass ran in unprivileged VMs, one at a time, against a real `norite-server` through TURN,
    with a watcher on the gateway as the channel's view.**
    - **Linux, the daemon under systemd:** a `kill -9` was restarted at 5.4 s and back in the call 2.3 s
      later, muted, and heard once unmuted; a killed worker came back in 2.2 s, `daemon restart` in 2.5 s;
      `daemon stop` left first and came back in nothing; a start 70 s after a signal joined nothing.
    - **Windows 11, the logon task:** a killed daemon was not restarted; `norite daemon start` within the
      minute was back in 3.5 s, after it nothing; a killed worker came back in 2.25 s; `daemon stop` left.
    - **It found two things, both fixed and walked again:**
      - a 40 s network cut ended the call for good, ICE having given up; after the fix it was back 2 s after
        ICE gave up, muted;
      - an instance restart ended both callers' calls for good; after the fix both were back within 4 s of
        the instance starting again, muted as they were.
    - **Not walked:** a Windows logoff followed by a login within the minute; macOS, by the author's choice.
    - **Seen, and not M36's:** `norite daemon stop` says nothing of the call it leaves; on Linux a daemon
      stopped by a signal stays listed in its channel until the SFU gives up on ICE (16 s), as since M28.
  - **`/code-review high` on the whole branch** found seven things, all fixed and proved by removal:
    - a person's join that waited its turn, or a leave that had read the call, lost a race with a call lost
      in between, and the rejoin went back to the old call;
    - a local mute or a stream cap set while a restarted daemon waited was made to empty switches, so a
      muted caller came back heard, and was not written to disk;
    - a logout and a login as the same account within the minute rejoined, unmuted: a rejoin is now the
      sign-in's it was lost under;
    - a status with no call kept the last attempt's processing;
    - a worker the daemon killed for breaking the protocol was started again;
    - a breadcrumb the state file's lock refused stayed, and joined a left call at the next start; a failed
      write is tried again until it is done.

    Kept at the author's word: the stamp written every 15 s during a call (D2).
- **M36a — Voice downlink adaptation**: a listener's downlink that cannot carry everyone speaking lowers
  the call's bitrate, and never the voices heard. The entry first read "the receiver caps its own
  subscription from what its downlink loses", hearing fewer people at once; that was built, walked and
  reviewed, and replaced by the author's rule that **everyone in a call who speaks is heard** (rule 25). M34
  built the person's own cap (`norite voice streams`, `voice.max_streams`, the SFU's `cap` from M26), which
  stays theirs, and the sender's controller follows its uplink alone (architecture.md §17). Done when: on a
  downlink shaped below what three speakers need at the channel's bitrate, every voice is heard throughout,
  the listener's loss falls under 5% once the call has adapted, measured at the far end, and every speaker
  is back at the channel's bitrate within a few seconds once the shaping is lifted.

  **As built** (planned twice by reading the entry against the code; the second plan's D5, D6, D16 and D19
  were the author's, every other decision as recommended):
  - **Everyone in the room is heard.** A worker offered three receive slots against the SFU's sixteen and a
    room of 64 connections, so a fourth voice waited for a slot. A room now holds 20 connections
    (`voiceproto.MaxRoom`, the author's bound for now, raised when a room needs more) and a listener receives
    on 19, everybody else; the coordinator refuses the account past 20 whatever `user_limit` says, whose
    maximum is 20, a channel stored past it counting as 20. `norite voice streams` and `voice.max_streams`
    take 1 to 19. A slot adds about 500 bytes to the offer, measured at 10,087 bytes for 19, so
    `voiceproto.MaxOffer` is 16 KiB and the gateway reads 24 KiB a frame. A slot's decoder is made at its
    first packet and closed after ten seconds of silence, so memory follows who speaks, not the room. The
    worker sends no receiver reports: Pion sent one a second for every slot the answer names, packets or
    not, which at nineteen took a sixth of a 64 kbit/s uplink and broke M31's shaped-link test, and the
    SFU reads none.
  - **"In its jitter buffers" was the part to correct**, in both designs. A slot rewrites each packet's
    sequence number with an offset that changes only when its sender does, so a gap there is a loss on the
    speaker's uplink or on the listener's downlink, and the two cannot be told apart. Measured that way, a
    listener on a good link would lower the call because somebody else speaks from a bad one.
  - **The SFU writes what the downlink is measured by**: on every packet it sends a connection, a
    transport-wide number counted over all its slots, and abs-send-time. A packet a speaker's uplink lost
    never reaches the SFU to take a number, so a gap is this hop's alone, and the send time shows a queue
    standing before anything is lost. Both are written by hand into the slot's own buffers, since Pion's
    header-extension interceptor allocates per packet: `BenchmarkForward` stays at 0 allocs.
  - **The controller is `voiceworker/internal/downlink`**, pure and on the caller's clock, and finds a
    budget: what the downlink carries, in bits a second of audio. On a queue standing past 100 ms for a
    second, or loss past 5%, it cuts to 0.85 of what arrived over the last whole second, never under 32 kbps
    for every slot heard in the last five seconds. A cut is the test of which it was: if loss does not fall
    and no queue stood, it is undone, and that much loss is the link's own. After a clean hold of 3 s, 6 s
    once a climb has failed, the budget climbs 15% a second, at most 1.15 times what arrives over the share
    of the budget the senders were using; once every voice has been at the channel's bitrate under it for
    10 s, it is lifted.
  - **The wire**: the listener sends its budget and its own link's loss as a data-channel `downlink`
    message. The SFU asks every sender in the room for one ceiling (D16's alternative), the least any
    listener's budget leaves each voice it heard speak in the last five seconds, never under 32 kbps, and
    FEC for the most any listener's own link loses, at most 25%, as a `send` message: a cut at once, a
    raise 250 ms after the last, each side. The sender's `media.adapt` takes the lower of M31's bitrate and
    the ceiling, and FEC for the more of the two losses; M31's controller is not told. The subscribe's
    `caps` stays for M107's video (D19's alternative), sent by nobody.
  - **The status says it**: the worker's `DOWNLINK` frame (op 7) carries the bitrate a voice reaches the
    listener at and whether it lowers the call, and `SENDING` (op 8) what this call is asked to send at.
    `VoiceStatus.downlink` and `sending` hold each while it lowers the call, and `norite voice status` says
    "Your connection is slow: the call reaches you at 40 kbps a voice." or "Your voice is sent at 40 kbps,
    for a slow connection in the call." Nothing goes in M36's breadcrumb.
  - **The numbers moved on a model of the link**, `downlink_test.go`'s sim, over many seeds. Climbing at
    GCC's 1.5 times what arrives, the budget was a quarter past the link before its queue was seen; held to
    what arrives alone, the done-when's tones, which Opus encodes at about 85% of what it is asked, never
    climbed at all. A whole second's buckets read a tenth more than a second with the current one in it. A
    second's wait each way for a raise held the climb to 5% a second, and judging the hold's loss from the
    cut rather than from the clean stretch kept a lifted limit waiting 6 s more.
  - **The done-when's test is `TestTheListenerFollowsAConstrainedDownlink`**, with a second test of six
    people heard at once by one listener (`TestSixVoicesAreHeardAtOnce`). Three speakers hold push-to-talk on
    a tone each and a listener sits behind a downlink shaped to four fifths of what three take at 128 kbps.
    Measured: every slot carried audio every second of the limit, the speakers were asked for about 98 kbps,
    the downlink lost nothing over the limit's last ten seconds, against 21% with the controller off, and
    every speaker was back at 128 kbps 5.7 to 5.8 s after the lift. A speaker whose uplink lost 15% lowered
    nobody; a downlink losing 8% at random sized the speakers' FEC for 8%.
  - **Its manual pass** ran in one unprivileged VM through TURN, with five accounts: four speaking passages
    at once and one listening behind a shaped downlink. Every leg kept all four voices heard. At 470 kbit/s,
    four fifths of four voices, the room settled between 70 and 100 kbps and lost under 1% over the limit's
    last ten seconds; at 260 kbit/s it held the floor, recorded for the author, and lost 2%; a speaker's 15%
    uplink loss lowered nobody; 8% random loss cut once, for two seconds, undone; and `norite voice streams
    1` let the room climb back. It found one thing, fixed: the worker shared the budget over the voices of
    the last second and the SFU over those of the last five, so in a conversation, where two or three of
    four speak in any second, the listener's line vanished while the room was lowered for it, or said 43
    kbps a voice at the 32 kbps floor. Both count over `voiceproto.VoicesHold` now
    (`TestTheStatusCountsTheVoicesTheSFUShares`, on a model whose speakers talk in sentences). Windows
    was not walked.
  - **What it costs**: one slow listener lowers the whole room, to 32 kbps a voice at worst, and the
    security ledger says what a hostile one can do with that. From the floor, a lifted limit is found in
    about 17 s in the model and 10.5 s in the pass, where the plan hoped for ten: the climb is held to what arrives, which is what
    keeps it from overflowing the link it climbs into. Random loss at the cut line itself, 3% to 5%, still
    cannot be told from a link overflowing by as much.
  - **The first design, kept in the branch's history** (D26): the listener cut a slot of its own on the same
    signals, sent as `caps.audio`, and `norite voice status` said "Limited to 2 streams by your connection."
    Its manual pass, four accounts in one VM through TURN, found the controller cutting on an open link
    after every silence past 32 s, abs-send-time's half-period: the send time was read from the last one
    alone, and a room where nobody speaks sends nothing. A send time is now read nearest to where the
    arrivals put it (`TestASilenceIsNoQueue`), which the budget keeps. Its `/code-review high` found nine
    things, all fixed, the measurement's among them: a send time in nanoseconds passing int64 after 9.8
    hours, a cut judged before it settled, a ring entry never written read as lost, and `clearCall`
    leaving a lost call's downlink in its status. The author, hearing what a capped call does, replaced it.
- **M37 — Voice deployment opt-out**: the Instance Admin config toggle (also added to
  `norite instance init`, extending M2/M10), voice+text channels degrade to text-only,
  voice UI is hidden entirely (not grayed out) in CLI/TUI/GUI when disabled. Done when: an instance with
  voice disabled shows no voice-related UI anywhere and never starts the SFU/TURN processes. **The toggle
  exists since M27**: `[voice] enabled`, which starts or never starts both, with a test that a disabled
  instance binds none of their ports. What is left here is the wizard's question, the UI and the
  degradation. **From M33:** the toggle is on by default, and a join on an instance with it off is refused
  `voice_disabled`; a client that hides voice needs to know before it joins, which nothing says yet.

  **Reading the entry against the code corrected it three times.** "Never starts the SFU/TURN processes"
  was already true, the two being goroutines of `norite-server` that a disabled instance never starts; what
  was missing was a test on the binary. "Voice+text channels" named nothing: a voice channel held no
  message (M15) and a guild pairs no channel with another, the only pair in the doc set being M66's. And the
  command tree cannot hide anything without making `--help` a daemon round trip and a script's
  `norite voice join` an unknown command, which `architecture.md` §6 already said by naming the TUI and the
  GUI alone. **The author then settled two things**: a voice channel has its text in it, so the degradation
  is that text, and on an instance without voice a voice channel is listed, drawn disabled, rather than
  hidden, which reverses "never grayed out" for channels and for nothing else.

  **As built** (planned by reading the entry against the code, D2, D13, D14 and D20 the author's):
  - **HELLO says what the instance runs**: `features`, a list, `"voice"` when it runs a voice server, so
    M66's matchmaking toggle is a member and not a second field. Every connection hears it, resumes
    included. The value is `instance.Features`, which the gateway builds from whether it has a voice server,
    the thing that decides a join, so HELLO and op 4 cannot disagree; `guilds.MatchmakingHasVoice` reads it
    for M66. A daemon keeps the members it knows and ignores the rest, and tells an instance that said
    nothing (older than M37) from one that runs nothing.
  - **The daemon passes it on**: the socket's `Ready.features` for the sign-in it names, null until a HELLO;
    `VoiceStatus.instance_voice`, `on`, `off` or `unknown`, with `available` false while off. It refuses a
    join itself while the instance said off, in op 4's words, before a worker starts, and gives up a call
    waiting to be joined again, spending no attempt.
  - **The CLI says it as the administrator's choice**: "This instance runs no voice server: its
    administrator has turned calls off." A join exits 4 with the reason, and the command tree is the same on
    every instance. `norite channel list` shows `voice (off)`; `--json` is unchanged.
  - **A voice channel holds its own text**: `Send` accepts `GUILD_VOICE`, under the three message bits and no
    voice bit, so on an instance without voice the channel is its text. The reserved types stay refused.
  - **Voice channels are kept and creatable** on an instance without voice, untouched on the server: they are
    the guild's structure, and their calls work again when voice is turned back on.
  - **The startup sweep of `voice_states` runs whatever `[voice]` says.** It ran only with voice on, so a
    restart that turned voice off kept the previous run's calls listed for good.
  - **`norite instance init` asks**, quick start included, yes by default, naming UDP 3479 and 3478 and TCP
    3478; `--voice` and `--voice=false` answer it, and the summary says which both ways.
    `install-server.sh --no-voice` passes it through.
  - **The screens to come are told** (`docs/design/tui/README.md`): until the daemon's Ready lists `voice`,
    a voice channel is drawn dim, its call unjoinable and its text open, and every other voice element is
    absent. `ops.VoiceShown` is where a client asks. M41, M42, M44, M54 and M55 each carry the clause.

  Done when, as built: `TestAServerWithoutVoiceBindsNothingSaysSoAndForgetsTheLastRunsCalls` runs
  `norite-server` with voice off against a database holding a previous run's call, and
  `TestAnInstanceWithoutVoiceIsSaidAndRefusedByTheRealClient` runs the real daemon and CLI against an
  instance without a voice server.

  **Its manual pass** ran on Linux in a VM: `install-server.sh --no-voice` end to end from release-shaped
  archives, `ss` showing no voice port before and after, the client's three answers read in a terminal, a
  call up when the instance restarted with voice off (its row gone at ready, its rejoin given up with no
  attempt spent), voice turned back on, and the wizard both ways. It found one thing, fixed: the wizard
  printed the voice heading and its note about ports above a question `--voice` had answered. Windows, macOS
  and `install-server.sh`'s Docker path were not walked.

**Phase E ends here.** It ended at M37a, the Snap package, until 2026-12-01, when the author moved the snap
after the native GUI: it is M78b now, and M37a is retired.

#### Phase F — Presence, Deep Work, and the TUI foundation

- **M38 — Presence**: presence, built whole and persisted from the start. Op 3 (Presence Update) goes from
  reserved to real, a `PRESENCE_UPDATE` dispatch carries a member's status to those allowed to see it,
  READY gains the `presences` M18 left absent, the `presence_status` table (including the Deep Work value
  M39 gives meaning) holds it across restarts, and the daemon keeps it in its state and relays it over
  M20's socket. Depends on M18, M19 and M20.

  **This entry said "Presence persistence" until M19's close, and persisted something nothing built.** It
  replaced "the in-memory-only original design", and no milestone owned that design: M19's entry asked for
  presence state the gateway could not carry, while M18 had reserved op 3 and READY's `presences` for this
  milestone. The contract and `architecture.md` already named M38; the roadmap was the one document that
  did not. The in-memory design was superseded before anything built it, so it is not built first here
  either. M39's Deep Work, M41–M43's presence glyphs and M70's presence filtering all stand on this entry.

  **Questions its planning must answer, because no document does yet:**
  - **Audience.** Who receives a member's change: members of a shared guild who can see the member list,
    DM peers once M57 lands, friends once M69 does. The rule is M18's — the gateway never discloses more
    than REST — so the REST read of a member's presence decides it.
  - **Fan-out cost** (rules 7 and 21). Presence is the highest-volume event a chat gateway carries, and a
    naive fan-out sends every status change to every member of every shared guild. §15 says nothing about
    it. Measure it against the largest guild the caps allow before choosing a shape, lazy subscription to
    large guilds' member lists included.
  - **One account, several machines.** Each machine's daemon holds a connection, so presence aggregates:
    online if any machine is, and a status chosen explicitly outranks one computed, such as idle.
  - **Invisible is indistinguishable from offline** — in the fan-out, in READY and over REST — or it is an
    oracle. Ask what each branch *sends*, not only what it says.
  - **Blocks (rule 20).** Presence goes through the fan-out's `withoutBlocked` stage, which M70 fills, so
    M70 completes one stage rather than discovering a second path.
  - **A custom status is somebody else's text**: bounded by the server, and through `termsafe` on arrival in
    the daemon, as names are since M19.
  - **The contract moves in one commit** (rules 6 and 15): `gateway-events.schema.json`, `gatewayproto`, the
    daemon's state, and the CLI's `--json` schema.

  Done when: a status change reaches exactly the accounts the REST read would show it to, verified on the
  DISPATCH stream; an invisible account is indistinguishable from an offline one on every surface; two
  machines signed in to one account report one presence; presence survives a backend restart; and the
  fan-out for a status change in the largest guild the caps allow is measured, with the bound it settles
  on written down.
- **M39 — Deep Work**: server-side notification-suppression logic, the `@urgent` mention bypass, the
  **allow-rule model** the client exposes at `5d` — mentions of you, a named DM sender, or a user-supplied
  pattern — the **held-message queue** with its review, the auto-reply others see, and the session
  countdown. Rules are evaluated server-side, because that is the only place a notification can be
  suppressed before it is sent; a user-supplied pattern therefore runs on the instance, so it is bounded
  (Go's `regexp` is RE2 — linear time, no catastrophic backtracking — plus a length cap and a compile-time
  check at save), the same treatment M62's notification filters get. Also the
  optional per-user opt-in email fallback for an `@urgent` mention when the account has no live gateway
  connection (fires regardless of whether Deep Work is active; requires SMTP configured per M5). Depends on
  M5 for the SMTP path. Done when: enabling Deep Work suppresses a normal mention's push, and an `@urgent`
  mention still comes through; disconnecting every client and triggering an `@urgent` mention with the
  fallback enabled delivers an email instead.

  **One thing this suppression never holds back: an instance announcement (M93a).** It is shown, and its
  OS notification raised, during a session exactly as outside one. Decided 2026-09-30 and recorded here
  so the suppression logic is written with the exception in it, rather than having it added later.
- **M40 — OS desktop notifications**: `gen2brain/beeep` wiring, triggered by `@urgent`-during-Deep-Work and
  regular mentions. Done when: a real OS toast/notification-center alert appears for both cases.
- **M41 — TUI shell and grid** (`1a` skeleton): the application frame — guild rail, channel list, message
  area, member list — on the Charm stack, one window and one pane, built around M20a's live client
  rather than fixture data, since from M20a there is a working client to replace. Rounded
  borders, the focused/unfocused palette split, and the responsive drop order from
  `docs/design/tui/README.md` (member list first, then channel list, then side-by-side splitting is
  refused, then the rail collapses). Depends on M20 for the socket the real data will arrive on. Done when:
  the frame renders at 120×40 and at 80×24 with the documented columns dropped, and nothing in it assumes a
  feature that does not exist yet.

  **From M37:** until the daemon's Ready lists `voice` (`ops.VoiceShown`), the channel list draws a voice
  channel dim, its call unjoinable and its text open, and the rail draws no `♪`; the done-when includes an
  instance without voice (`docs/design/tui/README.md`). Its `▾ VOICE` section lists the voice channels,
  which home (M20a) leaves out, since each holds text from M37.
- **M42 — TUI status bar** (`7a`): the bottom two rows, present on every screen — row 1 route/counts/health,
  row 2 the contextual chord set. Never wraps: segments truncate in the documented order. Done when: every
  screen built after this feeds it without special-casing, and a narrow terminal truncates rather than
  reflowing.

  **Inherited from M24.** The health block carries the update notice `7a` now specifies; M24 drew the
  same sentence on home, which this replaces.

  **From M37:** until the daemon's Ready lists `voice` (`ops.VoiceShown`), the status bar carries no voice
  segment and row 2 no voice chord.
- **M43 — TUI message rendering** (`1a`): author grouping, day dividers, system lines, the composer, and the
  small allow-list-only markdown renderer (bold/italic/code/links/mentions — not `glamour`, to keep the
  trusted-rendering surface as narrow as the security posture used everywhere else). Every rendered string
  passes `termsafe` (M7, rule 19), and this is where the two limits that function deliberately left open get
  revisited with a renderer that has font and width rules in front of it — invisible-but-inert characters
  and confusables, both out of scope at M7 because filtering by "invisible" corrupts written Arabic and the
  joiners Persian, Indic and composed emoji need. Guild channels only; DM and group-DM presentation arrive
  with the feature at M57.

  **The TUI attached at M20a, not here.** This paragraph once made M43 the point where the client stopped
  drawing fixtures and opened the daemon socket, because no milestone before it owned that seam. M20a now
  does: it attaches, fetches a page of history through the relay, merges the live stream by id, and posts from
  a plain composer. What stays here is everything that makes the pane good rather than present — grouping,
  dividers, system lines, the markdown renderer and the full composer — and one question M20a left open:
  whether a pane reads the daemon's in-memory scrollback (M19) before it fetches. Done when: a channel's
  history renders live from the daemon with grouping and dividers, a message typed in the composer reaches the
  instance and comes back through the gateway, a disallowed markdown corpus renders inert, and a message
  containing escape sequences cannot move the cursor.
- **M44 — TUI chord dispatcher and help** (`3d`, `1d`, `6d`): the two-prefix Emacs model (`C-x` panes,
  `C-c` app, `M-x` command mode, `M-1`…`M-9` guilds), armed-prefix feedback in the status bar, unknown
  chords as a status-bar error rather than a modal, `[tui.keys]` in the config file with hot reload, the
  help overlay, and the rebinding UI with its overrides panel. Depends on M21 for the config file.

  **From M37:** until the daemon's Ready lists `voice` (`ops.VoiceShown`), the help shows no VOICE group and
  the voice chords are not bound: a chord that can only be refused is the graying out M37 forbids for
  everything but a channel.

  **A chord that runs something is the first config key that can do harm, and two things M21 left for
  it.** M21 keeps a `config.toml`'s mode as its owner set it, which is right while every key is a color
  or a clock. From the first key that names a command, a config another local account can write is a way
  to run code as its owner: refuse to honor such a binding from a file that is group- or world-writable,
  and say so, as `ssh` does for its own files. And mark every such key machine-local in
  `contracts/client-config.toml`, which is what makes `norite config import` refuse it (M21).

  `6d` (about & licenses) sits here too, on `C-c ?`: the build's version, revision and source URL — the
  same three values `GET /api/v1/meta` serves — plus the embedded `THIRD-PARTY-NOTICES.txt` the CLI prints
  as `norite licenses`. It lands here rather than in its own milestone because it is a help surface and
  this is the milestone that builds them; M20a already carries the plain-text form (ADR 0032, AGPL §5(d)).

  **`C-space`, push-to-talk in the terminal, settled at M35** (KEYMAP): held where the terminal reports key
  releases (the kitty keyboard protocol's event types), toggled where it does not, the status bar saying
  which. It reaches the daemon as the OS-wide key's state does, through a request beside `/@daemon/voice/mode`
  that this milestone adds, and sets nothing the key's gate does not (M35's worker gate). The OS-wide key
  stays the primary path.

  Done when: the documented default set is wired, a remap in `[tui.keys]` takes effect without a rebuild,
  `C-h` lists what is actually bound rather than a hardcoded table, and `C-c ?` shows a revision that
  resolves in the repository the same screen names.
- **M45 — TUI theming and ricing**: the token roles from `docs/design/tui/TOKENS.md` mapped by default onto
  the terminal's own ANSI 0–15, so an existing palette is inherited rather than overridden; the drawn hex
  palette shipped as the named `norite-dark` theme; `~/.config/norite/themes/*.toml` selected from `[tui]`;
  and user overrides for border style, density, timestamp format, author colours, the glyph table and the
  column widths. A theme is a shared file, so it is untrusted input: colours parse or the theme fails as a
  whole, every string passes `termsafe`, and **a glyph override must be exactly one cell wide** — a
  two-cell glyph shears every row it lands in. Width is measured the way the terminal will measure it
  (`mattn/go-runewidth`'s East-Asian mode), because most of the shipped glyph set is East-Asian-Ambiguous
  and renders two cells wide on a CJK-locale terminal — so this milestone also picks the one-cell
  alternative each ambiguous glyph falls back to there, rather than leaving a sheared grid for the first
  user in that locale to discover. Done when: Norite is legible on a light terminal it was never designed
  for, the grid holds on a terminal that treats ambiguous width as wide, a downloaded theme cannot corrupt
  it, and a rejected theme names the line.
- **M46 — TUI pane engine and windows** (`2a`, `2b`, `2c`): splits, directional focus, zoom, close, the
  window tab bar, and the chrome-by-pane-count rule — one or two panes may each be a complete client with
  its own rail and columns, three or more draw chrome once and hold content only. Non-chat pane types
  `log` and `scratch` land here. Layout tree and scroll offsets live in the daemon (ADR 0010), so detach
  and reattach restores them. Done when: two panes show different guilds with full chrome each, adding a
  third switches the window to shared chrome, and reattaching after a detach restores the tree.
- **M47 — TUI pty pane**: the `shell` pane type — the user's real shell, the same trust boundary a terminal
  emulator has, with resize and escape handling. Pulled ahead of the old dev-tools placement because it is
  what interactive `norite` verbs run inside (M49). Done when: a shell runs in a pane, resizes with it, and
  its output cannot escape the pane's cell region.
- **M48 — `--json` output and CLI contracts**: every data-printing verb returns a **structured result**
  rather than printed text, rendered as JSON on the command line and into a pane by `M-x`; schemas
  versioned in `contracts/cli-json/` as the third source-of-truth artifact alongside `openapi.yaml` and
  `gateway-events.schema.json` (rule 15). This is load-bearing rather than cosmetic: a verb added without a
  structured result is a verb the TUI cannot run (ADR 0026).

  **Two verbs already accept `--json` and ignore it**, and they are the ones to start from because a
  scripted caller gets human text today with nothing to tell it apart from JSON: `norite daemon status`
  (M3) and `norite logout` (M7). `--json` is declared at the root, so every command advertises it in its
  own help whether or not it honours it. M20 built what the rest stand on: every relayed verb returns a
  typed result that `cli/internal/output` renders as text or JSON from one value, nine groups have schemas in
  `contracts/cli-json/`, and a verb that changes something without returning it prints a `done`
  acknowledgement, as `norite instance invite revoke` (M10) already did. So whether a verb printing no data
  emits JSON is decided for everything since M10, and this milestone brings the two older commands into
  line rather than choosing afresh — the one thing that cannot stand is the flag's meaning depending on
  which verb you typed.

  Done when: a script can parse `--json` against its documented schema, the same call renders in a pane
  without a second code path, and no verb accepts the flag while ignoring it.
- **M49 — `M-x` command mode** (`3e`): every verb in the command tree invocable from the TUI, output into a
  pane, flag completion, destructive verbs confirming in the status bar rather than a modal. Verbs that are
  interactive by construction — `norite instance init`, which refuses to run without a TTY — run in the pty
  pane from M47, so there is no second implementation of any prompt flow. Depends on M47, M48. Done when:
  `M-x` runs a read verb into a pane, runs `norite instance init` in a pty pane to completion, and refuses
  nothing that the command line accepts.
- **M50 — TUI fuzzy switcher** (`3a`, `3b`): the centred overlay and the minibuffer variant selected by
  `switcher = "minibuffer"`, with match highlighting, a preview column, and open-in-split. Lists channels
  and voice at this point; DMs join it with M57. Done when: both variants navigate to a channel, the
  minibuffer variant previews live without committing, and `C-x 3` opens the selection in a split.
- **M51 — TUI image rendering**: `BourgeoisBear/rasterm`-based capability detection (Kitty/iTerm2/Sixel),
  inline rendering with a filename/link fallback, and the "disable image loading" toggle hook point. Done
  when: the same attachment renders inline on a capable terminal and as a link on an incapable one.
- **M52 — TUI logging**: file-based logging (never stderr, which would corrupt the alternate screen), and
  a tail command that fills the `log` pane built at M46. Done when: an error during normal TUI use is recoverable from the log
  file afterwards, and nothing a client logs disturbs the rendered frame.
- **M53 — TUI testing**: `teatest`-based coverage of the shell, the chord dispatcher, the pane engine and
  the status bar — key-press simulation with rendered-output assertions, plus golden frames for the screens
  built so far. Done when: pane split/focus/navigation and prefix handling are covered, and a golden frame
  fails on an unintended layout change.

- **M54 — TUI voice view** (`4a`, `4b`): the chords and status-line indicator M34 deferred, then the
  in-call strip above the composer — one row, nothing hidden,
  which is the default while chatting during a call — and the full voice view it promotes to: speaker tiles
  with level meters, and the transport/processing/levels metric cards (codec, rtt, jitter, loss, route;
  denoise, aec, worker, device). Supersedes M34's "no visual call UI — it's a terminal", which was true
  only while there was no terminal application to draw it in. Depends on M34 for the controls and M41–M46
  for the frame. **From M34:** the daemon's status names people by user id (`speaking`, `local_mutes`),
  since it holds no guild; this view draws their names from its own member list. Done when: a call
  renders as a strip that never hides the conversation, `C-c V` promotes it to the full view, and the level
  meters redraw without a full repaint.

  **From M37:** until the daemon's Ready lists `voice` (`ops.VoiceShown`), neither the strip nor the view
  exists. And `4a`/`4b` draw the voice channel's own text beside the call: a voice channel holds messages
  since M37, and the composer above the strip writes to it.
- **M55 — TUI lifecycle and state screens** (`5a`, `5c`, `5d`): first run (the device-code path of M9, with
  the browser login of M8 shown as progress rows when a browser is available), disconnected — cached header,
  the retry banner, queued messages marked `◷` in an in-memory outbox flushed in order on reconnect — and the
  Deep Work view with its rule strip, countdown and held-message review. `5b` (empty / first join) rides with
  DMs at M57, its redeem box over the invite routes M20a built, and `5e` (whisper composer) with whispers at
  M61. `5a` draws `norite setup` (the `easier-setup` branch), which already runs the first run's steps in the
  command tree: the screen is its progress, not a second flow.

  **From M37:** until the daemon's Ready lists `voice` (`ops.VoiceShown`), a voice channel reads `off` where
  `5c` has it read `unavailable`: the same dim row, saying the instance's choice rather than a lost
  connection.

  **`5a` is also where a device-code flow that stalls has to say so.** ADR 0029 left one case pending: a
  device flow whose browser half signs in with a provider that will not vouch for the address gets an
  emailed verification link, and the waiting client is told nothing — the device grant has no vocabulary
  for "we have emailed you", so it polls `authorization_pending` until its twenty-minute TTL runs out.
  Bounded and safe, and it is twenty minutes of a progress bar that will never fill, which is precisely
  what this screen exists to not do. Fixing it means adding the code to `/auth/device/token` and the
  `Error` enum in `contracts/openapi.yaml` (rule 6) as well as drawing it; the screen is where the cost is
  felt, so the decision belongs here.

  Done when: pulling the network shows the cached state with a working queue rather than an error,
  reconnecting flushes it in order, and a device sign-in that is waiting on an emailed link says so instead
  of counting down.

#### Phase G — Profiles, DMs, invites, attachments, chat power features

- **M56 — User profiles** (`1e`, `1f`): the profile fields the client actually shows — pronouns, bio,
  links, timezone, a status line, an accent colour — plus the **per-field visibility scope** model, which is
  the part with teeth: every field carries who may read it, enforced server-side on read rather than hidden
  by the client, so `last seen: nobody` means the instance does not publish it rather than that the UI omits
  it. Both screens ride with it: your own profile with its live preview of how others see you, and the
  right-anchored card over the message area for someone else. Done when: a field scoped to nobody is absent
  from the API response for every other account, verified by a test that asks as a stranger, and the
  preview in `1e` matches what `1f` renders for that stranger.
- **M56a — Message reactions**: `message_reactions` (message, user, emoji, created_at) with a unique
  constraint on the triple, `POST`/`DELETE /channels/{channel_id}/messages/{message_id}/reactions/{emoji}`,
  a `MESSAGE_REACTION_ADD`/`MESSAGE_REACTION_REMOVE` dispatch pair, and the reaction row under a message in
  `1a`. Unicode emoji only at this milestone; custom emoji join at M59, which is where the resolution cap
  and format allow-list live. Depends on M15 (messages) and M18 (dispatch).

  **In scope rather than absent, which is the decision this entry records.** Nothing in the design
  mentioned reactions — no table, endpoint, event, permission bit, screen or ADR — and unlike federation
  and mobile (ADR 0019 non-goals) or video (deferred but seamed), that was an omission and not a choice.
  For a product this explicitly Discord-shaped, they are among the most-used features of the shape.

  The cost is not the table. It is the six surfaces a same-commit rule governs: the message payload in
  `openapi.yaml`, `gateway-events.schema.json`, the CLI's `--json` schemas, the fan-out path, the read-state
  model, and the message-area screens in `SCREENS.md`. That is the argument for deciding it now rather
  than discovering it after M12 wires `oapi-codegen` and four clients codegen from a payload shape that has
  no room for it.

  Two things it must not get wrong, both rules rather than preferences: the fan-out consults the `blocks`
  table like every other dispatch (rule 20), so a blocked author's reaction does not cross the wire; and
  the count is denormalized nowhere until there is a measurement saying it must be, since a per-message
  aggregate is the shape that turns a channel fetch into an N+1.

  Done when: two accounts can react to the same message and each sees the other's reaction live; removing
  a reaction is idempotent; the same emoji from the same account twice is one row; and a blocked account's
  reactions never appear in the other's stream.
- **M57 — DMs/Group DMs**: `DM`/`GROUP_DM` channel types and `channel_recipients`. Guild invites were this
  milestone's until 2026-10-02, when M20a took them: no route added a guild member, so the first client could
  not be shared. Carries its screens: `1b` (DM — the peer column, verified-device header, `◈` composer) and
  `1c` (group DM, which shows instance-side encryption and **no** `◈`, since E2E is `DM`-only per rule 13),
  plus `5b` (empty / first join, whose invite-redeem box drives M20a's routes and since `easier-setup` takes
  an invite link) and the DM entries the M50 switcher gains. The rejoin question M13 left here went with the invites, and M20a answered it.

  Done when: a user can DM another user.
- **M58 — Attachments storage**: the pluggable storage interface (local disk default), server-side
  content-type sniffing, size/rate limits. The `minio-go` S3-compatible backend is wired in as the alternate
  implementation (used later by the flagship at M115, self-hosted instances never touch it). Carries the `▤`
  attachment row in the message list. Done when: an
  attachment uploads, is retrievable, and its declared content-type is never trusted from the client.
- **M59 — Per-guild custom emoji**: the `guild_emojis` table, `PermManageEmojis`, static-image-only upload
  validation (resolution cap, format allow-list, decompression-bomb guard), and shortcode resolution added to
  the TUI markdown renderer (retrofitting M43) and to the GUI/web renderers whenever each is built. Depends on
  M58. Adds shortcode resolution to the M43 renderer. Done when: a guild member with permission can upload a
  custom emoji and it renders correctly (not as a
  raw shortcode) in that guild's messages across every client that exists so far; and an oversized, malformed,
  or animated-format upload is rejected with a clear error, not silently accepted.
- **M60 — Incoming webhooks**: the `webhooks` table, `PermManageWebhooks`, the
  `POST /webhooks/{id}/{token}` endpoint with per-message name/avatar override support, automation-tagged
  messages via the existing `messages.type` reserved value routed through the same rendering/sanitization
  pipeline as any other message, hashed high-entropy tokens with independent per-webhook rate limiting. The
  `AUTO` badge is M22's; this adds the bot/webhook author colour beside it (`1a`). Done
  when: a message posted to a valid webhook URL appears in the target channel with its per-message override
  applied, visually tagged as automated, and rendered/sanitized identically to a normal message; an invalid or
  revoked token is rejected; regenerating a webhook's token invalidates the old one without deleting the
  webhook; and a burst of posts against one valid token is throttled independently of the owning user's own
  REST rate limit.

  **It inherits a constraint from M16b that it cannot satisfy as written, assigned 2026-09-24.**
  `message_audit_entries.actor_id` is `NOT NULL REFERENCES users(id)`, matching `audit_log_entries` and
  deliberately unlike `messages.author_id`, which is nullable precisely so a webhook or system message can
  have no author. Every write reaching that table today comes from an authenticated person, so the
  constraint holds — and the first webhook post into a guild that has switched recording on violates it
  and answers 500 on an ordinary send. So this milestone owes a decision before it ships: give the column
  the nullable shape `messages.author_id` has and teach the reader that a null actor means automation, or
  give webhooks a synthetic actor and accept that the log names a row in `users` that is not a person.
  The second is how `audit_log_entries` would have to answer the same question, so answering both together
  is worth a moment.

  Recorded here rather than only in `000023`'s comment, because a constraint written in a migration is one
  this milestone never reads — which is M16b's own finding about M125 applied to M16b's own deferral, and
  it was caught by a security sweep after that migration comment had already claimed this entry carried
  it.

  **And it is the first writer that can outrun the busy-channel row, noted 2026-09-30.** Every send
  rewrites `channels.last_message_id` in its own transaction (M15). Measured at M13a, that holds at any
  rate a person produces — 40 messages a second for three minutes kept 10,808 of 10,816 updates in their
  page, and reading the row cost what it did fresh — and degrades only above ~1,000 a second into one
  channel, where updates stop fitting in the page, the primary key fills with entries for dead versions
  and the row read rises to ~200 µs until vacuum. The per-client REST limit keeps a person far below that;
  a webhook has its own limit, and bulk ingest has none. If this milestone's limit lets one channel take
  that rate, lower `channels`' `fillfactor` in the same migration.
- **M61 — Whispers**: the private, message-visibility-restricted-to-selected-recipients feature; not
  guild-audit-logged; excluded from E2E scope (enforced later once E2E exists, at M99); the break-glass
  schema exists now (a whisper is queryable by internal tooling) even though the Instance-Admin-facing
  break-glass view isn't built until M74. Carries `5e` (the whisper composer): recipient chips, the
  candidate list with a disabled row for someone not in the channel, and the received-whisper styling —
  stating that a whisper is stored by the instance like any other message and is not E2E, deliberately (ADR
  0013, ADR 0014). Done when: a whisper is visible only to its selected recipients and
  invisible to other channel members who could otherwise read the channel.
- **M62 — Regex notification filters**: server-side evaluation via Go's stdlib `regexp` (RE2), a
  pattern-length cap as defense-in-depth. Done when: a saved filter correctly matches/suppresses
  notifications server-side, including for a client that's currently offline.
- **M62a — Guild info and per-guild preferences** (`6e`): the member-facing guild screen — what this guild
  is, whether it records messages, and the notification filters you have scoped to it. Assigned
  2026-09-15. **Not an administration screen**: it holds nothing gated on a permission, which is what
  distinguishes it from M20's command-tree verbs.

  **It owns the question M16b could not answer: whether members are told the guild records them.** The
  answer is yes, and on this screen, and **in both directions** — a guild that records says so in `warn`,
  and a guild that does not says *that*, in `text.dim`. Stating only the positive case is the tempting
  design and is worse: a line that appears only when recording is on makes its absence carry a meaning
  nothing guarantees, so a member who never opened the screen learns nothing and one who did would have to
  remember what absence looked like. Two states, both written down, is the only version a person can rely
  on.

  **Placed here because this is where its content exists.** The screen needs the TUI shell (M41–M46),
  the recording flag (M16b) and the filters it lists (M62) — and the `6x` screens are each drawn by the
  milestone that owns their feature rather than by a TUI milestone, which is why `6a` sits at M98 and `6c`
  at M74.

  **One decision it must take rather than inherit**: whether a member is told at the moment they *join* a
  recording guild, not only when they go looking. A screen behind a chord is discoverable, not
  unmissable, and joining is the point where the choice to participate is actually made — but a modal on
  join is also the thing people click through. The options are a system line in the channel (`1a` already
  renders them), a one-time notice, or nothing beyond this screen. Whichever is chosen goes in
  `docs/security-ledger.md` with its *reopens if*, beside M16b's own entries.

  Depends on M16b (the flag), M62 (the filters) and M46 (the pane engine). Done when: a member with no
  permissions can open `6e` with `C-c g` in a guild they belong to, read an accurate recording state in
  both the on and off cases, see and remove their own filters for that guild, and reach nothing that
  requires a permission.
- **M63 — Bandwidth/network performance toggles**: client-side settings (e.g. disable image loading, wired
  to the M51 rendering path). Done when: toggling the setting suppresses inline image rendering without
  affecting anything else, including custom-emoji rendering, which stays unaffected.
- **M64 — Link previews**: generic OpenGraph fetching (`PuerkitoBio/goquery`), GitHub-specific previews via
  `google/go-github` plus an API token, the SSRF-protected `DialContext` (rejects private/loopback/link-local
  resolved IPs at connect time) plus a request timeout and an `io.LimitReader` response-size cap. Preview titles and descriptions pass `termsafe` as they are fetched, not as they are drawn (rule 19) — they are third-party text from an arbitrary URL, which is the case that rule names first. Done when: a
  pasted GitHub URL gets a rich preview, a pasted arbitrary URL gets a generic OpenGraph preview, and a pasted
  URL pointing at an internal/private address is refused.

#### Phase H — Search

- **M65 — Postgres full-text search**: `tsvector` generated columns plus GIN indexes plus `pg_trgm` on
  `messages.content` and tag/channel-topic text, a search REST endpoint, synchronous on the insert path for v1
  at both self-hosted and flagship scale. The async-queue-decoupled indexing path noted in ADR 0018 is a
  documented future upgrade for the flagship deployment specifically, not v1 scope. Carries `3c`: the filter
  column, and results in two labelled groups — server hits from Postgres, and DM hits from the daemon's
  mandatory local FTS5 index over its decrypted E2E store (M98, ADR 0014), since the instance holds only
  ciphertext and cannot match against it (rule 13). The two groups are labelled because they come from
  different machines, with different guarantees.

  **It arrives at a populated `messages` table, which M15's planning made explicit rather than left to be
  found here.** M15 builds the table and deliberately not the search machinery, so `content_search` is an
  `ALTER TABLE … ADD COLUMN … GENERATED ALWAYS AS … STORED` over real data — a full table rewrite holding
  ACCESS EXCLUSIVE for its duration, on the largest table in the product. That is a deployment question,
  not a correctness one, and the answer is not to build it early: at M15 there is no query for it and it
  would cost `pg_trgm` up front. Plan the migration window, or add the column nullable-and-backfilled if
  the instance is large enough by then to need it.

  Done when: a guild-scoped
  search query returns relevant messages ranked reasonably, with the index verified via `EXPLAIN ANALYZE`.

#### Phase I — Public matchmaking, friends, blocks, Instance Admin

- **M66 — Public matchmaking channel type**: the guild-less top-level channel type, fixed platform ruleset
  (no custom roles/ownership), a voice-and-text pair (the voice half depends on Phase E being done), an
  instance-level toggle defaulting ON (extends `norite instance init` again). Lights up the `◎` discover
  entry in the TUI rail. Done when: a public channel can be
  created, joined without invite, and automatically removed once empty per its lifecycle rules.

  **From M37:** the voice half is created only where the instance runs voice, which
  `guilds.MatchmakingHasVoice` decides from the gateway's `instance.Features` (`voice_channel_id` NULL
  otherwise); creating a pair calls it, so the pair and HELLO cannot disagree. On an instance without voice
  the pair is its text alone.
- **M67 — Public matchmaking anti-abuse**: the minimum account-age/verification threshold gate, layered on
  top of existing rate limiting — including that limiting's global `/64` IPv6-subnet grouping
  (`architecture.md` §11),
  so a griefer cannot bypass the gate by rotating through one IPv6 block; the email-verification half of this
  gate is unavailable if SMTP was never configured (M5), leaving only the account-age threshold in that case.
  Done when: a freshly-created account is blocked from joining/creating a public channel until it clears the
  age/verification threshold; a simulated burst from one IPv6 `/64` block is throttled as a single source;
  voice-side abuse in these channels is documented as having no recorded evidence to review, by design.
- **M67a — Registration anti-automation**: a challenge on account creation — the mechanism chosen at build
  time from proof-of-work, a hosted captcha, or both behind one interface — plus a disposable-domain policy
  and a per-address-family account cap. Sits beside M67 because both are anti-abuse; M67 gates *joining* a
  public channel, this gates *creating the account* that joins it.

  **What exists today is not this.** Registration is defended by per-IP rate limiting and email
  verification. Rate limiting bounds requests per source, not accounts per adversary — a residential proxy
  pool or a cloud provider's address space defeats `/64` grouping directly — and email verification is
  answered by any disposable-mail service. The surface this protects is already planned: M66 pairs
  strangers with no guild between them, and M70's blocks are per-account, so bulk account creation is
  exactly what that design rewards.

  **The contract shape is reserved before the mechanism is built, and that reservation has landed** — it
  shipped with M12's contract work, as planned. `contracts/openapi.yaml` carries a `RegistrationChallenge`
  schema, a `428` response state on `POST /auth/register`, an optional `challenge_response` on
  `RegisterRequest`, and a `challenge_invalid` error code. Nothing emits any of it; self-hosted instances
  never will. What M67a adds is the mechanism behind them, not a change to the shape — so it is additive
  rather than a break across four codegen'd clients.

  Two things about the reservation constrain M67a rather than merely describing it. `parameters` is an
  open object and `mechanism` is deliberately not an enum, so choosing between proof-of-work and a hosted
  captcha at build time is not a contract change. And the reservation could not add a *path*:
  `contract_test.go` fails on a documented endpoint that does not exist, which is why the challenge is
  delivered as a response state on the existing registration call rather than as a `GET .../challenge`
  a client would fetch first. M67a inherits that shape.

  Not urgent in the release plan's terms, because the flagship stays closed to non-developer accounts until
  the feature set is well advanced and Phase P is ready (ADR 0033). That is precisely why it is scheduled
  rather than left as a gap somebody discovers on launch day. **Self-hosted `0.x` releases exist from M20a,
  though**, so an operator who opens registration before this milestone does so without anti-automation,
  and the self-hosting documentation should say so.

  **M72a raises the stakes and the dependency runs backwards.** A guild discovery directory makes bulk
  account creation *profitable* in a way nothing before it does: an account exists to own guilds, and
  guilds exist to be listed in front of everyone on the instance. M67a should land before M72a, or the
  directory's first page is what a scripted signup can put there.

  Done when: a scripted client cannot create accounts faster than the challenge allows from a single
  source or from a rotating address pool; an instance with the challenge disabled behaves exactly as today;
  and the response shape is unchanged for a client that has never seen a challenge.
- **M68 — Recently-met list**: server-side storage, a 7–30 day retention window, integrated into account
  export/deletion. Done when: users who shared a public channel appear on each other's recently-met list, and
  the entries expire on schedule.
- **M69 — Friends system**: `friend_requests`/`friendships` tables, a mutual request/accept flow, explicitly
  not DM-gating (organizational label only). Depends on M68 (the action "recently met" leads to). Done when:
  a friend request must be accepted before two accounts show as friends, and DMing works regardless of friend
  status either way.
- **M70 — Block/mute system**: the `blocks` table; enforcement in DM/whisper send paths (a silent,
  non-revealing failure, with no distinguishable signal that a rejection was specifically a block) and
  presence visibility; server-side gateway-dispatch filtering (a cached per-connection block-set, invalidated
  immediately on block/unblock) of a blocked account's messages/presence in shared guild channels, plus
  suppression of their `@mention` notifications there; auto-unfriend plus recently-met removal (and future
  recently-met suppression) on block; automation-token enforcement; export-symmetry (blocked-by-you included,
  blocked-you excluded). Depends on M57 (DMs), M68 (recently-met), M69 (friends), and M18 (the gateway
  protocol core, for the dispatch-filtering mechanism). Done when: a blocked account's DM/whisper attempt
  fails with no distinguishable signal that it was specifically a block; their guild-channel
  messages/presence never reach the blocker's gateway connection at all, verified by inspecting the actual
  DISPATCH stream, not just client rendering; a load test confirms the per-connection block-set check does not
  regress message fan-out latency; blocking removes any existing friendship; and an account export includes
  who the user blocked but not who blocked them.

  **From M34: the voice half.** `VOICE_STATE_UPDATE` and `VOICE_STATE_DELETE` pass through the same
  stage, so a blocked account's voice states are filtered with the rest. A call is another matter: the SFU
  forwards whoever is in the room, so a blocked account in the same voice channel is heard. M34's local
  mute (the SFU's `drop`) is the mechanism to hand it to; whether a block mutes, warns, or keeps the two
  apart is this milestone's call.

  **The stage exists and is empty**: `gateway.withoutBlocked` in `internal/gateway/fanout.go`, run on every
  event after the audience check and before delivery, filtering nothing until this milestone. Two things
  M18 leaves for it. `dispatch.Event` carries no author, so the filter needs one added, set by the
  publishers of message events. And a disconnected session's replay buffer holds frames already filtered at
  fan-out, so a block made while somebody is disconnected does not reach back into what they will be
  replayed. That is a two-minute window, and this milestone decides whether it matters.

  **M13a's ownership transfer needs a decision here**, deferred by M13a's `/security-sweep`: whether an
  account can make somebody who blocked it the owner of a guild. The recipient is already a member, so
  this is not delivery in rule 20's sense, but ownership makes them answerable for the guild. If it is
  refused, the refusal must be indistinguishable from the transfer's other refusals, for the reason every
  other block refusal here is.

  **Voice needs a decision here too**: whether a blocked account's audio reaches the blocker in a shared
  voice channel. Rule 20 names delivery and the gateway fan-out and says nothing about media. M26 left the
  mechanism, `SetExclusion` on the SFU's control interface, a per-receiver set that wins over the client's
  own pin; this milestone decides whether to fill it, and on a block made mid-call it must reach the SFU
  as immediately as the gateway's block-set.
- **M71 — Instance Admin tier, schema**: the boolean/flag-based tier (supports multiple admins per instance),
  sitting outside `roles.Resolve` entirely, with the last-admin-removal safety rail. Done when: granting or
  revoking the tier works, and removing the last remaining admin is blocked.
- **M72 — Instance Admin bans, enforcement, and audit log**: `instance_bans` (full account suspension, an
  optional `expires_at`), enforcement via the M11 revoke-all-sessions primitive (force-close plus revoke
  tokens; already-issued short-lived access tokens expire naturally per the stateless-JWT design), and
  `instance_audit_log` recording every Instance Admin action.

  **"Every Instance Admin action" includes the ones taken on guild-scoped surfaces, and those are the ones
  easy to miss.** Found at M16's audit and reproduced: an Instance Admin belongs to no guild, holds ADR
  0008's layer 1, and can therefore close any guild's reports — with the only record being an
  `audit_log_entries` row in *that guild's* log, which `000015` cascades away when the guild is deleted.
  So the action leaves no durable instance-level record at all. Rule 14 names report resolution
  explicitly, which is what made this visible at M16 rather than earlier, but the shape is not M16's: it
  is every guild mutation since M12 — guild deletion most sharply, since that one destroys its own
  evidence by construction (M12's entry says so about the guild log and did not draw the rule 14
  conclusion).

  M16 could not fix it because this table does not exist yet, and inventing it for one writer ahead of
  this milestone is the coupling M11 refused when it left `revokeEverything`'s unbuilt steps as named
  gaps. What exists instead is a tripwire:
  `reports.TestAnInstanceAdminsCloseIsRecordedOnlyInTheGuildLog` fails the moment
  `instance_audit_log` is created, with the instruction attached. Whoever builds this milestone should
  expect it to go red and should answer it for **every** guild-scoped path an Instance Admin can reach,
  not only for reports. **M13a's ownership transfer is one**, and the sharpest after deletion: the tier
  hands a guild's layer 2 to somebody, recorded only in that guild's own log.

  **And layer 1 never proves the guild exists**, found by M17's `/security-sweep` and older than M17.
  `guildauth.Authorize` short-circuits for an Instance Admin before anything reads the guild row, so for a
  guild id that names nothing, `GET /guilds/{id}` answers 404 while its channels, roles, audit-log and tag
  listings answer `200 []`, and `POST /guilds/{id}/channels` and `POST /guilds/{id}/tags` answer 500 on
  the foreign key. It is not a disclosure, since the tier can already see every guild, but it is the same
  short-circuit this milestone has to walk for rule 14. So the fix belongs here: the layer-1 branch loads
  the guild before answering, one row that every one of those paths needs anyway to name its target in
  `instance_audit_log`.

  **M72a adds no statement to this transaction.** A ban and a guild's discoverability are independent
  actions an admin composes — see M72a, where that is decided and why.

  **It inherits one case from M12 that is easy to miss, because the code that creates it destroys its own
  evidence.** An Instance Admin passes ADR 0008's layer 1 and can therefore delete a guild they are not a
  member of. That deletion writes a guild-scoped audit entry in its own transaction, satisfying rule 2 —
  and `audit_log_entries.guild_id` cascades from `guilds`, so the entry is removed by the very cascade it
  records. Every other admin action on a guild leaves a surviving guild-scoped entry; deletion is the one
  that does not, and it is the most consequential of them. `instance_audit_log` is where it belongs, and
  M12's `Service.Delete` is the call site to add the write to.

  **Must also cover instance-invite management**, which M10 built and logs structurally rather than
  durably. Rule 14 enumerates bans, report resolution, entitlement changes and tier grants, so minting an
  invite is not strictly among them — but "who opened the door onto this instance" is exactly the question
  an audit log exists to answer, and M10 deferred it here deliberately rather than by omission (ADR 0029).

  Done when: issuing a ban immediately disconnects the account everywhere and blocks re-authentication, and
  the action is logged.
- **M72a — Guild discovery directory**: a browsable list of the instance's public guilds, so somebody with
  no invite has somewhere to go. Carries screen `3f`.

  **It deliberately reverses the property M12 spent a milestone establishing, for opted-in guilds only.**
  M12 made guild existence unlearnable — a non-member and a nonexistent guild both answer 404, a malformed
  id answers 404 through the same line, and a security review found and closed two places where a public
  error leaked existence. That is what makes a private guild private. A directory publishes exactly that,
  so it is gated on a `guilds.discoverable` column **defaulting to false**, set by the owner at creation or
  in guild settings. The invariant becomes "a guild is unlistable unless its owner opted in", and every
  path outside the directory keeps M12's behaviour untouched. A reader who finds a listing endpoint and
  concludes the 404/403 discipline was abandoned has read it wrong; this paragraph is why.

  **Member count is a denormalized counter, not an aggregate.** `count(*)` per listed guild is the N+1
  §15.2 names, on a paginated directory over the instance's hottest table. `guilds.member_count` is
  maintained in the same transaction as the join or leave that changes it — the discipline rule 2 already
  imposes on audit writes — with a reconciliation sweep, because a counter that can drift and never be
  checked is a number nobody can trust. The sort index is `(discoverable, member_count DESC)`.

  **Three sorts, all one indexed read**: member count descending (default), newest first (free — snowflakes
  are time-ordered, so this is `id DESC`), and alphabetical. Most-active and friends-in-it are M72b's,
  because both need data from outside the guild row.

  **Opt-in is the only gate, and joining is direct.** No minimum member count, no admin approval queue, no
  request-to-join: a brand-new guild is exactly what somebody browsing might want to join, and an approval
  queue does not scale on the flagship. `POST /guilds/{guild_id}/join` refuses unless the guild is
  discoverable, so this is not a second way into a private one — it is the first join path that needs no
  invite code, which is the whole point of a directory. Request-to-join is a real feature and a separate
  milestone if it is ever wanted; it needs a pending-requests table, an owner-facing queue and
  notifications, which is most of a milestone on its own.

  **Moderation is reactive, and the admin's actions are orthogonal rather than tiered.** There are two
  levers and an admin picks either or both, because the guild and its owner are different objects and the
  problem is often only one of them:

  - **Lock the guild private** — `discoverable = false` plus `discoverable_locked_at`, so the owner cannot
    simply flip the boolean back and end the takedown ten seconds later. The guild keeps working for its
    members; only the public shopfront closes.
  - **Ban the owner** — M72's `instance_bans`, which already revokes sessions through M11's primitive.
    **This does not touch discoverability**: a guild whose owner is banned stays listed, because a guild
    with a thousand members is not abusive for having had one bad owner, and unpublishing it would punish
    the members for that.
  - **Both**, when the guild is the problem too.

  An earlier draft had the ban cascade automatically into unpublishing every guild the account owned. That
  is wrong for the reason above, and it also removed a judgement the admin should be making: the two facts
  a directory can go wrong on — this listing is abusive, this person is abusive — are not the same fact.

  **Nothing here deletes a guild.** M12 makes deletion the owner's decision precisely because it cascades
  with no undo, and destroying every channel and message over a description punishes members for their
  owner's text. All discoverability writes are rule-14 actions in `instance_audit_log`.

  **The directory adds no report affordance** — that is M74's, which routes reports properly; `3f` reserves
  the keybinding and nothing more.

  **No dedicated rate-limit bucket.** Joining sits in the base limiter, because the 100-guild ceiling is
  what actually bounds the damage and a second bucket would be a knob with nothing behind it. One residual
  is accepted rather than unnoticed: the ceiling bounds how many guilds an account is *in*, not how often
  it joins and leaves, so join-leave churn can append audit rows and move counters without ever exceeding
  it. If that becomes real, the answer is a bucket built through `internal/platform/ratelimit` like every
  other one, not a special case here.

  **The instance toggle defaults ON**, matching ADR 0013's public-matchmaking toggle rather than inventing
  a second posture. It is harmless on a small instance because nothing is listed until an owner opts a
  guild in — the directory is simply empty. It extends `norite instance init` the way M5's SMTP prompt,
  M37's voice opt-out and M66's matchmaking toggle each did, which means the four files a setting always
  touches: `contracts/instance-config.toml`, `backend/internal/config`, the wizard template and
  `.env.example`.

  **Paging is a cursor on `(member_count, id)` and is not stable, deliberately.** The tiebreak on `id`
  makes the ordering total, which a cursor needs; what it cannot do is stop a guild whose count changes
  mid-browse from appearing twice or being skipped. That is accepted — a directory is a browse surface,
  not a ledger, and the alternative is a materialized ranking refreshed on a schedule, which is real
  machinery for a problem nobody experiences. **M72b builds that machinery anyway** for most-active, so if
  stable paging is ever wanted it arrives there rather than being built twice.

  **Search is prefix-only and adds no dependency.** `name ILIKE $1 || '%'` on a partial b-tree over
  `(name) WHERE discoverable`. Fuzzy matching would need `pg_trgm` and therefore M65; prefix is enough for
  "I half-remember what it was called", which is the search a directory actually gets.

  **Limits stop being constants here.** M12 caps an account at 50 owned guilds with a constant; this
  milestone makes that limit, and a new joined-guild limit of 100, resolve from `user_entitlements` — the
  per-user seam ADR 0007 reserved and no v1 code path has used. An ordinary account gets 50/100, a flagship
  subscriber more, an Instance Admin the maximum. Two consequences: **only an Instance Admin may write
  `user_entitlements`**, and that write is a rule-14 action in `instance_audit_log`, or a subscriber grants
  themselves 5,000 guilds. And **the joined cap is the READY payload bound** (§15.2), so this number is
  what stops it scaling without limit, which is why it is 100 rather than a larger round number. **M18
  made that bound small** by sending a summary per guild and no channels (~20 KB at 100 guilds). This
  paragraph was written assuming READY carried every guild's channels, which at 500 channels a guild would
  have made the bound ~12.5 MB.

  ADR 0007 and ADR 0032 both describe `user_entitlements` as inert and unused by any v1 code path. This is
  the milestone that stops being true, and both say so.

  **The ownership transfer's ceiling refusal must stop quoting a number** (M13a, deferred by its
  `/security-sweep`). It says "may own (50)" today, which is harmless while the ceiling is one constant.
  Once it resolves per account, the refusal describes the *recipient's* entitlement to the guild's owner:
  quoting their limit discloses their tier outright, and even the bare refusal at an ordinary account's
  limit says they are not a subscriber. Word it without the limit, and decide whether the refusal itself
  is acceptable to show a third party.

  **It opens with a migration**, which is worth saying because the columns are already in §2's DDL and a
  reader could take them for built: `discoverable`, `discoverable_locked_at` and `member_count` are three
  `ALTER TABLE`s on `guilds`, plus the two partial indexes. They are deliberately absent from M12's
  `000015` — a `member_count` shipped there would read `0` on every guild for sixty milestones, and a
  column that looks authoritative and is not is worse than no column. It arrives with the code that keeps
  it true. The migration also backfills the counter from `guild_members`, which is the same statement the
  reconciliation sweep runs.

  **The direct-join path inherits M20a's rejoin answer**, in a sharper form: a public guild can be left
  and rejoined by anyone, repeatedly, with no invite to gate it. `RemoveMember` deletes the departing
  member's own permission overwrites, so a member-tier channel deny is shed by leaving and coming back.
  M20a kept that deletion and handed the evasion to M74; what is different here is that the cycle costs
  the attacker nothing, so whatever M74 builds has to gate this path as well as invite redemption.

  Done when: an owner can publish a guild and unpublish it; the directory lists only published guilds and
  never leaks the existence of an unpublished one; the three sorts and prefix search work; a guild can be
  joined directly from the listing and not at all when it is unpublished; a leave-and-rejoin cycle through
  this path behaves as M20a and M74 decided for member-tier overwrites; member counts stay correct across
  joins, leaves, kicks, guild deletion and account soft-deletion, and the reconciliation sweep finds no
  drift; an Instance Admin can force-unpublish and the owner cannot undo it; a non-subscriber is held to 50
  owned and 100 joined; and discovery can be switched off instance-wide, which removes the screen rather
  than emptying it.
- **M72b — Guild directory, richer sorts** *(optional)*: most-active and friends-in-it, the two sorts M72a
  left out because neither is a column.

  **Optional in the release sense**: v1 ships without it if the directory is doing its job, and nothing
  else depends on it. Grouped rather than split because both are the same shape — a sort key that lives
  outside the guild row and has to be materialized.

  Most-active needs rolling message-volume aggregates per guild over a defined window, which is a
  background job and a table, not a column. Friends-in-it needs M69's `friendships` and is the cheaper of
  the two, being a join rather than an aggregate; it is also the more useful, since "three people you know
  are in here" is a better reason to join a guild than "it is busy".

  Done when: both sorts are selectable in `3f`, the most-active aggregate is bounded work on a schedule
  rather than per request, and neither sort discloses a guild the caller could not already see.
- **M73 — Instance Admin lockout recovery**: the server-side recovery CLI command
  (`norite instance grant-admin <email>`, filesystem-access-gated). Done when: it successfully regrants the tier on a test
  instance with zero remaining admins.
- **M74 — Instance-level reports routing and whisper break-glass**: wires the M16 reports system's
  instance-scoped half — public-matchmaking, whisper, and plain-DM/Group-DM reports (none of which have a
  guild owner to escalate to) all route to an Instance Admin triage queue; whisper content becomes visible
  only attached to a specific filed report, itself audit-logged; report filing is rate-limited, and the
  triage view shows reporter history; the data-export asymmetry applies (filed-by-you included,
  filed-against-you excluded). Depends on M57 (DMs/Group DMs) and M61 (whispers). Carries `6c` (reports):
  the table, the expanding selected report with its defanged excerpt, the two action rows, and the standing
  note that only reporter-attached content is visible — the honest statement of ADR 0013's break-glass
  posture.

  **From M33:** a guild ban and a timeout take a voice right away, so each publishes a voice re-check
  (`dispatch.QueueVoiceRecheck`) in its transaction, as `RemoveMember` and `queuePermissions` do: the
  re-check is published only from the mutations that can take a right, by name. An instance ban (M72)
  needs nothing, since its revocation drops the sessions and their calls.

  **`PermModerateMembers` is not a nicer `muted` role, and M13 is where that stopped being a matter of
  taste.** A timeout is enforced by a bit on the member rather than by a role, and the reason is
  structural: a positional hierarchy cannot protect a restriction that is placed low, and a restricting
  role is placed low by definition. So a `muted` role denying `PermSendMessages` binds exactly the members
  who lack `PermManageRoles` — a moderator handed one can unassign it from themselves, and M13 refuses to
  pretend otherwise. Written here because this milestone is the one that has to be built rather than
  argued for, and the argument would otherwise be reconstructed from scratch.

  **Those two action rows are `C-c C-t` (timeout 24h) and `C-c C-d` (delete subject's posts), and neither
  had anything behind it until now** — no table, no permission bit, no endpoint, no milestone. The screen
  and the keymap are normative and committed to both; `architecture.md` §16's consistency checks passed
  anyway, because they verify that a chord appears in `KEYMAP.md` with a scope and that a screen id is
  claimed by exactly one milestone, and both were true. Nothing checked the feature behind the chord. §16
  gains that check; this entry builds the two verbs.

  **A timeout is a new concept, not a narrower ban.** `instance_bans` is full account suspension and
  invokes the revoke-all-sessions primitive; a timeout leaves the session live and restricts what the
  account may *do*. So it needs its own table (subject, scope, expiry, the admin who applied it, the
  reason), its own permission bit — the `MODERATE_MEMBERS` counterpart this permission system does not
  have — and enforcement on the send path rather than the auth path. Bulk deletion needs a bounded endpoint
  with an explicit cap, because "delete this account's posts" against an unbounded history is a statement
  that holds a connection from a small pool for as long as the history is long (§15.3).

  Both are Instance Admin actions, so both write to `instance_audit_log` in the same transaction (rule 14),
  and both exclude E2E-encrypted DMs from anything that reads content (rule 13).

  **It also owns the guild-level half's escalation, which this entry used to exclude by its own wording.**
  Found by M16's `/security-sweep`, reading ADR 0013 against this entry. The ADR says an Instance Admin
  may "review reports (guild-level **and** instance-level halves)"; the paragraph above narrows this
  milestone to the scopes with "no guild owner to escalate to", so between the two documents nothing
  builds the guild-level half. What M16 shipped makes that concrete: every report routes to
  `routed_to = 0`, any `PermManageMessages` holder may close any report in the guild, and **`Resolve`
  performs no check on who authored the target** — so a report about a moderator's own message lands in
  that moderator's queue and they may dismiss it. The reporter is never told, and M16's deliberate
  reporter-anonymity decision means the other moderators cannot see that the same person keeps being
  reported.
  That is not a defect in M16 — a guild-scoped system cannot adjudicate its own moderators, which is the
  reason the tier above exists — but it is only *answered* here. So this milestone owes: guild-routed
  reports reachable by an Instance Admin without already knowing the guild id, and a way for a report to
  reach the tier above the people it is about. Whether that is an explicit escalation action, an
  automatic re-route when the target is a moderator, or a periodic sweep is this milestone's call; the
  security ledger's M16 reporter-anonymity entry is where the retaliation half of the reasoning lives.

  **And the per-user filing limit, which is specified twice and built nowhere.** ADR 0013 says reports are
  "rate-limited per user" and `architecture.md` §14.14 repeats it. M16 ships the per-IP REST bucket its
  own entry asks for, plus `000021`'s partial unique index bounding one *open* report per reporter per
  target — which is a per-user bound on duplicates and not on volume. A reporter may still file one report
  against every message they can see. Naming it here because M16's entry does not, and a requirement in an
  ADR that no milestone claims is one that ships unbuilt.

  **And a restriction that outlives a departure, inherited from M20a on 2026-10-02.** M20a built guild
  invites and kept M13's rule that a departing member's own overwrites are deleted, so a rejoin is a clean
  slate. The cost is stated there and settled here: leaving needs no permission, so a moderator's
  member-tier deny ("alice may not post in #general") lasts until alice leaves and redeems any live invite.
  M72a's direct join makes the cycle free. Nothing built so far can hold her out either: guild bans are
  anticipated by `PermBanMembers` and **built by no milestone**, and a kicked member rejoins through any
  live invite, as on Discord. This milestone owns the question because timeouts are already here, and
  owes three answers: whether a timeout applies to guild-level restrictions as well as instance-level
  ones, whether guild bans are built here or given an entry of their own, and how either gates invite
  redemption and M72a's direct join. The security ledger carries the accepted risk until then, with this
  milestone as its reopening condition.

  Done when: an Instance Admin
  can review a filed report on a whisper and that specific access is itself an audit-log entry, a report
  filed against a plain DM or Group DM also reaches the Instance Admin triage queue, a timed-out account
  can still read but cannot post until the timeout expires, and a bulk delete is bounded and audit-logged.

  **It also owns the guild directory's report path.** M72a lists guilds whose name and description are
  written by a stranger and read by everyone on the instance, and deliberately adds no report affordance —
  moderation there is reactive, so without an inbox an Instance Admin only finds an abusive listing by
  browsing for it. Screen `3f` reserves the keybinding and nothing behind it; this milestone is what makes
  it do something.
- **M75 — Instance Admin proactive intervention**: report-less intervention capability
  (legal/compliance), gated by a mandatory logged justification field distinguishing it from
  report-triggered entries. Done when: a proactive action is blocked without a justification string and
  logged distinctly when one is given.
- **M76 — Public-channel/whisper retention windows**: the 48-hour post-empty retention on public channel
  history (and whispers exchanged within it) before permanent purge, for report-investigation purposes. Done
  when: a channel's history remains queryable by Instance Admins for 48 hours after it empties, then is gone.
- **M76a — Self-service account export and deletion**: `GET /users/@me/export` and `DELETE /users/@me`,
  the two endpoints `architecture.md`'s §2 list has carried since the original design and which **no
  milestone ever built**. Found by M14's security sweep, which went looking for the milestone that owns the
  audit table's `ON DELETE` question and discovered there is none: two migrations pointed at "M66", and M66
  is public matchmaking.

  The gap is wider than one endpoint. **M77 verifies an export nothing creates** and M104 extends it with
  the E2E half, so two milestones already depend on this one. Inserted here rather than renumbered, and
  placed immediately before M77 because that is the dependency position — after reports (M16, M74) and
  blocks (M70) exist, since the asymmetries M77 checks are about their rows.

  The design is already written and is not re-decided here: soft-delete with a placeholder
  username/email, hard-delete `oauth_identities` and `sessions`, authored content left in place rendered
  as "Deleted User". Three things that design leaves for whoever builds it, all recorded in
  `architecture.md`:

  - **The placeholder rename must be guaranteed rather than best-effort.** `users.username` and
    `users.email` carry plain `UNIQUE` constraints while every read filters `deleted_at IS NULL`, so a
    deletion that soft-deletes without renaming leaves the constraints holding names no live account
    holds, and registration starts refusing them.
  - **`audit_log_entries.actor_id` carries no `ON DELETE` and therefore refuses the delete outright.** That
    is deliberate — an entry naming a deleted actor is still evidence, and one whose actor went NULL is
    evidence with the answer removed — which means deletion cannot ship without answering it in the open.
    Since M14 the same table also holds a removed member's *nickname* in `changes`, a name the deleted
    account chose, in rows nothing ever sweeps and which a placeholder rename does not reach.
  - **`guilds.owner_id` refuses it too**, for the reason M13a exists: a guild whose owner is deleted is not
    a guild with a NULL owner, and ownership transfer is the operation that resolves it.
  - **`messages.author_id` refuses it as well, and that one is settled** (2026-09-16, at M15): a deleted
    account's messages survive, attributed to "Deleted User". The refusing FK is therefore the *guarantee*
    rather than an obstacle — soft-delete plus a placeholder rename is the only reachable path, and if a
    hard delete is ever attempted the constraint stops it instead of letting authorship be quietly NULLed
    and called deletion. Two consequences to write into the endpoint rather than discover: an erasure
    request cannot be satisfied by deleting the account, because the content is exactly what survives; and
    editing a message first does not help, since `message_edit_history` keeps the prior text and has no
    deletion path of its own.

  **The list above is not the whole set, and enumerating it here is how that stays true.** As of M15 five
  foreign keys to `users` refuse a delete — `audit_log_entries.actor_id`, `guilds.owner_id`,
  `messages.author_id`, `instance_admins.granted_by` and `instance_invites.created_by`. The last two have
  never been named in this entry and predate M15; it listed two of four when it was written at M14, and
  M15 made it two of five. Derive the set rather than trusting the prose, because a done-when that names
  its members is the drift this project has now fixed three times:

  ```sql
  SELECT c.conrelid::regclass, a.attname FROM pg_constraint c
    JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = ANY(c.conkey)
   WHERE c.contype = 'f' AND c.confrelid = 'users'::regclass AND c.confdeltype = 'a';
  ```

  Rule 17 applies in full: deletion invokes the general-purpose revoke-all-sessions primitive rather than
  assembling its own cleanup, exactly as a ban does.

  **It inherits a constraint M13a deferred: a guild's owner must always be one of its members.** Today
  that holds by lock discipline on the one path that deletes a membership while ownership can change —
  `RemoveMember` reads the guild row `FOR SHARE` before its owner check, and a transfer takes
  `FOR NO KEY UPDATE` — and every future path that deletes `guild_members` rows has to remember the same
  lock or bring the race back silently: a membership deleted while a transfer makes that member owner,
  leaving a guild with no layer 2. This milestone is the first such path, since deleting an account has
  to answer for the memberships it holds. The structural answer, proposed by `/code-review` on the M13a
  branch and deferred there rather than widening that milestone, is a composite foreign key from
  `guilds (id, owner_id)` to `guild_members (guild_id, user_id)`, `DEFERRABLE INITIALLY DEFERRED` so a
  transfer's single `UPDATE` and guild creation's three inserts still commit. With it the database refuses
  the state on every path at once and the locks become defence in depth. Build it here or before, and
  check first that nothing already deletes an owner's membership row. **Until it exists, any milestone
  that deletes a membership takes the guild row `FOR SHARE` first** — guild bans included, which
  `PermBanMembers` anticipates and no entry yet builds.

  Done when: an account can export its own data and delete itself; deletion goes through
  `revokeEverything`; the placeholder rename is atomic with the soft-delete rather than a second statement
  that can fail; a deleted account's messages still render as "Deleted User" rather than vanishing or
  losing their author; and **every** foreign key the query above returns has an answer written down rather
  than a failed `DELETE` — checked by running it, not by reading the list above.
- **M77 — Data export asymmetry verification**: an end-to-end test that a user's own export includes their
  filed reports and blocked accounts, and excludes reports filed against them and who has blocked them. Done
  when: both asymmetries are covered by an automated test, not just documented intent.

#### Phase J — Native GUI

The GUI mirrors the TUI's information architecture (ADR 0026): the same layout, vocabulary and screens from
`docs/design/tui/`, presented natively — real scrollbars, pointer input, resizable splits, native dialogs
where the TUI uses a status-bar confirm. It is one application in two renderings, so these milestones cite
the same screen ids rather than redesigning them, and the open question each one answers is what changes
when a constraint the terminal imposed is lifted.

- **M78 — GUI skeleton**: the Gio app scaffold and the `1a` frame rendered natively, attaching to the daemon
  via the same local socket/protocol the terminal clients use (M20). Done when: the GUI receives the same
  DISPATCH events the TUI does, from the same daemon.

  **Inherited from M24.** The GUI shows what `DAEMON_UPDATE` and `GET /@daemon/update` say: that a
  release is out, was installed, or was undone. M24 built the daemon's half and the terminal's.
- **M78a — Flatpak package**: the GUI on Flathub, which takes graphical applications and so had nothing
  to take before M78 ([ADR 0035](adr/0035-package-managers.md)). The questions are the snap's (M78b) in
  another sandbox: the config and state directories inside the sandbox, the keyring through the Secret
  portal, the daemon as a background process the Background portal allows, the microphone through
  PipeWire's portal, and push-to-talk through the `GlobalShortcuts` portal ADR 0034 already chose for
  Wayland. Flathub prefers building from source, and the GUI, the daemon and the worker are three
  programs in one application.

  Updates are Flatpak's, and the daemon names `flatpak update` (ADR 0035 §4). Whether the command tree
  is reachable from a terminal (`flatpak run --command=norite`, or an alias the user makes) is settled
  here; the other channels stay the command tree's home.

  Done when: the GUI installed from Flathub on a clean VM signs in, holds its session across a restart,
  and joins a voice channel with push-to-talk; and a Flatpak update leaves its sign-in and config intact.
- **M78b — Snap package**: `norite` and `norite-server` in the Snap Store, the one channel
  [ADR 0035](adr/0035-package-managers.md) held back. Both names were registered when that ADR landed,
  so nobody else takes them. **It was M37a, at the end of Phase E, until 2026-12-01**, when the author
  moved it after the native GUI, so that the client snap carries every program the client will have,
  the GUI included, and the Store judges the confinement on what will ship. M37a is retired.

  **The confinement is this milestone's first decision, and M37a's planning reopened it.** The entry
  asked for classic: strict is a port, since it moves `$HOME`, and with it M3's state directory and M21's
  config; the keyring sits behind a plug a user connects by hand; a strict snap cannot write the systemd
  user unit `norite daemon install` writes; and the microphone sits behind `audio-record`, the one Linux
  gate ADR 0034 names. If classic is refused, the milestone becomes the strict port, each of those four
  answered, rather than shipping half-confined. What the planning found (2026-12-01, read and not yet
  built):
  - **The Store's classic policy names these reasons as unsupported.** Its review page (forum topic
    1460; the current documentation needs a login and was not read) grants classic to compilers, IDEs,
    shells, cloud and orchestration agents and similar, and lists among the unsupported reasons "access
    to dot files in $HOME" and "difficulty making strict confinement work". The publisher is vetted too.
    Classic is the unlikely outcome, and strict the likely one.
  - **Classic changes nothing in the environment; strict does.** snapd's `userEnv` leaves `HOME` and
    `XDG_RUNTIME_DIR` alone for classic, so PulseAudio, the session bus and the state directory are where
    the code looks. Strict rewrites both.
  - **Strict's home is versioned and copied at a refresh**, so a refresh token the daemon rotates after
    the copy is lost, and the next revision presents a spent one, which M19's reuse detection answers by
    revoking the device's sign-in. Strict state goes in `$SNAP_USER_COMMON`, which setting `XDG_STATE_HOME`
    in the snap's environment does without a change to Go.
  - **On Linux the service records a revision's path.** `os.Executable` is `/proc/self/exe`, resolved, so
    `daemonctl.LocateDaemon` writes `/snap/norite/<revision>/…` into the unit, which stops starting once
    snapd drops that revision, and the daemon's `program()` names the same file, so `watchReplaced`
    watches one no refresh replaces. A classic snap's service names `/snap/norite/current`.
  - **The updater does not know a snap.** A snap cannot install `/usr/lib/norite/packaged-by`, so
    `packageManager` needs a row recognised by the path, and its wording is this milestone's: the entry
    said the daemon "names no command", where `sudo snap refresh norite` is one somebody may want.
  - **A refresh while a call is up** is snapd restarting the daemon, which cuts the call until M36 rejoins
    it, unless the daemon `endure`s and starts the new revision itself when no call is up, as
    `watchReplaced` does for every other package (rule 25).
  - **M35's portal looks for `io.github.alexnex31.Norite.desktop`**, which snapd exports renamed and
    `install.sh` never writes for a snap.
  - **GoReleaser v2.18.2's `snapcrafts`** makes every build an app (the worker would be on `/snap/bin`),
    has no `daemon-scope` key but `passthrough`, cannot template `publish` and has no `skip_upload`, so
    ADR 0035 §5's skip-when-unset is a step of its own; it builds nothing in Docker and installs no
    snapcraft, which `just release-dry-run` then needs or skips.
  - **The server is a strict snap by nature**: `-config` reads a non-hidden `~/norite-instance` through
    `home`, `/etc/norite` needs `system-files`, and a Postgres Unix socket is out of reach.
  - **A strict snap confines the voice-worker on Linux** for its users, which the ledger's "The OS
    confines nothing the voice-worker does" records as not built anywhere.

  The planning's decisions, each with its alternatives, and the spike it put first (a hand-built strict
  snap in an Ubuntu VM, before any code) are in its plan beside the repository, never committed.

  **Updates are the Store's.** A snap refreshes itself, so its daemon installs nothing (ADR 0035 §4), and
  the service question is the snap's own: a snap may declare a user daemon, which is the one place a
  package would start the service itself, and M23's rule says it must not start unasked.

  Done when: `snap install norite`, in the confinement the planning settles, on a clean Ubuntu VM gives a
  client that signs in, joins a voice channel and survives a Store refresh with its sign-in, its config
  and its service intact; and `norite-server` installs its binary and documentation and sets up nothing.
- **M79 — GUI message rendering**: the virtualized message list, the allow-list markdown renderer
  reimplemented for Gio's immediate-mode primitives (the same allow-list as M43, including emoji-shortcode
  resolution, on a different rendering target). Done when: a long channel scrolls smoothly and renders the
  same allow-listed markdown subset as the TUI.
- **M80 — GUI pane splitting**: native widget-based tiling, the same pane model and chrome-by-pane-count
  rule as the TUI (M46). Done
  when: a user can split the GUI window into independently-addressable panes.
- **M81 — GUI theming**: the same token roles and named themes as the TUI (M45, `docs/design/tui/TOKENS.md`)
  mapped to Gio's native rendering — a theme a user wrote for one client is legible in the other. Done when:
  a theme change in the config file is reflected identically in spirit across TUI and GUI.
- **M82 — GUI settings and voice device tab**: config read/write through `daemon/config`, the byte-range
  editor the other clients use (M21), the same-machine split toggle offered from a settings screen and the
  GUI reading `config.gui.toml` while it is on (M21 built both as `norite config split`), plus the voice input/output device-selection settings tab, plus the GUI's
  About pane — `6d`'s content rendered natively, since the notice obligation is per interactive client and
  the GUI is one (ADR 0032, AGPL §5(d)). Done when: a
  setting changed in the GUI is correctly reflected when the TUI next reads the config — `[gui]` overriding
  `[shared]` for its own keys and leaving `[tui]` untouched (M21) — and the About pane shows the same
  version, revision and source URL the TUI's `6d` does.
- **M83 — GUI voice UI**: participant list, mute/deafen controls, an active-speaker indicator (a highlight/
  ring around whoever is transmitting), and separate local-mute and report actions, wired to the same
  voice-worker control path the TUI uses (M34). Done when: joining voice from the GUI shows the same
  participant state the TUI would, including which participant is currently speaking, and mute/report work
  as two independent actions.
- **M84 — GUI testing**: golden-image/screenshot tests for the highest-value surfaces (message list,
  pane-split layout, voice UI states) plus documented manual-QA coverage for the rest. Done when: a
  deliberate rendering regression in a covered surface fails the golden-image comparison.
- **M85 — Integrated whiteboard**: GUI-only, solo local drafting (no real-time multi-user sync). Explicitly
  the lowest-priority item in this entire phase — built last, after M78–M84, never in parallel with the
  load-bearing GUI work. Done when: a user can open a blank canvas and draw/annotate locally.

#### Phase K — Dev tools and extensibility

- **M86 — Code block enhancements**: a copy button plus folding, in both TUI and GUI. Done when: a code block
  in either client can be copied with one action and collapsed/expanded.
- **M87 — Shell piping and local port forwarding**: the remainder of `architecture.md` §4a's dev-tools
  bundle once the integrated shell is subtracted from it — piping a verb's structured result (M48) out to a
  shell pipeline and feeding one back in, and forwarding a local port over the daemon's existing connection.
  Both are asking the client to act on the user's behalf outside its own window, so both are governed by
  ADR 0017's local-automation trust tiers rather than being ordinary UI. **The integrated shell itself is
  not here**: it is the `shell` pane built at M47, pulled forward because interactive `norite` verbs run
  inside it (ADR 0026), and this milestone is what was left of the bundle after that move. Done when: a
  verb's output pipes into and out of a shell command without leaving the client, a forwarded local port
  carries a connection, and neither path grants an external script more than ADR 0017's lower tier allows.
- **M88 — WASM plugin host**: `wazero` wiring inside the daemon, the host-function capability API surface
  defined (message-read, slash-command-registration, etc., each individually capability-gated). A plugin
  registers `M-x` commands (ADR 0026) and never keybindings, so it cannot take a chord from the user and
  there is no conflict model to build. Done when: a
  minimal test plugin can call one host function successfully and is blocked from an ungranted one.
- **M89 — Plugin capability manifest**: the TOML `manifest.toml` format, the first-load user-approval UX,
  and SHA-256 hash-pinning of the approved `.wasm` file (stored alongside the capability grant in the
  daemon-owned state file, `architecture.md` §3) with re-verification on every subsequent load. Carries `6b`
  (the plugin manager): a card per state — enabled, needs approval with its requested capabilities, blocked
  on a hash mismatch — the capability tally, and the enforced quotas stated as a wall-clock timeout and
  memory cap **per invocation**, not a per-frame budget. Manifest names and descriptions pass `termsafe` at
  load: a manifest is a file the user was persuaded to install, and its description is rendered in the
  approval prompt before any decision is made. Done when: loading a new plugin shows its requested
  capabilities and requires explicit approval before it runs; swapping the `.wasm` file on disk after
  approval halts execution and re-prompts instead of silently running the swapped binary under the stale
  grant.
- **M90 — Plugin resource limits**: CPU (instruction-count/timeout) plus memory quotas per instance, plus a
  separate wall-clock timeout per invocation. Benchmark `wazero`'s instruction-metering overhead against real
  plugin workloads (e.g. a chat-filter on every incoming message); if metering costs more than the work it
  measures, memory quotas plus the wall-clock timeout become the primary safety mechanism instead of strict
  instruction counting. Done when: a deliberately runaway test plugin is killed by the quota/timeout without
  affecting the daemon's other responsibilities, and the metering-overhead benchmark's result is documented
  along with which enforcement mechanism v1 actually ships with.
- **M91 — Plugin distribution and TinyGo docs**: local-file-only distribution (drop a `.wasm` in a plugins
  folder), TinyGo documented as the recommended (not required) authoring toolchain. Done when: a TinyGo-built
  plugin loads and runs correctly following the documented steps.

#### Phase L — Self-hosting polish, P2P, ops

- **M92 — Backup/restore documentation**: `pg_dump`/`pg_restore` plus attachment-directory copy instructions
  for self-hosted instances, explicitly noting E2E key material lives client-side and isn't covered. Done
  when: following the documented steps produces a working restore on a test instance.
- **M93 — Prometheus metrics endpoint**: `prometheus/client_golang`, connection counts, message throughput,
  and voice/SFU call-health metrics (packet loss/bitrate/jitter, active once Phase E is done) — auth-gated
  (an Instance Admin token or localhost-only) with aggregate-only labels (no per-guild/per-channel
  identifiers), plus `net/http/pprof` mounted on the same internal-only path so profiling and metrics land
  together rather than as two separate retrofits. Both are deliberately here rather than in Phase A:
  `/metrics` is auth-gated on an Instance Admin token, which does not exist until M71, and there is nothing
  worth profiling before there are features generating load. Done when: `/metrics` requires auth, exposes
  the documented metric set, rejects unauthenticated access, and `pprof` is unreachable without the same
  gate.

  **A gateway connection is one request-log line, written when it closes, with its whole lifetime as the
  duration** (found by M18's manual pass). Request-latency metrics built from that line must exclude
  `/gateway`, or connection lifetimes measured in hours swamp every percentile. Connection counts and
  lifetimes are this milestone's gateway metrics instead, along with the event lanes' queue depth.
- **M93a — Instance announcements**: a short plain-text message an Instance Admin sends to every account
  on the instance. It pops up in every attached client, and reaches an account that is offline the next
  time its daemon connects. It is for server maintenance, outages and events that concern everyone.
  Assigned 2026-09-30. Not to be confused with the reserved `GUILD_ANNOUNCEMENT` channel type, which is a
  guild's own channel and has nothing to do with this.

  **It is intrusive by design, so it is built to be used rarely.** Nothing else in the product lets one
  account put text in front of every other account, and an announcement nobody asked for is a cost paid by
  everyone who receives it. Every decision below leans toward making it deliberate, plain and hard to
  overuse, rather than convenient.

  - **Who may send:** an Instance Admin (M71), and nobody else. No guild role, no permission bit and no
    ownership reaches it. It takes a user actor behind `RequireLiveSession` and **never an API token**: a
    credential able to message every account is a phishing channel to the whole instance, which is the
    reasoning that keeps token minting and ownership transfer undelegable.
  - **Confirmed before it is sent.** Before sending, every client shows the exact text as it will appear and
    how many accounts it reaches, then asks the admin to confirm. The CLI verb (`norite instance announce`)
    prompts interactively and refuses without `--yes` when there is no terminal, through M20's shared
    confirmation helper. The API itself has no preview step: the confirmation lives in the clients, where
    the person is.
  - **Plain text, and nothing else.**
    - Never rendered as markdown (rule 9), and passed through `termsafe` like any other foreign text
      (rule 19).
    - **No emoji of any kind**: refused at validation rather than stripped. That covers every rune in
      Unicode's `Extended_Pictographic` property, regional-indicator pairs and the emoji presentation
      selector `U+FE0F`. A custom emoji shortcode is never resolved, so `:tada:` shows as those six
      characters.
    - Control characters are refused except the line feed.
  - **A hard length cap: 500 characters, counted in runes.** Counted the way go-playground/validator's
    `max` counts, which is M15's lesson about a limit enforced in two places measuring two different
    things. 500 fits a maintenance window with its reason and times, and fits a TUI overlay without
    scrolling. Empty or whitespace-only text is refused.
  - **Rate-limited on its own bucket** through `internal/platform/ratelimit`, per admin and across the
    instance, so a second admin cannot double the rate.
  - **Recorded in `instance_audit_log`** (rule 14, M72) in the same transaction as the send, with the full
    text. Withdrawing one is audited the same way.

  **Delivery.**
  - **Live:** a new gateway dispatch goes to every live connection after the transaction commits (rule 5),
    through the event bus, so a multi-replica flagship reaches everyone (M114). It lands in
    `contracts/gateway-events.schema.json` and the CLI `--json` schemas in the same commit (rules 6 and
    15).
  - **Offline:** an account with no live connection finds every unexpired announcement it has not
    acknowledged in its next READY. Acknowledgement is **one watermark column per account** (the newest
    announcement id it has seen), never a row per account per announcement: one announcement to 100,000
    accounts must not write 100,000 rows.
  - **On screen:** the daemon runs from login (ADR 0010), so "not connected" usually means no client is
    attached. The daemon then raises an OS notification (M40), and an attached client shows the text
    itself.
  - **Expiry and withdrawal:** an announcement carries an optional `expires_at`, and an expired one is not
    delivered at READY, because last week's maintenance notice is noise. An admin can withdraw one sent in
    error, which dispatches its removal.
  - **No email.** Mailing every account would push the whole instance through a bounded queue built to
    drop (M5), and an account that was away already gets the announcement, and its OS notification, the
    moment its daemon reconnects.

  **Clients:**
  - the TUI, as an overlay (M43);
  - the GUI, as a dialog (M79);
  - the web SPA once it exists (rule 21 applies at build time, not at Phase O).

  The overlay needs a screen id in `docs/design/tui/SCREENS.md`, and this milestone owes it, claimed by
  this milestone alone (`architecture.md` §16). A reader dismisses an announcement once, and that
  acknowledgement moves the watermark. **There is no opt-out**, because an announcement a user can mute
  cannot tell them the instance is going down.

  **Two decisions taken at assignment (2026-09-30), both following from what an announcement is.**
  1. **The server is the author, not the admin, so no block hides it.** An announcement is shown under the
     instance's name and never as a message from the admin's account. The admin who sent it is recorded in
     `instance_audit_log` and nowhere a reader sees. With no author, there is no account a block could
     name, and rule 20 carries this as its one stated exception rather than being broken quietly. The
     exception holds only while that is true: an announcement that ever displays its sender stops being
     one.
  2. **It overrides Deep Work (M39).** It is shown, and the OS notification is raised, during a Deep Work
     session exactly as outside one. A maintenance warning that waits until somebody finishes focusing
     arrives after the maintenance. That is also why the rate limit and the confirmation exist: an
     override is only tolerable if it is rare.

  Depends on M18–M20 (dispatch, the daemon, the confirmation helper), M40 (OS notifications), M43 and
  M79 (TUI and GUI rendering), M48 (`--json`), M71 (the tier) and M72 (`instance_audit_log`). All of
  them precede Phase L. Nothing in Phase L depends on it, and it depends on nothing in Phase L, so it can
  be built at any point in the phase.

  Done when:
  - an Instance Admin's announcement appears in every attached client on the instance within the gateway's
    ordinary delivery time;
  - an account whose daemon was offline receives it on reconnect, and a daemon with no client attached
    raises an OS notification;
  - an account that has blocked the sending admin still receives it, shown under the instance's name;
  - an account in a Deep Work session sees it and gets the OS notification;
  - a non-admin, and an admin presenting an API token, are refused;
  - every client asks for confirmation before sending, and the CLI refuses without `--yes` off a terminal;
  - a 501-character message, an empty one, and any message containing an emoji are refused;
  - an expired announcement is not delivered at READY;
  - a withdrawn one is removed from clients that still show it;
  - each send and withdrawal writes exactly one `instance_audit_log` entry in its own transaction.
- **M94 — P2P file transfer**: explicit opt-in per transfer, the initiating attach client (TUI/GUI) owns the
  WebRTC negotiation directly (the daemon is not involved, the same rule as video), enforced as a real
  three-way handshake (server-relayed Intent-to-Transfer → recipient Accept → only then
  `RTCPeerConnection`/SDP/ICE). Carries the `peers` pane type (`C-x c`): active and recent transfers,
  direction, progress, consent state and ICE/route status — the pane the TUI has been able to open since M46
  but had nothing to put in until now. Done when: a large-file transfer between two consenting clients
  completes without going through server storage; inspecting network traffic confirms no ICE candidate (and
  therefore no IP address) reaches the recipient before they've explicitly accepted.
- **M95 — Container image scanning**: `Trivy` added to `just security-scan` (depends on Phase P's Dockerfiles
  existing). Done when: CI fails on a test image with a known critical vulnerability.
- **M96 — Self-hosted docker-compose production path**: extends the existing local-dev `docker-compose.yml`
  into a documented production option alongside bare-metal/systemd. Done when: a fresh self-hoster can stand
  up a working instance via `docker compose up` following the docs alone.

  **Three things owed here from M27.** The guide states the ports voice needs (UDP 3479, UDP and TCP
  3478, TCP 5349 or 443 for TURN over TLS) and `public_addresses` for a machine behind NAT, and how TURN
  over TLS shares 443 with the web server through a layer-4 proxy. And **`[acme]` is this milestone's**:
  the setting has been validated since M2 for "the milestone that wires certmagic in", and none did. Wire
  it here or retire the setting; either way it stops promising a reader nobody built.

  **And a machine with several public addresses names one in `media_listen`.** On every interface, the
  default, the SFU listens on one socket and the kernel picks the source of each answer by its route to
  the client, which on such a machine may be another address than the one the client sent to: ICE drops
  an answer from an address it did not ask, so a failover or secondary IP announced in
  `public_addresses` admits nobody. Naming the address in `media_listen` makes it the only one the SFU
  answers from, and the relay follows it. `norite-server` warns at startup when it sees the case (M27).
  One socket per address, Pion's `NewMultiUDPMuxFromPort`, is the fix that needs no setting, at the
  price of an SFU that serves only the addresses it found at startup; it is for when a deployment needs
  it, not before.

#### Phase M — E2E encryption

- **M97 — Crypto base integration**: integrate `go.mau.fi/libsignal` and build the device-linking protocol
  on top of it. **The license question this milestone used to open with is answered**: the library is
  GPL-3.0, the project is `AGPL-3.0-or-later`, and GPL-3.0 §13 permits the combination (ADR 0032). What
  replaces it is a standing constraint rather than a check — **libsignal is imported only from `daemon/`**,
  never transitively into `backend/`, because a path into the backend would silently end its
  relicensability (rule 22). Re-confirm the library's license against the version actually pinned in
  `go.mod` at integration time; licenses change and forks differ from upstream. Note also that shipping a
  binary containing GPL-3.0 code obliges offering its Corresponding Source, which publishing this
  repository with pinned `go.mod`/`go.sum` satisfies. Done when: two test identities can complete a key
  exchange and exchange messages with forward secrecy demonstrated via the library (rotating a key doesn't
  expose prior messages); device-linking (fully custom) links a second device without per-conversation
  re-verification; and a build assertion confirms the server binary does not link libsignal.
- **M98 — E2E keystore**: the `modernc.org/sqlite` local encrypted store, exclusively daemon-owned
  (`architecture.md` §2's credential-ownership rule; no attach client holds a copy), the master key in the
  OS keychain via `zalando/go-keyring`, surviving daemon restarts. All keystore writes route through one
  dedicated writer goroutine fed by a buffered channel, so the WS event loop never blocks on disk I/O and a
  burst of concurrent incoming encrypted messages never produces a `database is locked` error. Also builds
  the mandatory `modernc.org/sqlite` FTS5 local search index over the decrypted message store, encrypted at
  rest via the same keystore master key. Carries `6a` (device verification): the two fingerprint cards, the
  affected-conversations panel, and the match/differ/later decision row. Done when: ratchet state persists
  correctly across a daemon restart mid-conversation; a burst of simultaneous incoming encrypted messages
  across different channels produces no lock contention error; and a local FTS5 query returns matching
  results from a user's own E2E-encrypted conversation history.
- **M99 — E2E opt-in UX**: strictly `DM`-channel-type-only enforcement (never `GROUP_DM`, never any guild
  channel), whispers explicitly excluded (enforced here, referencing M61). Done when: attempting to enable
  E2E on anything but a 1:1 DM is rejected.
- **M100 — Device-linking flow**: primary-device-authorizes-new-device, with text/code-based safety-number
  verification read out of band — never a camera or a QR code, which a terminal cannot show and an SSH
  session cannot photograph. It **reuses `6a`'s comparison surface** (built at M98 for verifying somebody
  else's new device) rather than drawing a second one: the same two fingerprint cards and the same
  match/differ/later decision row, with your own second device as the subject. No history-transfer
  mechanism exists for the newly linked device — it sees only messages sent after linking, by design
  (`architecture.md` §17/8.17). Done when: linking a second device grants it access to ongoing encrypted
  conversations without per-conversation re-verification, and the newly linked device's message history is
  confirmed empty prior to the link event.
- **M101 — Device revocation and E2E trust linkage**: logging out/revoking a device (M11's primitive) also
  revokes its E2E device-link trust. **This is M11's second named gap**, and like M18's it goes *inside*
  `auth.revokeEverything` rather than beside its callers — the function carries the step as a comment today
  precisely so this milestone adds a line instead of auditing four call sites. Done when: revoking a
  device's session also marks it untrusted for E2E purposes.
- **M102 — Ratchet and device-linking fuzz testing**: `go test -fuzz` targeting the M97 library-integration
  code and the device-linking protocol's message handling, with malformed/out-of-order/replayed inputs. Done
  when: the fuzz target runs cleanly for a defined corpus/duration with no crashes or invariant violations
  found.
- **M103 — External cryptographic security review (hard gate, not optional polish)**: a real external audit
  of the `go.mau.fi/libsignal` integration (correct use of the library, key-material handling around it) and
  the fully-custom device-linking protocol. A build/instance-level enforced flag makes E2E genuinely
  unavailable to any account beyond the developer's own test accounts until this milestone is marked
  complete — the flag, not a documentation policy, is what flips availability. E2E encryption must not be
  described as production-ready, marketed, or trusted with real user conversations until this milestone is
  complete. Done when: the flag blocks E2E for a normal account, and the audit sign-off is what flips it.
- **M104 — E2E-aware account data export**: the daemon-performed local decrypt-and-export step for E2E DMs
  (per the key-boundary rule in 8.17 — the daemon, not the CLI/TUI/GUI, holds the keys), producing a
  standalone `local_e2e_export.zip` presented alongside, never merged into, the server-side account export.
  Done when: exporting an account that has E2E conversations produces the separate local zip containing
  their decrypted content, never routed through the server, and the server-side export completes
  independently without attempting to merge it.

#### Phase N — Video/screen-share

- **M105 — GUI/web video connection**: a second, separate WebRTC connection to the SFU for the video track,
  owned directly by the GUI/web client (never the daemon), activating the `supports_video` flag from M33 and
  the codec-agnostic track model from M26. M26 keys admission by connection, so this is a second
  connection id for the same user, and its offer passes M26's validation once video's section bounds are
  raised. Done when: a GUI client can open a video track alongside its existing audio session with no daemon
  changes required. **From M33:** a join replaces the call any older session of the same device left
  (`coordinator.replace`), and a GUI's video connection is a second connection of the same device, so it
  must be exempt from that, keyed on `supports_video` or a connection of its own kind.
- **M106 — Screen/camera capture and selection UI**: GUI-side capture and source-selection interface. Done
  when: a user can choose and share a specific window/screen or camera source.
- **M107 — SFU video track forwarding activation**: verify the already-track-kind-agnostic SFU from M26
  forwards video tracks (including screen-share as a second video track) without any SFU-side redesign, and
  design/implement simulcast/SVC spatial-temporal-layer switching so a participant on a poor connection
  doesn't degrade the whole call — the track-agnostic model from M26 made this additive rather than a
  redesign, but did not implement it, and it is real remaining engineering work (`architecture.md` §17).
  Done when: multiple participants can see each other's video/screen-share simultaneously through the SFU,
  and a simulated poor-connection participant causes the SFU to drop to a lower layer for them without
  degrading other participants' streams. M26 terminates RTCP per hop and drops a receiver's NACK and PLI;
  video answers them here, from the SFU's own buffer and by asking the sender for a keyframe.

  **From M36a: a subscription can cap each kind of slot as well as all of them together.** `cap` is over
  every kind, and a video slot costs about ten audio ones, so one count over both would not hold; `caps`
  holds a count per kind, and `video` is the field this milestone adds. Nothing sets `caps.audio` since
  M36a's revision: a slow downlink lowers the room's audio bitrate and never the voices heard (rule 25), so
  the field was kept for this milestone, whose layers are a kind's own to cap. The listener's budget
  (`voiceworker/internal/downlink`) counts audio alone; whether video's layers are chosen from the same
  measurement, which the SFU's transport-wide number already serves for every slot, is this milestone's
  decision, and so is whether rule 25 says anything of a face.

#### Phase O — Web SPA (later, third-priority client)

- **M108 — BFF cookie-exchange auth layer**: the httpOnly-cookie-issuing layer in front of the token API,
  designed earlier but built only now.

  **This is the milestone that can finally bind the device page's provider buttons**, and it is the only
  one — which is why the loose end is written down here rather than left pointing at "Phase O". M9's
  verification page carries a continuation token to `/authorize` that nothing ties to the browser it was
  issued to, so a link *can* skip the code-entry step. It cannot skip approval, which is where the defense
  actually is (ADR 0028), and binding it needed a browser session no surface in this codebase had. Once
  this layer exists, one does. Note the page must keep working for somebody who has never touched the SPA:
  a session established purely to bind a continuation, not a login.

  **And the gateway, which M18 built for a client that holds its token** (rule 21, raised by M18's
  `/security-audit`). IDENTIFY and RESUME carry the access token *inside the first frame*, which is right for
  the daemon and for any browser that holds a token, and impossible for an SPA that by this milestone's own
  done-when never does. So the BFF has to put a gateway connection in front of the browser without handing
  it a Bearer token. Two shapes, to be chosen here:
  - **the BFF proxies `/gateway`**: it accepts the browser's WebSocket on its session cookie and holds the
    upstream connection itself, identifying with the token it already keeps. The backend gateway is
    unchanged.
  - **a cookie-authenticated upgrade, or a short-lived single-use gateway ticket** the BFF mints.
  Either way, the moment a cookie authenticates an upgrade, the `Origin` check is what stops cross-site
  WebSocket hijacking: M18 left coder/websocket's default refusal of cross-origin upgrades on for exactly
  this, and `internal/gateway/gateway.go` says so. It must stay on wherever the cookie is accepted.

  Done when: the web SPA can log in and receive a session cookie without ever holding a raw Bearer token in
  JS; a device-verification continuation is refused by a browser other than the one it was issued to; and a
  browser holds a live gateway connection without holding a Bearer token, while a cross-origin page cannot
  open one with the user's cookie.
- **M109 — Web SPA rebuild**: adapt the originally-planned React SPA to the current backend/contracts.

  Done when: the SPA builds with its API types generated from `contracts/` rather than hand-written, and a
  person can sign in through the BFF, open a guild, read a channel and send a message in a browser.
- **M110 — Web SPA pane-splitting**: CSS grid/flex-based resizable panes, `localStorage`-based layout
  persistence, independent of the CLI/TUI/GUI layouts.

  Done when: a pane arrangement survives a reload, and changing it leaves the TUI's and GUI's layouts
  untouched — the independence is the point, since the three clients share a daemon but not a screen.
- **M111 — Web SPA E2E export**: the browser-side decrypt-and-export equivalent of M104.

  Done when: a browser produces a decrypted archive of the account's own E2E conversations with no key
  material leaving the page, and the result matches M104's export for the same account.

#### Phase P — Flagship instance Kubernetes deployment (parallel track, not sequential with the feature
phases above)

This phase is a deployment target, not a feature-development phase — it can start once core messaging and
voice are usable (roughly after M37), well before every feature phase above is complete, and continues to
absorb new features (public matchmaking, E2E, etc.) as they land. Do not read it as coming "after" M111.

**Nor read its size as priority.** Twelve milestones here (M112–M123) against M96 plus the bare-metal/systemd
documentation for self-hosting is **deployment complexity, not importance**: the flagship is the one
deployment that needs real horizontal scale and HA (ADR 0021). Both deployment shapes are first-class and
get the same product — ADR 0032 and `architecture.md` §11 say so, and this preamble exists so the roadmap
does not appear to disagree with them.

- **M112 — Helm chart skeleton and API pods**: the base chart structure, the API/gateway `Deployment` behind
  an Ingress.

  **Size the database pool by round trips, not cores, assigned 2026-09-30.** §15.3 sizes `pgxpool` from
  the CPU count, which assumes a checked-out connection is busy — true when Postgres is on the same
  machine and false across a network, where most of that time is spent waiting on round trips. Measured
  at M13a against a real server with a 263 µs round trip: raising the pool from 4 to 16 gave +74–82%
  throughput at 8 concurrent clients and +136–171% at 32, and median send latency at 32 fell from 38.9 to
  14.2 ms. The default stays small, because a self-hosted instance beside its database is the case it is
  right for; what this milestone owes is the chart's pool value and the PgBouncer guidance derived from
  latency and target throughput (Little's law) rather than from cores. `GOGC=200` measured +9–15% on the
  read paths for ~5 MB more resident memory, and belongs in the same values file as a documented knob.

  Done when: `helm install` against an empty cluster brings the API up behind an Ingress and
  `/api/v1/healthz` answers 200 from outside the cluster.

  **From M33:** the voice coordinator deletes every `voice_states` row as its process starts, since a
  single process held every call. With several API replicas that is one replica deleting the others'
  calls, so the rows gain the replica that holds them and each sweeps its own, and a re-check is each
  replica's for the calls it holds, which it already is.

  **From Phase E's `/code-review`:** a join replaces its device's older calls by reading the device's
  `voice_states` rows, and what the process holds from its own books. An older join on another replica
  that records its row after that read is in neither, so with several replicas one device can end with
  two calls. A single process cannot, since its books hold every call. Serializing a device's joins across
  replicas closes it, an advisory lock keyed by account and device for instance; what the lock spans, a
  provision being a network round trip, is this milestone's to measure.
- **M113 — CloudNativePG plus backups**: the Postgres operator in-cluster, with backup and
  point-in-time recovery on **CSI volume snapshots** rather than an object store.

  **This used to archive WAL to in-cluster MinIO (M115), and both halves of that had gone stale.** MinIO's
  community edition is archived — console stripped mid-2025, official binaries and images discontinued,
  the repository no longer maintained — so the destination cannot be deployed. And CloudNativePG
  deprecated the `barmanObjectStore` method it would have used at 1.26, with removal planned for 1.30, in
  favour of the Barman Cloud plugin. Volume snapshots are a first-class backup method in the operator,
  declarative, and need no object storage at all.

  The useful consequence is that this milestone no longer depends on M115, which is the roadmap's only
  case of a milestone needing something numbered after it. Dissolving the dependency is better than
  swapping the two entries, because the numbers are cited across the doc set and the swap would fix an
  ordering problem by creating a renumbering one.

  Done when: a scheduled backup completes against a running cluster, a recovery into a fresh namespace
  reaches a chosen point in time, and neither path requires an object-storage endpoint to exist.
- **M114 — Valkey in-cluster and event-bus/rate-limit activation**: activates the previously-reserved
  pub/sub fan-out (required the moment multiple API replicas run) and switches `ulule/limiter` to its
  Redis-backed store for this deployment specifically.

  **Valkey rather than Redis, decided at M16 and forced rather than preferred.** `redis:7-alpine` resolves
  to Redis 7.4, which is RSALv2/SSPLv1 rather than BSD and reaches end of life on 2026-11-30 — so the
  flagship would be running an unpatched datastore within weeks of that date. Valkey is the Linux
  Foundation's BSD-3-Clause fork of 7.2.4, protocol- and format-identical, and `redis/go-redis/v9` talks to
  it with no code change. Redis 8 was the other candidate and is genuinely open source again under a
  tri-license including AGPLv3; Valkey wins on being plainly BSD with no license to read twice.

  The library and config vocabulary keep the word "Redis" — `EVENTS_BACKEND=redis` names the protocol and
  the limiter's store is called that upstream. Running actual Redis here stays valid.

  Done when: a client connected to one API replica receives an event published by another, and a rate limit
  counts across replicas rather than per pod — the second being the half that silently multiplies the
  configured limit by the replica count if it is missed.

  **And RESUME across replicas, noted at M18's planning (2026-09-30).**
  - **Why it fails today:** M18's replay buffer lives in the process that owns the session. A client
    whose reconnect lands on a different replica is answered with Invalid Session, and has to identify
    again and resync, losing nothing but time.
  - **Why it went unnoticed:** M18's `redis` tests run fan-out and revocation across two replicas, and
    rate limits across two stores, but never a RESUME: the session it names lives only in memory, so it
    is the one gateway property the bus cannot carry.
  - **Rollouts make it routine, not rare.** A replica shutting down sends op 7 and drops its sessions, so
    every client a rollout moves identifies afresh on another replica. M118's staggering keeps that from
    being one stampede, and this choice decides whether it is a resync at all.
  - **The choice owed here:** a replay buffer shared across replicas, or sticky routing at the Ingress.
  - **The done-when this adds:** a gateway client resuming against a replica other than the one it
    identified on either resumes without losing events, or is told to re-identify and does.
- **M115 — In-cluster object storage for attachments**: an S3-compatible backend for attachments (M58),
  and only attachments now that M113 backs up to volume snapshots.

  **Deliberately not MinIO, and deliberately not naming its replacement yet.** MinIO was the original
  choice and its community edition is archived, which is a reason to pick again rather than to pick
  hastily: the candidates differ in ways this milestone is the right place to weigh — SeaweedFS
  (Apache-2.0, the most complete Kubernetes story), Garage (AGPL-3.0, small and single-binary), or Ceph
  via Rook (the most complete S3 semantics and a six-node floor). Nothing above this milestone cares
  which: M58 defines a pluggable storage interface with local disk as the default, and the flagship's
  choice of backend is a deployment decision rather than an architectural one.

  Note the client side is unaffected. `minio-go` is the S3 *client* SDK, Apache-2.0 and maintained, and it
  speaks to any compatible service — the archived project is the server.

  Done when: an attachment uploaded through one API replica is readable through another, and switching the
  backend is a configuration change rather than a code change.
- **M116 — TURN/SFU pods**: `hostNetwork: true`, in their own dedicated "privileged" Pod-Security-Standard
  namespace, separate from the "restricted" API/backend/Postgres/Redis/object-storage namespace.

  Done when: two clients on different networks complete a call relayed by the in-cluster TURN/SFU, and the
  privileged namespace contains those pods and nothing else — the isolation being the reason the split
  exists rather than a tidier layout.

  **The mTLS control channel is this milestone's** (ADR 0023): the transport carrying M26's control
  interface from the backend to SFU pods in another namespace. **From M27:** the TURN pods are given
  `turn.DeriveSecret`'s output, never the signing key; each serves its own replies' rate limit in memory,
  since it is counted per packet; and an allocation ends when its SFU connection does by its idle bound,
  which needs nothing from the control channel. On a self-hosted instance the SFU is in the
  backend's process and the interface is a Go call. The out-of-process SFU also removes the residual M26
  records, that a panic inside Pion's own goroutines ends `norite-server`.

  **M26's cutoff reads two clocks here.** An eviction's cutoff is kept for the provision timeout on the
  SFU's clock, and a provision is refused as stale by comparing its `issued` snowflake, minted on the
  backend's clock, against the SFU's. In one process that is one clock. Across pods, a backend clock
  ahead of the SFU's lets a provision issued before a kick outlive the cutoff that should refuse it, so
  this milestone bounds the skew between them, or carries the backend's clock in the control message.
- **M117 — `cert-manager` plus Ingress TLS**: disables the backend's built-in `certmagic` path for this
  deployment specifically (self-hosted instances keep it).

  Done when: the Ingress serves a certificate issued and renewed by `cert-manager`, and the backend's own
  ACME path is inactive in this deployment while remaining the default everywhere else.
- **M118 — Graceful rollout**: a `preStop` hook sending the gateway's existing `Reconnect` op-code to local
  connections before pod termination, staggered across `terminationGracePeriodSeconds` rather than fired all
  at once, paired with randomized exponential backoff in the daemon's `Reconnect` handling. Done when: a
  simulated rollout of a replica holding thousands of connections does not produce a synchronized
  reconnect spike against the remaining replicas' auth/DB layer.
- **M119 — DB migration Job hook**: a Helm `pre-upgrade`/`pre-install` Job running `golang-migrate`, before
  new pods start.

  Done when: an upgrade carrying a pending migration applies it to completion before any new pod serves
  traffic, and a migration that fails aborts the release rather than leaving two schema versions running.
- **M120 — Secrets**: plain Kubernetes Secrets applied via the Helm chart.

  Done when: every credential the deployment needs is read from a Secret rather than a chart value, and
  `helm template` renders none of them in plaintext.
- **M121 — Autoscaling**: CPU/memory-based HPA via `metrics-server` (connection-count-based scaling
  documented as a future upgrade once M93's metrics are actually scraped by something in-cluster).

  Done when: sustained load adds a replica, the new replica serves gateway traffic without disturbing the
  existing ones, and scaling back down does not drop live connections — which is M118's `Reconnect` path
  doing its job under a second trigger.
- **M122 — NetworkPolicies and namespace isolation**: baseline pod-to-pod traffic restriction, plus the
  backend-side half of the same concern — a trusted-proxy peer allowlist for `httpx.RealIP`. As built at
  M1, the backend honors `X-Forwarded-For` whenever `NORITE_TRUST_PROXY_HEADERS` is on, without checking
  that the immediate peer is actually the Ingress. That is sound for a self-hosted instance reachable only
  through its own reverse proxy, but not here: any pod in the cluster can dial the API Service directly,
  and one forged header per request would then mint an unlimited supply of rate-limit identities — exactly
  the hole the `/64` grouping rule exists to close. Add a configurable trusted-peer CIDR list checked
  against `r.RemoteAddr` before any forwarded header is consulted. Done when: a request arriving from
  outside the configured CIDRs has its `X-Forwarded-For` ignored and is rate-limited by its real source
  address, verified by a test that forges the header from an untrusted peer.
- **M123 — CI-triggered `helm upgrade`**: a simple CI pipeline deployment trigger, not GitOps.

  Done when: a release lands on the flagship without a human running `helm`, and a failed upgrade stops
  with the previous release still serving rather than half-applied.

#### M124–M125 — Gap-closure milestones (numerically appended, logically earlier — same treatment as Phase P)

These two milestones introduce schema/feature scope no earlier milestone covers. Like Phase P, they sit at
the numeric end of the roadmap but are not meant to be read as coming chronologically "after" M123 — each is
annotated below with where it actually belongs.

- **M124 — Read-state sync**: the `channel_read_states` table (per-user, per-channel watermark), a
  REST/gateway path to update it, and a new gateway dispatch event so every attached client — including a
  second daemon on a different machine — reflects accurate unread state, distinct from the daemon's
  ephemeral in-memory scroll/pane state (`architecture.md` §3). A channel is marked read automatically when
  a client's viewport reaches the latest message, debounced. Conceptually belongs in Phase D/G — depends on
  M12 (channels exist) and M18 (gateway dispatch core). Done when: marking a channel read on one client is
  reflected as read when a second client (or a second daemon on another machine) next syncs, without a
  separate mark-as-read action.
- **M125 — Data retention / audit-log pruning**: the configurable pruning seam from `architecture.md` §11,
  wired into `norite instance init` and `instance.toml` (not `norite config set`, which is the
  client's file and never the instance's, M21), default-disabled, scoped to `audit_log_entries`,
  `instance_audit_log` and `message_audit_entries` only — message history and reports are explicitly not
  covered and stay permanent by design. Conceptually belongs in Phase L (self-hosting ops polish) —
  depends on M14 (audit log), M72 (instance audit log) and M16b (the opt-in message audit) existing, no
  other hard dependency.

  **`message_audit_entries` was added to that list at M16b's planning (2026-09-22), and the omission is
  the more interesting half.** Three documents already said this table would be prunable here — M16b's own
  entry ("lets this one carry a retention policy the audit log deliberately refuses (M125 owns pruning)"),
  `architecture.md` §2's DDL comment, and the M15 re-examination in `docs/security-ledger.md` — while this
  entry enumerated two tables and its done-when required *all* message data left untouched
  unconditionally, which would have forbidden exactly what those three promised. A deferral is not
  deferred until the entry inheriting it says so; three pointers and no destination is the shape this
  project's own rule exists to prevent, and it survived because nothing reads a done-when against the
  entries that point at it.

  **The distinction that makes three tables coherent where two were.** `audit_log_entries` and
  `instance_audit_log` are accountability records written about people who never chose them, which is why
  M14's migration says the first is never swept and why a retention window there is an operator's legal
  decision rather than a convenience. `message_audit_entries` is a record a guild switched on for itself
  and can switch off, so a guild that stops recording having no way to stop *holding* what it recorded is
  the odd state, not the safe one. `messages` and `message_edit_history` are untouched by this and stay
  permanent: an edit history with a retention window is one that forgets the edit somebody wants to look
  at, which `000020` settles in as many words.

  Done when: enabling a retention window on a test instance prunes entries older than the window from all
  three tables and leaves newer ones (and all message-history and report data, unconditionally) untouched;
  leaving it disabled (the default) prunes nothing. Note the index cost `000018` flags — a sweep by age
  needs one, and neither the audit log's nor the message audit's current indexes serve it.

**How a screen is scheduled:** `docs/design/tui/` draws every screen in its finished state, so a milestone
that "carries" one builds only the parts whose features exist by then and leaves the rest **absent rather
than inert** — see "Screens are drawn finished; milestones are not" in `docs/design/tui/README.md`. This
bites hardest on E2E: M46, M55, M56, M57, M65 and M74 all carry screens with `◈`, a fingerprint, a keystore
row or a local-search group on them, and all of them precede Phase M. None of that chrome appears before
M99. A badge claiming a guarantee the build does not yet make is worse than no badge (rule 13).

**Dependency notes:** M11a (two-factor authentication) must exist before M71 (Instance Admin tier), whose
authority is otherwise reachable with one factor, and before M100 (E2E device linking), which is authorized
by the primary device and therefore inherits whatever protects a sign-in. M20a (first usable client) depends
on M20 and M15 and is what makes every release from `v0.1.0-alpha` onward something a tester can actually
open. M56a (reactions) depends on M15 and M18, and wants to be decided before M12 wires
`oapi-codegen` even though it is built much later, because the message payload it extends is codegen'd by
four clients. M67a (registration anti-automation) protects M66/M70 and is not urgent in release terms —
the flagship stays closed until Phase P is ready (ADR 0033) — but its *contract shape* is reserved at M12
rather than at M67a, for the same rule-6 reason. M37 (voice opt-out) must exist before M66 (public
matchmaking, which needs the voice+text pair to degrade gracefully). M61 (whispers) must exist before M74 (its
Instance-Admin-facing break-glass view) and before M99 (which excludes whispers from E2E scope). M68
(recently-met) must exist before M69 (friends). M57 (DMs), M68 (recently-met), and M69 (friends) must exist
before M70 (blocks). M11 (revoke-all-sessions) must exist before M72 (bans) and M101 (device revocation↔E2E
trust). M58 (attachments) must exist before M59 (custom emoji). M97 must land before any further work in Phase
M proceeds — its former license-compatibility gate is answered by ADR 0032, and what it leaves behind is the
standing constraint that libsignal is imported only from `daemon/`. Phase P (Kubernetes) depends on M114
requiring Phase D's Redis-fan-out design to already exist as a seam, and on M58 (attachments) preceding M115,
which is a cross-track edge and therefore fine. **M113 no longer requires M115** — it backs up to volume
snapshots — which removes what was the roadmap's only dependency running backwards against its own numbering.
M124 depends on M12 and M18, conceptually belonging in Phase D/G despite its number; M125 depends on M14, M72
and M16b, conceptually belonging in Phase L despite its number — the same "numerically-late,
logically-earlier" treatment already established for Phase P above.
