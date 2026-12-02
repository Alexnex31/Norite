# Security findings ledger

Every security finding this project has **rejected**, and why.

The two things it is not: a list of vulnerabilities (those get fixed, and the fix's commit message is the
record), and a backlog (a finding worth doing later belongs in the roadmap entry that inherits it, which
is what makes it real). This file holds the third case — candidates raised by a review, verified against
the code, and judged not worth acting on.

## Why this exists

Findings that are filtered out of a review report are destroyed, and a destroyed finding gets re-derived.
Measured on the M13 branch: a 403-versus-404 oracle was filtered at confidence 6, disappeared, was
independently re-raised by the next review pass, and turned out to be a real bug. A missing guild
predicate was filtered at 5 and fixed anyway. In both cases the filter was right that they were not
vulnerabilities and wrong that they were disposable.

Every other category of decision in this repository has somewhere durable to live — ADRs for the contested
calls, roadmap entries for deferrals, "deliberate non-optimizations confirmed" in the optimization review.
Security rejections were the one kind with nowhere, so they came back.

## How to use it

**Read it before reporting a finding.** A candidate already here is not new. It is either noise this file
already answered, or a signal that the reopening condition has arrived — which is the interesting case and
the reason each entry carries one.

A rejection is a judgement about the code as it stands, not a permanent ruling. Most have a condition that
would flip them.

## Format

```
### <short claim>
- **Raised**: <milestone / review that produced it>
- **Verdict**: not a vulnerability | accepted risk | unreachable | superseded
- **Why**: one or two sentences, naming the code that makes it so
- **Reopens if**: the change that would make it real
```

---

## M13 — permission overwrites, role hierarchy, role assignment

### `Resolution.Standing()` re-exports the owner's meaningless zero
- **Raised**: M13, `/security-review`
- **Verdict**: not a vulnerability
- **Why**: `highestPosition` is unexported because an owner's is a meaningless `0` that reads as a valid
  floor position, and `Standing()` hands the same number back through an exported accessor. The comparison
  that matters never uses it: `OutranksMember` refuses by matching the target's user id against `OwnerID`
  and never by comparing standings, so the guard is structural and `Standing()` is report-only.
- **Reopens if**: a hierarchy comparison is ever written against `Standing()` directly rather than through
  `Outranks`/`OutranksMember`, or if `OutranksMember` stops asking about ownership first.

### `GetMemberHighestRolePosition` joins `roles` without a guild predicate
- **Raised**: M13, `/code-review xhigh`
- **Verdict**: **fixed anyway** — recorded because the *rejection reasoning* was sound and the fix was
  taken on a different ground
- **Why**: `guild_member_roles.role_id` references `roles(id)` alone (only `(guild_id, user_id)` is
  composite), so nothing in the schema refuses a row naming another guild's role. Unreachable, because
  `AssignRoleToMember` scopes the role and is the only writer. Scoped anyway, for the principle this
  milestone adopted twice elsewhere: a rule that holds because of who happens to call it is not that rule.
- **Reopens if**: n/a — closed.

### `RemoveMember` deletes a member's overwrites with no escalation check
- **Raised**: M13, `/code-review high`
- **Verdict**: accepted risk
- **Why**: `DeleteOverwrite` refuses a caller who does not hold the bits a row carries, and `DeleteRole`
  and `changeMemberRole` were both given the same guard — but kicking somebody deletes their member-tier
  rows unguarded. Guarding it would let a member become **unkickable** by holding an overwrite whose bits
  the moderator lacks, trading an escalation for a denial of moderation. The residual is that a kick
  clears a member-tier deny, which only matters once that member can return.
- **Reopened at M20a, and answered**: the join path exists — guild invites moved from M57 to M20a — and
  the rejoin question was decided at its planning (F1): a departure still deletes the member's own
  overwrites, so a rejoin is a clean slate. The kick stays unguarded for the reason above, and the residual
  is now live and accepted: see M20a's "Leaving and rejoining sheds a member-tier restriction" below.
- **Reopens if**: M74 decides that a member-tier restriction must survive a departure, at which point a kick
  that deletes it is the hole this entry describes rather than a residual.

### A moderator can shed a low role that restricts them
- **Raised**: M13, escalation audit (gap 13)
- **Verdict**: accepted risk — a limit of the model, not of the check
- **Why**: `UnassignRole` requires `PermManageRoles` and the role strictly below the caller's standing,
  which binds an ordinary member and not a moderator. **A positional hierarchy cannot protect a
  restriction placed low, and a restricting role is placed low by definition.** No stricter role rule
  fixes this; a restriction that must bind a moderator cannot be a role.
- **Reopens if**: never, as stated — but it is the argument for `PermModerateMembers` at M74 being a bit
  on the member rather than a role, and M74's entry carries it.

### Overwrites embedded on the channel payload disclose a guild's permission configuration
- **Raised**: M13, escalation audit
- **Verdict**: not a vulnerability
- **Why**: the listing they ride on is already filtered to channels the caller can view, so a member sees
  the configuration only of channels they can see. Discord exposes the same. The guild-wide read that
  feeds the filter is a server-side input and is never returned as-is.
- **Reopens if**: the channel listing stops being filtered, or the array is added to a response that is
  not view-scoped.

### A member may hold every role in the guild, and the authority query pays for it
- **Raised**: M13, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: nothing caps roles per member. Measured on a 254-role guild with one member holding all of
  them, `ListGuildMemberAuthority` returns 254 rows and 1,032 buffers at 0.230 ms, against a handful of
  buffers and 0.019 ms for an ordinary member — roughly twelve times, on the query that runs before every
  guild mutation and every listing. Bounded by the 250-role ceiling, requires `PermManageRoles` and roles
  below the caller's standing to construct, and Discord accepts the same shape. A per-member cap would put
  a check on the hottest path in the guild surface for a configuration a guild has to build deliberately.
- **Reopens if**: the role ceiling is raised substantially, or the authority resolution stops being
  per-request (a cache lands at M18, which changes what this costs).

### The member listing's payload scales with roles held
- **Raised**: M13, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: a page is 100 members and each may hold every role, so the worst case is 25,000 role ids —
  about 513 kB of ids before the member rows. That is §15.2's "payload that scales with something the
  client did not choose", except that it *is* bounded, by the same ceiling and for the same reason as the
  entry above.
- **Reopens if**: the role ceiling is raised substantially, or the member page size stops being capped
  at 100.

### Role creation renumbers up to 250 rows in the default limiter bucket
- **Raised**: M13, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: every create renumbers the guild's live non-default roles, so create-and-delete in a loop
  rewrites up to 250 rows per request at the global REST rate. This project has precedent for stricter
  buckets — `auth` at 20/M, `device-poll` at 120/M — and this does not earn one: the caller is
  authenticated, holds `PermManageRoles` in a guild they are already in, and the work per request is
  bounded by the ceiling.
- **Reopens if**: role creation becomes reachable without guild membership, or the renumber grows beyond
  the ceiling's bound.

### A self-targeted overwrite is a one-way door for its author
- **Raised**: M13, `/code-review xhigh`
- **Verdict**: not a vulnerability — the escalation check working
- **Why**: a moderator who denies themselves a permission in a channel cannot then blank or delete that
  row, because the union check requires holding the bits the removal would restore. That is precisely
  gap 12: removing a deny grants what it denied. The same shape lets a moderator write an `@everyone`
  overwrite denying `PermManageRoles` on a channel and put it permanently beyond every non-administrator,
  themselves included — a denial of management rather than an escalation, repairable by the owner, an
  administrator or an Instance Admin, and the same footgun Discord has.
- **Reopens if**: the union check is ever narrowed to the value being written, which would make the door
  swing both ways and reopen gap 12 with it.

### The per-channel overwrite ceiling is a read-then-insert with no lock
- **Raised**: M13, `/code-review xhigh`
- **Verdict**: accepted risk
- **Why**: two concurrent writes both read 49 and both insert, so the channel lands at 51. Consistent with
  the precedent this codebase already set for the channel, role and guild ceilings, whose comment says the
  consequence is "one over a soft limit, not a corrupted ordering". Role *position* takes an advisory lock
  because a collision there corrupts an ordering; a ceiling overshoot does not.
- **Reopens if**: the overwrite ceiling ever becomes load-bearing for something other than bounding work —
  a fixed-size buffer, or a payload guarantee a client relies on.

### Assignment pays two overwrite queries for a check that is a superset there
- **Raised**: M13, `/code-review xhigh`
- **Verdict**: not a vulnerability, and the cost is the check rather than the sharing
- **Why**: `refuseRemovingOverwritesFor` runs on assignment as well as removal, and the review proposed
  skipping it when assigning. That would remove a real check: a role whose overwrite *allows* a permission
  grants it to whoever is given the role, so the caller must hold it. The query is what answers that
  question, so it is not saved by splitting the function — only by dropping the check. What is fairly
  criticised is that the comment called the *strictness* theoretical without mentioning the two round
  trips, which is now stated.
- **Reopens if**: bulk role sync becomes a real workload (a bot doing hundreds of grants), at which point
  the answer is to resolve the role's overwrites once per batch rather than per grant.

### An idempotent no-op still reads the member back
- **Raised**: M13, `/code-review xhigh`
- **Verdict**: accepted risk
- **Why**: a repeat grant skips the audit write but still runs `GetGuildMember` and `ListMemberRoleIDs` to
  build the response, inside the transaction. Two indexed reads on a cold path, and the response has to
  carry the member either way — a `PUT` that returned nothing on a repeat would make the endpoint's shape
  depend on whether it had been called before.
- **Reopens if**: the same bulk-sync workload above makes the repeat case the common one.

## M14 — guild audit log

### A moderator can lock themselves out of a channel and not undo it
- **Raised**: M14, `/code-review high`. The reasoning below was **corrected by `/security-sweep` on the
  same branch**, which is why it is worth reading rather than skimming: the finding was right and its
  explanation was wrong, and the explanation is the half a later reader acts on.
- **Verdict**: not a vulnerability — the escalation check working, and older than the milestone that
  reported it
- **Why**: reported as a cost M14 introduced by requiring `PermViewChannel` alongside every management
  permission. It is not. A `PermManageRoles` holder who denies `@everyone` `PermViewChannel` could never
  undo it: `DeleteOverwrite` runs `refuseEscalation` over the bits the removed row carried, and restoring
  the view bit means holding it *in that channel* — which the row being removed has just taken away.
  Reproduced against `main` at `c8ec10b`, where the author's own delete answers `403 a role cannot be
  given permissions you do not hold yourself`. That is the self-targeted-overwrite entry above,
  generalised from `PermManageRoles` to `PermViewChannel`. What M14 changes is the **status code**, 403 to
  404, because the channel is now hidden at the route rather than refused at the check — and it closes the
  one escape that did work: pre-M14 the author could still delete the channel outright, which was
  confirmed to succeed and is the divergence this milestone opened with rather than a recovery path.
  Discord behaves the same way, and its recovery path is ours: the owner, an administrator, or an Instance
  Admin. Pinned by `TestDenyingYourselfViewIsAOneWayDoor`.
- **Reopens if**: the union check is narrowed to the value being written — the same condition the M13
  entry above carries, and the accurate one, because that check is what holds the door shut and the view
  requirement is not. A self-service "undo my last overwrite" surface would still need its own answer.

### The audit log shows channels the reader's own listing hides
- **Raised**: M14, while designing the read surface — the question the milestone turns on
- **Verdict**: accepted risk, and the alternative is worse
- **Why**: `GET /guilds/{id}/audit-log` does not filter entries by what the caller can currently see, so a
  `PermViewAuditLog` holder denied `PermViewChannel` on a channel reads that channel's entries by id and,
  in `changes`, by name. Three options were weighed. Filtering by present visibility is the tempting one
  and fails twice: half the interesting entries are deletions whose target no longer exists and cannot be
  resolved to a permission at all, and whether a channel is visible *today* is not the question a log
  answers about an action taken last month — filtering on it would let somebody hide their tracks after
  the fact by locking a channel down. Withholding the surface from anyone below administrator was the
  other, and it makes the log useless for the delegated-moderator case it exists for. So the permission is
  the boundary: it is not granted by default, is not implied by `PermManageGuild`, and cannot be handed
  out by somebody who does not hold it (`refuseEscalation`). Stated in the contract, in `ListAuditLog`'s
  own comment, and pinned by `TestTheAuditLogDoesNotFilterByChannelVisibility`.
- **Reopens if**: the log ever carries message content, where the exposure stops being metadata about
  moderation and becomes the conversations themselves — M15 puts `message.*` actions within reach, and
  rule 13 already forbids reading E2E DM content on any server-side path. It would also reopen if a
  future action recorded a channel's *members* rather than its id and name, which is a different kind of
  disclosure than this entry weighed.

### `audit_log_entries` grows for the life of the instance with no ceiling and no sweep
- **Raised**: M14, `/security-sweep`
- **Verdict**: accepted risk — the design, and the alternative defeats the feature
- **Why**: rule 2 puts a row here inside every guild-scoped mutation and migration `000016` states the
  table is never swept. There is no retention window and no per-guild ceiling, so a guild's log grows
  without bound and a determined member with `PermManageRoles` can inflate it by editing a role in a loop.
  An audit log you can empty by waiting, or that refuses writes when full, is not an audit log — and the
  write path is rate-limited and permission-gated like every other mutation, so the cost of inflating it
  is bounded by both. M14 gave the table a reader but did not change its growth.
- **Reopens if**: an instance needs a retention policy for legal reasons rather than technical ones, which
  is the shape that would actually force this — or if a per-guild storage quota arrives, at which point
  the ceiling belongs beside the channel and role ones rather than here. Note that a sweep would also need
  a second index: `000018`'s reasoning assumes nothing deletes by age.
- **Re-examined at M15 (2026-09-15), verdict unchanged, premise corrected.** The "permission-gated" half
  of the *why* above was about to stop being true: rule 2 read "every guild-scoped mutation", which would
  have made every message send an audit row, and `guilds.defaultEveryonePermissions` grants
  `PermSendMessages` to `@everyone` — so inflating any guild's log would have cost an attacker nothing but
  the send rate limit, and the ordinary member doing nothing wrong would have inflated it faster. M15
  narrowed rule 2 to administrative mutations instead, which keeps both halves of this entry's argument
  intact. The opt-in at M16b writes to `message_audit_entries`, a different table, so it does not reopen
  this entry — but it inherits the whole question, and unlike this table it may take a retention policy,
  because a record a guild switched on for itself is not the accountability record this one is.

### `auditDiff.context` accepts a value that is not a scalar
- **Raised**: M14, `/security-sweep`
- **Verdict**: not a vulnerability — a renderer contract enforced by a test rather than by a type
- **Why**: `changes` distinguishes a diffed field from a context field by whether the value is an object,
  so passing a map to `context` would make it indistinguishable from a diff carrying neither `from` nor
  `to`. Go has no type for "not a map", so the signature takes `any` and
  `TestTheAuditDiffShapeIsUniform` asserts the rule across every action every writer produces. The blast
  radius is a client rendering a field oddly; nothing reads `changes` for an authorization decision, and
  nothing ever should.
- **Reopens if**: anything starts *parsing* `changes` rather than displaying it — a moderation tool that
  branched on a diff's shape would turn a rendering bug into a logic one, and the type would then need to
  carry the distinction the test currently does.

### Deleting a category re-parents its children and the log says nothing about them
- **Raised**: M14, `/code-review xhigh`
- **Verdict**: accepted risk — a real gap in the record, deliberately not closed here
- **Why**: `channels.parent_id` is `ON DELETE SET NULL` (migration `000015`), so deleting a category moves
  every channel inside it to the top level. The single `channel.delete` entry names the category and
  nothing else, so an operator asking "why is this channel suddenly at the top level" finds no entry that
  mentions it. M14 gave deletions a payload and this is the one deletion whose effects reach objects it
  does not name. Closing it means either listing the affected ids as context — unbounded, up to the
  500-channel ceiling — or emitting a `channel.update` per child, which multiplies one moderation action
  into 500 entries in a table nothing sweeps. Both are decisions about entry *volume* rather than about
  the diff shape this milestone settled.
- **Reopens if**: a client renders the channel tree from the audit log rather than from the channel
  listing, or a moderation surface starts answering "what happened to this channel" by query rather than
  by an operator reading — either makes the missing rows load-bearing rather than merely absent.
- **Not reopened by**: changing the deletion to cascade instead. That was weighed at M14 — it would remove
  the re-parenting this entry is about — and rejected on Discord parity and on irreversibility: a cascade
  makes an ordinary tidying action destroy content nobody meant to touch. Migration `000015` now carries
  that reasoning next to the `ON DELETE SET NULL` it applies to.

### A kick or a role deletion destroys permission overwrites and records none of their bits
- **Raised**: M14, `/code-review xhigh`
- **Verdict**: accepted risk, and it inherits a question already routed elsewhere
- **Why**: `RemoveMember` calls `DeleteOverwritesForTarget` and records only the nickname; `DeleteRole`
  removes the role's overwrites on every channel and records name, permissions and position.
  `DeleteOverwrite`'s own comment makes the case against this — "removing a deny grants whatever it
  denied, so an operator reading this entry needs the bits" — and a kick does that N times over. It is not
  closed here for the same reason as the entry above: the count is unbounded, and the residual only
  *matters* once the target can return, which is the rejoin question M13 routed to M57 and M72a. Note the
  asymmetry is already guarded in the direction that would be an escalation: `DeleteRole` refuses to
  remove overwrites whose bits the caller lacks, while `RemoveMember` deliberately does not, so a member
  cannot become unkickable.
- **Reopened at M20a, and answered with the rejoin question**, as this entry asked: nothing is restored on
  a rejoin (F1), so no silently-restored deny exists for the missing bits to explain. What a reader still
  cannot recover from the log is which denies a kick removed; `member.join` now names the invite an
  arrival came through, so the round trip itself is visible.
- **Reopens if**: overwrites ever survive a departure (M74's question), since a restored row is then exactly
  the unexplained deny this entry was about; or a rejoin path appears that writes no `member.join`.

## M15 — core messaging CRUD

### `messages.content` is unbounded `text` with no length constraint
- **Raised**: M15, `/security-sweep`
- **Verdict**: not a vulnerability — and the precedent that prompted it does not exist
- **Why**: the candidate was raised on the belief that this schema already CHECK-constrains text length,
  citing `notification_filters.pattern text NOT NULL CHECK (length(pattern) <= 200)`. That line is in
  `architecture.md`'s *planned* DDL for M62 and is in no migration: `grep -c 'CHECK.*length('` over
  `backend/migrations/` returns zero. The built pattern is `varchar(n)` for short identifiers and bare
  `text` for free-form fields bounded at the validator — `channels.topic` is bare `text` with
  `validate:"omitempty,max=1024"` — so `content` matches its nearest neighbour exactly. A CHECK here would
  also be the expensive kind to change: raising a message-length cap is a product decision, and behind a
  constraint it becomes an `ALTER TABLE` validation scan over the largest table in the product.
- **Reopens if**: a write path reaches `messages` without passing the handler's validator — a bulk import,
  a webhook ingest (M60), or a bot-automation path (M22) — at which point the validator stops being the
  only door and the bound belongs where every door passes. Also reopens if a length CHECK is ever added to
  any other table, since the argument here is consistency with a schema that has none.

### A user cannot erase what they edited out, or what they posted before deleting their account
- **Raised**: M15, `/security-sweep`
- **Verdict**: accepted risk — it is the feature, and the alternative defeats it
- **Why**: `message_edit_history` has no deletion path. Its only `ON DELETE CASCADE` fires when a message
  row is *hard*-deleted, and message deletion is soft (`messages.deleted_at`), so in practice nothing
  removes a prior version. Account deletion does not either: settled at M15, a deleted account's messages
  survive attributed to "Deleted User", and `messages.author_id` carries no `ON DELETE` precisely so that
  stays true. So somebody who posts something by mistake, edits it out, and then deletes their account has
  removed none of it. That is what an edit history *is* — one that can be edited is not a history, for the
  reason `audit_log_entries` is never swept — and M16a gates who may read it behind `PermManageMessages`
  rather than making it public. Recorded because it is a privacy expectation somebody will raise as a bug.
- **Reopens if**: an erasure obligation arrives that is legal rather than technical, which is the shape
  that would actually force it — the same condition the audit-log growth entry names. Also reopens if the
  set of people who can read somebody *else's* prior versions widens past `PermManageMessages`, since the
  exposure this entry accepts is bounded by who can see it.

  **That last clause was reworded at M16a and the original is worth keeping in view**: it said "if M16a's
  disclosure decision widens the reader beyond moderators". M16a's reader does widen — an author reads
  their own history without the moderation bit — and the condition as written fires on it, while the
  exposure it was protecting is untouched, because somebody reading text they wrote themselves learns
  nothing. A condition that fires on a decision it was not written to catch is one the next reader stops
  trusting, which is the failure mode `architecture.md` §16 records for checks. The rewording names the
  property rather than the milestone.

### Dropping the channel row lock lets one message land just after a channel-overwrite mute
- **Raised**: M15, `/optimization-review`
- **Verdict**: accepted risk — the protection was partial and incidental, and the cheaper mute path never
  had it
- **Why**: `Send` read the channel `FOR UPDATE` through `guildauth.AuthorizeChannel`, and
  `guilds.SetOverwrite`/`DeleteOverwrite` take the same lock — so a mute written as a channel overwrite
  blocked on an in-flight send and no message could commit after the deny was durable. Measured: the
  moderator's `SELECT ... FOR UPDATE` waited 1,480 ms behind a send that was deliberately held open.
  Removing the lock leaves a window equal to one send transaction — a couple of milliseconds — in which a
  send that read permissions before the deny committed still inserts.

  What makes that acceptable is that **the other mute path never had the protection at all**.
  `AssignRole`, `UpdateRole` and `DeleteRole` authorize at guild level with `channelID = 0` and take no
  channel lock, and a `muted` role carrying a channel deny is the mute this project's own M13 notes call
  the commonest overwrite anywhere. Reproduced: with a send holding the channel lock open for two seconds,
  the role-assignment mute committed in 2 ms without blocking and the message landed after it. So the lock
  covered one of the two ways to silence somebody and the code read as though it covered muting. Removing
  it makes the two paths consistent rather than introducing a new class of race, and it buys about 3x on
  the product's highest-volume write — a ceiling that is per channel and that horizontal scale cannot lift,
  since it is one row lock in one database.

  Note the lock never protected rule 1's freshness: `guildauth.Authorize` reads `guild_members`, `roles`
  and `permission_overwrites` unlocked in both the locking and non-locking variants.
- **Reopens if**: the role-assignment path is ever made to serialize against sends — at which point the
  two paths agree again and this one becomes the odd one out — or if a moderation feature arrives whose
  correctness depends on "no message exists after this timestamp", which timeouts (`PermModerateMembers`,
  M74) and guild bans plausibly could. This entry said guild bans were M57's; no milestone builds them, and
  M74 owns the question since M20a. Also reopens if `SetChannelLastMessage` stops being
  monotonic, since `GREATEST` is what replaced the lock's other job and a plain assignment would walk the
  channel's unread pointer backwards — reproduced in psql, pointer 100 with message 101 present.

### A 403-versus-404 on edit, delete and edit-history tells a member whether a snowflake names a message here
- **Raised**: M15, twice in one session — `/security-review`'s discovery pass and then `/code-review`,
  independently, within an hour of each other
- **Verdict**: not a vulnerability — the fact it would disclose is published directly, for free
- **Why**: `Update` and `Delete` load the message after authorizing the channel, and answer 403 when the
  caller is neither author nor moderator against 404 when the id names no live message here. Neither
  consults `PermReadMessageHistory`, so a member with view+send in a history-withheld channel can tell a
  live message id from a dead one. The claimed harm is learning that people were talking at time T — and
  `channels.last_message_id` hands exactly that to the same member, continuously, with no probing at all:
  the channel listing filters on `PermViewChannel` alone and the field carries a snowflake's timestamp.
  The history bit withholds *content*, which is what `TestReadingTheBacklogNeedsPermReadMessageHistory`
  asserts, and M18's `MESSAGE_CREATE` fan-out will be view-gated for the same reason.

  The finding is also mislocated in a way that matters for anyone tempted to fix it as described.
  `resolveReply` is the same oracle at the same privilege — 400 against 201 — so patching `Update` and
  `Delete` alone would close two of three doors. And confirming *historical* ids means supplying
  candidates: snowflakes here are 41-bit ms / 10-bit node / 12-bit sequence, and the sequence is shared by
  every entity on the instance, so a scan costs roughly a thousand probes per millisecond of history and
  returns timing only — no content, no author, no count.

  **Recorded rather than dismissed precisely because it came back twice in an hour.** That is the pattern
  this file exists for: the M13 403/404 oracle was filtered at confidence 6, vanished, was re-derived by
  the next pass, and was real. This one is not, and the next reviewer should be able to find that out by
  searching rather than by re-deriving it a third time.
  **M16a added a third surface and widened the fact by one step, which is why the title no longer says
  "live".** `Update` and `Delete` reach their row through `GetMessageForUpdate`, which filters
  `deleted_at IS NULL`, so their oracle distinguishes live messages only. `GetMessageWithHistoryTarget`
  deliberately does not filter — a moderator reads the history of a deleted message on purpose — so the
  history route's 403 additionally means "an id that named a message here which has since been deleted".
  Same audience, same probe cost, no content on the refusal path, and `last_message_id` still publishes
  the timing half for free. Not a reopening; recorded because a reader comparing the two surfaces will
  otherwise notice the difference and re-derive this entry from scratch.
- **Reopens if**: `last_message_id` is ever withheld from members lacking `PermReadMessageHistory`, or
  M18's `MESSAGE_CREATE` dispatch is gated on the history bit rather than the view bit. Either would make
  message *existence* something the bit actually keeps, and at that point all three paths — `Update`,
  `Delete` and `Send`'s `reply_to_id` — must be downgraded together, not one at a time.

---

## M16 — guild-level reports

The two entries below are not rejected *findings*. They are the milestone's two disclosure decisions,
recorded here because each is a deliberate choice to disclose or withhold that a reviewer will otherwise
raise as a finding — which is the same reason M14 put the audit log's visibility decision here, and each
carries the condition that would reopen it.

### A report's reported content is readable by a moderator who cannot view the channel it came from
- **Raised**: M16, at design time
- **Verdict**: accepted, and deliberate
- **Why**: `GET /guilds/{guild_id}/reports/{report_id}` returns the reported message to any holder of
  `PermManageMessages` in that guild, without consulting whether they can currently view the channel it
  was posted in. This is M14's audit-log answer applied to content rather than metadata, and for the same
  two reasons. Filtering on *present* visibility would let somebody hide what they did by locking a
  channel down after the fact, which is precisely the move a report is filed about. And a report about a
  channel the moderator is not a member of is exactly the report that needs reading — a moderation queue
  that silently drops the cases its reader cannot already see is worse than one that discloses, because
  nothing in it says a case was dropped.

  The permission is therefore the boundary, and `PermManageMessages` already means "may act on somebody
  else's message in this guild". The narrower alternatives were considered: gating on channel visibility
  (above), and returning ids only and making the moderator fetch the message through the message
  endpoints. The second fails in exactly the two cases reports exist for — a soft-deleted message, which
  the listing filters, and a channel the moderator cannot open — so it is a triage view that cannot
  triage.

  Bounded in three ways rather than none: the queue listing carries no content at all, so this is one
  route and not two; the content is resolved at read time rather than snapshotted, so nothing is stored a
  second time; and E2E-encrypted content is excluded in the query regardless of any of the above.

  **The first of those three stopped being true at M16a**, and it is recorded in that milestone's own
  entry rather than edited away here. The edit-history read reaches a message's current content from a
  bare message id, with no report involved, so content is no longer one route — and a reader arriving at
  this entry to learn what bounds the disclosure would otherwise take a sentence that has been overtaken.
  The other two bounds hold unchanged.
- **Reopens if**: a guild-scoped surface ever becomes capable of carrying E2E content (the exclusion stops
  being redundant and becomes the only thing standing here), or if `PermManageMessages` is ever granted by
  default rather than deliberately — today it is not in `defaultEveryonePermissions`, which is what keeps
  the boundary meaningful. Also if M16a's edit-history reader chooses a *narrower* gate than this one,
  since two moderation reads over the same message disagreeing about who may see it is a bug in whichever
  came second.

### A guild moderator is never told who filed a report
- **Raised**: M16, at design time
- **Verdict**: accepted, and deliberate — the withholding direction
- **Why**: no route in `reports` returns `reporter_id` to a guild moderator, and the field is absent from
  the wire struct entirely rather than stripped per handler. A guild moderator is not a vetted actor; a
  report system has to survive the case where the moderator *is* the person being reported, and handing
  them the reporter's identity undoes the protection at the one place it matters. `architecture.md` §2's
  account-export asymmetry already encodes the same judgement — an export includes reports you filed and
  excludes reports filed against you, explicitly to protect reporters from retaliation.

  The cost is real and is the reason this is an entry rather than a footnote: a guild moderator cannot see
  that five reports came from one person, which is the signal for report-spam. Two things bound it.
  Migration 000021's partial unique index allows one open report per reporter per target, so the cheap
  form of that abuse is already refused; and M74 owns reporter-history triage by name, for the tier that
  *is* vetted.

  The direction matters more than the decision. Adding the field later is additive for every client;
  removing it after clients read it is not. So the reversible choice is to withhold now.
- **Reopens if**: guild moderators gain a way to act on a *reporter* rather than on a report — a
  report-spam control at the guild level would need to name somebody — or if M74's instance queue turns
  out to be the only place abuse is visible and guild moderators are left unable to act on a pattern they
  can see the shape of. Either is a reason to expose a stable pseudonym scoped to the guild rather than
  the user id itself.

### Filing a report is a work oracle for "this snowflake names a message"
- **Raised**: M16, `/security-review`'s discovery pass, then verified independently
- **Verdict**: accepted risk — real asymmetry, not practically exploitable
- **Why**: `reports.File` reads the target message before it authorizes the channel, because the channel id
  is only reachable *through* the message row — so the checks cannot be reordered. Both outcomes return a
  byte-identical 404, but the work differs: one query when the id names nothing, four when it names a
  message in a guild the caller is not in, eight for a member who holds no `PermViewChannel` on the
  channel. Using this repository's own measurements for those queries (`guildauth.go`: `IsInstanceAdmin`
  2.85 us, `ListGuildMemberAuthority` 19.42 us) the gap is roughly 50–150 us of indexed lookups — three
  orders of magnitude below the M10 precedent that was worth closing, where `HashPassword` above the
  address check separated ~1 ms from ~31 ms. It is under WAN jitter, and what it yields is only "some row
  exists in `messages` with this id": not the channel, guild, author, content or time, since the attacker
  supplied the id. Snowflakes share one sequence across every entity on the instance, so a scan costs
  about a thousand probes per millisecond of history and returns aggregate message volume.
- **Not the same as the M15 entry above, and the difference is the part worth keeping.** That one is about
  a *member* of the guild, and its whole argument is that `channels.last_message_id` publishes the same
  fact for free. **That argument does not reach a non-member**, which is who this one is about — so this is
  a genuinely wider audience for a strictly narrower fact. Recorded separately rather than folded in,
  because somebody checking whether the `last_message_id` argument covers them needs to find the answer
  "no, and here is why it does not matter anyway".
- **Reopens if**: the gap stops being microseconds. Concretely — `File` gains per-target work on the
  *found* path (M74's whisper break-glass, a link-preview resolution, an E2E check that reads a keystore),
  or the authorization path gains a network hop, which Phase P's Redis event bus would do. Also if message
  existence ever becomes a fact the permission system is supposed to keep, in which case this must be
  downgraded together with the three M15 paths — `Update`, `Delete` and `Send`'s `reply_to_id` — rather
  than alone.

### `reports` grows without bound and nothing sweeps it
- **Raised**: M16, `/security-sweep` (a category `/security-review` cannot report at any confidence)
- **Verdict**: accepted risk
- **Why**: there is no ceiling on rows per guild or per reporter and no retention pass — `auth.RunSweeper`
  does not touch this table. That is the shape `audit_log_entries` already carries an entry for, and the
  argument there rests on the write path being "rate-limited and permission-gated". Here the permission
  half is weak in the way M15 had to correct for the audit log: filing needs only `PermViewChannel`, which
  `defaultEveryonePermissions` grants to `@everyone`.
  What holds it anyway is `000021`'s partial unique index. One open report per reporter per target means
  report volume cannot outrun *target* volume, and today the only target type is a message — itself
  created behind the send rate limit and the same permission. So inflating this table costs an attacker at
  least what inflating `messages` costs, and the row is far smaller. A ceiling would also have to refuse
  reports when full, which is the property that made a ceiling wrong for the audit log: a moderation
  queue you can fill up to stop other people reporting is worse than one that grows.
- **Reopens if**: a target type arrives that is **not** created behind a rate limit — `user` and `channel`
  are both reserved in `reports.target_type`, and a reporter could file one report against every account
  on the instance, which is bounded by the instance's user count rather than by anything they have to pay
  for. M74 owns those types and should weigh a per-reporter open-report cap at the same time as the
  per-user filing limit its entry now carries. Also reopens if the dedupe index is ever dropped or made
  non-unique, since it is the whole of this argument.
- **Reopened at M34, and accepted again.** M34 accepts `user` (3), from a voice channel, and the open-report
  index gains the guild, so a user is reported once per guild. A reporter can now hold one open report
  against every other member of every guild they are in, not only every message they can see. That is
  bounded by the guilds they joined (100 by default, each through an invite) times those guilds' members,
  each needing a voice channel they can see, and filed at the instance's general request rate. So it
  still costs a reporter a membership per guild and a request per report, and one reporter puts at most
  one open report per member into a guild's queue.
  The answer stays M74's per-user filing limit and its per-reporter cap, whose entry already owns them.
  **Reopens if** a guild's queue is seen flooded by one reporter's user reports before M74, or a target type
  needing no membership at all arrives (`channel`, or a user reported from no guild).

---

## M16a — message edit history read surface

### The edit-history read hands a moderator any message's current text, with no report involved
- **Raised**: M16a, `/code-review`, against the finished branch
- **Verdict**: accepted, and deliberate — but it is **this** milestone's decision rather than M16's, which
  is the correction that produced this entry
- **Why**: `GET /channels/{channel_id}/messages/{message_id}/history` authorizes through
  `guildauth.AuthorizeChannelIgnoringVisibility`, so a `PermManageMessages` holder reads it whether or not
  an overwrite currently denies them `PermViewChannel`. That much is M16's answer applied one step later,
  and deliberately so: its own reopening condition says a *narrower* gate here would be "a bug in
  whichever came second".

  What is new is the **reach**. M16's content disclosure is bounded by a report existing — its entry lists
  that as one of three bounds, in the words "the queue listing carries no content at all, so this is one
  route and not two". There are now two, and the second takes a bare message id. So a moderator denied
  view on a channel can read the current text of *any* message in it, one id at a time, with nobody having
  reported anything.

  **The envelope carries more than the text, and saying "content" understates it**: `author_id`,
  `edited_at` and `deleted_at` come back too. For a reported message M16 already disclosed the author
  (`target_author_id`), so the new part is that all of it is reachable for an *unreported* message —
  including who wrote a message in a channel the reader cannot open. Listed explicitly because a reader
  checking this entry against the code should not have to discover it from the struct. `current_content` is the sharp edge rather than the versions: it is the live message,
  and it makes this the single-message read the API otherwise deliberately does not offer.

  Accepted because the alternative reintroduces the failure the field exists to prevent. There is no
  `GET /channels/{id}/messages/{id}`, so dropping `current_content` leaves a moderator holding every
  version a message used to have and no way to learn what it says now — which is precisely the question a
  report about an edited message asks. The permission is therefore the boundary here as it is in M16's
  entry, and `PermManageMessages` is not in `defaultEveryonePermissions`: a guild grants it on purpose, to
  somebody it is already trusting to delete other people's messages in that guild.

  Two things genuinely bound it and are worth stating so a later reader does not assume more. The refusal
  downgrade is intact, so somebody who can neither view nor moderate is answered 404 and learns nothing —
  that has its own test, because lifting the view *requirement* and lifting the *downgrade* look like one
  change and are two. And rule 13's exclusion is in the query, so E2E content is unreachable here
  regardless of everything above.
- **Reopens if**: `PermManageMessages` is ever granted by default, which is the condition M16's entry
  already names and which this route makes sharper, since it is reachable without a report. Or if a
  single-message `GET` is ever added — at that point `current_content` is no longer the only way to answer
  "what does it say now", the argument above dissolves, and this route should be narrowed to versions
  alone rather than left as the widest reader by accident. Or if a guild-scoped surface becomes capable of
  carrying E2E content, which is M16's third bound and is the one thing here that does not depend on the
  permission model at all.

### An author reads the prior versions of their own messages
- **Raised**: M16a, at design time — the roadmap entry asked for it to be decided rather than defaulted
- **Verdict**: accepted, and deliberate — the disclosing direction, for once
- **Why**: `History` lets a message's author read its history without `PermManageMessages`. Refusing
  somebody the prior versions of their own words is hard to defend, and the carve-out discloses nothing to
  anybody new: they wrote every version in it. It is checked after the row is loaded, so it is an
  authorization question rather than an input one (M12's "refuse before explaining"), and it only ever
  *widens* who may read — a bug in that branch cannot turn into a disclosure to a stranger, which is why
  it is the safe direction for a carve-out to fail in.

  Recorded because it is the one place M16a's reader is not a moderator, and because M15's erasure entry
  named "M16a's disclosure decision widens the reader beyond moderators" as its own reopening condition.
  That condition was written before this decision existed and fires on it as literally worded; it is
  reworded in the same commit as this entry rather than left to be argued about later. The exposure that
  entry accepts is unchanged — an author reading their own text is not somebody else reading it.
- **Reopens if**: the carve-out is ever widened past the author — to a channel's members, to everyone who
  can read the backlog, or to a role — at which point M15's erasure entry genuinely does reopen, because
  what nobody can erase would become readable by people who did not write it.

### `message_edit_history` grows without bound, and a moderator cannot remove a row from it
- **Raised**: M16a, `/security-sweep` (the unbounded-growth class `/security-review` cannot report at any
  confidence)
- **Verdict**: accepted risk
- **Why**: nothing bounds how many versions a message accumulates. `Update` carries no edit counter and no
  cooldown, `auth.RunSweeper` does not touch this table, and there is no delete query for it anywhere —
  the only `ON DELETE CASCADE` fires on a *hard* message delete, and M15 made message deletion soft. So
  every edit appends a row that nothing in the product can remove.

  Per request the cost matches a send and the shape does not, which is the part worth recording. An edit
  stores the content the edit *displaced*, so posting 4,000 characters and then editing repeatedly writes
  up to 4,000 characters per request — 16 kB in an emoji-heavy script, since the bound counts runes
  (M15). The same bytes sent as messages would be visible in a channel, enumerable by a listing, and
  deletable by a moderator holding `PermManageMessages`. These are none of those: no surface enumerates
  history rows across messages, and deleting the message leaves them in place because the delete is soft.
  Filing the equivalent volume as *reports* is bounded by `000021`'s partial unique index; nothing
  equivalent bounds this.

  Accepted rather than fixed because both fixes are worse than the thing. An edit ceiling makes a message
  uneditable after N corrections, which is the worse product and — on the one table whose rows can never
  be erased — the worse privacy story. A retention window forgets exactly the version somebody opened the
  history to look at, which is the argument `audit_log_entries` already carries for not being swept; M125
  owns pruning if it is ever wanted. What holds today is the base rate limiter, which is the same thing
  holding `messages` itself.
- **Reopens if**: an automation path reaches `Update` without passing the per-IP limiter — webhooks (M60)
  and bot automation (M22) are both that shape, and both would make edit volume cheap in a way a human
  client is not. Also reopens if message deletion ever becomes hard rather than soft, since the cascade
  would then be a real deletion path and this entry's premise inverts. Also if a per-guild storage quota
  arrives (M125's territory), at which point this table needs to be inside it rather than beside it.

### An Instance Admin reads any message's history on any instance guild, and no record is kept
- **Raised**: M16a, `/security-sweep`
- **Verdict**: not a vulnerability — pre-existing, and outside rule 14 as written
- **Why**: `guildauth.Authorize` short-circuits on ADR 0008's layer 1, so an Instance Admin passes this
  route's gate in a guild they are not a member of and in a channel no overwrite grants them. Rule 14
  requires `instance_audit_log` for "bans, report resolution, license/entitlement changes, admin-tier
  grants" — every one a *mutation*. A read is not named there, and no read is audited anywhere in this
  codebase.

  Not new here: an Instance Admin has read every channel's backlog through `messages.List` since M15 by
  the same short-circuit, so this route widens *what* they reach (prior versions, and content in channels
  hidden from ordinary moderators) rather than *whether* they reach it. Recorded because M16's audit found
  the mutation half of exactly this shape and gave it a tripwire plus a home in M72, and the read half
  would otherwise look covered by that when it is not — M72's instruction says "every guild-scoped path an
  Instance Admin can reach", which reads as though it includes this and means actions.
- **Reopens if**: M72 decides rule 14's "action" includes reads, which is the decision that would make
  this a gap rather than a non-subject — and it is a live question, because an instance operator reading
  private guild conversations unlogged is the case an audit log exists for. Also reopens if the Instance
  Admin tier is ever granted to anyone but the operator, since the whole of this rejection rests on that
  tier being the person who already holds the database.


### A guild's recording log hands its reader every message in the guild, including channels they cannot view
- **Raised**: M16b, at planning — the question the milestone turns on, and nothing in the doc set answered it
- **Verdict**: accepted, and it is the feature rather than a consequence of it
- **Why**: `GET /guilds/{guild_id}/message-audit` returns the content of every message a recording guild
  has produced. There is no per-object step of the kind the two surfaces before it had — M16 bounds
  content by a report existing, M16a takes a bare message id — so this is the widest read in the API, and
  it deliberately does not filter by what the caller can currently see. Filtering on present visibility is
  the tempting answer and fails for M14's reasons one level up: it would let somebody hide what was said
  by locking a channel down afterwards, and a recording a moderator cannot read in the channel that most
  needs reading is not a recording. The boundary is therefore the permission alone, which is why
  `PermViewMessageAudit` is a **bit of its own** (position 21) rather than a reuse. Each of the three
  candidates was rejected for a different reason, recorded in `roles/permissions.go`: `VIEW_AUDIT_LOG`
  reads moderation metadata and its own ledger entry names "the log ever carries message content" as its
  reopening condition, so reusing it would satisfy that condition's letter while doing what it names;
  `MANAGE_MESSAGES` means "delete somebody else's message", and a guild wanting spam removed has not
  decided that moderator reads its private channels; folding it into `MANAGE_GUILD` would mean the only
  way to let somebody read the log is to let them switch the recording off. The bit is granted by default
  to nobody, implied by no other bit, and un-grantable by somebody who does not hold it
  (`refuseEscalation`). `PermAdministrator` confers it, as layer 3 confers every bit in the guild that
  granted it — stated because "implied by nothing" was the original wording here and is not true of the
  one bit whose whole meaning is that it implies the rest.
  Members are told the guild records them — the flag is on the guild payload behind `PermViewChannel`,
  readable by anybody in the guild.
- **Reopens if**: `PermViewMessageAudit` is ever granted by default, implied by another bit, or added to
  `defaultEveryonePermissions` — the same condition M16's entry carries for `PermManageMessages`, and the
  whole of what bounds this. Also reopens if the recording flag stops being readable by ordinary members,
  since the disclosure is accepted on the basis that the people being recorded can find out.

### Members of a recording guild are told nothing until M62a draws the screen
- **Raised**: M16b, at planning — the notice decision its done-when requires
- **Verdict**: accepted risk, with a named home and a gap that is real in the meantime
- **Why**: the notice belongs on screen `6e`, which states the guild's recording status in **both**
  directions and belongs to M62a — settled at M15's planning and recorded in that entry. M16b's own
  obligation is the structural half and is met: `message_audit_enabled` is on the guild payload behind
  `PermViewChannel`, so any member can read it and a client can state either case positively rather than
  letting the absence of a warning carry a meaning nothing guarantees. **The gap is the interval.** No
  client renders that field today, so between this milestone and M62a a guild can record its members with
  nothing telling them. That is stated here rather than discovered at M62a, because a done-when satisfied
  by an API field reads as though the product tells people, and it does not yet.
- **Reopens if**: M62a ships without the negative case, which is the half that makes the positive one
  trustworthy. Also reopens if recording ever becomes settable by anybody other than the guild's owner,
  since "the person who decides is the person who answers for it" is part of why one screen is enough.
  M62a additionally owns the question of whether a member is told at the moment they *join*, which is
  recorded in its entry and will land here with its own reopening condition.

### An Instance Admin cannot start a guild's recording, which is the first place layer 1 is narrower than layer 2
- **Raised**: M16b, at planning
- **Verdict**: deliberate narrowing, not an accepted risk — and temporary by construction
- **Why**: ADR 0008 makes the Instance Admin tier an instance-wide authority that acts on guilds it is not
  in, and `guildauth.Authorize` short-circuits on it everywhere. `guilds.mayFlipMessageAudit` refuses it
  for this one field, because rule 14 requires every Instance Admin action to reach `instance_audit_log`
  and that table is M72's: the tier could otherwise switch recording on for a guild it has never joined,
  read everything said afterwards, and leave nothing anywhere that says it did. The answer was first taken
  the other way — allow it, ledger the gap, as M16a did for the read — and reversed on reversibility:
  lifting a refusal when M72 lands is additive, while withdrawing a capability operators have built around
  is not. **What it buys is narrow and should not be oversold**: `Decision.Allows` still answers for layer
  1 on the *read*, so an Instance Admin reads any recording guild's log, which is M16a's entry above and
  stays open. The line drawn here is between reading what a guild chose to collect and deciding what the
  instance collects about a guild that chose nothing.
- **Reopens if**: M72 lands, at which point the action becomes recordable and the refusal should be
  lifted rather than left as folklore. **Also reopens if a second layer-1 exception appears anywhere** —
  one exception is a documented departure, two that do not know about each other are a rule enforced by
  nobody, and at that point it needs a mechanism the way `revokeEverything`, `RequireLiveSession`,
  `factorProof` and the `guildauth` chokepoint each did.
- **Amended at M16b's `/security-sweep`, verdict unchanged, consequence added.** The refusal is
  **symmetric** and the entry above only argued the "on" direction. `UpdateGuild` is the only writer of
  the column and there is no instance-admin guild surface at all (`/instance` is operator-token bootstrap
  and invites), so an Instance Admin can no more switch a guild's recording **off** than on. An operator
  taking a complaint — "this guild is recording us and we want it stopped" — has no lever short of
  deleting the guild, which destroys every channel and message in it and punishes the members for the
  owner's choice. That is heavier than the situation usually warrants, and it is a real cost of choosing
  the reversible direction. Accepted rather than fixed because the alternative reintroduces exactly what
  the entry withholds: a tier that can reach into a guild's recording setting while rule 14 has nowhere to
  record that it did. M72 should settle both directions together rather than lifting only the one this
  entry names, and the banning and unpublishing levers `guilds.discoverable_locked_at` already models —
  an admin lock the owner's own toggle is refused against — is the shape worth copying if it wants a
  narrower answer than "delete it".

### `message_audit_entries` grows without bound and a recording guild roughly doubles its message storage
- **Raised**: M16b, at planning — the class `/security-review` structurally excludes
- **Verdict**: accepted risk — it is what the guild asked for, and the alternative defeats the feature
- **Why**: a recording guild writes one row per message, one per edit and one per delete, each carrying a
  full copy of the content, on a table nothing sweeps. Growth is therefore faster than `messages` itself
  and unbounded, and it is gated only at the *toggle*: once recording is on, every member with
  `SEND_MESSAGES` adds rows at the send rate limit. That is the shape the `audit_log_entries` entry
  accepts and this one is wider, which is why the roadmap calls it "the expensive choice" and why the
  default is off. A recording you can exhaust, or one that refuses writes when full, is not a recording.
  **Unlike the audit log, this one has a lever**: M125 now names this table in its pruning scope, which
  M16b's planning found it had never been told about despite three documents promising it. A guild that
  switched recording on for itself and can switch it off is not the accountability record
  `audit_log_entries` is, so a retention window is coherent here where it is not there.
- **Reopens if**: M125 ships without this table after all, which would leave the growth with no lever at
  all. Also reopens if a per-guild storage quota arrives, at which point the ceiling belongs beside the
  channel and role ones rather than here — and this table, not `messages`, is what a recording guild fills
  first.

### A recording log's read is a bulk-export primitive and sits in the ordinary rate-limit bucket
- **Raised**: M16b, `/security-sweep`
- **Verdict**: not a vulnerability — consistent with the surface it most resembles, and the bit is the
  boundary
- **Why**: `GET /guilds/{guild_id}/message-audit` returns up to 100 full message bodies per request and
  pages backwards without limit, so a `VIEW_MESSAGE_AUDIT` holder can pull a recording guild's entire
  conversation as fast as the base limiter allows. There is no stricter bucket, and it carries the
  highest-value payload per request in the API. That is deliberate and matches `GET
  /guilds/{id}/audit-log`, which is the same shape — a paginated moderation read in the base bucket whose
  gate is a permission granted to nobody by default. A stricter bucket would throttle the legitimate use
  (an investigation reads a lot, quickly) without bounding the illegitimate one, because the holder can
  simply read slower; what bounds this is who holds the bit, which is the disclosure entry above. Recorded
  because rate limiting is a class `/security-review` cannot report at any confidence and this is exactly
  the surface somebody will raise it about.
- **Reopens if**: the bit is ever granted by default or implied by another, which is the disclosure
  entry's condition and the only thing standing here — or if an export surface arrives that makes bulk
  reads a first-class operation, at which point the per-*user* throttle §14.14 wants for reports is the
  same question asked here.

### "Private" describes the tag, not the message it is on
- **Raised**: M17, at planning — the word needed defining before anything was built
- **Verdict**: not a vulnerability — a naming hazard, closed by making the API say what it means
- **Why**: a private tag is invisible to everybody but its creator: absent from their tag listing, absent
  from the tags on any message they read, and refused as 404 by id. What it does **not** do is make the
  message private. Somebody who privately tags a message `evidence` has annotated something the whole
  guild can still read, and nothing about the tag changes who sees the message. That is the correct
  design — tags annotate, restriction is M61's whispers — and it is written here because "private" is a
  word members will read as stronger than it is. The contract says so in both schema descriptions.
- **Reopens if**: a tag ever gates *visibility* of anything, at which point the privacy of the tag and the
  privacy of what it marks stop being separable and the word has to mean one thing. Also reopens if tag
  names become searchable across a guild, since a private tag's name would then be a channel for its
  creator to leak through without anyone seeing the tag itself.

### Creating a shared tag changes a guild's vocabulary and writes no audit entry
- **Raised**: M17, at planning
- **Verdict**: accepted risk — the alternative costs more than the entry is worth
- **Why**: rule 2 covers guild-scoped *administrative* mutations, and applying or removing a tag
  exercises authority over nobody, so those are outside it the way a message send is. Creating a **shared**
  tag is closer to the line — it adds to something everybody sees and needs `PermManageMessages` — and it
  is still not audited. Two reasons. The entry would carry a tag id and a name and nothing else, which is
  a thin record to page a moderation log for. And the verb would have to join `guilds.AuditActions()`, and
  therefore the vocabulary `GET /guilds/{id}/audit-log` validates an `action` filter against, which M14's
  tripwire exists to make a decision rather than a reflex. Bounded instead: 200 shared tags per guild, and
  the permission is granted to nobody by default.
- **Reopens if**: a tag gains a *consequence* — one that hides a message, routes it, or changes who can
  see it — at which point creating one is an administrative act with an outcome and belongs in the log.
  Also reopens if the shared ceiling is raised far enough that "bounded" stops being the answer to why
  nobody needs to audit it.
- **Amended at M17's `/security-sweep`, verdict unchanged for creation, and its first sentence was too
  broad.** "Applying or removing a tag exercises authority over nobody" holds for your *own* applications
  and not for somebody else's: a moderator taking another member's label off a message is authority over
  that member, and deleting a shared tag cascades away every other member's applications of it. Rule 2
  says administrative "whoever performs it", and the sweep reproduced a moderator removal writing no entry
  while the same moderator deleting that member's message wrote one. Both are now audited — `tag.remove`
  and `tag.delete`, written only when the act reaches somebody else's tagging. Creating a shared tag, and
  deleting one only its deleter ever applied, remain unaudited for the reasons above: vocabulary, not
  authority over anybody.

### `message_tag_applications` grows with tagging and nothing sweeps it
- **Raised**: M17, `/security-sweep`'s category rather than `/security-review`'s
- **Verdict**: accepted risk — bounded per message, unbounded in total, and the totals are small
- **Why**: a row per (tag, message) pair, cascading away with either. The per-message bound is real: a
  message can carry at most the guild's tag count, which the ceilings cap at 200 shared plus 100 private
  per member. The total is not bounded — it grows with messages tagged — but each row is four bigints and
  a timestamp with no content, which is the difference from `message_audit_entries`, where the same
  argument had to accept a full copy of every message. Applying is permission-gated and rate-limited like
  any mutation.
- **Reopens if**: tags gain a payload — a note, a colour, anything that makes a row more than a pairing —
  or if an automation path reaches `Apply` without passing the per-IP limiter, which is M22's and M60's
  territory and the same condition `message_edit_history`'s entry carries.

### The private-tag ceiling is a count and an insert, and two requests can both pass it
- **Raised**: M17, `/code-review` and then `/security-sweep`
- **Verdict**: accepted risk — the overshoot is bounded by one burst, and the ceiling is a nuisance bound
  rather than an authority one
- **Why**: `checkCeiling` counts a member's private tags and `CreateMessageTag` inserts, in one READ
  COMMITTED transaction with no lock, so two creates can each see 99 and both commit. Shown by hand in
  psql: two sessions interleaved with the second committing between the first's count and its insert, both
  counted 94 and both inserted. It did **not** reproduce under load (30 concurrent requests landed exactly
  at 100), which is M15's point about races that are real and too rare to hit by racing. The overshoot is
  bounded by how many requests land inside one window, never cumulative: once the count is at or over the
  cap every later create is refused. What the ceiling defends against is one member writing rows without
  limit, and a burst-sized overshoot does not reopen that. M12's role-position race took an advisory lock
  because position is the hierarchy M13 enforces over, and a collision there is a wrong answer; one tag
  too many is not.
- **Reopens if**: anything reaches `Create` without passing the per-IP limiter (a bulk import, M22's
  automation, M60's webhooks), which widens the window from a burst to a loop; or the ceiling starts to
  mean something beyond nuisance, such as a quota an instance bills or sizes against.

### Near-identical tag names get past the uniqueness indexes
- **Raised**: M17, `/code-review`
- **Verdict**: not a vulnerability
- **Why**: the partial unique indexes key on `lower(name)` and `checkName` trims and normalizes nothing,
  so `spam`, `spam `, ` spam` and an NFD or zero-width-joined `spam` are distinct tags that look the same
  in a picker. That is a legibility problem only among people who can already create shared tags, because
  a **shared** name needs `PermManageMessages`, and a **private** name is seen by nobody but its creator.
  Nobody without the moderation bit can put a lookalike in front of anybody else. Normalizing would also
  mean the instance deciding what counts as the same word in every script, which is the argument
  `checkName`'s comment makes for leaving names alone.
- **Reopens if**: creating a shared tag stops needing the moderation bit, or a private tag becomes visible
  or searchable by anyone else. Both would put a lookalike in front of somebody who did not choose it.

### An ownership transfer does not ask the recipient
- **Raised**: M13a, at planning
- **Verdict**: accepted risk — the refusal at the ceiling bounds it, and consent would double the milestone
- **Why**: `POST /guilds/{guild_id}/owner` makes the recipient owner immediately. Two harms follow from not
  asking. A guild's owner answers for it — its moderation, and whatever it holds — and somebody can be
  made that without agreeing. And ownership counts against the owned-guild ceiling, so handing a victim
  unwanted guilds eats the allowance they would use to create their own. The second is bounded where it
  matters: a recipient at the ceiling is refused, so a transfer can never push somebody past it — true
  because the count is taken under a per-account lock that Create takes too, which /code-review found
  missing on the first draft, where concurrent transfers from different guilds could — and a
  recipient below it can delete or transfer the guild away again — owner-only actions they now hold. An
  offer-and-accept flow closes both, and costs a second endpoint and a table of pending offers with a TTL
  and a sweep, which is roughly the milestone again.
- **Reopens if**: ownership starts to carry a cost the recipient cannot shed by deleting — billing, a
  paid tier, legal responsibility an instance attaches to ownership, a moderation duty with a deadline —
  or if M72a's entitlements make the ceiling large enough that exhausting it stops being the bound it is
  now. Also reopens if transfers show up in abuse reports, which is the evidence this reasoning predicts
  will not arrive.

### A former owner's in-flight request can still act as owner for one transaction
- **Raised**: M13a, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: the transfer holds the guild row against every path that reads `owner_id` off it — `Delete`,
  `Update`, `RemoveMember`, the transfer itself — but role and member management decide layer 2 through
  `guildauth.Authorize`, which resolves unlocked. A grant authorized a millisecond before a transfer
  commits can land after it. That is every demotion's window, and the M15 mute-race entry's reasoning:
  ownership is the strongest demotion, not a new class of race.
- **Reopens if**: something takes a guild *from* an owner acting against it — M72's enforcement
  transferring an abusive owner's guild is the likely one — where the owner racing the transfer is the
  expected case rather than a contrived one.

## M18 — gateway protocol core

### HELLO tells anybody who connects the server's version
- **Raised**: M18, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: HELLO is sent before IDENTIFY and carries `version`, so an unauthenticated socket learns which
  release is running. The same fact is already public by obligation: `GET /meta` answers unauthenticated
  with the source revision, because AGPL §13 owes the source offer to everyone. The version is also what
  lets a client refuse an incompatible server with a message naming the side to upgrade (ADR 0033), which
  the client cannot do without it.
- **Reopens if**: `/meta` stops disclosing the revision, or an instance gains a reason to hide its release —
  at which point HELLO would be the one place still announcing it.

### A close reason tells a token holder that its sign-in has ended
- **Raised**: M18, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: IDENTIFY and RESUME close with 4004 "invalid token" for a token that does not verify and 4004
  "signed out" for a verified token whose sign-in ended. Telling the two apart needs a token the instance
  signed for that account, whose holder learns only what the REST routes behind `RequireLiveSession`
  already answer. Nothing about an account that the caller holds no token for is distinguishable.
- **Reopens if**: the distinction ever depends on something other than a verified token — a reason that
  differs for an unknown account against a known one, say.

### A disconnected session holds a replay buffer for two minutes, sixteen per account
- **Raised**: M18, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: a session keeps up to 512 frames and 1 MiB for `ResumeWindow`, and an account may hold sixteen
  sessions per process, attached or not, so one account can pin 16 MiB for two minutes. The buffer fills
  only with events the account may receive, from guilds it belongs to, so filling it needs busy guilds as
  well as sessions, and each session needs a sign-in, which is rate-limited per address and gated by
  registration. A fresh IDENTIFY from a device supersedes that device's detached sessions, so a reconnect
  loop does not accumulate them.
- **Reopens if**: registration loses its anti-automation (M67a) or its invite gate on the flagship, or M93's
  metrics show replay buffers as a meaningful share of a process's memory.

### The rate-limit store fails open when Redis cannot answer
- **Raised**: M18, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: M18 made the Redis-backed store real, and with it the fail-open `onStoreFailure` has had since
  M1: a store that errors lets the request through, on REST and at IDENTIFY alike. Failing closed would
  turn a Redis outage into a total outage of every rate-limited route, sign-in included. What stays
  bounded without the limiter: argon2id runs behind its concurrency gate, so a login flood during an outage
  costs throughput rather than memory, and nothing an attacker sends can make the store fail.
- **Reopens if**: a client can cause store errors, since that turns the fallback into a bypass; or a limit
  becomes a security control with nothing behind it — a lockout after failed logins, say, or a second-factor
  attempt counter kept only in the limiter.

### A revocation's cutoff trusts the replicas' clocks
- **Raised**: M18, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: a revocation closes connections opened with a sign-in minted before its cutoff snowflake, and
  snowflakes from different replicas compare only as well as the replicas' clocks agree. Skew in one
  direction closes a connection opened just after the revocation, which reconnects at once. In the other it
  misses a connection opened just before, and the periodic liveness check closes that one within
  `LivenessInterval`, because it asks about the sign-in rather than trusting the cutoff.
- **Reopens if**: the periodic check is removed or its interval lengthened past the access token's life, or
  replicas run without synchronized clocks.

### A lost revocation leaves a connection open until the next liveness check
- **Raised**: M18, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: revocations travel on the bus, which is at-most-once, so one can be dropped. The connection it
  should have closed is closed by the heartbeat's liveness check within `LivenessInterval` (five minutes),
  a third of the fifteen minutes §17.10 already accepts for a signed-out token on REST. Checking every
  heartbeat instead would put a database read on every connection every forty seconds.
- **Reopens if**: the interval is raised to or above `AccessTokenTTL`, or the bus drops messages often
  enough that the interval is the ordinary close rather than the fallback.

### A resumed stream replays frames authorized before a permission change
- **Raised**: M18, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: each frame in a session's buffer passed the audience check when it was fanned out, which is the
  moment a connected client would have received it. A client that was disconnected then receives it on
  resume, up to two minutes later. It is what an attached client would already hold, delivered late rather
  than a wider audience.
- **Reopens if**: the resume window grows long enough that "late" means "after a demotion the member was
  meant to feel", or an event type carries something whose authorization is meant to lapse — E2E key
  material being the obvious future case.

### The per-address cap does not bound unidentified sockets across many addresses
- **Raised**: M18, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: the sweep found one address able to hold about four hundred sockets with no credential behind
  them, which is now bounded at sixty-four per address (IPv6 by /64) and ten seconds each. What remains is
  the same attack from many addresses, which is network-scale denial of service: the process cannot tell
  a botnet from a busy instance, and the bound belongs to whatever sits in front of it — the flagship's
  Ingress (M112) or a self-hoster's proxy.
- **Reopens if**: an instance runs with nothing in front of it, or M93's metrics show unidentified
  sockets as a meaningful share of a process's connections.

### A token from an ended sign-in can supersede its device's detached sessions before it is refused
- **Raised**: M18, `/security-review` (excluded there as denial of service)
- **Verdict**: accepted risk
- **Why**: IDENTIFY registers the new session before it asks whether the sign-in is live, which is what
  leaves a concurrent sign-out no gap to fall into, and registering supersedes the device's detached
  sessions (`gateway.newSession`, then `checkLive`). So a token from a sign-in that has ended, presented for
  the same device, is refused only after the device's detached sessions are dropped. The owner loses their
  resume buffer and identifies afresh, losing nothing but a resync. It needs an access token for that very
  device, under fifteen minutes old, held by somebody else, which is a stolen credential, and the token can do
  nothing else here.
- **Reopens if**: a detached session comes to hold something a resync cannot rebuild, or superseding starts
  doing more than dropping buffers. Either would make it worth checking liveness before superseding, which
  means taking the account's session limit without counting the sessions about to be superseded.

## M19 — daemon as gateway client

### An instance served over plain HTTP gets the daemon's tokens over plain WebSocket
- **Raised**: M19, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: `credentials.ParseInstanceURL` admits `http://` for a self-hosted instance behind a proxy on a
  private network, and the gateway URL follows the instance's scheme, so such an instance gets IDENTIFY's
  access token over `ws://`. It already gets the password at login and the refresh token at every renewal
  over the same cleartext. The CLI says so out loud at the login that chose it. The gateway adds a channel
  and no new class of exposure.
- **Reopens if**: `http://` stops being refused for public hosts by convention and starts being chosen for
  them, or the daemon gains a credential the REST path never carries over that connection.

### The instance's HELLO steers how often the daemon refreshes
- **Raised**: M19, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: the daemon judges expiry on the instance's clock (ADR 0010), so a `server_time` far ahead makes
  every token look expired and one far behind makes them look fresh. The instance that sends HELLO is the
  one that issued the token and decides whether it is valid, so it gains nothing it did not have. A forged
  HELLO from anybody else needs the TLS connection. Refreshes are spaced at least `minRefreshGap` apart
  whatever the estimate says, so rotation cannot be driven into a loop.
- **Reopens if**: the gateway and the refresh endpoint can be different parties (a gateway on another
  origin), or the refresh floor is removed.

### A panic in the gateway connection is logged with its value
- **Raised**: M19, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: `converse` recovers a panic and logs `Interface("panic", p)`. Nothing on that path panics with a
  value built from a frame: decoding errors are returned and logged as the event type only, and the state's
  appliers panic on nothing they are given. So the value is a runtime error naming code, not content.
- **Reopens if**: a sink or decoder panics with a value derived from the payload, such as a message's text
  in a formatted panic, at which point the log carries content rule 13's spirit keeps out of it.

### A running daemon adopts whatever credential appears in its state directory
- **Raised**: M19, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: the watcher reloads on any change to `account.json`, and the daemon signs in with what it finds.
  The directory is `0700` and per-user (`paths.StateDir`), so whoever can write that file is the account the
  daemon runs as, which is the trust boundary ADR 0025 draws for the credential itself. They could equally
  run their own daemon.
- **Reopens if**: the state directory's mode is relaxed, or the daemon comes to run as a different account
  from whoever writes the store (a system service, which CLAUDE.md forbids).

### The daemon logs the account's username and display name at every READY
- **Raised**: M19, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: both are public within any guild the account shares, both pass `termsafe.Text` first, and the log
  lives in the `0700` state directory beside the credential it would be less valuable than. The username was
  already logged at every sign-in since M7.
- **Reopens if**: the daemon's log leaves the machine (a crash reporter, a support bundle uploaded on the
  user's behalf), or the line grows to carry something that is not already visible to other members.

## M20 — daemon↔client local IPC

### Any process running as the user can act as the account through the relay
- **Raised**: M20, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: the attach socket is the first-party tier by decision (rule 16, B1): every process running as
  the user can attach, and the relay performs anything the account may do outside `/auth/*`, `/instance/*`
  and `/users/@me/sessions` — deleting a guild, transferring its ownership. Those processes can already read
  the state directory, and on the file backend the refresh token itself; on Linux an unlocked Secret Service
  answers them too. The socket adds no reach that tier lacked, and the credential surfaces stay off it.
- **Reopens if**: the socket admits anything below the first-party tier, or the credential's storage gains
  per-process access control (a keyring that prompts per application) that the relay would then bypass.

### A local process can hold every attach slot, or make the daemon buffer gigabytes of relayed bodies
- **Raised**: M20, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: 64 clients, each holding a slot for the ten-second handshake, deny the CLI the socket; 64 clients
  with 16 requests each against endpoints answering near the 8 MiB body cap make the daemon hold that much
  at once. Both need a process running as the user, which can stop the daemon outright with a signal.
  Every bound that matters against the *instance* — the body cap, the frame caps, the queue drop — holds.
- **Reopens if**: the socket admits another tier, or a daemon component other than the relay starts
  holding per-client memory that is not bounded by the queue.

### A squatted named pipe could impersonate the CLI that connects to it
- **Raised**: M20, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: a pipe server can impersonate a client at the level the client allows, and Windows defaults to
  full impersonation. go-winio's `DialPipeContext` dials with `SECURITY_SQOS_PRESENT` and
  `SECURITY_ANONYMOUS` (`tryDialPipe`), so a squatter learns nothing it can act as, and `ipc.DialAt` then
  refuses a pipe another account owns before writing a byte.
- **Reopens if**: the dial moves to `DialPipeAccessImpLevel` with a higher level, or the owner check moves
  after the first write.

### A relayed request can make the session renew by drawing a 401
- **Raised**: M20, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: the relay reports a 401 with `Rejected`, which renews the token. It needs the instance to refuse
  the daemon's own token, which a live sign-in only meets on a revoked one, and renewals are at least
  `minRefreshGap` apart however often they are asked for.
- **Reopens if**: an endpoint answers 401 to a valid token for a reason of its own, or the refresh floor
  is removed.

### The attach socket briefly has the umask's mode before it is narrowed
- **Raised**: M20, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: `attach.Listen` binds and then `chmod`s to `0600`, so for an instant the socket's mode is the
  umask's. It sits inside the `0700` state directory, which nobody else can traverse, so the window opens
  nothing. The chmod is for a directory somebody loosened.
- **Reopens if**: the socket moves out of the state directory, or the directory's mode stops being
  enforced (`paths.tighten`).

## M20a — first usable client, end to end

### Leaving and rejoining sheds a member-tier restriction
- **Raised**: M20a planning (question F), from the rejoin question M13 routed to the first join path
- **Verdict**: accepted risk
- **Why**: `RemoveMember` deletes the departing member's own overwrites, so a rejoin restores nothing — the
  property M13 wanted, since a silently restored deny is one nothing explains. Read the other way, a
  moderator's member-tier deny ("may not post in #general") lasts until its subject leaves, which needs no
  permission, and redeems any live invite. Keeping the deny's bits across a departure was weighed and not
  taken (F1): it is restrictions that should outlive a departure, and they belong with timeouts and bans,
  which are M74's. `TestARejoinIsACleanSlate` pins the behavior, and `member.join` records each arrival
  with the invite it used, so the cycle is visible in the audit log if not prevented.
- **Reopens if**: M74 lands without settling it, or M72a's direct join lands before M74, which makes the
  cycle free of any invite a moderator could revoke.

### A kicked member can rejoin through any live invite
- **Raised**: M20a planning
- **Verdict**: accepted risk
- **Why**: no guild ban exists. `PermBanMembers` anticipates one and no milestone builds it, so a kick
  removes a member until they hold a live invite, which is also what a kick means on Discord. A guild's
  answer today is to revoke its invites, which `MANAGE_GUILD` can list and revoke.
- **Reopens if**: M74 builds guild bans and they do not gate both invite redemption and M72a's direct join.

### An Instance Admin can create and revoke invites into any guild, and only the guild's log records it
- **Raised**: M20a, part 3
- **Verdict**: accepted risk
- **Why**: `guildauth` passes the tier at layer 1, so invites reach as far for it as for an owner — M17's
  settlement for tags, chosen over a second layer-1 exception. The guild's own audit log names the admin as
  the actor of `invite.create` and `invite.revoke`; rule 14's `instance_audit_log` does not exist until
  M72. The same gap M16a's entry records for the edit-history read.
- **Reopens if**: M72 builds `instance_audit_log` and the tier's guild actions are not routed into it, or a
  tier action ever stops appearing in the guild's own log.

### Any signed-in account can test codes through preview and redemption
- **Raised**: M20a, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: a code is sixteen characters of a twenty-letter alphabet, about 69 bits, so guessing one is
  hopeless at any rate; preview, redemption and revocation also share a 30-a-minute bucket built through
  `internal/platform/ratelimit` (the /64 grouping rule included), and every dead, unknown or malformed
  code is one 404. Preview requires a signed-in account (G1), so the probe is not anonymous either.
- **Reopens if**: codes get shorter, the shared bucket is removed or loosened, or Phase O opens an
  unauthenticated preview without a bucket of its own.

### A preview names a channel to a code holder who cannot see it
- **Raised**: M20a, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: `PreviewInvite` returns the channel's name and id to anyone holding a live code, including a
  member of the guild an overwrite hides that channel from. The invite's creator held view of the channel
  (creation folds `PermViewChannel` in) and chose to hand a way into it to whoever holds the code; the name
  is what a joiner needs to know where they will land. Listing and revoking, which act on invites rather
  than reading one the caller was given, do filter by the channel's view.
- **Reopens if**: a preview starts carrying more of the channel than its name (its topic, its messages),
  or invites can be created by somebody who cannot see the channel.

### A refused redemption holds a share lock on the guild for its transaction
- **Raised**: M20a, `/security-sweep`, against M13a's "refuse on unlocked data, then lock"; re-judged after
  M20a's second `/code-review` strengthened the lock
- **Verdict**: not a vulnerability
- **Why**: `RedeemInvite` locks the guild before it checks membership and the joined ceiling, so a caller
  refused at the ceiling holds the lock for its short transaction. The lock was `FOR KEY SHARE`, which
  conflicts only with deletion, and became `FOR SHARE` so a join cannot answer with an owner a transfer is
  changing: it now also makes a rename, an ownership transfer or a deletion of that guild wait for the
  redemption to finish. It still blocks no insert into a child table, so messages and other joins do not
  queue behind it, unlike the `FOR UPDATE` M13a's lesson was about. Reaching it needs a live code, and each
  attempt is one short transaction inside the 30-a-minute bucket.
- **Reopens if**: the lock taken there becomes `FOR NO KEY UPDATE` or stronger, a path reaches it without a
  live code, or the bucket is removed.

### An invite code typed on the command line is in the process list and the shell history
- **Raised**: M20a, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: `norite invite show|join|revoke <code>` take the code as an argument, as M10's `norite instance
  invite revoke <code>` already does, so another account on the same machine can read it from the process
  list while the command runs, and it stays in the shell's history. A code is meant to be handed to people,
  and what it grants still needs a signed-in account to use. The request carries it in a body, never a
  path, so it reaches no server log (ADR 0029).
- **Reopens if**: Norite targets shared multi-user hosts as a supported client environment, at which point
  the code verbs gain a stdin form, as `message send --content -` has.

### An API token holding `guilds.write` can create invites
- **Raised**: M20a, `/security-sweep`, beside the redemption fix
- **Verdict**: not a vulnerability
- **Why**: creating an invite is bounded by the owner's `PermCreateInvite` on the channel, as every
  delegated guild action is bounded by its owner's permissions, and a bot handing out invites is an
  ordinary use of a guild-management token. Redeeming is where the line is drawn: joining puts the
  account itself into a guild, so since M20a's sweep it needs a logged-in person, as an ownership transfer
  does.
- **Reopens if**: invites gain a power beyond letting an account in (a role granted on joining, say), or
  tokens gain per-guild scoping, at which point a token's invite into a guild it was not scoped to is
  the escalation.

### A message's content can draw lines shaped like another message
- **Raised**: M20a, second `/security-sweep`, against the terminal client
- **Verdict**: not a vulnerability
- **Why**: `termsafe.Block` keeps line breaks, so one message can carry text reading "Alice  12:00". The pane
  draws every content line indented two columns and unstyled (`messageLines`), while an author's line starts
  at column zero in bold, which no content can produce: everything that could move the cursor or set a style
  is removed. A message saying something untrue is a message, as in any chat client.
- **Reopens if**: content is drawn unindented, or M43's renderer interprets markup able to style text the
  way an author's line is styled.

### The composer and the code box draw a pasted bidi override as typed
- **Raised**: M20a, second `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: Bubbles' input sanitizer removes control characters from what is typed or pasted, and leaves
  format characters such as U+202E. What the box shows is the person's own input, which `termsafe` leaves
  out of scope ("a person cannot attack their own terminal by typing into it"). Once sent, the message
  reaches every reader through `termsafe.Block`, which replaces it.
- **Reopens if**: either box is ever filled from somewhere other than the keyboard and the clipboard, for
  example a draft synced from another device or a quoted reply, without passing through `termsafe` first.

### The live-invite ceiling is a count and an insert, and concurrent creates can overshoot it
- **Raised**: M20a, second `/security-sweep`
- **Verdict**: accepted risk
- **Why**: `CreateInvite` counts live invites and then inserts, unlocked, the shape the channel ceiling and
  the private-tag ceiling already take (see "The private-tag ceiling is a count and an insert"). The ceiling
  bounds a listing that is returned whole. A burst-sized overshoot needs `PermCreateInvite`, and does not
  make that listing unbounded.
- **Reopens if**: something starts relying on the ceiling as a guarantee rather than a bound, or creation
  becomes reachable without `PermCreateInvite` on the channel.

### A resync makes the client read its whole home again at once
- **Raised**: M20a, second `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: on resync (4100) the client reattaches without backing off and reloads home: one guild listing,
  then one channel listing per guild. Since the same sweep, that is at most `maxHomeGuilds` listings. An
  instance sending READY repeatedly provokes these requests, and every one goes back to that same instance
  through the daemon, so the cost lands on whoever caused it. The client's own work is paced by the
  instance's frames, and what it holds is bounded.
- **Reopens if**: a resync makes the client fetch from anybody other than the instance (link previews,
  media), or home's guild bound is lifted.

## M21 — config file

### A write through a symlinked `config.toml` reaches whatever file the link names
- **Raised**: M21, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: `config.Update` follows the link on purpose (`atomicfile.Options.FollowSymlink`), because the
  config is somebody's dotfile and a rename over the link would detach it. Planting a link means writing
  the user's own config directory, which is already their account. What can be written is narrow as well:
  a target that exists and is not TOML is refused before anything is written (`valid` in
  `daemon/config/edit.go`), and the bytes written are one validated value for a key the contract lists.
  The credential store and the instance wizard do not follow links at all.
- **Reopens if**: a value written by `set` or `import` can carry text chosen by somebody other than the
  user (an import that is not shown and confirmed first), or a second caller sets `FollowSymlink` on a
  file that holds a secret.

### A config keeps the mode its owner gave it, readable or writable by others
- **Raised**: M21, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: `atomicfile.Options.KeepMode` copies the existing file's permission bits, so a `config.toml`
  published at `0644` stays `0644`, and one left `0666` stays that too. No key holds a secret
  (`TestEveryKeyIsWellFormed` refuses a name shaped like one) and no key runs anything: the live keys are
  five colors and a clock. A new file is created `0600`.
- **Reopens if**: a key can name a command, a path that is loaded, or anything else that acts. That is
  M44's chords, whose roadmap entry now carries the refusal of a file others can write.

### An error can name a symbolic link's target, which is text from a filesystem
- **Raised**: M21, `/security-review`, confirmed by `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: `atomicfile.ErrReadOnly` and the permission-read error quote the resolved target, and a
  repository of dotfiles from a stranger can hold a link whose target is named with escape sequences.
  Every error the command tree prints goes through `termsafe.Block` in `cli/cmd/app/main.go`
  (`errorText`), so the text is inert there. A `ParseError` and a `Warning` are sanitized where they are
  made. The terminal client draws a load error in its hint row since M21's part 7, which is the
  condition below arriving: it passes the whole line through `termsafe.Text` in `applyConfig`, and
  `TestAConfigErrorIsDrawnInert` fails without it.
- **Reopens if**: a client prints an error from `daemon/config` or `daemon/atomicfile` without
  `termsafe`. The GUI's equivalent of that row is the next candidate.

### A crash between writing the temporary file and the rename leaves the temporary file
- **Raised**: M21, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: `atomicfile.Write` removes its temporary file on every return, and a killed process returns
  from nothing. For the credential store that file holds a refresh token. It is `0600` from before its
  first byte, in the `0700` state directory, beside the token file it was about to replace, so it is
  readable by exactly who could already read the token. Both older writers behaved the same way before
  they were unified. For `config.toml` the leftover is a dot-file of settings beside the real file.
- **Reopens if**: a temporary file is created anywhere but the destination's own directory, or a writer
  of a secret sets `KeepMode`.

### Another program of the same user can hold the config's lock and stall every write for five seconds
- **Raised**: M21, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: the lock is a file in the `0700` state directory (`lockFor` in `daemon/config/file.go`), so
  only the user's own processes can take it. A writer waits `lockWait` and then fails with `ErrLocked`,
  naming the cause; it never waits without bound, and reading the config takes no lock at all.
- **Reopens if**: the lock moves somewhere another account can open, or a read starts taking it.

### The TOML decoder is quadratic in the keys of one table
- **Raised**: M21, `/security-sweep`
- **Verdict**: accepted risk, after the bound was lowered
- **Why**: measured on a file of nothing but short keys: 6 ms at 16 KiB, 71 ms at 64 KiB, 612 ms at
  256 KiB, 9.99 s at 1 MiB. `MaxFileSize` was 1 MiB and is now 64 KiB, on read and on write, so the worst
  file a client will parse costs about 71 ms a load and about three times that for an edit, which decodes
  three times. The cost is in `go-toml`, not in this repository. Depth is not a problem: the library
  refuses deep nesting outright, in milliseconds.
- **Reopens if**: `MaxFileSize` is raised (`TestTheSizeBoundIsTheOneThatWasMeasured` pins it), the config
  gains a reader that parses on every frame or keystroke, or theme files (M45) are read with a larger
  bound.

### Any program running as the user can flip the same-machine config toggle
- **Raised**: M21, while building the toggle
- **Verdict**: accepted risk
- **Why**: `POST /@daemon/config/split` and `/unsplit` are served to every attach client, and the attach
  socket's tier is first-party and OS-permission-protected (rule 16): whatever can connect runs as the
  account that owns `config.toml` and can rewrite it, and the files beside it, without asking anybody.
  The request adds no authority that account lacks. It takes no body, deletes nothing, and sets aside
  everything it replaces (`internal/toggle`).
- **Reopens if**: the daemon answers a request of its own on the bot-automation port (M22), whose tier is
  a secret and not the account; or a local request gains an effect the account could not have by itself,
  a plugin grant (M89) being the obvious one.

### A daemon older than the toggle sends the request's path to its instance
- **Raised**: M21, while building the toggle
- **Verdict**: accepted risk
- **Why**: a request to the daemon itself reuses the relay's frame under `/@daemon/`, so that no frame
  changes. A daemon from before the prefix existed has no reason to treat it differently and relays
  `POST /api/v1/@daemon/config/split` with its token, as it relays any path. What the instance learns is
  that this account's client asked its daemon to split a config. There is no body. The current daemon
  never relays it: the attach server answers first, and `relay.Target` refuses the prefix on its own
  (`TestTheDaemonsOwnPathsAreNeitherRelayedNorInTheContract`).
- **Reopens if**: a local request carries a body, or a path segment holding something of the user's. An
  older daemon would then deliver that to a stranger's server, and the request needs a frame of its own.
- **Reopened at M22, and answered without a new frame**: `POST /@daemon/automation/enable/{port}` carries
  a port number the user chose. `norite automation enable` sends `GET /@daemon/automation` first, which
  says nothing, and sends the number only to a daemon that answered it. A daemon from before the prefix
  relays that first request and is reported as older; a daemon from M21 answers that it knows no such
  path and relays nothing. Neither is sent the number
  (`TestEnableAsksHowThePortStandsBeforeItSendsAPortNumber`). The condition above stands for anything
  more than that.
- **Reopened at M28, and answered the same way**: `POST /@daemon/voice/join/{channel}` carries a channel
  id. `norite voice join` sends `GET /@daemon/voice` first, and sends the id only to a daemon that answered
  it and can join at all (`TestAnOlderDaemonIsNeverSentTheChannel`,
  `TestAJoinThisDaemonCannotMakeIsRefusedBeforeTheChannelIsSent`). A channel id would tell the instance
  little it does not know, since the channel is its own; the order is kept anyway, so the condition stays
  one rule rather than a judgement per request.
- **Reopened at M30, and answered the same way**: the same join carries a body, the first request to the
  daemon that does: three booleans saying which of the call's audio processing is on, read from the
  client's `config.toml`. It goes in the same request as the channel, which is sent only to a daemon that
  answered `GET /@daemon/voice` (`TestTheSettingsAreSentOnlyWithTheChannel`). What an older daemon would
  have delivered is whether this account cancels echo, suppresses noise and adjusts its gain, which says
  less than the channel beside it.

### Which file wins a shared key at unsplit is decided by modification times anything can set
- **Raised**: M21, while building the toggle; narrowed by `/code-review`
- **Verdict**: accepted risk
- **Why**: unsplit takes the more recently written of the two client files as its base, read from the
  file's own time, which `touch` changes and a restore from backup resets. The time decides one thing:
  which value a `[shared]` key ends with when both files set it differently. `[tui]` and `[gui]` are each
  taken from their own client's file whatever the times say (`config.MergeClients`), every such shared
  key is listed in the answer, and both files and the replaced `config.toml` are kept as
  `*.before-unsplit`, never overwriting an earlier copy.
- **Reopens if**: unsplit starts deleting what it replaces, or `[shared]` gains a key whose value
  choosing wrongly does harm that reading the answer would not catch.

### The daemon watches the directory its config directory is in, and hears what else is written there
- **Raised**: M21, `/security-sweep` of the finished branch
- **Verdict**: accepted risk
- **Why**: a watch is on an inode, so `~/.config` is watched as well as `~/.config/norite`, or a config
  directory that is removed and restored is never noticed again. Every program that creates or renames a
  file directly in `~/.config` therefore wakes `configwatch`, which compares the name to the config
  directory's and drops the event; nothing is read, logged or sent. With `XDG_CONFIG_HOME` pointed under a
  directory other accounts can write to, those accounts can generate such events, and enough of them to
  overflow the queue is treated as "the config may have changed", at most one notification per 100 ms,
  each costing an attached client about 30 µs to re-read a config that did not change.
- **Reopens if**: an event's name is ever logged or forwarded, or a reload becomes expensive enough for ten
  a second to matter (a theme file read on every reload, M45, is the first candidate).

## M22 — local bot-automation port

### Any program running as the user can mint an API token through the attach socket
- **Raised**: M22, at planning, on reopening M20's refusal of `/auth/*`
- **Verdict**: accepted risk
- **Why**: the relay now reaches `/auth/tokens` and `/auth/tokens/{id}`, so a process that can open the
  attach socket can mint a durable, scoped credential as the account, list the account's tokens, and
  revoke them. M20 refused all of `/auth/*` for that reason and because nothing then needed it. Something
  does now: a script cannot use the automation port without a token, and the only other way to mint one
  was a second sign-in made by hand. What the socket's tier already concedes is larger. A process running
  as the user can read the refresh token itself, from the `0600` file or from a keyring that answers any
  of the user's processes, and that is every scope and a session besides. The instance still requires a
  user actor and a live sign-in on all three routes, a minted token is visible in `norite token list`, and
  a password reset revokes every one. The exception is two exact path shapes
  (`TestOnlyTheTokenRoutesAreRelayedUnderAuth`); the rest of `/auth/*`, `/instance/*` and the session
  routes stay refused.
- **Reopens if**: the attach socket's tier ever admits something that is not the account (a plugin given
  a relay, M88, is the obvious one), a token gains a scope that reaches credential or session management,
  or the refresh token moves somewhere the user's other processes cannot read it, since the argument
  above is a comparison with that.

### A script's token for another account on the same instance is forwarded
- **Raised**: M22, at planning
- **Verdict**: accepted risk
- **Why**: the port forwards whatever API token a script presents to the instance the port was enabled
  for. It does not check that the token belongs to the account the daemon is signed in as, and cannot:
  listing tokens is refused to a token by design (ADR 0022), so no route says whose one is. What the
  script gains is nothing it lacked. It holds that token already and could present it to the instance
  directly; the port adds an address and a local rate limit. The instance still decides everything the
  token may do.
- **Reopens if**: the port gives a script anything that comes from the daemon's own sign-in rather than
  from the script's token (events, state, a cache), since that would then reach somebody else's account.

### Between a killed daemon and the next start, its automation file names a port anything may bind
- **Raised**: M22, `/code-review` of the listener
- **Verdict**: accepted risk, narrowed
- **Why**: `automation.json` is removed when the port closes, and a daemon that is killed removes
  nothing. Until the next daemon starts, the file names a port and a secret, and another account on the
  machine can bind that port and be sent the secret and a script's token by a script that reads the
  file. Narrowed by removing whatever is found before binding and when the daemon starts with the port
  disabled (`automation.Clean`), and by never leaving the file when the port cannot be bound. The window
  that remains needs a second account on the machine, acting while the daemon is dead and a script is
  running. Closing it means the daemon proving it knows the secret before a script sends the token, a
  challenge every script in every language would have to implement.

  **Wider than the file, found by the M22 sweep.** A program started by `norite automation run` holds the
  address and the secret in its environment for as long as it runs, so it needs no file and no killed
  daemon: whenever the port is closed under it (the daemon stopped, the port disabled, or enabled again
  on another number) its next connection goes to whatever holds that port, and its first frame carries
  the token. `norite automation request` cannot fall back on the file to notice, because a script run
  under another account through `run` has only the environment. Same second account, same verdict.
- **Reopens if**: the port is offered on a machine shared by accounts that do not trust each other as a
  supported case, or a script-side library is published, since it could carry the challenge once for
  everybody.

### Another account on the machine can keep scripts waiting on the automation port
- **Raised**: M22, `/code-review` of the listener
- **Verdict**: accepted risk, narrowed
- **Why**: a loopback port accepts connections from every account. Connections that have not presented
  the secret are counted apart from scripts (32 against 16), are told nothing, and are dropped after
  five seconds, so they take no script's place. An account that keeps 32 of them open is still refusing
  every new script its turn to present the secret. It learns nothing and reaches nothing; it denies a
  service on a machine it already runs code on.
- **Reopens if**: the count of waiting connections is ever shared with the scripts being served again, or
  a connection that has presented nothing is sent a frame.


### The port secret alone lets its holder take the port's places and spend its rate
- **Raised**: M22, `/security-sweep` of the finished branch
- **Verdict**: accepted risk
- **Why**: a connection needs the port secret and any value shaped like an API token to be counted as a
  script. `norite automation run` puts the secret in its program's environment, where every process that
  program starts inherits it, so a holder that has no valid token can still take the sixteen places and
  the shared five requests a second, and its requests reach the instance as 401s from the user's
  address. It reaches nothing on the instance and nothing of the daemon's: the secret opens no request
  of the daemon's own and carries no credential. Requests the daemon refuses itself (a path it does not
  carry, a daemon signed in elsewhere) are deliberately not charged to the rate, so such a holder can
  also keep sixteen goroutines parsing frames. Whoever holds the secret was started by the user or by
  something the user started; turning the port on again replaces it.
- **Reopens if**: the secret is ever given to something the user did not start (a plugin, M88, is the
  obvious one), a refused request comes to cost more than parsing a frame, or the port's rate is raised
  to where 401s from it could spend the instance's own per-address budget.

### An API token can mark its owner's typed messages as automated, for good
- **Raised**: M22, `/security-sweep` of the finished branch
- **Verdict**: not a vulnerability
- **Why**: an edit by a token raises `messages.type` to 1 and nothing lowers it
  (`UpdateMessageContent`'s `GREATEST`), and an edit that changes nothing is still an edit. So a token
  holding `messages.write` can put `AUTO` on everything its owner ever typed. That is less than the same
  scope already allows, which is rewriting those messages, and the mark is true: a token did edit them.
  The direction that matters is closed, since nothing a token or a person does removes the mark.
- **Reopens if**: the type comes to decide anything beyond a label, such as automated messages being
  hidden, filtered, excluded from notifications or rate-limited apart (M60 and M64 are where that could
  arrive), because a token could then make its owner's own messages subject to it.

### Turning the port on just after signing in elsewhere records the instance the daemon has not left yet
- **Raised**: M22, `/code-review` of the finished branch
- **Verdict**: not a vulnerability
- **Why**: `enable` records the instance `session.Status` names, and after `norite login` to another
  instance the daemon names the old one until it notices the store changed: a moment, or until the next
  renewal if its watch of the store failed. The port is then recorded for the old instance. It fails
  closed. Each request compares the instance the daemon is signed in to with the one recorded, so once
  the daemon moves every request is refused before a token is sent, and `norite automation status` says
  why and what to run. No token reaches an instance the port was not recorded for.
- **Reopens if**: a request is ever sent to the recorded instance rather than to the one the daemon is
  signed in to, or the per-request comparison is replaced by one made when the connection opens.

### The daemon's debug log names the URL of an automation request that did not reach the instance
- **Raised**: M22, `/security-sweep` of the finished branch
- **Verdict**: not a vulnerability
- **Why**: when a script's request fails to reach the instance, the port logs Go's error at debug level,
  which names the method and the URL, query string included. Rule 8 is about secrets, and the API puts
  none in a URL: a token travels in a header, and an invite code, a password and a second factor travel
  in bodies (ADR 0029). The token itself, the port secret and every body are logged at no level, which
  the manual pass checked against both daemons' logs. The text is sanitized before it is logged.
- **Reopens if**: any route a script can reach takes a credential or a code in its path or query, or
  this line is raised above debug.

## M23 — daemon lifecycle polish

### Any program running as the user can stop the daemon through the attach socket
- **Raised**: M23, while building `POST /@daemon/stop`
- **Verdict**: accepted risk
- **Why**: the request is served to every attach client, and the attach socket's tier is first-party and
  OS-permission-protected (rule 16): whatever can open it runs as the daemon's own account and can send
  the daemon a signal, which does the same thing. The request adds no authority. It takes no body, and
  the daemon finishes what it has begun, a renewed sign-in included, before it exits. The port for
  scripts serves nothing under `/@daemon/`
  (`TestWhatTheDaemonAnswersItselfIsNotReachableWithASecret` names this path).
- **Reopens if**: the daemon answers this request on any surface whose tier is a secret and not the
  account; or stopping gains an effect a signal does not have, such as discarding state or skipping the
  write-back of a renewal.

### A daemon older than the stop request sends its path to its instance
- **Raised**: M23, on reading M21's entry of the same shape
- **Verdict**: accepted risk
- **Why**: M21's entry, "A daemon older than the toggle sends the request's path to its instance", covers
  it and its condition has not arrived: `POST /@daemon/stop` has no body and its path holds nothing of
  the user's. What an instance learns from an older daemon is that this account's client asked its daemon
  to stop. The client reads any answer that is not the daemon's own 200 as "not asked" and uses the
  service manager.
- **Reopens if**: the stop request gains a body or a path segment, a reason or a deadline being the
  likely ones.

### The crash file and the log are opened by path, in a directory the user chose
- **Raised**: M23, own review of the finished branch
- **Verdict**: accepted risk
- **Why**: `captureCrashes` checks with `Lstat` that the path holds a regular file and then opens it,
  and between the two another local account could put a link there, sending a traceback to a file of the
  daemon's user. That needs write access to the log's directory. By default it is the state directory,
  `0700`, or `~/Library/Logs`, which is the user's. It is reachable only when `-log-file` names a
  directory others can write to, where lumberjack's own rename and create have the same exposure and
  have had since M3.
- **Reopens if**: a default log location is ever a directory another account can write to, or the daemon
  comes to run as an account other than the one that chose the path.

### `norite logs tail` prints whatever the daemon logged
- **Raised**: M23, own review of the finished branch
- **Verdict**: not a vulnerability
- **Why**: the command makes the log one keystroke away, and somebody will paste its output into an
  issue; the Windows guide now asks them to. Rule 8 is the daemon's to keep and it does: no token, port
  secret, frame or message content is logged at any level (M19, M22's manual pass against two daemons'
  logs). What the log does hold is the instance's URL, the account's state directory, and at debug level
  the URL of an automation request that failed, which M22's entry already judged. The file and both crash
  files are `0600`.
- **Reopens if**: anything is logged that authenticates, or the conditions of M22's entry "The daemon's
  debug log names the URL of an automation request" arrive, since this command is now how that line is
  read.

### The process a stop waits for is whichever one the daemon names
- **Raised**: M23, own review of the finished branch
- **Verdict**: not a vulnerability
- **Why**: `socketStop` waits for the process id in the daemon's answer to exit. It signals nothing: on
  Unix it sends signal 0, which delivers nothing, and on Windows it opens a handle with the right to wait
  and no other. Ids of 1 and below are never waited on. The answer comes over a socket only the user's
  account opens. A wrong id costs the full wait, twenty seconds, after which the service manager is asked
  as it always was.
- **Reopens if**: anything is ever done to that process other than waiting for it, or the id comes from
  anywhere but the daemon's own answer on the attach socket.

### A crash file holds whatever the runtime prints when the daemon dies
- **Raised**: M23, `/security-sweep` of the finished branch
- **Verdict**: not a vulnerability
- **Why**: `daemon.crash.log` and `daemon.crash.1.log` receive the runtime's own account of a fatal
  error: the panic's value, a stack for each goroutine it prints, and for a signal the registers. A stack
  shows arguments as raw words, never the text of a string. A panic's value is the one place content
  could appear, and nothing in the daemon panics with a value of its own: there is no `panic(` outside
  its tests, so the value is the runtime's ("index out of range", "nil pointer dereference"). M19's
  entry "A panic in the gateway connection is logged with its value" judged the same question for the
  log. Both files are `0600`, and no command prints them.
- **Reopens if**: the daemon or a dependency it calls with a frame, a token or a message panics with a
  value built from one; or a command comes to print or upload a crash file, `norite logs tail` included.

### `--linger` keeps every service of the account running, not only the daemon
- **Raised**: M23, `/security-sweep` of the finished branch
- **Verdict**: accepted risk
- **Why**: lingering is the account's, not a service's. `norite daemon install --linger` asks logind to
  keep the whole user manager up after logout and to start it at boot, so everything else the account
  has enabled as a user service runs unattended too, and the daemon holds a live sign-in on a machine
  nobody is logged in to. That is the point of the flag on a machine reached over SSH, it is never the
  default, the flag's own help and the line it prints say "your account's services", and the line says
  how to undo it. Whether the account may is the machine's policy: where polkit refuses, the command
  names the one an administrator runs and does nothing itself.
- **Reopens if**: lingering is turned on without the flag, by an installer or by the offer `norite login`
  makes; or the daemon gains a surface that listens beyond loopback, where "running while nobody is
  logged in" would mean something else.

### The guides ask for `norite logs tail` output in a public issue
- **Raised**: M23, `/security-sweep` of the finished branch, on reading M19's entry about the log
- **Verdict**: accepted risk, with the guide changed
- **Why**: M19's entry "The daemon logs the account's username and display name at every READY" reopens
  if the log leaves the machine on the user's behalf. It does not: nothing uploads it. But the Windows
  guide asks its reader to paste the log into an issue, did so before this milestone by naming the file,
  and now names a command that makes it one line. The log holds no password, token, port secret or
  message, which the guide says. It does hold the instance's address, the username and the path of the
  state directory, which names the OS account, and the guide now says that too, beside the request.
- **Reopens if**: a command gathers or sends the log for the user (a support bundle, a crash reporter),
  at which point what it holds is no longer theirs to trim; or the log gains anything a member of a
  shared guild could not already see.

### `norite logs tail --file` reads any file its user can
- **Raised**: M23, `/security-sweep` of the finished branch
- **Verdict**: not a vulnerability
- **Why**: the command runs as the person who typed it and reads with their own permissions, like `cat`.
  It crosses no boundary: nothing is read on the daemon's behalf or through it. What it adds over `cat`
  is in the safe direction, since every byte is bounded and cleaned before it reaches the terminal, and a
  pipe or a device at the path is refused. It lists the directory the file is in to find rotated copies,
  which for a path somebody chose is a listing of a directory they chose.
- **Reopens if**: the path ever comes from somewhere other than the command line or `daemon/logfile`,
  such as `state.json` or the daemon's answer, or the command comes to run with more than its user's
  permissions.

## M24 — client auto-update

### A release host that withholds a release cannot be told from one with nothing new
- **Raised**: M24, planning
- **Verdict**: accepted risk
- **Why**: the listing is unauthenticated and the updater believes nothing in it, which stops a forged
  release and does nothing about a missing one. Whoever controls what the daemon reads from GitHub can
  keep an install on an old version by listing nothing newer. Detecting that needs a signed, dated
  statement of what the newest release is, which is what TUF's timestamp role is, and ADR 0020 keeps
  Sigstore's infrastructure out of the update check.
- **Reopens if**: a release is ever a security fix whose withholding is itself the attack worth defending
  against at this layer, or the project comes to run a TUF repository of its own.

### A signed release found to be bad cannot be revoked
- **Raised**: M24, planning
- **Verdict**: accepted risk
- **Why**: a release's signature stays valid for ever, and the updater offers any release of higher
  precedence than what runs. One withdrawn from GitHub can still be served, by whoever controls the host,
  to an install older than it. The order rule bounds this: an install already past the bad version is
  never moved back to it. The fix for a bad release is a newer one.
- **Reopens if**: a release ships something that must not be installed by anybody, such as a signing
  mistake or a data-destroying bug, and a newer release is not answer enough.

### Anybody who can push a `v*` tag to the repository signs a release
- **Raised**: M24, planning
- **Verdict**: accepted risk
- **Why**: the identity the updater trusts is `release.yml@refs/tags/<tag>`, and Sigstore issues that
  certificate to the workflow run for any tag pushed, whichever commit it names and whatever that
  commit's `release.yml` says. Write access to the repository is therefore code execution on every
  auto-updating client within a day. That is one account today, and it is the same trust a user already
  places in the installer script fetched from the same repository.
- **Reopens if**: a second account gains write access, or tags come to be created by automation: then
  tag protection, or an identity that also names the commit's branch, is owed.

### A new version that crashes before the updater's start check is not rolled back
- **Raised**: M24, planning (question D), and again when the end-to-end test was written
- **Verdict**: accepted risk
- **Why**: the rollback is done by the new version itself, as the first thing its run does after taking
  the lock. A version that cannot get that far, because it crashes in `init`, in flag parsing, or
  opening its log, counts no starts and restores nothing, and the daemon stays down until somebody runs
  the installer. Two things narrow it: the new daemon is run once with `-version` before anything is
  swapped, so one that cannot start at all is never installed; and the code before the check is small and
  does not change often. A launcher that outlives the daemon would close it, at the cost of a third
  program and a second process for good.
- **Reopens if**: a release ever does crash before the check in the field, or anything substantial is
  added to the daemon's start ahead of `updater.AtStart`.

### An install that outlives a Sigstore key rotation without updating can no longer update itself
- **Raised**: M24, planning (question H)
- **Verdict**: accepted risk
- **Why**: verifying offline means the trusted root is in the binary, and a release signed under a key
  that root does not hold fails to verify on that binary. It fails closed: the version keeps running and
  `norite update status` says the signature did not verify. The installer still works, since it verifies
  with cosign, which fetches the current root. CI fails when the committed root is behind Sigstore's, so
  each release carries a current one, and only an install that skipped every release across a rotation
  is stranded.
- **Reopens if**: Sigstore's rotations become frequent enough that ordinary installs miss one, in which
  case each release should also carry the current root under `checksums.txt`.

### The daily check tells GitHub this machine's address and the daemon's version
- **Raised**: M24, planning (question C)
- **Verdict**: accepted risk
- **Why**: the request goes to `api.github.com` with a `norite-daemon/<version>` user agent, no cookie
  and no credential. GitHub learns that an address runs Norite, and which version. It is said in the
  command's help, in the guide and in ADR 0020, and `norite update mode off` stops it. Routing it through
  the instance was declined: it would make every instance a relay and add a backend route for it.
- **Reopens if**: the check ever carries more than the version, or a flagship deployment makes it
  reasonable to serve the listing from the project's own host.

### Whoever can write the account's state directory decides what the updater does
- **Raised**: M24, building the installer
- **Verdict**: not a vulnerability
- **Why**: the receipt, the record of bad versions, the mode and the kept previous pair are files in the
  `0700` state directory, and the installed programs are files the account owns. A program running as the
  account can edit any of them, and can as easily replace `norite-daemon` outright. The updater crosses
  no boundary that file access has not already crossed. What it must not do is let a file there change
  whose signature is believed, and nothing does: the root and the identity are compiled in.
- **Reopens if**: the daemon ever runs with more privilege than the account that owns its state
  directory, or any file comes to influence the trusted root or the identity.

### A build tag turns the daemon into one that believes a test's signer
- **Raised**: M24, the end-to-end test
- **Verdict**: not a vulnerability
- **Why**: `norite_testrelease` compiles in a file that takes the release host, the signer and a crash
  switch from the environment. It is a build tag and not a flag because a released daemon must have no
  value it can be given that changes the signer. A test builds the daemon without the tag and holds the
  binary to containing none of the names that file reads, having shown with a tagged build that it can
  see them; another holds every build recipe and workflow to not naming the tag.
- **Reopens if**: any release configuration, recipe or installer passes build tags, or the seam is
  ever reached by something other than a build tag.

### Three dependencies pass the license gate on a hand-read license
- **Raised**: M24, adding `sigstore-go`
- **Verdict**: accepted risk
- **Why**: `in-toto-golang`, `in-toto/attestation` and `json-canonicalization` ship a LICENSE holding only
  the Apache-2.0 notice, which `go-licenses` cannot classify. Each was read, and is listed in
  `contracts/license-overrides.txt` with the SHA-256 of the file that was read; a version whose LICENSE
  differs fails the gate until it is read again. Their rows in the notices carry that short notice, and
  the full Apache-2.0 text is in the same file under other modules.
- **Reopens if**: the list grows past the handful a person reads carefully, or a module is added to it
  whose file is anything other than a recognised license's short form.


### A release host can send the daemon to any address with a redirect
- **Raised**: M24, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: a release's files are served by a redirect to wherever GitHub keeps them, so the client
  follows one to any HTTPS host, a loopback or private address included. What comes back is read only as
  a listing, a checksum file, a bundle or an archive, each bounded, and none of it is believed or sent
  anywhere: the host learns nothing from the answer. It takes control of `github.com`'s answers under a
  valid certificate, and buys one unauthenticated GET with no body. The words of an error, which name the
  address, are cut before they are kept or shown.
- **Reopens if**: anything read from the release host is ever reported back to it or to an instance, or
  the request comes to carry a credential.

### The installed programs' directory is trusted not to be writable by anybody else
- **Raised**: M24, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: an installation writes `norite.new` and `norite-daemon.new` in the receipt's directory, by a
  name anybody could guess, and follows a link planted under it. Somebody who can create a file there can
  already replace `norite-daemon` itself, which is code run as the account at its next start. The
  installers put the programs in a directory of the account's own.
- **Reopens if**: an installer ever offers a shared directory, or the daemon installs with more
  privilege than the account.

### A crash in a new version's first ten minutes marks that version bad for good
- **Raised**: M24, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: the rollback cannot tell a release that is broken from one that crashed for a reason of this
  machine's, or because an instance sent something that panics it. Either way the version is undone and
  never offered here again, and nothing clears the list. The cost is one release skipped on one install:
  the next release is offered as usual, and the installer installs the skipped one by hand. An instance
  that can crash the daemon at will has that with or without an updater.
- **Reopens if**: a release line ends, so that the skipped version is the last one an install could
  move to, or the field shows releases being skipped for crashes that were not theirs.

### The instance decides which signed releases its clients may move to
- **Raised**: M24, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: the version an instance reports in HELLO bounds the choice, and an instance may report any
  version it likes. It can hold its clients where they are by naming a pre-release, or let them move
  ahead to a release that then refuses it. It cannot move one backwards, to a version rolled back from,
  or to anything the release workflow did not sign, and a version reported by one sign-in's instance is
  forgotten when the sign-in changes. Staying is the outcome the instance rule exists to prefer: a client
  that cannot talk to the instance somebody chose is the failure it prevents.
- **Reopens if**: a release ever fixes something an instance could exploit in its own clients, where
  being held back by that instance is the attack.

### `norite update check` asks GitHub as often as it is run
- **Raised**: M24, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: the schedule asks once a day and a refused handshake at most every fifteen minutes, and a
  check somebody asks for is not throttled. It is an attach-socket request, so only the account's own
  programs can make it, and any of them can ask GitHub directly. One check or download runs at a time.
- **Reopens if**: the request is ever reachable from the port for scripts, or from an instance.

### A program installed over a packaged daemon that says no version is never started
- **Raised**: Phase E's `/security-sweep`, before `v0.2.0`
- **Verdict**: not a vulnerability
- **Why**: `watchReplaced` notes a program at the daemon's own path that runs and prints no version, and
  the daemon goes on as it is until the file changes again or the next start. Only something that can
  write that path puts one there, which already runs as the account (the state directory's entry above),
  and a file a package manager is still writing does not start, so it is looked at again a minute later.
- **Reopens if**: the watch comes to start a program without reading its version, or to read the version
  from anything but the program at the daemon's own path.

## M26 — Pion SFU core

### A sender claiming to be loud wins a slot
- **Raised**: M26, planning's `/code-review`
- **Verdict**: accepted risk
- **Why**: selection and the speaking indicator read the RFC 6464 level each packet reports, and the
  sender writes it. What bounds the claim: a packet counts for the time it covers, no more than the
  sender's own frame and no more than the wall clock has given it, and only above a speech floor, so it
  is believed only while packets flow and lapses within a second of them stopping, and neither sending
  more packets nor claiming longer ones buys more than speaking all the time (`source.hear`; the first
  version capped each packet at 20 ms, which made an honest sender of 60 ms frames never speak, found by
  the branch's second `/code-review`); packets past the rate
  bound count for nothing and a sender far past it is closed (`meter`); and the receiver's drop removes
  anybody from its slots without asking the server. A griefer inside the bound claiming full volume still takes a slot at
  every receiver that has not dropped them. Reading the level from the audio instead means decoding every
  sender's Opus on the server, which this SFU never does.
- **Reopens if**: the SFU ever decodes payloads, or a client cannot drop a participant (M34's local mute
  is that drop).

### A panic inside Pion's own goroutines ends `norite-server`
- **Raised**: M26, planning's `/code-review`
- **Verdict**: accepted risk
- **Why**: the self-hosted SFU shares the backend's process, and parses strangers' RTP, RTCP, DTLS and
  SCTP. Every goroutine and callback this package runs recovers and closes only that connection
  (`conn.contain`), and the room's selection recovers wherever it runs (`room.contain`: the second
  `/code-review` found it contained only in the room's tick, so a panic the tick survived came back on
  the next close, in a goroutine nothing recovered); the offer validator, the data-channel decoder and
  the forward path are fuzzed;
  Pion's internal goroutines (ICE, DTLS, SCTP, SRTP, and since M27 pion/turn's read loops, whose callbacks
  into this code recover through `turn.Server.contain`) are beyond any recover the package can place. A panic
  there is a bug in a widely used library, and on the flagship the SFU runs in pods of its own (M116).
- **Reopens if**: a panic reachable from the network is found in a Pion release this project uses.

### The SFU does work for a packet before any meter counts it
- **Raised**: M26, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: every datagram on the SFU's port is demultiplexed, and once a connection is up its SRTP is
  authenticated and decrypted, before `source.run` meters it. Per connection what that work can build up
  is bounded: the streams SRTP opens are counted and the connection closed past its offer's
  (`conn.buffer`), and so are the remote candidates ICE adds (`conn.remoteCandidate`), and each track,
  RTCP and data channel is metered. What is left is per-packet CPU at the rate a sender can reach the
  port, which is any UDP service's exposure and is answered in front of it.
- **Reopened once, on the branch**: the second `/code-review` found the condition below already met.
  Pion's ICE adds a peer-reflexive candidate for every source address that sends an authenticated
  binding request, pairs it and sends it up to seven checks of its own, with no bound, and the peer
  holds the credentials. Measured: binding requests from 100 ports left 105 remote candidates. Bounded
  since by the remote IP filter on each connection's own API. Since M27 the SFU is ICE-lite, so it sends
  no check to any candidate, peer-reflexive or offered.
- **Reopens if**: something per packet before the meter starts keeping state, or the port answers a
  packet with more than it received.

### A debug log of an offer Pion would not apply can carry the client's ICE password
- **Raised**: M26, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: `conn.negotiate` logs Pion's refusal at debug, and Pion's text can quote the offer. The ICE
  password only authenticates connectivity checks; what admits a peer is DTLS against the offer's
  fingerprint, whose private key never leaves the client (ADR 0023). A refused offer was never
  provisioned, so there is no session it opens.
- **Reopens if**: anything secret is ever carried in an offer, or the log is raised above debug.

### Everybody in a room learns everybody's user and connection id
- **Raised**: M26, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: the slot map names who fills each slot, and the speaking list who is speaking, by user id;
  being in a voice channel is visible to the channel by design, as M33's voice state will be. The
  connection id is a snowflake the backend minted, which authorizes nothing: only the backend evicts by
  it. The server's exclusion keeps an excluded user out of both lists.
- **Reopens if**: M70 decides a blocked user must not learn the blocker is in the call, which the
  exclusion as it stands does not cover in that direction.

### A room keeps its selection's working space for as long as it lasts
- **Raised**: Phase E's `/security-sweep`, before `v0.2.0`
- **Verdict**: not a vulnerability
- **Why**: `room.tick` keeps its maps and lists at the largest the room has been and empties them every
  tick, clearing what pointed at a connection that left. That is bounded by `voiceproto.MaxRoom`
  connections, the tracks each offer declares (`maxTracks`) and the slots each negotiated, and the room
  goes, its working space with it, when its last connection leaves (`SFU.forget`).
- **Reopens if**: a room's size stops being bounded by `MaxRoom`, or a room comes to outlive its last
  connection.

## M27 — Embedded TURN plus STUN

### TURN's credentials are HMAC-SHA1, keyed by MD5
- **Raised**: M27, planning
- **Verdict**: not a vulnerability
- **Why**: TURN's long-term credential mechanism (RFC 8489 §9.2) keys MESSAGE-INTEGRITY, an HMAC-SHA1,
  with MD5(username:realm:password), and the TURN REST password is HMAC-SHA1(secret, username). Every
  client speaks it, browsers at Phase O included. Neither use depends on collision resistance: an HMAC's
  security rests on its key, and the key here is derived from a 256-bit secret HKDF takes from the
  signing key (`turn.DeriveSecret`). What a credential opens is a relay to the SFU's port for ten minutes.
- **Reopens if**: a client this project supports speaks RFC 8489's SHA-256 integrity and pion/turn serves
  it, at which point offering it costs nothing.

### TURN answers an unauthenticated request with more than it received
- **Raised**: M27, planning's review
- **Verdict**: accepted risk
- **Why**: measured over IPv4: a 20-byte Binding request draws 40 bytes, a 28-byte Allocate draws a 68-byte
  challenge, 2 and 2.4 times. Over UDP the source can be forged, so TURN can reflect that factor onto
  somebody else. Every STUN server has the same exposure; what bounds it here is a rate on such replies,
  20 a second to one address (an IPv6 /64 being one), or `relay_per_address` when that is higher, since
  every client's first Allocate draws a challenge and an office behind one NAT raises it, and 2,000 in
  all (`turn.replies`), so a victim receives at most 1.4 KB a second from one instance by default, and the nonces are stateless, so a flood keeps
  nothing. The total is charged only for a reply a destination's bound lets through, so one host costs
  it 20 a second however fast it sends; a forger with 2,000 sources a second still spends it, which is
  what a total is. pion's own log lines for such packets are sampled, ten a minute.
- **Reopens if**: a reply grows (a SOFTWARE attribute, a longer nonce), or the bound is raised past what
  an attacker could not get more cheaply elsewhere.

### A TURN credential relays its account to the SFU for as long as the call lasts
- **Raised**: M27, planning's review
- **Verdict**: not a vulnerability
- **Why**: a credential starts allocations for ten minutes, and an allocation it started lives as long as
  it is refreshed, because expiry is asked of an Allocate alone (`turn.Server.authenticate`). Whoever
  holds one, leaked or not, reaches the SFU's media port and nothing else: the relay socket sends to that
  address alone, IP and port, and refuses TCP relaying (`turn.relays`). Anybody on the internet can send
  to that port already, and the SFU admits only an offer it was provisioned with, by its fingerprint. An
  allocation the SFU sends nothing through for 30 seconds closes, so one outlives its call by that much.
  Allocations are bounded per account, per source (`relay_per_address`) and in all. A client names the
  SFU by the addresses it announced, and the relay sends to the media address whichever it named.
- **Reopens if**: the relay reaches anything but the SFU, or the credential ever authorizes something
  beyond the relay.

### The SFU's candidate filter admits private addresses
- **Raised**: M27, planning (found by reading pion/ice for this milestone; M26's code)
- **Verdict**: accepted risk
- **Why**: a LAN instance's clients have private addresses, so 10/8, 172.16/12, 192.168/16, fc00::/7 and
  100.64/10 are admitted. Refused: loopback (outside tests), unspecified, multicast, broadcast, link-local
  and the metadata addresses inside admitted ranges (`fd00:ec2::254`, `100.100.100.200`). The SFU is
  ICE-lite since this milestone and sends no check to any candidate, so an address an offer names is
  never sent anything; the filter decides only what the SFU pairs with, which is where a peer's own check
  came from.
- **Corrected by `/security-sweep`, M27**: "never sent anything" was false for an offer carrying
  `a=ice-lite`. Both sides lite, Pion's lite selector takes the best pair as it stands, unchecked, and the
  SFU, a DTLS client by default, sent its handshake to an address the offer chose: reproduced, to a
  loopback port, at once. `readOffer` now refuses a lite offer and the SFU is the DTLS server, so it sends
  nothing first; `TestAnOfferClaimingLiteIsSentNothing` fails only with both removed. The relay's own
  address, loopback by default, is admitted on every port, which is safe for the same reason: a pair is
  selected on an authenticated check from that address, and only the client's own relay can make one.
- **Reopens if**: the SFU stops being ICE-lite or the DTLS server, a lite offer is admitted, or anything
  starts sending to a remote candidate.

### TURN's TCP and TLS slots can be held by connections that never allocate
- **Raised**: M27, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: a connection is closed if it holds no allocation within `AuthenticateWithin` (10 s), and the
  server holds 1,024 in all and `relay_per_address` from one address, an IPv6 /64 being one
  (`turn/streams.go`). Somebody with a thousand addresses, a /48 or a botnet, can reconnect each every ten
  seconds and keep the total full, which refuses TURN over TCP and TLS to everybody else. UDP TURN and
  the SFU are untouched, and the bound is what keeps the memory finite; a per-/48 count would move the
  threshold, not remove it, and costs a real office on a /48 nothing it needs.
- **Reopens if**: relaying over TCP or TLS becomes the path most clients take, or a deployment sees it.

### A TURN credential survives the end of the sign-in it was minted for
- **Raised**: M27, `/security-sweep`
- **Verdict**: accepted risk; M33 built its half
- **Why**: a credential is a stateless HMAC (`turn.Mint`), so rule 17's revocation cannot reach one; it
  starts allocations for ten minutes after a logout, a ban or an account deletion. What it reaches is the
  SFU's media port, and the SFU admits only a connection provisioned for it, which an ended sign-in
  cannot get. A call already under way is ended on the server: since M33 a call belongs to its gateway
  session, which every end of a sign-in drops (the revocation topic, and the resume window for one never
  resumed), and dropping it evicts the connection, after which the relay goes quiet and closes 30 s
  later. A kick and a lost permission evict by the voice re-check. Since M33 the credential arrives with
  the SFU's answer, minted for a session the gateway has just checked is live.
- **Reopens if**: a credential's lifetime grows, it authorizes anything beyond the relay, or a call stops
  belonging to a session whose end the revocation reaches.


## M28 — Voice-worker subprocess and IPC

### The harness's signaler believes the URL it is given
- **Raised**: M28, `/security-sweep`
- **Verdict**: unreachable
- **Why**: `voiceworker.Harness` passes on the harness's TURN URLs after cutting their number, without
  checking what they name. (Whether the SFU is on this machine, which admits loopback candidates, was a
  test of the URL's text, and `/code-review` found `http://localhost.example.com` passing it: it reads the
  URL's host now.) It is compiled only under `norite_voiceharness`, which no release build sets (a test in
  `cmd/daemond` holds that), and its URL is `NORITE_VOICE_HARNESS`, which the person running the pass sets
  in the daemon's own environment. A URL the worker refuses ends that call as a protocol error.
- **Reopens if**: a release build compiles the harness in, or its URL comes from anywhere but the
  environment of the person running the pass.

### Any local client can start voice workers as fast as it can ask
- **Raised**: M28, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: `/@daemon/voice/join/{channel}` is the attach socket's, the account's own programs (rule 16),
  and the port for scripts refuses every path under `/@daemon/` (`relay.ScriptTarget`). Joins are
  serialized and each leaves the call before it, so there is one worker at a time, reaped before the next
  starts. A program that can open the socket can already do anything the account can.
- **Reopens if**: the port for scripts ever reaches a voice request, or calls stop being one at a time.

### Killing a worker after it was reaped could signal a reused process id
- **Raised**: M28, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: every kill goes through the worker's `os.Process`, and `Kill` after `Wait` returns
  `os.ErrProcessDone` without signalling anything; on Linux Go holds a pidfd, so not even a race with the
  reap reaches another process. Several bounds can fire after the worker exits (`Send`'s, `Leave`'s,
  `read`'s), and each lands there.
- **Reopens if**: the worker is ever signalled by its number, a process group or `taskkill`, rather than
  through its `os.Process`.

### The worker's pipes are marked inheritable on Windows
- **Raised**: M28, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: `pipes_windows.go` sets `HANDLE_FLAG_INHERIT` on the worker's two pipe ends, and a handle
  marked so is inherited by any child created with inheritance on. Go starts every process with an explicit
  handle list (`PROC_THREAD_ATTRIBUTE_HANDLE_LIST`), so a process the daemon starts at the same moment, the
  updater's successor or a `schtasks` call, inherits only its own. The daemon closes its copies of the
  child's ends once the worker has started.
- **Reopens if**: the daemon starts a process by anything but Go's `os/exec` or `syscall`: a C library, or
  `ShellExecute`.

## M29 — Opus audio pipeline

### The OS confines nothing the voice-worker does
- **Raised**: M28, `/security-sweep`; decided at M29's planning.
- **Verdict**: accepted risk
- **Why**: the worker runs as the account. Code that ran in it would reach what the account reaches: the
  attach socket and the credential store. What reads bytes other people chose is:
  - Go, the RTP and the jitter buffer, which is memory-safe;
  - the Opus decoder, which is libopus compiled to WebAssembly under wazero's compiler
    ([ADR 0036](adr/0036-opus-in-webassembly.md)).

  The module imports nothing and is instantiated with no host module, its memory is capped, and each
  decoder is an instance of its own. So a libopus bug reaches that instance's linear memory and nothing
  else. What is left is a bug in wazero's compiler or runtime, which is a smaller surface than libopus,
  written in Go, and not the one strangers' bytes are shaped for.

  Confining the process (Landlock and seccomp, a macOS profile that keeps TCC's attribution to the daemon,
  a restricted token on Windows) is three mechanisms, two of them hard to test from one machine. They
  would protect against that remainder alone.
- **Reopens if**:
  - C or C++ in the worker reads bytes from the network outside wazero, as a native Opus would (ADR 0036's
    switch);
  - M30 runs the APM, or any DSP that reads the decoded far end, natively;
  - the module is given a host module that reaches the filesystem, the network or the process;
  - the compiled module is cached on disk, where the account could write the code the worker loads;
  - the watchdog that ends a call on a decode that never returns is removed. Without
    `WithCloseOnContextDone`, which costs five times a frame, it is the only bound on a decoder that
    loops.
- **Checked at M30, and still closed.** The DSP reads the decoded far end, which is other people's
  audio, and it runs in WebAssembly as the codec does: one `dsp.wasm` that imports nothing, with no host
  module, an 8 MiB cap, never cached on disk, and every call into it, its construction included, bounded
  by the same watchdog (`dspCall`). No native twin exists (ADR 0036 as amended). The conditions above
  apply to it word for word.

### What the voice server sends is read as fast as it arrives
- **Raised**: M29, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: each slot's goroutine reads what Pion delivers. That is a 1,500-byte read, an RTP parse and
  a copy into the jitter buffer's fixed ring of 64. The ring's own scans are 64 entries. Decoding is paced
  by the speakers asking for audio, never by arrival, so a voice server flooding a slot costs the worker
  that per-packet work and no decode. A server or network that floods UDP at a client costs it that much
  with or without Norite. From M33 the voice server is an instance's.

  One more thing a server controls is a slot's sender, and each change starts a new decoder instance:
  142 µs and 1.1 MB (`BenchmarkReset`). Changes between two frames collapse into one reset, so the worst
  is three slots changing on every frame. That is 150 instances a second: 2% of a core, and about 170 MB a
  second for the garbage collector. They start on the speakers' thread, inside the mix: 0.45 ms of every
  20 ms frame at worst, which leaves the frame's deadline far off. Preparing a spare instance off that
  thread was considered and not built, for a cost no ordinary call pays (M29's second `/code-review`).
- **Reopens if**: decoding moves to arrival, the ring grows with what arrives, the per-packet work stops
  being bounded by one packet, or a reset stops being collapsed to one per frame.

### The PulseAudio client believes the server it talks to
- **Raised**: M29, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: `jfreymuth/pulse` parses the server's messages without bounding them against a hostile one, and
  its own documentation warns that a closed client may panic. The server is the one PULSE_SERVER or
  $XDG_RUNTIME_DIR names, which the account's own session sets and the daemon passes on. Whoever controls
  it already hears the microphone. A panic there is a worker crash, which ends the call (rule 11).
- **Reopens if**: the worker ever connects to an audio server an instance, a JOIN or anything but the
  account's own environment names.
- **Checked at M32, and still closed.** `Where` asks the same server, the one the account's environment
  names, once a second while a call lasts, on a client of its own that each stream keeps for its life and
  makes again only after a request on it fails. Every request on it is bounded by the library's 1 s, and
  a panic on it is still a worker crash.

### The worker asks whatever system bus DBUS_SYSTEM_BUS_ADDRESS names
- **Raised**: M32, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: from M32 the worker asks logind whether its account is logged in at the machine, over the
  system bus (`audio.loginSessions`), only once a stream has gone to PulseAudio's stand-in. The address is
  the account's own environment, which the daemon passes on (`env.go`). A bus somebody substituted can only
  move the answer between `no_session` and `no_device`, words in the call state. Connecting is bounded at
  1 s, a bus that never answers the authentication included (godbus closes a connection when its context
  ends, and the bound cancels it), and the questions at 1 s more once connected: 2 s at most, every 5 s at
  most while a stream stands in. One connection is kept for the worker's life.
- **Reopens if**: the address, or anything the worker asks of the bus, comes from an instance, a JOIN or
  anything but the account's own environment; or the answer decides more than which words are shown.

### A worker can make the daemon publish its call state fifty times a second
- **Raised**: M32, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: each DEVICES frame changes the call state, and each change is a `DAEMON_VOICE` to every
  watching client. The pipe's rate (`framesPerSecond`, 50) bounds it, and the fan-out drops a client that
  falls behind with 4012 rather than waiting on it (M20). A correct worker sends a change at most every
  250 ms per device. A worker sending fifty would be one that was exploited, which already runs as the
  account (the confinement entry above).
- **Reopens if**: the pipe's rate bound is raised or lifted, or a change of call state costs the daemon
  more than one encode and a non-blocking queue per client.

### Another program of the account can hide the worker's stream from Where
- **Raised**: M32, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: `Where` finds the worker's own stream by `application.process.id`, which a PulseAudio client
  sets for itself, so another client could claim the worker's id. Two streams claiming it are not judged
  (`own` answers -1), which leaves the device reported open while it may be on the stand-in. Re-examined
  within M32, once `Where` came to decide more than a word: its answer is what ends a call whose devices
  both fail as it starts (D4). So a client claiming the id can keep up a call that should have ended,
  hearing and sending nothing, or, with a stream of its own on the stand-in where the worker has none
  yet, end the account's call as it starts. Only a client of the same server can do either, which is the
  account's own session, and a program running as the account can end the worker's call outright: what it
  gains is the account's own call, which it already had.
- **Reopens if**: a server shared between accounts is supported, or `Where`'s answer starts deciding
  something outside the account's own call.

### `session.Options` has a packet-dropping hook and a relay-only switch
- **Raised**: M29, `/security-sweep`
- **Verdict**: unreachable
- **Why**: `Lossy` drops outgoing packets and `RelayOnly` forces TURN. Both exist for the end-to-end tests.
  `cmd/norite-voice` sets neither, and nothing in a JOIN or the pipe protocol maps onto them, so no daemon,
  client or instance can set them. M31's `fixedBitrate`, which keeps the encoder at its starting bitrate,
  is unexported, so nothing outside the package can.
- **Reopens if**: a JOIN field, a flag or an environment variable reaches any of them.

### An instance a sender took over still makes that sender's audio
- **Raised**: M29, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: a libopus bug exploited inside a slot's instance controls what that instance returns. That is
  audio attributed to the sender who sent the exploit, which they could have sent as audio anyway. The host
  bounds what it reads to the samples it asked for. The instance is discarded when the slot changes sender
  (`wasmDecoder.Reset` starts a new one, and a test holds that), so it cannot speak for the next sender.
- **Reopens if**: a decoder instance is shared between senders, or reused across a change of sender.

## M30 — Audio DSP

### A stranger's audio can switch off a caller's DSP, or end their call
- **Raised**: M30, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: the echo canceller's reference is the mix of everybody else's decoded audio. A call into the
  chain that fails or traps drops the chain for the rest of the call, and the caller then sends their
  microphone unprocessed (`media.process`). An input that made a call never return would end the call
  through the watchdog, as a stuck decode does. Dropping rather than ending was the design's choice
  (M30's D1): ending would let anybody who found such an input end everybody's call, and starting the
  chain again would hand them the same lever on every frame. What the attacker gains is echo or noise in
  one call they are already in.

  A DSP too slow for real time is dropped as well (`slowDSP`). The DSP's work per frame does not depend on
  what the audio says, and what a voice server can make the worker do per packet is bounded (M29's entry
  above). So making a caller's machine that slow means loading it from outside.
- **Reopens if**:
  - a dropped DSP is started again within a call;
  - the DSP's cost per frame comes to depend on its input;
  - the worker reports the DSP's state to other participants, which would make the switch visible to
    the one who threw it.

### One DSP instance reads everybody's audio and writes the caller's
- **Raised**: M30, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: unlike decoders, which are an instance per sender (M29), the DSP is one instance per call. It
  takes the mix of every participant as its reference, and the caller's microphone as its input, and
  what it writes is what the caller sends.

  A memory bug in AEC3 or RNNoise that a participant's audio could drive would therefore let them shape
  what the caller sends: audio attributed to somebody else, in that call. Two things stand in the way.
  First, what reaches the DSP from a participant is int16 samples their packets decoded to, through
  libopus in its own instance and a clipped mix, with nothing parsed. Second, the instance reaches its
  own linear memory alone. The caller's microphone is in that memory, but every participant already hears
  it.

  An instance per participant is not possible: AEC3 cancels the sum of what the speakers played, which is
  one signal.
- **Reopens if**:
  - the DSP reads anything but samples, such as a packet, a header, or a value a sender chooses directly;
  - its instance is kept across calls;
  - it gains a host module.

### RNNoise's tarball is pinned by a digest nobody publishes
- **Raised**: M30, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: neither xiph nor GitHub publishes a digest for RNNoise 0.2's release tarball. So
  `scripts/build-dsp-wasm.sh` pins the one taken at M30's spike, and the module built from it is
  committed and rebuilt byte for byte in CI. A tarball swapped before that spike would be pinned as it
  was.

  The source was read where the build uses it: `vec.h`, the kernels `vec_wasm.h` mirrors, and the
  denoiser's entry points. wasi-sdk, the APM (whose digest matches freedesktop's) and abseil are each
  checked against a published digest.
- **Reopens if**: xiph publishes a digest or a signature for the release, which the script then checks,
  or RNNoise moves to a version whose tarball is pinned the same way.


## M31 — Adaptive bitrate and congestion control

### The voice server can hold a caller's bitrate at the floor
- **Raised**: M31, `/security-sweep` (and M31's plan)
- **Verdict**: accepted risk
- **Why**: the controller believes the SFU's feedback. A server that reports every packet lost, or reports
  arrivals that make the queue look long, keeps the caller at 16 kbps for as long as it likes. One that
  reports none lost and no queue holds the bitrate at the ceiling, the call's own 64 kbps, which is where it
  starts anyway.

  The server already decides whether the call happens and forwards every packet of it. Degrading it to the
  floor is less than dropping it, which it can always do. Feedback naming packets the worker never sent
  moves nothing (`TestFeedbackIsBounded`).
- **Reopens if**: the controller's output reaches anything but this caller's encoder, or its ceiling comes
  from somewhere a server sets without a bound (M33 carries the channel's, clamped).

### What the voice server's RTCP can make the worker spend
- **Raised**: M31, `/security-sweep`; corrected by M31's second `/code-review`
- **Verdict**: accepted risk
- **Why**:
  - **What bounds it:** `session.rtcpGuard` is the innermost reader. It lets through `maxRTCP` packets a
    second per stream, and drops before Pion parses it any feedback claiming more deltas than its bytes
    hold. The controller then reads `MaxStatuses` (256) statuses of one feedback.
  - **One packet per read:** pion/srtp splits a compound packet and writes each packet to its stream
    alone, so a read is one RTCP packet.
  - **The figure first recorded here was wrong.** The sweep first recorded 58 feedbacks in one read,
    measured at 52 µs, through a path that cannot reach the reader. The real worst case is one feedback a
    read, which costs less.
  - **What is left:** the decryption Pion does first, which is the per-packet work M29's entry above
    already accepts.
- **Reopens if**:
  - the per-feedback read stops being bounded by `MaxStatuses`;
  - a reader gets compound packets whole;
  - the guard leaves the bottom of the chain;
  - the bound on packets is raised past a few hundred a second.

### An answer can give the audio level and the transport-wide number one id
- **Raised**: M31, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: the sender reads each extension's id from the SFU's answer, and writes the transport-wide
  number after the level. One id for both makes the second overwrite the first in every packet the caller
  sends. What breaks is the server's own reading of its own call: the level it forwards, or the feedback it
  sends. The worker writes two bytes it chose, whatever the id.
- **Reopens if**: the worker reads anything back from its own packets, or an extension's value comes from
  the server.

### A sender can make the far end skip or delay its own audio
- **Raised**: M31, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: M31's two changes to the jitter buffer read a sender's sequence numbers and timestamps.
  - The drain cuts a DTX gap short when the buffer holds more than its target.
  - Freshness is judged by timestamp as well as arrival.

  A sender lying in either can make its own slot skip, start late or stay silent, which it could do by
  sending nothing. Each slot's buffer is one sender's (a change of sender clears it), so no sender reaches
  another's audio.

  The drain scans the ring of 64 once per frame, as `Next` already does. A timestamp past `maxAhead`
  resyncs the buffer on arrival, so the drain never looks further ahead than that.
- **Reopens if**: a buffer is shared between senders, or the drain cuts anything but a stretch the sender
  sent no packet for.

## easier-setup — the first run and invite links

### A link's instance can read as another instance
- **Raised**: easier-setup, `/security-sweep`
- **Verdict**: accepted risk
- **Why**: `ops.ParseInvite` takes any host `ParseInstanceURL` takes, so a stranger's link can name
  `chat.example.com.evil.example` or a name in another script that looks like a known one, and
  `norite setup` would send a registration or a password there. What stands in the way is the question
  `setup` asks before anything is sent, which names the link's instance, and the M7 rule that refuses
  anything unprintable or invisible in it. That is the same defence a typed `--instance` has had since
  M7, and refusing names in other scripts would refuse the instances whose names are written in them.
- **Reopens if**: `setup` stops confirming a link's instance, or anything follows a link with nobody
  asked, such as a URL handler registered for `/join` links.

### An invite link given to `norite setup` is in the process list and the shell history
- **Raised**: easier-setup, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: a guild invite code is made to be sent in a message. It is bounded by its own expiry and
  uses, it joins a guild the inviter chose to open, and it needs an account to spend (M20a). A code
  another user of the machine reads from the process list is one they could have been sent. The
  instance's own invite code (`--invite-code`) is a flag on `norite register` since M10 and `setup`
  asks for it when none is given.
- **Reopens if**: a link starts carrying anything that grants more than a guild's membership, such as
  the instance's own invite code or a sign-in.

### The sign-in can change between a verb's attach and its request
- **Raised**: easier-setup, `/security-sweep`
- **Verdict**: superseded
- **Why**: the client compared a link with the instance the daemon named in its READY, so a `norite login`
  in another terminal landing between the attach and the request sent the code to the new instance. The
  second `/code-review` moved the check into the relay (`ipc.Request.instance_url`), which compares the
  link's instance with the credential it is about to send the request with, so a sign-in that changed
  after the attach is the one checked.
- **Reopens if**: anything sends an invite's code without naming its instance in the request, or the
  relay sends a request with another credential than the one it checked, as a retry after a 401 would if
  it stopped requiring the same instance and generation.

### The invite page tells strangers which commands to run
- **Raised**: easier-setup, `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: `GET /join` names upstream's installers, fetched from GitHub over TLS at the instance's release
  tag, or `main` for a build that is not a release, which check each archive
  against the cosign identity pinned in them (M20a). It interpolates only `public_base_url` and a release
  tag that `gatewayproto.ParseVersion` accepted, through `html/template`, and reads nothing from the
  request. An operator can change what their own page says, which is true of any page an instance serves
  and gives them nothing they did not already have: they choose where the account's password goes.
- **Reopens if**: the page names a host other than upstream for an installer, serves an installer itself,
  or renders anything taken from the request or from a member.

### A final dot makes two instances one to the relay's check
- **Raised**: easier-setup, third `/security-sweep` and `/code-review`
- **Verdict**: accepted risk
- **Why**: `ipc.SameInstance` takes `host.` and `host` for one instance, and under a resolver's search
  domain the two can be different servers: `norite` reaching `norite.corp`, `norite.` a top-level name.
  The relay only ever sends to the credential's own instance (`relay.go`'s `send`), never to the spelling
  a request names, so the most the equivalence can do is send a code made on the dotted server to the
  other one, and arranging that takes controlling a top-level name with the same label as the host. The
  one place the comparison chose where a password went, `norite setup` signing in to a link's spelling
  of the stored instance without asking, now uses the stored spelling.
- **Reopens if**: anything dials the address a request or a link names after `SameInstance` called it the
  stored one, or the relay starts sending to `Request.instance_url`.

### `invite create` builds its link from what the relay says answered
- **Raised**: easier-setup, third `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: `Response.instance_url` is the daemon's credential's instance (`relay.go`, `cred.InstanceURL`),
  which came from `ParseInstanceURL` when the sign-in was stored, never anything the instance answered.
  The attach socket is the account's own tier (rule 16), and the code beside it must be one a link carries
  (`ops.InviteLink`).
- **Reopens if**: the field is ever filled from an instance's answer, or reaches the automation port.

### A daemon that ignored `instance_url` would send the code anywhere
- **Raised**: easier-setup, third `/security-sweep`
- **Verdict**: unreachable
- **Why**: every frame on the socket is decoded with `DisallowUnknownFields` (`ipc/frame.go`), so a daemon
  without the field refuses the request as malformed and sends nothing, and the handshake refuses a client
  of another MINOR before any request. A connection with no `DoFor` sends nothing either
  (`daemonclient.ErrCannotNameInstance`).
- **Reopens if**: the socket's decoding becomes lenient, or a wrapper implements `DoFor` and drops its
  instance.

### `other_instance` says which instance the machine is signed in to
- **Raised**: easier-setup, third `/security-sweep`
- **Verdict**: not a vulnerability
- **Why**: only the attach socket answers it, which is the account's own programs (rule 16) and could ask
  `GET /@daemon/…` or read READY for the same. The automation port closes a connection that sends the
  field, so a script holding the port's secret never sees the refusal.
- **Reopens if**: the relay's refusals become reachable from the automation port.

### The guides' way round until v0.2.0 sends a bare code
- **Raised**: easier-setup, fourth `/security-sweep`
- **Verdict**: accepted risk
- **Why**: until `v0.2.0` the alpha guides have a person join with `norite invite join CODE`, and a bare
  code goes to whichever instance the daemon is signed in to, without `instance_url`. The same steps have
  just signed that daemon in to the link's instance by hand, and `v0.1.2` reads no links, so a bare code
  is the only way it joins.
- **Reopens if**: the note outlives `v0.2.0`, or a guide offers a bare code where a link would do.


## M33 — Voice signaling, real

### A lost voice re-check leaves a caller in the call
- **Raised**: M33, planning
- **Verdict**: accepted risk
- **Why**: a kick, a lost `CONNECT` or a deleted channel ends a call by a re-check `guilds` publishes on
  `dispatch.VoiceTopic` after its commit, and the bus is at most once (`internal/platform/events`). One that
  is lost leaves the caller in the call until the guild's next re-check, or until the call ends. The
  in-process bus every self-hosted instance runs loses nothing short of a crash; Redis pub/sub can. A
  periodic re-check of every call was weighed and not built: it costs a resolution per guild with calls,
  on every process, whether anything changed or not, and the author chose the topic alone.
- **Reopens if**: the Redis bus is seen losing messages, a griefer is seen surviving a kick, or a voice
  right starts mattering more than a call's audio (a stage's speakers, M105).

### A server mute and a channel without SPEAK are applied by the client
- **Raised**: M33, planning
- **Verdict**: accepted risk
- **Why**: a moderator's server mute, a role or overwrite denying `SPEAK`, and a server deafen reach the
  caller as its rights (`VoiceState.mute`, `deaf`, `suppress`), and its worker stops sending or plays
  silence. The SFU forwards whatever an admitted connection sends, so a modified client ignoring a mute
  is heard. What the server does enforce is who is in the call at all: a kick and a lost `CONNECT`
  evict, and a ban will from M74. Enforcing in the SFU needs a rights call on `voice.Control`, which
  crosses M116's mTLS; the author chose the client's half for M33 (ADR 0023 as amended).
- **Reopens if**: a guild is seen griefed through a mute a client ignored, public matchmaking (M66) puts
  strangers in calls with no moderator to kick, or `Control` gains a rights call for another reason.

### The worker dialing an instance's TURN servers
- **Raised**: M28, `/security-sweep`, carried to M33
- **Verdict**: fixed at M33, recorded for its limit
- **Why**: the TURN servers a call gathers with are the instance's words, and the worker dials them over
  UDP, TCP and TLS. Its ICE agent now dials through `session.guardedNet`, which refuses after resolving
  what `reachable` refuses for a remote candidate: loopback unless the join admits it, this host's link,
  and the metadata services. Private ranges are dialed, because a self-hosted instance on a LAN is in one,
  so an instance can still make its clients send TURN requests to a host on their own network; each is a
  STUN-framed Allocate, which an ordinary service drops.
- **Reopens if**: the worker gains a way to dial that is not the agent's, or a request it sends to a TURN
  server carries anything a service on a LAN would act on.

### A join can pass a `user_limit` lowered while it was under way
- **Raised**: Phase E's `/code-review`, before `v0.2.0`
- **Verdict**: accepted risk
- **Why**: `recordLocked` counts the channel's accounts again under its advisory lock, against the channel
  row `Join` read before anything was locked. That lock orders joins against each other, which is what it
  is for, and not against an edit of the channel, so a limit lowered between that read and the record
  admits the joins already past it. The window is one join's authorization, provision and record. What
  passes is what a lowered limit already leaves: nothing ends the calls of those over a new limit, so the
  channel is over it either way until people leave. `voiceproto.MaxRoom` is a constant and is held, so no
  call grows past a slot for every listener (rule 25). Reading the row again under the lock costs a read
  on every join for a preference of the guild's.
- **Reopens if**: lowering `user_limit` comes to end the calls past it, or the limit comes to bound
  something other than a guild's own preference (a paid tier, a stage's audience, M105).

### An account's two machines that send one device id end each other's calls
- **Raised**: Phase E's `/security-sweep`, before `v0.2.0`
- **Verdict**: not a vulnerability
- **Why**: `replace()` finds what a join ends by the joining session's own account and device, in its books
  (`onDevice`) and in `ListVoiceStatesOfDevice(user_id, device_id)`. The device id is the client's own, sent
  at sign-in and held to 128 bytes, so two machines claiming one are one account's, and what a join ends is
  that account's own call, which the newest-join rule ends on purpose. No path reaches another account's.
- **Reopens if**: a join comes to read the account or the device from the request rather than the session,
  or one device id comes to name a device across accounts.


## M36 — Voice auto-rejoin

### A program of the account can write a breadcrumb that joins a call
- **Raised**: M36, planning
- **Verdict**: not a vulnerability
- **Why**: `state.json`'s `voice_call` is in the `0700` state directory, and a daemon starting within a
  minute of the stamp it names joins that channel, microphone open. Whatever can write the file runs as the
  account and can already do the same through `/@daemon/voice/join` on the attach socket, which is the
  account's own tier (rule 16; "Any local client can start voice workers as fast as it can ask"). The file
  carries no authority of its own: the join goes to the instance the daemon is signed in to, under its
  sign-in, and is authorized afresh by the coordinator (rule 1), and a breadcrumb naming another instance
  or account is discarded. It is read as foreign, decoded strictly and held to what a join request is held
  to (`statefile.VoiceCall.Check`), so it can make the daemon join nothing a client could not.
- **Reopens if**: the breadcrumb comes to name an instance or account the daemon would otherwise not use,
  carry a credential, or be read by anything that does not hold it to a join request's checks; or the state
  directory becomes writable by anybody but the account.

### A rejoin opens the microphone without anybody asking
- **Raised**: M36, planning
- **Verdict**: accepted risk
- **Why**: a call lost to a crash, a restart or a lost session is joined again with nobody at the keyboard
  saying so, which is the milestone. What bounds it is age and count: nothing is joined past 60 s since the
  call was last known up, on the wall clock so a suspend counts (`voiceworker.fresh`), and at most three
  attempts, counted on disk before each (`ipc.MaxVoiceRejoins`). The person's own leave, `norite daemon
  stop` and `uninstall` (which leave first), the sign-in's end and every end the instance chose clear it,
  and the status says a rejoin is under way. The person's switches come back with it, so a muted caller is
  not heard. A logoff followed by another login within the minute rejoins, as a restart does.
- **Reopens if**: the bound grows past what a service manager's restart needs, a rejoin follows an end the
  instance or the person chose, or a rejoin starts without the status saying so.

## M36a — Voice downlink adaptation

### A listener can hold a whole room at the floor
- **Raised**: M36a's revised plan, D18
- **Verdict**: accepted risk
- **Why**: a listener's `downlink` message is believed: the SFU asks every sender in the room for the least
  any listener's budget leaves a voice, so one connection that reports a budget of nothing lowers everybody
  it shares a room with. What bounds it is the floor, `voiceproto.SendFloor`, 32 kbps a voice, which the SFU
  never goes under (`room.assignLocked`) and the worker refuses to be asked under (`control.onSend`): speech
  stays good at it, and no voice is ever dropped, so the worst a hostile listener does is what a slow one
  does. A listener is a connection the coordinator admitted to the channel (rule 1), its messages counted
  against `MessagesPerSecond` and decoded strictly, and a budget past every slot at a track's bound or a
  loss outside 0 to 1 closes the connection. The FEC it can ask for is bounded at `voiceproto.MaxRoomLoss`,
  25%, M31's own bound on a caller's uplink. Believing a budget only while the SFU's own RTCP from that
  listener backs it was the alternative, and would make the SFU interpret RTCP it only bounds today (M26).
- **Reopens if**: the floor goes under what speech needs, the ceiling or the FEC comes to reach anything but
  a sender's encoder (a transcoder, a recording), a room grows past what one listener's report should be
  able to lower, or public matchmaking (M66) puts strangers in a room, where one stranger's report would lower
  everybody else's call.
