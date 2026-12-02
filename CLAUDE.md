# CLAUDE.md

This file gives Claude Code (and any other AI agent) the context needed to work on this repo without
re-deriving decisions already made. The full architecture/design rationale lives in `docs/architecture.md`
(committed in this repo) — **read that file for anything not covered here**; this file is the fast-loading
summary + the rules that must hold on every change. `docs/adr/` has short, focused records of the most
contested individual decisions — read the relevant one before proposing to change any of them.

## What this is

Norite is a voice-and-text chat platform, licensed `AGPL-3.0-or-later`. It has two deployment shapes and
**both are first-class**: the free, global, publicly-hosted flagship instance the author operates, and
self-hosting, which is real, fully-built and free — aimed at enterprises and other private groups who want
their own instance. Neither is the product and neither is the sideline; they get the same code, the same
quality bar and the same support commitment. The roadmap looks lopsided (Phase P spends twelve milestones
on the flagship's Kubernetes track against M96 plus documentation for self-hosting) and that is deployment
complexity, not priority — the flagship is the one deployment needing real horizontal scale and HA
(ADR 0021). **Four clients**: a scriptable CLI (the command tree — one action, exit, pipeable), a
full-screen **TUI** (the in-terminal application: panes, chords, 27 specified screens), a native GUI
mirroring the TUI's information architecture, and a lower-priority web SPA built later. The CLI, TUI and
GUI share one local background daemon per OS user account; the CLI and TUI share one command tree, so
`M-x` in the TUI runs every verb (ADR 0026). "CLI" here means the command tree only; where it once meant
both, that conflation is what left the roadmap with six milestones of TUI capabilities and none that drew a
screen. Servers ("guilds"), channels, roles/permissions, real-time text and voice messaging, DMs, presence,
invites, public matchmaking, BYOK end-to-end encryption, client-side plugins, and more all ship as real v1
scope — see `docs/architecture.md` Section 7 for the full list. **Licensed
[AGPL-3.0-or-later](LICENSE)** — free software, publicly, to everyone: anyone may fork, self-host, run and
modify it, and must offer source to the users of any modified network service they run. The name is
reserved under §7(e) by declining to grant it, not by a trademark claim. See
`docs/adr/0032-agpl-license.md`.

## Architecture at a glance

- **Modular monolith backend**, not microservices. Single Go binary, well-separated `internal/` packages,
  each domain (`auth`, `users`, `guilds`, `channels`, `roles`, `messages`, `invites`, `gateway`, `presence`,
  `voice`) owns its own `service.go`/`http.go`/`model.go`/`events.go`.
- **Client daemon.** The CLI and native GUI are thin "attach" UIs over one shared local daemon, which holds
  the actual persistent WebSocket gateway connection, presence/Deep Work state, in-memory scrollback, the
  WASM plugin host, and local bot automation. Two IPC channels: a Unix domain socket / named pipe (CLI+GUI,
  OS-permission-protected, reuses the gateway's own op-code/DISPATCH protocol) and a separate localhost TCP
  port with its own per-session secret (external bot/automation scripts). Voice is deliberately *not* in the
  daemon — a voice-worker subprocess, spawned on demand, owns the whole audio pipeline so a media bug can
  never take down messaging/presence/plugins.
- **Monorepo**: `backend/` (Go) + `cli/` + `gui/` + `daemon/` (Go) + `internal/voice` (Pion SFU/TURN) +
  `contracts/` (OpenAPI + gateway event schema + CLI `--json` schemas, the source of truth every side
  codegens from) + `docker/` (local dev compose stack) + `frontend/` (the later, tertiary web SPA).
- **Real-time**: a WebSocket "gateway" modeled directly on Discord's real protocol (op-codes, HELLO/
  IDENTIFY/READY handshake, heartbeats, RESUME, DISPATCH events), carrying a semver version field
  (MAJOR must match exactly, a defined MINOR-version-back window is tolerated; while MAJOR is 0, MINOR
  must match too — M20's entry). REST is used for all CRUD;
  the gateway is used for live push plus a handful of gateway-only client ops (typing, presence, voice
  state). The same protocol is reused, unmodified, over the local daemon↔CLI/TUI/GUI socket.
- **IDs**: Discord-style Snowflakes (`bigint`, time-sortable), not UUIDs, not serial — see
  `internal/platform/snowflake`. Always JSON-marshaled as a quoted string (avoid JS float64 precision loss).
- **Auth transport**: token-based (Bearer access + refresh tokens, `device_id`-scoped families, OS-keychain
  storage via `zalando/go-keyring`, scoped `api_tokens`) is primary and exclusive for the CLI/TUI/GUI — the
  daemon is the sole holder of its account's tokens, never an attach client. Cookie/CSRF is retired entirely
  for the CLI/TUI/GUI/daemon REST surface; it returns, decided but not yet built, as a BFF-style
  httpOnly-cookie exchange layer in front of the same token API once the web SPA is built (Phase O).
- **E2E encryption**: the daemon — never the CLI/TUI/GUI independently — holds the E2E keystore/ratchet state
  and performs decryption, relaying plaintext to attach clients over the already-trusted local IPC socket.
  Opt-in, `DM` channel type only.

## Tech stack

**Backend**: Go, `chi` (router), `sqlc` + `pgx/v5` (DB access — no ORM), `coder/websocket`,
`alexedwards/argon2id`, `golang-jwt/jwt/v5`, `golang.org/x/oauth2`, `pquerna/otp` (TOTP),
`go-playground/validator/v10`,
`golang-migrate`, `oapi-codegen`, `ulule/limiter`, `testify` + `testcontainers-go`, Postgres (`tsvector` +
GIN + `pg_trgm` for search), Valkey (the BSD fork of Redis 7.2.4 — activated only for the flagship's
horizontal-scale event bus/rate limiting; self-hosted single-process instances never touch it. The
`EVENTS_BACKEND=redis` seam and `ulule/limiter`'s "Redis-backed store" keep that name, which describes the
protocol rather than the product — see M114).

**CLI** (command tree): Go, `urfave/cli` v3 (command tree, flag parsing, `--json`/`--help`, completions —
chosen over `spf13/cobra`), `pelletier/go-toml` v2.

**TUI** (in-terminal client): Bubble Tea + Lip Gloss + Bubbles (Charm stack) with a custom pane/split
engine, `teatest` for testing, `BourgeoisBear/rasterm` for inline images. Screens, keymap and tokens are
specified in `docs/design/tui/` and are normative.

**Native GUI**: Go, Gio (`gioui.org`) — immediate-mode, hand-built widgets, golden-image testing for the
highest-value surfaces.

**Daemon**: Go, `wazero` (WASM plugin sandbox, pure Go/no cgo), `zalando/go-keyring`, `fsnotify`,
`gofrs/flock`, `modernc.org/sqlite` (E2E keystore, pure Go/no cgo).

**Voice-worker**: Go, `pion/webrtc` + `pion/interceptor`, libopus compiled to WebAssembly under `wazero`
(ADR 0036, no cgo), pure-Go capture per OS, RNNoise and WebRTC's APM (AEC3 and AGC2, replacing `libspeexdsp`
per ADR 0023) in WebAssembly too since M30. The *only* binary in the stack where cgo is permitted, and since
M29 it uses none.

**Web SPA** (later, tertiary client): React, TypeScript, Vite, TanStack Query, Zustand, Zod, Tailwind +
shadcn/ui, `react-hook-form`, Vitest + Playwright.

## Non-negotiable rules

These apply to every milestone, not just a final pass — treat a PR that violates these as incomplete, not
"good enough for now":

1. **Every mutating handler checks permissions before writing.** Resolve effective permissions via
   `roles.Resolve(...)` (or an explicit hierarchy check for role/member management) using data freshly
   loaded for the *specific* guild/channel in the request path. Never trust a client-supplied ID without
   verifying it belongs to the actor's claimed context.
2. **Every guild-scoped *administrative* mutation writes an audit log entry**, in the same DB transaction
   as the mutation. A mutation is administrative when it changes what the guild *is*, or exercises
   authority over somebody else — whoever performs it. `guilds.AuditActions()` is the current evidence of
   that definition rather than the definition itself: a new administrative mutation nobody remembered to
   audit is missing from that list, so treating the list as the test would rule it out exactly when the
   rule is needed. **Message content is deliberately outside it**, settled at M15: a member posting where
   they are permitted exercises authority over nobody, while auditing every send would put the product's
   highest-volume write on the audit path and bury the moderation signal the log exists to carry. A
   moderator acting on somebody *else's* message is administrative and is audited. The word was added
   here at M15 — before it, the rule read "every guild-scoped mutation" and M15 would have been the first
   milestone to knowingly violate its letter, which is how a rule stops constraining the next case.
   Guilds that want every message recorded opt in at **M16b**, which writes to its own table and never to
   `audit_log_entries`; **turning that option off is itself administrative and is audited here**, or it
   would be the one setting you could change to hide what you did next.
3. **All SQL goes through sqlc-generated, parameterized queries.** No `fmt.Sprintf`-built SQL, ever.
4. **No mutating logic in GET handlers.** GET must stay side-effect-free — the CSRF double-submit scheme
   depends on this, but that scheme itself only exists for the future web SPA's BFF layer; the
   token-authenticated CLI/TUI/GUI/daemon REST surface has no CSRF exposure at all (no ambient browser
   credentials), so this rule's purpose there is REST hygiene, not CSRF defense.
5. **Gateway events dispatch only after the originating DB transaction commits**, never before, never inside it.
6. **New gateway dispatch types update `contracts/gateway-events.schema.json` in the same commit.** New REST
   endpoints update `contracts/openapi.yaml` in the same commit. These are source-of-truth contracts every
   client codegens from — don't let them drift.
7. **New hot-path queries ship with the index they rely on**, in the same migration. Verify with
   `EXPLAIN ANALYZE` before merging anything on the message/member/channel-list hot paths.
8. **Never log secrets, tokens, password hashes, or raw refresh/reset tokens.** Refresh tokens and password
   reset tokens are stored only as SHA-256 hashes, never in plaintext, never logged.
9. **User-generated content is never rendered as raw HTML.** Every client's renderer goes through an
   allow-listed markdown-subset renderer; never `dangerouslySetInnerHTML` (web) or unescaped terminal output
   (CLI) on user content.
10. **Voice (audio) is real v1 functionality, not deferred.** Voice/video schema, permission bits, and
    channel types already exist and are largely *active* now (`GUILD_VOICE`, `PermConnectVoice`, etc.) —
    don't remove or restructure them. What's still deferred-but-seamed is video/screen-share specifically:
    `PermVideoVoice`, `GUILD_STAGE_VOICE`, and the `supports_video` capability plumbing must never be
    removed even though video itself isn't built yet.
11. **Voice/audio media (capture, encode, the SFU connection) must run in the isolated voice-worker
    subprocess**, spawned on-demand by the daemon — never in the daemon process itself. A crash there must
    never take down messaging/presence/plugins.
12. **Every WASM host-function exposed to plugins must be capability-gated** against that plugin's approved
    manifest grants (hash-pinned at approval time); every plugin instance gets enforced CPU/memory quotas and
    a wall-clock timeout per invocation — no plugin code path is exempt "just this once."
13. **Any server-side feature that reads message content** (search, moderation visibility, audit-diffing,
    edit-history, link-preview generation, account export) **must explicitly exclude E2E-encrypted DMs** —
    never assume plaintext is available; E2E is never offered for `GROUP_DM`, guild channels, whispers, or
    voice — `DM` only, full stop.
14. **Every Instance Admin action** (bans, report resolution, license/entitlement changes, admin-tier grants)
    **writes to `instance_audit_log`** in the same transaction, with the same rigor required for guild-scoped
    audit logging.
15. **New gateway dispatch types and REST endpoints that affect CLI-observable state must also update the
    CLI's `--json` output schema** in `contracts/`, in the same commit — a versioned source-of-truth
    contract, not best-effort output.
16. **Any new local IPC surface** (daemon↔CLI/TUI/GUI socket, the local bot-automation port) **must state its
    trust tier explicitly** in its design — OS-permission-protected (first-party clients) vs.
    secret-protected (external scripts) — never assume the two are interchangeable.
17. **A ban or self-service account deletion must invoke the general-purpose revoke-all-sessions primitive**
    (force-close live connections, revoke refresh/scoped tokens, revoke linked-device E2E trust) — no
    separately-implemented, potentially-incomplete cleanup path for either.
18. **Any server-side feature that fetches a user-supplied URL** (link previews today, anything similar
    later) **must route through the SSRF-protected dialer** (rejects private/loopback/link-local resolved
    IPs, checked at actual connect time), with a strict request timeout and a response-size cap — never a
    plain, unbounded `http.Get` on a user-controlled URL.
19. **Any untrusted text rendered by the CLI** (usernames, message content, link-preview titles, plugin
    manifest descriptions, webhook display names, anything else user- or third-party-controlled) **must pass
    through the terminal-safe sanitization function first** — never written to the terminal raw.
20. **Any server-side feature that gates delivery or visibility to a user** (DM send, whisper send, friend
    request, presence, notification dispatch, and guild-channel gateway fan-out specifically) **must check
    the `blocks` table.** This includes the real-time gateway dispatch path, not only REST mutation handlers.
    **One stated exception: instance announcements (M93a)**. They are authored by the instance rather than
    by any account, so there is no author for a block to name; the sending admin appears only in
    `instance_audit_log`. Anything that shows its sender to readers is not an announcement, and the rule
    applies to it in full.
21. **Any new REST endpoint or gateway event affecting CLI-observable or browser-observable state must be
    sanity-checked against real browser constraints** (CORS, request chattiness, BFF-auth-compatibility) at
    the time it's added — never deferred silently to Phase O just because the web client isn't built yet.
22. **Copyleft is allowed in the clients, never in the backend.** `daemon/`, `cli/` and `gui/` may take
    AGPL-compatible dependencies including GPL-3.0 and MPL-2.0 — that is what makes `go.mau.fi/libsignal`
    usable at M97. `backend/` takes permissive dependencies only: MIT, BSD-2-Clause, BSD-3-Clause, ISC,
    Apache-2.0, Unlicense — **and not MPL**. ADR 0032 gives the reason: the daemon is permanently
    copyleft-locked the moment libsignal lands, while the backend stays relicensable for exactly as long as
    it is copyleft-free, and that option costs nothing to keep. `just license-check` enforces it, but
    **CI cannot see C libraries linked via cgo** — Phase E's Opus/RNNoise/APM and Phase N's video codecs
    get checked by hand.
23. **Never merge `backend/` code from anyone but the copyright holder without a signed copyright
    assignment.** CI protects the dependency half of rule 22; nothing can protect this half but not
    merging. A single un-assigned contribution ends the backend's relicensability permanently, and a
    substantial patch pasted into an issue and copied in is the same contamination as a merged PR —
    reimplement independently rather than copy. The client modules take contributions under a DCO
    `Signed-off-by` instead, where the contributor keeps their copyright: the daemon is permanently
    copyleft-locked at M97 anyway, so there is no option there left to protect. `CONTRIBUTING.md` states
    both; the assignment instrument itself is not written yet and must be reviewed before anyone signs it.
24. **Every hand-written `.go` file carries its two-line SPDX header** — `SPDX-FileCopyrightText` then
    `SPDX-License-Identifier: AGPL-3.0-or-later`, the first two lines, blank line after. Never the bare
    `AGPL-3.0`, and never a maintained year range. Generated files are exempt, detected by their
    `Code generated … DO NOT EDIT.` marker rather than by a path list. Nothing else in the repository
    carries a header — not SQL, not Markdown, not YAML; `LICENSE` covers the whole work.
    **`just spdx-check` enforces all of it and CI runs the same checks**, because the header pass was
    one-off and what decays a rule like this is the next file, not the ones it converted.
25. **Everyone in a call who speaks is heard.** Nothing the client, the voice-worker or the SFU decides on
    its own drops a voice: a slow link lowers the call's bitrate (M36a), never the voices heard, and a room
    is never larger than what every listener has a slot for (`voiceproto.MaxRoom`). What makes somebody
    unheard is a person's own choice (a local mute, `norite voice streams`) or moderation (a server deafen,
    a lost `PermSpeakVoice`, a kick), never a link, a load or a bound the code reached. The author called it
    an absolute rule of logic: a design that would make a listener hear fewer people for any other reason
    is the author's decision to take, not an optimization. M36a's first design capped a listener's slots on
    a slow downlink, passed its done-when, its manual pass and its review, and was replaced for this.

## Directory layout (see `docs/architecture.md` §1 for full detail)

```
backend/       Go modular monolith — cmd/server, internal/{config,platform,auth,users,guilds,guildauth,
               channels,roles,messages,dispatch,gateway,presence,voice,db}, migrations/, and gatewayproto/
               (the gateway's wire format, outside internal/ because the daemon imports it)
cli/           The `norite` binary — the scriptable command tree (internal/cliapp) *and* the TUI
               (shell, panes, chords, screens); one binary, two front ends onto one command tree
gui/           The native GUI — Gio app, mirrors the TUI's screens; shares the daemon/config model
daemon/        Shared background daemon — gateway client, dual IPC, plugin host, config/state files
internal/voice/  Pion-based SFU, embedded TURN server (lives under backend/, server-side infra)
contracts/     openapi.yaml (REST), gateway-events.schema.json (WS), CLI --json schemas — source of truth
               (also dependency-licenses.txt, the committed license inventory — ADR 0032)
docker/        docker-compose.yml (postgres, valkey, backend hot-reload) — local dev + self-hosted prod
frontend/      React SPA — the later, tertiary web client (Phase O)
```

## Common commands

- `just dev` — run the full local stack (docker-compose: postgres, valkey, backend w/ air; frontend w/ vite
  joins at Phase O)
- `just test` — every Go module's tests, **with `-race`**, because that is what CI runs and a gate that
  differs from CI is not a gate. Since M30, the voice-worker's timing and differential tests run after the rest
  without it, in CI too, five of them since M36a:
  - the two differential tests, which the detector slows eighteenfold through wazero's interpreter;
  - the latency budget, which times the program the detector slows;
  - M31's shaped-link test, which times a queue and a delay in two real calls;
  - M36a's shaped-downlink test, which does the same in four.

  **Needs a running container runtime**: the backend's integration tests start a real Postgres via
  `testcontainers-go`, and since M18 a Valkey for the Redis paths. Costs about 1.6x, not the 10x the race
  detector is reputed to, since most of that time is Postgres round trips. Frontend tests join at Phase O.
- `just test-short` — unit tests only, skipping everything container-backed. Fast inner loop, not a
  substitute for `just test` before pushing.
- `just lint` — `go vet` + `golangci-lint` per module (frontend ESLint/`tsc --noEmit` at Phase O)
- `just db-migrate` — apply pending migrations (runs the server's own `-migrate-only` mode, so it takes the
  exact same advisory-lock-guarded code path a real startup does)
- `just sqlc-generate` / `just sqlc-check` — regenerate the committed sqlc layer / fail if it's stale
- `just security-scan` — `govulncheck ./...` plus `just license-check` (+ `pnpm audit` and `Trivy` once
  frontend/ and Dockerfiles exist)
- `just spdx-check` — fail if any hand-written `.go` file is missing its rule-24 header, if a generated one
  grew a header, or if a non-Go file did. Sees untracked files too, so it answers the same as CI on a file
  you have written but not yet staged.
- `just release-dry-run` — the release short of signing and publishing: `goreleaser check`, every archive
  for every OS and arch into `dist/`, then `norite about` from this machine's archive must report a stamped
  revision `git cat-file` finds. Signing needs the release workflow's identity, so a `v*` tag is its first
  real run (M20a). CI's `build` job runs the same snapshot release on every push.
- `just trusted-root` — regenerate the trusted root the daemon's updater verifies releases against, from
  Sigstore through TUF, and commit the diff after reading it. CI fails when the committed copy is behind.
- `just build-local` — plain `go build` of all four binaries into `./bin/`, at paths that do not vary by
  platform the way `just build`'s goreleaser output does. `just notices` and CI's assertions both read them.
- `just install` — build this checkout's client the way a release does and install it as `install.sh`
  does from a checkout: `~/.local/bin`, the daemon registered and restarted, and no install receipt, so the
  updater never writes a release over a development build. What is left is `norite setup`. Arguments go to
  the script (`--bin-dir DIR`, `--no-daemon`).
- `just install-server --url URL [--docker-postgres]` — the other side: `install-server.sh` building this
  checkout's server, an instance in `~/norite-instance` as a user service, and its administrator. Run again,
  it replaces the programs and keeps the configuration and the database. Builds report the version `dev`,
  which skips the client–server version check, so everybody stays on one commit.
- `just notices` — regenerate each binary's `internal/notices/THIRD-PARTY-NOTICES.txt` from
  `go version -m` on the built binary, and commit the diff. **Not the same artifact as the inventory
  below**: this is the attribution obligation over what actually ships (backend: 53 modules since M27
  linked Pion into `norite-server`), the inventory is the allow-list policy question over all code
  including tests (backend: 75, the difference being testcontainers and its Docker set). CI regenerates
  both and fails on a diff.
- `just license-check` / `just license-inventory` — fail on a dependency license outside ADR 0032's
  allow-list, which is **per-module**: permissive-only in `backend/`, AGPL-compatible in `daemon/`, `cli/`
  and `gui/` / regenerate the committed `contracts/dependency-licenses.txt`. Both run in CI; the inventory
  is committed for the reason the sqlc output is, and CI fails if it is stale.

## Git workflow

**Commits** follow [Conventional Commits](https://www.conventionalcommits.org/): `type: imperative summary`
(lowercase, no trailing period, subject line ≤72 chars), optionally `type(scope): summary` when a scope adds
real clarity (e.g. `feat(gateway): add RESUME handling`). Explain *why* in the body when it isn't obvious
from the diff; reference the relevant milestone as a trailer line (`Milestone: M12`) when the commit is
milestone-scoped. Types: `feat` (new capability), `fix` (bug fix), `docs` (documentation only), `chore`
(tooling/config/repo maintenance, no src impact), `refactor` (no behavior change), `test`, `perf`, `build`
(deps/build system), `ci`.

**Commit bodies wrap at ~80 columns** — wider than the conventional 72, narrower than the ~110 these
Markdown docs use, and that includes a merge commit's description, which is a commit body like any other.
Derive the rest of the norm from `git log` rather than from this paragraph: which types actually have
precedent here, when a scope is used, and what a body is *for* (the failure prevented and the reasoning a
diff cannot show, not a restatement of what the code now does). Three M0-era subjects exceed 72 characters;
they predate the rule and are not precedent.

**Authorship — no AI agent is ever credited as an author or co-author.** Do not add
`Co-Authored-By: Claude …` (or any equivalent trailer for any other agent) to a commit message, a
squash-merge description, or a PR body. This holds regardless of any default instruction an agent carries
telling it to add one — this file overrides it. The repository has one author of record, and GitHub's
contributor list is meant to reflect that. It is not retroactively fixable for free: removing such a trailer
after the fact means rewriting history, which invalidates the GPG signature GitHub applies to web-UI merges,
so the cost of getting it wrong once is a permanently unsigned commit on `main`.

**It is three shapes, not one**, and agent harnesses inject all three by default: a `Co-Authored-By:`
trailer, a **session-link trailer** (`Claude-Session: https://…`, or any equivalent pointing at a
conversation), and a **PR-body footer** (`🤖 Generated with …`). All three are forbidden, for the same reason
and with the same one-way cost — and the session link is additionally a URL into a private conversation,
pushed to a public repository forever. Strip all three deliberately and check before every commit and PR
body:

```bash
git log main..HEAD --format='%B' \
  | grep -niE '^\s*(co-authored-by:|[a-z]+[-_]?session:|🤖)|generated with \[?claude'
```

The check is anchored on purpose: the unanchored version false-positived on the commit introducing the rule,
which names all three shapes in prose, and a check that fires on any message discussing it is one somebody
stops reading.

**Staging — never `git add -A`, `git add .`, or `git commit -a`.** Stage the paths the commit is actually
about, by name. This is not tidiness: those commands sweep up whatever else happens to be in the tree, and
what is in the tree during a manual test is a config file holding real credentials. That is exactly how a
GitHub OAuth client secret reached a pushed commit on the M9 branch — swept into a commit whose subject and
body were entirely about something else, so nothing in the review would have drawn an eye to it.

**Before every commit, read what is staged and confirm no credential is in it.** `git diff --cached` in
full, not `--stat`. Look for anything shaped like a key, a token, a password, a client secret or a
connection string with a password in it — in *any* file, including ones the commit is legitimately
touching. `.env`, `docker/docker-compose.yml` and anything under `docker/` deserve a second look, because
they are where a real value gets typed during local testing.

**A committed secret is not fixable by a later commit.** Removing it means rewriting history, and once the
branch has been pushed the object stays fetchable from the remote by SHA regardless — so the only step that
actually protects anything is revoking the credential at the provider. Treat any secret that reaches a
commit as compromised from that moment, revoke first, and rewrite afterwards as hygiene rather than as the
fix. The cost of getting this wrong once is a rotation, not a cleanup.

**Two local git hooks back the two rules above**, in `.git/hooks/`, which git does not track — so a fresh
clone has neither, and neither is where the rule lives. They are a backstop under the habit, not a
replacement for it.

- `commit-msg` rejects a message crediting an AI agent, in all three shapes. It caught only the first until
  M15, when one of each was tested rather than assumed covered; the shape a harness injects next is one
  nobody has written a pattern for, and the hook cannot see a PR body at all.
- `pre-commit` rejects staged content that looks like a live credential: a provider token format
  (`ghp_`, `AKIA`, `AIza`, a PEM private-key header), a secret-named setting given a long opaque value, or
  a `.env` file forced past `.gitignore`. It deliberately ignores values that announce themselves as fakes
  — `dev-only`, `insecure`, `example`, `changeme`, `test…key` and similar — because this repository is full
  of those on purpose, and a hook that cried wolf would be `--no-verify`'d within a week. It never blocks a
  commit that *removes* a secret.

Rewriting either to be stricter is fine; making either the reason a rule above is not followed is not.
`--no-verify` exists and is sometimes right — a deliberate fake the filters do not recognise is the usual
case, and labelling the value is the better fix.

**Branching**: `main` always reflects the state right after the most recently *completed* milestone — never
a half-finished one. Each milestone (see `docs/roadmap.md`) gets its own branch, named `m<N>-<kebab-slug>`
matching the milestone's title (e.g. `m1-backend-skeleton`). Child branches off a milestone branch are fine
for exploring an approach within that milestone; merge them back into the milestone branch, not `main`,
before the milestone branch itself merges into `main` once its "done when" criteria are met.

**Every milestone branch reaches `main` through a Pull Request — always, even solo. Never a direct/local
merge into `main`, and never a fast-forward merge** (M0 alone was fast-forwarded, before the rule). **A
regular merge commit is the default** (since M4): the milestone's sub-commits stay on `main`, so the
detailed history survives even if the PR does not. Squash is acceptable for a milestone whose intermediate
commits genuinely aren't worth keeping, but it is the exception; never fast-forward either way. **`main` is
tagged at every milestone completion** (`git tag m12`).

The merge commit's **subject must be the PR title and its body the milestone summary** — GitHub's defaults
("Merge pull request #N from …") are not acceptable, because they are what turns the first-parent view into
noise.

**A milestone PR's title starts `M<N> — `, and therefore so does the merge commit's subject**, as every
milestone entry in `git log main --oneline --first-parent` has since M7; the subjects without one are the
PRs that were not milestones. The prefix makes the first-parent view answer "which milestone was that?"
without opening anything, and it is the half of this convention an agent drafting a PR keeps dropping. The
≤72-character limit counts the prefix. The title after the prefix is a description, not a restatement of
the milestone name — `M14 — the guild audit log, and what it records`, not `M14 — Guild audit log`.

Together the merge commit, the PR and the tag are how history stays navigable: **`git log main
--oneline --first-parent`** is the milestone-level view (plain `--oneline` shows every sub-commit), the
merged PR holds the review discussion, and a diff between two milestone tags (`git diff m4..m12`) jumps
straight to "what changed between these two milestones." M0–M3 predate the convention: they left loose
commits on `main`, and their PRs no longer exist, since the repository was re-created on 2026-08-11 with
identical commits and tags but no pull requests, so for that range the tags are the only navigation.

## Milestone status

**Phases B, C, D and E are complete** (B through M11a, C through M17 with M13a built last, D through M24, E
through M37, its Snap package having moved after the GUI as M78b). **Phase F is next.** The
dependency-ordered roadmap, `M0` through `M125` plus suffixed insertions, with Phase P (the flagship's
Kubernetes track) running in parallel, is `docs/roadmap.md`, which is also the authority for what each
milestone owes. The list below is one line per milestone: what it built, what its manual pass and reviews
found, and what was not walked are in its roadmap entry, its ADRs, `docs/security-ledger.md` and its
commits, and this file's history keeps the long versions of these lines.

**A completed milestone's line says `done` and nothing about its tag.** The tag is always the milestone number
lowercased, and `git tag` states it. Never write `(tag pending)`.

**`M<N>a` means "inserted after `M<N>`"**, so a milestone can go at its dependency position without
renumbering every reference. Letters run `a`, `b`, `c` in insertion order. Fifteen exist: `M11a`, `M13a`,
`M16a`, `M16b`, `M20a`, `M36a`, `M56a`, `M62a`, `M67a`, `M72a`, `M72b`, `M76a`, `M78a`, `M78b`, `M93a`.
A list that names its own members drifts on the next insertion, so check it:
`grep -cE '^- \*\*M[0-9]+[a-z] — ' docs/roadmap.md`. **A suffixed milestone can be retired and its
number is never reused**: `M17a` was folded into M20, and `M37a` moved after the GUI as `M78b`.

**Releases follow Semantic Versioning, and a milestone tag is not a version** (ADR 0033). `v0.1.0-alpha` at
M20a, `v0.1.0` at the end of Phase D, the next MINOR at the end of each later feature phase through Phase O
(`v0.12.0`); Phase P and M124–M125 move no version. PATCH releases may be cut at any time; other pre-releases
are the author's option. The version stays `0.x` until every milestone is done, and while MAJOR is 0 any MINOR
may break compatibility. `1.0.0` comes last, after a `v1.0.0-rc.N` stage. Self-hosting is open from the first
release, without a support commitment before `1.0.0`; the flagship stays closed to non-developer accounts
until Phase P is ready.

**Tags**: release tags have three components (`v0.1.0-alpha`); release automation fires on `v*` only; `m<N>`
is the milestone marker, and a commit completing a phase carries both. **Tagging is the author's step: an
agent never creates a `v*` tag or bumps a version.**

- **M0 — monorepo scaffolding**: done.
- **M1 — backend skeleton**: done. Config, logging, httpx, the database, rate limiting, sqlc, migrations.
- **M2 — CLI skeleton and `norite instance init`**: done. The `norite` command tree and the wizard.
- **M3 — daemon lifecycle stub**: done. The single-instance lock, the log, `norite daemon` per OS.
- **M4 — backend auth core**: done. Snowflakes, argon2id, access, refresh and API tokens.
- **M5 — transactional email and password reset**: done. The non-blocking mail queue, the always-202 reset.
- **M6 — OAuth backend flow**: done. Google and GitHub with PKCE and a client-bound exchange code (ADR 0024).
- **M7 — `norite login`, password plus keychain**: done. `daemon/credentials`, `termsafe` (ADR 0025).
- **M8 — CLI OAuth loopback flow**: done. The loopback listener the instance redirects to (ADR 0027).
- **M9 — headless device-code fallback**: done. The verification page with an explicit approval (ADR 0028).
- **M10 — `norite instance init` finish, and registration hardening**: done. Bootstrap, invites (ADR 0029).
- **M11 — session revocation primitive**: done. `revokeEverything`, `logout/all` (ADR 0030).
- **M11a — two-factor authentication**: done. TOTP and recovery codes behind `factorProof` (ADR 0031).
- **M12 — guilds, channels and roles**: done. `roles.Resolve`, the `authorize` chokepoint, fifteen routes.
- **M13 — overwrites, hierarchy, role assignment**: done. Standing, escalation-checked assignment.
- **M13a — guild ownership transfer**: done (built after M17). Owner checks decide from the locked guild row.
- **M14 — guild audit log**: done. The read surface, `changes` diffs built in every writer.
- **M15 — core messaging**: done. `messages`, `guildauth`, rule 2 narrowed to administrative mutations.
- **M16 — guild reports**: done. `reports`, the reporter never named to a moderator.
- **M16a — message edit history**: done. The history route, with the current version, in one snapshot.
- **M16b — opt-in message audit**: done. The per-guild recording switch, `message_audit_entries`.
- **M17 — message tagging**: done. `tags`, private tags invisible as 404.
- **M18 — gateway protocol core**: done. The handshake, RESUME, dispatch after commit, audiences.
- **M19 — daemon as gateway client**: done. The session source, refresh on the server's clock, bounded state.
- **M20 — daemon↔client local IPC**: done. The attach socket, the relay, forty verbs, `--json` schemas.
- **M20a — first usable client**: done. The terminal client's home and pane, guild invites, the first release.
- **M21 — config file**: done. `daemon/config` with edits by byte range, the split toggle, `norite config`.
- **M22 — local bot-automation port**: done. The secret-protected port, API tokens forwarded to one instance.
- **M23 — daemon lifecycle polish**: done. `norite logs tail`, stop through the socket, the crash file.
- **M24 — client auto-update**: done. The signed-release updater with staging, trial and rollback (ADR 0020).
- **M25 — mic-permission and global-hotkey spike**: done. A finding, no code (ADR 0034).
- **M26 — Pion SFU core**: done. Rooms, admission by DTLS fingerprint, allocation-free forwarding (ADR 0023).
- **M27 — embedded TURN plus STUN**: done. A relay to the SFU alone, an ICE-lite SFU, `[voice]`.
- **M28 — voice-worker subprocess and IPC**: done. `norite-voice`, `daemon/voiceipc`, the supervisor.
- **M29 — Opus audio pipeline**: done. libopus in WebAssembly with no cgo (ADR 0036), capture on each OS.
- **M30 — Audio DSP**: done. RNNoise, AEC3 and AGC2 in one WebAssembly module, the order in Go.
- **M31 — Adaptive bitrate and congestion control**: done. A controller of the worker's own on TWCC feedback.
- **M32 — Mic permission, real implementation**: done. The worker reports both devices, each OS worded.
- **M33 — Voice signaling, real**: done. Op 4, the coordinator, `voice_states`, re-checks that end a lost right.
- **M34 — Voice control surface**: done. Self mute and deafen, local mute, stream cap, the DSP's verbs mid-call.
- **M35 — Voice input mode**: done. The RNNoise gate and push-to-talk on an OS-wide key the daemon holds.
- **M36 — Voice auto-rejoin**: done. The breadcrumb in `state.json`, a lost call joined again within 60 s.
- **M36a — Voice downlink adaptation**: done. A slow downlink lowers the bitrate and never the voices heard.
- **M37 — Voice deployment opt-out**: done. HELLO's `features`, a voice channel's own text, `voice (off)`.

## What keeps coming back

The milestones' lessons, kept as rules once their stories were cut: each name says where it was learned, and
that milestone's roadmap entry, commits and ledger entries hold the detail.

**Before building**
- **Planning finds that the entry is not the milestone.** Read the roadmap entry against `architecture.md`,
  the ADRs, the screens and the code before building. Every milestone from M12 to M29 found something wrong or
  missing that way, while every test was green.
- **Read the done-when clause by clause before calling a milestone done**, and ask of each clause what would
  have to break for it to go red (M18, M23). A clause that cannot fail is not a clause.
- **Ask what failure a done-when's test reproduces before building to it** (M27): a relay forced on a client
  that never needed one proved nothing.
- **Build a named library with the release's flags before designing around it** (M25): read its source, not
  its README. A library's default is a decision made for somebody else's deployment (M27).
- **A deferral repeated from a comment is not evidence** (M7, M19): two of M7's three were closed by reading
  the code they described.
- **A plan lists every decision it makes, one by one, each with a recommendation and one or two real
  alternatives and what each costs** (M36a). A decision reported without its alternatives reads as already
  taken, and the author cannot choose.
- **A mechanism that relieves a resource by taking something from a person is a product decision** (M36a).
  The slot cap passed its model, its done-when, its manual pass and its review, and dropped the third voice
  by design; that everyone in a call is heard was written nowhere until the author heard it. When a design
  trades away what a person gets, say so in the plan as the author's decision, not as a mechanism.

**Proving it**
- **Prove a guard by removing it**: watch a named test fail, put it back, and check that the mutation landed.
  A mutation that does not compile, matches nothing, breaks the statement around it, or passes for another
  reason proves nothing (M14, M15, M17). Run mutations with `-count=1`, in a process group a timeout kills
  whole (M28). A mutation that survives is a finding about the tests (M23).
- **A guard held twice needs three runs to prove**: each alone, then both (M16b, M17).
- **A test can pass for a reason other than its name**: a deadline that closes the connection anyway, actors
  that overlap, a host that serves no archive (M17, M24, M27), a benchmark whose every call failed (M29).
- **A test faster than the bound it tests sees only the coalescing** (M34). Updates sent quicker than their
  250 ms spacing folded into one before the spacing ran, and a test of the spacing passed with it removed.
  Pace the input to the bound, and drain what comes out as it comes.
- **A guard is proved only from the state it guards** (M36). Two guards on how a call ends, one for an end
  the worker gave a reason for and one for a session lost before the call was up, survived their removal:
  no test had a call up when the end came, so both paths ended it anyway. When an end is handled by how far
  the thing got, each test reaches that point first.
- **A loss is staged the way it happens** (M36). Every test lost the gateway session under a call whose
  media stayed up, and the rejoin worked. A real network cut and an instance's restart end the media first,
  ICE failing or the SFU closing with a reason, and neither was rejoined until the manual pass cut a link
  and restarted a server. Before trusting a recovery, cause the loss the way the world does.
- **A test's silence is not a device's** (M29). Digital silence hid the comfort noise that real quiet
  makes DTX send, and every talk-spurt played 440 ms late. Feed a test the signal the device delivers.
- **A model that never pauses cannot see a clock wrap, or a conversation** (M36a). The downlink's model spoke
  without a break, and so did the done-when's tones; a room falls quiet for a minute, which sends nothing, and
  abs-send-time read across that gap was 64 s wrong. When a value wraps, test across a gap longer than half
  its period. The same model then hid two counts of the voices that disagreed, the worker's over a second and
  the SFU's over five, which agree while everybody speaks at once and nowhere else: four people talking in
  sentences showed it at the first pass. Give a model the pauses people make (`sim.turns`).
- **A test of what is sent is not a test of what is heard** (M30). A sender too slow for real time encoded
  half its frames, and its test counted encodes, while the far end played silence for ten seconds. Assert
  at the far end.
- **A simplification no test can see is not proof it is safe** (M30). The reference's stamp was removed
  because removing it failed no test, and no test held a sender behind for a second, which is when AEC3
  resets without it. Ask what regime would need the thing before deleting it.
- **Code compiled for the host is only as right as the compiler for each architecture** (M29). Hold it to
  a reference byte for byte, on every architecture a release ships.
- **A stand-in must fail the way the real thing does**: a proxy that forwards the FIN, sequence numbers that
  jump, a seed whose ids cluster or whose distributions share a modulus (M16, M19, M26), a room whose
  delay never moves (M30), a worker that took a frame before its answer, which the real one refuses (M34).
  A schema-checked fake cannot see wording or a screen, and a test that feeds a parser raw output has not
  tested what the runner hands it (M19, M20a, M24).
- **Test the configuration the defaults produce** and the one the documentation tells an operator to write, on
  a machine with more than one interface (M27, M28). Run `-race` and vet every new test file for every OS it
  claims to run on (M27, M28).
- **When the question is "which program", the test needs two programs** (M25). A setting's storage is not the
  setting: change it the way a person does (M25).
- **A race is staged, never raced**: hold one side with a hook, a gated bus or a held transaction, and wait
  for the other to block. A race the test cannot provoke is pinned by asserting the property instead (M13a,
  M15, M18).
- **Assert whole messages, not `Contains`** (M13a): a sentinel's text leaked into every refusal while every
  test passed. `TestRefusalsCarryOnlyTheirOwnMessage` holds it.
- **A test that waits on a channel the guard was meant to close hangs instead of failing**: bound every wait a
  removed guard could leave open (M28).
- **Gates in a chain need `&&`, not `;`** (M18). Hold a cost by counting, not by a wall-clock limit (M21).
- **A job inserted among another job's steps takes the rest of them** (M29). YAML says nothing, and the
  steps it took stopped running where they belonged. Read a workflow's job list back after editing it.

**Designing it**
- **When a value that never changed starts changing, enumerate every reader of it**; when an event starts
  mattering, every writer (M13a, M18). When one method needs a cutoff or a lock, ask which of its siblings
  race the same way (M26).
- **Refuse on unlocked data, then lock**, and take the weakest lock that orders what must be ordered
  (`FOR NO KEY UPDATE`, M13a). A fix that adds a lock is a new place for that bug.
  `TestARefusedCallerTakesNoLockOnTheGuild` walks every refusal with the row held.
- **Rule 1 and read consistency are different properties**: two reads that must agree share one
  `REPEATABLE READ` read-only snapshot (M16a).
- **Lifting a requirement and lifting a refusal are two changes** that look like one (M16a). A default with no
  documented exit gets routed around, so give it one in the chokepoint, where a grep finds every use:
  `AuthorizeChannelIgnoringVisibility` (M16a).
- **When a rule says what a check must not key on, ask separately what it must** (M18).
- **Two surfaces for one object must agree, and the contract says which is right** (M18).
- **Whatever a stranger's server, a peer or a worker sends is bounded where it is kept**, not only where it is
  read, and against a hostile sender (M19, M24). Measure a bound against the live shape (M24) and as a cost
  (M21). A ceiling that follows another is bounded with it (M20a). A bound on what a peer declares is not a
  bound on what it can make the server hold (M26).
- **A guard measured against a wrapping number stops guarding at the wrap** (M26). A reason cut to a bound
  must cut on a character boundary, or its encoding exceeds the bound (M28).
- **An identifier minted after the thing that needs it cannot scope it** (M27). The fix that removes the
  sending beats a filter on where it goes (M27).
- **Assign a `time.AfterFunc` result under the lock its callback takes** (M27).
- **A resource tied to a session lives as long as the session's resume window** (M33). A dead caller stayed
  listed for two minutes while the SFU had dropped it in seconds. When something ends with a session, ask
  what a crash leaves visible, and for how long, and have whatever sees the end first tell whatever keeps
  the record: the SFU tells the coordinator (M33's `/code-review`).
- **Say why on the channel that closes** (M33). A reason sent on another channel races the close it
  explains, and the close wins: the SFU sends it on the data channel before closing.
- **`os/exec` gives a child the parent's whole environment by default** (M28).
- **A fix for one platform's cosmetics is a change to how that platform stops the program** (M23).
- **When a fix narrows a rule, ask what the narrower rule cannot say**, and make it say so in the output
  (M21).
- **Measure the off path before designing the on path** (M16b), what grows with something other than the
  audience (M18), and plans under the generic plan pgx prepares, on skewed data (M13a,
  `TestMemberRoleReadsCannotScanTheWholeGuild`).
- **A message describes the outcome**: write it after the last step that can fail, from what happened, and
  read every sentence a person will see against the real program (M19, M22, M28). An answer sent once a
  change is asked for, before the program it asks has made it, describes the state before (M34's
  `processing`, M35's `voice mode --key`).
- **A hook is placed by what follows it, not by the event's name** (M36). `NewSession` fires on a fresh
  session before the connection is live, so that the previous call goes first, and a rejoin started there
  was refused. Before using a hook to start work, read where in its sequence it runs and what is true yet.
- **A service's definition applies to whatever it comes to spawn** (M35). M3 made the LaunchAgent
  `Background` for a process nobody waited on, M28 gave it a real-time child at the same priority, and
  nothing asked again until a busy Mac ended a call. When a process gains a new kind of work, reread what
  its service definition says about it.
- **Anything written for a platform nobody ran says so**, in the entry, the guide, the commit and the code
  (M23).

**Reviewing and testing by hand**
- **Run the review again after fixing what it found**: a round's fixes are code nobody has reviewed (M22,
  M24). `/code-review`, `/security-sweep` and `/optimization-review` ask different questions, and each found
  what the others walked past (M15, M19).
- **The manual pass finds what reads wrong**: wording and screens, which no review and no schema-checked fake
  sees (M19, M20a, M22). It also finds what a person does next: M34's follower handled the headset pulled
  out, and the pass plugged it back in.
- **A manual pass that needs an init system, a reboot, a login session or another OS runs in an unprivileged
  VM**, or on a machine the author names, and only after asking. Never a privileged container: one ended the
  author's desktop session at M23. Check the hash of what a pass runs (M26), and where a virtual device is
  wired rather than what it was asked to be wired to (M25).
- **A pass's step checks the state it measures, before and after** (M35). The first Mac script polled a key
  during a call that had already ended, and its question about what TextEdit received answered for no call.
- **A slowness put down to cost is measured where it happens, one thing varied at a time** (M35). M34 read
  frames skipped under launchd as the DSP's cost, beside a measurement of a quarter of a core from Terminal.
  The same programs under three process types named the cause in one run.

## Conventions, by area

Each milestone settled conventions the next one follows rather than re-derives. They live beside the code
they govern, in a `CLAUDE.md` of their own, which Claude Code loads when a session works under that
directory, on top of this file; a session about to change code there without having opened a file in it
reads that file first. They were moved there verbatim from this file on 2026-12-01, one block per
milestone, each naming the milestone whose roadmap entry and commits hold its reasoning. A block lives
where most of its code does, and each file names the blocks kept elsewhere that also govern code under it.

| File | Blocks |
| --- | --- |
| `backend/CLAUDE.md` | the backend's own (start-up order, middleware, errors, transactions, rate limiting, sqlc, logging); auth M4; mail M5; OAuth M6; session revocation M11; second factor M11a; device code M9; instance administration and registration M10; CLI OAuth M8; guilds, permissions and the audit log M12; hierarchy and overwrites M13; audit log M14; messages M15; reports M16; opt-in recording M16b; gateway and dispatch M18 |
| `backend/internal/voice/CLAUDE.md` | SFU M26; TURN M27; voice signaling M33 |
| `cli/CLAUDE.md` | the CLI side M2; attach socket and relayed verbs M20; guild invites and the first client M20a; the first run (`easier-setup`) |
| `daemon/CLAUDE.md` | the daemon side M3; client auth M7; gateway client M19; client config and the daemon's own requests M21; automation port M22; lifecycle and log M23; updater M24; voice input M25; the microphone's way through M35 |
| `daemon/internal/voiceworker/CLAUDE.md` | voice-worker M28; voice control surface M34; rejoining a call M36; what an instance runs M37 |
| `voiceworker/CLAUDE.md` | audio pipeline M29; audio DSP M30; adaptive bitrate M31; the call's devices M32; downlink M36a |

Two blocks govern the whole repository and stay here.

**Toolchain and CI**, from M1 on:

- **Toolchain pinning: seven versions move together, and two of them have no pin to read.**
  - `golangci-lint` (config in `.golangci.yml`) and `sqlc`: exact versions in `ci.yml`'s `env:` block and in
    the justfile. `just lint` warns when the local golangci-lint differs.
  - `goreleaser`: in the justfile, `ci.yml` and `release.yml`, with `release.yml`'s `COSIGN_VERSION` and the
    cosign-installer tag beside it. Never `latest`, or an upstream release is first tested by the run that
    publishes.
  - `go-licenses`: `go_licenses_version` / `GO_LICENSES_VERSION`, at its `/v2` module path. It decides from
    the code in front of it (v1 reports one licence per `LICENSE` file, v2 every one), so its version changes
    the result.
  - `docker/docker-compose.yml`'s `golang:` image must keep up with the workspace's highest `go` directive
    (**1.26.0**), or `just dev` cannot build the backend. CI never runs compose, so nothing else notices.
  - **The Go a source-processing tool was built with** must be at least the toolchain's. `golangci-lint` and
    `govulncheck` built by an older Go cannot parse a newer standard library, and fail every module.
    `go version -m $(which golangci-lint)` is the only way to read it.
  - **`govulncheck` is deliberately unpinned**: it answers from a database fetched at run time, so a new
    advisory failing an unrelated PR is the product, and pinning the binary would not prevent it. After a
    toolchain upgrade, reinstall it with `go install golang.org/x/vuln/cmd/govulncheck@latest`.
- **Every generator is invoked as `go run …@{{version}}`** (`sqlc`, `oapi-codegen`, `go-licenses`,
  `goreleaser`), never from a binary on `PATH`, which a distro package can shadow with another version: that
  once made `just license-inventory` produce a different inventory from CI's. `golangci-lint` stays a real
  binary because it is too slow under `go run`, which is why it is the one that warns on a mismatch.
- **CI runs six jobs**: `lint`, `test`, `test-arm64`, `codegen`, `security` and `build`. `security` is
  `govulncheck` per module, the command `just security-scan` runs, and it is blocking. `test-arm64` runs the
  voice-worker's tests on an arm64 runner, because its codec is WebAssembly compiled to the host's
  instructions and is only as correct as wazero's compiler for that architecture (M29).

And on packages, from the `package-managers` branch (ADR 0035):

- **The package definitions restate a release too.** `.goreleaser.yaml`'s nFPM packages, casks, Scoop and
  winget manifests and AUR packages name the same archives, programs and notice paths as `install.sh` and
  `install.ps1`; a change to one changes the others in the same commit. `just release-dry-run` checks
  each client package holds its three programs and its marker.
- **A package installs files and starts nothing.** `norite login` offers the service (M23). No package
  script reaches a user's service manager: removal says what to run.
- **A packaged install is its package manager's to update.** The daemon checks and names the command.
  How it knows is `daemon/internal/updater/packaged.go`: the `packaged-by` marker a package installs, or
  the directory Homebrew, winget or Nix installs into. A new channel is a row there and in ADR 0035 §4.
- **A packaged daemon starts the version installed over it**, by watching the path it was started by
  (`updater/replaced.go`) and ending its run as an update does. Only a packaged daemon, never on Windows,
  never during a voice session.
- **A service names the path the manager keeps.** `daemonctl` takes the daemon beside the link first,
  because Homebrew and Scoop replace what the link points at on every upgrade.
- **Each channel is gated on its own secret** in `release.yml`, and skipped while it is unset. Pre-releases
  are never packaged.
- **The GPG key for the apt, rpm and pacman repositories never enters this repository.** It is
  `Alexnex31/packages`' secret, whose workflow verifies the release's cosign signature and checksums
  before signing anything, and never runs on a pull request.

## Project-specific skills

**Not in the repository** — `.gitignore` excludes `.claude/`, so these live on the maintainer's machine
only. A fresh clone has none of them. They encode conventions that are all written down in the
repository's `CLAUDE.md` files and in `docs/`, so nothing is lost by their absence; treat the list below as
a description of the workflows, not as files to open. Anything a skill enforces that is *not* also stated
there is a documentation bug — fix it there rather than relying on an untracked file.

Where they exist, invoke with `/<name>`:

- `/onboard` — **mandatory orientation for a fresh session**, and the one to run before any other. Its
  core is a rule pass that cannot be skipped on the grounds that this file is already in context: having a
  document loaded and having read it are different things, and the failure mode of the first is an agent
  that violates a rule it could quote. It requires all 25 to be restated **in the agent's own words**
  before any work is proposed — paraphrase rather than quotation, because copying proves retrieval and
  paraphrasing proves reading, and because the result is visible to whoever is reading the output. It then
  has the session derive milestone state from `git` rather than from "Milestone status" above, which is
  written at completion and is behind by design mid-milestone; read the authority its task needs rather
  than the ~7,000-line doc set; and run the enumerated-fact self-checks. It gives the authorship rule a
  section of its own, because an agent's harness actively instructs it to add all three forbidden shapes
  and the local hook is a partial, untracked backstop rather than a guarantee. It also sends the session
  to `README.md` — the only outside-in view of the project, and the one place a wrong claim is wrong in
  public. **It deliberately contains no rules of its own** — a second copy in an untracked file is the
  drift this section warns about, so it points at this file and defers.
- `/new-endpoint` — scaffold a new REST route (sqlc query → service → handler → OpenAPI contract → tests).
- `/new-gateway-event` — scaffold a new real-time dispatch event end-to-end (backend publish → schema →
  frontend/daemon-side zod/dispatcher).
- `/db-migration` — add a schema migration with the indexes its queries need, wired through sqlc.
- `/security-audit` — this project's own security checklist (permissions, audit log, token/credential
  hygiene, plugin sandbox boundaries, E2E exclusion, XSS/terminal-escape safety, secrets) — complements the
  generic `/security-review` skill.
- `/security-sweep` — the third security mode, and the one whose durable half is committed. `/security-audit`
  walks the 25 rules and cannot find what no rule covers; `/security-review` finds OWASP-class problems and
  **destroys everything it does not report** — a confidence floor of 8 plus category exclusions that forbid
  reporting unbounded growth and rate limiting, both of which are invariants here. The sweep is that
  discovery with no floor and no exclusions, where **verifying each candidate against the code replaces the
  threshold as the noise control**, and every candidate ends in one of three buckets: fix now, deferred to a
  named roadmap entry, or rejected into `docs/security-ledger.md`.
- `/optimization-review` — the performance counterpart to `/security-audit`, against `docs/architecture.md`
  §15 and rule 7: hot-path identification first, then missing indexes, N+1s, avoidable round trips,
  per-request work that belongs at construction, allocation, backpressure and payload shape. Findings carry
  an evidence tier (Measured / Structural; speculative ones are not reported), and it refuses the
  optimizations that would trade a non-negotiable rule — cached permissions, an async audit write, a
  dispatch moved inside its transaction, a fan-out that skips the `blocks` check.
- `/ship-milestone` — the git workflow above in operational form: commit and PR-title length checks, the PR
  template followed literally, the merge commit's subject and description, and the tag.
- `/plan-milestone` — a milestone's plan beside the repository, and its report to the author: every
  decision listed separately, each with a recommendation and one or two real alternatives and their costs.
- `/docs-audit` — the doc set read against itself and against the code: a requirement no milestone owns, a
  count drifted from what it counts, a ledger entry whose reopening condition has arrived.

## Where to look for more detail

The doc set has one authority per topic — if two files seem to cover the same ground, that is drift and
should be fixed, not tolerated:

- `docs/design/tui/` — **what the terminal client looks like and does.** `SCREENS.md` (27 screens with
  stable ids `1a`…`7a`), `KEYMAP.md`, `TOKENS.md`, and `README.md` (the grid, the responsive rules, and the
  corrections applied to the original handoff). Normative: milestones cite screen ids rather than restating
  them, and `mockups.dc.html` is an illustrative rendering, not authoritative where it disagrees.
- `docs/architecture.md` — **what the system is.** Full Postgres DDL, the permission-resolution algorithm,
  the exact gateway op-code/frame shapes, the daemon/CLI/TUI/GUI design, the voice architecture, the complete
  REST endpoint list, the OAuth linking/PKCE flow, deep dives on security (§14) and performance (§15), and
  the known tensions and accepted limitations (§17). Read it before making an architectural decision this
  file doesn't already cover.
- `docs/roadmap.md` — **what gets built, in what order.** `M0`–`M125`, phase-grouped, with Phase P running
  as an explicitly parallel track. The single source of truth for milestone numbering *and* for what each
  milestone owes — read the entry rather than a summary of it, including this one, because a restatement
  here is a second copy that drifts. `architecture.md` §13 only points here, for the same reason.
- `docs/security-ledger.md` — **every security finding this project rejected, and why.** Not a
  vulnerability list (those get fixed, and the commit is the record) and not a backlog (a finding worth
  doing later goes in the roadmap entry that inherits it). It holds the third case, and it exists because
  a filtered finding is a destroyed one: on the M13 branch a 403-versus-404 oracle was filtered at
  confidence 6, vanished, was re-derived by the next review pass, and was real. Every other kind of
  decision here has somewhere durable — ADRs, roadmap entries, the optimization review's "deliberate
  non-optimizations confirmed" — and security rejections were the one kind with nowhere, so they came
  back. **Read it before reporting a finding**; each entry carries the condition that would reopen it.
- `docs/trying-the-alpha.md` — **how somebody runs an instance and joins it from other machines**, linked
  from the README rather than inside it, with `docs/trying-the-alpha-on-windows.md` for joining from a
  Windows PC. They are the alpha's guides, not self-hosting documentation, which is M96's and replaces
  them. Their commands are ones a stranger will paste, so a change to a flag, a default or a config key
  they name is a reason to walk them again. They hold the commands and keep details after them; how a
  feature works, such as calls in `docs/voice-calls.md`, has a document of its own.
- `docs/adr/` — **why the contested calls went the way they did.** Superseded ADRs stay, marked as such in
  both directions. `SECURITY.md` covers vulnerability-reporting process, not architecture.
- **The `CLAUDE.md` beside the code** — **the conventions each milestone settled**, in the module they
  govern (the table under "Conventions, by area"). Read the one for the directory a change touches before
  changing it.
