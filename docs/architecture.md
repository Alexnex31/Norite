# Architecture — Master Plan

> This is the canonical, version-controlled architecture reference for **Norite**. It is a snapshot of the
> plan the project was bootstrapped from — keep it updated as real decisions supersede it (a stale doc that
> nobody trusts is worse than no doc; if you deviate from something here, update this file in the same PR).
> See also: `/CLAUDE.md` for the fast-loading summary + non-negotiable rules, and `docs/adr/` for short,
> focused records of the most contested individual decisions below, and `docs/roadmap.md` for the
> dependency-ordered milestone sequence (`M0`–`M125`) that this document deliberately does not restate.

## Context

Norite is a voice-and-text chat platform, licensed `AGPL-3.0-or-later` (§11). It has two deployment shapes
and **both are first-class**: the free, global, publicly-hosted flagship instance the author operates (§12),
and self-hosting, which is real, fully-built and free — aimed at enterprises and other private groups who
want their own instance. Neither is the product and neither is the sideline. Four clients: the
scriptable CLI (§4), the full-screen TUI (§4a), a native GUI (§5), and a lower-priority web SPA built later
(§9) — the first three sharing one local background daemon per OS user account, as the Clients bullet
below sets out. The full scope described here is realistically multi-year,
systems-engineering-team-sized work; the milestone roadmap (§13) is a long-term dependency-ordered critical
path, not a near-term promise. No scope described in this document is removable; the roadmap is ordered so
the most foundational pieces land first.

Locked-in decisions:
- **V1 scope is large and real, not text-first-then-later**: guilds/channels/roles/permissions, real-time
  messaging, DMs, presence, invites, **voice calling on every client including the terminal ones**, BYOK
  end-to-end encryption (DM-only), public matchmaking, friends, blocks, Deep Work, message tagging,
  whispers, regex notification filters, per-guild custom emoji, incoming webhooks, a client-side WASM plugin
  system, P2P file transfer, the Instance Admin/reports moderation system, and self-hosting infrastructure
  (SMTP, automatic HTTPS) all ship in v1. Video/screen-share is the one genuinely deferred-but-seamed piece.
- **Clients**: four, not three — the scriptable CLI (the command tree, §4) and the full-screen TUI (§4a)
  ship in one binary and share one command tree, the native GUI (§5) mirrors the TUI's information
  architecture, and the web SPA (§9) is third and lowest-priority. All are thin UIs; CLI, TUI and GUI
  attach to one shared local daemon per OS user account (§3) which does the real work. See [ADR
  0009](adr/0009-cli-and-gui-client-architecture.md).
- **Backend architecture**: Go modular monolith (single deployable), organized so pieces could be peeled into
  services later, without building actual service separation now. See
  [ADR 0001](adr/0001-modular-monolith.md).
- **Auth**: token-based (Bearer access + refresh, OS-keychain storage, `device_id`-scoped families) for the
  CLI/TUI/GUI/daemon; email/password + OAuth (Google/GitHub) with account linking at the backend. See
  [ADR 0011](adr/0011-token-based-client-auth.md).
- **Security and performance are first-class concerns**, not an afterthought pass at the end — §14 and §15
  below are as load-bearing as the feature sections and should be implemented alongside each milestone, not
  deferred.
- **License**: `AGPL-3.0-or-later` — free software, granted publicly to everyone by the license text (§11).
  Anyone may fork, self-host, run and modify it, and must offer source to the users of any modified network
  service they run. The name is reserved under §7(e) by declining to grant it, not by a trademark claim.
  Dependency policy splits by module: permissive-only in `backend/`, AGPL-compatible in the clients. See
  [ADR 0032](adr/0032-agpl-license.md).
- **Commercial model**: two independent deployments of the same codebase, both first-class — the free
  flagship instance the author operates (Kubernetes, §12) and free self-hosting. Nothing is sold to a
  self-hoster; under AGPL there is nothing to sell them. What is commercial needs no license grant at all:
  flagship subscription perks, paid support, hosting and managed instances. No shared multi-tenancy, no
  "Platform Operator" tier. See [ADR 0032](adr/0032-agpl-license.md) and
  [ADR 0019](adr/0019-platform-scope-and-commercial-model.md).
- **Account lifecycle (deletion/export)** is planned now, alongside auth, rather than retrofitted later.

---

## 1. Monorepo Layout

```
/
├── backend/                     # Go modular monolith
│   ├── cmd/server/main.go       # composition root
│   ├── apicontract/             # oapi-codegen types for contracts/openapi.yaml, committed; outside
│   │                            #   internal/ so the daemon and CLI decode with them too (M19)
│   ├── internal/
│   │   ├── config/              # config.go: typed Config struct, env-bound, validated at startup
│   │   ├── platform/
│   │   │   ├── database/        # pgxpool setup, RunInTx helper, migration-on-startup + advisory lock
│   │   │   ├── snowflake/       # ID generator + Snowflake type
│   │   │   ├── logging/         # zerolog setup, context-scoped logger helpers
│   │   │   ├── httpx/           # response envelope, error->HTTP mapping, JSON helpers, secure headers
│   │   │   ├── events/          # Bus interface (Publish/Subscribe), in-process + Redis impls
│   │   │   ├── ratelimit/       # ulule/limiter middleware, in-memory + Redis stores, /64 IPv6 grouping
│   │   │   ├── storage/         # attachment storage interface (local disk / S3-compatible via minio-go)
│   │   │   ├── mail/            # wneessen/go-mail wrapper, async send queue
│   │   │   └── license/         # offline Ed25519-JWT license file validation
│   │   ├── auth/                # password.go, jwt.go, oauth.go, tokens.go (device_id families), handlers
│   │   ├── users/  guilds/  channels/  roles/  messages/  invites/
│   │   ├── guildauth/           # the channel/guild authorization chokepoint, extracted from guilds at
│   │   │                        #   M15 so messages/, reports/, tags/ and whispers/ can reach it
│   │   │                        #   without importing guilds (ADR 0008's layers live here)
│   │   ├── presence/            # Deep Work status, persisted
│   │   ├── friends/  blocks/  matchmaking/  tags/  whispers/  notifications/
│   │   ├── emoji/  webhooks/
│   │   ├── instanceadmin/       # instance_bans, instance_audit_log, reports (instance-scoped half)
│   │   ├── reports/             # unified reports system (guild + instance routing)
│   │   ├── dispatch/            # the event shape and the after-commit publisher every domain package uses
│   │   ├── gateway/             # gateway.go, conn.go, session.go (resume buffer), index.go, fanout.go
│   │   │                        #   (block-aware from M70); the wire format is backend/gatewayproto,
│   │   │                        #   outside internal/ so the daemon can import it (M19)
│   │   ├── voice/                # Pion SFU: rooms, connections, slots, the control interface (M26);
│   │   │   │                    #   the stack starting it with TURN (M27)
│   │   │   ├── coordinator/      # op 4's other half: authorize, provision, voice_states, re-checks (M33)
│   │   │   ├── turn/             # embedded pion/turn server, relaying to the SFU alone (M27)
│   │   │   ├── rate/             # the one-second meter and strikes the SFU and TURN share
│   │   │   ├── pionlog/          # Pion's logs into the server's logger
│   │   │   └── voicetest/        # test client and the harness, never in a release
│   │   └── db/                   # sqlc-generated, one package, narrow interfaces consumed per-domain
│   ├── migrations/               # golang-migrate .sql up/down, go:embed'd into the binary
│   ├── sqlc.yaml
│   └── go.mod
├── cli/                          # The `norite` binary — command tree (§4) and TUI (§4a)
│   ├── cmd/app/                  # main() only: process lifetime and exit codes, nothing else
│   ├── internal/cliapp/          # urfave/cli v3 command tree, global --json/--help flags, completions
│   ├── internal/<command>/       # one package per command group, e.g. instanceinit (`norite instance init`)
│   ├── internal/verbs/           # the relayed verbs: guild, channel, role, member, overwrite, message,
│   │                             #   report, tag — ids only, one confirm helper, paged lists (M20)
│   ├── internal/daemonclient/    # attaching to the daemon, and every relayed outcome's exit code (M20)
│   ├── internal/output/          # one result as text or as lossless, terminal-inert JSON (M20)
│   ├── internal/clierr/          # the values main decides exit codes from: 2 usage, 3 unavailable, 4 refused
│   ├── tui/                      # pane engine, keybindings, markdown renderer, image rendering
│   └── go.mod
├── gui/                          # The native GUI — Gio
│   ├── app/                      # Gio window/event loop
│   ├── widgets/                  # hand-built: message list, pane tiling, voice UI, settings, whiteboard
│   └── go.mod
├── daemon/                       # Shared background daemon
│   ├── cmd/daemond/              # main() only: process lifetime, signals, exit codes
│   ├── credentials/              # the stored session: keyring-or-file secret, record, device identity
│   ├── termsafe/                 # the blanket terminal-escape sanitizer every untrusted string passes;
│   │                             #   outside internal/ so the CLI imports it (moved from cli/ at M19)
│   ├── internal/daemonproc/      # single-instance flock, log rotation, starts and stops each component
│   ├── internal/paths/           # the per-user 0700 state directory, resolved per platform
│   ├── internal/session/         # the token source: refresh ahead of expiry on the server's clock, the
│   │                             #   credential watch (M19)
│   ├── internal/gatewayclient/   # holds the real WS connection: handshake, RESUME, close codes (M19)
│   ├── internal/state/           # in-memory account, guild summaries, bounded message buffers (M19)
│   ├── internal/backoff/         # the one retry policy the session and the connection share
│   ├── internal/attach/          # the attach socket's server: peer check, bounded fan-out, resync (M20)
│   ├── internal/relay/           # attach clients' REST calls, made with the daemon's token (M20)
│   ├── internal/automation/      # the local port for scripts: secret, token forwarding, bounds (M22)
│   ├── ipc/                      # the attach socket's protocol and client half, outside internal/ for the
│   │                             #   CLI and GUI (M20), and the automation port's frames (M22)
│   ├── config/                   # the client config: its keys, loader, byte-range edits over go-toml
│   │                             #   v2 under a flock, export/import and the two clients' merge (M21);
│   │                             #   outside internal/ for the CLI, the TUI and the GUI
│   ├── atomicfile/               # the one temp-file-plus-rename writer, directory fsync included (M21)
│   ├── statefile/                # reads state.json, the daemon's own file; outside internal/ (M21)
│   ├── internal/statefile/       # writes it: internal, so only the daemon can (M21)
│   ├── internal/configwatch/     # the fsnotify watch on the config files' directories (M21)
│   ├── internal/toggle/          # the same-machine config toggle, as requests the daemon answers (M21)
│   ├── plugins/                  # wazero host, capability manifest + hash-pinning
│   ├── voiceipc/                 # the worker's pipe protocol, outside internal/ for the worker (M28)
│   ├── internal/voiceworker/     # spawns, supervises and ends the worker; the Signaler seam (M28)
│   ├── e2e/                       # keystore (modernc.org/sqlite), ratchet, single-writer goroutine, FTS5
│   └── go.mod
├── voiceworker/                  # norite-voice: a separate binary, the only place cgo is permitted
│   ├── internal/session/         # the worker's WebRTC connection to the SFU (M28)
│   ├── audio/                    # capture and playback in pure Go, one backend per OS (M29)
│   ├── opus/                     # libopus in WebAssembly under wazero, a cgo twin behind a tag (M29)
│   └── go.mod
├── frontend/                     # React + TS SPA — the later, tertiary web client (Phase O)
│   ├── src/{app,features,gateway,api,stores,components}/
│   └── e2e/                       # Playwright
├── contracts/
│   ├── openapi.yaml               # REST contract — single source of truth
│   ├── gateway-events.schema.json # WS dispatch payload contract
│   ├── daemon-ipc.schema.json     # the daemon's attach socket, sharing the gateway's frames (M20)
│   ├── daemon-automation.schema.json  # the daemon's port for scripts: its frames and its file (M22)
│   └── cli-json/                  # CLI --json output schemas, versioned
├── docker/docker-compose.yml      # postgres, valkey, backend (air hot-reload) — local dev + self-hosted
├── deploy/helm/                   # flagship Kubernetes Helm chart (§12)
├── .env.example
├── .github/workflows/ci.yml
└── justfile                       # just dev / test / lint / build / db-migrate / security-scan
```

**Production deployment story, self-hosted**: single binary + Postgres (+ Redis only if/when the flagship
activates it — self-hosted single-process instances never do). Bare-metal/systemd and docker-compose are
both supported production paths. The backend auto-runs migrations on startup (§2, advisory-lock-guarded,
blocking) and optionally provisions its own TLS via `certmagic`. **Production deployment story, flagship**:
Kubernetes via the Helm chart in `deploy/helm/` — see §12.

---

## 2. Backend (Go modular monolith)

> **Open decision — squashing the migration history at v1.** Nothing has been released, so no database
> outside a developer machine has ever run these migrations, and their usual justification — preserving
> data you cannot drop — does not apply yet. They still earn their place for three reasons that are not
> about data: `sqlc.yaml` names `migrations` as its schema source, so the set *is* the schema every query
> is type-checked against; each file carries the measured `EXPLAIN` output and the index reasoning for the
> change it makes; and the ordering records real constraints, such as `audit_log_entries` having to exist
> at M12 because it references `guilds(id)`.
>
> Collapsing them into a single `000001_init` at v1 is a legitimate and common practice, and the argument
> for it grows as the count does. It should happen *at* v1 rather than before — doing it earlier pays the
> cost twice, since every milestone from here adds more — and whoever does it has to carry the per-file
> reasoning into the squashed file or into this section, or it is lost. **Once `v0.1.0-alpha` ships (ADR
> 0033), self-hosted instances run these migrations too**, so a squash at `1.0.0` has to ship with an upgrade
> path from the last `0.x` schema or say plainly that `0.x` instances start over. `0.x` carries no migration
> guarantee, which permits either answer; it does not make the choice. The `down` files are the weakest
> part of the set today and are explicitly dev-reset tools rather than supported rollbacks; `000020`'s
> says so in as many words.
>
> Recorded at M15 because the question was asked and deserved an answer somewhere durable, not because a
> decision has been taken.


**Router**: `go-chi/chi/v5`. **DB access**: `sqlc` over `pgx/v5`/`pgxpool` — no ORM, 100% of queries
parameterized by construction (§14). **WebSocket**: `coder/websocket`. **Other concrete deps**:
`alexedwards/argon2id`, `golang-jwt/jwt/v5`, `golang.org/x/oauth2` (PKCE), `go-playground/validator/v10`,
`golang-migrate/migrate/v4`, `oapi-codegen` (generates Go request/response types + routing from
`openapi.yaml`, wired starting at the milestone that first defines guild/channel endpoints), `ulule/limiter/v3`,
`zerolog`, `testify` + `testcontainers-go`, `google/go-github`, `PuerkitoBio/goquery`, `wneessen/go-mail`,
`caddyserver/certmagic`, `pion/turn`, `pion/webrtc` + `pion/interceptor`, `minio-go`, `govulncheck` (CI tool).

**Where the choice was contested**, so it isn't relitigated later: `zerolog` over `zap` and stdlib
`log/slog` for allocation-free structured logging on the gateway hot path; `certmagic` over the lower-level
`autocert` for its more robust renewal/retry/storage handling; `wneessen/go-mail` over bare `net/smtp`,
which is too low-level, without pulling in a templating engine for one or two plain emails; `minio-go` over
the full `aws-sdk-go-v2` — it speaks S3 and is far lighter for a single bucket; and `PuerkitoBio/goquery`
(a jQuery-like API over `golang.org/x/net/html`) for OpenGraph `<meta property="og:...">` extraction.

Each domain package has the same shape: `service.go` (business logic + permission checks — **every**
mutating method takes an already-authenticated `actor` and calls `roles.Resolve` before touching data),
`http.go` (chi sub-router), `model.go`, `events.go` (dispatches after a DB transaction commits, never
before). Services depend on narrow repository interfaces over the single `internal/db` sqlc package.

**Middleware chain order** (outermost first): `SanitizeInboundRequestID` → `RequestID` → `EchoRequestID` →
`RealIP` → `Recoverer` → `SecureHeaders` → `logging.RequestLogger` → `RateLimit` (route-bucketed, `/64`
IPv6 grouping, §14) → `refuseWhileStarting` (503 on every route but `/healthz` until migrations finish) →
`AuthenticateBearer` (populates `actor` from the JWT access token; 401 if absent on
protected routes) → domain handler. No CSRF middleware exists on this surface at all — see "Auth design"
below.

Two of those exist for the same reason and make the same call. `SanitizeInboundRequestID` and `RealIP` both
decide whether a client-supplied forwarded header may be believed, and both answer "only when
`trust_proxy_headers` is on". A request ID is not merely cosmetic: it is echoed to the client, written into
every log line, and returned in every error body, so adopting the caller's own value on a directly-exposed
process lets unrelated requests be collapsed under one ID and lets arbitrary text ride into the logs.
Neither decision is re-made further down the chain.

### Data model (Postgres) — full DDL sketch

**ID strategy**: Discord-style Snowflake (`bigint`), `internal/platform/snowflake` — unchanged from the
original design: 41 bits ms-since-epoch, 10 bits `node_id`, 12 bits per-ms sequence, monotonic even across
clock adjustment, JSON-marshaled as a quoted string.

```sql
-- Core (unchanged in shape from the original plan; abbreviated to load-bearing columns)
CREATE EXTENSION IF NOT EXISTS citext;

CREATE TABLE users (
  id bigint PRIMARY KEY, username citext UNIQUE NOT NULL, email citext UNIQUE NOT NULL,
  password_hash text NULL, display_name text NOT NULL, avatar_hash text NULL,
  email_verified_at timestamptz NULL,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz NULL
);

CREATE TABLE oauth_identities (
  id bigint PRIMARY KEY, user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  provider varchar(32) NOT NULL, provider_user_id varchar(255) NOT NULL, email text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (provider, provider_user_id), UNIQUE (user_id, provider)
);

-- Added at M6. In-flight authorization requests: the bridge between /authorize and /callback.
-- PKCE requires the code verifier to be known to this server and nobody else, so it cannot travel in the
-- `state` parameter (which passes through the browser and the provider) — hence a row. Single-use.
CREATE TABLE oauth_states (
  id bigint PRIMARY KEY, state_hash bytea NOT NULL,      -- sha256; raw value only in the redirect URL
  provider varchar(32) NOT NULL,
  code_verifier text NOT NULL,                            -- necessarily plaintext: sent to the provider
  flow_challenge bytea NOT NULL,                          -- sha256 of the *client's* verifier (ADR 0024)
  client_redirect_uri text NOT NULL DEFAULT '',           -- M8: loopback listener to return to, or ''
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL, consumed_at timestamptz NULL
);

-- Added at M6. The bridge between a completed callback and a client that wants tokens: the callback
-- cannot redirect with a token pair without putting credentials in a URL, so it hands over a one-time
-- code instead, traded at POST /auth/oauth/exchange. Also serves the CLI loopback flow (M8).
CREATE TABLE oauth_exchange_codes (
  id bigint PRIMARY KEY, code_hash bytea NOT NULL,
  user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  flow_challenge bytea NOT NULL,                          -- carried from oauth_states; checked at exchange
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL, consumed_at timestamptz NULL
);

-- Sessions/tokens: token-based auth for CLI/TUI/GUI, device_id-scoped refresh families (ADR 0011)
CREATE TABLE sessions (
  id bigint PRIMARY KEY, user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  device_id text NOT NULL,                     -- stable per daemon install; scopes the refresh-token family
  refresh_token_hash bytea NOT NULL,            -- sha256, raw value never stored
  device_name text, ip_address inet,
  created_at timestamptz NOT NULL DEFAULT now(), last_used_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL, revoked_at timestamptz NULL,
  replaced_by_id bigint NULL REFERENCES sessions(id)   -- rotation chain, scoped WITHIN one device_id only:
                                                        -- reuse-detected replay revokes only that device's
                                                        -- chain, never another device's (the M28-era bug
                                                        -- this schema specifically prevents)
);
CREATE INDEX ON sessions (user_id) WHERE revoked_at IS NULL;
CREATE INDEX ON sessions (device_id);

CREATE TABLE api_tokens (                      -- scoped personal/bot tokens, replaces the old refresh-cookie model
  id bigint PRIMARY KEY, user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name text NOT NULL, token_hash bytea NOT NULL, scopes text[] NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(), last_used_at timestamptz NULL, revoked_at timestamptz NULL
);

CREATE TABLE device_codes (                    -- CLI headless/SSH sign-in (M9, ADR 0028)
  id bigint PRIMARY KEY,
  device_code_hash bytea NOT NULL,             -- SHA-256; this half redeems for a token pair
  user_code varchar(9) NOT NULL,               -- the half a person types; plaintext, see below
  device_id text NOT NULL, device_name text NOT NULL,   -- captured at issuance: the session is scoped to
                                                        -- device_id, and the browser approving has no idea
                                                        -- what it is
  user_id bigint NULL REFERENCES users(id) ON DELETE CASCADE,   -- set on approval; NULL is "still waiting"
  denied_at timestamptz NULL,                  -- pressing Deny, distinct from an expiry so a client stops
  consumed_at timestamptz NULL,                -- single-use lives in ConsumeDeviceCode's WHERE
  last_polled_at timestamptz NULL,             -- the interval, advisory (RFC 8628 §3.5 slow_down)
  created_at timestamptz NOT NULL DEFAULT now(), expires_at timestamptz NOT NULL
);
CREATE UNIQUE INDEX ON device_codes (device_code_hash);
CREATE UNIQUE INDEX ON device_codes (user_code);       -- also what collision-on-generate retries against
CREATE INDEX ON device_codes (expires_at);             -- the sweep; non-partial, see 000005
```

Three things above differ from what this section specified before M9 built it, and each is a rule this
codebase does not bend. **The device code is hashed**, because it is redeemable for a token pair and every
credential here is stored only as its SHA-256. **There is no status column**, because "expired" is
`expires_at` and a second copy of a fact can disagree with the first. **There is no `session_id`**, because
approval cannot create the session: a session is scoped to one `device_id` and the approving browser does
not know the waiting client's, and the raw refresh token could not be kept here to hand over later anyway.
The row records *who* approved; the session is minted at poll time by the request that carries the device
identity, exactly as the OAuth exchange does.

**The user code is deliberately not hashed**, which is the one credential-shaped exception in this schema.
It is not a bearer credential — whoever holds it must still authenticate as themselves and press Approve,
and what that authorizes is somebody else's machine acting as *their* account, so a stolen user code buys
an attacker the ability to give their own account away. And it has to be readable back: the approval page
shows it so a person can compare it against the screen that produced it, which is where this flow's real
defense is (§14.21), and the OAuth callback reaching that page arrives holding a state row and an account,
never what somebody typed.

```sql

CREATE TABLE password_reset_tokens (
  id bigint PRIMARY KEY, user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token_hash bytea NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL, used_at timestamptz NULL
);

CREATE TABLE user_totp (                        -- M11a; one enrolled authenticator per account
  user_id bigint PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  secret_encrypted bytea NOT NULL,             -- at rest under the instance key, never a bare base32 string
  confirmed_at timestamptz NULL,               -- NULL = enrolment started, first code not yet proved
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE user_recovery_codes (             -- M11a; single-use, hashed like every other credential here
  id bigint PRIMARY KEY, user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  code_hash text NOT NULL UNIQUE,              -- SHA-256, same reasoning as refresh tokens
  used_at timestamptz NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON user_recovery_codes (user_id) WHERE used_at IS NULL;

CREATE TABLE guilds (
  id bigint PRIMARY KEY, name varchar(100) NOT NULL, owner_id bigint NOT NULL REFERENCES users(id),
  icon_hash text NULL, description text NULL, system_channel_id bigint NULL,
  -- M72a. Default false, and that default is the whole design: M12 makes a guild's existence unlearnable
  -- to a non-member, and the directory publishes exactly that for guilds whose owner opted in. Everything
  -- outside the directory keeps M12's behaviour.
  discoverable boolean NOT NULL DEFAULT false,
  -- M72a. Set by an Instance Admin taking a listing down; while it is non-NULL the owner's own toggle is
  -- refused. Without it "force-unpublish" lasts until the owner notices and flips the boolean back, which
  -- is not a moderation action. Clearing it is an admin action too, and both writes are rule 14's.
  --
  -- Banning the owner does not touch this column, or `discoverable`, at all. The two are orthogonal levers
  -- an admin composes: a guild with a thousand members is not abusive for having had one bad owner, and
  -- unpublishing it would punish the members for that. Locking a listing and banning a person are answers
  -- to two different facts, and which of them is true is the admin's judgement to make.
  discoverable_locked_at timestamptz NULL,
  -- M72a. A counter maintained in the same transaction as the join or leave that changes it, not an
  -- aggregate: count(*) per listed guild is the N+1 §15.2 names, on a paginated directory over the
  -- instance's hottest table. A reconciliation sweep checks it, because a counter that can drift and never
  -- be checked is a number nobody can trust.
  --
  -- It counts *live humans*: a soft-deleted account (users.deleted_at, kept so its authored content still
  -- renders as "Deleted User") is decremented out, and bots are excluded when they exist. Counting every
  -- guild_members row instead is simpler and slowly wrong — the inflation only grows, on the column that
  -- is the directory's default sort. The rule is fixed before bots arrive so the number never quietly
  -- changes meaning.
  member_count integer NOT NULL DEFAULT 0,
  -- M16b. Owner-only, off by default, and the default is the design: message content is not administrative
  -- (rule 2, narrowed at M15), so it is not audited unless a guild chooses to pay for it. When true, every
  -- message create/edit/delete writes to message_audit_entries — never to audit_log_entries, which keeps
  -- the moderation log's shape and M14's cursor unchanged whether anybody opts in or not.
  --
  -- Flipping it either way is itself administrative and is audited in the ordinary log, under its own verb
  -- pair (guild.message_audit_enable / _disable) rather than inside guild.update's diff — M14's
  -- member.role_add argument, on the setting where it matters most. Off-without-a-trace would make this
  -- the one setting to disable before acting and re-enable after, so the entry an investigation looks for
  -- first must not require paging the whole log to find.
  --
  -- **Owner-only, and refused to an Instance Admin until M72** (M16b). That is the first place in this
  -- codebase where layer 1 is narrower than layer 2, and it is temporary by construction: rule 14 wants
  -- every Instance Admin action in instance_audit_log, which M72 builds, so until then the tier could
  -- start recording a guild it never joined and leave nothing that says so. Reading a recording guild's
  -- log is a different question and the tier is not refused there.
  --
  -- Readable by any member, which is M16b's own structural obligation rather than a convenience: the flag
  -- is on the Guild payload behind PermViewChannel, so screen 6e (M62a) can state the guild's status in
  -- both directions rather than letting the absence of a warning carry a meaning nothing guarantees.
  message_audit_enabled boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
-- The directory's default sort. Partial on discoverable, because the rows it excludes are the
-- overwhelming majority on any instance and none of them is ever listed.
CREATE INDEX ON guilds (member_count DESC) WHERE discoverable;
-- Prefix search on the name, deliberately not fuzzy: a b-tree serves `name ILIKE $1 || '%'` and needs no
-- pg_trgm, so the directory does not depend on M65. Enough for "I half-remember what it was called".
CREATE INDEX ON guilds (name) WHERE discoverable;

CREATE TABLE guild_members (
  guild_id bigint NOT NULL REFERENCES guilds(id) ON DELETE CASCADE,
  user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  nickname text NULL, joined_at timestamptz NOT NULL DEFAULT now(),
  deaf boolean NOT NULL DEFAULT false, mute boolean NOT NULL DEFAULT false,   -- now ACTIVE, not reserved
  PRIMARY KEY (guild_id, user_id)
);
CREATE INDEX ON guild_members (user_id);

CREATE TABLE roles (
  id bigint PRIMARY KEY, guild_id bigint NOT NULL REFERENCES guilds(id) ON DELETE CASCADE,
  name varchar(100) NOT NULL, color integer NOT NULL DEFAULT 0,
  permissions bigint NOT NULL DEFAULT 0, position integer NOT NULL,
  hoist boolean NOT NULL DEFAULT false, mentionable boolean NOT NULL DEFAULT true,
  is_default boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON roles (guild_id, position);

CREATE TABLE guild_member_roles (
  guild_id bigint NOT NULL, user_id bigint NOT NULL, role_id bigint NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
  PRIMARY KEY (guild_id, user_id, role_id),
  FOREIGN KEY (guild_id, user_id) REFERENCES guild_members(guild_id, user_id) ON DELETE CASCADE
);

CREATE TABLE channels (
  id bigint PRIMARY KEY, guild_id bigint NULL REFERENCES guilds(id) ON DELETE CASCADE,
  type smallint NOT NULL,   -- 0 GUILD_TEXT 1 DM 2 GUILD_VOICE(active) 3 GROUP_DM 4 GUILD_CATEGORY
                             -- 5 GUILD_ANNOUNCEMENT(reserved) 6 GUILD_STAGE_VOICE(reserved) 7 PUBLIC_MATCHMAKING
  parent_id bigint NULL REFERENCES channels(id) ON DELETE SET NULL,
  name varchar(100) NULL, topic text NULL, position integer NOT NULL DEFAULT 0, nsfw boolean NOT NULL DEFAULT false,
  last_message_id bigint NULL,
  bitrate integer NULL, user_limit integer NULL,   -- now ACTIVE for GUILD_VOICE
  topic_search tsvector GENERATED ALWAYS AS (to_tsvector('english', coalesce(topic,''))) STORED,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON channels (guild_id, position);
CREATE INDEX ON channels USING GIN (topic_search);
ALTER TABLE guilds ADD CONSTRAINT fk_system_channel FOREIGN KEY (system_channel_id) REFERENCES channels(id) ON DELETE SET NULL;

CREATE TABLE channel_recipients (
  channel_id bigint NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
  user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  PRIMARY KEY (channel_id, user_id)
);
CREATE INDEX ON channel_recipients (user_id);

CREATE TABLE permission_overwrites (
  channel_id bigint NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
  target_type smallint NOT NULL, target_id bigint NOT NULL,
  allow bigint NOT NULL DEFAULT 0, deny bigint NOT NULL DEFAULT 0,
  PRIMARY KEY (channel_id, target_type, target_id)
);

-- This block spans two milestones and the split is load-bearing, because copying it whole is the easy
-- mistake: the table and its lookup index are M15, while everything supporting search — the generated
-- column and both GIN indexes — is M65, and one of those needs the pg_trgm extension. Building them at
-- M15 would pull an extension dependency into a milestone that has no query using it.
CREATE TABLE messages (                        -- M15
  id bigint PRIMARY KEY, channel_id bigint NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
  -- No ON DELETE, so this refuses a user delete — and that is the guarantee, not an obstacle. Settled at
  -- M15: a deleted account's messages survive, attributed to "Deleted User", which soft-delete plus a
  -- placeholder rename already produces. The constraint is what stops a future hard delete from NULLing
  -- authorship and calling it deletion. NULL is for a message with genuinely no author (system, webhook),
  -- never for a person who left. M76a carries the consequence: erasure cannot be served by deleting the
  -- account, because the content is what survives.
  author_id bigint NULL REFERENCES users(id),
  content text NOT NULL,
  type smallint NOT NULL DEFAULT 0,   -- 0 DEFAULT, 1 SENT_VIA_AUTOMATION (written by the instance for an API-token actor, M22, and a webhook, M60), reserved system values
  reply_to_id bigint NULL REFERENCES messages(id) ON DELETE SET NULL,
  -- M15, though nothing reads it until E2E at M97. It is what the M65 column below keys its exclusion
  -- off, and rule 13 is cheaper to design in than to retrofit onto a populated table.
  is_e2e boolean NOT NULL DEFAULT false,   -- true only for DM-channel-type messages sent under E2E; content
                                            -- is ciphertext server-side when true, excluded from search below
  content_search tsvector GENERATED ALWAYS AS (   -- M65, not M15
    CASE WHEN is_e2e THEN NULL ELSE to_tsvector('english', content) END
  ) STORED,
  edited_at timestamptz NULL, deleted_at timestamptz NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON messages (channel_id, id DESC);              -- M15: the channel backlog read
CREATE INDEX ON messages USING GIN (content_search);         -- M65
CREATE INDEX ON messages USING GIN (content gin_trgm_ops);   -- M65, pg_trgm fuzzy matching

-- M15, with the edit endpoint that writes it. An edit appends the *previous* content in the same
-- transaction as the update, so an edit cannot commit without its history row — the discipline rule 2
-- already imposes on the audit entry written beside it.
CREATE TABLE message_edit_history (            -- M15
  id bigint PRIMARY KEY, message_id bigint NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
  content text NOT NULL, edited_at timestamptz NOT NULL DEFAULT now()
);
-- Added to this spec at M15's planning rather than carried from the original schema. Two reasons, and the
-- first is the one this project has twice paid for and once cleared: message_id is a foreign key with
-- ON DELETE CASCADE, and an unindexed one turns deleting a message into a sequential scan of every edit
-- ever made. M11 measured 3,757 ms in a trigger on replaced_by_id, M12 measured 4,566 ms on
-- guild_member_roles.role_id, and M13 suspected a third and found the join already supplied the index —
-- which is why this line says to check rather than to trust it. Verify with EXPLAIN ANALYZE before the
-- migration merges; the second reason, the history read itself, may well be served by the same index.
--
-- **It was not, and the second half of that sentence is why this line now reads `id DESC`.** M15 created
-- it as (message_id, edited_at DESC) and measured "M16a's read" against ORDER BY edited_at. M16a pages on
-- id, because M14 settled that a cursor is an id and never a timestamp — nothing constrains edited_at,
-- which is transaction time. 000022 replaced the index. Both shapes lead with message_id so both serve
-- the cascade identically, and they are indistinguishable in time; what the id shape buys is a plan with
-- no sort node and an index the shipped query actually uses.
CREATE INDEX ON message_edit_history (message_id, id DESC);   -- M15, replaced at M16a (000022)

-- M16b, and only written for guilds whose owner set guilds.message_audit_enabled. Deliberately a table of
-- its own rather than rows in audit_log_entries: this is the product's highest-volume write, and folding it
-- in would put it on the table GET /guilds/{id}/audit-log pages through, whose cursor and three indexes are
-- sized for moderation traffic. Separate, the default log's shape does not depend on anybody's setting.
--
-- It stores content, so rule 13 applies directly and must be satisfied explicitly: E2E is DM-only and this
-- is guild-scoped, which makes the exclusion structural, and M11a's lesson is that structural claims stop
-- being true quietly. Unlike audit_log_entries it may take a retention policy (M125) — a record a guild
-- switched on for itself is not the accountability record the audit log is.
CREATE TABLE message_audit_entries (           -- M16b
  id bigint PRIMARY KEY, guild_id bigint NOT NULL REFERENCES guilds(id) ON DELETE CASCADE,
  message_id bigint NOT NULL, channel_id bigint NOT NULL, actor_id bigint NOT NULL REFERENCES users(id),
  action varchar(32) NOT NULL,                 -- create | edit | delete. A vocabulary of its own, and
                                               --   deliberately disjoint from audit_log_entries.action:
                                               --   a verb in both would make the audit-log reader accept
                                               --   an `action` filter for rows that table never holds.
                                               --   Pinned apart by a test in cmd/server (M16b).
  content text NULL,                           -- the content as of this action, including for a delete.
                                               --   M16b settled the open question that stood here: the
                                               --   create row only holds what a message said when it was
                                               --   posted, so one written before the switch went on and
                                               --   deleted after would have its text recorded nowhere.
                                               --   Nullable because rule 13's exclusion must arrive as an
                                               --   absence rather than as a constraint violation.
  created_at timestamptz NOT NULL DEFAULT now()
);
-- message_id has no REFERENCES clause on purpose, the same call channels.last_message_id makes: an audit
-- record that vanishes when the thing it records is deleted is not an audit record, and a cascade here
-- would delete exactly the rows an investigation wants.
CREATE INDEX ON message_audit_entries (guild_id, id DESC);
CREATE INDEX ON message_audit_entries (message_id);
-- **Added at M16b, and this block had two indexes until then.** actor_id references users(id) with no
-- ON DELETE, which is messages_author_id_idx's exact shape: deleting an account requires Postgres to
-- prove no row here references it, and proving a negative over an unindexed column is a full scan of this
-- table — inside the transaction rule 17's revoke-everything is already holding open. Measured at M16b on
-- 1.5M rows: 71.5 ms per account deletion without it against 0.135 ms with, on an account that has posted
-- nothing, which is the cheapest case. That is the fourth unindexed foreign key this project has found
-- and the third it has paid for (M11's replaced_by_id at 3,757 ms, M12's guild_member_roles.role_id at
-- 4,566 ms, and one M13 cleared by measuring rather than assuming).
CREATE INDEX ON message_audit_entries (actor_id);   -- M16b

CREATE TABLE message_reactions (                -- M56a
  id bigint PRIMARY KEY, message_id bigint NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
  user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  emoji text NOT NULL,                         -- a Unicode sequence at M56a; custom emoji join at M59
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (message_id, user_id, emoji)          -- the same reaction twice is one row, not a Go-side check
);
CREATE INDEX ON message_reactions (message_id);
-- No denormalized count column, deliberately, until something measures that it is needed: an aggregate
-- kept in sync on every add and remove is a write amplification on the message hot path, and the reason
-- to add one is a slow query rather than an intuition (§15.13, rule 7).

CREATE TABLE attachments (
  id bigint PRIMARY KEY, message_id bigint NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
  filename text NOT NULL, storage_key text NOT NULL, content_type text NOT NULL, size_bytes bigint NOT NULL,
  width integer NULL, height integer NULL, created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE invites (                         -- M20a, moved from M57; 000025 is the authority
  id bigint PRIMARY KEY,                       -- added at M20a: the audit log names an invite by id,
                                               --   and must not carry its code
  code varchar(16) NOT NULL UNIQUE,            -- plaintext, M10's reasoning (000009); M10's alphabet and
                                               --   normalization, and never in a request path (ADR 0029)
  guild_id bigint NOT NULL REFERENCES guilds(id) ON DELETE CASCADE,
  channel_id bigint NOT NULL REFERENCES channels(id) ON DELETE CASCADE,  -- where the joiner lands;
                                               --   PermCreateInvite is resolved on it
  inviter_id bigint NOT NULL REFERENCES users(id),
  max_uses integer NULL, uses integer NOT NULL DEFAULT 0,  -- NULL is unlimited; redemption checks both in
                                               --   its one statement's WHERE, as instance invites do
  expires_at timestamptz NULL,                 -- §2 had max_age_seconds beside it too: a second
                                               --   column that could disagree with this one
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT invites_uses_sane CHECK (
    uses >= 0 AND (max_uses IS NULL OR (max_uses > 0 AND uses <= max_uses)))
  -- No `temporary`: a membership that ends with its session needs presence (M38). Left out rather than
  --   stored and ignored, which is the reversible direction.
);
CREATE INDEX ON invites (guild_id);            -- the listing and the live count
CREATE INDEX ON invites (channel_id);          -- the cascade from channels
CREATE INDEX ON invites (inviter_id);          -- a refusing FK still finds what it refuses on
CREATE INDEX ON invites (expires_at);          -- the sweep; not partial (000005's lesson)
-- Ceilings, checked at creation because neither list is paginated: [limits].invites_per_guild live invites
--   per guild, and [limits].joined_guilds_per_account guilds per account (M72a's 100, READY's bound), the
--   second counted under the per-account advisory lock (slot 4) that guild creation, ownership transfer
--   and redemption all take.

CREATE TABLE instance_invites (                -- distinct from per-guild invites: gates account creation itself
  code varchar(16) PRIMARY KEY,                -- plaintext, deliberately: see migration 000009
  created_by bigint NULL REFERENCES users(id), -- NULL when the instance operator issued it (M10)
  max_uses integer NULL, uses integer NOT NULL DEFAULT 0, expires_at timestamptz NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT instance_invites_uses_sane CHECK (
    uses >= 0 AND (max_uses IS NULL OR (max_uses > 0 AND uses <= max_uses)))
);

CREATE TABLE registration_reservations (       -- added at M10; see the registration notes and 000011
  -- A username claimed by a registration that created no account, so that a registration against a taken
  -- address and one against a free address leave the same state. Without it, two requests enumerate.
  username citext PRIMARY KEY, created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE email_verification_tokens (       -- added at M10; the same shape as password_reset_tokens
  id bigint PRIMARY KEY, user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token_hash bytea NOT NULL, sent_to text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(), expires_at timestamptz NOT NULL,
  consumed_at timestamptz NULL
);

CREATE TABLE voice_states (                    -- M33; migration 000026 is its authority
  connection_id bigint PRIMARY KEY,              -- one row per connection, which ADR 0023 lets an account
                                                 --   hold two of; this sketch had (guild_id, user_id)
  guild_id bigint NOT NULL, channel_id bigint NOT NULL, user_id bigint NOT NULL,
  session_id text NOT NULL, device_id text NOT NULL,   -- the gateway session the call belongs to
  mute boolean NOT NULL DEFAULT false, deaf boolean NOT NULL DEFAULT false,   -- as last told the channel
  suppress boolean NOT NULL DEFAULT false,       -- the account lacks SPEAK here
  supports_video boolean NOT NULL DEFAULT false,   -- client capability flag; terminal clients always false
  created_at timestamptz NOT NULL DEFAULT now(),
  self_mute boolean NOT NULL DEFAULT false, self_deaf boolean NOT NULL DEFAULT false   -- M34 (000027): what
                                                 --   the caller set on themselves, through op 4's update
);

CREATE TABLE audit_log_entries (
  id bigint PRIMARY KEY, guild_id bigint NULL REFERENCES guilds(id) ON DELETE CASCADE,
  actor_id bigint NOT NULL REFERENCES users(id), action varchar(64) NOT NULL, target_id bigint NULL,
  changes jsonb NULL, created_at timestamptz NOT NULL DEFAULT now()
);
-- The listing reads by id, not created_at: snowflakes are time-ordered (ADR 0003) and, unlike a
-- timestamp, unique — nothing constrains created_at, so a cursor over it would skip or repeat an entry at
-- any page boundary landing inside a group of equal values. Measured, that group does not occur today,
-- which argues for the id rather than against it: a boundary that loses a row rarely is one nobody will
-- reproduce. M12 created a (guild_id, created_at DESC) index when nothing read the table; M14 is the
-- first reader and migration 000017 replaces it. A date range is expressible as an id range, so this one
-- index serves both.
CREATE INDEX ON audit_log_entries (guild_id, id DESC);

-- Presence (Milestone M38, persisted from the start; the in-memory-only original design was never built)
CREATE TABLE presence_status (
  user_id bigint PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  status smallint NOT NULL DEFAULT 0,   -- 0 online, 1 idle, 2 dnd, 3 invisible, 4 DEEP_WORK
  custom_status text NULL, updated_at timestamptz NOT NULL DEFAULT now()
);

-- Read state (durable, synced — distinct from the daemon's ephemeral in-memory scroll state, ADR 0010)
CREATE TABLE channel_read_states (
  user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  channel_id bigint NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
  last_read_message_id bigint NOT NULL, updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, channel_id)
);

-- Public matchmaking (ADR 0013)
CREATE TABLE public_channels (
  channel_id bigint PRIMARY KEY REFERENCES channels(id) ON DELETE CASCADE,   -- type = PUBLIC_MATCHMAKING
  topic varchar(100) NOT NULL, voice_channel_id bigint NULL REFERENCES channels(id),
  created_by bigint NOT NULL REFERENCES users(id), emptied_at timestamptz NULL,   -- starts the 48h purge window
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE recently_met (
  user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  met_user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  met_at timestamptz NOT NULL DEFAULT now(), expires_at timestamptz NOT NULL,   -- 7-30 day window
  PRIMARY KEY (user_id, met_user_id)
);

-- Friends (ADR 0013) — organizational label only, never gates DMing
CREATE TABLE friend_requests (
  id bigint PRIMARY KEY, requester_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  recipient_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  status smallint NOT NULL DEFAULT 0,   -- 0 pending, 1 accepted, 2 declined
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (requester_id, recipient_id)
);
CREATE TABLE friendships (
  user_a_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  user_b_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_a_id, user_b_id), CHECK (user_a_id < user_b_id)
);

-- Blocks (ADR 0013) — unilateral, server-enforced at gateway fan-out
CREATE TABLE blocks (
  blocker_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  blocked_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (blocker_id, blocked_id)
);
CREATE INDEX ON blocks (blocked_id);   -- "who has blocked me" — used to build the per-connection block-set

-- Message tags. **Guild-wide scope, not per-channel**, and the reasoning lives in M17's roadmap entry and
-- in migration 000024 rather than in an ADR.
--
-- This line cited "(ADR: guild-wide scope, not per-channel)" until M17's planning, unnumbered, and no ADR
-- in docs/adr/ mentions message tags at all — so the one contested decision this table carries pointed at
-- an authority nobody had written. Corrected rather than satisfied: an ADR is owed when a decision
-- contradicts an existing one (CLAUDE.md's test), and nothing here does. A dangling citation is worse than
-- no citation, because it reads as though the argument has been had.
CREATE TABLE message_tags (
  id bigint PRIMARY KEY, guild_id bigint NOT NULL REFERENCES guilds(id) ON DELETE CASCADE,
  name varchar(50) NOT NULL, created_by bigint NOT NULL REFERENCES users(id),
  is_shared boolean NOT NULL DEFAULT false,   -- shared tags require PermManageMessages to create
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE message_tag_applications (
  tag_id bigint NOT NULL REFERENCES message_tags(id) ON DELETE CASCADE,
  message_id bigint NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
  applied_by bigint NOT NULL REFERENCES users(id), applied_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tag_id, message_id)
);
-- Shared names unique per guild, private names unique per owner; both also serve the ceiling counts.
CREATE UNIQUE INDEX ON message_tags (guild_id, lower(name)) WHERE is_shared;
CREATE UNIQUE INDEX ON message_tags (guild_id, created_by, lower(name)) WHERE NOT is_shared;
-- The cascade from guilds: the partial indexes above cannot serve `WHERE guild_id = $1` (000024).
CREATE INDEX ON message_tags (guild_id);
CREATE INDEX ON message_tags (created_by);                          -- refusing FK to users
-- message_id is the PK's second column and serves nothing alone: the cascade from messages, and every
-- read of a message's tags (the channel listing resolves a page with one `= ANY`).
CREATE INDEX ON message_tag_applications (message_id);
CREATE INDEX ON message_tag_applications (applied_by);              -- refusing FK to users

-- Whispers — message-visibility restriction, not a new authority tier (ADR 0008)
CREATE TABLE whispers (
  id bigint PRIMARY KEY, channel_id bigint NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
  author_id bigint NOT NULL REFERENCES users(id), content text NOT NULL,   -- never E2E — ADR 0014
  created_at timestamptz NOT NULL DEFAULT now(), deleted_at timestamptz NULL
);
CREATE TABLE whisper_recipients (
  whisper_id bigint NOT NULL REFERENCES whispers(id) ON DELETE CASCADE,
  user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  PRIMARY KEY (whisper_id, user_id)
);

CREATE TABLE notification_filters (
  id bigint PRIMARY KEY, user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  pattern text NOT NULL CHECK (length(pattern) <= 200),   -- RE2 via Go stdlib regexp; length cap is defense-in-depth
  scope_guild_id bigint NULL REFERENCES guilds(id) ON DELETE CASCADE,   -- NULL = all guilds
  created_at timestamptz NOT NULL DEFAULT now()
);

-- Instance Admin / platform moderation (ADR 0013)
CREATE TABLE instance_admins (
  user_id bigint PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  granted_by bigint NULL REFERENCES users(id), granted_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE instance_bans (
  id bigint PRIMARY KEY, user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  issued_by bigint NOT NULL REFERENCES users(id), reason text NULL,
  expires_at timestamptz NULL,   -- NULL = permanent
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON instance_bans (user_id) WHERE expires_at IS NULL OR expires_at > now();

CREATE TABLE instance_restrictions (            -- M74; a timeout, which is not a narrower ban
  id bigint PRIMARY KEY, user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  issued_by bigint NOT NULL REFERENCES users(id), reason text NULL,
  expires_at timestamptz NOT NULL,             -- never NULL: a permanent restriction is a ban, above
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON instance_restrictions (user_id) WHERE expires_at > now();
-- Its own table rather than a flag on instance_bans, because the two do opposite things to a session. A
-- ban is full suspension and invokes the revoke-all-sessions primitive (rule 17); a timeout leaves the
-- session live and is enforced on the send path. Screen 6c has committed to `C-c C-t` since the design
-- landed and nothing implemented it — see M74 and §16's third consistency check, which is what would
-- have caught that.

CREATE TABLE instance_audit_log (               -- separate from per-guild audit_log_entries
  id bigint PRIMARY KEY, actor_id bigint NOT NULL REFERENCES users(id),
  action varchar(64) NOT NULL, target_id bigint NULL, justification text NULL,   -- required for report-less action
  is_proactive boolean NOT NULL DEFAULT false, changes jsonb NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

-- **This block spans two milestones and says so per line.** M16 builds the guild-scoped half — the table,
-- its guild routing, and the moderator queue — and M74 builds the instance-scoped half. Copying it whole
-- is the easy mistake, exactly as it was for `messages` at M15.
CREATE TABLE reports (                          -- unified: guild, instance-level, DM/Group-DM, whisper
  id bigint PRIMARY KEY, reporter_id bigint NOT NULL REFERENCES users(id),
  target_type smallint NOT NULL,   -- 0 message, 1 whisper, 2 channel, 3 user
                                   --   M16 accepts 0 only; the rest are reserved and refused at the
                                   --   boundary, since a target nothing routes is filed into a queue that
                                   --   never shows it. M34 accepts 3, from a voice channel (channel_id)
  target_id bigint NOT NULL,       -- polymorphic, so not a foreign key (M12's permission_overwrites)
  -- **M16's addition, and this block did not draw it until M16's planning.** Found by reading this DDL
  -- against that milestone's own done-when, which is a per-guild triage queue — a query the table as
  -- drawn cannot answer. Reaching the guild by joining reports → messages → channels has no index behind
  -- it, breaks outright for three of the four target types above, and makes routing depend on a row a
  -- channel deletion can cascade away. Measured at 6.593 ms against 0.098 ms, and 3,617 buffers against
  -- 21; see migration 000021, which carries the numbers. Denormalized at filing time. NULL is the
  -- instance-routed case, which is M74's.
  guild_id bigint NULL REFERENCES guilds(id) ON DELETE CASCADE,
  reason_category varchar(32) NOT NULL, detail text NULL,
  status smallint NOT NULL DEFAULT 0,   -- 0 open, 1 under_review, 2 resolved, 3 dismissed
                                        --   M16 writes 0, 2 and 3; under_review is M74's
  routed_to smallint NOT NULL,   -- 0 guild moderators, 1 instance admins
                                 --   computed from the resolved target, never client-supplied
  resolved_by bigint NULL REFERENCES users(id),   -- M16's: the audit log is gated by a permission the
                                                  --   triage view does not require, so who closed a report
                                                  --   has to be readable without it
  created_at timestamptz NOT NULL DEFAULT now(), resolved_at timestamptz NULL,
  -- M34 (000028): the voice channel a user report was filed from, which is how it reaches a guild, since
  -- a user has none. Kept NULL when the channel is deleted: the report stays in its guild's queue.
  channel_id bigint NULL REFERENCES channels(id) ON DELETE SET NULL
);
CREATE INDEX ON reports (reporter_id);          -- M16 (the FK, measured at 89x on an account delete)
CREATE INDEX ON reports (channel_id) WHERE channel_id IS NOT NULL;   -- M34: the FK's SET NULL on a
                                                --   channel delete
CREATE INDEX ON reports (resolved_by);          -- M16, same reason
CREATE INDEX ON reports (guild_id, status, id DESC);   -- M16: the triage page. status sits in the middle
                                                       --   because the default view is one status at a time
CREATE UNIQUE INDEX ON reports (reporter_id, target_type, target_id, guild_id) NULLS NOT DISTINCT
  WHERE status = 0;                                    -- M16: one open report per reporter per target, in
                                                       --   the statement; M34 adds the guild, since a user
                                                       --   is reported in each guild apart
CREATE INDEX ON reports (status, routed_to);    -- **M74's**, with the instance queue that reads it. M16
                                                --   ships no query with this shape and an index whose only
                                                --   reader is fifty-eight milestones away cannot argue
                                                --   against M15's measured 26%-per-index insert cost

-- Entitlements (ADR 0032). The per-instance seam is inert and has lost the customer it was designed for
-- (self-hosting is free); it is kept unbuilt rather than deleted. **The per-user seam stops being inert at
-- M72a**, which makes the owned-guild and joined-guild limits resolve from it rather than from constants —
-- an ordinary account gets 50 and 100, a flagship subscriber more, an Instance Admin the maximum.
--
-- Only an Instance Admin may write user_entitlements, and that write is a rule-14 action logged in
-- instance_audit_log. Without both halves a subscriber grants themselves 5,000 guilds.
CREATE TABLE entitlements (                     -- per-instance (self-hosted license)
  id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),   -- singleton
  licensed boolean NOT NULL DEFAULT false, license_key text NULL, entitlements_blob jsonb NOT NULL DEFAULT '{}'
);
CREATE TABLE user_entitlements (                -- per-user (flagship subscription perks)
  user_id bigint PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  entitlements_blob jsonb NOT NULL DEFAULT '{}'
);

-- Custom emoji (ADR 0013)
CREATE TABLE guild_emojis (
  id bigint PRIMARY KEY, guild_id bigint NOT NULL REFERENCES guilds(id) ON DELETE CASCADE,
  name varchar(32) NOT NULL, storage_key text NOT NULL, uploader_id bigint NOT NULL REFERENCES users(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (guild_id, name)
);

-- Webhooks (ADR 0013)
CREATE TABLE webhooks (
  id bigint PRIMARY KEY, channel_id bigint NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
  token_hash bytea NOT NULL, creator_id bigint NOT NULL REFERENCES users(id),
  default_name text NOT NULL, default_avatar_hash text NULL,
  created_at timestamptz NOT NULL DEFAULT now(), revoked_at timestamptz NULL
);
```

**New permission bits**: `PermManageEmojis`, `PermManageWebhooks` (see "Permission system" below).

**Data retention** (`docs/adr/0020-operations.md`): a configuration-level (not schema-level) pruning seam
covers `audit_log_entries`/`instance_audit_log` only, default disabled — see §11.

E2E key material (ADR 0014) lives client-side in the daemon's own `modernc.org/sqlite` keystore, **never** in
Postgres — there is no server-side schema for it beyond `messages.is_e2e` marking a message as
server-opaque ciphertext.

**sqlc query files**: one `.sql` per domain under `backend/internal/db/queries/`, named queries with
explicit typed parameters — the guarantee against string-concatenated SQL (§14).

### Permission system

```go
// internal/roles/permissions.go
type Permission uint64

const (
    PermViewChannel Permission = 1 << iota
    PermSendMessages
    PermManageMessages
    PermManageChannels
    PermManageRoles
    PermKickMembers
    PermBanMembers
    PermCreateInvite
    PermManageGuild
    PermAdministrator
    PermConnectVoice    // ACTIVE
    PermSpeakVoice      // ACTIVE
    PermVideoVoice      // still reserved — video is the one deferred-but-seamed piece
    PermMuteMembers     // ACTIVE
    PermDeafenMembers   // ACTIVE
    PermMentionEveryone
    PermManageWebhooks  // ACTIVE
    PermManageEmojis    // ACTIVE
    PermModerateMembers // M74 — timeout a member without suspending the account; Discord's MODERATE_MEMBERS
    PermViewAuditLog    // M14 — ACTIVE; read the guild audit log. Its own bit, as Discord's is

    PermReadMessageHistory // M15 — ACTIVE; read a channel's backlog. Separate from PermViewChannel the
                           //   way Discord separates them: seeing a channel exists and reading what was
                           //   said before you arrived are different grants. The three message bits
                           //   compose rather than nest — announcements is view+history without send, a
                           //   support thread opened to a reporter is view+send without history. In
                           //   @everyone's default grant, so withholding it is the deliberate setting.

    PermViewMessageAudit   // M16b — ACTIVE; read the log a guild produces when its owner switches
                           //   recording on. Its own bit, and the three it could have reused are each
                           //   wrong differently: PermViewAuditLog reads moderation metadata where this
                           //   reads the conversations themselves (and M14's ledger entry names exactly
                           //   that as its reopening condition); PermManageMessages means "delete
                           //   somebody else's message", which is one message at a time with a visible
                           //   outcome; folding it into PermManageGuild would mean the only way to let
                           //   somebody read the log is to let them turn the recording off. Granted to
                           //   nobody by default and implied by nothing — it is the whole boundary on
                           //   the widest disclosure in the schema, since the log holds content from
                           //   channels its reader may not be able to view.
)
```

`roles.Resolve`'s *algorithm* is unchanged from the original design (owner bypass → `PermAdministrator`
short-circuit → `@everyone` overwrite → role overwrites → member overwrite). **Its signature is not**: M13
made it return a `Resolution` rather than a bare `Permission`, carrying the owner id and the caller's
standing — the highest position among the roles they hold — because layer 4's second sentence needs a
number the same query already had in hand. Standing is meaningless for an owner and left at zero, which is
`@everyone`'s position, so it is unexported and read only through `Outranks`/`OutranksMember`, which ask
about ownership first.

**It is not cached, and M18 decided it still should not be.** The cache this paragraph used to describe
is invalidated by a gateway dispatch, which is why M12 left it for M18. But on the flagship that
invalidation crosses replicas over Redis pub/sub, which is asynchronous, so a demotion would take effect
*eventually*: the stale decision rule 1 exists to refuse. So the gateway's fan-out resolves each event's
recipients against fresh rows instead (`roles.ResolveMany`, three batched reads per event, held equal to
`Resolve` account by account), bounded by the guild's *connected* members. A cache comes later only if a measurement asks for one, and only with an invalidation that is
synchronous with the change. M12 built resolution as one indexed read per check, and that stands. See
[ADR 0008](adr/0008-guild-authority-hierarchy.md) for the full consolidated authority hierarchy, including
the parts that deliberately sit **outside** `roles.Resolve` entirely:

- **Instance Admin** (`instance_admins` table) — checked via a dedicated middleware/service check, never
  through `roles.Resolve`. Last-admin-removal safety rail enforced at the service layer.
- **Public matchmaking channels** — a fixed platform-wide ruleset bypasses the permission engine entirely;
  there is no per-channel role/overwrite resolution for `PUBLIC_MATCHMAKING`-type channels.
- **Blocks** — a gateway-dispatch-layer filter (below), never a `roles.Resolve` input.
- **Whispers, friends, E2E** — none of these are permission-bearing; see ADR 0008.

### Real-time gateway

WS endpoint `wss://<host>/gateway`, envelope `{ "op": <int>, "d": <object|null>, "s": <int|null>, "t": <string|null> }`.
The **daemon**, not each attach client, is the actual gateway client — see §3.

Op-codes: Server→Client `0` Dispatch, `7` Reconnect, `9` Invalid Session, `10` Hello, `11` Heartbeat ACK.
Client→Server `1` Heartbeat, `2` Identify, `3` Presence Update, `4` Voice State Update (since M33: join a
voice channel with the voice-worker's offer, or leave with no channel), `6` Resume, `8` Request Guild Members.

**Auth transport**: `Identify` carries the daemon's Bearer access token (obtained via the token-based auth
flow, §"Auth design" below) — never a cookie, since there is no browser. **`Hello` carries the backend's
current server time**, so the daemon can compute and apply a local clock offset (`ADR 0010`) rather than
trusting a potentially-skewed OS clock for JWT-expiry checks. As built at M19 the daemon keeps an estimate
of the server's clock rather than an offset from its own: the latest sample — HELLO's `server_time`, or
the `Date` header on a refresh, since the first refresh is decided before any HELLO — advanced on the
monotonic clock, so a wall clock stepped while the daemon runs changes nothing.

```json
// server -> client, immediately on connect
{"op":10,"d":{"heartbeat_interval":41250,"server_time":"2026-01-01T00:00:00.000Z","version":"0.1.0"}}
// client -> server, first frame after Hello
{"op":2,"d":{"token":"<bearer access token>","properties":{"os":"linux","client":"daemon","version":"0.1.0"},"intents":0}}
// server -> client — READY carries a summary per guild (id, name, owner, icon) and nothing bulk: channels,
// roles and member lists are fetched when a guild is actually opened (lazy per-guild loading). At the
// joined-guild cap that is ~20 KB at worst; carrying each guild's channels too would be ~12.5 MB at 100
// guilds of 500 channels, which is why it does not (M18)
{"op":0,"s":1,"t":"READY","d":{"session_id":"...","user":{...},"guilds":[...]}}
// client -> server, on reconnect: the token again, not the session id alone
{"op":6,"d":{"token":"<bearer access token>","session_id":"...","seq":57}}
```

**Both IDENTIFY and RESUME ask whether the token's sign-in is still live** (M18), the check
`RequireLiveSession` makes on REST. An access token outlives its session by up to fifteen minutes
(§17.10), which a REST request can afford and a connection cannot: without the check, a token from a
session signed out five minutes ago would open a stream nothing ever closes. **The sign-in, not the
device**: a sign-in is the device plus its session family's `first_seen`, which rotation carries forward
and a fresh sign-in resets. Asked of the device, a token stolen from a sign-in that ended passed again the
moment its owner signed back in on that machine, here and on REST, where it could mint an API token. IDENTIFY
registers the connection *before* it asks, so a sign-out committing in between finds it registered.
**RESUME carries the token** for the same reason, and must name the account and device the session belongs
to. With the session id alone, whoever read one from a log line or a crash report could resume somebody
else's stream; every refusal is the same op 9, so a session id cannot be confirmed either.

**Revocation closes connections** (close 4011, and the session is dropped so it cannot be resumed) on all
five paths that end a sign-in: the revocation primitive, logout, revoking a device, refresh-token reuse, and
a new sign-in superseding a device. The close is registered with `database.AfterCommit` and travels on its
own bus topic, so every replica closes its own connections and a rolled-back revocation closes nothing. It
carries a cutoff snowflake and ends only connections opened with a sign-in minted before it, so a device
signing in again inside the delivery lag is not closed by the revocation it outran. The bus is
at-most-once, so each connection also re-checks its sign-in on a heartbeat every five minutes, which bounds
a lost close.

**Limits on a connection**: IDENTIFY within ten seconds of HELLO; at most sixty-four connections per address
(IPv6 by /64) that have not yet identified, refused with 429 before the upgrade; IDENTIFY thirty a minute per
account, and frames 120 a minute per connection; sixteen sessions per account per process, a disconnected one
included, since it holds a buffer. A disconnected session buffers for thirty seconds (two minutes until M33),
up to 512 frames and 1 MiB; RESUME inside that replays every missed frame in order, then `RESUMED`, and a gap
the buffer cannot cover is op 9 rather than a replay with a hole. Every refusal is a close code in
`gateway-events.schema.json`, never a reason a client has to parse.

`dm_channels` and `presences` are absent from READY until M57 and M38 fill them. Adding a field later is
additive; one shipped empty would claim an account has no DMs.

**Versions**: HELLO carries the server's release version and IDENTIFY the client's, compared under
[ADR 0033](adr/0033-semver-release-progression.md)'s strict rule ("Protocol version compatibility" in §3).
A build with no version stamped (`dev`, from a `go build` of a checkout) is compatible with anything, and
both sides log that the check was skipped. An empty or unparseable version is not `dev` and is refused:
a client that sent none would otherwise skip the check against every release. `dev` only exists where somebody built from source, and a
self-hoster building their own server must not lock out every released client.

The daemon decodes READY like any other frame, under its inbound read limit. This line said it
**stream-decodes** the payload until M19's planning: that was written for a READY carrying every guild's
channels, about 12.5 MB at the cap, and the summaries-only READY above is about 20 KB.

**Fan-out** (`internal/platform/events.Bus`): unchanged interface shape from the original design — in-process
by default, swappable for Redis Pub/Sub via `EVENTS_BACKEND=redis`, activated only by the flagship (§12).
Domain services publish only through `dispatch.Publisher.Queue`, which registers the publish with
`database.AfterCommit`, so an event exists only once its change is durable (rule 5) and there is no other
way to publish.

An event names an *audience* (a guild, optionally narrowed to a channel; named accounts; or the former
members of a deleted guild), never a recipient list. Who receives it is decided at fan-out, in `guildauth`,
against fresh rows: membership, view permission on the channel, and whatever else the event names it needs —
`MESSAGE_UPDATE` needs `READ_MESSAGE_HISTORY` too, because an edit can reach a message from before the
recipient could read the backlog. An event about a channel that no longer exists reaches nobody, except
`CHANNEL_DELETE`, which carries a snapshot of the channel's overwrites so its deletion reaches exactly those
who could see it. Messages carry `tags` as null on the gateway: private tags differ per reader, and an
event is the same bytes for everyone.

Each process finds an event's candidate connections through an index of its sessions by guild and by
account, then resolves them, in *lanes* keyed by guild: a guild's events reach every connection in the
order they were published, which is the ordering the protocol promises; two guilds' events may pass each
other. Each lane can hold a database connection, so the lane count is a quarter of the pool. The payload is
encoded once by the publisher and copied into each recipient's frame.

**Block-aware fan-out** (ADR 0013): each connection's block-set (accounts that have blocked this user, or
that this user has blocked) is cached per-connection, not queried per message. At DISPATCH fan-out time for
guild-channel message/presence/`@mention` events, a blocked author's content is filtered out of the fan-out
target list entirely, at `gateway.withoutBlocked`, the stage M18 left empty for M70 to fill — never sent over the wire to the blocker's connection, and never merely hidden
client-side. A block/unblock action updates the affected connection's cached set immediately.

**Voice signaling** (M33): op 4 carries a join, the voice-worker's SDP offer for a voice channel under the
SFU's 16 KiB bound (M26's 12 KiB until M36a's nineteen slots) with `supports_video` (the terminal clients always `false`), or a leave, whose channel is null.
It reaches the voice coordinator (`backend/internal/voice/coordinator`), which reads the database the SFU
must not, over the SFU's control interface (§6).
- **A join is answered to the session that sent it and to nobody else**, by `VOICE_SERVER_UPDATE` (the SFU's
  answer, the account's TURN credential, the channel's bitrate and the account's rights) or
  `VOICE_JOIN_REFUSED` (a code from a fixed vocabulary). Both are numbered like any dispatch, so a resume
  replays them; neither crosses the bus, and the daemon forwards neither to attach clients, since the first
  carries a credential. A refused join never closes the connection. Joins are rated ten a minute per
  account, charged once the checks that cost nothing have passed.
- **A call belongs to its gateway session.** One per session; a join replaces the session's call and any
  call its device left on an older session; dropping the session, by a revocation or by its resume window
  running out, ends the call. So the end of a sign-in ends its calls with no path of its own. The window
  is thirty seconds. A call also ends with its connection: the SFU tells the coordinator whenever it
  closes one (`voice.Closes`), so a client that died goes from its channel within seconds. The daemon, on
  its side, ends its call whenever its connection begins a fresh session (READY), since the instance no
  longer holds the one the call was on. The device's newest join, by its connection id, wins over an older
  one still under way.
- **A call the instance ends is told why**: the coordinator passes `EvictConnection` a reason (no longer a
  member, no longer allowed to connect, the channel deleted, the session ended), which the SFU sends on the
  data channel before closing and the worker shows as the call's end. A re-check tells each caller before
  it closes the room or evicts the user, which would close the connection saying nothing.
- **A lost right ends the call on the server.** The mutations that can take `CONNECT` away (permissions, a
  kick, a deleted channel or guild) and those that change a server mute or deafen publish a re-check on a
  topic of their own (`dispatch.VoiceTopic`), never on the client-facing events, which a busy guild sends far
  more of. Each process re-checks the calls it holds in that guild against fresh rows (`guildauth.Voice`,
  the join's own question), one running and one waiting per guild. A join registers before it is
  authorized, and an eviction's cutoff refuses a provision issued before it. The bus is at most once, so a
  lost re-check leaves a caller in the call until the guild's next one (ledger).
- **Who is in a voice channel** is `voice_states`, one row per connection, keyed by it: ADR 0023 lets an
  account hold two. `VOICE_STATE_UPDATE` and `VOICE_STATE_DELETE` reach the channel's viewers, and
  `GET /channels/{id}/voice-states` is what a client connecting later reads. `user_limit` is counted there,
  in accounts, under a lock on the channel, and so is the room's own bound, 20, whatever `user_limit` says
  (M36a): a call past it would leave somebody unheard. A single process deletes every row at start; the flagship's
  replicas sweep their own (Phase P).
- **Mute, deafen and suppress are the client's to apply.** A row carries a moderator's server mute and
  deafen and `suppress`, the account lacking `SPEAK`; the worker stops sending or plays silence, and the SFU
  enforces neither (ADR 0023 as amended at M33, ledger).

### REST API

Base `/api/v1`. Auth endpoints issue Bearer tokens directly (JSON body), never cookies, for the CLI/TUI/GUI/daemon
surface (a future BFF layer in front of this same API handles cookie issuance for the web SPA, §9):

```
POST   /auth/register                     -- 202 always; invite_code required while gating is on (M10)
POST   /auth/verify/request                -- re-send a verification link; always 202 (M10)
GET    /verify                             -- the confirmation page (root, HTML)
POST   /verify                             -- confirm; a form POST, never a GET side effect (rule 4)
GET    /reset                              -- the password-reset page (root, HTML; M5)
POST   /reset                              -- set the new password; a form POST, for the same reason
GET    /oauth/continue                     -- resume a sign-up a provider would not vouch for (root, HTML)
POST   /instance/bootstrap                 -- create the first administrator; operator token only (M10)
POST   /instance/invites                   -- mint an invite; operator or Instance Admin
GET    /instance/invites                   -- list them, codes in full
POST   /instance/invites/revoke            -- revoke one; the code is in the body, never a path (rule 8)
POST   /auth/login                        -- email/password -> access + refresh token pair, device_id-scoped
POST   /auth/refresh                      -- rotates the refresh token within its device_id's family
POST   /auth/logout                       -- revokes the one session the presented refresh token belongs
                                          --   to; the single-token revoke, since M4
POST   /auth/logout/all                   -- revoke-all-sessions primitive, sparing this device (M11)
POST   /auth/password/reset/request       -- always 202 regardless of whether email exists
POST   /auth/password/reset
GET    /auth/oauth/{provider}/authorize
GET    /auth/oauth/{provider}/callback
POST   /auth/oauth/exchange              -- trade the callback's one-time code for a token pair
POST   /auth/oauth/complete              -- finish a sign-up by choosing a username (M6)
POST   /oauth/signup                     -- the same, as the form the rendered page submits (root, HTML)
POST   /auth/device/code                  -- CLI headless device-code flow: issue a code (M9)
POST   /auth/device/token                 -- poll for completion; POST because it spends the code and
                                          --   starts a session, which rule 4 forbids a GET from doing,
                                          --   and because a path is logged and this one is a credential
GET    /device                            -- the verification page (root, HTML): enter the code
POST   /device                            -- ...look it up, and offer the ways to sign in
POST   /device/signin                     -- ...the password branch; a provider is a link to /authorize
POST   /device/2fa                        -- ...the factor step, on the one flow where only a browser
                                          --   can be asked for it (M11a)
POST   /device/approve                    -- ...approve or deny, a separate step on purpose (§14.21)
POST   /auth/tokens                       -- mint a scoped api_token
GET    /auth/tokens                       -- list this account's tokens: names, scopes, last use, never
                                          --   the value. Needs a *user* actor like the other two, since
                                          --   it enumerates the account's credential inventory
DELETE /auth/tokens/{tokenId}
POST   /auth/2fa/totp                     -- begin TOTP enrollment; the secret is returned once (M11a)
POST   /auth/2fa/totp/confirm             -- prove a code before the factor becomes required
DELETE /auth/2fa/totp                     -- disable it; revokes every other session through the primitive
POST   /auth/2fa/recovery-codes           -- (re)generate single-use codes; the raw values exist once
POST   /auth/2fa/verify                   -- step two of a login or an OAuth exchange (never the device
                                          --   flow, whose factor step is POST /device/2fa above)

GET    /users/@me
PATCH  /users/@me
GET    /users/@me/guilds                   -- the account's own memberships, uncursored, guilds.read (M20)
GET    /users/@me/sessions                 -- one entry per *device*, not per session row: the rows rotate
                                           --   every refresh, so a listing of them is useless (M11)
DELETE /users/@me/sessions/{sessionID}     -- signs that device out, family and all (M11)
POST   /users/@me/channels
DELETE /users/@me                          -- account deletion, invokes revoke-all-sessions
GET    /users/@me/export                   -- server-side export; see E2E export note below

-- Guild routes additionally require an API token to hold `guilds.read` (reads) or `guilds.write`
-- (everything else). A user's own access token passes both: a scope bounds a *delegated* credential and
-- never a person. Permission resolution still runs underneath, so a scope narrows and never grants.
GET    /guilds/discover?sort=&q=&after=&limit=
                                           -- M72a; the public directory. Reads only discoverable=true,
                                           --   so it discloses nothing M12 protects. `q` is a name prefix.
                                           --   Cursor on (member_count, id) — the tiebreak makes the
                                           --   ordering total, and a guild whose count changes mid-browse
                                           --   may repeat or be skipped, which is accepted for a browse
                                           --   surface
POST   /guilds/{guild_id}/join             -- M72a; direct join, no invite. Refuses unless the guild is
                                           --   discoverable, so this is not a second way into a private
                                           --   one. Writes the membership, the counter and an audit entry
                                           --   in one transaction
PATCH  /guilds/{guild_id}/discoverability  -- M72a; the owner publishes or unpublishes. An Instance Admin
                                           --   uses the same route to force-unpublish, which also sets
                                           --   discoverable_locked_at and is a rule-14 action
POST   /guilds                             -- M12; writes guild + @everyone + owner membership in one tx
GET    /guilds/{guild_id}                  -- M12
PATCH  /guilds/{guild_id}                  -- M12; PermManageGuild
DELETE /guilds/{guild_id}                  -- M12; *owner or Instance Admin only*, not PermManageGuild —
                                           --   a cascading destroy is not a delegable permission
POST   /guilds/{guild_id}/owner            -- M13a; owner or Instance Admin only, a user actor with a live
                                           --   session (never an API token: a credential that can give a
                                           --   guild away can give it to its attacker). To a current,
                                           --   undeleted member below the owned-guild cap; the former
                                           --   owner stays a member. Audited as guild.owner_transfer
GET    /guilds/{guild_id}/channels         -- M12; M13 filters it by per-channel view permission, and
                                           --   embeds each channel's overwrites. Two queries whatever
                                           --   the channel count: resolved once at guild level, every
                                           --   overwrite read in one statement, applied per channel
POST   /guilds/{guild_id}/channels         -- M12; PermManageChannels
GET    /guilds/{guild_id}/members?after={id}&limit=100
                                           -- M12; cursor-only, limit clamped to 100 rather than refused
PATCH  /guilds/{guild_id}/members/{user_id}
                                           -- M12; required permission depends on the field sent —
                                           --   nickname is PermManageGuild, mute/deaf add their own bits
DELETE /guilds/{guild_id}/members/{user_id}
                                           -- M12; PermKickMembers, or none when removing yourself.
                                           --   The owner cannot be removed by anyone, themselves included;
                                           --   transfer first (M13a). Reads the guild row locked, so a
                                           --   kick cannot land on somebody a transfer just made owner
GET    /guilds/{guild_id}/roles            -- M12
POST   /guilds/{guild_id}/roles            -- M12; PermManageRoles, and refuses to grant a permission the
                                           --   caller does not hold — without that, PermManageRoles *is*
                                           --   every permission. M13 places the new role at the *bottom*,
                                           --   above @everyone: created at the top it would be one its
                                           --   own creator could not then manage
PATCH  /guilds/{guild_id}/roles            -- M13; bulk reorder, [{id, position}]. One transaction under
                                           --   one advisory lock, because N single-role updates leave two
                                           --   roles briefly sharing a position — and two roles at one
                                           --   position are neither above nor below each other
PATCH  /guilds/{guild_id}/roles/{role_id}  -- M12; same escalation refusal. @everyone's permissions are
                                           --   editable, its name is not
DELETE /guilds/{guild_id}/roles/{role_id}  -- M12; @everyone refused in the statement's WHERE, not in Go
PUT    /guilds/{guild_id}/members/{user_id}/roles/{role_id}
                                           -- M13; PermManageRoles, the role and the target both strictly
                                           --   below the caller's standing, and the role's permissions a
                                           --   subset of the caller's own. That last check is a
                                           --   deliberate departure from Discord, which gates assignment
                                           --   on hierarchy alone
DELETE /guilds/{guild_id}/members/{user_id}/roles/{role_id}
                                           -- M13; the same checks. Removing a role lifts that role's
                                           --   channel denies off the target, so it is not the pure
                                           --   demotion it looks like
GET    /guilds/{guild_id}/invites          -- M20a; PermManageGuild. Codes in full, as the guild needs
                                           --   them back
GET    /guilds/{guild_id}/audit-log        -- M14 reads it; M12 created the table and writes to it.
                                           --   PermViewAuditLog, its own bit and not implied by
                                           --   PermManageGuild. Cursor on the entry id, never created_at,
                                           --   which carries no uniqueness guarantee. Entries are *not*
                                           --   filtered by what the reader can currently see: the
                                           --   permission is the boundary, because half the entries name
                                           --   objects that no longer exist and because filtering on
                                           --   present visibility would let somebody hide their tracks
                                           --   by locking a channel down afterwards
GET    /guilds/{guild_id}/emojis
POST   /guilds/{guild_id}/emojis
DELETE /guilds/{guild_id}/emojis/{id}
GET    /guilds/{guild_id}/tags
POST   /guilds/{guild_id}/tags
POST   /guilds/{guild_id}/tags/{tag_id}/messages/{message_id}

PATCH  /channels/{channel_id}              -- M12; carries no guild, so the guild is read off the channel
                                           --   row and never from the caller (rule 1). M14 added
                                           --   PermViewChannel alongside PermManageChannels: M13 taught
                                           --   the listing to hide channels and left these routes able
                                           --   to act on one, so the two disagreed about whether a
                                           --   channel existed
DELETE /channels/{channel_id}              -- M12; same resolution, and the same M14 correction. Deleting
                                           --   a category orphans its children rather than deleting them
PUT    /channels/{channel_id}/permissions/{overwrite_id}
                                           -- M13; the endpoint that finally writes what roles.Resolve
                                           --   has read since M12. PermManageRoles resolved *in that
                                           --   channel*, not at guild level, or a caller denied a
                                           --   permission there could allow it back to themselves.
                                           --   M14 added PermViewChannel here too
DELETE /channels/{channel_id}/permissions/{overwrite_id}
                                           -- M13; escalation-checked over the row being removed, not the
                                           --   one being written — deleting an overwrite that denies you
                                           --   something grants you that thing. M14 added PermViewChannel
GET    /channels/{channel_id}/messages?before={id}&after={id}&limit=50   -- M15
POST   /channels/{channel_id}/messages     -- M15
PATCH  /channels/{channel_id}/messages/{message_id}    -- M15; appends the prior content to
                                           --   message_edit_history in the same transaction
DELETE /channels/{channel_id}/messages/{message_id}    -- M15
GET    /guilds/{guild_id}/message-audit     -- M16b; the opt-in log, empty unless the owner enabled it.
                                           --   The toggle itself is a field on PATCH /guilds/{guild_id},
                                           --   owner-only like deletion rather than PermManageGuild, and
                                           --   audited in the ordinary log in both directions.
                                           --
                                           --   Behind PermViewMessageAudit (bit 21), which M16b added
                                           --   rather than reusing a bit: this returns every message in
                                           --   the guild including channels the caller cannot view, so
                                           --   it is the widest read in the API and the bit is the whole
                                           --   boundary. §2 said nothing about the read's gate until
                                           --   then, and screen 6e had already promised members that
                                           --   "moderators" can read it. Ledger, with the disclosure
                                           --   stated rather than inherited from M16's.
GET    /channels/{channel_id}/messages/{message_id}/history
                                           -- M16a; PermManageMessages, not channel-read — and not channel
                                           --   *visibility* either: it authorizes through guildauth's
                                           --   AuthorizeChannelIgnoringVisibility, so a moderator denied
                                           --   VIEW_CHANNEL still reads it. Ledger, with the reach that
                                           --   decision turned out to have. An author reads their own
                                           --   without the bit.
                                           --   Returns the current version as well as the prior ones,
                                           --   because there is no single-message GET on the line above:
                                           --   without it a caller learns what a message used to say and
                                           --   has no route that says what it says now.
                                           --   Paginated on id — nothing bounds how many times a message
                                           --   may be edited. 000022 replaces 000020's index for that.
                                           --   Rule 13 applies: E2E DM content is excluded in the query,
                                           --   not left to the guild-scoped permission making it
                                           --   unreachable by shape. Both are tested.
PUT    /channels/{channel_id}/messages/{message_id}/reactions/{emoji}    -- react (M56a); idempotent
DELETE /channels/{channel_id}/messages/{message_id}/reactions/{emoji}    -- un-react; idempotent
POST   /channels/{channel_id}/typing
POST   /channels/{channel_id}/invites      -- M20a; PermCreateInvite on this channel, overwrites resolved
POST   /channels/{channel_id}/attachments
POST   /channels/{channel_id}/read           -- update channel_read_states watermark
POST   /channels/{channel_id}/whispers
POST   /channels/{channel_id}/webhooks
DELETE /webhooks/{id}
POST   /webhooks/{id}/regenerate-token
POST   /webhooks/{id}/{token}                -- unauthenticated-except-by-token, per-webhook rate limited

POST   /invites/preview                    -- M20a; any signed-in account. The guild, inviter and expiry;
                                           --   an unknown, expired, revoked or used-up code is one 404
POST   /invites/redeem                     -- M20a; any signed-in account, its own rate-limit bucket. Joins;
                                           --   a current member changes nothing and spends no use
POST   /invites/revoke                     -- M20a; the invite's creator or PermManageGuild
                                           -- All three take the code in the body. This list had
                                           --   GET/POST/DELETE /invites/{code}, and a path is logged
                                           --   (ADR 0029, ADR 0028); a preview is a POST for the same
                                           --   reason, and writes nothing (rule 4 is about GET)
GET    /join                               -- the page an invite link opens (root, HTML; easier-setup).
                                           --   A link is the instance's address, /join and the code
                                           --   after '#', which a browser never sends: the page cannot
                                           --   see it, reads nothing from the request, and says how to
                                           --   install Norite and run `norite setup` with the link

-- Public matchmaking, friends, blocks, reports
GET    /matchmaking/channels
POST   /matchmaking/channels
GET    /users/@me/recently-met
POST   /users/@me/friend-requests
POST   /friend-requests/{id}/accept
POST   /friend-requests/{id}/decline
GET    /users/@me/friends
POST   /users/@me/blocks/{user_id}
DELETE /users/@me/blocks/{user_id}
POST   /reports                            -- unified filing; M16 accepts a message target only
GET    /guilds/{guild_id}/reports          -- M16: the guild-moderator triage queue (MANAGE_MESSAGES)
GET    /guilds/{guild_id}/reports/{report_id}          -- M16: one report, with its message attached
POST   /guilds/{guild_id}/reports/{report_id}/resolve  -- M16: close as resolved or dismissed

-- Instance Admin
POST   /instance/bans
DELETE /instance/bans/{user_id}
POST   /instance/restrictions              -- a timeout: bounded, leaves the session live (M74, screen 6c)
DELETE /instance/restrictions/{user_id}    -- lift one early
POST   /instance/users/{user_id}/purge     -- bulk-delete a subject's posts, explicitly capped (M74, 6c)
GET    /instance/reports
POST   /instance/reports/{id}/resolve
GET    /instance/audit-log
POST   /instance/admins/{user_id}
DELETE /instance/admins/{user_id}

-- Search
GET    /guilds/{guild_id}/search?q=...

-- Instance metadata (public, no credential)
GET    /meta                                 -- AGPL §13 source offer: license, source_url, source_revision

-- Observability (§14/§15)
GET    /healthz
GET    /metrics                              -- Instance Admin token or localhost-only
```

E2E-encrypted DM content is never exposed via `/channels/{channel_id}/messages` in plaintext — the endpoint
returns ciphertext for `is_e2e = true` messages, decrypted only by the daemon (ADR 0014). Cursor-only
pagination (snowflake IDs) everywhere. Rate limiting via `ulule/limiter` (§14/§15), `/64` IPv6 grouping.
Attachments served from a separate origin/subdomain with no ambient credentials attached (§14).

### Auth design

`argon2id` password hashing, JWT access tokens (15 min TTL). Refresh tokens are opaque random 256-bit
values, SHA-256-hashed at rest, **scoped per `device_id`** — rotation on one device's daemon never
invalidates another device's session (a user may run daemons on more than one machine under the same
account); reuse-detection revokes only the affected device's chain. Scoped `api_tokens` support named scopes
for bots/automation, minted from any attach client once logged in (`norite token`, M22).

**Settled at Milestone M4** (ADR 0022):

- **Access tokens are HS256**, signed with a single 32-byte secret (`[auth].jwt_secret`, generated by
  `norite instance init`, overridable by `NORITE_JWT_SECRET`). The algorithm is pinned at verification, so a
  token claiming `alg: none` is rejected before its signature is considered. Symmetric is correct here
  because **nothing outside the backend ever verifies an access token** — the gateway is in-process, and the
  SFU authenticates connections through WebRTC's own handshake rather than a token (ADR 0023). An external
  verifier appearing is the trigger to revisit, not to distribute the key.
- **The access token is never presented to the media server or to the voice-worker.** A component holding
  live access tokens could replay them against the API as those users, which no signing scheme prevents.
- **Scopes only ever restrict**, never grant: they bound a delegated credential below what its owner can
  already do, and permission resolution still runs on top (rule 1). A user's own access token passes every
  scope check. Unknown scopes are rejected at mint time rather than dropped.
- **Token management is not delegable.** Minting, listing and revoking `api_tokens` all require a user actor
  and carry no scope — a credential that can enumerate or create credentials undermines the model it is part
  of.
- Refresh rotation distinguishes *replay* from *deliberate revocation* by `replaced_by_id`: only rotation
  sets it, so a logged-out or superseded token is simply invalid, while a token that was rotated away from
  and presented again revokes that device's family.
- **Registration requires an invite code while `registration_mode = invite`** (M10). A request without one
  is refused `invite_required`; one whose code is unknown, exhausted or expired is refused
  `invite_invalid`, deliberately one answer for all three so nobody can learn which codes exist. An open
  instance ignores a stray code rather than rejecting it, so a client works against either mode without
  knowing which it faces. Redemption is a single `UPDATE` with every guard in its `WHERE`, sharing the
  account insert's transaction — so a one-use code admits exactly one account under concurrency, and a
  registration that fails does not burn somebody else's invite. **OAuth sign-up still refuses outright on a
  gated instance**: there is nowhere to carry a code through a provider redirect, so an invite-only
  instance is password-registration-only until that gains a design.
- Concurrent `argon2id` operations are bounded (a gate sized from `GOMAXPROCS`): each holds 64 MiB for its
  duration, and a distributed login flood would otherwise exhaust memory well before any per-IP limit
  noticed.

**OAuth (Google/GitHub)** via `x/oauth2` with PKCE, built at M6 — decisions recorded in
[ADR 0024](adr/0024-oauth-account-linking-and-signup.md).

An identity links to an existing account **only when the provider reports the address verified**, and is
otherwise refused with instructions to sign in by password and link from settings. Matching on the address
alone would let anyone who can put someone else's address on a provider account take over the matching
Norite account. For GitHub that means a second call to `/user/emails`, which is the only place the
verification flag exists — `/user` omits the address entirely when it is private. Once linked, sign-in
consults the provider's immutable user ID and never the address again.

**No account exists until a username is chosen**, and nothing is written to `users` before that: the
callback returns a short-lived signed continuation token, and the account, its `oauth_identities` row and
its first session are created together in one transaction. There is deliberately no pending-account state
for later milestones to have to respect. **The callback never returns tokens** — it hands over
a single-use exchange code, because a redirect carrying a token pair would put credentials in a URL, in
browser history, and in every proxy log on the way. It renders that code on a page, or, when the client
named a loopback listener, `302`s to it carrying the code (M8,
[ADR 0027](adr/0027-loopback-redirect-for-the-oauth-callback.md)) — a two-minute single-use value, useless
without the flow verifier that never left the client, on a hop that never leaves the machine.

Two CLI login paths: a system-browser-plus-loopback-listener flow, and a headless/SSH device-code fallback
(`device_codes` table, server-rendered verification page at `/device`, independent of the web SPA). The
second is **detected, not asked for** — a provider sign-in on a machine where no browser can be reached
falls back to it and says so, while a password login is left alone; `--device-code` asks for it directly,
and `--no-browser` keeps its own meaning of "print the link, I will open it myself" (M9, ADR 0028). It is
the only way an account with no password signs in on a server, which is why it exists at all. **What is
registered with Google and GitHub is this instance's own callback**,
`{public_base_url}/api/v1/auth/oauth/{provider}/callback`, and nothing else — the provider never sees the
loopback URI, which is a second hop it has no opinion about. The instance validates that URI by host
(loopback IP literal, explicit port, `http`, nothing else) and accepts any port. The CLI's fixed primary
port `http://127.0.0.1:51763/callback` plus its fallback list is therefore a **client-side convention**,
kept because it makes the port predictable enough to document and to allow through a local firewall, not a
protocol requirement.

**Credential ownership**: the daemon is the sole holder of its account's tokens (ADR 0011) — one keychain
entry, one process; CLI/TUI/GUI never independently store a token copy. `norite login` (M7) is the single
exception, and a permanent one: it writes that entry because it is the only process that ever sees the
password. This sentence said it would stop at M20, once the local socket existed and credentials could cross
it instead, and M20's planning kept the write. A login has to work with no daemon running — `norite daemon
install` deliberately runs before the first one, and a daemon may simply be stopped — so crossing the socket
would need the store write as its fallback, which is two writers for one credential. M19's credential watch
already delivers a login to a running daemon within the second, which is what crossing would have bought.
What the CLI never does is read a token back: from M20 every call it makes as an account is relayed through
the daemon (§3).

**Where the credential actually lives** (M7, [ADR 0025](adr/0025-credential-storage-without-a-keyring.md)):
the OS keyring where the machine has one, and a `0600` file in the daemon's `0700` per-user state directory
where it does not — a headless Linux server has no Secret Service, and keyring-only would make the CLI
unusable on exactly the machines it exists for. The fallback is plaintext, deliberately: a decryption key
stored beside its ciphertext is obfuscation, not protection. `norite login` says which of the two it used,
so the degradation is never discovered later. Only the refresh token is stored; an access token expires
long before any restart it would be persisted to survive. Beside it sits a non-secret record — instance and
account — kept in a plain file so that showing which account is signed in never has to open the keyring,
and, in a third file, the per-installation `device_id` that scopes the refresh family. That one is separate
precisely so a logout cannot take it: a local logout revokes nothing server-side, so a fresh ID would add a
session-list entry while the family the old one named stayed live for its full TTL.

**Registration** (M4, hardened at M10): `POST /auth/register` answers **202 with a fixed body** whether or
not the address already has an account, and never returns the account itself. What differs is the mail: a
verification link for a new account, a "somebody tried to register with your address" notice for one that
already exists. The notice is what makes the silence honest rather than merely quiet — somebody has to
learn the two cases differ, and the only party entitled to know is whoever controls the address. It carries
no link and asks for nothing, because a "was this you?" button would be a phishing template written by us.

Timing is part of the guarantee and is not automatic: `HashPassword` runs *before* the address check, so
both branches pay argon2id's 64 MiB and tens of milliseconds, which swamps the single insert they differ
by. Moving it below that check makes the taken branch ~1 ms against ~31 ms, and a test fails on the ratio.
The race the pre-check cannot close — two simultaneous registrations for one address, one losing at the
unique constraint — is answered with the same silence, because reporting that conflict would leave the
oracle reachable on purpose by firing two requests at once.

A **taken username** is still reported (409). A username is an `@handle`, public by construction and
discoverable by any client that can look one up, so refusing it discloses nothing; an address is not
public.

That asymmetry only holds because the two branches leave the *same state*, which took a second fix. A free
address commits a `users` row occupying the submitted username while a taken address rolls back and
occupies nothing — so the username namespace was a read of "did the previous request create a row?", and
two requests answered the address question. The branch that creates nothing now reserves the username
instead (`registration_reservations`, migration 000011). A reservation has no TTL because the unverified
account it stands in for has none; **if either gains one, both must**, or the oracle returns after it
lapses.

**Email verification** (M10, `email_verification_tokens`): the same shape as `password_reset_tokens` —
SHA-256 hashed, single-use in the query's `WHERE`, `sent_to` recorded so a later address change cannot
redirect a confirmation in flight — with a **24-hour** TTL against reset's one hour, because a
verification link is followed on a person's own schedule rather than being the whole proof of identity for
changing a password. The page confirms by **form POST, never on GET**: a GET that verified would be
triggered by anything that follows links in mail — scanning gateways, chat-client previewers, antivirus —
confirming an address the person never acted on and spending the link before they clicked it.

An unverified account **cannot log in**, and is refused with the *same* answer a wrong password gets.
Reporting it distinctly is the obvious design and it reopens the oracle registration just closed, in two
requests: register an address with a password of your choosing, then log in with it — if the address was
free an account now exists with that password and the login says "unverified", and if it was taken nothing
was created and the same login says "wrong password". So the difference goes where every other difference
here goes: a correct password on an unverified account queues a fresh link and an explanation to the
address, and the caller is told nothing either way. The mail follows only a *correct* password, so guessing
at addresses queues nothing. Migration `000010` backfills every pre-existing account as verified, because
locking out every existing user is an outage delivered as a hardening.

**An instance with no SMTP relay creates accounts already verified**, and the enumeration hole stays open
there. This is an accepted limitation, not an oversight: such an instance cannot verify an address by any
route, so requiring verification would mean nobody could register at all, and there is no mail to carry the
difference between the two branches either. It is stated in three places — the wizard warns when SMTP is
declined, the server logs it once at startup, and §14 records it — because the failure mode to guard
against is it becoming quiet, not it existing.

**Password reset** (built at M5): always-202 anti-enumeration, single-use SHA-256-hashed token with a
one-hour TTL, sent asynchronously via the SMTP relay (§11) and never blocking the HTTP response — the
detachment is necessary for the 202 to be honest, since sending inline would leak through timing whatever
the body said. Requesting again spends any earlier token, and a token is refused if the account's email
changed after it was issued.

Necessary but **not sufficient**, which is the correction M11 made after an external review. Detaching the
*mail* left the *database* asymmetric: a found account with a password generates a token and commits a
transaction the not-found branch never pays for, measured at 265 µs against 47 µs — 5.65x, consistent, and
a distribution shift rather than noise. Reset separates three states this way, not two, so the same
measurement also told an attacker which addresses sign in only with a provider — the detail ADR 0024's
merged refusal message exists to withhold. `POST /auth/verify/request` had the identical shape.

Both now take a fixed 50 ms budget regardless of what they find (`auth.padToEnumerationFloor`), which is
the standard mitigation and the only one available here: the equalizer registration uses — do the expensive
work before the branch, so both paths pay it — has no counterpart, because the expensive work is writing a row
with a foreign key to `users` and the not-found branch has nothing to write it against. **A slow path that
exceeds the floor starts leaking again**, so the property degrades exactly when the instance is busiest;
that is accepted, stated here rather than left to be discovered, and pinned by a test that measures all
three branches.

A successful reset **revokes every session and every API token on the account**. Sessions alone would not be
enough: a reset is how someone recovers a compromised account, and a token an intruder minted while they had
access outlives a password change unless it is revoked with it. The cost — a user who merely forgot their
password re-mints their bots — is stated in the email and on the confirmation page rather than left to be
discovered.

The emailed link lands on a **server-rendered page** the backend serves at `/reset`, outside the versioned
API prefix. It exists because its recipient is by definition locked out, may have no CLI installed, and may
be on an instance that never deploys the web SPA. It posts a plain form, so its Content-Security-Policy —
overridden per-route from the JSON API's `default-src 'none'` — can forbid scripts outright.

### Account lifecycle: deletion & data export

`DELETE /users/@me` and self-service "log out all other devices" both invoke the **general-purpose
revoke-all-sessions primitive** — the same one an Instance Admin ban invokes (ADR 0013), which is what
rule 17 requires of all three. It is `auth.revokeEverything`, built at M11.

**What it revokes today**, in one transaction with whatever the caller is doing:

- every refresh session, or every one but a named device's for "log out all other devices";
- every scoped `api_token`, which is the part worth stating out loud: somebody signing out a lost laptop
  also stops their bots. The case that decides it is the compromised account, where a token an intruder
  minted outlives any password change unless it goes too;
- every outstanding OAuth exchange code, which a callback page left open would otherwise still trade for a
  fresh token pair;
- every device authorization already approved but not yet collected.

Each of those four was added separately, by somebody noticing one more outstanding claim the previous ones
missed — M4, M5, M6 and M9 respectively. That history is the argument for the primitive existing at all,
and for new claims being added to it rather than to a caller.

**It also force-closes live gateway connections**, since M18, after the transaction commits (see
"Revocation closes connections" in §2). This matters more than it looks. Revoking a session stops the
*next* refresh, and an access token expires within 15 minutes, so the REST surface is bounded by
construction (§17.10). A WebSocket is not: it authenticates once at IDENTIFY and then stays open for as long
as the client keeps it, so without an explicit close a revoked account keeps receiving events indefinitely.

**What it does not revoke yet**, written into the function as a named gap rather than left out: every
linked device's E2E device-link trust (M101, ADR 0014).

Account deletion otherwise follows the original design: soft-delete with placeholder username/email,
hard-delete `oauth_identities`/`sessions`, leave authored content in place rendered as "Deleted User."

**Two things it must decide about `audit_log_entries`, and neither is settled here.** `actor_id` carries no
`ON DELETE`, deliberately — an entry naming a deleted actor is still evidence and one whose actor went NULL
is evidence with the answer removed — so the foreign key currently *refuses* the delete, which means
deletion cannot ship without answering it. And since M14 the `changes` payload records a removed member's
nickname on `member.remove`, so this table holds a name the deleted account chose, in rows nothing ever
sweeps. A placeholder rename does not reach it. Both were raised by M14's security sweep, which also
found that **no roadmap milestone owned `DELETE /users/@me`** — the migrations pointed at M66, which is
public matchmaking, and M77 verified an export nothing built. M76a now owns both endpoints.

**Two things about that placeholder rename are load-bearing, and neither is obvious until deletion exists.**
`users.username` and `users.email` carry plain `UNIQUE` constraints, not partial indexes excluding
soft-deleted rows, while every read filters `deleted_at IS NULL` — `UserExistsByEmail`, `GetUserByEmail`,
`UsernameUnavailable`. Today no soft-deleted row exists, so the disagreement is unreachable and the
*outcome* would be correct anyway: the pre-check would report a deleted account's name free, `CreateUser`
would fail on the index, and `registerConflict` already maps that to the right error. It is a consistency
defect rather than a bug, and the conflict-handling path is what keeps it benign.

- The rename must be **guaranteed rather than best-effort**. A deletion that soft-deletes without renaming
  leaves the constraints holding names no live account holds, and registration starts refusing them.
  Whichever way that is resolved — a guaranteed rename, or making the constraints partial on
  `deleted_at IS NULL` — decide it in the migration rather than discovering it from a support ticket.
- M10's "somebody tried to register with your address" notice would currently be **mailed to a deleted
  account's address**, which is a message to somebody who asked to be forgotten. Whatever the deletion
  milestone decides about residual mail has to cover that path specifically, because it is the one place
  the instance writes to an address it no longer has an account for.

**Sessions are also swept.** The table is a rotation chain — every refresh inserts a successor and revokes
its predecessor — so it grows with traffic rather than with sign-ins, and until M11 nothing deleted from
it. `auth.RunSweeper` removes rows past `expires_at`, never merely revoked ones: a revoked row is still the
evidence that distinguishes *replay* from an unknown token, which is what reuse detection acts on.

`GET /users/@me/export` covers everything the server can see. **For E2E-encrypted DMs, the daemon — not the
server, not the CLI/TUI/GUI independently — performs its own local decrypt-and-export step**, producing a
standalone `local_e2e_export.zip` presented alongside, never merged into, the server-side export (ADR 0014).
**Export asymmetries**, applied consistently everywhere they occur: a user's own export includes reports
they filed and accounts they've blocked (their own actions), but excludes reports filed against them and who
has blocked them (protects reporters/blockers from retaliation) — verified by a dedicated end-to-end test.

### Cross-cutting

Table-driven unit tests for pure logic (permission `Resolve` near-100% coverage), `testcontainers-go`
integration tests (Postgres, and Redis for the flagship-only paths, §12), gateway handshake/heartbeat/
resume tests over real WS connections. `zerolog` structured logging, request/session-scoped loggers via
context, **never log secrets, tokens, or password hashes**. `golang-migrate` migrations, auto-run on backend
startup guarded by a Postgres advisory lock, **blocking** — `/healthz` stays unavailable until complete —
mirrored by a Helm `pre-upgrade` Job hook for the flagship (§12), same tooling, different trigger.

---

## 3. Client daemon architecture

The CLI, TUI and GUI are thin "attach" UIs over one shared local background daemon, one process per OS user
account. See [ADR 0010](adr/0010-client-daemon.md) for the full reasoning.

**Ownership**: the daemon holds the persistent WebSocket gateway connection, presence/Deep Work state,
in-memory scrollback state, the WASM plugin host (§8), and the local bot-automation listener. Voice is
deliberately **not** in the daemon (§6). The daemon is also the sole holder of auth tokens (§2) and, once E2E
exists, the E2E keystore (§7) — nothing credential-bearing lives in an attach client.

**Lifecycle**: a real OS-level service (systemd user unit / launchd agent / Windows logon task), running
from login. The installers register and start it, and `norite login` on a terminal offers to when it finds
no daemon and no service; nothing installs or starts one without asking (M23). A package from a package
manager installs files and starts nothing, so on those installs the offer is the path
([ADR 0035](adr/0035-package-managers.md)). "From login" is exact: on a
machine used only over SSH the systemd user manager stops at the last logout unless the account lingers,
which `norite daemon install` reports and `--linger` asks for.

**File descriptors**: the daemon does not raise `RLIMIT_NOFILE`, because Go's runtime already raises the
soft limit to the hard one at start. This section said the daemon raised it to 4096 against a default of
256 on macOS, and M3 built that; M23 measured it doing nothing and removed it. Calling `Setrlimit` would
also make Go stop restoring the original limit for child processes, so the voice-worker would inherit the
raise. What bounds the daemon's handles is its own caps: 64 attach clients, the automation port's served
and pending connections, one gateway connection. A test runs the real binary with the hard limit at 256,
which no program can raise, fills every cap and pushes several hundred connections past each; it fails
when a cap is removed.

**Stopping**: a signal, or `POST /@daemon/stop` on the attach socket (M23), which stops the daemon exactly
as SIGTERM does. `norite daemon stop` and `restart` ask the socket first and the service manager second.
Since M36, `stop` and `uninstall` leave a voice call before they ask, with the leave request any client
sends, so a daemon stopped on purpose joins no call again; `restart` does not, and the stop request itself
keeps the call's breadcrumb as a signal does (§6).
The request exists because on Windows the service manager's stop is a kill, and a kill between a
refresh's answer and its write-back leaves a spent token on disk. It is first-party tier only: the
automation port refuses every `/@daemon/` path.

**Updating** (M24, ADR 0020): the daemon updates the client, which is itself and `norite`.
- **Finding.** Once a day it reads this repository's release listing from GitHub. The listing is a hint:
  nothing in it is believed.
- **Choosing.** The highest release that is on the channel, higher than what runs by SemVer order, one
  the signed-in instance's handshake accepts (`gatewayproto.Check`), and not one rolled back from here.
  An install that is itself a pre-release is on the pre-release channel unless told otherwise.
- **Verifying.** `checksums.txt` and its Sigstore bundle are verified offline with `sigstore-go`, against
  a trusted root embedded in the binary and the identity `release.yml@refs/tags/<tag>`. Then the archive
  against the checksums, then the three programs by exact name, then the new daemon and its voice-worker
  are each run once with `-version` and must say the release's version. Any failure leaves the running
  version running.
- **Installing.** The daemon ends its own run, as a stop request does, and with its lock still held keeps
  the current programs aside and renames the new ones in, the daemon last. An install from before M28 has
  no worker to keep, and undoing to it removes the one installed. On Unix the process then replaces itself; on
  Windows it starts its successor and exits.
- **Undoing.** A start that finds two starts of a new version that ended badly, or a crash file, restores
  the kept programs and lists the version as bad. A run that stays up ten minutes is kept.
- **Who.** Only an install with a receipt (`install.json` in the state directory) naming the directory the
  daemon runs from, which the installer scripts leave, and `auto` by default on Linux and Windows. Any
  other install, a development build, and macOS check and say so. An install a package manager made
  says which command updates it ([ADR 0035](adr/0035-package-managers.md)): the daemon reads the
  `packaged-by` marker the package installed, or recognises the directory Homebrew, winget or Nix
  installs into. A receipt naming the running daemon wins over both. After the package manager installs
  another version over it, a packaged daemon starts that version itself, as an update does. The mode
  (`auto`, `notify`, `off`) and the channel are in the updater's own record
  in the state directory, set with `norite update mode|channel`, and not in `config.toml`: they are this
  machine's and the daemon's own.
- **Surface.** Five requests under `/@daemon/update`, first-party tier only; `DAEMON_UPDATE`, which carries
  nothing; `norite update status|check|apply`; one line in `norite daemon status` and on the terminal
  client's home.

**Service installation** (settled at Milestone M3): `norite daemon install | uninstall | start | stop |
restart | status`, implemented in `cli/internal/daemonctl` behind one `Manager` interface with a backend per
platform. Always a **user-scoped** service — a systemd *user* unit (`~/.config/systemd/user/`), a launchd
*agent* (`~/Library/LaunchAgents/`), or a logon task at the user's own integrity level (since M23 an XML
definition registered with `schtasks /Create /XML`: this user's logon, `LeastPrivilege`, no battery
condition, no time limit) — never a system-wide one, so installing needs no elevation and the daemon runs as
the
account whose tokens and keystore it holds. Each backend shells out to that platform's own tool
(`systemctl --user`, `launchctl`, `schtasks`) through an injectable `Runner`, which is what lets all three
command lines be asserted from one CI machine; the failed command appears verbatim in any error, so an
operator can reproduce it. **Install and start are separate verbs** — provisioning an image wants one
without the other. `install` is repeatable and replaces an existing definition; `uninstall` succeeds when
nothing is installed.

**Single instance, and how a stop is distinguished from a crash**: the daemon holds a `gofrs/flock` advisory
lock on `<state-dir>/daemon.lock` for its whole life, taken before it opens anything else. flock is owned by
the open file description, so the kernel releases it however the process dies — nothing goes stale, unlike a
PID file. A second daemon exits **3**, which the systemd unit is told never to retry
(`RestartPreventExitStatus=3`), since the condition it reports is by definition already satisfied; launchd
has no per-exit-code equivalent and is throttled instead (see the platform differences below). A
daemon that cannot run as configured — an attach socket it cannot open, from a state directory too deep for
the platform's socket path limit or a file that is not a socket where the socket goes — exits **4**, which
the systemd unit also never retries (`RestartPreventExitStatus=3 4`), since no restart fixes it (M20). A
signal-initiated stop exits **0**, not 128+signum: every service manager reads a non-zero exit as a crash
and answers with a restart, which would make an ordinary stop loop. `norite daemon status` reports through
its exit code — 0 running, 1 installed-but-stopped, 2 not installed — so a script can branch without parsing
prose. Since M23 it also asks the attach socket, so a daemon started by hand is 0 and reported as such,
with its version and standing, and `--json` carries the same.

**Daemon-owned state directory**: `$XDG_STATE_HOME/norite` (`~/.local/state/norite`), `~/Library/Application
Support/Norite`, or `%LOCALAPPDATA%\Norite`, created `0700` — it will later hold plugin capability grants and
pinned `.wasm` hashes (§8), so the mode is established now rather than migrated. It holds the lock and, by
default, the daemon's own rotating log (`natefinch/lumberjack`: 10 MB, three backups, 28 days) with
`daemon.crash.log` beside it, which a fatal crash is written to as well as stderr (M23), since a panic
never reaches the logger and under Task Scheduler stderr is nowhere. That file is one run's: the next start
sets it aside as `daemon.crash.1.log` and logs that the previous run crashed. The
daemon also copies every line to stderr, which is what journald captures, so `systemctl --user status` and
the log file both show something useful. **The lock always stays in the state directory** even when the log
is redirected — it is the per-user rendezvous point, and a lock that moved with the logs would let two
daemons take different ones.

Because the systemd user manager does not read the shell profile, `install` **captures `XDG_STATE_HOME` into
the unit's `Environment=`** when it is set. Without that, a user who exports it in their shell gets one state
directory from a hand-started daemon and another from the service, so the two take *different* locks and both
start — breaking the single-instance invariant with no error anywhere.

**Where the three platforms genuinely differ**, rather than being papered over:
- **launchd starts the agent as part of installing it** (`bootstrap` loads it; `RunAtLoad` runs it). There is
  no register-without-starting, so `Manager.StartsOnInstall()` reports the difference and `norite daemon
  install` prints what actually happened instead of systemd's "to start it now" advice everywhere.
- **launchd cannot exempt an exit code** the way `RestartPreventExitStatus=3` does, so an exit-3 daemon is
  respawned while another instance holds the lock. The loop is self-correcting; `ThrottleInterval` keeps it
  cheap.
- **launchd's `StandardErrorPath` is never rotated**, so on macOS the daemon is launched with
  `-stderr-log=false`; that leaves the launchd-captured file holding only panics and pre-logging failures
  rather than an unbounded copy of the rotated log.
- **On macOS the log is in `~/Library/Logs`**, whoever starts the daemon (M23). The plist passed that path
  as `-log-file` before, so a daemon started by hand logged to the state directory instead, and
  `norite logs tail` could not have known which. `daemon/logfile` is the one place that decides it.

**Dual IPC, different trust tiers**:
- **Daemon↔attach-client**: a Unix domain socket / Windows named pipe, OS-permission-protected — the
  first-party tier, needing no secret because only the owning OS user's processes can open it, which holds by
  construction rather than by default (see "Where the attach socket lives" below). Reuses the gateway's exact
  op-code/DISPATCH protocol over 4-byte-length-prefixed JSON framing, so every attach client shares one
  client-side event parser; the local additions are a Request and a Response op, numbered from 100 so they
  can never meet an op the gateway assigns later, and no heartbeat, since a local socket reports a dead peer
  as EOF. The shared HELLO/IDENTIFY handshake carries a semver field (MAJOR must match exactly; a defined
  MINOR-version-back window is tolerated; during `0.x`, MINOR must match too — see "Protocol version
  compatibility" below). **The daemon's write path to each attach client is asynchronous and bounded** — a
  per-connection outbound channel with fixed capacity, fed by its own writer goroutine
  (see "Concurrency model" below); a client whose buffer fills gets **dropped**, never allowed to block the
  daemon's core loop, since that would also stall E2E ratchet advancement and voice signaling for everyone
  else attached. The dropped client resyncs on reattach. The daemon closes every client the same way when
  its own session starts afresh or its sign-in ends (M20), because the state those frames were building has
  just been cleared (M19), and a view built from them would show the gap as history.
- **Local bot-automation port** (M22): a separate TCP listener on `127.0.0.1`, closed until the user
  enables it, with its own per-session secret and authenticated by scoped `api_tokens` — the
  secret-protected tier, deliberately lower-trust than the attach socket, since external scripts must not
  receive first-party trust. See "The automation port" below.
- **Daemon↔voice-worker** (M28): two anonymous pipes the worker inherits, one each way, and nothing else
  can reach them. Same framing as the attach socket. **The trust runs the other way**: the daemon is the
  worker's parent and trusts it least of anything it talks to, because from M29 the worker decodes a
  stranger's audio in C. Every frame from it is bounded, rated and strictly decoded, and the first
  violation kills it. It holds no credential but the TURN one (ADR 0023). See "Voice-worker subprocess"
  in §6.

**The automation port** (M22). Two secrets answer two questions, and neither stands in for the other. The
**port secret** says this process may use this daemon's port: 256 random bits minted for each run of the
daemon, written with the listener's address to `automation.json` in the state directory (`0600`), and
removed on a clean stop. It keeps other OS accounts out and grants nothing on the instance. The **API
token** says what the script may do there. The daemon forwards it as the request's credential and never
stores or logs it, and **the daemon's own access token is never used on this path**: the forwarder is built
with the instance's URL and no credential source, so it cannot lend first-party reach by mistake.

It speaks the attach socket's framing. A script's first frame carries the secret and the token, under an op
of the port's own (200, answered by 201), and the daemon says nothing before it: a connection that does not
present the secret is closed without a word, so a stranger on the port learns nothing, and a wrong secret
gets one answer whatever was wrong with it. After that come the attach socket's request and response frames,
one request at a time on a connection. Only a value shaped like an API token is forwarded, so an access
token pasted into a script never crosses the port. Paths are the REST API's, under the relay's path rules
and refusals plus all of `/auth`, and `/@daemon/` is refused, so nothing the daemon answers for a first-
party client is reachable with a secret. `contracts/daemon-automation.schema.json` is the contract. The
instance's status and body come back as they are; a 401 is the script's to deal with, where on the attach
socket it is the session's. A request the port ended by closing is answered as one that may have reached
the instance. Frames, connections (16) and the request rate (five a second across every
script) are bounded locally, the last because a script shares its owner's per-IP budget on the instance. A
browser cannot speak the framing. A script that cannot either uses `norite automation request`.

**The port serves one instance.** A token is a credential for the instance that minted it, and the daemon
cannot tell which that was. So enabling the port records the instance the daemon is signed in to, and a
request made while it is signed in to any other is refused before the token goes anywhere. Without that,
signing in to a second instance would hand the first one's tokens to the second's operator.

The switch, the port number (7717 by default) and that instance are in `state.json`, changed by
`norite automation enable|disable` through `/@daemon/` requests on the attach socket, which are that
socket's tier and are not reachable from the port they control. Enabling opens the port before anything is
recorded, so a port that is taken is refused; the daemon never moves to another. A port on a new number is
bound beside the one already open, which closes only once the new one is up, so a refusal takes nothing from
running scripts. On the same number the port must close to be bound again, which is also how its secret is
replaced. If the record cannot be written, the port is put back as the file says. A daemon that starts with
the port enabled and cannot bind it runs with the port closed, and `norite automation status` says why, as
it does for an open port that would refuse every request because the daemon is signed in elsewhere or
nowhere. A daemon that has not yet read its sign-in is not signed out, and says to try again rather than to
log in. The port number travels in the request's path, the one thing of the user's a local path carries, and
only after a request that says nothing has shown the daemon is new enough to answer it rather than relay it.

A script reaches the port through two commands that never touch the attach socket.
`norite automation run -- <command>` starts a program with `NORITE_AUTOMATION_ADDRESS` and
`NORITE_AUTOMATION_SECRET` in its environment and takes no further part: on Unix the program replaces
it, so a signal meant for the script reaches the script. `norite automation request <method> <path>`
makes one request, with the token from `NORITE_API_TOKEN` and never from a flag, and prints the
instance's answer. Neither secret is ever printed.

**The instance tags what a token writes.** `messages.type` is 1 for a message an API token sent or has
ever edited, whichever way the request arrived, and nothing sets it back, a later edit by a person
included. Both front ends show it as `AUTO`, the last word of the message's header, where no display name
can put it. The daemon plays no part, so the tag
cannot be avoided by going around it. A client that signs in as its user is a user actor and is not
tagged, which is what leaves third-party clients alone. An account's owner scripting their own signed-in
session is not detectable and is not claimed to be.

**Bots have no event stream.** The gateway refuses API tokens, and the daemon's stream carries everything
the account sees, which no scope bounds. A script reads over REST.

**Where the attach socket lives** (M20). On Unix it is `<state-dir>/daemon.sock`, inside the `0700` state
directory that already holds the single-instance lock, so the directory's mode is the boundary. A socket
file found there is removed only after the flock is taken, when it is stale by construction. The daemon also
checks each connecting peer's uid (`SO_PEERCRED` on Linux, `LOCAL_PEERCRED` on macOS) against its own and
closes anything else, the check that still holds if somebody loosens the directory. A socket path is limited
to 108 bytes on Linux and 104 on macOS, and a state directory deep enough to exceed that fails at startup
naming the limit. `$XDG_RUNTIME_DIR` was considered and not taken: macOS has none, so it would be two rules,
and a lingering systemd user service can outlive the login session that owns the directory.

On Windows it is a named pipe, and a pipe protects nothing by default: its default DACL lets Everyone and
the anonymous account read it, and any user's process can claim its name first. So the daemon creates it
as the first instance with an owner-only DACL (`Microsoft/go-winio`), and the client checks that the pipe it
opened belongs to its own user before sending anything. The Windows half is compiled and vetted in CI and
run on no CI machine, since CI is Linux-only.

**What attaching allows** (M20). Every process running as the user can attach. That is the tier, and it is
not argued with: it is the set of processes that can already read the state directory and, on the file
backend, the credential itself. Attaching gives two things, the daemon's DISPATCH stream and the **request
relay**: an attach client names a method, a path and a body, and the daemon performs the call with its own
access token and returns the status and body. The token never crosses the socket, and a 401 is the
session's to settle — the daemon asks it for a renewed token and retries once, rather than failing the
first call after an expiry. The relay builds the URL itself (the instance URL with its path prefix, then
`/api/v1`, then the client's path) and refuses any path that could change the host. It also refuses
`/auth/*`, `/instance/*` and `/users/@me/sessions`, which mint and revoke credentials, change the second
factor, sign devices out and administer the instance: the surface M11 put behind `RequireLiveSession`,
because a credential that can make credentials escalates itself. Nothing in M20 needs any of them, and
lifting a refusal later is additive where withdrawing a reach scripts rely on is not. **One was lifted at
M22**: `/auth/tokens` and `/auth/tokens/{id}`, matched as two exact shapes and nothing beside them, so that
`norite token` can mint the credential a script holds (`docs/security-ledger.md` has what that concedes).
Every path in
`openapi.yaml` carries an explicit relay-or-refuse decision in the relay's tests, so a new route is a
decision rather than a default. Neither request nor response bodies are logged, since they carry message
content.

**State persistence**: scrollback/pane/presence state is in-memory only, lost on daemon restart (tmux
semantics). RESUME does **not** rebuild it, which this sentence claimed until M19's planning: the gateway
session id lives in the process that dies, so a restarted daemon identifies afresh and starts with empty
scrollback, refilled over REST as clients open channels. RESUME covers a dropped *connection*, inside the
server's thirty-second resume window, and nothing else. The one deliberate exception is a "last active voice
channel" breadcrumb, persisted so voice can auto-rejoin after a crash (§6): `state.json`'s `voice_call`
since M36, which exists only while a call is up or being joined again. **Read state is a separate,
durable concern**: `channel_read_states` (§2) is Postgres-backed and synced via its own gateway dispatch
event — a channel is marked read automatically when the client's viewport reaches the latest message,
debounced, so opening any client on any machine shows accurate unread state.

**Config file** (`~/.config/norite/config.toml`, TOML): covers theme, keybindings, notification filters,
pane-layout preferences — anything a user should freely hand-edit. On Linux **and macOS** the
directory is `$XDG_CONFIG_HOME/norite` when that is set and absolute and `~/.config/norite` otherwise
(`~/Library/Application Support` stays the *state* directory on macOS). On Windows it is always
`%APPDATA%\Norite`; `XDG_CONFIG_HOME` is not read there. The systemd
unit and the launchd agent both capture `XDG_CONFIG_HOME` at install, as the unit does the state home, so
the daemon and a shell resolve one file.

Keys are namespaced `[shared]`, `[tui]`, `[gui]`: cross-cutting settings live in `[shared]` and a client
section overrides them. There is deliberately **no `[cli]` section** — the scriptable command tree has
nothing to style, and the section that used to carry that name was really about chords and colours, which
belong to the TUI (§4a, ADR 0026). Chords are `[tui.keys]`. `contracts/client-config.toml` lists every key,
each marked portable or machine-local and with the milestone that gives it a consumer; a key with no
consumer yet is kept and acted on by nothing. **An unknown key is kept and warned about, never refused** —
the opposite of the instance config's rule, because an export from a newer client is read by an older one
and a writer must not delete what it does not understand. Invalid TOML leaves the last good configuration
in force. **No secret is ever a config key** (rule 8). The file is bounded at 64 KiB on read and on write,
a measured figure: the TOML decoder is quadratic in one table's keys, and at 1 MiB a file of short keys
took ten seconds a load.

**Comments survive a programmatic write because the write is a splice.** `pelletier/go-toml` v2 has no
document-editing mode — this section said it did until M21's planning read the library, and v2's
`Marshal` re-emits a document without its comments. v2's `unstable.Parser` gives each node
the byte range it was read from, so `norite config set` replaces exactly the value's bytes, inserts a
missing key at the end of its table, and parses the result again before writing. Everything outside the
edit is untouched by construction rather than by a serializer's good behaviour. The package's name is its
stability promise; the dependency is pinned, so a change arrives as a compile error on a chosen upgrade.

`norite config path|get|set|unset` expose the same file as a scriptable interface rather than a second
source of truth, and work with no daemon running. Every writer (CLI, TUI, GUI, daemon) goes through
`daemon/atomicfile` — temp file, fsync, rename, **and an fsync of the parent directory**, without which
the rename is not durable across a crash; Windows cannot fsync a directory and says so rather than
pretending parity — **plus `gofrs/flock`-based locking** around each read-modify-write cycle. The lock is
never the config itself, whose inode a rename replaces, and never beside it: it is in the state directory,
named for the config's path, because the config's directory roams on Windows and is often a link into a
repository. `atomicfile.Write` reports a failed directory flush as `ErrNotDurable`, distinct from a failed
write, since the file *was* replaced and a caller acting as though it was not deletes a finished config or
keeps presenting a rotated token. An editor takes no lock, so a
writer checks immediately before its rename that the file is still what it read, and reapplies if not:
the person's save is the edit that must not be lost. For this file the helper **follows a symlink to the
real file and keeps its mode**, because a config meant to be riced lives in somebody's dotfiles
repository, and a rename over the link would silently detach it. A file its owner made read-only is
refused rather than replaced, and a UTF-8 byte-order mark, which Windows editors add and TOML forbids, is
read past and kept.

**Hot reload**: the daemon watches with `fsnotify` (`daemon/internal/configwatch`): a directory, because
most editors save by rename, and both the link's directory and the real file's when the config is a link.
It sends attach clients a local `DAEMON_CONFIG_UPDATE` dispatch carrying an empty object. A dispatch the
daemon originates itself has a type beginning `DAEMON_`, which the gateway never uses, as the local ops
are numbered from 100; it is sent whoever is signed in, and nobody, since the file is the user's and not
the account's. A new dispatch type is not a change to any frame, and a client that predates it ignores
it, so it needs nothing of the socket's version rule. Each client reads the file again through
`daemon/config`. The daemon interprets nothing on a client's behalf;
a client attached to no daemon reads once at start.

A **second, daemon-owned state file** (`state.json` in the state directory, `0600`) holds anything
daemon-written-only: plugin capability grants + pinned `.wasm` hashes (§8), the voice-channel breadcrumb
(`voice_call`, M36, §6), and the same-machine config-toggle setting below — never hand-edited, never
included in export. The daemon is its only writer, and that is the compiler's to hold: reading is
`daemon/statefile`, which a client imports to learn which config file is its own with or without a daemon
running, and writing is `daemon/internal/statefile`, which nothing outside the daemon module can import.
The file is versioned, a newer format is refused rather than half-read, and a write puts back every field
it did not understand, so an older daemon does not drop what a newer one stored.

**Themes are files, and files are untrusted.** A theme lives at `~/.config/norite/themes/<name>.toml` and
is selected by name from `[tui]`; a few ship built in. The default maps the token roles onto the terminal's
own ANSI 0–15, so a user's existing palette is inherited rather than overridden, and `docs/design/tui/`'s
hex palette is a named theme they opt into. Sharing themes is the point of the format, which makes a theme
file text from a stranger on its way to a terminal: every string in one passes `termsafe` (rule 19), every
colour must parse or the theme fails to load as a whole rather than half-applying, and **a glyph override
must be exactly one cell wide** — a two-cell glyph shears every row it lands in, which is why `TOKENS.md`
bans emoji in the first place. A theme sets appearance only; it cannot bind keys, run commands, or reach
the network.

**Same-machine config toggle**: default off (all local clients share one `config.toml`, as above).
`norite config split` (and, from M82, the settings screen) lets the TUI and the GUI diverge into
`config.tui.toml` and `config.gui.toml` on one machine; flipping on copies the current shared file to both
as a starting point and leaves `config.toml` in place, unread. Flipping off (`unsplit`) reconciles onto one
shared file, and what "reconciles" means depends on the section:

- **`[tui]` and `[gui]` are each taken from their own client's file, as that file wrote them**: every
  assignment under the section at any depth, with its value's own bytes, so a number in a table, a nested
  table and a key from a newer Norite arrive like any other, and what the other file's copy held goes.
  Two shapes cannot be placed by a splice, a value spanning lines and a key under an array of tables, and
  each is named in the answer's `skipped` rather than dropped. Split
  starts both files as copies of `config.toml`, so the GUI's file holds a `[tui]` nobody has read since and
  the terminal's a `[gui]`: stale copies of how things stood. Merged without regard for whose section a
  key is in, the stale copy brought back a setting its owner had removed and overrode one its owner had
  changed whenever the other file happened to be newer.
- **`[shared]` is the one section both read, and there last-write-wins is per key, not per file**: a key
  only one file sets is kept, and where both set one the more recently written file's value stays, each
  such key listed in the answer.

The more recently written file's bytes are the starting point, comments included. Nothing is deleted:
both split files are kept beside it as `*.before-unsplit`, and so is `config.toml` as it stood when it
was replaced, which nobody had read since the split and somebody may have edited all the same. A second
unsplit numbers its copies (`.before-unsplit.2`) rather than overwrite the first's. A split file that is
not valid TOML refuses the unsplit with nothing changed, since a merge by key has no keys to take from it.
Files are written before the state in both directions, and the state before anything is moved aside, so
a daemon killed partway leaves the toggle where it was with every file a client reads in place.

**Other writers.** `norite config set` takes a lock on the file it writes; the toggle holds that lock on
every file it reads until the state says who reads what, and the command asks which file is its own
again once it holds the lock (`config.UpdateFor`), so a write that waited through a flip goes to the file
now read rather than into one just set aside. An editor takes no lock, so each file is read again after
the work is done and the work redone if somebody saved, four times at most.

The setting lives in the daemon state file, so both verbs are requests to the daemon over the attach
socket (first-party, OS-permission-protected, rule 16). **A request to the daemon itself reuses the
relay's request and response frames under a path prefix, `/@daemon/`**, so no frame changes: the daemon
answers it rather than relaying it, signed in or not, with status 200 and a body, or with its own error
(`conflict` when it understood and did not do it, `failed` when it could not) and never a status, which
is the instance's to give. The relay refuses the prefix as well and no REST route may be given it, both
held by tests. A daemon from before the prefix existed relays the path like any other; the command reads
whatever comes back as "restart the daemon". Before either, the command asks `GET /@daemon/config`
where the daemon keeps configs, and asks for nothing more when that is not the shell's own directory: a
service whose definition predates the captured `XDG_CONFIG_HOME` would otherwise split a directory no
client reads.

While split, `norite config get|set|unset|path|export|import` mean the terminal client's file, the
command tree being that client's sibling in one binary, and `--client gui` means the GUI's. A `[tui]` key
aimed at the GUI's file, or the reverse, is refused, an import leaves that section out and says so, and
the listing and the export leave it out too: nothing reads it, and that file's copy of it is how things
stood at the split. Anything outside `daemon/config` writes a setting by client (`SetFor`, `UnsetFor`,
`ImportFor`), never by path, and the lock a write takes is named for the directory as it really is, so
one config reached by two names is one lock. The daemon's watch covers all
three files, and a toggle that has moved is announced as `DAEMON_CONFIG_UPDATE` like any other change.

**Config export/import**: `norite config export` / `norite config import` — a portable file covering the
`config.toml` scope only (never the daemon state file, which is machine-local by nature), and within it
the keys the contract marks portable, for carrying preferences between separate daemons/machines. **An
imported file is text from a stranger.** It is bounded before it is parsed, its strings pass `termsafe`
(rule 19), it is shown and confirmed before anything is written, and it is refused, by name, if it sets a
machine-local key: a chord bound to a shell command or a plugin path, once those exist, would make an
import code execution by file. Import merges key-by-key, keeping the target's value for a key both set
unless `--overwrite` is passed. `--dry-run` shows the plan and writes nothing, and with no terminal and
no `--yes` nothing is written either. The export is written by `daemon/config`'s own encoder rather than
the TOML library's, which emits a bidi override or a C1 control raw: TOML permits that, and an export is
printed to a terminal. `norite config get`, `set` and `unset` exit 2 for a key or a value the caller got
wrong, and 1 for a file that is not valid TOML, which is the file's fault and not the command line's.

**Concurrency model**: the daemon leans on a deliberate family of Go concurrency patterns, not incidental
goroutine use — a bounded per-connection writer goroutine for each attach client; a single dedicated writer
goroutine + buffered channel serializing all E2E keystore SQLite writes (§7) so the WS event loop never
blocks on disk I/O; the daemon's main loop as a `select`-based multiplexer over the gateway WS, the IPC
listener, the voice-worker pipe, and `fsnotify` events; `context.Context`-based cancellation for each
plugin's per-invocation wall-clock timeout (§8). One shape throughout: isolate anything that can block or
run unboundedly behind a goroutine and a bounded channel.

**Protocol version compatibility**: the shared HELLO/IDENTIFY handshake (real gateway and local socket alike)
carries a semver field; MAJOR must match exactly, a defined MINOR-version-back window is tolerated. **While
MAJOR is 0, MINOR is the breaking component**: MAJOR and MINOR must match exactly, only PATCH may differ, and
a pre-release matches only the identical version string (ADR 0033; the full rule is in M20's roadmap
entry).

---

## 4. CLI — the scriptable command tree

A separate, performance-focused, fully scriptable client (Unix-style: one action, exit, pipeable
stdin/stdout), attaching to the shared daemon (§3). See [ADR 0009](adr/0009-cli-and-gui-client-architecture.md).

**This section is the command tree only.** The full-screen terminal client — panes, chords, screens — is
§4a, and is a client in its own right ([ADR 0026](adr/0026-tui-as-a-first-class-client.md)). They ship in
one binary and share one command tree: every verb here is invocable from the TUI's `M-x`, which is what
stops the two surfaces drifting apart. Where this document said "CLI" and meant the terminal UI, it now
says TUI; that conflation is why the roadmap once held six milestones of TUI capabilities and no milestone
that drew a screen.

**Command routing**: `urfave/cli` v3 — the argument parser and command tree (`norite instance init`,
`norite config get`, …), distinct from the Charm stack, which is only the interactive TUI layer. It carries
`--help` and shell completions for every command, and declares the global `--json` flag. This sentence
once put the machinery that renders it at M48; it arrived per command instead. `norite instance invite`
honoured it first (M10), and M20's verbs each return a typed result that one shared renderer prints as text
or JSON, each with its schema in `contracts/cli-json/`; a verb whose request returns no object prints an
acknowledgement naming what it did, as `instance invite revoke` already did. M48 extends that renderer to
the TUI's panes, and settles `norite daemon status` and `norite logout`, which until then ignore the flag.
The tree lives in `internal/cliapp`, not under `cmd/`, so it can be constructed and exercised in tests
without spawning a process; `cmd/app/main.go` owns process lifetime and exit codes and nothing else. A mistyped command exits
non-zero rather than printing help and succeeding, which `urfave/cli` does by default. *Where the choice was contested*: over
`spf13/cobra`, the heavier ecosystem default, for a lighter dependency and less per-command boilerplate
across what will become dozens of commands; nested subcommand groups, the one thing this CLI genuinely needs
from a router, work equally well in both.

**Structured output**: every data-printing command supports `--json`, schemas versioned in
`contracts/cli-json/` as a third source-of-truth contract alongside `openapi.yaml`/`gateway-events.schema.json`
— schema changes ship in the same commit as the code change causing them. JSON goes through one writer
(M20) that escapes, as `\uXXXX`, every rune `termsafe` would remove: `encoding/json` escapes the C0 controls
and leaves the C1 controls and the bidi overrides raw, so a listing printed to a terminal could drive it.
The escape is lossless, since a parser reads back the original rune, and inert on a terminal.

**Exit codes** (M20): 0 for success; 2 for a local usage error; 3 when the command cannot be carried out
here — no daemon running, not signed in, the instance unreachable; 4 when the instance refused the request
with a 4xx, a non-member's refusal included; and 1 for anything else. 2 and 4 print without the `norite: `
prefix that makes a message read like a crash, and they are kept apart so a script can tell its own mistake
from the instance's answer. `norite daemon status` keeps its own three (§3), which are its answer rather
than a failure. A command needing the daemon never starts it: one started from a shell is not the service,
and would hold the lock the service then fails to take.

**Instance setup wizard** (`norite instance init`): the self-hosted operator's first-run flow, living in the
`norite` CLI rather than the server binary so that creating the first admin account is a normal API call
from the client that already knows how to make one. That step landed at M10 as a **sibling command**,
`norite instance bootstrap`, rather than inside the wizard: when `init` finishes, the backend has not been
started and the schema has not been migrated, so there is nothing to create an account on, and holding an
administrator's password in memory across an unbounded wait is worse than a second command. The wizard
prints the ordered next steps instead (ADR 0029). Prompts are **plain
sequential stdin/stdout question-and-answer, not a full-screen TUI**: the wizard is a rare one-time flow
that has to work over SSH, inside `docker exec`, and in CI, and it must degrade to an error rather than a
hang when stdin is not a TTY. Two modes — a quick-start path that prompts only for what has no safe default,
and `--full`, which prompts for everything — plus a fully non-interactive flag form for scripted
provisioning. Quick-start asks only what has no safe default — how to reach Postgres, and whether
registration is open, which is a policy decision that shouldn't be made silently for a private instance —
then prints what it defaulted for everything else; `--full` asks about all of it. The database connection
is asked for in parts and assembled with `net/url` rather than typed as a whole DSN, because a password
containing `@`, `/`, or `:` has to be percent-encoded to survive in a URL and making an operator get that
right by hand is a trap.

**Instance config file** (settled at Milestone M2): **TOML**, at `/etc/norite/instance.toml`
(`%ProgramData%\Norite\instance.toml` on Windows). TOML for consistency with the CLI/TUI/GUI client config
above, and because the generated file is meant to be hand-edited afterwards — it ships as a commented
document explaining every setting it writes, which a struct marshal cannot produce. This is a *different
file* from `~/.config/norite/config.toml`: that one is per-user client preferences, this one configures a
server, which is typically run by a system account or inside a container.

Discovery order: the server's `-config` flag, then `NORITE_CONFIG_FILE`, then the conventional location. A
file named explicitly by the flag or the variable must exist — starting on defaults that look nothing like
what was asked for is worse than refusing; the conventional location is allowed to be absent.

**Precedence, highest first: environment variable, then this file, then the built-in default.** The
direction is load-bearing rather than arbitrary: the flagship injects `DATABASE_URL` from a Kubernetes
Secret (§12), and a config file baked into a container image must never be able to shadow it. It also
means every environment-variable-only deployment — docker-compose, Kubernetes — behaves exactly as it did
before the file existed. **The file is entirely optional**; no file at all is a fully supported setup.
Every key within it is optional too, and unknown keys are *rejected* at startup rather than ignored, so a
typo fails loudly instead of silently leaving a setting on its default.

The file holds the database password, and an S3 secret key when object storage is used, so the wizard
creates it `0600` and fails rather than producing one it cannot restrict to the owner. Because a validation
failure could name either vocabulary, an error on a file-configured instance names both the environment
variable and the file key (`NORITE_REGISTRATION_MODE ([registration].mode in /etc/norite/instance.toml)`).

`contracts/instance-config.toml` is the source-of-truth reference listing every key, on the same footing as
`openapi.yaml` and `gateway-events.schema.json`. It exists because the backend and the CLI are separate Go
modules that cannot import each other's types: the backend proves it loads that document, the CLI proves
the wizard writes only keys appearing in it, and between them the two sides cannot drift apart.


## 4a. TUI — the in-terminal client

The full-screen terminal client: a Discord-shaped layout (guild rail → channel list → message area →
member list) with tmux-like pane splitting, driven entirely by Emacs-style chorded keybindings. It is where
a person actually spends time, and it is the in-terminal form of the same application the native GUI (§5)
presents natively — not a different product sharing a backend.
[ADR 0026](adr/0026-tui-as-a-first-class-client.md) records why it is its own client rather than a mode of
§4.

**The screens are specified, not described here.** `docs/design/tui/` is normative: `SCREENS.md` (27
screens, stable ids `1a`…`7a`), `KEYMAP.md` (every chord), `TOKENS.md` (palette, glyphs, component
recipes), `README.md` (the grid, the responsive rules, and the corrections applied to the original
handoff). Milestones cite screen ids rather than restating them. `mockups.dc.html` is a visual reference
rendered as HTML — a simulation of a terminal, not a web app to ship, and not authoritative where it
disagrees with the markdown.

**Stack**: Bubble Tea (`tea.Model`) for the event loop, Lip Gloss for styling and layout, Bubbles for
reusable widgets, over the daemon's local socket. A custom pane/split engine rather than shelling out to a
real tmux, for identical cross-platform behavior including Windows. Tested with `teatest` (key-press
simulation, rendered-output assertions).

**Panes and windows**: a pane is any viewport, not just a conversation — `chat`, `log`, `shell` (a pty),
`peers` (file-transfer sessions, ADR 0016), `scratch`. Panes live in named windows shown in a tab bar. The
layout tree and per-pane scroll offsets belong to the **daemon** (ADR 0010), so detaching and reattaching
restores them; they are in-memory, so a daemon restart does not.

**Chrome is a function of pane count**, and this is the rule the engine is built around: one or two panes
may each be a *complete client* — own rail, own channel list, own member list, a different guild each —
while three or more draw chrome once for the window and hold content only. At three panes there is no
width left for per-pane columns, and pretending otherwise produces columns nobody can read. `C-x 1`
restores full chrome.

**`M-x` — one command tree, two front ends**: every verb in §4's tree is invocable from the TUI and renders
into a pane, with `--json` output syntax-coloured (`3e`). Plugin-registered commands appear alongside the
built-ins. Verbs that are interactive by construction — `norite instance init`, a sequential stdin
conversation that refuses to run without a TTY — run in a **pty pane**, so they get a real terminal and
there is no second implementation of any prompt flow.

**Keybindings**: Emacs-style chorded, two prefixes — `C-x` for panes and windows, `C-c` for app actions,
`M-x` for command mode, `M-1`…`M-9` to jump to a guild. An armed prefix is shown in the status bar; an
unknown chord is a status-bar error, never a modal. Bindings live in `[tui.keys]` (§3) and are
hot-reloaded. Plugins never bind chords ([ADR 0015](adr/0015-plugin-sandboxing.md) as extended by ADR
0026); binding a chord to a plugin's command is the user's own override.

**Security state is on screen and never overclaims**: `◈` verified E2E, `▲` unverified device, `○`
offline. `◈` appears on 1:1 DMs and nowhere else — E2E is `DM`-only (rule 13, ADR 0014), so a group DM
says it is encrypted by the instance and a whisper says it is delivered to a private recipient set and
stored like any other message. Search (`3c`) shows server hits and DM hits as separate labelled groups: the
instance holds DM ciphertext and cannot match against it, so that group is served by the daemon's own
**mandatory local FTS5 index** over its decrypted E2E message store, encrypted at rest under the keystore
master key (§7, ADR 0014). Everything else — guild channels, group DMs — is in-memory scrollback re-fetched
from the instance (ADR 0010); the local store exists for exactly the messages the server cannot search.

**Appearance is the user's** (§3, `[tui]`): the default theme maps the token roles onto the terminal's own
ANSI 0–15, so Norite inherits a palette somebody already tuned; `TOKENS.md`'s hex palette is a named theme
(`norite-dark`) they opt into. Palette, border style, density, timestamp format, author colours, the glyph
table and the column widths are all overridable; the information architecture is not.

**Below 120×40** the drop order is specified in `docs/design/tui/README.md` — member list, then channel
list, then side-by-side splitting is refused, then the rail collapses — because 80 columns is the
commonest terminal width and leaving that to the layout code is how it gets decided badly.

**Markdown rendering**: a small custom renderer implementing only the allow-listed subset (bold, italic,
code, links, mentions, custom-emoji shortcodes) — not Charm's `glamour`, to keep the trusted-rendering
surface as narrow as the security posture used for message content everywhere else.

**Terminal-escape sanitization** (`daemon/termsafe`, built at M7 in the cli module and moved at M19). A
blanket function over all untrusted text — usernames, message content, link-preview titles, plugin manifest
descriptions, webhook display names, the output of any tool the CLI shells out to. Specific to text bound
for a terminal, because a terminal acts on what it is printed and no other client does — it covers both
front ends in the cli binary, §4's command output as much as this section's screens, and the daemon's log,
which is read with `cat`. It lives in the daemon module because both need it and a copy would drift.

Its guarantee: *what a terminal displays, and the order it displays it in, is the printable characters that
were in the string.* Two classes break that and are removed — Unicode category `Cc` (C0, DEL, and C1, the
last on its own because a lone `0x9b` is CSI with no ESC in front of it), and the bidirectional embeddings,
overrides and isolates (`U+202A`–`U+202E`, `U+2066`–`U+2069`), which reorder what is printed. The three bidi
*marks* (`U+061C`, `U+200E`, `U+200F`) are kept: they only set the direction of neighbouring neutrals, and
they occur in ordinary Arabic and Hebrew.

Deliberately **not** covered: characters that are merely invisible (zero-width spaces, word joiners, tag
characters, soft hyphens) and confusable letters. They can deceive a reader but not about which visible
characters are present or where — and removing them by category is actively harmful, since the same `Cf`
category holds `U+0600` and `U+06DD` (written Arabic) and `U+200C`/`U+200D` (Persian and Indic joining,
composed emoji). Legibility is a rendering policy for the TUI's renderer, which has the font and width
rules; this filter is not the place. Escape sequences are likewise not *parsed*: removing the ESC leaves an
inert `[2K`, which is worse-looking and strictly safer than a parser that must be right about DCS, OSC, and
malformed input.

Each removed run becomes one `U+FFFD` rather than vanishing, so that two different strings cannot render as
one — an impostor's name is never displayed as the name it imitates — and so a reader can see something was
taken out. Invalid UTF-8 is replaced before anything examines runes, since a decoded `U+FFFD` looks
printable while the underlying byte is not.

Two forms: `Text` for a value printed inside a line, which removes newlines and tabs as well, because a
one-line value that can contain a newline can forge a whole line of output; and `Block` for text meant to
span lines, which keeps them.

It is applied where foreign text *enters* the program rather than at each place it later leaves — the API
client sanitizes a response as it decodes it, `daemonctl`'s `Runner` sanitizes what a subprocess printed —
so a value is safe wherever it subsequently goes, including a file it is stored in. Text read back out of a
file a person can edit is foreign again, and is sanitized at the print. `cmd/app` sanitizes every error on
its way to stderr as a backstop, so a command that forgets cannot put an escape sequence on a terminal.
Values that also *bound* something (an instance URL, which becomes a filename and a request target) are
**rejected** rather than sanitized: for those, silently altering the value is the worse failure, and asking
for it again costs nothing.

**Image rendering**: `BourgeoisBear/rasterm`-based capability detection (Kitty/iTerm2/Sixel), inline when
supported, filename/link fallback otherwise — the hook point for the "disable image loading" bandwidth
toggle (which does not suppress custom-emoji rendering).

**Logging**: the daemon's log is a file with `natefinch/lumberjack` rotation, and `norite logs tail` reads
it (M23): with no daemon running, into the newest backup, bounded and sanitized line by line since the file
is one a person can edit, and without holding it open between reads. The command tree and the terminal
client write no log of their own, and no milestone gives them one; if one does, it is a file, never stderr
(Bubble Tea owns the alternate screen buffer).

**Voice controls**: join/leave/mute/deafen on a chord, an active-speaker indicator, and two separate
actions (keybind each) for local-mute and report (§6). A call is *drawn* here, not merely announced: `4b`
is a one-row in-call strip above the composer that hides nothing, and `C-c V` promotes it to `4a` — speaker
tiles with level meters and the transport/processing/levels cards. "No visual call UI — it's a terminal"
was this section's earlier claim and was true only while there was no terminal application to draw one in;
the roadmap records M54 superseding it.

**Dev tools**: the `shell` pane above *is* the integrated shell — the user's own shell, the same trust
boundary a terminal emulator has, no extra sandboxing ([ADR 0017](adr/0017-local-automation-security.md)).
It is not a second feature scheduled separately. Code block copy/fold, local bot automation, shell piping
and local port forwarding, and link previews (GitHub-aware + generic) are the rest of the terminal-native
v1 scope.

---

## 5. Native GUI

Built with **Gio** (`gioui.org`) — immediate-mode, GPU-rendered, tight memory control, chosen over Fyne for
that control despite the lack of a built-in widget library. See
[ADR 0009](adr/0009-cli-and-gui-client-architecture.md).

**Message rendering**: a virtualized message list, the same allow-listed markdown renderer as the TUI
reimplemented for Gio's immediate-mode primitives, including emoji-shortcode resolution.

**Pane splitting**: native widget-based tiling, the same flexible pane-content model as the TUI (§3/§4a) —
independently implemented, never synced with the TUI's pane state by default.

**Information architecture**: the GUI mirrors the TUI (§4a) — same layout, same vocabulary, same screens
(`docs/design/tui/SCREENS.md`), presented natively: real scrollbars, pointer input, resizable splits,
native dialogs where the TUI uses a status-bar confirm. One application in two renderings, so a person
moving between them is not learning a second product. It does not inherit the terminal's constraints, only
its structure.

**Theming**: the shared theme spec (named roles: background/accent/danger/muted/etc.), mapped to Gio's
native rendering, defined once in config and shared with the TUI's ANSI mapping.

**Settings**: config read/write through `daemon/config`, the byte-range editor the TUI uses (§3), plus a voice
input/output device-selection tab.

**Voice UI**: participant list, mute/deafen controls, an active-speaker indicator (a highlight/ring around
whoever is transmitting), and separate local-mute and report actions — wired to the same voice-worker
control path the TUI uses.

**Accessibility** is an explicit, documented non-goal for v1 (ADR 0009) — Gio provides no OS-level
accessibility-API integration, and building it on an immediate-mode toolkit with no component tree is a real,
ongoing cost, not a footnote.

**Testing**: golden-image/screenshot comparison for the highest-value, most regression-prone surfaces
(message list, pane-split layout, voice UI states), rendered headlessly and compared pixel-for-pixel against
a reference image, with manual QA covering everything else.

**Integrated whiteboard**: GUI-only, solo local quick-drafting (no real-time multi-user sync) — explicitly
the lowest-priority item in the whole GUI milestone phase, built last.

---

## 6. Voice architecture

Voice is real, working audio calling on every client in v1, including the terminal ones. Video/screen-share is
deferred but architected now so it's additive later. See [ADR 0012](adr/0012-voice-in-v1.md).

**Media server**: a self-hosted, custom-built SFU on Pion (Go), not LiveKit, not a plain P2P mesh.

```go
// internal/voice/coordinator — the backend's seam, as built at M33: op 4's join for a gateway session,
// answered with VOICE_SERVER_UPDATE or VOICE_JOIN_REFUSED. Which SFU serves the call is decided here, one
// SFU per process until proximity routing; the guild comes off the channel row, never from the client.
type Voice interface { // as the gateway names it
    Join(ctx context.Context, userID snowflake.ID, sessionID, deviceID string, v gatewayproto.VoiceStateUpdate) (event string, payload any)
    Leave(ctx context.Context, userID snowflake.ID, sessionID string)
    Ended(userID snowflake.ID, sessionID string) // a dropped session's call
}

// internal/voice — the SFU's control interface (M26). A Go call on a self-hosted instance, where the SFU
// shares the backend's process; carried over mTLS to SFU pods on the flagship (M116). A room is a voice
// channel's id.
type Control interface {
    Provision(ctx context.Context, room, user, conn, issued snowflake.ID, offer string) (answer string, err error)
    Evict(ctx context.Context, room, user, cutoff snowflake.ID) error
    EvictConnection(ctx context.Context, conn snowflake.ID, reason string) error
    SetExclusion(ctx context.Context, room, receiver snowflake.ID, excluded []snowflake.ID) error
    CloseRoom(ctx context.Context, room, cutoff snowflake.ID) error
}
```

Admission is keyed by **connection**, not by user, so one user may hold two (a second machine; the GUI's
separate video connection). `Evict` carries a cutoff: a provision issued before it and delivered after it
is refused, which is M18's cutoff for a revocation racing a sign-in, applied to a kick racing a join.
`CloseRoom` carries one for a channel deleted while a join is in flight, and `EvictConnection` refuses
its connection's provision if that arrives after it. Since M33 `EvictConnection` takes a reason, which the
SFU sends the client on the data channel before it closes, so a kick or a lost right says so.
`SetExclusion` is a per-receiver set the server controls and the client cannot override (M70 decides
whether blocks fill it).

The track/participant model is kept codec/track-kind-agnostic (not hardcoded to one audio track per
participant) so adding video is additive — necessary but **not sufficient**: simulcast/SVC layer-switching
for poor-connection participants is real, separate engineering work, explicitly scoped into the video phase
rather than assumed free (§2/ADR 0012).

**Voice-worker subprocess**: `norite-voice`, spawned on-demand by the daemon via `os/exec` when joining a voice
channel, torn down on leaving (never a persistent idle process). Owns the entire audio session:
capture/encode/send, receive/decode/play, noise suppression, echo cancellation, AGC. The worker holds its own
direct WebRTC connection to the SFU — RTP audio never flows through the daemon, only control signaling, which
is what makes fault isolation real: a media-pipeline bug can only crash the worker. Settled at M28:
- **The protocol has two pipes of its own**, the 4-byte-length-prefix JSON framing of the attach socket,
  and `contracts/voice-worker.schema.json` is its contract. They are free (no socket, no port), and a
  closed pipe is itself the crash signal. They are not stdin and stdout: from M29 the worker links C
  libraries, and a `printf` in one would land mid-frame. Rerouting descriptor 1 afterwards does not move
  the C runtime's on Windows. `ExtraFiles` on Unix and `AdditionalInheritedHandles` on Windows pass the
  pipes. The worker's stdin is the null device, and its stdout and stderr are read into the daemon's
  log, each line bounded and sanitized.
- **The worker is the least trusted peer the daemon has** (§3's third tier), and the daemon bounds it as
  M19 bounds a hostile instance.
- **Its environment is an allow-list.** A daemon started by hand holds its shell's, tokens included.
  Descriptors need nothing: Go opens everything close-on-exec.
- **It exits when its control pipe closes**, which every way the daemon ends produces, crash and `exec`
  included. A worker left behind would hold the microphone.
- **On macOS it stays the daemon's direct child**, never started through a shell or `launchctl`: TCC
  charges its microphone use to its parent (ADR 0034).
- **A crash is a closed pipe the daemon did not ask for, or a non-zero exit.** The daemon logs it with the
  worker's last lines, and the call ends with that reason. Nothing else in the daemon notices.
- **It is part of the daemon's install**, never released alone. It is in the client archive beside
  `norite-daemon`, and the updater stages, smoke-runs and installs the three together. Since M33 the
  daemon signals over its own gateway connection; M26's harness is reached only by a build with the
  `norite_voiceharness` tag.

**Connection authentication** (settled by ADR 0023): **no bearer token participates in a voice connection.**
The voice-worker generates an ephemeral DTLS keypair and ICE credentials per call; its fingerprint travels up
through the daemon and over the already-authenticated gateway (op 4); the backend resolves `PermConnectVoice`
against fresh data and provisions the chosen SFU over internal mTLS; the DTLS handshake then mutually verifies
both fingerprints. `VoiceServerInfo` carries connection parameters, never a credential, with one exception
settled at M27: a TURN credential, which reaches the SFU's port and nothing else, and since M33 arrives with
the answer (see TURN below). A compromised SFU pod therefore holds nothing replayable, and the client verifies
the SFU's identity too — which a bearer token would not give. Revocation mid-call (ban, kick, lost permission)
is a **push** from the backend over the same control channel, not an expiry.

**Stream model**: streams are always per-sender and **never mixed** — the client mixes locally in the
voice-worker. The SFU forwards **tracks**, each of a kind, never "the participant's track": a connection
sends a bounded number of them, one audio track at M26, and video raises the bound (M105–M107). The client
**drives subscription** over the connection's data channel: pin a participant, drop one (local mute becomes
an unsubscribe that also saves bandwidth), or cap how many streams it accepts, which is what makes §4's
bandwidth toggle meaningful for voice. Speaker-based selective forwarding is the default
policy when no preference is expressed, not a fixed rule. Stream-to-participant mapping is signalled on the
data channel over pre-allocated transceiver slots, so joins and leaves cost a message rather than an SDP
renegotiation. This is what makes per-user volume, per-user jitter buffers and spatial audio possible.
A slot keeps one SSRC towards its receiver; when its sender changes, the SFU rewrites sequence numbers and
timestamps to stay continuous and puts the sender's source id in the packet's **CSRC**. The data channel
and the media are separate transports with no order between them, so the slot map says who a source id
is and the CSRC says which packets are theirs, exact to the packet. RTCP is terminated per hop, and header
extensions other than the audio level are stripped on forward. Since M36a the SFU writes two of its own on
everything it sends a receiver: a transport-wide number counted over all that receiver's slots, and
abs-send-time. They are what the receiver measures its downlink by. A gap in a slot's rewritten sequence
numbers is a loss on either hop, the speaker's uplink or the receiver's downlink, while a gap in the
transport-wide number is the downlink's alone, since a packet the uplink lost never reached the SFU to take
one. **Everyone in a room who speaks is heard** (rule 25): a room holds 20 connections and a receiver
receives on 19, everybody else, so the SFU always has a slot for every voice. A receiver whose downlink
cannot carry them says so as a budget (the data channel's `downlink`, M36a), and the SFU asks every sender in
the room for one ceiling, the least any receiver's budget leaves each voice it hears, never under 32 kbps,
with FEC for the most any receiver's own link loses (`send`). A slow link lowers the room's bitrate and
never a voice; the person's own cap (M34) is the one thing that makes them hear fewer. A subscription can
cap each kind of slot as well as all of them together (`caps`), which nothing sends for audio since M36a's
revision and M107's video may.

**Active speaker**: the RFC 6464 audio-level header extension, readable by the SFU without touching the
payload, drives both the indicator and selective forwarding. Levels are self-reported, so the SFU
cross-checks against observed packet flow — Opus DTX means a silent participant sends almost nothing.

**DSP pipeline, strict non-negotiable order**: **Mic Capture → AEC → RNNoise → AGC → Opus Encode**. RNNoise
before AEC would non-linearly distort the mic signal and break AEC's linear echo-correlation assumption,
producing a feedback loop instead of cancelling it. Opus runs in WebAssembly under wazero, in the worker:
libopus compiled to `wasm32-wasip1` and run with no host module and a memory cap, each decoder its own
instance. The worker is built without cgo, like every other binary
([ADR 0036](adr/0036-opus-in-webassembly.md), M29). RNNoise and WebRTC's Audio Processing Module (AEC3 for
echo cancellation, AGC2 — replacing `libspeexdsp`, ADR 0023) run in WebAssembly too, in one module with
nothing imported, an instance per call: the components are exported one by one and the order is the
worker's, in Go, since the APM's own chain has no place for RNNoise between its echo canceller and its gain
(ADR 0036 as amended, M30). The DSP runs on the sender's goroutine, fed what the speakers played through a
ring, and adds 28.9 ms; a failure drops it for the rest of the call rather than ending the call, because
the reference it reads is a stranger's audio. The worker is still the only place cgo is permitted anywhere
in the stack, and uses none. AEC3 rather
than speexdsp because the echo canceller is the single most audible determinant of call quality, and
double-talk handling is where the older component falls behind what users expect.

**Call quality**: Opus at **128 kbps** by default since M33, per-channel configurable from 16 to 224 kbps,
with in-band FEC and DTX enabled. 224 kbps is the most a 20 ms packet with its headers carries under the
SFU's 256 kbps per-track bound, measured on speech. The cost of the default is downstream: a full room of
twenty with everybody speaking is about 2.8 Mbps on the wire to each listener, which since M36a a slow
listener lowers for the whole room rather than for itself, to 32 kbps a voice at worst. The remaining determinant is geography: mouth-to-ear latency is dominated by the
network leg, so a user far from the SFU sees a less fluid
conversation that no codec or DSP work compensates for. The coordinator's join chooses which SFU
serves a session, so **proximity routing is a seam already in place**; v1 runs a single region deliberately.

**Adaptive bitrate** (M31): the SFU's transport-wide (TWCC) feedback drives the encoder's runtime bitrate and
the loss its FEC is sized for, audio-only, no simulcast. The feedback is per hop, since the SFU terminates RTCP,
so a sender adapts to its own uplink. The loop runs in the worker, in `voiceworker/internal/congestion`.
- **What it does:** it holds the queue on the uplink short, read from the feedback as each packet's arrival
  minus its departure. Loss is its second signal.
- **Why not pion's GCC:** M31 measured it and found it unusable for audio. Its loss half is clamped to a
  100 kbps floor, and its delay half lets a full queue stand.
- **The server's metrics observe it.** The Prometheus voice/SFU metrics (§15, M93) are the server's and
  cannot feed a client's encoder.

**TURN**: an embedded Go TURN server (`pion/turn`, also answering plain STUN), bundled into the backend —
self-hosters don't run a separate `coturn`. It exists for a network that refuses UDP to the SFU's port: a
client behind any NAT, symmetric included, reaches the SFU without it, because the SFU has an address the
client can reach and learns the client's from its check. So it is offered over **UDP, TCP and TLS**; TLS
takes a certificate from two files, read again when they change, and 443 is where it helps most, since a
network refusing UDP usually allows only 80 and 443 out (M27).
- **It relays to the SFU and nothing else.** Relay sockets are bound on the SFU's host and send to its
  media address alone, IP and port; TCP relaying (RFC 6062) is refused. pion/turn's own permission check
  asks of the peer's IP alone, so it is not the guard. A client names the SFU by an address it announced,
  public or one of its interfaces', and the relay sends to the media address whichever it named,
  answering as that address: a STUN response as the one its request went to.
- **Its credential is the TURN REST shape**, `expiry:user`, signed with a secret HKDF-derived from the
  instance signing key, and scoped to the account. Since M33 it arrives with the SFU's answer: the offer
  carries no candidate, since the ICE-lite SFU learns the client's addresses from its checks, and the worker
  gathers only once the answer has named the servers, so an unreachable TURN server no longer holds the
  offer back (8 s on M28's Windows pass). Clients are told TURN is at `public_base_url`'s host name. Its
  expiry is asked of an Allocate alone, so it lives ten minutes and the allocation as long as it is
  refreshed; an allocation the SFU sends nothing through for 30 seconds closes. What it grants is reach to
  the SFU's port, which anyone may send to already, and the SFU admits nothing it was not told to expect.
- **The SFU is ICE-lite**: it answers checks and never sends one, so no address an offer names is ever
  sent anything.

**Ports**: the SFU carries every connection on **one UDP port**, through Pion's ICE UDP mux (3479 by
default); TURN listens on one port over UDP and TCP (3478) and, with a certificate, one for TLS (5349, or
443 behind a layer-4 proxy). Relay sockets are on the host and need no forwarding. A machine behind a 1:1
NAT or a forwarding router announces its public address through `[voice] public_addresses`. One address
holds at most `relay_per_address` relays and TURN connections, 64 by default, raised for an organization
behind one NAT. With the SFU on every interface, the default, the relay serves both address families, on
`127.0.0.1` and `::1`, since a client reaching TURN over IPv6 asks for an IPv6 relay. All of it is `[voice]`, and none of it is bound unless `enabled` is set (M27).

**Voice deployment opt-out**: TURN/SFU need a reachable public IP and forwarded UDP ports — a real burden
many home self-hosters can't satisfy. An Instance Admin can disable voice entirely (`[voice] enabled`, asked by
`norite instance init`); the SFU/TURN never start, and every gateway connection's HELLO says so (`features`
without `"voice"`), so a client knows before it joins. A voice channel holds its own text (M37), and on such an
instance it degrades to that text: kept and creatable, listed but drawn disabled, its call unjoinable and its
messages as before. That reverses "never grayed out" for channels alone. Every other voice element (the call
strip and view, the voice chords, the rail's `♪`, the help's VOICE group) is hidden entirely in TUI/GUI, never
grayed out. The command tree stays the same on every instance, so a scripted `norite voice join` is refused
with the reason, exit 4, rather than being an unknown command. M66's matchmaking pair loses its voice half the
same way (`guilds.MatchmakingHasVoice`).

**No call recording, ever** — a permanent non-goal. Public-matchmaking voice abuse therefore has no recorded
evidence; both TUI and GUI mitigate this with a real-time **active-speaker indicator** (a highlight/ring
around whoever is transmitting) plus two **separate** actions (each its own keybind/click) — local-mute
(silences a participant for this user alone) and report.

**Mic permission and global hotkey**, settled by M25
([ADR 0034](adr/0034-mic-permission-and-global-hotkey.md)):
- **The worker opens the microphone itself, and no attach client ever does.**
  - Linux has no per-program gate, but no device before the account logs in at the machine.
  - Windows names the worker's exe in its one device-wide switch.
  - macOS charges the worker's use to the daemon, its parent, so the prompt reads "norite-daemon" and comes
    again after each new daemon build while releases are ad-hoc signed.
  - The worker reports the outcome and the daemon carries it as call state; the clients explain it.
- **The call's devices are call state** (M32). The worker reports the microphone and the speakers on each
  change, in its own frame (`OpDevices`): opening, open, asking, refused, no device, no session or failed,
  with a reason. The daemon keeps them in `VoiceStatus`, and the client words each for its OS, naming the
  setting that gives the microphone back.
  - **A device is open at its first frame**, and one silent for 2 s has failed, open again if it resumes.
    Silence is reported and never ends a call: a Bluetooth headset changing profile is silent for that long.
  - **One device failing leaves the call up; both failing as it starts end it**, on what the backends
    answered, the microphone's outcome in the reason. Each device's first answer counts within 10 s of its
    open returning, and an open that fails, or macOS's refusal, whenever it comes. After the start nothing
    the devices do ends the call: a session ending mid-call moves both streams to the stand-in, and the next
    login moves them back.
  - **On Linux nothing refuses.** With the account not logged in at a seat, PulseAudio says yes and moves
    the streams to `auto_null`, which records zeros. The worker asks, once a second while a call lasts,
    where its own stream went, and on the stand-in asks logind over the system bus why: no session, or no
    device.
  - **A join answers once the microphone is past opening**, at most 3 s after the call is up, and on macOS
    while the question is on the screen rather than after the person answers it.
- **Voice-activity detection is the default input mode.** Push-to-talk is registered by the daemon (never
  an attach client, so several attached clients cannot double-register), in pure Go per OS:
  - `RegisterHotKey` on Windows;
  - the `GlobalShortcuts` portal on Wayland, and a root-window grab on X11;
  - Carbon's `RegisterEventHotKey` on macOS, which needs no permission.

  It is held only during a call, and only once a session exists. `golang.design/x/hotkey`, named here until
  M25, needs cgo the daemon does not have.

  Both are one gate in the worker, on what is sent (M35). By voice it reads RNNoise's probability: open at
  0.5, kept open down to 0.3, shut 300 ms after the last frame that kept it, the two frames before an
  opening sent ahead of it, and a chain's first four frames, RNNoise warming up, ignored. With no chain to
  judge it is open. By push-to-talk the daemon tells it when the key goes down and up, and it stays open
  200 ms after. A shut gate encodes nothing, which is also what stops AEC3's residue being sent while
  somebody else speaks (M31). The mode and the key are `voice.input_mode` and `voice.push_to_talk_key`,
  carried in the join and changed by `norite voice mode`.

**Auto-rejoin**: on daemon crash/restart mid-call, the daemon respawns the worker and rejoins using the
persisted "last active voice channel" breadcrumb (§3) — the one exception to otherwise-ephemeral daemon
state. The client auto-update mechanism (§11) defers applying an update while a voice session is active, so
it never forces a mid-call daemon restart. As built at M36 (`daemon/internal/voiceworker/rejoin.go`):
- **Four losses are rejoined, and nothing else**: the daemon gone (at its next start), the worker crashed
  (at once), the call's connection lost (at once: ICE gave up, or the SFU closed it saying nothing, which the
  worker's ended frame says as `lost`), and the gateway session lost under a call still up (once a new one is
  live, which the gateway client reports after READY marks the connection live). The SFU says why whenever
  the instance chose an end, and says nothing when a session ends or the instance stops, so a network cut
  and an instance's restart are both rejoined. The person's leave, the sign-in's end, a refused join, a call
  lost before it was up, and every end the instance or the worker gave a reason for are not undone.
- **The breadcrumb is the call as it was**: instance, account, channel, the processing and the input, and
  the person's switches (M34), so a muted caller rejoins muted. It names its instance and account, and a
  daemon signed in to another discards it. It holds no credential. One goroutine writes it, latest state
  only, while the call is up, its stamp every 15 s. Read back it is foreign and decoded strictly, every field
  held as a join request is; one that fails is discarded whole.
- **A rejoin opens the microphone unasked, so it is bounded twice**: nothing past 60 s since the call was
  last known up, on the wall clock, which a suspend does not stop; and three attempts, each counted on disk
  before it is made, so a rejoin that crashes the daemon stops. A rejoin is an ordinary op 4 join, authorized
  afresh, and an instance's refusal for good gives up at once.
- **The person wins**: a join or a leave cancels a pending rejoin, and `VoiceStatus.rejoin` says one is under
  way, or has happened, until then.
- **Restarts differ by OS**: systemd restarts a crashed daemon after 5 s, and launchd at once, or 30 s after
  a start that crashed sooner (`ThrottleInterval`). The Windows logon task never does, since conhost exits 0
  whatever the daemon did (M23), so there the rejoin follows only a start within the minute.

**Video/screen-share (deferred, seamed now)**: owned directly by the GUI/web client — a second, separate
WebRTC connection to the SFU, never through the daemon. The voice-join payload carries `supports_video: bool`
from day one (terminal clients always `false`).

---

## 7. BYOK end-to-end encryption

Opt-in, restricted to the `DM` channel type only. See [ADR 0014](adr/0014-e2e-encryption.md) for full
reasoning including the pairwise-scaling limitation and the compounding-risk framing.

**Cryptographic base**: `go.mau.fi/libsignal`, a mature pure-Go Signal-protocol port. It is GPL-3.0, and
under `AGPL-3.0-or-later` that is **settled, not a gate**: GPL-3.0 §13 permits combining a GPL-3.0 work with
an AGPL-3.0 work into a single conveyable work (ADR 0032). Two constraints persist. It depends on the
dependency being GPL **version 3** — `GPL-2.0-only` would not qualify. And **libsignal is imported only from
`daemon/`**: a transitive path into `backend/` would silently end the backend's relicensability, which is a
licensing constraint on top of the architectural one.

**Key boundary — the daemon holds the keys**: the daemon owns the E2E keystore/ratchet state end to end and
performs all decryption itself; CLI/TUI/GUI receive plaintext over the already-trusted local IPC socket (§3),
same as every other event. They never independently hold key material.

**Keystore**: `modernc.org/sqlite` (pure Go), master key in the OS keychain, surviving daemon restarts. All
writes route through one dedicated writer goroutine + buffered channel (§3's "Concurrency model") so a burst
of concurrent incoming encrypted messages never produces a `database is locked` error or blocks the WS event
loop. A **mandatory** local FTS5 search index sits on this same keystore, over the decrypted message store,
encrypted at rest via the keystore master key — E2E DMs lose server-side search (below), so this is not
optional.

**Device linking**: a fully custom flow (no off-the-shelf equivalent — a second real piece of custom crypto
protocol) where the primary device authorizes a new device. Verification is text/code-based safety numbers
read out of band, never a camera or a QR code — screen `6a` in the terminal, mirrored by the GUI.
**No history-transfer mechanism exists** — a newly linked device sees only messages sent after linking,
matching the permanent-loss framing below.

**External cryptographic security review — hard release gate**: a build/instance-level flag keeps E2E
unavailable to any account beyond the developer's own test accounts until a real external audit of the
library integration and the device-linking protocol passes. Property-based/fuzz testing (`go test -fuzz`) is
a cheap complementary layer, never a substitute.

**No key-loss backup, permanent, by design**: losing a device means permanent loss of that device's history —
keys never leave the device, no server-side or passphrase-backup escrow.

**Feature tradeoffs**: E2E-encrypted DMs are excluded, full stop, from any server-side capability that reads
message content — search, moderation visibility, audit-diffing, edit-history, link-preview generation,
account export (`CLAUDE.md` rule 13). Whispers are explicitly excluded from E2E scope entirely, so the
Instance Admin break-glass path (ADR 0013) always has plaintext to fall back on.

**Account export**: the daemon performs its own local decrypt-and-export step, producing a standalone
`local_e2e_export.zip` presented alongside — never merged into — the server-side export (§2).

**Device revocation**: revoking a device's session (§2's revoke-all-sessions primitive) also revokes its E2E
device-link trust in the same action.

---

## 8. Client-side plugins

Sandboxed via WASM using `wazero` (pure Go, no cgo), running inside the daemon (one host, available to every
attach client). See [ADR 0015](adr/0015-plugin-sandboxing.md), extended by
[ADR 0026](adr/0026-tui-as-a-first-class-client.md): a plugin registers **`M-x` commands, never
keybindings** — binding a chord to a plugin's command is the user's own override, so no plugin can take a
binding from them or phish for whatever is typed after a prefix it claimed.

**Headless by design**: the host-function API surface is slash-commands, text-parsing, and data/message
reads only — no UI-injection capability, no IPC bridge for painting native TUI/GUI elements. A plugin affects
what the user sees only through the data/text an already-capability-gated host function returns.

**Distribution**: local files only in v1 (drop a `.wasm` in a plugins folder) — no registry/marketplace.
TinyGo is the recommended (not required) authoring toolchain. **A third-party `.wasm` communicating only
across the declared capability ABI is a separate work, not a derivative of the daemon**, and may carry
whatever license its author chooses. Saying so costs nothing and is the difference between an ecosystem and
an unanswered question — a plugin author who cannot find an answer writes no plugin (ADR 0032).

**Capability manifest + hash-pinning**: each plugin ships `manifest.toml` declaring needed capabilities; the
daemon requires explicit first-load approval (browser-extension-style). Approval also pins a SHA-256 hash of
the `.wasm` file, stored alongside the grant in the daemon's state file (§3); every later load re-verifies
against that hash, halting and re-prompting on mismatch — so a file swapped on disk after approval can never
silently run under the stale grant.

**Resource limits**: enforced CPU (instruction-count/timeout) and memory quotas per instance, plus a separate
per-invocation wall-clock timeout (catches a plugin that hangs on a slow network call without ever tripping
the CPU quota). `wazero`'s instruction-metering imposes a real baseline host-CPU cost; a dedicated milestone
benchmarks this against real plugin workloads, falling back to memory quotas + the wall-clock timeout as the
primary mechanism if metering costs more than what it measures.

---

## 9. The (later) web client

The originally-planned React SPA design is kept, demoted to the third, lowest-priority client, built only
after the terminal clients and the GUI exist (Phase O). See
[ADR 0009](adr/0009-cli-and-gui-client-architecture.md).

**Stack**: React 18 + TypeScript (strict) + Vite, React Router v7, Tailwind + shadcn/ui, TanStack Query,
Zustand (gateway-fed real-time stores), Zod (validates every gateway payload + form input), react-hook-form,
`@tanstack/react-virtual`, pnpm, Vitest + Playwright.

**Auth**: its own BFF-style httpOnly-cookie exchange layer in front of the same token API the
CLI/TUI/GUI/daemon use (§2) — the web client never holds a raw Bearer token in JS. See
[ADR 0002](adr/0002-cookie-based-auth.md) (still-correct historical rationale) and
[ADR 0011](adr/0011-token-based-client-auth.md) (current design). `openapi.yaml`/`gateway-events.schema.json`
are sanity-checked against real browser constraints (CORS, chattiness, BFF-compatibility) on an ongoing
basis, starting the moment each contract becomes load-bearing — not deferred until Phase O.

**State layers**: the same three-layer split as the original design (TanStack Query server cache, Zustand
gateway-fed real-time stores with one dispatcher routing DISPATCH frames, local/component UI state).

**Pane splitting**: CSS grid/flex-based resizable panes, `localStorage`-based layout persistence — the web
client's own independent implementation of the same pane-content model the TUI/GUI use, never synced with
either by default (the manual `norite config export`/`import` path, §3, is how a user manually carries
preferences across clients).

**E2E export**: the browser-side decrypt-and-export equivalent of §7's daemon-performed step.

**Testing**: Vitest + React Testing Library + MSW + WS mocks, `tsc --noEmit` strict, ESLint + Prettier,
Playwright E2E against the real docker-compose stack.

---

## 10. Contracts & Dev Workflow

- `contracts/openapi.yaml` — REST source of truth. `oapi-codegen` generates Go server-side request/response
  types and routing scaffolding directly from it, starting at the milestone that first wires up guild/channel
  CRUD — a spec change not reflected in code fails to compile rather than silently drifting.
- `contracts/gateway-events.schema.json` — WS event source of truth, hand-maintained, mirrored by
  frontend/daemon-side Zod schemas.
- `contracts/cli-json/` — CLI `--json` output schemas, the third versioned contract artifact, same
  same-commit-with-the-code-change rule as the other two.
- `docker/docker-compose.yml`: Postgres, Redis (present from the start so the Redis-backed swap can be
  exercised later without a compose change), backend (hot-reload via `air`).
- `justfile`: `just dev`, `just test`, `just lint`, `just build`, `just db-migrate`, `just security-scan`
  (`govulncheck` + `pnpm audit` + `Trivy` once Dockerfiles exist).
- CI: `lint`, `test`, `codegen`, `security` and `build`, each a per-module matrix where that makes sense.
  The `security` job runs `govulncheck` against every module on every push and PR — the same command
  `just security-scan` runs locally, so the two cannot disagree — and gains `pnpm audit` and `Trivy` image
  scanning when `frontend/` and the Dockerfiles exist. No path filters: they would be worth adding once a
  frontend job exists that a backend-only change should not trigger, and adding them before that would
  only risk skipping a job that should have run.

---

## 11. Business posture, platform scope, and operations

**Licensing and commercial model**: `AGPL-3.0-or-later`. Rights are granted publicly by the license text,
to everyone, so self-hosting is free and unrestricted and there is nothing to sell a self-hoster. Two
independent deployments — the flagship the author operates and self-hosted instances — and **both are
first-class**: the same code, the same quality bar, the same support commitment. The roadmap's asymmetry
(Phase P spends twelve milestones, M112–M123, on the flagship's Kubernetes track, against M96 plus the
bare-metal/systemd documentation for self-hosting) reflects **deployment complexity, not importance** — the
flagship is the one deployment that needs real horizontal scale and HA
([ADR 0021](adr/0021-flagship-kubernetes-deployment.md)).

What is commercially available needs no license grant at all: flagship per-user subscription perks via the
`user_entitlements` seam, paid support, hosting and managed instances. No shared multi-tenancy, no public
license text to draft or maintain — AGPL-3.0 is a standard text needing no bespoke review. See
[ADR 0032](adr/0032-agpl-license.md).

**The signed self-hosted license file survives as an inert seam**, not as a mechanism that grants anything:
an offline, Ed25519-signed JWT-like structure whose claims are `license_id`, `issued_to`, and an
`entitlements` blob, with no expiry claim, verified locally with a compiled-in public key so an instance
never phones home; for v1 the entitlements blob would be a simple binary unlock
(`{licensed: bool, license_key: string}`-shape), richer per-feature entitlements being the reason it is a
blob rather than a boolean. It is kept unbuilt rather than deleted — the treatment
[ADR 0006](adr/0006-voice-deferred-with-seams.md) gave the voice seams, and for the same reason: an unbuilt
seam costs nothing, a removed one costs a redesign. Anyone may patch it out and redistribute, by design.

**AGPL §13 obliges the flagship to offer its Corresponding Source to network users**, corresponding to the
*running* revision. `GET /api/v1/meta` serves it: the SPDX identifier, the source URL, and the revision the
binary was built from. Unauthenticated by obligation rather than convenience — §13 owes the offer to
whoever has *not* signed in — which is why it cannot live under `/instance`, a group whose defining
property is having no unauthenticated route.

The two fields fail in opposite directions, so they come from opposite places. **The revision is stamped in
at link time** (`-ldflags -X …/internal/meta.Revision`), because it must describe the binary that is
running and anything an operator can type can disagree with the code; an unstamped development build
reports `unknown` rather than a plausible-looking placeholder. **The source URL is configuration**
(`[source].url`, `NORITE_SOURCE_URL`), because §13 obliges an operator who *modified* Norite to offer their
users *their* source — an instance running a patched build while advertising this repository is making an
offer it cannot honour. The default is correct only for an unmodified build, and nothing can detect the
difference automatically, so it is stated in the contract file, `.env.example` and the wizard's template.

The operational consequence for the flagship is that it deploys only revisions that exist in the public
repository; configuration and secrets are not source and are not covered.

**The clients' notice is a different obligation, and takes its source from the build, not the
instance.** `norite about` (M20a) and `6d` display AGPL §5(d)'s Appropriate Legal Notices for the *client*
binary, which connects to any instance and may be built by somebody who runs none. So its version,
revision and source URL are stamped into the client at link time, the source URL defaulting to this
repository and overridden by a fork's own build; an unstamped build reads its revision from the module's
VCS information, or says `unknown`. The instance's `/meta` above is printed beside it, labelled as the
instance's §13 offer, because the two can differ and both are true.

**Federation and mobile**: both explicit non-goals for v1 — each instance is an island, no dedicated mobile
client planned. See [ADR 0019](adr/0019-platform-scope-and-commercial-model.md).

**Rate limiting**: `ulule/limiter` is the base REST/gateway rate-limiting library from the foundational
backend milestone onward — in-memory store self-hosted, Redis-backed for the flagship (§12). **All**
IP-based limiting groups IPv6 traffic by `/64` subnet, not exact address, globally — not scoped to any one
feature.

**Database connection management**: `pgx` pool sizing per backend replica is kept intentionally small and
documented; PgBouncer is recommended once a self-hoster's instance/device count outgrows a small direct pool.

**Data retention**: a configurable pruning seam for `audit_log_entries`/`instance_audit_log` only, default
**disabled** — message history and reports stay permanent by design, never covered by this seam.

**Auto-update, code signing, ACME, SMTP, telemetry**: see
[ADR 0020](adr/0020-operations.md) for the full design — Sigstore/cosign release signing (distinct from the
license file's own Ed25519-JWT scheme), anti-downgrade/fail-closed/rollback-on-crash-loop hardening,
backend/server updates staying manual, `certmagic`-based automatic HTTPS (deployment-time opt-out),
async/opt-out SMTP, and opt-in-crash-reports-only telemetry to a self-operated endpoint.

---

## 12. Flagship instance Kubernetes deployment architecture

See [ADR 0021](adr/0021-flagship-kubernetes-deployment.md) for full reasoning. Summary:

- **API/Gateway pods**: standard `Deployment`, multiple replicas behind Ingress — possible because Redis
  pub/sub fan-out (§2) lets gateway events cross replicas.
- **TURN/SFU pods**: separate, `hostNetwork: true`, own "privileged" Pod-Security-Standard namespace,
  isolated from the "restricted" namespace everything else runs in.
- **Stateful dependencies**: self-managed in-cluster operators — CloudNativePG (Postgres, backed up to CSI
  volume snapshots rather than an object store), a Valkey Helm chart (BSD; see M114 for why not Redis), and
  an S3-compatible object store for
  attachments — not managed cloud services. The object store is deliberately unnamed: MinIO was the
  original choice and its community edition is archived, so M115 picks again. `minio-go` stays, being the
  client SDK rather than the server.
- **TLS**: `cert-manager` + Ingress, not the backend's built-in `certmagic` (every replica racing to manage
  one cert would fail).
- **Rate limiting**: `ulule/limiter`'s Redis-backed store specifically here, so replica count can't multiply
  an intended limit.
- **Migrations**: a Helm `pre-upgrade` Job hook — same `golang-migrate` tooling as self-hosted (§2), Job
  trigger instead of auto-run-on-startup.
- **Graceful rollout**: the gateway's `Reconnect` op-code via a `preStop` hook, **staggered** across
  `terminationGracePeriodSeconds` with client-side randomized exponential backoff — avoids a thundering herd
  against the remaining replicas' auth/DB layer.
- **Deployment**: Helm charts, CI-triggered `helm upgrade`, not GitOps (not yet justified by scale).
- Doubles as the reference "how to run this at real scale" pattern for advanced self-hosters.

---

## 13. Milestone roadmap

**The roadmap lives in [`roadmap.md`](roadmap.md)** — `M0` through `M125`, phase-grouped, each with its
scope, dependencies, and a checkable "done when" condition.

It is deliberately not restated here. It used to exist in two places, which meant every milestone change
needed two edits and the two copies could disagree; `roadmap.md` is now the single source of truth for
milestone numbering and scope.

Two properties of it are worth knowing without opening the file: Phase P (the flagship Kubernetes
deployment, `M112`–`M123`) is an explicitly **parallel** track that can start once core messaging and voice
are usable, rather than following the feature phases; and `M124`/`M125` sit at the numeric end but belong
logically much earlier, each annotated with where.

Completion status is tracked in `CLAUDE.md` and `README.md`, not in the roadmap.

Versions are cut from it under Semantic Versioning ([ADR 0033](adr/0033-semver-release-progression.md)):
- `v0.1.0-alpha` when `M20a` is done;
- a MINOR version at the end of each sequential feature phase from D onward;
- `0.x` until every milestone is done, then a release-candidate stage, then `v1.0.0`.

Phase P and `M124`/`M125` move no version.

---

## 14. Security (deep dive)

**Threat model summary**: a multi-tenant system exposed to the public internet, handling user-generated
content, third-party OAuth, credential/key material (auth tokens, E2E keys), and — new in this design — a
local-machine daemon holding real secrets and two distinct local IPC trust tiers. Main threat classes: authz
bypass, injection, session/token/key theft, SSRF, terminal-escape injection (terminal-only), abuse/DoS, and
E2E key-boundary violations.

1. **Injection**: unchanged from the original design — 100% parameterized SQL via `sqlc`, validated request
   bodies, unknown-field rejection.

2. **AuthZ, not just AuthN**: unchanged core rule — every mutating handler resolves `roles.Resolve` (or an
   explicit hierarchy/Instance-Admin check) before the write, using freshly-loaded data for the specific
   guild/channel in the request path; every guild-scoped **administrative** mutation writes an audit log
   entry in the same transaction; every Instance Admin action writes to `instance_audit_log` in the same
   transaction. "Administrative" is `CLAUDE.md` rule 2's word and carries its definition: configuration
   changes and authority exercised over another member, which is every verb in `guilds.AuditActions()`.
   Message content is outside it by decision at M15, with per-guild opt-in recording at M16b.

3. **Token-scope model**: Bearer access tokens (15 min), `device_id`-scoped refresh-token families, scoped
   `api_tokens`. **The daemon is the sole holder of its account's credential material** — access/refresh
   tokens and, once E2E ships, the E2E keystore — never an attach client independently.

4. **Two-tier local IPC trust model**: the daemon↔CLI/TUI/GUI Unix socket (OS-permission-protected, first-party)
   vs. the local bot-automation TCP port (secret-protected, external scripts) — never treated as
   interchangeable; any new local IPC surface must state its trust tier explicitly. A third since M28, the
   voice-worker's inherited pipes, reachable by no other process and trusted least, since the worker
   decodes strangers' audio (§3).

5. **XSS / terminal-escape injection**: web/GUI message content renders through the allow-listed markdown
   subset, never raw HTML. The terminal clients have an additional risk: untrusted text (usernames, messages,
   link-preview titles, plugin manifest descriptions, webhook display names) must pass through the
   terminal-safe sanitization function before reaching terminal output, or a malicious ANSI escape sequence
   could manipulate the user's terminal.

6. **CSRF/CSWSH**: not applicable to the CLI/TUI/GUI/daemon token-authenticated surface (no ambient browser
   credential). Returns, scoped to the future web SPA's BFF cookie layer only, when that client is built.

7. **WASM plugin sandbox boundary**: `wazero`, no raw filesystem/network/syscall access unless explicitly
   granted; capability manifest + first-load approval + SHA-256 hash-pinning (re-verified on every load, so a
   file swapped on disk after approval can't silently run under a stale grant); enforced CPU/memory quotas
   plus a per-invocation wall-clock timeout — no plugin path is exempt.

8. **E2E threat model**: the daemon holds all key material; E2E is `DM`-channel-type-only, text-only, never
   `GROUP_DM`/guild channels/whispers/voice. `go.mau.fi/libsignal` is GPL-3.0 and usable under
   `AGPL-3.0-or-later` (ADR 0032); the standing constraint is that it is imported only from `daemon/`, never
   transitively into `backend/`. A hard release-gate flag keeps E2E disabled beyond the developer's own
   test accounts until the external audit (covering the library integration and the fully-custom
   device-linking protocol) passes. Device revocation cuts E2E device-link trust in the same action as
   session revocation.

9. **P2P opt-in/IP-exposure disclosure**: file transfer is explicit opt-in per transfer, enforced as a real
   three-way handshake (Intent → Accept → only then SDP/ICE) so an IP address is never exposed before
   consent.

10. **Ban/deletion session-revocation mechanism**: force-closes live connections and revokes refresh/scoped
    tokens immediately (DB-backed); an already-issued short-lived access token simply can't be renewed and
    expires naturally within its short window — this keeps the stateless-JWT performance design intact
    rather than adding a revocation check to every request.

11. **`/metrics` endpoint**: requires an Instance Admin token or is localhost-only bound; metric labels stay
    aggregate-only (no per-guild/per-channel identifiers) — avoids both information disclosure and unbounded
    label-cardinality growth.

12. **SSRF protection** (link previews, and any future user-supplied-URL fetch): a custom `DialContext`
    rejects private/loopback/link-local resolved IPs, checked at actual connect time (not string-matching the
    URL, since DNS rebinding can shift the resolved IP between check and connection), with a strict request
    timeout and a response-size cap. The link-local rule is what closes the cloud
    instance-metadata endpoint (`169.254.169.254`), the highest-value SSRF target on any hosted deployment.

13. **Block-enforcement checkpoints**: server-side at gateway DISPATCH fan-out time (a cached per-connection
    block-set, invalidated immediately on block/unblock) — never a client-side-only filter, both to avoid
    shipping blocked content over the wire and to prevent a modified client from ignoring the filter.

14. **Password-reset and reports anti-abuse**: always-identical response regardless of email existence
    (anti-enumeration), rate-limited; report filing rate-limited per user with reporter-history triage.

15. **OAuth loopback design**: the callback returns the one-time exchange code to a listener the client
    named, validated by host — `http` on a loopback IP literal with an explicit port, no userinfo, query or
    fragment, any port. `localhost` is refused because a name resolves through `/etc/hosts` and DNS and an
    IP literal resolves through nobody (RFC 8252 §8.3). The fixed primary port and fallback list are the
    CLI's own convention; what is registered with the providers is the instance's callback. See ADR 0027,
    which also records why an exchange code may travel in a loopback URL where a token pair may not.

16. **Auto-update hardening**: Sigstore/cosign signature verification via self-contained offline-verifiable
    bundles, anti-downgrade protection, fail-closed on verify failure, auto-rollback on repeated crash-loop —
    deliberately distinct from the license file's own Ed25519-JWT scheme (ADR 0020).

17. **File uploads**: unchanged from the original design — server-side content-type sniffing, randomized
    storage keys, separate origin with no ambient credentials, plus a stricter validation path for custom
    emoji specifically (resolution cap, format allow-list, decompression-bomb guard — emoji render
    automatically and repeatedly for every viewer, unlike a regular attachment opened deliberately).

18. **Rate limiting & abuse prevention**: `ulule/limiter`, `/64` IPv6-subnet grouping globally (not scoped to
    one feature), stricter limits on `/auth/*`, per-webhook rate limiting independent of the creating user's
    own limit. The client address the limiter groups on is decided once, in the router: `X-Forwarded-For`
    is honored only when explicitly configured, and is read from the right-hand end (the entry a trusted
    proxy appended) rather than the leftmost, client-supplied one. **Known gap, closed at `M122`**: the
    backend does not yet verify that the immediate peer *is* a trusted proxy, which matters only on
    Kubernetes, where a pod can reach the API Service without passing the Ingress.

19. **Dependency & supply-chain hygiene**: `govulncheck`/`pnpm audit`/`Trivy` in CI on every PR.

20. **Testing security properties**: adversarial `Resolve` unit tests, cross-guild access-control integration
    tests, and (new) an automated test asserting the export asymmetries (blocks, reports) hold.

21. **Device-code phishing** (M9, ADR 0028): the one threat in this system that no amount of correct
    cryptography prevents. An attacker starts a device authorization on their own machine, sends the user
    code to a victim — "enter this to verify your account" — and the victim, who signs in legitimately and
    presses Approve, has authorized the attacker's machine to act as them. It is not hypothetical; there
    have been real campaigns against other implementations of this grant.

    What is done about it, all of it on the verification page rather than in the protocol: **approval is a
    separate, explicit step** after authenticating, never implied by a successful sign-in; the page **names
    the device** asking and **shows the code back** so it can be compared against the screen that produced
    it; the wording says plainly that a code somebody sent you is a request to sign them in as you; a
    decision that is neither approve nor deny **denies**, because failing open here means authorizing a
    machine nobody chose to. There is deliberately **no `verification_uri_complete`** — a URL carrying the
    code turns the whole attack into one click (RFC 8628 §3.3.1, §5.4), and the `?code=` parameter the page
    does accept only prefills a field that still has to be submitted.

    One qualification on "no code-carrying URL", found by review: the page's provider buttons are links
    carrying a continuation that is not bound to the browser it was issued to, so an attacker holding one
    can carry a victim past the code-entry step. It does not carry them past the *approval* step, which is
    where the defense is — so the property that holds is "no link reaches an authorized device without a
    human decision on a page that names it", not "no link skips a step". Binding that continuation needs a
    browser session, which this surface does not have until Phase O.

    The residual risk belongs to the flow, not to this implementation, and is stated rather than implied:
    somebody who is talked all the way through those screens is signed in to an attacker's device. `Deny`
    exists so that realizing it a moment later is actionable — it revokes an approval the waiting client
    has not yet collected, so the sign-in never completes — and it says plainly when it was too late.

22. **The instance operator tier** (M10, ADR 0029): a third authority beside an access token and an API
    token, and the only credential in this system minted by a *client* rather than by the server. It is an
    HS256 JWT signed with the instance's own `[auth].jwt_secret`, carrying `typ: "operator"` and no
    subject, and it authorizes `/api/v1/instance/*` — bootstrap and invite management.

    What it proves is possession of the instance's configuration file, which concedes nothing that was not
    already conceded: anyone who can read that file can already forge an access token for any account here.
    What it buys is that the authority is *stated* — a bootstrap request proves filesystem access rather
    than being trusted for arriving early, so there is no window in which whoever reaches a freshly-migrated
    instance first becomes its administrator.

    Trust tier, per the rule that every local surface names one: **filesystem-permission-protected**, the
    same tier as the config file, and deliberately not either token tier above it. It is **not revocable** —
    there is no row to delete — so it lives two minutes and is minted per request. The `typ` claim is
    load-bearing rather than decorative: a *device entry token* carries the same issuer and key, a live
    expiry, and no subject, so without the check, entering a valid device code on the verification page
    would hand that browser instance-operator authority.

    `/instance` mounts outside the group that runs the ordinary Bearer middleware, so whether an operator
    token can authenticate an ordinary request is answered by the router rather than by each verifier
    remembering a check.

23. **Registration on an instance with no mail relay** (M10): an accepted limitation, recorded here so it
    stays deliberate. Such an instance cannot verify an address by any route, so registration creates
    accounts already verified and the account-existence oracle M10 closed elsewhere **stays open there** —
    there is no mail to carry the difference between "created" and "already exists". Refusing to register
    instead would trade a working instance for nothing.

    The same absence keeps M6's outright refusal for a provider address that cannot be vouched for, since
    the detour that replaces it is delivered by mail.

    Stated in three places on purpose — the wizard warns when SMTP is declined, the server logs it once at
    startup, and a test pins it — because the failure mode to guard against is this becoming quiet rather
    than it existing.

---

## 15. Performance & Optimization (deep dive)

1. **Indexing planned alongside schema**: every index in §2's DDL serves a specific known query shape,
   including the new GIN indexes for search (`content_search`, `topic_search`, `pg_trgm`) and the
   `channel_read_states`/`blocks(blocked_id)` indexes added for this design. Any new query scanning without
   index backing is a bug, not a follow-up — verify with `EXPLAIN ANALYZE`.

2. **Avoiding N+1 on gateway READY**: unchanged core discipline (batched queries, not per-guild loops), now
   combined with **lazy per-guild loading** — full member lists and other bulk per-guild state are deferred
   until a guild is actually opened, keeping the payload from scaling linearly with total guild count. That
   bound is what let M19 drop stream-decoding READY, which this item required while READY carried channels.

3. **Connection pooling**: `pgxpool` sized relative to available CPU cores, kept intentionally small per
   backend replica (§11); PgBouncer recommended once a self-hoster's instance/device count outgrows it.

4. **Gateway backpressure**: bounded per-connection outbound buffer with disconnect-on-full (unchanged
   principle), now also applied identically to the daemon's own write path to each attach client (§3) — the
   same discipline at both hops of the pipeline.

5. **Regex notification filters**: server-side evaluation via Go's stdlib `regexp` (RE2) — linear-time by
   construction, no catastrophic-backtracking vulnerability class — with a pattern-length cap as cheap
   defense-in-depth; no third-party PCRE-style regex library is used, since that would reintroduce the exact
   risk class being avoided.

6. **Search indexing**: synchronous `tsvector` generated columns for v1 at both deployment scales; an
   async-queue-decoupled indexing path is a documented, not-built, upgrade path specifically for the flagship
   if/when insert-path latency under real load justifies it.

7. **Horizontal scaling seams**: `EVENTS_BACKEND=inproc|redis` swap for the event bus, Redis-backed
   rate-limiter store — both activated only by the flagship (§12); self-hosted single-process instances never
   touch either. Don't build the Redis paths' operational surface before there's real load to justify it.

8. **Voice/SFU performance**: the adaptive-bitrate control loop (TWCC → Opus runtime bitrate, M31) closes a
   real optimization gap in the custom SFU — framed as load-bearing v1 functionality, not a nice-to-have.
   It runs in each voice-worker, from its own hop's feedback. The Prometheus voice metrics (packet loss,
   bitrate, jitter) observe it from the server's side and do not feed it; they are a real v1 operability
   requirement given how hard voice-call-quality problems are to debug from logs alone.

9. **WASM plugin overhead**: `wazero`'s instruction-metering has a real baseline host-CPU cost; benchmarked
   against real plugin workloads, with memory quotas + wall-clock timeout as the fallback primary mechanism
   if metering costs more than it measures (§8).

10. **E2E keystore I/O**: SQLite is single-writer — all keystore writes route through one dedicated writer
    goroutine + buffered channel, so a burst of concurrent incoming encrypted messages never blocks the WS
    event loop on disk I/O (§7).

11. **Frontend rendering performance** (web SPA, §9): unchanged from the original design —
    `@tanstack/react-virtual` for message/member lists, route-level code splitting, shallow-equality Zustand
    selectors, tuned TanStack Query `staleTime`.

12. **Asset/attachment performance**: unchanged — server-side thumbnail generation, long-lived cache headers
    from the separate attachment origin.

13. **Measure before optimizing further**: `net/http/pprof` (internal-only) and the Prometheus `/metrics`
    endpoint (auth-gated, aggregate-only labels) both arrive at `M93`, not earlier — real production
    numbers drive future optimization work, not guesses. They are deliberately not in the foundational
    milestone: `/metrics` is auth-gated on an Instance Admin token, which does not exist until `M71`, and
    there is nothing worth profiling before there are features generating load.

---

## 16. Verification

The project is in early implementation, so verification means both an internal-consistency pass over this
document / `docs/roadmap.md` / `CLAUDE.md` / `docs/adr/` / `docs/design/tui/`, and real tests:

- **One authority per topic**: this document describes what the system *is*; `docs/roadmap.md` owns
  milestone numbering and scope; `docs/adr/` owns the contested rationale; `docs/design/tui/` owns what the
  terminal client looks like, screen by screen. If the same thing is described in two of them, that is
  drift — collapse it to one and leave a pointer, rather than keeping both in sync by hand. (This is not
  hypothetical: a duplicated roadmap lived in two files until M1.)
- **Consistency**: grep this doc set for "cookie," "CSRF," "frontend" (outside §9's now-scoped usage), and
  "voice"+"deferred" — confirm none read as stale (auth/voice language should match the current design, not
  the pre-v2 one). Confirm the daemon-holds-E2E-keys language is consistent everywhere (never "the
  CLI/TUI/GUI hold the keys"). Confirm every milestone number referenced in prose matches
  `docs/roadmap.md` exactly (`M0`–`M125`), and that no milestone is described in two places.

  **"AGPL" was on that grep list and its sense has reversed.** It was there to catch stale references to
  ADR 0005's superseded posture; since ADR 0032 it is the *correct* term wherever the license is described,
  so the check is now that such a document says it, and the stale terms to hunt are the two bullets below.
- **No trace of the pre-0032 license posture**, in `docs/`, `CLAUDE.md` and `README.md`:

  ```
  grep -rni "all rights reserv[e]d\|no public licens[e]\|not AGP[L]" docs/ CLAUDE.md README.md \
       --exclude-dir=adr
  ```

  The bracket around one letter of each term is not decoration: without it this bullet's own text is three
  hits, and a check that always reports itself is one people learn to ignore. Same trick in the bullet
  below.

  **`--exclude-dir=adr` is load-bearing rather than a convenience.** ADR 0005's and ADR 0007's bodies
  contain those phrases correctly — they are the historical record of a posture this project held, and a
  superseded ADR's body is never rewritten. Scoped without the exclusion this check can only ever fail,
  and a check that always fails is one nobody runs. The same scoping applies to the two below.
- **No priority language between the two deployment shapes.** Both are first-class (§11, ADR 0032), and
  the roadmap's asymmetry is deployment complexity — Phase P's preamble, §11 and `CLAUDE.md` each say so,
  citing ADR 0021. Worth a standing check because that language is what anybody reaches for when
  describing the project quickly.

  ```
  grep -rni "primary produc[t]\|secondary offerin[g]\|lesser-effor[t]\|core identit[y]" \
       docs/ CLAUDE.md README.md --exclude-dir=adr
  ```
- **Every hand-written, non-generated `.go` file carries both SPDX lines** (rule 24) as its first two
  lines, with a blank third line, using `AGPL-3.0-or-later` and never the bare `AGPL-3.0`. **This one is
  automated** — `just spdx-check`, and the same checks inlined in CI's `codegen` job — because unlike the
  greps above it has to hold for files that do not exist yet, and a rule enforced only by a checklist
  decays at the first file written by somebody who has not read the checklist.

  Three details in it are worth knowing rather than rediscovering, each having been an inert check before
  it was tested:

  - It reads the **first two lines**, never the whole file. `CLAUDE.md` rule 24 and ADR 0032 both quote the
    identifier while specifying the rule, so a whole-file grep reports two prose mentions as headers.
  - It matches generated files on Go's own `^// Code generated … DO NOT EDIT.$` convention in the first
    five lines, not on the loose phrase anywhere in the file — the loose form would also skip a
    hand-written file that merely mentions the marker, and skipping is how a check fails silently.
  - It lists `--cached --others --exclude-standard`, so a file written but not yet `git add`ed is checked.
    Without that the recipe passes on precisely the case it exists for: a new file, green locally, red in
    CI. That was a real gap, found by writing an unheadered file and watching the check pass.

  Scoped to `.go` deliberately, and the check enforces the negative too: nothing else in the repository
  carries a header, because `LICENSE` covers the whole work (ADR 0032).
- **The terminal client's two vocabularies**: grep for "CLI" and confirm each use means the *command tree*
  (§4) and not the full-screen application (§4a) — that conflation is what ADR 0026 exists to undo, and it
  reappears every time a paragraph written before it is edited. Confirm every screen id in
  `docs/design/tui/SCREENS.md` is claimed by exactly one milestone and that no milestone cites an id that
  does not exist, and that every chord a screen names appears in `KEYMAP.md` with a scope.
- **Every action a screen names resolves to something real**: for each action in
  `docs/design/tui/SCREENS.md` or `KEYMAP.md`, confirm it maps to an endpoint or gateway event in §2 *and*
  to a milestone in `docs/roadmap.md`. The two checks above it — chord↔`KEYMAP.md`, screen-id↔milestone —
  both **passed** for screen `6c`'s `C-c C-t` (timeout) and `C-c C-d` (bulk delete), which had no table, no
  permission bit, no endpoint and no milestone behind them for the life of the design. The chord had been
  deconflicted carefully; the feature behind it had never had a reader, because no document owned that
  question. `docs/design/tui/` is normative and is the only document through which scope can enter without
  passing this file (which owns the data model and the REST surface) or the roadmap (which owns
  milestones), so this is the check that closes that route. Both verbs are built at M74 now.
- **Every CI job this document claims exists is in `.github/workflows/`**: §10 claimed a dedicated
  `security` job running `govulncheck` on every PR from M0 until M11, while `ci.yml` had four jobs and the
  string appeared nowhere. Cheap to check and worth checking, because it is the one drift class where a
  *security control* is believed to be running and is not — and the belief lives in the section a reader
  consults to learn what protections exist. Extends to `pnpm audit` and `Trivy` when those land.
- **§2's endpoint list against the contract**: `contracts/openapi.yaml` is the source of truth for the REST
  surface (rule 6), and §2's list is a second copy of it kept by hand. Confirm every path in the contract
  appears in §2 with the same path-parameter names. It has already drifted four ways at once — two
  endpoints that were never served (`/auth/password/forgot`, `/auth/email/verify`), one that was
  (`/reset`, since M5) and was missing, and two parameters renamed in the contract but not here. Nothing
  else in the doc set is a hand-maintained copy of a machine-readable file, which is the argument for
  eventually replacing the list with a pointer plus the design commentary that genuinely belongs in prose —
  why the callback returns a code and not a token pair, why the device poll is a POST — none of which the
  contract carries. §13 already made exactly this move for the roadmap.
- **Backend**: `go test ./...` clean, `govulncheck ./...` clean; manually exercise the token-based auth
  round-trip (register → login → Bearer-authenticated request) and a raw WS connection through
  Hello→Identify→READY with a real access token; confirm a request scoped to another guild/channel is
  rejected (403, not a silent empty result); confirm the block-aware fan-out filter actually removes a
  blocked author's events from the DISPATCH stream (inspect the stream, not just client rendering).
- **Daemon/clients**: confirm a client-side test client attached to the daemon's socket receives the same
  DISPATCH events the daemon gets from the real gateway; confirm a deliberately frozen attach client gets
  dropped without stalling a second, healthy attached client; confirm `norite config export`/`import`
  round-trips correctly.
- **Voice**: confirm the DSP chain order (AEC before RNNoise) via a two-party echo test; confirm the
  voice-worker crash is detected via the closed pipe without affecting messaging.
- **E2E**: confirm two test identities complete a key exchange with forward secrecy demonstrated; confirm the
  release-gate flag actually blocks E2E for a normal account until flipped.
- **Security spot-checks each milestone**: an XSS/ANSI-escape payload renders as inert text on every client;
  the audit log gets an entry for every guild-scoped **administrative** mutation exercised in tests — rule
  2's word since M15, and content mutations are outside it, so a check that counted entries per mutation
  would fail on messages by design; the account-export asymmetries (blocks, reports) hold under an
  automated test.

---

## 17. Known tensions and accepted limitations

These are the places where this design knowingly trades one good property against another, or depends on
something not yet proven. They are recorded so a future reader can tell a deliberate trade-off from an
oversight — and so that revisiting one is a decision, not a discovery.

These are permanent, deliberate properties of the design. They must never be treated as gaps or oversights
during implementation, and must be documented plainly wherever the relevant subsystem is described in
`docs/architecture.md` and the relevant ADR:

- **AGPL is a deliberate adoption trade-off.** Some organisations refuse to use or contribute to AGPL
  software by blanket policy. ADR 0005 named this when the project first chose AGPL and it is still true;
  it is accepted for the reason it was accepted then — "stays open" over "maximum adoption" — and the
  network-use clause is the specific thing being bought (ADR 0032).
- **The daemon's license becomes irreversible at M97.** Once `go.mau.fi/libsignal` (GPL-3.0) is linked in,
  that binary is permanently copyleft-locked, including for the copyright holder, who does not hold
  copyright in libsignal. Nothing undoes it short of removing the library. It also forecloses granting an
  AGPL §7 additional permission covering the whole daemon, so **a formal plugin linking exception, if ever
  wanted, must be drafted before M97**. The backend is deliberately not in this position: it carries no
  copyleft dependency, rule 22 keeps it that way, and it therefore stays relicensable (ADR 0032).
- **The flagship publicly discloses the revision it is running.** AGPL §13's source offer names the running
  revision, which tells anyone which known vulnerabilities apply to the live instance. Accepted; the
  mitigation is prompt upgrading, which is required regardless, plus the coordinated-disclosure workflow
  that keeps a fix commit from becoming a public exploit ahead of the release it belongs to (`SECURITY.md`).
- **Voice-worker isolation.** Voice/audio media (capture, encoding, the SFU connection, DSP) runs in an
  isolated voice-worker subprocess, spawned on demand by the daemon and torn down when a voice session ends —
  never inside the daemon process itself. A crash in the voice-worker must never take down messaging,
  presence, or plugins.
- **The microphone permission belongs to different programs on different OSes** (M25,
  [ADR 0034](adr/0034-mic-permission-and-global-hotkey.md)). This bullet said until M25 that the handoff
  from a foreground client was unverified. It is withdrawn: the worker opens the device itself.
  - On macOS the grant is the daemon's, since TCC charges a child to its parent. An ad-hoc signed daemon is
    asked again after every new build. A Developer ID would end that, and is the author's decision: M32 did
    not take it, and its roadmap entry lists what taking it needs (the hardened runtime and its
    entitlements, wazero's JIT among them, and an embedded `Info.plist`).
  - On Windows the worker's exe is the one named. A per-app prompt Microsoft is testing would name it too.
  - On Linux nothing is asked, and nothing can capture before a seat session exists, which a daemon started
    by `--linger` has not got. Since M32 the worker says so, and a call joined that way ends at once; it is
    told apart from a machine with no card by where PulseAudio put the stream, a sink named `auto_null`,
    which a server that names a real sink so would mislead.
  - The global hotkey needs no permission on any OS by the routes chosen. It needs an interactive session
    on Windows (a service cannot hold one) and a session on Linux.
- **Self-hosting simplicity and voice-in-v1 are in real, unreconciled tension.** Postgres-only self-hosting
  keeps the database story simple, but the custom SFU and embedded TURN server mean self-hosters must still
  open ports (the SFU's UDP one, TURN's on UDP and TCP, and TLS's) and announce a public address from
  behind NAT (M27) — a materially bigger operational burden than pure text-only self-hosting. Voice is real v1 product functionality, but
  is a deployment-time opt-out (Milestone M37) specifically because of this burden.
- **cgo is permitted in the voice-worker binary alone, and unused there since M29.** No mature pure-Go
  equivalent exists for production-grade audio codec and DSP work, which is why the exception exists. Opus
  runs as libopus compiled to WebAssembly, so the worker cross-compiles with everything else and the one C
  library reading strangers' bytes can reach nothing but its own memory
  ([ADR 0036](adr/0036-opus-in-webassembly.md)). The price is measured: 2.6× native per frame, 3% of a core
  for one encode and three decodes, about a millisecond of latency. M30 decided the DSP the same way: the
  chain costs 5% of a core unpaced, half the threshold set before measuring, against about 1.3% native, and a
  native APM would have brought back a cgo release build for darwin and the confinement question.
- **E2E encryption carries compounding, not merely additive, cryptographic risk.** The feature depends on
  two independent custom protocol surfaces: the device-linking protocol (fully custom, no off-the-shelf
  equivalent) and the correct integration of the `go.mau.fi/libsignal` library into this project's own
  key-management and multi-device model. Either surface can silently break forward secrecy or device-trust
  guarantees with no visible symptom. Both require the dedicated external cryptographic security review at
  Milestone M103 before E2E is enabled for any account beyond the developer's own test accounts — enforced
  by a build/instance-level flag, not a documentation policy. This is a hard release gate, not optional
  polish. No history-transfer mechanism exists for a newly linked device, either: a device linked via
  Milestone M100 sees only messages sent after linking, matching the no-backup,
  permanent-loss-on-device-loss philosophy already accepted below. This is a deliberate limitation, not an
  oversight — it adds zero new custom-crypto surface to a protocol already carrying the two risks above.
- **The SFU's codec-agnostic track model is necessary but not sufficient for video.** §6 deliberately keeps
  Pion's internal track/participant model track-kind-agnostic now, specifically so a video track type is
  additive later rather than a redesign — but that agnosticism only covers whether the SFU *can* forward a
  track, not whether it forwards it *well* under real-world bandwidth constraints. Simulcast/SVC (dropping
  spatial/temporal layers for a participant on a poor connection) is real, separate engineering work,
  deliberately scoped into Phase N (Milestones M105–M107) rather than assumed to fall out for free from the
  agnostic track model. Stated explicitly so it is never mistaken for scope the current design already
  covers.
- **Gio's engineering cost is real, not just a toolkit-choice footnote.** Gio provides no built-in widget
  library, no OS-level accessibility/screen-reader integration, and no component tree to snapshot-test. Every
  GUI surface — message virtualization, voice/video call UI, pane splitting, device-linking flows, plugin
  extension points, settings, theming — is hand-built from primitives. Accessibility support is an explicit,
  documented non-goal for v1, not a silently dropped feature. GUI testing relies on golden-image/screenshot
  comparisons for the highest-value, most regression-prone surfaces (message list rendering, pane-split
  layout, voice UI states), with manual QA covering everything else.
- **The daemon carries eight subsystems, and that is where the hardest bugs will be.** By §3 and §7–§8 it
  owns the gateway WebSocket, two IPC surfaces at different trust tiers, in-memory scrollback and presence,
  the WASM plugin host, the E2E keystore and ratchet with its FTS5 index, voice-worker supervision, config
  hot-reload with file locking, and single-instance lifecycle management. No individual placement is wrong,
  and §3's concurrency model — bounded per-connection writer goroutines, a single serialized SQLite writer,
  a `select`-based main loop, per-invocation contexts — is one shape applied consistently, which is the
  right instinct. But three of those subsystems are individually hard, and unlike the backend this process
  runs on end-user machines across three operating systems, where a crash is immediately visible and poorly
  diagnosable. The voice-worker subprocess already removes the single worst failure mode from it. Recorded
  as a standing bias rather than a plan: anything else proposed for the daemon that could instead be a
  supervised subprocess should have to argue for its place.
- **Public-matchmaking voice abuse has no evidence to review, by design.** Call recording is a permanent
  non-goal across the whole platform, for privacy reasons — this holds even for public matchmaking voice
  channels, which are the one voice context with no guild owner to trust. A voice-abuse report filed against a
  public-matchmaking voice channel therefore has nothing for an Instance Admin to review. Moderation of
  public-matchmaking voice is necessarily corroborating-multi-report-based only, never evidence-based. This is
  accepted as a permanent limitation.
- **E2E encryption is text-only, permanently, for this plan's scope.** Voice audio relies solely on standard
  WebRTC transport encryption (DTLS-SRTP), which protects against network eavesdroppers but not against the
  server/SFU operator. True end-to-end voice (frame-level encryption the SFU forwards without decrypting) is
  out of scope entirely.
- **A voice uplink slower than about 41 kbps cannot carry 20 ms frames.**
  - **The arithmetic:** each packet carries 62 bytes that are not Opus (the RTP header with two extensions,
    the SRTP tag, IPv4 and UDP). At 50 packets a second that is 24.8 kbps. The controller's 16 kbps floor
    therefore needs 41 kbps of link (M31).
  - **What would go lower:** 40 or 60 ms frames would cut the overhead to a half or a third, at 20 or 40 ms
    of added delay.
  - **Why they are not built:** 20 ms is pinned through the worker, from its tests to the DSP's stamping
    and the RTP timestamps. Longer frames are the lever if slower links are to be served.
- **An uplink buffer under about two packets deep shows no queue.**
  - **Why:** the controller reads the queue as delay past the smallest seen, and the smallest already
    holds one packet's time at the bottleneck. At 64 kbit/s a packet takes about 20 ms, so a buffer that
    drops past 35 ms never reads past the 20 ms the controller climbs under.
  - **The effect:** its overflow is answered only past 25% loss, as a policer's. Below that it reads as
    random loss, and the FEC is sized for it: a call on such a link stays losing about 17% (M31).
  - **The answer, built at M34:** the delivered rate. Pairs of packets sent back to back and both received
    within a talk-spurt, arrivals spaced wider than departures past 1.03, read the link as full at any
    depth, and cut on loss past 5%. On a 35 ms buffer at 64 kbit/s a real call loses 5 to 7%, against 16%
    without it; the link test's 2 to 3% is lower, since speech's packets vary in size.
- **A receiver's downlink adapted to nothing until M36a, and now lowers the whole room.**
  - **Why:** the controller is per hop. A sender follows its own uplink, and the SFU forwards every slot at
    its sender's bitrate, with no simulcast and no transcoding.
  - **The effect, before:** a receiver on a weak link got every slot at up to 128 kbps by default, whatever
    it could carry, and lost on all of them.
  - **Built at M36a:** the receiver finds a budget from what its downlink carries
    (`voiceworker/internal/downlink`), measured from the transport-wide number and send time the SFU writes
    on that hop (§6): cut to 0.85 of what arrived on a queue standing or loss past 5%, a cut that changes
    nothing undone, since random loss is not a full link, and a climb after 3 to 6 s held to what arrives.
    The SFU asks every sender for the least any receiver's budget leaves a voice, never under 32 kbps
    (§6). On a shaped link that carries four fifths of what three speakers send, every voice stays heard,
    the senders settle near 98 kbps, the downlink loses nothing against 21% unadapted, and every sender is
    back at 128 kbps within 6 s once the shaping lifts.
  - **The cost, accepted:** one slow receiver lowers everybody's voice in the room, to 32 kbps at worst,
    since lowering one sender for one receiver is simulcast's or a mixer's, and neither is built: the
    author's rule is that nobody goes unheard (rule 25), and a lower bitrate is the cheapest way to keep
    that. A receiver that cannot carry every voice at the floor still loses on its own link. A hostile one
    can hold a room at the floor: the security ledger says so.
  - **What it cannot tell apart:** random loss at the cut line itself, 3% to 5%, from a link that overflows
    by as much. From the floor, a lifted limit is found in about 17 s in the model, the climb being held to
    what arrives so that it does not overflow the link it climbs into. A person can still cap the voices
    they hear by hand (`norite voice streams`, 1 to 19 or all), which is theirs.
- **A browser alone cannot complete an OAuth sign-in, by design.** The flow is bound to the *client* that
  started it rather than to the browser that walks through it: `/authorize` requires a `flow_challenge` and
  `/auth/oauth/exchange` requires the matching `flow_verifier` (§2). Someone who opens an authorize URL by
  hand therefore reaches a page carrying a code that nothing they hold can spend. That is the intended
  behaviour and it is what closes login CSRF — an attacker who consents with their own provider account and
  hands the resulting callback to somebody else produces a code the victim's client cannot redeem, because
  the verifier never left the attacker's machine. The accepted cost is that "just visit `/authorize`" is not
  a usable sign-in path and never will be: every client mints a verifier first, including the CLI at M8 and
  the web SPA at Phase O. See ADR 0024.
