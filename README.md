# Norite

**Discord-shaped chat, built terminal-first: free software, self-hostable, voice and text.**

Norite is a chat platform in the shape most people already know: servers, channels, roles, DMs, voice.
What it does differently is refuse to treat the terminal as a second-class place to use it. The CLI and
the full-screen TUI are not companions to a "real" app — they share one command tree with it, and voice
calls already work from the command line, with the TUI's call screen to come.

Four clients, one backend, one local daemon per machine. You can use the **public flagship** — the open
instance operated by the project's author — or run your own, on your own terms. Both are the same
software.

[![License: AGPL v3](https://img.shields.io/badge/license-AGPL--3.0--or--later-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/go-1.26-00ADD8?logo=go&logoColor=white)](go.work)
[![CI](https://github.com/Alexnex31/Norite/actions/workflows/ci.yml/badge.svg)](https://github.com/Alexnex31/Norite/actions/workflows/ci.yml)
[![Status](https://img.shields.io/badge/status-pre--1.0-yellow.svg)](#status)
[![Release](https://img.shields.io/badge/release-v0.1.2-blue.svg)](https://github.com/Alexnex31/Norite/releases/tag/v0.1.2)
[![Milestone](https://img.shields.io/badge/milestone-M37%20of%20M125-lightgrey.svg)](docs/roadmap.md)

**You can run it and talk on it today.** The first client landed at `M20a`, and with it:

- **Host your own instance** — one server program and a Postgres database, with open or invite-only
  registration. [`scripts/install-server.sh`](scripts/install-server.sh) sets one up on Linux.
- **Set up a machine in one command.** `norite setup` creates your account or signs you in, installs the
  daemon, and joins the guild an invite link leads to; the client installer runs it, and with the link,
  `install.sh --invite 'LINK'` is all a newcomer types.
- **Build a guild** — channels, roles, per-channel permissions — and invite people into it with a link
  that names the instance, so it is the only thing you send. Accounts can carry two-factor.
- **Talk in it.** Bare `norite` opens the terminal client: your guilds and their channels, a box to redeem
  an invite, and a channel that draws messages as they arrive and sends what you type.
- **Call in it.** `norite voice join` puts you in a voice channel, with noise suppression and echo
  cancellation, mute and deafen, push-to-talk on a key held whatever window is in front, and a call that
  comes back by itself after a crash or a dropped network. Everyone in a call of up to 20 is heard when they
  speak. An instance can also run without calls, its voice channels keeping their text.
- **Script it.** More than forty `norite` verbs cover guilds, channels, roles, members, messages, reports
  and tags, each with `--json`.
- **Make it yours.** `~/.config/norite/config.toml` sets the client's colors and clock, and an open client
  redraws the moment you save it. `norite config` edits the same file without touching your comments.
- **Moderate it** — an audit log of who changed what, reports with a moderation queue, and message edit
  history.

[Trying the alpha](docs/trying-the-alpha.md) walks through all of it, on one machine or several.

**Would rather not host one?** The author runs a small test instance ahead of the public one.
Email [norite.tests@gmail.com](mailto:norite.tests@gmail.com) to ask for an invite.

> [!NOTE]
> **It is still early.** DMs, presence and the GUI are not built yet. Voice calls are new and command-line
> only: Phase E (`M25`–`M37`) built them, from the server that carries a call to the program on your machine
> that holds it, and a screen for the call comes with the full-screen client. The client shows one channel
> at a time, in plain text, and no third party has reviewed the code. The full scope is multi-year work —
> [Status](#status) says exactly what exists.

---

## Contents

- [Status](#status)
- [How Norite is put together](#how-norite-is-put-together)
- [Clients](#clients)
- [Planned v1 scope](#planned-v1-scope)
- [Compared to Discord](#compared-to-discord--the-plan)
- [Running it locally](#running-it-locally)
- [Deployment shapes](#deployment-shapes)
- [Tech stack](#tech-stack)
- [Documentation](#documentation)
- [Contributing](#contributing)
- [Security](#security)
- [License](#license)

---

## Status

**Norite is at milestone `M37` of 125: text chat works end to end, and so do voice calls, from the command
line.**

- **What works today:** accounts with two-factor, guilds with roles and per-channel permissions, real-time
  messages in a terminal client, moderation (audit log, reports, edit history), scripting with `--json`,
  and a client that updates itself. Since Phase E, complete at `M37`, voice: `norite voice join` puts you
  in a call, with noise suppression, echo cancellation, mute and deafen, and you are heard when you speak
  or while you hold a push-to-talk key; a call lost without you leaving it comes back by itself, and
  everyone who speaks is heard, a weak connection lowering the call's bitrate rather than breaking it up.
- **What comes next:** presence and the full-screen terminal client (Phase F), then DMs, search, the
  native GUI with its Flatpak and Snap packages, and the rest of the [roadmap](docs/roadmap.md).
- **How stable it is:** pre-1.0. Releases follow [Semantic Versioning](docs/adr/0033-semver-release-progression.md),
  any `0.x` release may break compatibility with the one before, and no third party has reviewed the code
  yet.

<details>
<summary><b>What exists today, milestone by milestone</b></summary>

| Milestone | Built |
| --- | --- |
| `M0` | Monorepo, Go workspace, CI |
| `M1` | Backend skeleton — chi router, pgx pool, advisory-lock-guarded auto-migration, structured logging, rate limiting, `/healthz` |
| `M2` | The `norite` command tree and the instance setup wizard |
| `M3` | The user-scoped background daemon's lifecycle |
| `M4` | Accounts with argon2id, device-scoped refresh-token families, scoped API tokens |
| `M5` | Transactional email and password reset |
| `M6` | OAuth sign-in with Google and GitHub |
| `M7` | `norite login`, using the credential the daemon starts with |
| `M8` | OAuth loopback login — system browser, localhost callback |
| `M9` | Headless fallback — a code completed in a browser on another device |
| `M10` | End-to-end instance setup: `norite instance init`, then `norite instance bootstrap` for the first administrator, with invite codes gating who else may join |
| `M11` | The general-purpose revoke-all-sessions-and-tokens primitive |
| `M11a` | Two-factor authentication — TOTP enrollment and verification, single-use recovery codes, threaded through every path that establishes a session: login, the OAuth exchange, and device-code approval |
| `M12` | Guilds, channels, roles and membership — the schema, fifteen REST endpoints, the permission bitfield, and one chokepoint every mutating route resolves through |
| `M13` | Permission overwrites and role hierarchy — who may act on whom, per-channel permission overrides, role assignment and reordering, and a channel listing that hides what you cannot see |
| `M13a` | Guild ownership transfer — an owner hands the guild to another member and may then leave, and an Instance Admin can unstick a guild whose owner has gone |
| `M14` | The guild audit log — every mutation already recorded who did what, in the same transaction; this reads it back, behind its own permission, with a before-and-after diff of what actually changed |
| `M15` | Messages — send, read, edit and delete, with a cursor-paginated backlog, an edit history written in the same transaction as the edit, and a moderator's deletion audited where an author's own is deliberately not |
| `M16` | Guild-level reports — anyone who can see a message can report it, moderators triage and close a queue of them, closing is audited and filing deliberately is not, and the reporter's identity is never shown to the moderators of the guild being reported |
| `M16a` | Message edit history — a moderator reads every version a message had before the one it has now, an author reads their own, and the response carries what it says today because nothing else in the API will tell them |
| `M16b` | Opt-in message recording — a guild's owner can have every message create, edit and delete kept in a log of its own, off by default, readable only by a permission granted to nobody until somebody grants it, with both flips of the switch recorded in the ordinary audit log and the setting visible to every member of the guild. No client draws that setting until `M62a`, so for now only the API shows members that a guild records |
| `M17` | Message tagging — a guild-wide vocabulary of labels that follow a message across channels, split into shared tags a moderator curates and private ones visible to nobody but the member who made them |
| `M18` | The real-time gateway — a WebSocket that pushes every guild, channel, role, member and message change to the members allowed to see it, decided per event against the database rather than remembered; resuming after a disconnect without losing anything; signing out closes the connection, on every path that signs out; and the same across several servers over Redis |
| `M19` | The daemon as gateway client — the background daemon holds the account's live connection by itself, with nothing attached to it; keeps its sign-in renewed by the server's clock, so a machine whose clock is hours out stays signed in; keeps recent messages in memory, bounded; notices `norite login` and `norite logout` the moment they happen; and treats the server it talks to as a stranger's, sanitizing every name it is sent |
| `M20` | The command line, through the daemon — clients attach to the daemon over a socket only your own account can open and get its live events, a client that stops reading is dropped rather than slowing the others, and the CLI's requests are made with the daemon's sign-in without the token ever leaving it; forty `norite` verbs over guilds, channels, roles, members, messages, reports and tags, each with `--json` output that is exact for a script and harmless if printed to a terminal, and exit codes that tell a script its own mistake from the server's refusal |
| `M20a` | The first usable client — bare `norite` opens a terminal client listing your guilds and their channels, with a box to redeem an invite in two presses, and a channel that draws messages as they arrive and sends what you type; guild invites, so a second person can join at all; messages that name their authors; `norite register`, `norite invite` and `norite about`; and a release pipeline that signs what it ships |
| `M21` | The settings file — `config.toml`, hand-editable and shared by the terminal client and the GUI, with the client's colors and clock live and an open client redrawing when the file is saved; `norite config` to read and change it from a script, replacing only the value it was asked about, so comments and formatting survive; export and import to carry settings between machines, an imported file being shown and confirmed before anything is written; and `norite config split`, for someone who wants the two clients on one machine to differ |
| `M22` | Scripts and bots — `norite token` mints an API token limited to the scopes you name; `norite automation enable` opens a port on your own machine, closed until you ask, that forwards a script's requests with the script's own token and never the daemon's sign-in; `norite automation run` and `request` are how a shell script uses it, and any language can speak its framing; and the instance marks every message a token sends or edits, however it arrived, so every reader sees `AUTO` beside it |
| `M23` | The daemon as a service — `norite logs tail` reads its log, with `--follow`, whether or not it is running; `norite daemon status` says whether it is running, signed in and which version, however it was started; `norite daemon stop` lets it finish what it has begun; `norite daemon install --linger` keeps it up on a Linux machine you only reach over SSH; a crash is written beside the log and the next start says so; and `norite login` offers to install it. The Windows service was rebuilt, and first run on Windows at `M24` |
| `M24` | A client that updates itself — once a day the daemon reads this project's list of releases, and installs a newer one only after verifying on your machine, against Sigstore and offline, that this project's release workflow signed it; it never moves to a version your instance would refuse; a release that does not stay up is undone by itself and never offered again; `norite update` says what is out and lets you install it now, ask first, or turn the check off; on Linux and Windows for an install the installers made, while macOS is told and not changed. On Windows the daemon now starts at logon by default, with no window |
| `M25` | A finding, not code — run on Linux, Windows and macOS, it settles how voice will reach the microphone and hold a push-to-talk key: the voice process opens the microphone itself, so no client asks for it; push-to-talk is held by the daemon only during a call, by a different mechanism on each OS, none of which needs a permission; written down in [ADR 0034](docs/adr/0034-mic-permission-and-global-hotkey.md) |
| `M26` | The server half of a call — the selective forwarding unit, on one UDP port, that carries each participant's audio to the others without decoding it: admitted only by the certificate in the offer the instance hands it, never a token; each listener receives on a fixed number of slots filled by who is speaking, or who they pinned, so a join or a leave costs no renegotiation; told who is in each slot and who is speaking; and bounded against a participant who sends too much |
| `M27` | The relay for a call — TURN built into the server, over UDP, TCP and TLS, for a participant whose network will not let audio through to the call directly, as on many office, hotel and school networks; it relays to the call's server and to nothing else, with sign-ins that can start a relay for ten minutes, which then lasts as long as its call; the instance starts the call server and the relay itself under a new `[voice]` setting; and every amount a stranger could make it hold or send is bounded |
| `M28` | The program that holds a call — `norite-voice`, which the daemon starts when you join a voice channel and stops when you leave, so a problem with audio can only end the call and never your messages; it connects to the call's server itself, is given nothing of your sign-in and none of the daemon's environment, and goes away with the daemon however that ends; `norite voice join`, `leave` and `status`; it ships beside the daemon and updates with it |
| `M29` | A call's audio — the voice program captures your microphone and plays the others on Linux, Windows and macOS, with nothing to install and no C compiled into it: the Opus codec runs in WebAssembly, so a malformed packet from another participant is held inside the one decoder it reaches, by wazero's sandbox; a short buffer per speaker smooths a bumpy network, recovers a lost packet from the next one when it can, and adds about a frame of delay when the network is clean; about 40 ms from one microphone to the other speakers, before the devices' own buffers |
| `M30` | A call's sound cleaned up before it leaves your machine — what your speakers play is canceled out of your microphone, so the others do not hear themselves back; the noise around you is suppressed while your voice is kept; and a quiet voice is raised. All three run in WebAssembly beside the codec, for about 5% of a core, and each can be turned off in `config.toml` |
| `M31` | A call that keeps up with your connection — the voice program reads, from what the call's server reports back, how long your audio waited on the way out, and lowers the bitrate it sends at when a queue builds or packets are lost, down to 16 kbps, then raises it again once the connection carries it; on a connection limited to 64 kbit/s, your audio waited 28 ms on average rather than 380, and none of it was dropped. Light loss is met with more recovery data instead of a lower bitrate |
| `M32` | Your microphone and speakers, said plainly — the voice program reports whether each is on, waiting on your OS's question, refused, absent, or unusable because you are not logged in at the machine, and `norite voice` says so, naming the setting that gives the microphone back on Windows and macOS; on Linux, where nothing refuses and a stream with nobody logged in quietly plays to nowhere, the voice program asks where its stream went and asks the login manager why. One of the two failing leaves you listening or speaking; both failing as you join end the call and say why |
| `M33` | Joining a call for real — `norite voice join` asks the instance over the connection the daemon already holds, and the instance checks you may connect to that channel, makes room for you on its voice server and answers with what your voice program needs, the relay's credential among it, so a network that refuses UDP no longer delays the join. The instance tells the people who can see the channel who is in it, though no client draws that yet. A moderator's mute or deafen, or a channel where you may not speak, is applied by your client and said in `norite voice status`; a kick or a lost right to connect ends the call, saying why. Calls run at 128 kbps unless the channel says otherwise, and an instance runs voice by default |
| `M34` | Controlling a call — `norite voice mute`, `unmute`, `deafen` and `undeafen`, which the people in the channel see; `local-mute` someone so that you alone stop hearing them, which reports nothing; `streams 1`, `2` or `3` to hear at most that many people at once on a weak connection; `processing` to turn echo cancellation, noise suppression or automatic gain on or off during the call; and `norite voice status` saying who is speaking and what your microphone's processing is actually doing. `norite report user` reports somebody from a voice channel to its moderators, since a call leaves no message to report. Your voice program also lowers its bitrate on a connection whose buffer is too shallow to show a queue, and a call follows your default device on Windows and macOS when you unplug a headset or plug one in |
| `M35` | How you are heard — by default your microphone sends only while you speak, so a silent participant sends nothing even while the others talk; or, with `norite voice mode push-to-talk`, only while you hold a key, Ctrl+Shift+Space unless you choose another, which works whatever program is in front: on Windows, on Linux through the desktop's shortcut portal or on X11, and on macOS, with no permission to grant. The key is held only while the call lasts, and `norite voice status` says what became of it |
| `M36` | A call that comes back by itself — when the daemon crashes or restarts, its voice program crashes, your network drops for a while or the instance restarts, you are back in the call within seconds, muted if you had muted yourself and with the people you had muted still muted; nothing comes back after you left, after a moderator or the instance ended your call, or more than a minute later, so a laptop opened the next morning joins nothing; `norite daemon stop` leaves the call first, and `norite voice status` says when a call was joined again and why. On Windows a crashed daemon is not restarted for you, so the call comes back once you start it within the minute |
| `M36a` | Everyone in a call is heard — up to 20 people in a call, every one of them heard when they speak, where a call heard three at once before. When somebody's connection cannot carry everyone at once, the whole call is sent at a lower bitrate, never under 32 kbps, rather than anybody going unheard or breaking up, and back to the channel's own within seconds once it can; `norite voice status` says "Your connection is slow: the call reaches you at 40 kbps a voice." while it does. A speaker on a bad network lowers nobody, and a connection that loses a little at random gets more error correction instead. `norite voice streams` still lets you hear fewer, by your own choice |
| `M37` | Running an instance without calls — `norite instance init` and `install-server.sh --no-voice` set up an instance that listens on no voice port, for a machine that cannot open UDP; its voice channels stay, listed `voice (off)`, and keep their text, which every voice channel now has; `norite voice status` says "This instance runs no voice server: its administrator has turned calls off.", and `norite voice join` says why it cannot, before anything starts. Turning calls back on brings them back as they were |

</details>

## How Norite is put together

A backend, and on each user's machine one background daemon per OS user account. The daemon holds the
real gateway connection and does the real work: presence, scrollback, credential material, the plugin
host, local bot automation. The CLI, TUI and GUI are thin UIs that attach to it, so all three see the same
state and none of them owns a connection of its own.

Voice deliberately does not live in the daemon. A separate voice-worker subprocess, spawned on demand,
owns the whole audio pipeline — so a media bug cannot take down messaging or presence.

```mermaid
flowchart LR
    subgraph machine["your machine"]
        CLI["CLI + TUI<br/><i>one binary</i>"]
        GUI["native GUI"]
        D["daemon<br/><i>gateway, presence, keys,<br/>scrollback, plugins</i>"]
        VW["voice-worker<br/><i>spawned on demand</i>"]
        CLI -- "unix socket" --> D
        GUI -- "unix socket" --> D
        D -- "spawns" --> VW
    end
    subgraph server["an instance"]
        API["backend<br/><i>modular monolith</i>"]
        PG[("PostgreSQL")]
        SFU["SFU + TURN"]
        API --- PG
    end
    D -- "REST + WebSocket gateway" --> API
    VW -- "RTP / media" --> SFU
```

The backend is a Go modular monolith: one deployable, organised so pieces could be peeled into services
later without building service separation now.

---

## Clients

Build order is the terminal clients first, the native GUI second, the web SPA third.

**CLI** — the scriptable half. Unix-style: one action, then exit. `--json` on every data-printing verb, so
it pipes.

**TUI** — where a person actually spends time. A Discord-shaped layout (guild rail → channel list →
message area → member list) with tmux-like pane splitting and Emacs-style chorded keybindings, specified
screen by screen in [`docs/design/tui/`](docs/design/tui/): 27 screens with stable ids, a keymap, design
tokens, and an illustrative HTML mock covering most of them. The reasoning for treating it as a
first-class client rather than a companion is in
[ADR 0026](docs/adr/0026-tui-as-a-first-class-client.md).

The CLI and the TUI ship in one binary and share one command tree, which is what keeps the scriptable
surface and the interactive one from drifting apart: every verb is runnable from the TUI's `M-x`.

Today's client is the first cut of it: a home screen listing your guilds and channels, and one channel
drawn live. The shape it is growing into, through `M43`:

```
┌───┬──────────────┬────────────────────────────────────────────┬──────────────┐
│ ▪ │ # general    │ alice  14:02                               │ ONLINE — 3   │
│ ▫ │ # dev        │   pushed the ratchet fuzz targets          │  alice       │
│ ▫ │ # voice ((•))│                                            │  bob    ((•))│
│   │              │ bob    14:03                               │  carol       │
│ ▫ │ ── DMs ──    │   reviewing now                            │              │
│ ▫ │ @ alice   1  │                                            │ IDLE — 1     │
│   │ @ bob        │─────────────────────────────────────────── │  dave        │
│   │              │ > │                                        │              │
└───┴──────────────┴────────────────────────────────────────────┴──────────────┘
  C-x b  buffers    C-c v  join voice    M-x  any command
```

**Native GUI** — mirrors the TUI's information architecture, immediate-mode and GPU-rendered.

**Web SPA** — built later, with its own cookie-based auth exchange layer.

---

## Planned v1 scope

The first part of this is built — guilds, channels, roles and permissions, real-time text messaging,
voice calls from the command line, guild invites, message tagging, reports and registration gating — and
[Status](#status) says exactly which. The rest is not yet. All of it is v1 rather than a later phase — the
roadmap is ordered so the foundations land first, not so that scope gets dropped at the end.

- **Guilds, channels, roles and permissions**, with real-time messaging over a WebSocket gateway
  (op-codes, a HELLO/IDENTIFY/READY handshake, heartbeats, RESUME).
- **Voice calling on every client**, terminal ones included — a custom SFU, an embedded TURN server, noise
  suppression, echo cancellation, AGC, adaptive bitrate. Video and screen-share are deferred, but seamed
  now so they are additive when they land.
- **BYOK end-to-end encryption**, opt-in, text-only and `DM`-only: a Signal-style double ratchet plus a
  custom device-linking flow. Gated behind a hard external-cryptographic-review release gate before it is trusted
  with real conversations.
- **DMs, group DMs, presence and invites.**
- **Public matchmaking** — guild-less ephemeral topic channels paired for voice and text, a "recently met"
  list, mutual friend requests, per-user blocks and mutes.
- **Chat power features** — Deep Work status with an `@urgent` bypass and optional offline email fallback,
  message tagging, in-channel whispers, regex notification filters, bandwidth toggles.
- **Per-guild custom emoji** and **incoming webhooks**, on every instance.
- **Developer tooling** — code block copy and fold, a shell pane running your own shell, local bot
  automation, shell piping, GitHub-aware and generic link previews, and a client-side WASM plugin system:
  sandboxed, capability-gated, headless by design.
- **P2P file transfer**, opt-in per transfer and consent-gated before any IP address is exposed.
- **Moderation** — an Instance Admin tier, platform-wide bans, a unified reports system, registration
  gating, and instance-wide announcements for maintenance and outages: plain text, capped, confirmed
  before sending, and meant to be rare.
- **Self-hosting infrastructure** — SMTP and automatic HTTPS, both real and both deployment-time opt-outs.
  An instance runs fine with neither configured.

---

## Compared to Discord — the plan

Norite borrows Discord's shape deliberately — guilds, channels, roles, a gateway protocol built on the
same ideas — because that shape works and relearning it buys nobody anything. What follows is where it
goes somewhere else. The first three already hold in their first form — a terminal client you can talk in,
an instance you can host, and the source in front of you. The rest is what the plan is for.

- **The terminal as a real client, not a curiosity.** A full-screen TUI with pane splitting and chorded
  keybindings, and a scriptable CLI with `--json` on every verb. Voice calls from the command line today,
  and from the TUI once its call screen lands.
- **You can run it yourself.** Your instance, your database, your data, your rules on retention.
- **It is free software.** You can read it, patch it, fork it, and audit what the server does with your
  messages.
- **End-to-end encryption for text DMs**, BYOK and opt-in, behind an external cryptographic review gate.
- **Deep Work status** with an `@urgent` bypass and an optional offline email fallback — a way to be
  genuinely unreachable without being unreachable in an emergency.
- **Regex notification filters**, evaluated server-side, instead of a fixed keyword list.
- **Local bot automation.** Scripts running on your own machine as your own account, bounded by a token
  you scope, with no application registration and no hosted bot.
- **A sandboxed client-side plugin system**, capability-gated and supported rather than tolerated.
- **In-channel whispers, message tagging, and bandwidth toggles** for constrained connections.

Where Discord is ahead, and will stay ahead for a long time: video and screen-share are deferred here,
there are no mobile clients planned for v1, and there is no ecosystem and no user base. Today Norite does
text in guild channels and voice calls from the command line, and nothing else: no DMs, no presence, no
screen for a call. Discord also end-to-end encrypts every voice and video call by default; Norite's
end-to-end encryption covers text DMs only.

---

## Running it locally

Requires a container runtime, [`just`](https://github.com/casey/just), and Go for the test and lint
recipes.

```bash
just dev          # the whole stack via docker-compose, backend rebuilt on save
just test         # every Go module's tests, in parallel
just test-short   # unit tests only, no container runtime required
just lint
```

`just dev` brings up Postgres, Valkey, Mailpit and the backend, and needs no local Go toolchain — the
backend builds inside the container. Mailpit is a real SMTP server that accepts everything and delivers
nothing, so verification and password-reset mail is readable at `http://localhost:8025` without
configuring a provider. The backend itself listens on `127.0.0.1:8080`.

`just test` needs a running container runtime: the backend's integration tests bring up a real Postgres
through testcontainers. Use `just test-short` on a machine without one.

The backend is configured entirely through `NORITE_*` environment variables — see
[`.env.example`](.env.example) for the full list. It applies its embedded migrations on startup, holding a
Postgres advisory lock so two processes never race, and `GET /api/v1/healthz` returns 200 only once that
has completed.

To use what this builds rather than develop it, see [Trying the alpha](docs/trying-the-alpha.md).

---

## Deployment shapes

Two independent deployments of the same codebase, with no shared infrastructure and no multi-tenancy
between them:

- **The public flagship** — the open instance the author operates, on Kubernetes, with optional per-user
  subscription perks.
- **Your own instance** — self-hosted, wherever and however you like.

Both get the same product, the same support commitment and the same quality bar. Neither is a
reduced-effort version of the other.

The roadmap will look like it disagrees with that, so it is worth saying why it does not: Phase P spends
twelve milestones on the Kubernetes track, while self-hosting has `M96` plus bare-metal and systemd
documentation. That gap is deployment complexity, not importance — a public instance is the one deployment
that needs real horizontal scale and high availability, which is what those twelve milestones buy. See
[ADR 0021](docs/adr/0021-flagship-kubernetes-deployment.md).

There is no federation and no "platform operator" tier. Every instance stands alone and is managed by its
own Instance Admin.

Nothing in Norite is sold as a license. What is commercially available needs no grant: subscription perks
on the public flagship, and paid support, hosting or managed instances for anyone who wants them.

---

## Tech stack

**Backend** — Go; `chi` for routing; `sqlc` and `pgx` for database access, no ORM; a WebSocket gateway on
`coder/websocket`; PostgreSQL. Valkey, the BSD fork of Redis, is reserved for horizontal scale-out and
distributed rate limiting; single-process instances never activate it.

**CLI** — Go, `urfave/cli` v3: nested subcommands, `--json`, `--help`, shell completions.

**TUI** — Go, Bubble Tea with Lip Gloss and Bubbles, plus its own pane and split engine, Emacs-style
chorded keybindings, and inline images where the terminal supports them.

**Native GUI** — Go, [Gio](https://gioui.org): immediate-mode, GPU-rendered, hand-built widgets for tight
memory control.

**Daemon** — Go; `wazero` for the WASM plugin sandbox, `zalando/go-keyring` for credential storage,
`pelletier/go-toml` v2 for the shared config file.

**Voice-worker** — Go, without cgo: libopus compiled to WebAssembly and run under `wazero`, and capture in
pure Go on each OS; RNNoise and WebRTC's Audio Processing Module, for noise, echo and gain, run in
WebAssembly beside the codec. It is the one binary where cgo is permitted, and it uses none.

**Web SPA** (later) — React, TypeScript, Vite, TanStack Query, Zustand, Tailwind and shadcn/ui.

[`docs/architecture.md`](docs/architecture.md) has the rationale behind each choice, and
[`docs/adr/`](docs/adr/) records the contested ones individually.

---

## Documentation

- [`docs/architecture.md`](docs/architecture.md) — the canonical architecture: data model, permission
  system, daemon and client design, voice architecture, gateway protocol, REST API, security and
  performance deep dives, and the tensions this design knowingly accepts.
- [`docs/roadmap.md`](docs/roadmap.md) — the dependency-ordered milestone sequence, `M0`–`M125`.
- [`docs/design/tui/`](docs/design/tui/) — the terminal client's normative design: 27 screens with stable
  ids, the keymap, the design tokens, and an illustrative HTML mock of most of them.
- [`docs/adr/`](docs/adr/) — Architecture Decision Records.
- [`docs/security-ledger.md`](docs/security-ledger.md) — every security finding the project rejected, and the
  condition that would reopen it.
- [`docs/trying-the-alpha.md`](docs/trying-the-alpha.md) — running an instance and joining it from other
  machines, with [a guide for Windows](docs/trying-the-alpha-on-windows.md).
- [`docs/voice-calls.md`](docs/voice-calls.md) — using calls, what they need, and how they work.
- [`CLAUDE.md`](CLAUDE.md) — a fast-loading project summary and the non-negotiable engineering rules, for
  human contributors and AI coding agents alike, with a `CLAUDE.md` beside each module holding the
  conventions its milestones settled.

---

## Contributing

**Issues, bug reports and questions are welcome.** Open one freely — no formality attached.

Pull requests are welcome too. What is asked of them depends on which module they touch, because the two
halves of the repository carry different constraints:

- **`daemon/`, `cli/`, `gui/`** — a `Signed-off-by` line certifying you wrote the patch and can submit it
  under the AGPL. You keep your copyright. That is the whole ask.
- **`backend/`** — a copyright assignment as well. The backend deliberately carries no copyleft
  dependency, which keeps its licensing an open question the author can still answer; a single
  contribution held by someone else would close it permanently. [ADR 0032](docs/adr/0032-agpl-license.md)
  has the reasoning.

[`CONTRIBUTING.md`](CONTRIBUTING.md) has the reasoning and the sign-off text; the assignment itself is not
drafted yet, so say so in your pull request and it will be provided. Contributors are credited either
way — this is about who can make licensing decisions, not about who wrote what.

Norite is built by one person, so please open an issue before a large pull request. A change that does not
fit the direction in [`docs/architecture.md`](docs/architecture.md) is better discussed than written.

---

## Security

Please do not report vulnerabilities in public issues. [`SECURITY.md`](SECURITY.md) describes the private
reporting path and how disclosure is coordinated.

Norite has not been reviewed by a third party. The end-to-end encryption work carries a hard release gate
requiring an external cryptographic review before it is trusted with real conversations.

**The APT, RPM and pacman repositories** at `https://alexnex31.github.io/packages`, from v0.1.1, are signed
with the key whose fingerprint is **`957766F18D782E9296272EBF390A66B4FAC33217`**. The same fingerprint is
in [that repository's README](https://github.com/Alexnex31/packages); a key that does not match both is
not this project's. The key never enters this repository, and the packages are signed only after their
release's cosign signature has been verified ([ADR 0035](docs/adr/0035-package-managers.md) §5).

---

## License

Copyright (C) 2026 Alexandre Duffez

Norite is free software: you can redistribute it and/or modify it under the terms of the GNU Affero
General Public License as published by the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

Third-party components keep their own license terms. Each binary embeds the full notices for the modules
it actually links — `norite licenses` prints the CLI's, `norite-daemon -licenses` the daemon's and
`norite-voice -licenses` the voice program's — and every
release archive carries them as `THIRD-PARTY-NOTICES.txt` alongside the binary.

The name "Norite" and the project's branding are not licensed under the AGPL. Under section 7(e), no
permission is granted to use them for forks or derivative services in a way likely to cause confusion.

**So, to be plain about forking:** go ahead. Fork it, self-host it, modify it, run it for other people —
the AGPL grants all of that and it is meant sincerely. The one thing that is not on the table is the name.
Ship your fork under your own, and everything else is yours.

The full license text is in [`LICENSE`](LICENSE). The reasoning behind this choice, and what it means for
running your own instance, is in [ADR 0032](docs/adr/0032-agpl-license.md).