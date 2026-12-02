# Trying the alpha

This guide takes you from nothing to two or more people talking in Norite, each on their own computer. One
machine runs the **server**, which everybody connects to; every person, the server's owner included if
they want to talk, runs the **client** on their own machine.

Set aside about half an hour for the server and a few minutes for each person after that: once there is a
guild, everybody else needs one link and one command. Everything is typed in a terminal; nothing here needs
a graphical interface.

**What you get is small on purpose**: text conversations in guild channels, drawn live in a terminal client,
and voice calls from the command line, which [Voice calls](voice-calls.md) explains. [What does not work
yet](#what-does-not-work-yet) lists the rest, so nobody spends an evening finding it.

**This is for `v0.2.0` and later.** It is not production self-hosting, which is milestone `M96`'s and will
replace this guide, and nothing here comes with a support commitment: before `1.0.0`, a new MINOR version
may need you to start over, and its release notes say when.

## Contents

- [The short version](#the-short-version)
- [Before you start](#before-you-start)
- [1 — The server](#1--the-server)
- [2 — Your machine, a guild and an invite link](#2--your-machine-a-guild-and-an-invite-link)
- [3 — Everybody else: one link](#3--everybody-else-one-link)
- [4 — Talking](#4--talking)
- [Everyday things](#everyday-things)
- [Details](#details), for when you want to know more or do it by hand:
  [what the installers do](#what-the-installers-do), [getting the programs by
  hand](#getting-the-programs-by-hand), [HTTPS behind a proxy](#https-behind-a-proxy), [the server by
  hand](#the-server-by-hand), [`norite setup` by hand](#norite-setup-by-hand), [when something goes
  wrong](#when-something-goes-wrong) and [what does not work yet](#what-does-not-work-yet)

## The short version

On the server machine, Linux with systemd:

```sh
curl -fsSL https://raw.githubusercontent.com/Alexnex31/Norite/main/scripts/install-server.sh |
    sh -s -- --url http://192.168.1.20:8080 --docker-postgres
```

On your own machine, macOS or Linux, then a guild, a channel and an invite link:

```sh
curl -fsSL https://raw.githubusercontent.com/Alexnex31/Norite/main/scripts/install.sh | sh
norite guild create --name "Tea Room"
norite channel create GUILD-ID --name general
norite invite create CHANNEL-ID
```

On everybody else's machine, with the link that printed:

```sh
curl -fsSL https://raw.githubusercontent.com/Alexnex31/Norite/main/scripts/install.sh | sh -s -- --invite 'INVITE-LINK'
```

Then `norite` opens the client. The rest of this guide is the same, a step at a time.

## Before you start

### The words this guide uses

- **Instance**: one Norite server and everything on it. An account on one instance means nothing to
  another.
- **The instance URL**: the address everybody uses to reach the server, such as `http://192.168.1.20:8080`
  or `https://chat.example.com`.
- **Administrator**: the account that runs the instance, created once, on the server machine.
- **Guild**: a group with its own channels and members, what Discord calls a server. Anybody with an
  account can create one.
- **Channel**: a place inside a guild where people talk. A text channel holds messages; a voice channel holds
  a call and messages of its own.
- **Two kinds of invite**, easy to confuse:
  - an **instance invite** lets somebody *create an account*, and is needed only when the instance's
    registration is `invite`. The administrator makes it, on the server machine.
  - a **guild invite** lets somebody with an account *join a guild*. Its owner makes it, from any machine,
    and it comes as a **link** naming the instance: `https://chat.example.com/join#CODE`.

  A guild invite never creates an account on an `invite` instance: that is the administrator's choice.

### Choose how people will reach the server

Decide the instance URL first: the server is set up around it. The server answers plain HTTP on port 8080
and does not do HTTPS by itself. There are two workable shapes.

**A — everybody on one network.** A home or office network, or a VPN such as
[Tailscale](https://tailscale.com/) or WireGuard that puts everybody's machines on one private network.

- The instance URL is `http://`, the server machine's address on that network and `:8080`, such as
  `http://192.168.1.20:8080`. On Linux, `ip -4 addr` shows the machine's addresses; on Tailscale,
  `tailscale ip -4`.
- Passwords cross the network unencrypted, and the client says so each time. Inside a VPN that is fine, the
  tunnel encrypts everything; on a network where you do not trust everybody, use B.

**B — over the internet, with HTTPS.** A domain name pointing at the server machine, and a reverse proxy
on it that handles HTTPS. The instance URL is `https://chat.example.com`. [HTTPS behind a
proxy](#https-behind-a-proxy) has the proxy's configuration.

**The server's firewall** must let people reach:

| | Shape A | Shape B |
| --- | --- | --- |
| The instance | TCP 8080 | TCP 80 and 443, and *not* 8080 |
| Voice calls | UDP 3479, and UDP and TCP 3478 | the same, to the server itself |

With `ufw`, for shape A: `sudo ufw allow 8080/tcp`, `sudo ufw allow 3479/udp`, `sudo ufw allow 3478`.
**A machine that cannot open those UDP ports** can run without calls: `--no-voice` below. Nothing then
listens on them, and voice channels keep their text.

## 1 — The server

On the server machine, Linux with systemd:

```sh
curl -fsSL https://raw.githubusercontent.com/Alexnex31/Norite/main/scripts/install-server.sh |
    sh -s -- --url INSTANCE-URL --docker-postgres
```

- `--docker-postgres` starts a Postgres database in Docker for it, with a generated password. Without it,
  the script asks how to reach a Postgres you already have (version 15 or newer).
- `--behind-proxy`, for shape B, when a reverse proxy or a tunnel on the same machine handles HTTPS.
- `--no-voice`, to run without calls.
- `--registration open` or `invite` decides who may create an account. The default is `invite` for an
  `https://` URL, where anybody on the internet could otherwise sign up, and `open` otherwise.

It installs the programs in `~/.local/bin`, writes the instance's configuration in `~/norite-instance`,
starts the server as a service of your account, and asks for the **administrator's** username, email and
password. Nothing needs root. Its last lines say what to do next.

**Check from another machine** that the server can be reached:

```sh
curl INSTANCE-URL/api/v1/healthz
```

It should print `{"status":"ok"}`. If nothing answers, the firewall, the proxy or the address is in the
way, and nothing after this will work until it does.

**If the registration is `invite`**, make an instance invite for each person who needs an account:

```sh
norite instance invite create --config ~/norite-instance/instance.toml
```

## 2 — Your machine, a guild and an invite link

Whoever starts the guild does this on their own machine; often the administrator, but anybody with an
account can. On macOS or Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/Alexnex31/Norite/main/scripts/install.sh | sh
```

On Windows, [Trying the alpha on Windows](trying-the-alpha-on-windows.md) has the line. The installer
installs `norite`, starts the background **daemon** that keeps you connected, which from then on starts
whenever you log in, and runs `norite setup`, which asks:

1. **the instance URL**;
2. **whether you already have an account there**. The administrator does. Anybody else picks a username
   (their public `@handle`), gives an email address (to sign in with, seen by nobody else) and a password
   (12 characters or more), and, on an `invite` instance, the instance invite.

Every step already done is said and skipped, so `norite setup` is safe to run again. Run on a machine whose
daemon is not running, it also asks whether to keep the daemon running whenever you log in; Enter says yes.

Then create a guild and a channel, and invite people:

```sh
norite guild create --name "Tea Room"
```

```
365082143254118400  Tea Room
  owner:       365082065139400704
  description: -
  recording:   off
  created:     2026-10-04 12:26
```

The number first on the line is the guild's id; commands take ids like it. A new guild has no channels:

```sh
norite channel create 365082143254118400 --name general
norite channel create 365082143254118400 --name lounge --type voice
```

```
365082149730123776  text        general
  topic:    -
  position: 0
365082151280054272  voice       lounge
  topic:    -
  position: 0
```

```sh
norite invite create 365082149730123776
```

```
PGTQRBXGTCDFFWBH  into channel 365082149730123776  0 uses  expires 2026-10-11 12:26  by alice (@alice) 365082065139400704
  link  http://192.168.1.20:8080/join#PGTQRBXGTCDFFWBH
```

**Send the link.** It names the instance and the guild, so it is all anybody needs. It is not a password,
but whoever has it can join, so do not post it publicly. It lasts a week by default; `--expires-in` and
`--max-uses` change that, and `norite invite list GUILD-ID` and `norite invite revoke CODE` manage them.
`norite guild list` and `norite channel list GUILD-ID` show the ids again whenever you need them.

## 3 — Everybody else: one link

Each other person, on their own machine, with the link and nothing else. On macOS or Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/Alexnex31/Norite/main/scripts/install.sh | sh -s -- --invite 'INVITE-LINK'
```

On Windows, in PowerShell:

```powershell
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/Alexnex31/Norite/main/scripts/install.ps1))) -Invite 'INVITE-LINK'
```

With Norite already installed, by a package manager or otherwise: `norite setup 'INVITE-LINK'`. Keep the
quotes. `setup` shows the instance the link names and asks whether it is the one you meant, since your
password goes there; creates your account or signs you in; and shows the guild the invite leads to and
joins it when you say yes.

Opened in a browser, the link shows a page with these same instructions.

## 4 — Talking

Run `norite` with no arguments. It opens full-screen on the home screen, which lists your guilds and their
text channels:

```
Norite · signed in as @bob

YOUR GUILDS
  Tea Room
  › # general

REDEEM AN INVITE
  › paste an invite code or link
  RET looks the invite up; RET again joins

RET open · C-n/C-p move · C-x C-c quit · norite about
```

Move to a channel with the arrow keys and press Enter. It shows its last fifty messages, newest at the
bottom, and new ones as they are sent. Type and press Enter to send.

| Key | What it does |
| --- | --- |
| Enter | Home: open the selected channel, or look up the invite in the box and then join. Channel: send. |
| ↑ ↓, or `C-n` `C-p` | Move through the guilds and channels. |
| PgUp, PgDn | Scroll the channel. |
| Escape | Leave a channel for the home screen; clear the invite box. |
| `C-x` then `C-c` | Quit. (`C-x` means hold Control and press x.) `C-c` alone never quits. |

**To join another guild**, paste its link into the box on the home screen and press Enter twice.

**Calls** are joined from the command line, `norite voice join CHANNEL-ID`; [Voice calls](voice-calls.md)
says how they work. **Everything else is a command too**, with `--json` for scripts: `norite message list
CHANNEL-ID`, `norite message send CHANNEL-ID --content "text"`, and `norite --help` for the rest.

## Everyday things

- **Signing out**: `norite logout`. `norite login` with another account switches to it.
- **Updates**: a client the installer put in keeps itself up to date on Linux and Windows: once a day the
  daemon looks for a release, verifies its signature on your machine and installs it. On macOS it tells you
  and the installer, run again, installs it. A package manager's install is updated by that package
  manager. The server is updated by running `install-server.sh` again: it keeps the configuration and the
  database. `norite update status` says where a client stands.
- **Backing up the server**: the database and `~/norite-instance/instance.toml`; either without the other
  is not a working instance. The configuration holds the instance's signing key and the database password:
  keep the copy private.
- **Removing it**: on a person's machine, run the installer again with `--uninstall` (`-Uninstall` on
  Windows). On the server: `systemctl --user disable --now norite-server`, then delete `~/norite-instance`,
  the database, and the programs in `~/.local/bin`.

---

## Details

Everything above, explained, and how to do each part by hand.

### What the installers do

- **Nothing needs root.** The programs go in `~/.local/bin` (on Windows `%LOCALAPPDATA%\Programs\Norite`),
  the instance in `~/norite-instance`, and the daemon and the server run as services of your own account.
  The server script asks systemd to keep its service running after you log out ("lingering"); where that is
  refused, it says so and gives the one `sudo` command.
- **A download is checked before it is installed.** Each archive must match the release's `checksums.txt`,
  and with [cosign](https://docs.sigstore.dev/cosign/system_config/installation/) installed, that file's
  signature is verified too. Without cosign the script says plainly that it was not checked;
  `--require-signature` makes that a failure instead.
- **Running one again is an upgrade**: the programs are replaced and the daemon or the server restarted. The
  server script leaves an existing `instance.toml`, and so the database and every account, alone.
- **From a checkout they build that checkout**, with Go installed: `./scripts/install.sh` and
  `./scripts/install-server.sh`, with the same options, or `just install` and `just install-server --url
  URL`. Such a build reports the version `dev` and is not checked against the other side's, so keep every
  machine on the same commit.
- **`--help` lists every option**: `--no-daemon`, `--no-account`, `--no-service`, `--version`,
  `--bin-dir` and more.
- **To read a script before running it**, download it, read it, then run it with `sh`.

### Getting the programs by hand

Download from the [releases page](https://github.com/Alexnex31/Norite/releases):

- the **server archive** for the server machine;
- the **client archive** for every machine that will talk. It holds three programs: `norite`, the command
  line and the client; `norite-daemon`, the background program that holds your sign-in and the
  connection; and `norite-voice`, which the daemon starts for a call.

**Check them before running anything.** The release notes give two commands, to run where the archives,
`checksums.txt` and `checksums.txt.sigstore.json` are: `cosign verify-blob` proves the checksums were signed
by this repository's release workflow, and `sha256sum` that your archives match them. `Verified OK` and an
`OK` for each archive mean the files are genuine.

**Keep the client's three programs in one directory**, ideally on your `PATH`, such as `~/.local/bin`.
Installing the daemon records where `norite-daemon` lives, so moving it later means installing it again.

The programs are not code-signed for macOS or Windows yet, so either may warn the first time: on macOS,
allow it under System Settings → Privacy & Security; on Windows, "More info", then "Run anyway".

From a checkout, with Go and [`just`](https://github.com/casey/just), `just build-local` puts the programs
in `./bin/`.

### HTTPS behind a proxy

[Caddy](https://caddyserver.com/) is the simplest proxy, since it obtains and renews a Let's Encrypt
certificate by itself. Its whole configuration (`/etc/caddy/Caddyfile` on most Linux packages) is:

```
chat.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

The firewall allows TCP 80 (how Let's Encrypt checks you own the name) and 443, and not 8080.
`install-server.sh --behind-proxy` sets the server up for this; by hand, it is three settings:

- `--listen-addr 127.0.0.1:8080` to `norite instance init`, so only the proxy on the same machine reaches
  the unencrypted port;
- `--public-base-url https://chat.example.com`, the address the server uses when it names itself;
- `trust_proxy_headers = true` under `[http]` in `instance.toml`. Every request arrives from the proxy,
  so without it the server's rate limits would count everybody as one person.

Another proxy works if it terminates TLS, forwards `X-Forwarded-For` and `X-Forwarded-Proto`, and passes
WebSocket upgrades through: the live connection is a WebSocket at `/gateway`, and without the `Upgrade`
header, signing in works but no message arrives live. Voice calls do not go through the proxy: clients
reach UDP 3479 and UDP and TCP 3478 at the name's address.

### The server by hand

In a directory you keep for the instance, such as `~/norite-instance`:

1. **A Postgres database, version 15 or newer**, empty, with a user that owns it. On 13 or 14 the server
   stops at its first start. With Docker, from a checkout: `docker compose -f docker/docker-compose.yml up -d
   postgres` (user, password and database all `norite`, on `127.0.0.1:5432`). With the system's Postgres:

   ```sh
   sudo -u postgres createuser --pwprompt norite
   sudo -u postgres createdb --owner norite norite
   ```

2. **The configuration**: `norite instance init -o ./instance.toml --public-base-url INSTANCE-URL`. It asks
   for the database, the registration policy and whether to run voice calls, each with a default Enter
   accepts, and writes `instance.toml`, readable by you only. That file holds the instance's signing key and
   the database password: losing it signs everybody out, and anybody who has it can sign in as anybody. It
   documents every setting it writes. Without an `[smtp]` mail relay, new accounts sign in without
   confirming their address and nobody can reset a forgotten password, which is fine among people you know.
3. **The server**: `norite-server -config ./instance.toml`. On its first start it creates its tables, and
   logs `migrations complete — instance is ready`. Closing the terminal stops it: run it in `tmux`, or as a
   service, which is what `install-server.sh` registers (`systemctl --user status norite-server` shows it).
4. **The administrator**, in a second terminal: `norite instance bootstrap --config ./instance.toml`. It works
   once per instance, and proves you run it by signing with the key in `instance.toml`, so nobody who merely
   reaches the server first can claim it.

### `norite setup` by hand

`setup` runs three commands, and each works alone, from a script or to change one thing later:

1. **`norite register --instance INSTANCE-URL`** creates the account. `--invite-code CODE` on an `invite`
   instance, where `norite instance invite create --config ./instance.toml` makes codes on the server
   machine (`--max-uses 1` and `--expires-in 48h` limit one).
2. **`norite daemon install`** registers the daemon with your operating system: a systemd user service on
   Linux, a launchd agent on macOS, a logon task on Windows. It runs as you, never as a system service. On a
   Linux machine you only reach over SSH, `--linger` keeps it running after you disconnect. `norite daemon
   status` and `norite logs tail` say how it is doing.
3. **`norite login --instance INSTANCE-URL`** signs in. The sign-in goes in the operating system's keyring,
   or in a file only you can read where there is none, such as over SSH. `NORITE_PASSWORD` gives a script
   the password; a password is never a flag.

Then **`norite invite join 'INVITE-LINK'`** joins a guild; `norite invite show` says where a link leads
first.

### When something goes wrong

| What you see | What to do |
| --- | --- |
| `curl …/healthz` from another machine hangs or is refused | The request never reaches the server. Check it runs (`systemctl --user status norite-server`), the firewall, and the address. Behind a proxy, the server answers only through it, by design. |
| `{"status":"starting"}` | The server is still creating or upgrading its tables. Wait a few seconds. |
| The server stops right after starting | Its log says why, usually the database: `journalctl --user -u norite-server -n 30`. |
| `the daemon is not running` | `norite daemon start`. `norite logs tail` shows its log. |
| `the daemon is not signed in; run norite login` | `norite setup`, or `norite login --instance INSTANCE-URL`. |
| `that email and password did not match an account` | Check both. With a mail relay, the address may not be confirmed yet; the answer is the same on purpose. |
| `this instance takes new accounts by invite` | Ask the administrator for an instance invite; `setup` asks for it. |
| `the instance did not take the sign-in` straight after `setup` created the account | Open the confirmation mail's link and press Enter. If the address already had an account, press Ctrl-C and `norite login` with its password. |
| `that is for …, and this machine is signed in to …` | The link names another instance than this machine's. Nothing was sent. `norite setup LINK` moves the machine to it, after asking. |
| `stopped waiting: …`, then `Join it later` | The daemon was not signed in yet; the line says why. `norite daemon status`, then the `norite invite join` command the line ends with. |
| `not found` for an invite | Mistyped, expired, revoked or used up, which look the same on purpose. Ask for a new one, and check it is a *guild* invite. |
| `invite create` says the link works only on this machine | You signed in through `localhost`. Sign in with the instance URL everybody else uses. |
| Messages appear only after reopening the channel | Behind a proxy, WebSocket upgrades for `/gateway` are not getting through. |
| A warning that the instance is plain HTTP | Expected in shape A; in shape B, check the URL starts with `https://`. |

Questions and bug reports are welcome as [GitHub issues](https://github.com/Alexnex31/Norite/issues),
with the command's output and what `norite logs tail` prints. A security problem goes through
[`SECURITY.md`](../SECURITY.md) instead, never a public issue.

### What does not work yet

- direct messages and friends;
- presence and typing indicators;
- a screen for a call: calls are commands ([Voice calls](voice-calls.md));
- video;
- more than one channel on screen, and scrolling back past the last fifty messages;
- formatting, attachments and link previews;
- editing, deleting or reacting from the client: `norite message edit` and `delete` work;
- notifications;
- the GUI and the web client;
- password reset, which needs `[smtp]` in `instance.toml`;
- HTTPS without a reverse proxy.
