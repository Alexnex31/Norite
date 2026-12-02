# Trying the alpha on Windows

This guide is for joining an instance somebody else runs, from a Windows PC: with the invite link you were
sent, one line in PowerShell takes you to their guild. Running the instance itself is in [Trying the
alpha](trying-the-alpha.md), whose [words](trying-the-alpha.md#the-words-this-guide-uses) this guide uses.
It is for `v0.2.0` and later.

**Windows is the platform tried least.** The installer, `norite setup`, an invite link, the updater and
voice calls have run in a Windows 11 virtual machine. If a step fails, its output and the daemon's log are
exactly what is worth reporting as a [GitHub issue](https://github.com/Alexnex31/Norite/issues).

## Contents

- [What you need](#what-you-need)
- [Install, and join with the link](#install-and-join-with-the-link)
- [Talk](#talk)
- [Everyday things](#everyday-things)
- [Details](#details): [what the installer does](#what-the-installer-does), [getting the programs by
  hand](#getting-the-programs-by-hand), [`norite setup` by hand](#norite-setup-by-hand) and [when something
  goes wrong](#when-something-goes-wrong)

## What you need

- **Windows 10 or 11**, 64-bit, Intel, AMD or ARM.
- **[Windows Terminal](https://aka.ms/terminal)**, the default on Windows 11 and free from the Microsoft
  Store on Windows 10. Every command here is typed into a **PowerShell** tab in it, not cmd.
- **The invite link** you were sent, such as `https://chat.example.com/join#PGTQRBXGTCDFFWBH`.
- **An instance invite code** too, only if the instance takes new accounts by invite: ask its
  administrator.

## Install, and join with the link

In PowerShell:

```powershell
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/Alexnex31/Norite/main/scripts/install.ps1))) -Invite 'INVITE-LINK'
```

Without a link, the short form is enough:

```powershell
irm https://raw.githubusercontent.com/Alexnex31/Norite/main/scripts/install.ps1 | iex
```

The installer puts the programs in `%LOCALAPPDATA%\Programs\Norite` and on your `PATH`, starts the
background **daemon** that keeps you connected, as a task that starts it at every logon with no window and
no administrator rights, and runs `norite setup`, which asks:

1. **whether the instance the link names is the one you meant.** Your password goes there, so look at the
   address before pressing Enter;
2. **whether you already have an account there.** If not, you pick a username (your public `@handle`),
   give an email address (to sign in with, seen by nobody else) and a password (12 characters or more,
   invisible as you type it, on purpose), and the instance invite code if the instance asks for one;
3. **whether to join the guild** the link leads to, once it has shown it.

Run on a PC whose daemon is not running, `norite setup` also asks whether to keep it running; Enter says
yes.

On an `http://` instance it warns that your password crosses the network unencrypted, which is expected on
a home network or inside a VPN. Your sign-in is kept in the **Credential Manager**. `norite setup` is safe
to run again: every step already done is said and skipped.

## Talk

Open a new PowerShell tab, so it finds the programs on your `PATH`, and run:

```powershell
norite
```

The client opens full-screen on the home screen, which lists your guilds and their text channels. Move to
a channel with the arrow keys and press Enter: you see its last fifty messages, and new ones as they are
sent. Type a message and press Enter to send it.

| Key | What it does |
| --- | --- |
| Enter | Home: open the selected channel, or look up the invite in the box and then join. Channel: send. |
| ↑ ↓ | Move through the guilds and channels. |
| PgUp, PgDn | Scroll the channel. |
| Escape | Leave a channel for the home screen; clear the invite box. |
| Ctrl+V | Paste. |
| Ctrl+X, then Ctrl+C | Quit. Ctrl+C alone never quits. |

**To join another guild**, paste its link into the box on the home screen with Ctrl+V and press Enter
twice. **Calls** are joined with `norite voice join CHANNEL-ID`; [Voice calls](voice-calls.md) says how they
work. Everything else is a command too: `norite guild list`, `norite message list CHANNEL-ID`, and
`norite --help` for the rest.

## Everyday things

- **Updates install themselves.** Once a day the daemon looks for a release, verifies its signature on your
  PC and installs it. `norite update status` says where that stands, and `norite update mode notify` makes
  it ask first. **Installed with Scoop**, it is Scoop's to update, and Scoop refuses while the daemon runs:
  `norite daemon stop`, `scoop update norite`, then `norite daemon start`. **The winget package is not ready
  yet**: install with the line above.
- **Signing out**: `norite logout`.
- **Removing it**: run the installer again with `-Uninstall`. Your account stays on the instance.
- **Where things are**:

  | What | Where |
  | --- | --- |
  | The programs | `%LOCALAPPDATA%\Programs\Norite` |
  | The daemon's state and its log, `daemon.log` | `%LOCALAPPDATA%\Norite\`; `norite logs tail` prints the log's newest lines |
  | Your sign-in | Credential Manager → Windows Credentials, an entry named `norite:` and the instance URL |
  | The daemon's task | Task Scheduler (`taskschd.msc`) → "Norite Daemon" |

---

## Details

### What the installer does

- **A download is checked before it is installed**: the archive must match the release's `checksums.txt`,
  and with [cosign](https://docs.sigstore.dev/cosign/system_config/installation/) installed, that file's
  signature is verified too. Without cosign it says the signature was not checked.
- **The daemon starts at every logon** as a Task Scheduler task, in a console nobody sees, which is how
  Windows still tells it you are signing out. `-NoAutoStart` starts it for this session only, and
  `-ShowConsole` gives it a window showing its log, for testing.
- **Options need the longer form**, since `irm | iex` carries none: `-Instance URL`, `-NoAccount`,
  `-Uninstall` and the rest, which `Get-Help .\scripts\install.ps1 -Detailed` lists.
- **From a checkout, with Go installed, it builds that checkout.** Windows runs no downloaded script file by
  default, so allow it for this one window first:

  ```powershell
  Set-ExecutionPolicy -Scope Process Bypass
  .\scripts\install.ps1
  ```

### Getting the programs by hand

Three programs, kept together in one folder: `norite.exe`, the command line and the client;
`norite-daemon.exe`, the background program it talks to; and `norite-voice.exe`, which the daemon starts for
a call.

**From a release.** The [releases page](https://github.com/Alexnex31/Norite/releases) has
`norite_VERSION_windows_amd64.zip`, or `…_arm64.zip` for an ARM PC. Download it with `checksums.txt` and
`checksums.txt.sigstore.json`, and check it before running anything: the release notes give a `cosign
verify-blob` command (on one line in PowerShell, or with a backtick, `` ` ``, ending each line instead of a
backslash), which should print `Verified OK`; then

```powershell
(Get-FileHash .\norite_VERSION_windows_amd64.zip).Hash.ToLower()
Select-String "windows_amd64.zip" .\checksums.txt
```

must print the same long hexadecimal string. Unpack it with `Expand-Archive .\norite_VERSION_windows_amd64.zip
-DestinationPath $HOME\norite`.

**From a checkout**, with [Git](https://git-scm.com/download/win) and [Go](https://go.dev/dl/) 1.26 or
newer, in PowerShell from the repository's folder:

```powershell
$env:CGO_ENABLED = "0"; $env:GOWORK = "off"
mkdir bin -Force
cd cli;        go build -trimpath -o ..\bin\norite.exe .\cmd\app
cd ..\daemon;  go build -trimpath -o ..\bin\norite-daemon.exe .\cmd\daemond
cd ..\voiceworker; go build -trimpath -o ..\bin\norite-voice.exe .\cmd\norite-voice
cd ..\bin; .\norite.exe about
```

The repository's `just` recipes run through bash and are not for Windows. Programs copied from another
machine may be blocked by Windows: `Unblock-File .\norite.exe, .\norite-daemon.exe, .\norite-voice.exe`
once, in their folder. To type `norite` from anywhere, add the folder to your user `PATH`:

```powershell
$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
[Environment]::SetEnvironmentVariable("Path", "$userPath;$HOME\norite", "User")
```

### `norite setup` by hand

`setup` runs these in turn, and each works alone, from a script or to change one thing later:

1. **`norite register --instance INSTANCE-URL`** creates the account, with `--invite-code CODE` where the
   instance asks for one. `INSTANCE-URL` is the link up to `/join`.
2. **`norite daemon install`**, then **`norite daemon start`**, register the daemon as the "Norite Daemon"
   task and start it; `norite daemon status` reports on it. **To run it in a tab instead**, for trying it,
   start `norite-daemon.exe` in a second PowerShell tab and leave it open; Ctrl+C there stops it.
3. **`norite login --instance INSTANCE-URL`** signs in, into the Credential Manager.
4. **`norite invite join 'INVITE-LINK'`** joins the guild.

An install the installer did not make is told about a new release and not updated: run the installer to
make it one that updates.

### When something goes wrong

| What you see | What to do |
| --- | --- |
| `sh` is not recognized, or `curl -fsSL …` fails with an `Invoke-WebRequest` error | That was the macOS and Linux line. Use the PowerShell line [above](#install-and-join-with-the-link). |
| `irm` is not recognized | That window is cmd. Open a PowerShell tab and run the line there. |
| `norite` is not recognized | Open a new tab, so it reads the `PATH` the installer set; or run `.\norite.exe` from the programs' folder. |
| Windows says it protected your PC, or the file is blocked | "More info", then "Run anyway"; or `Unblock-File` on the programs. |
| Microsoft Defender quarantines a file | Unsigned Go programs are sometimes flagged by mistake. Build from source if you would rather not trust a binary, and report it. |
| Nothing answers at the instance | `curl.exe INSTANCE-URL/api/v1/healthz` should print `{"status":"ok"}` (type `curl.exe`, not `curl`). If it does not, the cause is usually on the server's side: tell whoever runs it. |
| `this instance takes new accounts by invite` | Ask the administrator for an instance invite code; `setup` asks for it. |
| `the instance did not take the sign-in` straight after `setup` created the account | Open the confirmation mail's link and press Enter. If the address already had an account, press Ctrl+C and `norite login` with its password. |
| `that is for …, and this machine is signed in to …` | The link names another instance than this PC's. Nothing was sent; check the link. |
| `stopped waiting: …`, then `Join it later` | The daemon was not signed in yet; the line says why. `norite daemon status`, then the `invite join` command the line ends with. |
| `the daemon is not running` | `norite daemon start`. |
| `not found` for an invite | Mistyped, expired, revoked or used up, which look the same on purpose. Ask for a new one. |
| The screen looks garbled | Use Windows Terminal rather than the old console window, and make it larger. |
| Anything else | The command's output and what `norite logs tail` prints, in a [GitHub issue](https://github.com/Alexnex31/Norite/issues). Neither holds your password or tokens, but the log names your instance, your username and your Windows account's folder: remove what you would rather not post. |
