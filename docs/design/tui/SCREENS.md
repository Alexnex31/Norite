# Screens

27 screens. Most ids have a badge in `mockups.dc.html` (open it and jump to `#1a`, `#2c`, …) — `3f`, `6d`
and `6e` do not, because the mock has not been redrawn since 2026-08-20 and those three were specified
after it. The mock is illustrative and this file wins wherever they disagree, so a missing badge is a gap
in the illustration rather than in the specification.
Every screen shares: 120×40 cells, the 4-column chrome (rail 8 / channels 25 / message flex / members 22,
1 blank cell between), and the 2-row status bar (`7a`). Only deviations are noted per screen.

---

## 1 · Core screens

### 1a — Main layout, idle
**Purpose** the default view: read and post in a guild channel.
**Layout** all four columns, one pane, full chrome.
- **Rail (8 cells)**: `@` direct-messages entry, divider, guild initials (2 letters, active = `accent.fill`
  + `accent`), then `+` at the **foot of the guild list** (`M72a`, the guild directory), divider, `◎`
  discover/matchmaking, spacer, then pinned status glyphs at the bottom
  (`●` daemon health, `♪` voice). Guilds are numbered implicitly for `M-1…M-9`.
- The `+` sits below the last guild rather than in its own rail section, so reaching the end of the guilds
  you have *is* the affordance for finding more. On an account with none the list above it is empty and the
  `+` is the only thing in that region, which is what makes `5b`'s dead end resolve without a second
  screen explaining itself.
- **Channel list (25)**: header `Norite` + `M-1`; sections `▾ TEXT`, `▾ VOICE`, `▾ DIRECT`;
  active channel `accent.fill`; unread channel `text.bright` + count in `danger`; footer row
  `● alex` + presence (`deep work` in `warn`).
- **Message area (flex)**: header `# general` bold + `pane 1 · 214 msgs cached` dim; body bottom-aligned;
  day divider `── Tuesday ──`; author-grouped messages; a webhook message with an `AUTO` badge
  (`bg #4fb570`, text `bg`); inline code as `bg #161b1d` + `warn` text; `lune is typing…` in `text.dim`;
  composer with `accent` border and block cursor.
- **Members (22)**: `MEMBERS — 6` label, role groups (`MAINTAINER — 2`, `ONLINE — 3`, `OFFLINE — 1`),
  presence glyph + name (role color for maintainers), footer noting the viewer's presence mode.

### 1b — DM
**Deviations** channel column becomes `Direct`: a `/ find people…` filter row, then `▾ PINNED`,
`▾ RECENT`, `▾ REQUESTS` (new request marked `new` in `warn`).
- Header: `lune` bold + `◈ e2e · verified` in `ok` + `2 devices` dim.
- One dim notice row above history: encrypted end-to-end; the instance stores ciphertext and cannot read it;
  this device holds the decrypted copy it searches. A newly linked device sees only messages sent after
  linking, because it has no keys for the rest (ADR 0014).
- Attachment row: `▤ keystore-bench.txt  4.1 KB · p2p`.
- Right column becomes **PEER**: name, presence, 6-group fingerprint in `ok`, device list with
  verification, shared guilds, friends-since; footer `C-c f verify keys` / `C-c v call`.
- Composer prompt is `◈` in `ok` instead of `›`.

### 1c — Group DM
**Deviations** channel column gains `▾ GROUPS` (`◇ release-crew`). Header shows `◇ group · 4 people` and,
dim, `encrypted in transit and at rest by the instance`.

**No `◈` on this screen.** E2E is `DM`-only (rule 13, ADR 0014): a group has no pairwise session, and
promising one here would be false. The screen says what is true instead — the instance holds these
messages and can read them, exactly like a guild channel.
- Right column **PEOPLE — 4**: presence + name, a legend row, and each person's shared-DM link
  (`RET opens a 1:1 dm`, which *is* E2E-capable).

### 1d — Settings › keybindings
**Deviations** rail keeps a `⚙` slot at the bottom (active). Channel column becomes settings nav,
grouped `▾ YOU` / `▾ CLIENT` / `▾ MACHINE`; `panes & layout` shows a `switcher` hint;
`daemon` shows `ok`.
- Message area: 3-column table (chord 14 cells / action flex / scope 9 cells), active row `accent.fill`,
  chords in `warn`; destructive `C-x C-c` in `danger`. Below it a **REBIND** box (`accent` border):
  "press a chord…" + cursor, `RET save · ESC cancel`.
- Right column **OVERRIDES — 4**: the chords you have rebound, each with the default it replaced, then a
  source tally (defaults 31 / your overrides 4). Plugins never appear here: they register `M-x` commands,
  not chords (ADR 0015, ADR 0026), so a plugin cannot take a binding from you and a conflict between a
  plugin and a default cannot exist. Binding a chord *to* a plugin command is an override like any other.
  Footer `C-c z revert section` — the global revert, applied to what is focused.

### 1e — Your own profile
**Deviations** settings nav with `profile` active (`edited`); right column is 27 cells (210px).
- Identity block: 8×3-cell avatar box (`accent` border, 2 initials), then `avatar` / `accent` /
  `handle` rows. Accent picker = five 1-cell swatches, selected one outlined.
- Field rows, label column 10 cells: display name (focused, `accent` border + cursor), pronouns, bio
  (2 rows + `108/240` counter), status (`✦` + text), links, timezone.
- **VISIBILITY** group: bio & links / local time / last seen, each with the chosen scope and the
  alternatives in dim. `last seen: nobody` in `danger` + "the daemon never publishes it".
- Right column **PREVIEW — AS OTHERS SEE YOU**: the exact card from `1f`, live; then
  `HIDDEN FROM THIS CARD: last seen · devices · email`. Footer: `C-c C-p preview as a stranger` and
  "synced to the instance".
- Status bar row 1 carries `2 unsaved fields` in `warn`; nav footer shows `unsaved`.

### 1f — Someone else's profile
**Deviations** the card is a **right-anchored overlay over the message area** (38 cells), not a column;
the chat keeps full width behind it, drawn in the dim palette. Member list stays live, with the
subject's row highlighted.
- Card: 7×3-cell avatar (author color), display name, `kadir#7b02 · they/them`, presence + local time,
  `◈ verified · 2 devices`; bio (2 rows); deep-work status row.
- Groups: **IN NORITE** (roles, joined guild, friends since) · **SHARED WITH YOU** (guilds, group DMs, and the
  DM's gateway round-trip `21ms` — messaging is always client↔instance; see ADR 0016 for the one
  peer-to-peer path, file transfer) · **KEY** (fingerprint + "verified by you on jan 4").
- Action grid, 2×2: `RET message` (accent) / `C-c v call` / `C-c w whisper` / `C-c n note`; below,
  `C-x 3 open dm in a split` and `C-c B block` in `danger`.
- Member list footer: `RET on a name opens their card`.

---

## 2 · Panes & layout

### 2a — Two panes, full chrome
**Purpose** the flagship split: each pane is a complete client.
**Layout** window tab bar (1 row: `1: work*`, `2: logs`, `·`, pane-type picker, `2 panes · full chrome each`),
then two stacked panes, then the status bar.
- Each pane: title bar (`pane 1 · Norite` + `◆ focused` / `C-x o to focus`), then **its own**
  4-cell rail (different guild active per pane), 21-cell channel list, message area with its own
  composer, 18-cell member list. Internal dividers are `border.inner`, not full borders.
- Unfocused pane: neutral border, dim palette, empty composer.
- Status row 2 ends with the rule: `a 3rd pane switches to shared chrome`.

### 2b — Two panes, shared chrome
**Purpose** the same content, one chrome — user's preference, `C-x C-b`.
**Layout** full rail (8) + channel list (25) drawn once; two content panes side by side; one member list (22).
- Channel list marks which pane shows each channel (`# pane-engine  1`, `# daemon  2`); footer explains it.
- Member list header is `MEMBERS — FOCUSED` and follows the focused pane; footer `follows the focused pane ·
C-x o`.
- Status row 2 ends `C-x C-b full chrome per pane`.

### 2c — Three or more panes
**Purpose** a workspace: chat plus non-chat viewports.
**Layout** tab bar with the pane-type picker; **collapsed 4-cell rail** (guild initials, `#` + unread
count, `◈`, vertical `C-x b` hint, health dot); then the pane grid; no channel or member column.
- Mocked as chat (left, 1.1fr) + log pane and shell pane stacked (right, 1fr).
- **log pane**: `HH:MM:SS` dim + level (`INFO` ok / `DEBUG` accent / `WARN` warn / `ERROR` danger) +
  message; footer `filter: level>=debug · / search`. 18px rows — denser than chat, deliberately.
- **shell pane**: `$` in `ok`, command, output in `text.muted`, block cursor; footer `pty · not a chat pane`.
- Status row 2: `M-x pane new  logs · shell · chat`.

---

## 3 · Finding & running things

### 3a — Fuzzy switcher, centered (DEFAULT)
**Layout** centered overlay 85 cells wide, 10 rows tall, over the dimmed app.
- Header: `C-c k` accent + query `pane` + cursor, right `6 of 41`.
- Results (left, flex): matched characters highlighted (`accent` on the selected row, `warn` elsewhere),
  source guild in dim, match score right-aligned; mixes channels, DMs (`◈`), voice (`♪`).
- **Preview column (27 cells)**: selected target's name, `4 online · 18 unread`, last two messages.
- Footer chords: `RET open here · C-x 3 open in split · C-n/C-p move · M-g guilds only · ESC cancel`.

### 3b — Fuzzy switcher, minibuffer (ALT)
Selected via `switcher = "minibuffer"` in settings › panes & layout. Bottom-anchored, replaces the
status bar; the app does not move and the highlighted result **previews live in the message pane**
(header shows `previewing · not yet committed`, composer disabled). `RET` commits, `C-x 3` opens in a split.

### 3c — Search
**Deviations** channel column becomes **Filters**: `▾ SCOPE` (this guild / all guilds / dms (local)),
`▾ FROM` (chip with `×`), `▾ IN`, `▾ HAS`, `▾ WHEN`; footer `trgm fuzzy · en dictionary`.
- Header is the query row: `/ from:kadir conpty` + cursor, right `14 hits · 41ms`.
- Results in **two labelled groups**: `SERVER — 12 hits in 4 channels` (2-cell left rule, `accent` on
  the selected hit) and `LOCAL — 2 hits in encrypted dms` + `◈ searched on this machine only`
  (`ok` left rule). A dim notice explains the instance holds only ciphertext and cannot match against it,
  so this group comes from the daemon's own FTS5 index over its decrypted E2E store (ADR 0014) — a
  different machine from the one that produced the group above it, which is why the two are labelled
  rather than merged.
- Right column **BY CHANNEL** tally; footer `C-c s save as filter` / `--json pipe results`.

### 3d — Help overlay
`C-h`. Centered overlay 105 cells wide over a heavily dimmed app (only column outlines visible).
Two columns of chord groups: PANES / NAVIGATION on the left, MESSAGES / VOICE / CLIENT on the right;
chord column 11 cells in `warn`, action in `text`. Footer: override count + `C-c , edit bindings`. `C-h`
again opens the manual; `/` filters.

### 3e — M-x command mode
**Layout** two panes (chat dimmed above, command output focused below) + a bottom command palette.
- Palette: `M-x` accent + partial input + cursor, `4 of 62 verbs`; verb rows with a dim description,
  right-aligned flags (`--json`) and `confirms` in `danger` for destructive ones; footer
  `RET run in this pane · C-x 2 run in a split · TAB complete flags · ESC cancel`.
- Output pane: `M-x output` + `◆ exit 0 · 41ms`; the shell line in dim, then syntax-colored JSON
  (keys `presence`, strings `ok`, numbers `warn`, punctuation dim); footer
  `piped to pane · C-c y yank · C-c > write to file`.

### 3f — Guild directory
**Layout** full-width single pane; the channel column becomes **Sort** and **Filter**.
- Header is the sort row: `▾ SORT` (members ▾ / newest / a–z, and — only once M72b lands — most active /
  friends in it), `▾ SEARCH` name **prefix**, right `312 public guilds`. Prefix rather than substring: it
  is a b-tree lookup and needs no `pg_trgm`, so this screen does not wait on M65.
- Rows carry name, member count, a one-line truncated description, and `JOIN` / `JOINED`. Untrusted text,
  all of it: name and description are written by a stranger and read by everyone on the instance, so both
  go through `termsafe` (rule 19) — this is the first screen where that text has never been filtered by
  membership.
- A guild the account already belongs to shows `JOINED` in `dim` and is not actionable; joining is a single
  keystroke with no confirm, since it is direct (no invite, no approval), reversible and rate-limited. An
  account at its joined-guild ceiling sees `JOIN` in `dim` with the reason in the footer rather than a
  failure after the keystroke.
- Footer `RET join · TAB sort · / search · C-c ? report` — the report verb is **M74's**, not M72a's, and the
  binding is reserved here so it does not move once reports route.
- Empty state: `no public guilds yet` plus the invite-redeem box from `5b`. **This screen exists because of
  that one**: `5b` is a new account with no guilds whose only affordance is pasting a code somebody must
  have sent them, which is a dead end for anyone who has not been invited anywhere.
- Reached from `+` at the foot of the rail's guild list — scrolling past the last guild you are in is the
  gesture for finding one you are not. **Not** the `◎` discover entry, which is public matchmaking's
  (`M66`) and a different thing: matchmaking is guild-less channels, this is guilds. Sharing one entry
  would merge two concepts that only sound alike.
- On an account with no guilds the list above `+` is empty, so `+` is the whole rail region. That is the
  screen's reason for existing: `5b` currently offers a new account nothing but a box to paste a code
  somebody must have sent them.
- Instance-level toggle, defaulting **on**, matching ADR 0013's matchmaking toggle. With discovery off the
  `+` is absent and the rail ends at the last guild; `◎` is unaffected, since matchmaking has its own
  toggle and the two are independent.

---

## 4 · Voice

### 4a — Full voice view
**Purpose** clicking a live voice channel: the call occupies the message column, member list intact.
**Deviations** the voice channel row in the sidebar expands to list participants inline with level glyphs.
- Header `♪ standup` accent + `4 connected · 03:41`.
- **2×2 speaker tiles**: name + role/state tag, and an 8-segment level meter (`▍` cells, 18px tall max).
  Speaking tile gets the `ok` tint + border; muted shows `mic off` in `danger`; deafened `warn`.
- Three metric cards below: **TRANSPORT** (codec, rtt, jitter, loss, route), **PROCESSING** (denoise, aec,
  worker, device), **LEVELS** (in/out meters + ptt hint). One row per metric, values kept short.
- **CALL LOG** rows at the bottom; then an action row of bordered chips
  (`C-c m mic off` in `danger`, `C-c d deafen`, `C-c v leave`) + `C-x 3 open standup's text beside this`.
- Member list header `IN VOICE — 4` groups callers first with `♪` glyphs.
- A voice channel holds its own text (M37): `C-x 3` opens it beside the call, and `4b` is that text with the
  call as a strip. On an instance that runs no voice server the channel opens straight to its text, its
  sidebar row dim and reading `off`, and neither this view nor `4b` exists (README, "An instance that runs no
  voice server").

### 4b — In-call strip
**Purpose** the default while chatting during a call — nothing is hidden.
**Deviations** exactly one extra row: a 1-row `accent`-bordered strip directly above the composer —
`♪ standup · 03:41 · ▍kadir lune mira · 28ms · mic off · C-c m · C-c v`. Chat, members, sidebar all
intact. `C-c V` promotes to `4a`. A system line records `♪ lune joined standup · 09:39` in history.
The chat is whichever channel is open, the voice channel's own text included (M37).

---

## 5 · Lifecycle & states

### 5a — First run (headless / SSH)
**Purpose** first run on a machine with no usable browser — the device-code path (M9). With a browser and
a free loopback port the TUI uses the browser login instead (M8) and this screen shows that flow's progress
rows without the code box.
**Layout** no chrome; a centered 72-cell column.
- `NORITE` letterspaced + `first run`.
- Checklist rows: `✓` done (config, keystore, daemon installed) with the path/detail in dim,
  `◇` current (waiting for authorization), `·` pending (gateway connect) in `text.dimmest`.
- **Device-code box** (`accent` border): URL, then the code at double size, letterspaced, in `accent`,
  `expires in 4:52`, and a thin progress bar + `polling`.
- Escape hatches: `norite login --token`, `norite instance init`.
- Status bar row 1 shows `◐ daemon starting` in `warn`; row 2 `RET open browser · C-c y paste token · C-c c
cancel`.

### 5b — Empty / first join
**Deviations** rail and both side columns get **dashed** borders and placeholder copy (`+`, `no guilds`);
the channel column explains what will appear where and shows the signed-in identity + `◈ keys generated ·
backed up`.
- Message area: `NO GUILDS YET` + one line of orientation; **REDEEM AN INVITE** box (`accent`): the invite
  URL with the code portion accented, then a resolved-preview row (`✓ Norite · 41 members · invited by kadir
  · expires in 6d`, `RET join`).
- Two cards side by side: `start a guild` (`M-x guild create`) and `add a friend` (`C-c a`, "DMs need no
guild").
- Bottom: three orientation chords. Right column **SETUP** checklist + the keystore-backup warning
  (`~/.local/share/norite/keystore.db` — cannot be recovered), `M-x key export`.

### 5c — Disconnected
**Deviations** rail border turns `danger`-tinted, guild initials go dim, health dot is `○` in `danger`.
Channel list header shows `stale`; voice channels read `unavailable`; footer `○ alex · offline`.
- Header: `cached · last synced 09:41`. Below it a 1-row `danger`-tinted banner:
  `○ gateway disconnected · retry in 8s (attempt 4) · C-c C-r retry`.
- History above the cut is dimmed; a divider reads `connection lost 09:41` in `danger`; messages sent
  since carry `◷ queued` in `warn`; a held file shows `held · p2p peer unreachable`.
- Composer: **dashed** `warn` border, `◷ will send when reconnected`, right `3 queued`.
- Right column: `MEMBERS — CACHED`, all `○`, "presence unavailable while disconnected", footer
  `◈ keystore ok · reading local cache`.

### 5d — Deep work
**Deviations** rail border and active guild use the `presence` palette; sidebar shows per-channel
`muted` / `✦ allowed` / `held`; footer `✦ alex · until 12:00`.
- Header right: `✦ deep work · 2h 11m left`.
- **Rule strip** (presence tint): `allow` lines (mentions of you, a regex, a specific DM sender) and a
  `hold` line (`41 msgs · 2 dms · voice invites`).
- A divider marks when the session started; the one message that got through has a `presence` left rule
  and states the rule that let it in (`✦ broke through · rule: dm from kadir`).
- A dim row offers `C-c h` to review the 41 held messages.
- Right column **SESSION**: countdown + progress bar, tallies (held, broke through, presence shown as,
  auto-reply), and the auto-reply text others see.

### 5e — Whisper composer
**Deviations** the composer expands into a `presence`-bordered block (5 rows) inside the normal channel:
- Row 1: `whisper` + `in #general to` + recipient chips (`presence` fill, `×` to remove) + partial name +
cursor.
- Rows 2–4: candidate list — selected row `presence` fill with matched chars underlined and presence per
  person, and a disabled row for someone **not in this channel**
  (`can't whisper here`).
- Row 5: the message body with the ordinary `›` prompt; then a chord row (`RET send`, `C-c a → group dm`,
  `ESC cancel`).
- History shows a received whisper: `presence` left rule, a `whisper → you` tag, and a dim line
  "only the people named above see this in #general".
- Right column marks `SELECTED — 2` with `✓`, then `IN CHANNEL`; footer states that a whisper is delivered
  to a private recipient set but is **stored by the instance like any other message** — it is not E2E
  (rule 13, ADR 0014), deliberately, so abuse reports about whispers remain actionable (ADR 0013).

---

## 6 · Trust & administration

### 6a — Device verification
**Deviations** message area (`accent` border) is the verification flow; DM sidebar marks the affected
conversations with `▲`.
- Header `verify mira's new device` + `"desktop" · added 2h ago`; a dim instruction line about
  comparing out of band.
- **Two fingerprint cards side by side**: yours (neutral border) and theirs (`ok` tint + `matches`),
  each 3 rows of 3 groups, letterspaced, in `ok` at ~1.2× cell emphasis.
- Two info cards: **MIRA'S DEVICES** (per-device verified date, the new one `▲ verifying now`) and
  **AFFECTS** (which DMs/groups and how many messages).
- Decision row (`ok` border): `RET they match` (ok) / `C-c x they differ` (danger) / `ESC later`;
  below, a dim warning about what to do if they differ and what blocking means.
- Right column **TRUST**: tallies, your own key, and a note that rotating forces everyone to re-verify.

### 6b — Plugin manager
**Deviations** settings nav with `plugins` active (`4`); nav footer `wasm · wasi p2 sandbox`.
- Four plugin cards, one per state:
  - **enabled + focused** (`accent` border): name, version, size, `enabled` in `ok`; `caps` line
    (granted cap in `ok`, denied list in dim); `sha256 … pinned` + `adds 2 M-x commands` in `text.dim`.
  - **enabled** (neutral border).
  - **needs approval** (warn tint): `wants` line listing requested caps in `danger`; action row
    `RET grant · C-c n deny net, load anyway · DEL remove`.
  - **blocked** (danger tint): `sha256 mismatch`, expected hash, "the file changed since you pinned it — not
  loaded".
- Footer: `M-x plugin add` / `C-c i inspect manifest`.
- Right column **CAPABILITIES**: per-cap counts, `keystore: never`, a wrapped note that no plugin can
  read plaintext DMs or keys, then the enforced quotas — a wall-clock timeout and a memory cap **per
  invocation** (rule 12). Plugins
  do not run in the render loop, so there is no per-frame budget.

### 6c — Instance admin, reports
**Deviations** channel column becomes **Admin** nav (`▾ MODERATION` with a report count in `danger`,
`▾ GUILD`, `▾ INSTANCE`); footer `role: maintainer`.
- Header `reports — 7 open` + `oldest 2d · only reported content is visible`.
- Table: 5-column header (ID 6 / SUBJECT 12 / REASON flex / REPORTS 9 / AGE 7 cells).
  The selected report expands (`accent` border + tint) into: the row, a quoted excerpt with the URL
  defanged (`norite-pro[.]xyz`) and `posted 6× in 4 channels`, then **two rows** of actions
  (`RET open thread · C-c b ban · C-c C-t timeout` / `C-c C-d delete posts · DEL dismiss`). The two
  destructive verbs sit on `C-c C-…` because `C-c t` is tag and `C-c d` is deafen, and a global chord is
  never reinterpreted by a screen (KEYMAP.md, "Scope and precedence").
- One collapsed row is annotated `◈ e2e — you can only see what the reporter chose to attach`.
- Footer: `C-n/C-p move · M-x report export` + `actions are signed & logged`.
- Right column **SUBJECT**: joined, invited by, message count, priors, devices (`▲ 1 unverified`), then
  **RECENT ACTIONS** (audit trail). Footer `C-c b ban subject` (danger) / `C-c C-a audit log`.

### 6d — About & licenses
**Purpose** what this build is, and the license terms it and its dependencies carry. Reached with
`C-c ?` or `M-x about`.

**Deviations** settings nav with `about` active; no right column — the pane runs full width from the
channel column, because a license text wraps badly at 40 cells.
- Header: `norite <version>` + `AGPL-3.0-or-later` in `ok`, and the build's revision in `text.dim`.
- **This build** block: the version, the git revision, and `source: <url>`, all three stamped into the
  client binary when it was built. The revision is selectable and copyable, since its whole use is
  fetching that exact source.
- **Your instance** block, one line: the instance's own revision and `source: <url>` from
  `GET /api/v1/meta`, its AGPL §13 offer, or `could not be asked` when no daemon is signed in. Labelled as
  the instance's, because it describes a different program from the block above and the two can differ.
- **Your rights** block, four lines in `text` rather than a legal wall: you may use, study, modify and
  share this program; if you run a modified version as a network service you must offer its source to the
  people using it; it comes with no warranty; the full terms are in `LICENSE`.
- **Third-party** block: the module count for *this* binary — the TUI ships inside `norite`, so it is the
  CLI's set, not the server's — and `RET read` opening the embedded
  `THIRD-PARTY-NOTICES.txt` in a scrollable pane — the same bytes `norite licenses` prints. It is long and
  a reader is usually after one module, so the pane takes the ordinary `C-n`/`C-p` list movement
  (`KEYMAP.md → Conventions`) and nothing screen-specific.
- Footer: `RET third-party notices · C-c y copy revision · ESC close`.

`C-c y` is the existing yank chord widened to this screen rather than a new one — it is the same verb, and
`KEYMAP.md` already scopes it per screen. `ESC` closes, per the shared conventions; no chord here is new
except `C-c ?`, which opens it.

A fork that has modified Norite shows **its own** source URL here, because its build stamps it. This
paragraph once took the value from the instance's `[source].url`, which conflated two notices: the client's
§5(d) notice is about the client binary on this machine, while the instance's §13 offer is about the server
it talks to — see `architecture.md` §11. `norite about` (M20a) prints both blocks in plain text before
this screen exists.

**On the obligation.** AGPL §5(d) requires an interactive program to display Appropriate Legal Notices
*where the original already does*, so the baseline is Norite's to set rather than something already forced
on it. This screen sets it deliberately: a client that shows nothing would leave a downstream fork free to
show nothing either, and the notice costs one screen.

### 6e — Guild info & your preferences
**Purpose** what this guild is, and the choices *you* have about it as an ordinary member. Reached with
`C-c g` or `M-x guild info`. **Not an administration screen** — it holds nothing gated on a permission,
and every member of the guild sees the same thing apart from their own settings.

**Deviations** settings nav with the guild's name active; no right column, like `6d`.
- Header: the guild's name, its owner, and `N members` in `text.dim`.
- **Recording** block, and it is the reason this screen exists. When the guild has
  `message_audit_enabled` (`M16b`) it reads, in `warn`: *messages in this guild are recorded — every
  message sent here is kept in a log its moderators can read, including edits and deletions*. **"Its
  moderators" is `VIEW_MESSAGE_AUDIT` in practice** — M16b's own bit, granted by default to nobody and
  implied by no other permission, so the set may be empty or may be one account. The copy deliberately
  over-warns rather than naming a permission a member cannot check: what a member needs to know is that
  the guild keeps this and that somebody in it can be given the key, not the current membership of that
  set. The flag itself is on the guild payload behind `VIEW_CHANNEL`, so this screen can read it with
  nothing granted. When the
  guild does **not**, it reads in `text.dim`: *messages in this guild are not recorded beyond the normal
  history*. **Both states are stated; neither is silence.** A screen that showed a line only when
  recording was on would make its absence carry meaning it cannot be trusted to carry — a member who
  never found the screen learns nothing either way, and one who did would have to remember what absence
  looked like.
- **Your notification filters** block: the patterns you have scoped to this guild (`M62`), `RET` to edit
  and `DEL` to remove. Empty until `M62`, and visibly empty rather than hidden.
- Footer: `RET edit · DEL remove · ESC close`.

**On why the notice lives here rather than in the channel view.** The alternative was a persistent
indicator in `1a`, which is the surface every member sees without looking for it. It was rejected: a
permanent banner on the main screen is one people stop reading within a day, and the thing that has to be
discoverable is not the glyph but the sentence explaining what recording means. This screen is reachable
by a chord, named in `M-x`, and linked from the join flow — see the `M62a` entry in `docs/roadmap.md`,
which owns the decision about what a member is told at the moment they join.

No chord here is new except `C-c g`. `ESC` closes, per the shared conventions.

---

## 7 · Shared components

### 7a — Status bar
The reference strip, shown in isolation above a stub message pane. Two rows, always the bottom two rows
of the terminal, present on **every** screen above with screen-specific content. Full recipe in
`TOKENS.md → Status bar`. Per-screen row-2 chord sets are listed in `KEYMAP.md`.

**Update notice (M24).** The health block carries one more state, after the daemon's health dot and only
when there is something to say: `↑ 0.1.1 is out` in `accent` when a newer release is listed,
`↑ 0.1.1 installed · restart norite` in `warn` when the daemon runs a newer version than this client,
for as long as it does, `↓ 0.1.1 undone` in `danger` when an update was rolled back. One at a time, in
that order: a version undone is said until a newer release is out, and not over it. A release is "out"
and never "ready": it is named by the listing, and is verified when it is installed, not before it is
drawn. The version is one the daemon parsed as a release tag, cleaned and cut by the client. Until M42
draws this bar, the terminal client shows the same sentence as one line on home.
