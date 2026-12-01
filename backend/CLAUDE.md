# `backend/` — conventions

Claude Code loads this file when a session works under `backend/`, on top of the repository's `CLAUDE.md`,
whose rules, lessons and git workflow apply here as everywhere. Its blocks were moved verbatim from that file
on 2026-12-01, one per milestone that settled them; each names its milestone, whose roadmap entry and commits
hold the reasoning.

**Kept elsewhere, and also about code here:** the voice server's blocks (SFU M26, TURN M27, voice signaling
M33) in `backend/internal/voice/CLAUDE.md`; what an instance runs (M37: `instance.Features`, the start-up
sweep of `voice_states`) in `daemon/internal/voiceworker/CLAUDE.md`; guild invite codes (M20a) and the `/join`
page (the first run) in `cli/CLAUDE.md`; the client's credential format and `termsafe` (M7) in
`daemon/CLAUDE.md`; toolchain pinning and CI in the root `CLAUDE.md`.

What exists on the backend today, and the conventions the next milestone should follow rather than
re-derive:

- **Startup order** (`cmd/server/main.go`): config → pool (verified with a real round trip) → HTTP listener
  → blocking advisory-lock-guarded migration → *then* readiness. `/api/v1/healthz` answers 503
  `{"status":"starting"}` until migrations finish, then 200. `-migrate-only` runs migrations and exits —
  that's what `just db-migrate` and, later, the flagship's Helm pre-upgrade Job use.
- **Middleware chain** (`cmd/server/router.go`), fixed by `docs/architecture.md` §2:
  SanitizeInboundRequestID → RequestID → EchoRequestID → RealIP *(mounted only when
  `NORITE_TRUST_PROXY_HEADERS=true`)* → Recoverer → SecureHeaders → logging.RequestLogger → RateLimit →
  refuseWhileStarting.
  `AuthenticateBearer` slots in below RateLimit at M4. SanitizeInboundRequestID and RealIP are one decision
  made twice — whether a client-supplied forwarded header may be believed — and both take it from that one
  setting, at the top, where nothing below re-opens it. A request ID is not cosmetic: it is echoed to the
  client, written to every log line, and returned in every error body. Domain routers mount in the
  rate-limited group inside `/api/v1`; `/healthz` sits outside it on purpose.
- **Errors**: return `httpx.ErrNotFound` / `ErrForbidden` / … (or `httpx.Errorf(sentinel, …)`) from
  services and let `httpx.WriteError` map them. 5xx detail is logged, never returned — a 5xx message is
  replaced by a generic string unless its `StatusError` sets `MessageIsPublic`, which is how the two
  deliberate `503`s (no mail relay, no public base URL) say *which* feature is off instead of claiming the
  instance is broken. Set it only on a literal you wrote; the detail belongs in `Err`. Every response
  carries `X-Request-Id`; every error body carries `request_id`.
- **A new error `code` goes in `contracts/openapi.yaml`'s `Error` enum in the same commit** (rule 6), and a
  new field on a response goes in that response's schema. `cmd/server/contract_test.go` checks the *route
  set* only, so payload drift is invisible to it — `contract_payload_test.go` is the half that reads real
  responses, and it exists because eight emitted codes and one unsatisfiable schema had accumulated behind
  that gap.
- **Validation messages name the wire field**, because `NewHandler` registers a `json`-tag name func on the
  validator. Without it the message quotes the Go field (`DeviceID`), which appears in no contract.
- **Transactions**: `database.RunInTx`. Mutation + audit-log write go in one `fn` (rule 2). A gateway event
  is queued *inside* `fn` with `dispatch.Publisher.Queue`, which registers it with `database.AfterCommit`, so
  it is published once the commit succeeds and never on a rollback (rule 5). Since M18, not after `RunInTx`
  returns: that was the convention, and it could not reach the five revocations deep inside helpers that
  never see the commit. `AfterCommit` outside a transaction panics, on purpose.
- **Rate limiting**: always build limiters through `internal/platform/ratelimit` — it is what enforces the
  global "IPv6 groups by /64" rule (rule-adjacent, `docs/architecture.md` §11). Give a new stricter limit
  its own `Bucket`.
- **sqlc**: add `.sql` files under `backend/internal/db/queries/`, run `just sqlc-generate`, commit the
  output. CI's `codegen` job fails if the committed output is stale.
- **Logging**: `logging.FromContext(ctx)` inside handlers. The request logger deliberately omits query
  strings, headers, and bodies (rule 8) — don't add them back.

And on the auth side, from M4:

- **Scopes only ever restrict, never grant.** A scope bounds a *delegated* credential below its owner's
  reach; permission resolution still runs on top (rule 1). A user actor passes every scope check by design.
  New scopes are added to `auth.AllScopes` — never invented at a call site, where a typo widens access.
- **Token management is not delegable.** Minting, listing and revoking `api_tokens` require a user actor and
  carry no scope. A credential that can create credentials can escalate itself.
- **Every credential is stored only as a hash — with one stated exception.** Passwords argon2id, opaque
  tokens SHA-256. The exception is M11a's TOTP secret, which verification needs back and which is
  therefore sealed (AES-256-GCM) rather than hashed; it is the only one, and adding a second is a
  decision to argue for, not a precedent to follow. The raw value of
  a refresh or API token exists exactly once, in the response that issued it. Token hashes are unsalted
  deliberately — they are 256-bit random values with nothing to brute-force, and a salt would make the
  indexed lookup that authenticates every request impossible.
- **Credential failures are indistinguishable to the client.** Unknown account, wrong password, and
  OAuth-only account all return the same 401; refresh replay returns the same answer as an unknown token. The
  login path runs argon2id against a dummy hash when no account matched, so timing does not enumerate
  accounts either — don't add an early return that skips it.
- **Refresh rotation is scoped to one `device_id`.** Reuse detection revokes that device's family and never
  another's. `replaced_by_id` is what distinguishes replay (rotation set it) from deliberate revocation
  (logout or a superseding login did not) — conflating the two logs users out of sessions they just created.
- **argon2id runs behind a concurrency gate.** Each hash holds 64 MiB; a distributed login flood would
  otherwise exhaust memory long before any per-IP limit noticed. Any new call site goes through
  `HashPassword`/`VerifyPassword`, which take a context for exactly this reason.
- **The access token never leaves the backend's trust boundary.** It is not presented to the media server or
  the voice-worker (ADR 0023), which is what keeps HS256 correct (ADR 0022). An external verifier appearing
  is a trigger to revisit the algorithm, not to distribute the key.

And on the mail and password-reset side, from M5:

- **Sending never blocks a response.** `internal/mail`'s `Enqueue` cannot block by construction — a full
  queue drops and reports it. That is not only an availability property: it is what makes the reset
  endpoint's always-202 honest, since sending inline would make a registered address take an SMTP
  transaction longer than an unknown one and leak through timing whatever the body said. Any future sender
  goes through the same queue for the same reason.
- **The queue is in memory and delivery is best-effort**, deliberately (§15.7). A message still queued at
  shutdown is drained if it can be, dropped if it cannot, and nothing survives a crash. The upgrade path is
  a Postgres outbox drained by the same worker loop; `Enqueue`'s signature does not change.
- **SMTP is an opt-out, not a requirement.** With no relay the queue reports itself disabled, reset answers
  503 `reset_unavailable`, and everything else works. A disabled queue is still a real object, so nothing
  nil-checks a dependency.
- **STARTTLS is mandatory, never opportunistic.** Opportunistic falls back to plaintext when the server
  says it cannot upgrade, which is indistinguishable from an attacker stripping the capability — so
  "encrypted" would silently ship the relay credential in the clear.
- **Reset guards live in SQL.** Single-use is `ConsumePasswordResetToken`'s `WHERE`, so concurrent confirms
  produce exactly one winner; requesting again spends the earlier token; a token whose account changed
  email is refused. None of it depends on a Go-side check being remembered.
- **A reset revokes sessions *and* API tokens.** `RevokeAllSessionsForUser` is the narrow ancestor of M11's
  general-purpose primitive (rule 17) — M11 widens it to live gateway connections and E2E device trust.
- **`nrp_` is deliberately absent from `LooksLikeOpaqueToken`.** A reset token authenticates exactly one
  endpoint; routing it to the Bearer verifier would be the first step toward it authenticating anything
  else.
- **The reset page is the first HTML this backend serves**, and the API's `default-src 'none'; form-action
  'none'` would render it and then forbid its own form from submitting. `httpx.HTMLPage` overrides that
  per-route — nonce-scoped style, same-origin form post, scripts still denied. Never loosen the global
  policy; M9's device-code page reuses this seam. A page mounted at the root also sits outside the
  `/auth` group, so it needs the stricter rate-limit bucket applied explicitly.
- **`public_base_url` is configured, never derived.** Behind a proxy the Host header is whatever the proxy
  sends, so a link built from it points wherever a request was aimed. Required once SMTP is on.
- **`just dev` ships a real relay.** Mailpit is in the compose stack; its web UI on `localhost:8025` is
  where a reset email lands locally.

And on the OAuth side, from M6 (decisions in ADR 0024):

- **A provider is trusted for exactly one thing**: that whoever completed the flow controls the account
  named by `ProviderUserID`. Everything else it reports is a claim. `EmailVerified` is carried as its own
  field and never inferred — a provider that does not say an address is verified is treated as not having
  said so.
- **An unverified address reaches no account, existing or new.** Both refusals are one sentinel,
  `ErrOAuthEmailUnverified`, with one message carrying both routes forward. Two messages is the obvious
  design and reports whether an address is registered to anyone who can present it unverified at a
  provider — which GitHub permits for any address. Only the log distinguishes the cases. Necessary but not
  sufficient: `POST /auth/register` still answers 409 on a taken address, so the instance stays enumerable
  by a cheaper route until M10 gives it a way to verify addresses itself.
- **An identity is keyed by the provider's user ID, never the email.** An address can be reassigned; the ID
  cannot. After linking, the address is never consulted again.
- **Nothing is written to `users` until a username is chosen.** The continuation token is signed rather
  than stored — the one short-lived value in `internal/auth` that is not a row — because replaying it
  cannot create a second account: `oauth_identities`' unique constraint refuses it, so single-use falls out
  of the schema. Do not add a pending-account row; that cost lands on every future query.
- **The `typ` claim is what separates token purposes.** An access token must never be spendable as a
  signup and vice versa; both directions have a test. `TokenIssuer.sign` and `keyFunc` are shared so the
  `alg` pin exists once, not once per token type.
- **The callback never returns tokens.** It renders a page carrying a single-use exchange code; a redirect
  with a token pair would put credentials in a URL, history, `Referer`, and every proxy log. `device_id`
  arrives at `/auth/oauth/exchange`, from the client that will actually hold the session.
- **PKCE's verifier lives server-side** (`oauth_states`). Putting it in the `state` parameter — the obvious
  stateless design — sends it through the browser and the provider, which is exactly what PKCE prevents.
- **A second verifier binds the client, and it is mandatory.** `/authorize` takes a `flow_challenge` and the
  exchange takes the matching `flow_verifier` — PKCE's construction applied to the client↔Norite hop, which
  `state` does not cover: `state` proves this server issued the request, not that this client made it.
  Without it any browser could complete any outstanding flow, and the code that came back would sign
  whoever opened the link into whichever account consented. Every new consumer of the OAuth endpoints mints
  a verifier first; opening `/authorize` in a browser is not a sign-in path and is not meant to be.
- **Provider errors are redacted before they reach a string.** `x/oauth2`'s `RetrieveError` renders the
  response body, and a misconfigured endpoint that echoes the request would put the client secret in a log
  (rule 8). Only the provider's own error code survives.
- **Both OAuth pages reuse `httpx.HTMLPage`** and the shared `pageStyle`. The callback renders HTML from
  inside `/api/v1`, so it takes the CSP override per-route via `.With()`.
- **Short-lived rows are swept by `auth.RunSweeper`**, started from `cmd/server/main.go` after readiness
  and stopped with the process. Nothing in the roadmap ever swept anything — four comments pointed at
  "M11's cleanup job", and M11 is the session-revocation primitive — so reset tokens, OAuth states and
  exchange codes grew for the life of the instance, two of the three written by unauthenticated endpoints.
  A new table with a TTL adds its delete to `SweepExpired`, and **ships a non-partial index on the column
  the sweep filters by**: a partial index predicated on "not yet consumed" cannot serve a sweep that
  deletes regardless, which is the mistake made on all three of these tables and corrected in `000005`.

And on session revocation, from M11 (decisions in ADR 0030):

- **There is one primitive, `auth.revokeEverything`, and new claims are added to it rather than to a
  caller** (rule 17). It revokes sessions, API tokens, outstanding OAuth exchange codes and approved device
  authorizations, in whatever transaction the caller is already running. That list is not a design; it is
  four milestones each noticing one more outstanding claim the previous ones missed (M4, M5, M6, M9), which
  is exactly why it must not be reassembled per caller.
- **Its two unbuilt steps live inside it as named gaps**, not behind interfaces nothing implements:
  force-closing live gateway connections (M18) and dropping linked-device E2E trust (M101). Two seams whose
  shapes are guesses would be two wrong shapes; one function is one place to add a line. Both milestones'
  roadmap entries now say so.
- **A session is a *device* to a person and a rotating row to the schema.** Every refresh inserts a
  successor and revokes its predecessor, so `GET /users/@me/sessions` collapses each family to its newest
  live record and `DELETE …/{id}` revokes the family. `first_seen` is the family's start; the newest row's
  `created_at` is merely the last rotation. Never expose `device_id` in a path — it is client-chosen text
  that would land in every request log line (M10's invite-code reasoning).
- **The current device must be resolvable from a *revoked* row.** An access token names the session it was
  minted from and lives fifteen minutes; a refresh inside that window revokes that row while the token
  stays valid. `GetSessionByID` returns revoked rows on purpose. Filter them and `logout/all` finds no
  current device, spares nothing, and signs the caller out of itself — the milestone's easiest bug, and it
  has a test that fails without the fix.
- **Session management needs a user actor, never an API token.** The listing enumerates every machine the
  account is signed in on, and the revoke takes the account's other API tokens with it, so a delegated
  credential holding either could lock its owner out. Same rule minting obeys.
- **Access tokens stay stateless and the fifteen-minute residual window is accepted** (§17.10) —
  **except where a signed-out credential would change the account's security state**, which
  `RequireLiveSession` refuses: revoking sessions; minting, listing or revoking API tokens; since M11a,
  enrolling, confirming, disabling or regenerating the second factor; and since M13a, transferring a
  guild's ownership — the one guild route on the list, because it hands layer 2 to somebody and no
  later sign-in takes it back. Written
  first as per-handler checks, it missed `POST /auth/tokens` — and an API token is not session-scoped, so
  one minted inside the window outlives the sign-out for good. **Guards belong in middleware for the same
  reason the revocation list belongs in one function**: a rule written as N call sites has N chances to
  miss one, and the one it missed was the one that mints a durable credential. Liveness is asked of the
  *device*, never the row, because a rotated session is live and its row is revoked.
- **A value a sweep can delete must not be derived from the rows it deletes.** `first_seen` was
  `min(created_at)` over the session family until `000012` started deleting expired rows, which silently
  capped it at the refresh TTL — a device used for a year reporting a rolling month. `000013` carries it
  forward on rotation. The two halves shipped in adjacent parts of one milestone and neither's tests could
  see the other.
- **The sweep deletes by expiry, never by revocation.** A revoked row is the evidence that tells *replay*
  apart from an unknown token, which is what reuse detection revokes a device family on. Past `expires_at`
  nothing can be presented, so there is nothing left to prove.
- **Check every new foreign key for an index, and every sweep index for a partial predicate.** Both bit
  here. `replaced_by_id` was an unindexed `ON DELETE SET NULL` self-reference: deleting 2,000 rows spent
  3,757 ms in its trigger against 9.4 ms in the DELETE. The `expires_at` index was partial on
  `revoked_at IS NULL`, which is 000005's mistake on the one table where the excluded rows are the majority.
  Neither is catchable by a behavior test — a partial index produces a scan, not wrong rows — so
  `sweeper_test.go` asserts the index *shapes*, across every sweep table.

And on the second factor, from M11a (decisions in ADR 0031):

- **The gate is a type, not a check.** `factorProof` is unexported, has unexported fields, and is built
  only by `factorSatisfied` and `proveFactor`. **Two** functions require one — `startSession` *and*
  `issueDeviceApprovalToken` — and both refuse a zero value or one naming another account. The second is
  easy to drop from the summary and is the whole reason the device page is covered: that page never calls
  `startSession`, because approving is a separate request from authenticating, so the gate sits where the
  approval token is minted instead. That is the third time this package has had to make a rule structural —
  after `revokeEverything` and `RequireLiveSession` — and the first time the compiler found the call sites
  instead of a reviewer: adding the parameter located the OAuth exchange and the device page immediately.

  **Two limits, because "cannot forget" decays into folklore otherwise.** The type is package-scoped, so
  any file in `internal/auth` can write the literal — what the unexported fields buy is that nothing
  outside the package can, and that every construction is greppable. And `startSession` is not the only
  session mint: `RedeemDeviceCode` and `Refresh` reach `writeSession`/`issuePair` directly, taking no
  proof. Both are deliberate, but a new sign-in path copying either shape compiles with no factor question
  asked.
- **The factor is asked about strictly after `verifyCredentials` succeeds**, which is what keeps every
  failure path byte-identical to an instance with no factor anywhere. A challenge returned earlier, or a
  different answer for an account that has one, is a fresh account-existence oracle on top of the one M10
  spent a milestone closing. The roadmap's original done-when asked for something stronger and
  unachievable — a 202 and a 200 are visibly different — and was corrected rather than quietly satisfied.
- **A sign-in that owes a factor answers 202 with a challenge**, on `/auth/login` and
  `/auth/oauth/exchange` alike. A distinct status rather than a discriminated body, so a client branches on
  status and oapi-codegen gets one response object per status.
- **`RedeemDeviceCode` is deliberately ungated**, and the device flow's factor is enforced where the
  *approval token* is minted. Approving is a separate request from authenticating, so a proof cannot cross
  that boundary; what crosses is a token whose meaning is "this browser finished proving who it is", and it
  cannot be minted without a proof. The waiting CLI has nobody at it to type six digits.
- **The device page gained a third continuation.** ADR 0028 argued for two because a token with an optional
  user field authorizes before authentication has happened; a browser that has typed a correct password on
  a 2FA account is at neither existing point. `parseDeviceToken` extracts a subject for the two types that
  name an account and not for the entry token — forgetting the new one meant no code could ever pass, which
  the device-flow test caught.
- **The TOTP secret is the only credential here that is encrypted rather than hashed**, because
  verification needs it back. AES-256-GCM under a key derived from the instance signing key by stdlib HKDF.
  Two consequences are written down: a database compromise that also yields `instance.toml` yields every
  secret, and rotating the signing key is a re-enrollment event.
- **Disabling and regenerating require the factor**, not merely a live session — an access token outlives
  its session by up to fifteen minutes (§17.10), and without the step-up a stolen session could remove the
  control standing between an intruder and the account. Disabling revokes the rest through
  `revokeEverything` (rule 17).
- **A password reset does not bypass it**, because `ConfirmPasswordReset` starts no session. Closed by
  shape rather than by a check, and given a test anyway — "closed by construction" stops being true
  quietly.
- **An unconfirmed enrollment is not a factor.** That is what stops a closed tab or a phone with a wrong
  clock locking somebody out, and it is why `GetTOTPForUser` returns unconfirmed rows rather than hiding
  them.
- **Recovery codes are hashed in a `bytea` column**, like every other hash in this schema. It was `text`
  on the first draft and confirming an enrollment answered 500, because a SHA-256 digest is not valid
  UTF-8.

And on the device-code side, from M9 (decisions in ADR 0028):

- **The verification page offers providers, not only a password**, and that is the milestone. `norite login`
  has done headless password sign-in since M7, so a password-only page would add almost nothing — while an
  account that signs in only with Google or GitHub had no way onto a server at all, because M8's listener
  binds `127.0.0.1` and the phone completing the flow cannot reach it.
- **What protects this flow is a page, not a protocol.** The device-code grant's live risk is somebody
  being *sent* a code and authorizing a stranger's machine, and nothing cryptographic prevents it (§14.21).
  So approval is a separate explicit step that a successful sign-in never implies; the page names the device
  and shows the code back for comparison; a decision that is neither approve nor deny denies; and there is
  no `verification_uri_complete`, because a URL carrying the code makes the whole attack one click. Anything
  that would shorten those screens is reopening that decision. **With one qualification a review found**:
  the page's provider buttons carry a continuation that nothing binds to the browser it was issued to, so a
  link *can* skip the code-entry step — it cannot skip approval, which is where the defense is, and binding
  it needs a browser session this surface has none of until Phase O — **M108**, whose roadmap entry
  now carries it as a done-when rather than leaving it pointing at a phase.
- **The user code is stored in plaintext and the device code is hashed.** The exception is deliberate and
  has two halves, both needed: a user code is not a bearer credential — whoever holds it must still
  authenticate and approve, and what that authorizes is somebody else's machine acting as *their* account —
  and it has to be readable back, because the approval page shows it and the OAuth callback reaching that
  page never saw what anybody typed.
- **The poll is `POST /auth/device/token`.** `architecture.md` sketched `GET /auth/device/code/{code}` and
  both halves are wrong here: the call spends the code and starts a session, which rule 4 forbids a GET
  from doing, and a path is logged where a body is not (rule 8). The document is corrected, not the code
  bent to it.
- **A device flow carries no flow challenge, and that is not the binding going optional.** `/authorize`
  requires exactly one of `flow_challenge` and `device_token`. A challenge makes a *code* redeemable only by
  the client that began the flow; a device flow mints no code, because the waiting client has held its
  credential since before a browser was involved.
- **Which device is being authorized travels inside a signature or inside a consumed row**, never in a form
  body or a callback URL — `oauth_states.device_code_id` across the provider round trip, the `dvc` claim
  across the username form. The same discipline and the same tests M8 built for `client_redirect_uri`.
- **Two continuations on the page, not one — three since M11a.** An entry token says a browser has entered
  a live code; a `device_factor` token (M11a) says it has also given a correct password on an account owing
  a second factor; an approval token says it has finished proving whose account this is. `parseDeviceToken`
  takes the type it wants rather than reporting the type it found, because a single token with an optional
  user field would authorize before authentication happened — and it extracts a subject for the *two* types
  that name an account, not for the approval token alone. Getting that last part wrong is what made M11a's
  factor step unpassable until a test caught it.
- **The fallback is detected and never silent.** `SSH_CONNECTION` is checked before anything platform-
  specific, since a desktop administered over SSH looks local in every other way and macOS would open Safari
  on a screen nobody is at. Detection only ever redirects a sign-in that *already* needed a browser, so a
  password login over SSH is untouched. `--no-browser` keeps M8's meaning; `--device-code` asks deliberately.
- **Values from the instance that direct an action are checked, not sanitized.** The user code is printed as
  an instruction, so a cleaned-up version is worse than none; the verification URI is about to be opened and
  typed into, so it must be the instance that was asked for, scheme and host and port. Rule 8 covers the
  third: the device code never reaches the terminal.
- **`OAuthOutcome.SignedIn()` means "resolved to an account"**, not "has an exchange code". Those stopped
  being the same thing here.

One thing this milestone deliberately leaves: **screen `5a` in `docs/design/tui/` is normative and
specifies a code box with a countdown and a progress bar.** The CLI prints the plain-text equivalent
because it is not the TUI; M55 draws the box. The two are not in disagreement.

And on the instance-administration and registration side, from M10 (decisions in ADR 0029):

- **The operator is a third authority, and the only credential here minted by a client.** An unsubjected
  JWT with `typ: "operator"`, signed with the instance's own key, two-minute life, presented to
  `/api/v1/instance/*`. It concedes nothing new — anyone who can read `instance.toml` can already forge an
  access token for any account — but it *states* the authority, so a bootstrap proves filesystem access
  rather than being trusted for arriving early. There is no window in which whoever reaches a
  freshly-migrated instance first becomes its administrator.
- **`typ` is load-bearing against a token you would not guess.** An access token is refused by the
  empty-subject check, not by `typ`; disabling `typ` leaves that test passing. What it defends against is a
  **device entry token** — same issuer, same key, live expiry, no subject — which without the check would
  turn entering a valid device code into instance-operator authority.
- **The token format lives in `backend/operatortoken`, outside `internal/`**, because Go's `internal/` rule
  makes `backend/internal/auth` unreachable from the CLI and a second copy of a claim shape drifts. The
  authorization decision stays in `internal/auth` where the routes are. Same decision as `daemon/credentials`
  at M7, and it adds the second cross-module edge, `cli` → `backend`. Two tests span it: the `iss` constant
  matching, and a token minted the CLI's way passing the middleware's check.
- **Routes mount unconditionally; middleware may be conditional.** `cmd/server/contract_test.go` walks the
  router built with a nil `AuthSvc`, so a group mounted only when that field is set is invisible to rule 6's
  check — which is how four `/instance` routes went undocumented while the test passed.
  `AuthenticateInstanceAdmin` fails closed on a nil service instead.
- **Bootstrap is a sibling command**, `norite instance bootstrap`, not a step inside the wizard: when `init`
  finishes there is no running server to create an account on. It refuses unless there are zero
  administrators, under an advisory lock — checking a count and acting on it is a read-modify-write, and
  under READ COMMITTED two concurrent bootstraps both read zero.
- **Registration answers 202 identically** whether or not the address is taken, and never returns the
  account. The difference goes to the mailbox: a verification link, or a "somebody tried to register" notice
  that carries **no token and nothing that acts on the account** — it does contain one bare URL, the
  instance's `/reset` page with no token on it, which is a pointer rather than a capability. This line said
  "carries no link" until M14's manual pass read the actual email; the property that matters is that
  nothing in it can be *spent*, and stating it as "no link" made the true claim uncheckable.
  A taken **username** is still 409 — an `@handle` is public, an address is not.
- **`HashPassword` runs before the address check**, and that ordering is the timing half of the guarantee.
  Moving it below makes the taken branch ~1 ms against ~31 ms. The unique-constraint race comes back as the
  same silence, because reporting it would leave the oracle reachable by firing two requests at once.
- **A uniform response is not enough — the two branches must leave the same *state*.** A free address
  commits a row occupying the username; a taken one rolls back and occupies nothing, so `409 username` on a
  second request read the address answer. The branch that creates nothing reserves the username instead
  (`registration_reservations`, 000011). No TTL, because the unverified account it stands in for has none;
  if either gains one, both must. This is the shape to look for whenever a response is made uniform: ask
  what each branch *wrote*, not only what it said.
- **Login refuses an unverified account exactly as it refuses a wrong password**, and mails a fresh link
  instead. A distinct answer reopens the closed oracle in two requests: register an address with a password
  you choose, then log in with it — 403 if the address was free, 401 if it was taken. Measured before the
  test was written. The reminder follows only a *correct* password, so guessing at addresses queues nothing.
- **An unverified provider address takes a detour, and both cases render one page — in every registration
  mode.** If an unknown address showed a username form while a registered one was refused, the browser would
  answer the question ADR 0024's merged message exists to refuse. The form moved behind a mailed link;
  linking to an *existing* account stays refused, that being the takeover direction. The registration-mode
  gate lives *inside* `unverifiedProviderAddress`: ahead of it, a gated instance answered 200 for an
  address with an account and 400 for one without, which is the same oracle by a shorter route.
- **The mailed continuation is unbound, and says so in its signature** (`eml_only`) rather than by carrying
  an empty challenge — the refusal for a token that merely lost its binding has to stay in force. It mints
  no exchange code (nobody is waiting) and the account it creates is verified, opening the link being the
  proof of mailbox control the whole detour exists to gather.
- **Invite redemption is one `UPDATE` with every guard in its `WHERE`**, sharing the account insert's
  transaction. Rewritten as a check-then-update, four of four concurrent racers get in. Both NULLs are
  explicit `IS NULL` branches — `uses < NULL` is NULL, so "unlimited" would otherwise match nothing.
- **An instance with no SMTP relay creates accounts already verified**, and the enumeration hole stays open
  there. Accepted, pinned by a test, and stated in three places, because the failure mode to guard against
  is it becoming quiet. Same absence keeps M6's outright refusal on the provider path.
- **An invite-only instance is password-registration-only.** There is nowhere to carry a code through a
  provider redirect. Fails closed, and it is in the contract rather than left to be discovered.


And on the CLI OAuth side, from M8 (decisions in ADR 0027):

- **The loopback listener receives the code from the *instance*, not the provider's callback.** The
  provider redirects to `{public_base_url}/api/v1/auth/oauth/{provider}/callback`, which is what is
  registered with Google and GitHub and is unchanged from M6; the instance then `302`s to the listener. The
  older reading — that the port is registered with the provider — requires the client secret in the CLI
  binary and is what ADR 0027 exists to correct. Three documents said it and all three are fixed.
- **A client-supplied redirect is validated by host, never by port.** `http` on a loopback IP literal, an
  explicit port, no userinfo, no query, no fragment, ≤256 bytes, and the parser's own re-serialization is
  what gets stored. **`localhost` is refused**: a name resolves through `/etc/hosts` and DNS, an IP literal
  resolves through nobody. A port allowlist was rejected — it would couple two independently-versioned
  modules and stops nothing the host check and the verifier binding do not already stop.
- **The destination is fixed when the flow starts.** It comes out of the consumed `oauth_states` row, and
  the callback never reads `client_redirect_uri` from its own URL — that URL is presented by whoever holds
  the link. Across the sign-up form it rides in the **signed continuation token** (`rdr`), never in a form
  field, for the same reason. Both properties have a test that fails if the handler reads the untrusted
  copy; both were confirmed by making it do so.
- **What crosses the loopback socket is a fixed vocabulary, not prose.** Seven error codes, no
  `error_description`, ever. A listener is a socket any local process can write to, so keeping free-form
  text off it entirely is a better answer to rule 19 than sanitizing it on arrival — the client writes the
  wording. On the CLI side an unknown code is bounded and stripped to `[a-z0-9_]` as well.
- **Bind `127.0.0.1:port` explicitly.** `":port"` binds `0.0.0.0` and puts a sign-in listener on the LAN,
  and it looks identical on a developer's machine. The test prints what it bound when it fails.
- **A busy port is walked past, never diagnosed.** A bind error says something holds the port and nothing
  about what; finding out means speaking HTTP at an unknown local service. The exception is a permission
  error, which is reported, because "free this port and retry" is the wrong advice for it. Safe because a
  squatter receives a code it cannot redeem without the verifier.
- **The listener is bound before the URL is built**, so the redirect names the port actually bound. A bug
  here is invisible until the first fallback and then hangs forever.
- **The sign-in URL is always printed**, whether or not a browser opened. It carries the challenge, which
  is a hash and publishable by construction, and never the verifier. A browser opening the wrong profile is
  the ordinary case, not the rare one.
- **`--no-browser` prints and keeps listening; it does not mean headless.** A machine with no browser at
  all is M9's device code. This refines ADR 0011's sentence rather than reversing it.

And on guilds, permissions and the audit log, from M12:

- **`roles.Resolve` implements ADR 0008's layers 2–5 and deliberately not layer 1.** An Instance Admin is
  not a guild member, holds no roles, and resolves to exactly zero permissions — which is the correct
  answer to the question that package asks. The tier check lives in `guilds.authorize`, which asks it
  *first*: resolving first and checking the tier as a fallback answers "not found" for every guild on the
  instance and never reaches the check. ADR 0008 rejects the synthetic "super role" by name, and this is
  the fourth time a rule here has had to be structural rather than remembered.
- **Every guild route carries a scope, and M12 shipped without them.** `auth` guards even the read-only
  `GET /users/@me` with `RequireScope`; the fifteen guild routes were mounted bare, so an `identify`-only
  API token deleted a guild and answered 204. Reproduced before it was fixed. This is the first milestone
  to put a *mutating* surface within reach of a delegated credential, which is exactly when "scopes only
  ever restrict" stops being free. `guilds.read` and `guilds.write` are separate because the blast radii
  differ and the common bot wants only the first, and **write does not imply read** — a scope bounds a
  credential, and holding one is not a reason to be granted another.
- **`authorize` is the only thing that decides authority, and it exists before the call sites do.**
  `revokeEverything`, `RequireLiveSession` and `factorProof` were each built after finding the one caller
  that forgot. M12 is the first milestone writing its handlers from scratch, so the chokepoint went in
  first — and a table-driven test walks every non-GET route with a non-member and requires 404, which is a
  property no single-endpoint test can assert.
- **`authorizeWith` takes a querier so the check runs on the caller's transaction.** Rule 1 asks for data
  freshly loaded for the request; authorizing on the pool and then opening a transaction to write reads a
  snapshot from before its own `BEGIN`, which is exactly the window a demotion committed in between is
  missed in. Costs a parameter.
- **Two refusals, and the split is anti-enumeration.** A non-member and a guild that does not exist both
  get 404, because guild ids are snowflakes and a 404/403 split turns a list of plausible ids into a map of
  what exists (M11 settled it for session ids). A member lacking a permission gets 403 — they already know
  the guild exists. Neither names the missing bit. **A malformed id in a path answers 404 too**, through
  the same parser, or the oracle comes back through the 400.
- **A role cannot be given permissions the caller does not hold.** Without it `PermManageRoles` is every
  permission: mint a role with `PermAdministrator`, take it, done. It binds creating *and* editing —
  bounding one is the same hole in two steps.
- **A channel is authorized against its own guild, read off the row.** `PATCH /channels/{id}` carries no
  guild, which is why `GetChannel` takes no guild parameter: scoping that read by a caller-supplied guild
  would be trusting the value the check exists to verify. Same shape for a `parent_id`, which must be a
  category *in this guild* or it puts a channel behind another guild's overwrites.
- **The permission bit order is data, not style.** `roles.permissions` stores bit positions, so inserting a
  constant in the middle reassigns every permission every guild has already granted — no migration, no
  compile error, no symptom. A test pins each constant to its literal value. `PermVideoVoice` stays for the
  same reason (rule 10): removing it renumbers the six bits above it.
- **`permAll` stops at the last defined bit** rather than being `^Permission(0)`, so a future bit is not
  already granted to every owner on every instance — and so the value stays positive as a signed `bigint`.
- **Permissions cross the wire as a quoted decimal string**, the decision ADR 0003 makes for snowflakes: a
  63-bit field and a float64 do not mix above 2^53. Fixed now, while nineteen bits are defined and changing
  it is free.
- **Nothing is cached.** `architecture.md` describes `Resolve` as cached per `(guild_id, user_id,
  channel_id)` and invalidated on dispatch — the invalidation signal is a gateway dispatch, and that is
  M18. A cache with nothing to invalidate it is a demotion that takes effect five minutes late.
- **Guild creation writes three rows in one transaction**: the guild, `@everyone`, and the owner's
  membership. A guild without a default role has no permission floor; one without the owner's membership
  looks fine until the member list omits them. Neither is repairable by a client.
- **Deleting a guild is the owner's, not `PermManageGuild`'s.** That bit renames a guild and is one an
  owner delegates; deleting cascades everything with no undo, which ADR 0008 makes layer 2's call. Same
  reasoning refuses removing the owner from their own guild by any route, themselves included.
- **Rule 2 is satisfied by there being no other way to write.** Every mutation goes through `inTx`, and
  `writeAudit` takes that transaction's querier. A mutation committing without its entry is not a state the
  code can reach.
- **A guild's own deletion entry does not survive**, because `audit_log_entries` cascades from `guilds`.
  Rule 2 holds — the entry is written in the transaction — and nothing can read it afterwards. The durable
  record of an instance-level action is rule 14's `instance_audit_log` (M72), not this table. Asserted by a
  test as the state it is, rather than left to look like a bug.
- **Refuse before explaining.** Two endpoints answered a non-member with something other than 404 because
  a public error was evaluated *before* `authorizeWith`: removing the owner returned a 409 naming the
  reason, and a voice-only field on `PATCH /channels/{id}` returned a 400 that reported the row's type.
  Each disclosed the existence of an object the caller could not see, and the owner one disclosed who owned
  it. Validation that reads a loaded row is an authorization question, not an input question — it belongs
  below the check, and nothing in it ever needs to run first.
- **A structural test is only structural over the inputs it sends.**
  `TestEveryMutatingGuildRouteRefusesANonMember` (M14 renamed it `TestEveryGuildRouteRefusesANonMember`
  and derived its route list from `chi.Walk`) walks every mutating route with a stranger and passed
  throughout, because it targets an ordinary member and always sends `{"name": "hijacked"}` — never the
  owner, never a voice-only field. The route table was covered; the branches inside the handlers were not.
  When a test's value is "it cannot miss a route", ask what it cannot miss *within* one.
- **A reserved contract field must exist in the Go struct, not just the document.** `httpx.DecodeJSON`
  calls `DisallowUnknownFields`, so a field the contract calls ignorable is a hard 400 unless the request
  struct names it — M12 reserved `challenge_response` for M67a saying "sending this changes nothing" and
  shipped exactly that. Neither contract test can see it: one compares the route set, the other reads
  responses. **Request-shape drift has no automated check**, which is the thing to know before reserving
  the next field.
- **A read-modify-write needs a lock even when the value looks monotonic.** `max(position) + 1` fixed the
  count-versus-max cause of role-position collisions and left the race: `RunInTx` sets no isolation level,
  so under READ COMMITTED two concurrent creates read the same max and both take it. There is deliberately
  no unique constraint to catch it, and position is the hierarchy M13 enforces over. Slot 3 of the advisory
  lock namespace, keyed per guild.
- **Preserving an unknown bit on read and accepting one on write are different decisions.**
  `PermissionFromInt64` keeps unknown high bits so a row from a newer schema survives an older binary;
  storing one from a *request* means a later milestone defining that bit finds it already granted. The
  escalation check masks it incidentally for a non-admin and not at all for an Instance Admin, whose tier
  short-circuits before any bitfield is consulted — so `roles.Known()` is checked first, on the input.
- **A list that cannot be paginated is bounded at creation instead.** The member list is a cursor capped at
  100; the channel and role lists return everything, because a client needs the whole tree to render a
  sidebar and paginating would make it fetch in a loop (rule 21's chattiness). So the ceiling lives in
  `CreateChannel`/`CreateRole` — 500 and 250 — and it is checked *after* authorization, or "is this guild
  full" becomes one more thing a non-member can measure. Unbounded, the channel list was 782 kB of row data
  and a 740 kB sort at 5,010 channels, against 8 buffers for the capped member list on a 15,000-member
  guild.
- **A polymorphic column cannot cascade, so something has to clean up after it.**
  `permission_overwrites.target_id` names a role or a user depending on `target_type` and therefore cannot
  be a foreign key. Deleting a role or removing a member has to delete their overwrites explicitly — a
  leftover member row is not clutter, because rejoining silently restores a channel-level deny nothing in
  the UI or the audit log explains.
- **A new role's position is `max(position) + 1`, never the role count.** The count collides the moment
  anything has been deleted, and there is deliberately no unique constraint to catch it, so the corruption
  is silent until M13 enforces a hierarchy over it.
- **A permission that is only ever OR'd into a base is not a grantable permission.** `UpdateMember` began
  with `PermManageGuild` and added the moderation bits, which made `PermMuteMembers` and
  `PermDeafenMembers` undeliverable on their own: the only way to let somebody mute was to also let them
  rename the guild. Build `need` from the fields actually present, starting empty.
- **Guards that can be raced live in the statement.** `@everyone` is undeletable by `AND NOT is_default` in
  the `DELETE`, not by an `if` before it — the same discipline as `ConsumePasswordResetToken` and
  `RedeemInstanceInvite`. The Go check exists only to produce a better message.
- **Check every new foreign key for an index, again.** Three in `000015` had the shape M11 found on
  `replaced_by_id`, and the worst — `guild_member_roles.role_id`, which is the *third* primary-key column
  and so serves no lookup alone — cost 4566 ms against 8 ms on 500 role deletions. Nothing in an FK
  declaration hints at it and it only appears once something deletes.
- **A composite index's second column pays on the paginated read, not the unbounded one.** "The index
  answers the `WHERE` and the `ORDER BY` together" is false without a `LIMIT`: Postgres prefers a bitmap
  heap scan and a quicksort, because reading the heap in physical order beats an ordered index scan's
  random access. Add the `LIMIT` a real list endpoint carries and the sort node disappears. Measured, after
  being asserted wrongly first.
- **`oapi-codegen` generates types only**, into `backend/apicontract` — under `internal/` until M19, moved
  out so the daemon and the CLI decode REST and gateway payloads with the same generated types rather than
  hand-written copies — committed with `just contract-check` and a CI step. `chi-server` cannot reproduce
  this router — the fixed middleware order, `/instance` as a sibling, three limiter buckets, one exempt
  path — and a generated router that had to be fought is a worse contract than a hand-written one that
  matches the document.
- **The generated types are imported by no handler, and that is a limit rather than an unfinished step.**
  Handlers declare their own request structs to carry `validate:` tags and their own response types so ids
  marshal as snowflakes. So "a drifted field is a compile error" is *not* what this setup delivers; what it
  delivers is a checked artifact of the contract. Payload drift is caught by a test comparing real
  responses against the declared schemas in both directions, which `additionalProperties: false` plus a
  full `required` list makes exact. Claiming the compile-time version and not having it is how eight
  unlisted error codes accumulated before.
- **The codegen staleness check is inert on a file that has never been committed.** `git diff --quiet`
  compares the working tree to the index and ignores untracked files, so it passed against a deliberately
  drifted contract until the generated file was staged. True of `sqlc-check` too; CI is unaffected because
  it runs against a checkout where the file is tracked. Verify a new check of this shape by drifting its
  input *after* staging its output.


And on hierarchy and overwrites, from M13:

- **Layer 4 has two sentences and M12 implemented one.** Role bits are OR'd, *and* position "governs who
  can manage whom". `roles.Resolve` returns a `Resolution` rather than a `Permission` so standing arrives
  with the permissions — one column on a query that already returned exactly the right roles, against a
  second round trip on every kick, mute, deafen, rename, role edit, assignment and overwrite write. M12's
  authorize.go argued against widening that signature for `owner_id` and the argument does not carry here:
  standing *is* layer 4, so carrying it is the rest of the check rather than a convenience bolted on.
- **`highestPosition` is unexported and read only through `Outranks`.** For an owner it is a meaningless
  zero — and zero is `@everyone`'s position, a real place in the hierarchy, so a comparison that forgets
  to ask about ownership does not fail loudly. It fails by finding the owner at the bottom, unable to
  moderate their own guild, which reads as a permission bug and invites the repair that hands the guild to
  whoever holds the highest role. `Outranks` folds the question in; `OutranksMember` folds in the second
  one, because an owner cannot be reached by comparing standings at all.
- **An administrator has a real standing and the owner does not.** Layer 3 short-circuits *permissions*
  and says nothing about position, so somebody above an administrator can still act on them. That return
  sits after the loop, so the value exists and dropping it would put every administrator on the floor.
- **A new role is created at the bottom**, immediately above `@everyone`, everything else shifting up.
  Created at the top it is a role its own creator cannot edit, delete, assign or reposition. The shift
  *renumbers* rather than increments, which is what keeps positions bounded by the role ceiling instead of
  by the guild's lifetime creation count.
- **Assignment is escalation-checked, and that is the one deliberate departure from Discord.** Discord
  gates assignment on hierarchy alone and relies on powerful roles being placed high; a public instance
  should not rest on that, because a moderator holding `PermManageRoles` and not `PermManageGuild`
  otherwise assigns a low bot role carrying it to an account they control. It needs no owner branch —
  `decision.allows` already exempts layer 1 and the owner.
- **Removing is not the safe direction.** Taking a role off somebody lifts whatever its channel overwrites
  imposed, and the commonest role overwrite anywhere is a `muted` role denying `PermSendMessages`. So
  unassignment is checked like an assignment, `DeleteRole` refuses to remove overwrites whose bits the
  caller lacks, and the escalation check on an overwrite covers **the union of what the request changes** —
  the old row's `allow|deny` or'd with the new — because blanking a row removes what it carried just as a
  delete does.
- **A positional hierarchy cannot protect a restriction placed low**, and a restricting role is placed low
  by definition, so a moderator can still shed one. That is not a hole in the rule; it is why
  `PermModerateMembers` at M74 is a bit on the member rather than a role.
- **Overwrites are resolved per channel, and the resolution knows which.** `InChannel` takes the channel
  id and skips rows for others, because the listing reads every channel's overwrites in one query and
  handing it the whole slice merged every channel's tiers — an allow on one restoring what another denied.
  It resolves from an unexported `base` so calling it twice cannot compound.
- **`RemoveMember` deliberately does not get the overwrite guard the other two deletion paths have.**
  Guarding a kick would let a member become unkickable by holding an overwrite whose bits the moderator
  lacks, trading an escalation for a denial of moderation. The residual — a kick clears a member-tier deny
  — matters once that member can return, which they can since M20a's invites: a rejoin is a clean slate
  (F1), so leave-and-rejoin sheds a deny, accepted and carried to M74 (`docs/security-ledger.md`).
- **Category permissions are copied at creation, never inherited at read time.** A channel does not follow
  its category's later changes, so "sync permissions with category" is a client re-copying through the
  overwrite endpoints rather than a flag anything stores. Without the copy, a channel created inside a
  locked-down category is readable by everyone the moment it exists.
- **A channel the caller cannot view is absent from the listing, and answers 404 elsewhere.** Once the
  listing hides channels, a 403 for a hidden one against a 404 for a nonexistent one is an oracle
  confirming exactly what the filter withholds. Every channel-scoped route refuses that way now; somebody
  who *can* see the channel and merely lacks the permission still gets 403.
- **Four things this milestone measured rather than assumed.** A suspected missing index on
  `DeleteOverwritesForTarget` did not exist — its own `USING channels` join supplies the primary key's
  leading column. The guild-wide overwrite read must pass channel ids rather than join on `guild_id`
  (0.536 ms against 13.682 ms at the channel ceiling). The listing must group those rows once rather than
  hand every channel the whole slice (130 us against 757 us). And the role renumber needs `guild_id` on
  its *outer* relation or it sequentially scans every role on the instance.

And on the audit log, from M14:

- **A permission that is only ever OR'd into a base is not grantable, so the audit log gets its own bit.**
  `PermViewAuditLog` at position 19, not a shape of `PermManageGuild` — folding it in would mean the only
  way to let somebody audit a guild is to let them rename it, which is verbatim the correction M12's
  `UpdateMember` needed. Adding a bit means editing `TestTheBitOrderIsWhatTheDatabaseAlreadyStores` and
  `TestPermAllStopsAtTheLastDefinedBit` **by hand**; that is the mechanism working, not an obstacle, and a
  renumber is the diff those tests exist to put in front of a reviewer.
- **A channel you cannot see is not yours to manage.** M13 taught the listing to hide channels and left
  every channel-scoped mutation gated on its own bit, so the two disagreed about whether a channel
  existed. `authorizeChannel` folds `PermViewChannel` into every caller's `need`. **Adding a filter to a
  listing is a reason to re-examine the *permissions* of every route that names the same object, not only
  their status codes** — M13 did the second half and stopped.
- **The log is bounded by its permission, not by what the reader can currently see.** An entry names a
  channel hidden from its reader, by id and by name. Filtering on present visibility would let somebody
  hide their tracks after the fact by locking a channel down, and half the interesting entries are
  deletions whose target cannot be resolved to a permission at all. In the ledger with its *reopens if*,
  which names M15: a `message.*` action puts content in `changes`, and rule 13 applies from that moment.
- **A diff belongs in the writer, never in the reader.** The prior state exists exactly once — in the row
  being written over — so `changes` is built inside each mutation's transaction. A reader cannot
  reconstruct `from`: the previous entry may have touched other fields or may not exist at all. That is
  why the change touched all sixteen writers rather than one function.
- **Two kinds of key, told apart by the value.** A changed field is an object carrying `from`, `to` or
  both; a context field is a scalar. Context exists because `target_id` is one column and some actions
  name a pair — an overwrite names a channel *and* a role. Rendering context as `{"to": …}` would say it
  had been set to that value. `TestTheAuditDiffShapeIsUniform` enforces it across every action, because a
  rule stated in a comment is one the seventeenth mutation breaks.
- **A field sent with the value it already had is not a change**, and `reflect.DeepEqual` alone cannot
  decide that: it calls two values of different concrete types unequal whatever they hold, so an int32
  column against an int literal would record a change on every request. Go has no generic methods, so the
  comparison widens integer kinds instead of taking a type parameter.
- **Permissions and ids go into `changes` as their own types, never `.Int64()`.** They marshal as quoted
  decimal strings because the field is 63 bits and a browser's number is a float64. M12 and M13 wrote
  numbers here, which put that hazard on the one endpoint whose purpose is to be believed.
- **A cursor is an id, never a timestamp** — not because timestamps collide here (measured: 60 entries, 30
  written concurrently, 60 distinct microsecond values) but because nothing *constrains* `created_at`, and
  a page boundary that loses a row rarely is one nobody will reproduce from a report. The migration's
  first version claimed same-millisecond bursts were normal; writing the test that claim implied is what
  disproved it.
- **An optional bound is `COALESCE`, not `$n IS NULL OR col < $n`.** The obvious spelling cannot become an
  index qual under a generic plan — 1859 buffers against 9, measured. `plan_cache_mode` defaults to `auto`
  and currently rejects that plan, so it is robustness rather than a live bug; it costs one keyword. The
  same trick buys nothing for an *equality* filter, where the rewrite names the column on both sides.
- **A route-surface test must fail on a route it has no case for.** Both walk `chi.Walk` now and fail in
  *both* directions, because a stale case for a deleted route asserts nothing and reads exactly like
  coverage. A route deliberately not exercised declares itself exempt with a reason. Before this, one
  iterated a hand-typed slice and the other covered ten of sixteen actions — the six it missed were the
  whole of M13's surface.
- **A guard is proved by removal, and the removal must itself be proved.** Delete the guard, watch a
  *named* test fail, restore it. On this branch that came back green four separate times while proving
  nothing: `gofmt` had realigned whitespace the string match keyed on, so the edit applied to no lines and
  the silence read as success. Assert the mutation landed before trusting the result. **If a check's
  failure mode is silence, it is not a check** — the same principle that makes `spdx-check` match the
  generated marker strictly rather than grepping the whole file, and that makes a staleness check inert on
  a file nobody has staged.
- **Enumerate call sites; do not spot-check them.** Pinning `go-licenses` removed a CI install step and
  broke `scripts/gen-third-party-notices.sh`, two directories from anything in the diff, because the
  search was `ci.yml` rather than the repository. There were three callers and the edit found two. A
  `git grep` for the thing being changed costs one command and is the difference between a refactor and an
  outage; the same applies to a renamed constant, a moved helper, or a rule whose wording changes.
- **An unknown filter value is refused, not answered with an empty page.** An action nobody writes matches
  nothing, which is indistinguishable from a guild that never did it, so a typo would read as evidence of
  absence. The check lives in the service and not only in the handler, for the reason `authorize` and
  `revokeEverything` do. Same shape for a zero id: `snowflake.Parse` accepts `"0"`, so absence travels as
  a pointer the whole way down rather than as a zero that silently means "no filter".

And on messages, from M15:

- **Authority lives in `guildauth`, and `messages` proves the extraction was the point.** All three
  chokepoint functions were unexported in `guilds`, so a second package literally could not call them.
  Exporting from `guilds` instead would have made it the import root of `messages`, `reports`, `tags` and
  `whispers` — the four the architecture tree gives their own package. Every operation in `messages` opens
  by calling it, so there is no path to a message that skips authorization.
- **There are two channel entry points and the difference is the lock — but the axis is not
  read-versus-write.** `AuthorizeChannel` reads the channel `FOR UPDATE` and closes the diff race M14
  reproduced; `AuthorizeChannelUnlocked` does not. The test for which one you want is **whether the caller
  describes the channel row**: every `guilds` channel mutation writes an audit entry over it and must hold
  it still, while everything in `messages` — including three mutations — reads `type` and `guild_id` off
  it and writes elsewhere. It was called `AuthorizeChannelForRead` at first, on the assumption that the
  lock divides reads from mutations, and that name was false at three of its four call sites **inside the
  same milestone** — `Send`, `Update` and `Delete` all mutate and all belong on the unlocked path. A name
  that lies is worse than a comment that lies, because people read names and skip comments.
  `AuthorizeChannel` keeps the shorter name and the lock deliberately: taking it when you did not need it
  costs throughput, which is measurable and recoverable, while skipping it when you did costs a wrong
  audit entry, which is silent and permanent — so the unconsidered choice is the safe one.
- **Rule 2's narrowing is a property you assert, not one you inherit.** A member posting, editing or
  deleting their own message writes **no** audit entry, and the test asserting that a mutation records
  nothing would have been a bug report before M15. A moderator deleting somebody else's writes one. The
  payload carries ids and never content, so rule 13 is satisfied by there being nothing to exclude rather
  than by an exclusion a later reader has to remember.
- **Only an author may edit, and `PermManageMessages` deliberately does not grant it.** That bit deletes
  other people's messages, which is moderation with a visible outcome. Rewriting somebody's words puts
  them in their mouth under their name, and an audit entry recording that it happened would not make the
  message honest — which is also why there is no `message.edit` verb to record.
- **A verb written in one package and validated in another needs a pin.** `messages` writes
  `message.delete`; the audit-log reader in `guilds` refuses an `action` filter naming a verb outside its
  vocabulary, so a verb missing there makes the log refuse to filter rows it already holds. Neither
  package may import the other, so the value is a literal on the guilds side and
  `TestTheMessageAuditVerbAgreesAcrossPackages` in `cmd/server` — which imports both — is what stops them
  drifting. The two guilds coverage tests name the boundary rather than pretending to reach it.
- **The three message bits compose rather than nest.** `PermViewChannel` puts a channel in your sidebar,
  `PermSendMessages` lets you post, `PermReadMessageHistory` lets you read the backlog. Announcements is
  view+history without send; a support thread opened to a reporter is view+send without history. All three
  are in `@everyone`'s default grant, so withholding history is the deliberate configuration — the
  alternative is a guild whose every channel reads as empty until somebody finds the bit.
- **A message id from another channel answers 404 on every path.** The channel in the route is what was
  authorized, so reaching a message through the wrong one would mean the permission check covered one
  channel while the write landed in another. Same 404 for a `reply_to_id` naming a message elsewhere, and
  the refusal says nothing about whether that id exists — an unvalidated cross-channel reference is a
  disclosure, not merely a data-integrity problem.
- **`last_message_id` is maintained in the send's own transaction.** M12 created the column with no
  foreign key precisely so this could be a cheap write rather than a `max(id)` per channel on every
  channel listing (§15.2's N+1). Nothing maintained it until M15, so a channel's pointer was NULL for
  three milestones.
- **A write must be bounded by the permission that bounds writing, whichever verb performs it.** `Update`
  authorized on the view bit alone, so denying `PermSendMessages` — the mute every guild uses — stopped a
  send and left the author able to rewrite every message they had already posted, one fresh publish each
  and a `MESSAGE_UPDATE` fan-out apiece once M18 lands. M13 spent two decisions stopping a restriction from
  being *shed*; this was the same restriction walked around. Editing now needs `PermSendMessages`; deleting
  deliberately still does not, because removing your own message is redaction and that is the outcome a
  mute wants. **Found by `/security-audit` after the milestone's manual pass had already run**, which is the
  part worth keeping: the pass drove the permission matrix and the audit asymmetry and never denied a bit
  to somebody who already had messages, so the interesting state took a deliberate setup no ordinary happy
  path reaches.
- **Authorization says whether you may act in a channel, never whether the channel holds messages.**
  `guildauth.guildOf` refuses a channel belonging to no guild, which rules out DMs and nothing else, and
  `guilds.isGuildChannelType` is consulted only at *creation* — so a member could post into a category,
  read it back, and advance its `last_message_id`. Reproduced on `GUILD_CATEGORY`, `GUILD_VOICE` and the
  reserved `GUILD_ANNOUNCEMENT`. Not an authorization bypass — the caller holds the bits on that row — but
  a place to park content no client renders, which is invisible to moderation while the API keeps serving
  it. `messages.ChannelGuildText` gates `Send` only, so anything already stored stays readable and
  removable. **Text-only is the reversible direction**: allowing a type later is additive, disallowing one
  later strands whatever was stored in it. M37 took that decision for `GUILD_VOICE`, whose channel holds
  its own text, and for no other type.
- **The second value written in two places gets the same treatment as the first.**
  `messages.ChannelGuildText` (and since M37 `ChannelGuildVoice`) duplicates `guilds`' because neither
  package may import the other, and `TestTheMessageChannelTypesAgreeAcrossPackages` in `cmd/server` is
  what stops them drifting —
  the shape `TestTheMessageAuditVerbAgreesAcrossPackages` established one finding earlier. A cross-package
  literal is not a smell to remove here; it is a thing to *pin*, and the pin belongs in the one package
  that imports both.
- **A lock inherited from a caller that needed it is not a lock this caller needs.** `Send` took the
  channel `FOR UPDATE` because it called `AuthorizeChannel`, whose lock exists for the four `guilds`
  mutations that *diff* the channel row. A send diffs nothing — it reads `type` and `guild_id` and writes
  to `messages` — so the lock bought only serialization, and serialization on the product's highest-volume
  write is a per-channel ceiling no horizontal scale lifts: 777 sends/s into one channel against 2,294
  after removing it. Two things the lock was silently doing had to be replaced rather than dropped:
  `last_message_id` monotonicity, now `GREATEST` in the statement (a plain assignment walks the pointer
  backwards — reproduced in psql at pointer 100 with message 101 present), and the channel-overwrite mute
  race, accepted in the ledger because the *role*-assignment mute never had that protection anyway.
- **A guard-by-removal that fails to build has proved nothing**, and neither has one whose test passes.
  Both happened here. Deleting the foreign-key mapping removed its imports, so the package stopped
  compiling and the "failure" was the compiler; making the check never match instead kept it compilable
  and revealed the real problem — the test reached a 404 from the *authorize* path and never exercised the
  mapping at all. The fix was to make the mapping a named function and test it directly. This is the M14
  lesson one layer up: there, the mutation did not apply; here it applied and the test could not see it.
- **A race you cannot provoke is not a race you should test by racing.** The monotonicity test first ran
  eight concurrent senders and passed three times out of three with `GREATEST` removed — the interleaving
  is real but too rare to hit under load. Asserting the *statement's* property instead (a lower id must
  not overwrite a higher one) fails the moment the guard goes. Prove reachability once, by hand, in psql;
  then pin the property deterministically.
- **Two vocabularies live in Go and in the contract, and nothing checked either until M15.**
  `contract_test.go` compares the route *set*; `contract_payload_test.go` validates real responses, which
  sees an enum only if some exercised response happens to carry the value. So `messages.read`,
  `messages.write` and `message.delete` were added to `auth.AllScopes` and `guilds.AuditActions()`, added
  to no enum, and both gates stayed green — a generated client could not request the scopes the message
  routes are gated on, nor decode an audit page containing a moderator deletion. Found by a human reading
  the YAML. `TestTheScopeVocabularyMatchesTheContract` and `TestEveryAuditActionIsInTheContract` now
  assert it against `apicontract`, which is generated from the document and staleness-checked, so
  the comparison is Go-to-Go and needs no second YAML parser. **The error-code enum had this test since
  M11 and nobody generalised it** — when a check exists for one vocabulary, ask what the others are.
- **A bound enforced in two places must measure the same thing in both.** `checkContent` was added so
  `MaxContentLength` stopped being inert, and used `len()` — bytes — while the handler tag it claims to
  agree with is go-playground/validator's `max`, which is `utf8.RuneCountInString`. 4,000 Japanese
  characters are 12,000 bytes and 4,000 emoji are 16,000, so every message near the limit in a non-Latin
  script would have been accepted by the handler and refused by the service. **A test suite written in
  English cannot see this**, which is why the regression test spends its cases on Japanese, emoji and
  Arabic rather than on `strings.Repeat("a", n)`. Duplicating a check is only safe if you know what the
  original measures.
- **A mutating route added to a second package is invisible to the route-surface tests until the test
  router mounts it.** Both mounted only on a non-nil handler, and `newTestRouterWithAuth` builds with nil
  services — so the four message routes existed and neither test saw them. That is the M10 failure
  `contract_test.go`'s own comment warns about, one package over: routes may not be conditional, and a new
  handler has to be added to *both* test routers, the nil-service one and the real-service one.

And on reports, from M16:

- **The reporter is absent from the wire shape, not stripped from it.** `reports.Report` has no
  `reporter_id` field at all, so every response is built without one and there is nothing a handler can
  forget. That is the same structural move as `factorProof` and `revokeEverything`, applied to a
  disclosure rather than to a check — and it is asserted by marshalling each of the three shapes and
  searching the JSON, because what matters is what a client receives rather than which field somebody
  remembered to omit.
- **A one-way door is taken in the reversible direction.** Adding a field later is additive for every
  client; removing one after clients read it is not. Same reasoning M12 used to fix the permission wire
  format while nineteen bits were defined and it was still free.
- **`routed_to` is computed, and the request struct's silence is the enforcement.** There is no routing
  field on `FileInput` or on the request body, and `DecodeAndValidate` rejects unknown fields — so sending
  one is a 400 rather than a value quietly ignored. The thing to not do later is add the field "to return
  a friendlier error", which converts a structural guarantee into a check.
- **Rule 13's exclusion is a join predicate, never an expression.** `LEFT JOIN messages mv ON mv.id = m.id
  AND NOT mv.is_e2e`, with content read only from `mv`. Two reasons that agree: the exclusion is inherited
  by whoever writes the next reader of that join, and sqlc cannot type an expression through a `LEFT JOIN`
  — `CASE WHEN … THEN NULL` generated `interface{}`, and casting it to text generated a non-nullable
  `string` that a NULL fails to scan into at runtime. A plain column types as `*string` correctly.
- **Three states, not two, whenever a joined fact can be absent.** `target_is_e2e` is false for an
  ordinary target, true for a withheld one, and **nil when the target does not resolve at all**.
  Collapsing the last into false reports a vanished message as readable.
- **Content is resolved at read time and never copied into `reports`.** A snapshot would be a second table
  holding message content, a second place rule 13 has to hold, a copy outliving its message, and — the
  part that decides it — a confidently wrong answer for a message edited after it was reported, which is
  the case M16a exists to serve.
- **A negative that rule 2 implies is a test or it is nothing.** Filing writes no audit entry, and
  `TestFilingWritesNoAuditEntry` is the only thing that says so. Before M15's narrowing it would have read
  as a bug report; after it, it is the property keeping member traffic out of the moderation log.
- **A reserved value is refused at the boundary, not accepted and stranded.** Three of four `target_type`
  values and one of four statuses are stored-but-unwritten, held so M61 and M74 do not renumber. Accepting
  one would file a report into a queue that never shows it — M14's unknown-filter lesson pointed at a
  write rather than a read.
- **A cross-package audit verb is pinned, and the exemption that skips it must fail when stale.** M15
  established the literal-plus-pin shape for `message.delete`; M16 needed a third and fourth, which is
  where two hardcoded `if action == …` branches became a map — plus `requireForeignAuditActionsExist`,
  because a list that only ever skips goes stale silently and a stale exemption reads exactly like
  coverage.
- **The route-surface prefix filter is a third place a route can hide.** `guildSurfaceRoutes` matches
  `/guilds` and `/channels`, so `POST /reports` was invisible to both structural tests until the prefix
  list grew. M15's lesson was that a new handler must be mounted in *both* test routers; this is the
  other half of it, and a route mounted outside every known prefix is covered by nothing.
- **A seed that measures nothing looks exactly like a measurement.** Two ways it happened here: ids
  clustered so the planner walked the primary key backwards and every index looked useless, and the guild
  and status distributions sharing one modulus so the heavy guild held every open report. Before trusting
  a plan, check that the seed's conditions are independent and that its ids are distributed the way the ID
  scheme actually produces them.

And on the opt-in recording log, from M16b:

- **Two vocabularies on one subject, pinned *apart* rather than equal.** `messages` writes
  `create`/`edit`/`delete` to `message_audit_entries`; `guilds.AuditActions()` is the audit log's
  vocabulary and must not contain them. Adding them there is the tidy-looking move and breaks two things:
  that slice is what `GET /guilds/{id}/audit-log` validates an `action` filter against, so a verb the
  table never holds makes the filter *validate* and match nothing — M14's "an unknown filter value is
  refused, not answered with an empty page" inverted into a typo that reads as evidence of absence — and
  `TestTheOnlyMessageVerbIsDeleteAndItCarriesNoContent` iterates that slice precisely to stop a message
  verb arriving unreasoned. M15 and M16 each needed a cross-package pin holding two literals *equal*;
  this is the third and the first that holds two sets apart.
- **A guard can be redundant on purpose, and then it needs a three-legged proof.** The writer checks the
  recording flag in Go *and* carries it as a join predicate on the insert. Removing either one alone
  leaves the "records nothing" test passing, which looks like the test being weak and is actually the
  redundancy working — so proving it means three runs: statement guard removed (passes, Go branch
  catches it), Go branch removed (passes, statement catches it), both removed (fails). Only the third
  shows the test can see the property; only the second shows the statement guard is load-bearing.
- **Measure the *off* path before designing the on path.** The design that reads best here — one
  statement, opt-in as a join predicate, no read at all — costs 62–90% of the message insert in every
  guild that has not opted in, against 9% for reading a boolean. A feature nobody has enabled must not be
  paid for by everybody, and the thing that made the expensive version attractive (an unraceable guard)
  turned out not to exist: both shapes read the flag after the message is written.
- **Rule 2 and a recording log disagree about self-deletion, and both are right.** An author deleting
  their own message writes no `audit_log_entries` row, because rule 2 covers authority exercised over
  somebody else. The same deletion *is* recorded here, because a recording that skipped self-deletions
  could be evaded by deleting your own messages — which is the thing the guild switched it on to
  prevent. Two tables answering two questions is the reason they can differ.
- **The first place layer 1 is narrower than layer 2**, and it is deliberately temporary. An Instance
  Admin may not start a guild's recording, because rule 14 has nowhere to record that they did until M72
  builds `instance_audit_log`. The tier still *reads* any recording guild's log. If a second layer-1
  exception ever appears, the ledger entry says the pair needs a mechanism rather than two comments that
  do not know about each other — which is what this codebase has done four times rather than trust to
  memory.
- **`Decision.Owns()` is false for an Instance Admin who genuinely owns the guild.** Layer 1
  short-circuits to a zero resolution, so any ownership check written against the Decision locks an
  instance operator out of a guild they created. Read ownership off the loaded row instead, as
  `RemoveMember` does. The test that catches this asserts the *fact* — that `Owns()` is false for that
  actor — rather than describing it, so the case cannot decay into "an owner may do the thing", which is
  already covered elsewhere.
- **A milestone's central decision can be specified nowhere while a screen has already promised it.**
  §2 settled the toggle's authority and said nothing about the read's; `SCREENS.md` had told members
  their messages are "kept in a log its moderators can read". When a surface has a screen, read the
  screen before deciding what the API allows — it may already have answered on the product's behalf.

And on the gateway and event dispatch, from M18:

- **Publish only through `dispatch.Publisher.Queue`, inside the transaction.** It registers the publish with
  `database.AfterCommit`; there is no other way to publish, so there is no way to publish early (rule 5). The
  payload is encoded once there and copied into every recipient's frame.
- **An event names an audience, never a recipient list.** `Guild` (optionally narrowed to a channel),
  `Users` for events about an account itself, `FormerMembers` only for a deleted guild's `GUILD_DELETE`. Who
  receives it is decided at fan-out by `guildauth.Audience` against fresh rows, so a publisher cannot widen
  an audience by getting a list wrong. When reading the event's object over REST needs more than view, say so
  in `Need` — `MESSAGE_UPDATE` carries `READ_MESSAGE_HISTORY`. An event about a channel whose rows will be
  gone by fan-out carries their snapshot with `Snapshot` set, or it reaches nobody.
- **The gateway must never disclose more than REST.** For a new event, find the REST read of the same object
  and make the audience match it. If the two disagree, the contract decides which is wrong.
- **A new dispatch type goes in `gateway-events.schema.json` in the same commit** (rule 6), and every gateway
  test validates every frame it reads against that schema, so an undeclared field fails the first test that
  sees it. The REST shapes inside it are generated from `openapi.yaml` and held equal by a test; edit the
  OpenAPI document, not the copy.
- **Anything that ends a sign-in closes its connections**, through `revokeEverything` or `endConnections`,
  inside the transaction. Liveness is asked of the sign-in (`SignInOf`, `RequireLiveSignIn`), never of the
  device and never of the row.
- **Ordering is per guild.** Fan-out runs in lanes keyed by guild, so a guild's events arrive in publish
  order and two guilds' may not. Nothing may rely on cross-guild order.
- **Lock order in `internal/gateway`**: the server's `mu` before a session's, and the index's lock after
  either, never before. A session updates the index while holding its own lock.
- **Fan-out queries are written against the generic plan.** They run on every event, so drive them from
  primary keys and add them to `TestTheFanOutsRoleReadCannotScanTheWholeGuild`, which reads the plan pgx
  actually prepared under `force_generic_plan`.
- **`backend/gatewayproto` is outside `internal/` so the daemon can import it**, which made `daemon` →
  `backend` the repository's third cross-module edge at M19. Keep it free of anything the backend alone
  needs.
- **Testing the bus's timing**: `gatedBus` holds revocations until released, and `droppingBus` loses them,
  in `gateway_revoke_test.go`. A race between a commit and its delivery is staged with those, never by
  racing.

