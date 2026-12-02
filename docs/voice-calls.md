# Voice calls

How to use calls, what they need from your machine and from the instance, and how they work inside. Calls
are joined from the command line for now: the full-screen client draws them in a later milestone (`M54`).

## Joining and leaving

A call lives in a **voice channel**. Its owner creates one like any channel:

```sh
norite channel create GUILD-ID --name lounge --type voice
```

`norite channel list GUILD-ID` shows its id, beside the word `voice`. Then:

```sh
norite voice join CHANNEL-ID    # join the call
norite voice status             # who is speaking, and how the call is doing
norite voice leave              # leave it
```

One call at a time: joining another channel leaves the one you are in. A voice channel also holds messages
of its own, sent and read like any channel's (`norite message send CHANNEL-ID --content "…"`).

## During a call

| Command | What it does |
| --- | --- |
| `norite voice mute`, `unmute` | Mute yourself, for everybody in the call. Unmuting undeafens you too. |
| `norite voice deafen`, `undeafen` | Hear nobody and be heard by nobody. |
| `norite voice local-mute USER-ID`, `local-unmute` | Stop hearing somebody, for you alone. Nobody is told; `norite report user` reports somebody, separately. |
| `norite voice streams 1`…`19`, or `all` | Hear at most that many people at once, to spare a weak connection. |
| `norite voice mode voice` | Be heard whenever you speak, and send nothing between your sentences. The default. |
| `norite voice mode push-to-talk` | Be heard only while you hold a key, Ctrl+Shift+Space unless `--key` names another. It works whatever window is in front, and is held only while the call lasts. |
| `norite voice processing --echo-cancellation off` | Turn echo cancellation, noise suppression (`--noise-suppression`) or automatic gain (`--auto-gain`) off or on. |

Each setting is kept in `~/.config/norite/config.toml` under `shared.voice`, so it holds for every call,
and applies to the call you are in at once. Every command takes `--json`.

## Your microphone and speakers

`norite voice status` says how each device is doing: on, refused, absent, or waiting on a question your
operating system asked. One failing leaves the call up, so you can still listen or still speak.

- **Windows** asks nothing. A refused microphone is the setting *Settings → Privacy & security →
  Microphone → Let desktop apps access your microphone*.
- **macOS** asks once, for `norite-daemon`, the first time a call opens the microphone. A refusal is undone
  in *System Settings → Privacy & Security → Microphone → norite-daemon*.
- **Linux** asks nothing. A call needs you to be logged in at the machine, since that is what gives a
  program its sound devices; over SSH alone it has none, and the status says so.
- **Push-to-talk on Linux** goes through the desktop's shortcut portal, which may ask once and let you pick
  another key, or through X11. On macOS the key needs Ctrl or Cmd.

A call follows your default device on Windows and macOS when you plug a headset in or take it out.

## When a call is lost

A call lost to a crash, a restart of the daemon or of the instance, or a dropped network comes back by
itself, within a minute, as it was: muted if you had muted yourself, with the people you had muted still
muted. Nothing comes back after you left, after a moderator or the instance ended your call, or more than a
minute later. `norite daemon stop` leaves the call first. `norite voice status` says when a call was joined
again, and why.

## For whoever runs the instance

- **Ports.** Calls need UDP 3479 open to the world, where every call's audio arrives, and UDP and TCP 3478,
  a relay for people whose network refuses UDP. `[voice]` in `instance.toml` changes them, and
  [`contracts/instance-config.toml`](../contracts/instance-config.toml) explains each setting, among them
  TURN over TLS and the address to announce behind a NAT.
- **The relay is offered only with `public_base_url` set**, since clients reach it by that name; the
  installer sets it from `--url`.
- **Without calls.** `install-server.sh --no-voice`, the setup's question answered no, or `enabled = false`
  under `[voice]` and a restart: nothing listens on those ports, clients say the instance runs no voice
  server, a join is refused, and voice channels stay, listed `voice (off)`, with their messages.
- **Who may join and speak** are permission bits a role or a channel grants, connect and speak among
  them ([`architecture.md`](architecture.md) §2 lists them), and a moderator can mute or deafen a member in
  a call. A call holds 20 people at most.

## How a call works

- **Your machine.** The daemon starts a program of its own for each call, `norite-voice`, and stops it when
  the call ends, so a problem with audio ends the call and never your messages. It is given nothing of your
  sign-in.
- **Joining.** The daemon asks the instance over the connection it already holds. The instance checks you may
  connect to that channel, makes room for you on its voice server, and answers with what `norite-voice`
  needs, the relay's credentials among it.
- **The voice server** forwards each person's audio to the others without decoding it. Each listener
  receives on one slot for everybody else in the call, so everyone who speaks is heard.
- **Your audio** is captured, cleaned and encoded on your machine: echo cancellation, noise suppression and
  automatic gain, then the Opus codec, all of them compiled to WebAssembly, so a malformed packet from
  somebody else is held inside the one decoder it reaches. Mouth to ear takes about 70 ms on your machine,
  plus the network.
- **A slow connection lowers the bitrate, never the voices heard.** Your sending follows what your uplink
  carries. When a listener's downlink cannot carry everybody, the whole call is sent at a lower bitrate,
  never under 32 kbps a voice, and back to the channel's own (128 kbps by default) once it can.
  `norite voice status` says so while it does.
- **Encryption.** Audio is encrypted between your machine and the instance's voice server (DTLS-SRTP), not
  end to end: whoever runs the instance could hear a call. End-to-end encryption covers text DMs only.

The design, with its reasons, is in [`architecture.md`](architecture.md) §6 and ADRs
[0023](adr/0023-voice-connection-authentication.md), [0034](adr/0034-mic-permission-and-global-hotkey.md) and
[0036](adr/0036-opus-in-webassembly.md).
