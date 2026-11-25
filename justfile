set shell := ["bash", "-eu", "-o", "pipefail", "-c"]

# Every recipe carries a [doc] line, which is what `just --list` shows. Without one it shows the comment line
# right above the recipe, which in this file is the last line of a paragraph, mid-sentence. This file needs
# just 1.37 or newer: [doc] exists from 1.27 and wins over that comment from 1.37, and the
# [positional-arguments] attribute `install` and `install-server` carry exists from 1.29. Before 1.29 the
# file does not parse at all.

go_modules := "backend cli gui daemon voiceworker"

# Pinned so every machine and CI generate byte-identical code. Bump deliberately, then re-run
# `just sqlc-generate` and commit the diff.
sqlc_version := "v1.30.0"

# Pinned for the same reason, and it is now the third generator whose version has to move deliberately.
# Must match .github/workflows/ci.yml's OAPI_CODEGEN_VERSION.
oapi_codegen_version := "v2.8.0"

# Must match .github/workflows/ci.yml's GOLANGCI_LINT_VERSION. golangci-lint has to be built with a Go
# version at least as new as the highest `go` directive in the workspace, or it refuses to run at all.
golangci_lint_version := "2.15.0"

# The fourth generator, and the last to be pinned — it was `go install ...@latest` in CI until M14, which
# was safe only by accident: v2 moved to a /v2 module path, so `@latest` on the old path could never
# advance past v1.6.0. Pointing at /v2 removes that accident, so the version has to be stated.
#
# v2 over v1 because v1 reports one license per LICENSE file and three of this project's dependencies ship
# more than one in theirs: otel appends a BSD-3-Clause block to its Apache-2.0, klauspost/compress carries
# BSD-3-Clause, Apache-2.0 and MIT in one file, and pgerrcode's MIT is followed by the PostgreSQL license
# its data is under. Under-reporting a license is the wrong direction for a project whose posture is
# ADR 0032. Must match .github/workflows/ci.yml's GO_LICENSES_VERSION.
go_licenses_version := "v2.0.1"

# The release tool, the seventh pin (M20a). Must match GORELEASER_VERSION in .github/workflows/ci.yml and in
# release.yml. Invoked through `go run` like the generators, so the dry run below builds exactly what the
# tag will, whatever goreleaser a distro put on PATH; the first run compiles it, about two minutes.
goreleaser_version := "v2.18.2"

# Default connection string for the docker-compose Postgres. Override for any other target:
#   just database_url=postgres://... db-migrate
database_url := env_var_or_default("NORITE_DATABASE_URL", "postgres://norite:norite@localhost:5432/norite?sslmode=disable")

# List available recipes.
[doc("List available recipes.")]
default:
    @just --list

# Run the full local stack (Postgres, Redis, backend). Frontend joins once it exists (Phase O).
[doc("Run the full local stack (Postgres, Redis, backend). Frontend joins once it exists (Phase O).")]
dev:
    docker compose -f docker/docker-compose.yml up --build

# The modules are independent with no shared state, so they run in parallel. The backend's integration
# tests bring up a real Postgres via testcontainers, so this needs a running container runtime — use
# `just test-short` on a machine without one. Frontend tests join once frontend/ exists (Phase O).

# Test every Go module with the race detector (needs a container runtime).
#
# -race because CI runs -race, and a gate that does not run what CI runs is not a gate. That gap cost two
# red runs on the M11 branch: a lock-contention test in daemon/credentials had been sized for an
# uncontended machine, passed here every time, and failed on a loaded runner where the race detector's
# slowdown pushed a queue past its budget. Nothing in the branch had touched that package.
#
# It costs about 1.6x, not the 10x the race detector is reputed to: 63s to 103s on the backend, because
# most of that suite's time is Postgres round trips rather than Go CPU. `just test-short` is still the fast
# inner loop; this is the thing to run before pushing.
[doc("Test every Go module with the race detector (needs a container runtime).")]
test:
    #!/usr/bin/env bash
    set -euo pipefail
    # The voice-worker's tests of wazero's compiler against its interpreter, and its latency budget, run
    # after the rest and without -race, as CI runs them: the detector makes the DSP's differential test
    # eighteen times slower and can find nothing in one goroutine, beside the other packages they starve the
    # timing-sensitive call tests, and a timing test under -race measures the race detector (M30). M31's
    # shaped-link test times a queue and a delay in two real calls at once, and joins them, as M36a's shaped
    # downlink does in four.
    differential='^(TestTheCompilerAgreesWithTheInterpreter|TestMouthToEarStaysWithinItsBudget|TestTheBitrateFollowsAConstrainedLink|TestTheListenerFollowsAConstrainedDownlink)$'
    pids=()
    for m in {{go_modules}}; do
        (cd "$m" && go test ./... -race -skip "$differential" 2>&1 | sed "s/^/[$m] /") &
        pids+=($!)
    done
    fail=0
    for pid in "${pids[@]}"; do wait "$pid" || fail=1; done
    (cd voiceworker && go test ./... -run "$differential" 2>&1 | sed "s/^/[voiceworker] /") || fail=1
    exit $fail

# Fast inner-loop variant of `test`. Not a substitute for it before pushing.

# Test every Go module, skipping anything that needs a container runtime.
[doc("Test every Go module, skipping anything that needs a container runtime.")]
test-short:
    #!/usr/bin/env bash
    set -euo pipefail
    pids=()
    for m in {{go_modules}}; do
        (cd "$m" && go test -short ./... 2>&1 | sed "s/^/[$m] /") &
        pids+=($!)
    done
    fail=0
    for pid in "${pids[@]}"; do wait "$pid" || fail=1; done
    exit $fail

# Warns (but does not fail) when the local golangci-lint differs from the version CI pins, since a
# mismatch means a green run here predicts nothing about CI. Frontend linting joins once frontend/ exists
# (Phase O). Each run takes a lock in the temporary directory and gives up when another holds it past a
# few seconds, which on a cold cache failed whichever modules waited behind a slow one; the cache itself
# is Go's, safe for several processes, so the runs skip the lock.

# Vet + lint every Go module, in parallel.
[doc("Vet + lint every Go module, in parallel.")]
lint:
    #!/usr/bin/env bash
    set -euo pipefail
    local_version="$(golangci-lint version --short 2>/dev/null || echo unknown)"
    if [[ "$local_version" != "{{golangci_lint_version}}" ]]; then
        echo "warning: golangci-lint $local_version locally, CI pins {{golangci_lint_version}} — results may differ" >&2
    fi
    pids=()
    for m in {{go_modules}}; do
        (cd "$m" && { go vet ./... && golangci-lint run --allow-parallel-runners ./...; } 2>&1 | sed "s/^/[$m] /") &
        pids+=($!)
    done
    fail=0
    for pid in "${pids[@]}"; do wait "$pid" || fail=1; done
    exit $fail

# Runs the server binary's own -migrate-only mode rather than a separate `migrate` CLI: the migrations are
# go:embed'd into the binary, so this is the same code path — advisory lock included — that a real startup
# and the flagship's Helm pre-upgrade Job take. There is no second implementation to drift.

# Apply pending golang-migrate migrations.
[doc("Apply pending golang-migrate migrations.")]
db-migrate:
    cd backend && NORITE_DATABASE_URL="{{database_url}}" go run ./cmd/server -migrate-only

# Inputs are backend/migrations (the schema) and backend/internal/db/queries. Generated code is committed,
# so run this and commit the diff whenever either input changes.

# Regenerate the sqlc query layer in backend/internal/db.
[doc("Regenerate the sqlc query layer in backend/internal/db.")]
sqlc-generate:
    cd backend && go run github.com/sqlc-dev/sqlc/cmd/sqlc@{{sqlc_version}} generate

# Run in CI so a schema or query change can't merge without its regenerated code.

# Fail if the committed sqlc output is stale.
[doc("Fail if the committed sqlc output is stale.")]
sqlc-check: sqlc-generate
    #!/usr/bin/env bash
    set -euo pipefail
    if ! git diff --quiet -- backend/internal/db; then
        echo "backend/internal/db is out of date — run 'just sqlc-generate' and commit the result:" >&2
        git --no-pager diff --stat -- backend/internal/db >&2
        exit 1
    fi
    echo "sqlc output is up to date"

# Regenerate the Go view of contracts/openapi.yaml into backend/apicontract.
#
# Types only — see backend/oapi-codegen.yaml for why this project does not generate a server. Run this and
# commit the diff whenever the contract changes, which rule 6 requires to be the same commit as the
# endpoint it describes.
[doc("Regenerate backend/apicontract from contracts/openapi.yaml.")]
contract-generate:
    cd backend && go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@{{oapi_codegen_version}} \
        -config oapi-codegen.yaml ../contracts/openapi.yaml

# Fail if the committed contract types are stale.
#
# The sqlc-check arrangement exactly: generated code is committed so a plain `go build` needs no extra
# tooling, and that only stays true if a contract change cannot merge without its regenerated code.
[doc("Fail if the committed contract types are stale.")]
contract-check: contract-generate
    #!/usr/bin/env bash
    set -euo pipefail
    if ! git diff --quiet -- backend/apicontract; then
        echo "backend/apicontract is out of date — run 'just contract-generate' and commit the result:" >&2
        git --no-pager diff --stat -- backend/apicontract >&2
        exit 1
    fi
    echo "contract types are up to date"

# Build the voice-worker's Opus module, voiceworker/internal/opus/opus.wasm, from libopus and the pinned
# wasi-sdk, both checked by hash (ADR 0036). Commit the result. The module is committed so that a plain
# `go build` needs no C toolchain, and opus-wasm-check is what keeps it the build of what it claims to be.
[doc("Build the voice-worker's opus.wasm from its pinned sources (ADR 0036). Commit the result.")]
opus-wasm:
    {{justfile_directory()}}/scripts/build-opus-wasm.sh

# Fail if the committed module is not what the pinned build produces. Run it after opus-wasm has written
# over the file, so it is the bytes that are compared, not the dates.
[doc("Fail if the committed opus.wasm is not what the pinned build produces.")]
opus-wasm-check: opus-wasm
    #!/usr/bin/env bash
    set -euo pipefail
    if ! git diff --quiet -- voiceworker/internal/opus/opus.wasm; then
        echo "voiceworker/internal/opus/opus.wasm is not what the pinned build produces — run 'just opus-wasm' and commit the result" >&2
        exit 1
    fi
    echo "opus.wasm is the pinned build's"

# Build the voice-worker's DSP module, voiceworker/internal/dsp/dsp.wasm, from RNNoise, WebRTC's audio
# processing module, abseil and the pinned wasi-sdk, each checked by hash (M30, ADR 0036). Commit the
# result, which is committed for the reason opus.wasm is.
[doc("Build the voice-worker's dsp.wasm from its pinned sources (M30, ADR 0036). Commit the result.")]
dsp-wasm:
    {{justfile_directory()}}/scripts/build-dsp-wasm.sh

# Fail if the committed module is not what the pinned build produces, as opus-wasm-check does.
[doc("Fail if the committed dsp.wasm is not what the pinned build produces.")]
dsp-wasm-check: dsp-wasm
    #!/usr/bin/env bash
    set -euo pipefail
    if ! git diff --quiet -- voiceworker/internal/dsp/dsp.wasm; then
        echo "voiceworker/internal/dsp/dsp.wasm is not what the pinned build produces — run 'just dsp-wasm' and commit the result" >&2
        exit 1
    fi
    echo "dsp.wasm is the pinned build's"

# Build dsp.wasm's plain-C twin, and require the committed module, whose RNNoise runs SIMD kernels, to
# compute exactly what it does. CI runs the same.
[doc("Require dsp.wasm's SIMD RNNoise to compute exactly what its plain-C twin does.")]
dsp-simd-check:
    #!/usr/bin/env bash
    set -euo pipefail
    tmp=$(mktemp -d)
    trap 'rm -rf "$tmp"' EXIT
    {{justfile_directory()}}/scripts/build-dsp-wasm.sh --scalar "$tmp/dsp-scalar.wasm"
    cd {{justfile_directory()}}/voiceworker
    NORITE_DSP_SCALAR_WASM="$tmp/dsp-scalar.wasm" go test ./internal/dsp/ -count=1 -run '^TestSIMDAgreesWithPlainC$'

# pnpm audit and Trivy join once frontend/ and a Dockerfile exist.

# Run govulncheck and the dependency-license check across every Go module.
[doc("Run govulncheck and the dependency-license check across every Go module.")]
security-scan: license-check
    #!/usr/bin/env bash
    set -euo pipefail
    pids=()
    for m in {{go_modules}}; do
        (cd "$m" && govulncheck ./... 2>&1 | sed "s/^/[$m] /") &
        pids+=($!)
    done
    fail=0
    for pid in "${pids[@]}"; do wait "$pid" || fail=1; done
    exit $fail

# Fail if any dependency carries a license outside the allow-list in ADR 0032.
#
# GOWORK=off because go-licenses drives the go tool with flags the workspace refuses, and each module's own
# go.mod is what actually ships anyway — the same reason CI's test job builds each module that way.
#
# --ignore our own module path: go-licenses stops looking for a LICENSE at the module root, and this
# repository's is one level above that, so every first-party package reports Unknown. The project's own
# licensing is ADR 0032's business, not a dependency question.
#
# Run through `go run ...@{{go_licenses_version}}` rather than a binary on PATH, as sqlc and oapi-codegen
# already are. Nothing has to be installed, and the version cannot be shadowed: this machine had v1.6.0 in
# ~/go/bin and a distro-packaged v2.0.1 in /usr/bin, ~/go/bin was on no shell's PATH, and so the recipe
# silently ran a different version than CI did.
[doc("Fail if any dependency carries a license outside the allow-list in ADR 0032.")]
license-check:
    #!/usr/bin/env bash
    set -uo pipefail
    fail=0
    for m in {{go_modules}}; do
        # The policy splits by module (ADR 0032). backend/ keeps the strict set, because its whole value in
        # that split is being trivially relicensable and every copyleft term is one more thing somebody
        # would have to reason about first. The clients drop `restricted` — which is what admits GPL-3.0,
        # i.e. go.mau.fi/libsignal at M97 — and `reciprocal`, which admits MPL-2.0.
        #
        # `forbidden` stays denied everywhere. It includes AGPL, so an AGPL-licensed *dependency* would fail
        # the clients' check even though it is compatible with Norite's own license. Harmless: there are
        # none, and the failure would be a prompt to think rather than a wrong answer.
        case "$m" in
            backend) types=forbidden,restricted,reciprocal ;;
            *)       types=forbidden ;;
        esac
        # Status captured before the output is filtered: go-licenses logs glog warnings about assembly it
        # cannot inspect on every run, and a pipeline that filtered those would report grep's exit code
        # instead of the check's.
        # The modules whose license was read by hand, each checked against the hash of the file that was
        # read (contracts/license-overrides.txt). A hash that no longer matches fails the module here.
        if ! read_by_hand=$({{justfile_directory()}}/scripts/license-overrides.sh flags "$m"); then
            echo "[$m] license check failed: a hand-read license has changed"
            fail=1
            continue
        fi
        # shellcheck disable=SC2086 # the flags are words, on purpose
        output=$(cd "$m" && GOWORK=off go run github.com/google/go-licenses/v2@{{go_licenses_version}} check ./... \
            --ignore github.com/Alexnex31/Norite $read_by_hand \
            --disallowed_types="$types" 2>&1)
        status=$?
        if [ "$status" -ne 0 ]; then
            echo "$output" | sed "s/^/[$m] /"
            echo "[$m] license check failed: either a dependency is outside the allow-list" \
                 "(see docs/adr/0032) or go-licenses could not run at all — the output above says which"
            fail=1
        else
            echo "[$m] licenses ok ($types denied)"
        fi
    done
    # The identifier layer. go-licenses classifies by *type*, and GPL-2.0 and GPL-3.0 both land in
    # `restricted` — so allowing `restricted` for the clients above admits both indiscriminately. That is
    # wrong in one specific way that matters: GPL-2.0-only does not combine with AGPL-3.0, while
    # GPL-2.0-or-later does, because it can be taken up to v3. No --disallowed_types value can express the
    # difference, so it is matched on the SPDX identifier itself.
    #
    # -x anchors the match so GPL-2.0-or-later is not caught by a GPL-2.0 prefix. Field 3 of the committed
    # inventory is the identifier; field 2 is a URL, which has contained no comma in any observed row.
    if [ -f {{justfile_directory()}}/contracts/dependency-licenses.txt ]; then
        denied=$(tail -n +4 {{justfile_directory()}}/contracts/dependency-licenses.txt | cut -d, -f3 \
            | grep -Ex 'GPL-2\.0-only|GPL-1\.0.*|SSPL.*|BUSL.*|Elastic-2\.0|CC-BY-SA.*' | sort -u || true)
        if [ -n "$denied" ]; then
            echo "license identifiers outside the allow-list (see docs/adr/0032): $denied"
            fail=1
        else
            echo "[identifiers] no denied SPDX identifier in the inventory"
        fi
    fi
    exit $fail

# Regenerate the committed dependency-license inventory. Commit the diff.
#
# Checked in rather than merely checkable, for the reason the sqlc output is: a change to the set of
# licenses this project ships under should appear in a diff and be reviewed, not be a thing somebody could
# have run.
#
# LC_ALL=C on the sort, and it is load-bearing rather than tidy: collation is locale-dependent, so
# en_US.UTF-8 and the CI runner's locale order `github.com/go-sql-driver` against `github.com/godbus`
# differently. Without it the committed file and the one CI regenerates hold the same lines in a different
# order, and the staleness check fails on every push from a machine whose locale differs from the runner's.
# Running the recipe twice on one machine cannot catch this.
[doc("Regenerate the committed dependency-license inventory. Commit the diff.")]
license-inventory:
    #!/usr/bin/env bash
    set -euo pipefail
    out={{justfile_directory()}}/contracts/dependency-licenses.txt
    tmp=$(mktemp)
    trap 'rm -f "$tmp"' EXIT
    # A module that fails to report must abort the whole run, never be skipped. This was `|| true` with
    # stderr to /dev/null, and it silently dropped every dependency of any module go-licenses choked on —
    # found when a go.mod that needed `go mod tidy` under GOWORK=off took urfave/cli and x/term out of the
    # committed inventory with no output at all. A partial inventory is worse than none: it passes the
    # staleness check, so nothing downstream notices that a dependency stopped being recorded.
    for m in {{go_modules}}; do
        (cd "$m" && GOWORK=off go run github.com/google/go-licenses/v2@{{go_licenses_version}} report ./... \
            --ignore github.com/Alexnex31/Norite 2>/dev/null) \
            || { echo "license-inventory: $m failed to report; refusing to write a partial inventory" >&2
                 echo "  try: (cd $m && GOWORK=off go mod tidy)" >&2
                 exit 1; }
    done | {{justfile_directory()}}/scripts/license-overrides.sh inventory | LC_ALL=C sort -u > "$tmp"
    # The filter above puts in what was read by hand for a module go-licenses cannot classify, and fails
    # on any other Unknown: before M24 one would have been committed as a row and denied by nothing.
    {
        echo "# Dependency licenses, every Go module, generated by \`just license-inventory\`."
        echo "# The allow-list and the reasoning are in docs/adr/0032-agpl-license.md."
        echo "# module,license-url,license"
        cat "$tmp"
    } > "$out"
    echo "wrote $out"

# Regenerate the trusted root the daemon's updater verifies a release against (M24, ADR 0020), from
# Sigstore, through TUF. Commit the diff, and read it: this file is what decides whose signature the
# updater believes. It is embedded so that verifying a release asks nobody anything, and an embedded root
# ages, so `trusted-root-check` and CI fail when Sigstore's has moved on.
[doc("Regenerate the updater's trusted root from Sigstore, through TUF. Read the diff, then commit it.")]
trusted-root:
    cd daemon && GOWORK=off go run ./internal/updater/rootfetch internal/updater/trusted_root.json

# Fail if the committed trusted root is not Sigstore's current one.
[doc("Fail if the committed trusted root is not Sigstore's current one.")]
trusted-root-check:
    #!/usr/bin/env bash
    set -euo pipefail
    tmp=$(mktemp)
    trap 'rm -f "$tmp"' EXIT
    (cd {{justfile_directory()}}/daemon && GOWORK=off go run ./internal/updater/rootfetch "$tmp")
    if ! cmp -s "$tmp" {{justfile_directory()}}/daemon/internal/updater/trusted_root.json; then
        echo "daemon/internal/updater/trusted_root.json is behind Sigstore's: run 'just trusted-root'," \
             "read the diff, and commit it" >&2
        exit 1
    fi
    echo "the embedded trusted root is Sigstore's current one"

# Build every released binary via goreleaser, snapshot mode: no archives, no signing, no publishing.
[doc("Build every released binary via goreleaser, snapshot mode: no archives, no signing, no publishing.")]
build:
    GOWORK=off go run github.com/goreleaser/goreleaser/v2@{{goreleaser_version}} build --snapshot --clean

# The release short of signing and publishing, which both need the release workflow's identity: the
# configuration checked, then every archive for every OS and arch and checksums.txt, into dist/. The tag is
# signing's first real run (M20a). Then `norite about` from this machine's archive must report a revision
# that was stamped and that this repository holds, which is the AGPL section 5(d) notice telling the truth.
[doc("The release short of signing and publishing: every archive into dist/, checked.")]
release-dry-run:
    #!/usr/bin/env bash
    set -euo pipefail
    cd {{justfile_directory()}}
    gr() { GOWORK=off go run github.com/goreleaser/goreleaser/v2@{{goreleaser_version}} "$@"; }
    gr check
    gr release --snapshot --clean --skip=sign
    echo "archives:"
    ls dist/*.tar.gz dist/*.zip | sed 's/^/  /'
    os=$(go env GOOS) arch=$(go env GOARCH)
    archive=$(ls dist/norite_*_"${os}"_"${arch}".tar.gz)
    tmp=$(mktemp -d)
    trap 'rm -rf "$tmp"' EXIT
    tar -xzf "$archive" -C "$tmp"
    for f in norite norite-daemon norite-voice LICENSE README.md THIRD-PARTY-NOTICES-norite.txt \
             THIRD-PARTY-NOTICES-norite-daemon.txt THIRD-PARTY-NOTICES-norite-voice.txt; do
        [[ -e "$tmp/$f" ]] || { echo "$archive is missing $f" >&2; exit 1; }
    done
    # The daemon refuses a worker of another version at its first frame, and the updater before
    # installing it, so the two are stamped alike or every call fails.
    [[ "$("$tmp/norite-voice" -version)" == "$("$tmp/norite-daemon" -version)" ]] ||
        { echo "norite-voice and norite-daemon report different versions" >&2; exit 1; }
    about=$("$tmp/norite" about --json)
    rev=$(sed -n 's/.*"revision": "\([^"]*\)".*/\1/p' <<<"$about")
    from=$(sed -n 's/.*"revision_from": "\([^"]*\)".*/\1/p' <<<"$about")
    [[ "$from" == stamped ]] || { echo "norite about: revision_from is '$from', not stamped" >&2; exit 1; }
    git cat-file -e "$rev^{commit}" || { echo "norite about: '$rev' is not a commit here" >&2; exit 1; }
    echo "norite about names $rev (stamped), a commit this repository holds"
    # Each Linux package of the client carries its three programs and the marker naming its manager, which is
    # how its daemon names that manager's command instead of installing a release itself (ADR 0035 §4), and
    # since M35 the .desktop file that names Norite to the GlobalShortcuts portal (ADR 0034 §5).
    # bsdtar reads a .deb, an .rpm and a pacman package alike; a .deb's files are one archive further in.
    # Each format spells a member's name differently (./usr, /usr, usr), so the name is taken from the
    # listing rather than guessed.
    for pkg in dist/norite_*_amd64.deb dist/norite-[0-9m]*.x86_64.rpm dist/norite-[0-9m]*-x86_64.pkg.tar.zst; do
        case "$pkg" in
            *.deb) files() { bsdtar -xOf "$pkg" 'data.tar.*' | bsdtar "$1" -f - "${@:2}"; }; want=apt ;;
            *.rpm) files() { bsdtar "$1" -f "$pkg" "${@:2}"; }; want=rpm ;;
            *) files() { bsdtar "$1" -f "$pkg" "${@:2}"; }; want=pacman ;;
        esac
        list=$(files -t)
        for f in usr/bin/norite usr/bin/norite-daemon usr/bin/norite-voice usr/lib/norite/packaged-by \
            usr/share/applications/io.github.alexnex31.Norite.desktop; do
            grep -qE "^\.?/?$f\$" <<<"$list" || { echo "$pkg is missing $f" >&2; exit 1; }
        done
        marker=$(grep -E '^\.?/?usr/lib/norite/packaged-by$' <<<"$list")
        said=$(files -xO "$marker" 2>/dev/null)
        [[ "$said" == "$want" ]] || { echo "$pkg says it was packaged by '$said', not $want" >&2; exit 1; }
    done
    echo "each client package carries its three programs, names its manager, and names Norite to the portal"

# Fail if any hand-written Go file is missing its two-line SPDX header (rule 24, ADR 0032).
#
# Nothing else enforces this. The pass that added the headers was mechanical and one-off; what this catches
# is the *next* file, written months from now by somebody who has not read rule 24 — which is the only way
# the rule was ever going to decay.
#
# Generated files are exempt, matched on Go's own convention rather than on the loose phrase: a line
# `// Code generated ... DO NOT EDIT.` in the first five lines. `grep -q "Code generated"` over the whole
# file would also skip any hand-written file that merely *mentions* the marker in a comment, and skipping a
# file is how this check would fail silently rather than loudly. The two agree on today's tree (14 files
# either way); the strict form is the one that keeps agreeing.
#
# `--others --exclude-standard` alongside `--cached`, so a file that exists but has not been `git add`ed
# yet is checked too. Without it the recipe passes on exactly the case it is for — somebody has just
# written a new .go file, runs this, sees green, commits, and CI fails on the file they were told was
# fine. Untracked-and-ignored paths (bin/, dist/) stay excluded, which is what --exclude-standard buys.
[doc("Fail if any hand-written Go file is missing its two-line SPDX header (rule 24, ADR 0032).")]
spdx-check:
    #!/usr/bin/env bash
    set -uo pipefail
    fail=0
    for f in $(git -C {{justfile_directory()}} ls-files --cached --others --exclude-standard '*.go'); do
        p={{justfile_directory()}}/$f
        if head -5 "$p" | grep -qE '^// Code generated .* DO NOT EDIT\.$'; then
            # A header here would be stripped by the next regeneration and the staleness check would then
            # fail on a file nobody edited — so its presence is a mistake worth naming, not a harmless extra.
            if head -2 "$p" | grep -q 'SPDX-'; then
                echo "$f: generated file carries an SPDX header; it will be lost on regeneration"
                fail=1
            fi
            continue
        fi
        head -2 "$p" | grep -q '^// SPDX-FileCopyrightText: ' \
            || { echo "$f: missing '// SPDX-FileCopyrightText: <year> <holder>' on line 1"; fail=1; }
        head -2 "$p" | grep -q '^// SPDX-License-Identifier: AGPL-3.0-or-later$' \
            || { echo "$f: missing '// SPDX-License-Identifier: AGPL-3.0-or-later' on line 2"; fail=1; }
        # The blank line is not cosmetic: without it a package comment is rendered by godoc as the license
        # text, and a //go:build constraint sits inside the header's comment block.
        [ -z "$(sed -n '3p' "$p")" ] \
            || { echo "$f: line 3 must be blank, separating the header from what follows"; fail=1; }
    done
    # SPDX deprecated the bare identifier because it was ambiguous about the "or later" clause.
    if git -C {{justfile_directory()}} grep --untracked -n 'SPDX-License-Identifier: AGPL-3.0$' -- '*.go'; then
        echo "the bare AGPL-3.0 identifier is deprecated — use AGPL-3.0-or-later"
        fail=1
    fi
    # Rule 24 is also a statement about what does *not* carry a header. Scoped to the first two lines
    # because CLAUDE.md and ADR 0032 both quote the identifier while specifying the rule.
    for f in $(git -C {{justfile_directory()}} ls-files --cached --others --exclude-standard \
                   '*.sql' '*.md' '*.yml' '*.yaml' '*.toml'); do
        if head -2 {{justfile_directory()}}/$f | grep -q '^\(#\|--\|//\) *SPDX-'; then
            echo "$f: only .go files carry SPDX headers; LICENSE covers the rest (ADR 0032)"
            fail=1
        fi
    done
    [ "$fail" -eq 0 ] && echo "every hand-written Go file carries its SPDX header"
    exit $fail

# Regenerate every binary's THIRD-PARTY-NOTICES.txt. Commit the diff.
#
# Distinct from `license-inventory`, and deliberately not merged with it. The inventory answers a policy
# question ("is every dependency allowed") over `./...`; this answers an attribution obligation ("what must
# accompany this binary") over what the linker actually kept. Backend measures 75 modules the first way and
# 29 the second, the difference being testcontainers and its Docker/containerd set — test-only code that is
# never distributed and must not appear in a notice claiming to describe a shipped binary.
#
# The files live under each module's internal/notices/ because `//go:embed` cannot reach outside the package
# directory, and cli and daemon both embed theirs. The generator builds what it reads itself, for every
# release target (.goreleaser.yaml), and reads nothing built here, so this needs no build first.
[doc("Regenerate every binary's THIRD-PARTY-NOTICES.txt. Commit the diff.")]
notices:
    #!/usr/bin/env bash
    set -euo pipefail
    gen={{justfile_directory()}}/scripts/gen-third-party-notices.sh
    # The script's third caller of go-licenses, and the pin reaches it the same way CI's does: exported,
    # never defaulted inside the script.
    export GO_LICENSES_VERSION={{go_licenses_version}}
    "$gen" backend ./cmd/server  bin/norite-server backend/internal/notices/THIRD-PARTY-NOTICES.txt
    "$gen" cli     ./cmd/app     bin/norite        cli/internal/notices/THIRD-PARTY-NOTICES.txt
    "$gen" gui     ./cmd/gui     bin/norite-gui    gui/internal/notices/THIRD-PARTY-NOTICES.txt
    "$gen" daemon  ./cmd/daemond bin/norite-daemon daemon/internal/notices/THIRD-PARTY-NOTICES.txt
    "$gen" voiceworker ./cmd/norite-voice bin/norite-voice voiceworker/internal/notices/THIRD-PARTY-NOTICES.txt

# Build every binary to ./bin/ with plain `go build`, at paths that do not vary by platform.
#
# `just build` goes through goreleaser, which writes to dist/<id>_<os>_<arch>/ — correct for a release and
# unusable anywhere a path has to be written down, which is what a CI assertion and a verification checklist
# both need. The names match .goreleaser.yaml's `binary:` fields exactly, because a second set of names for
# the same programs is a thing that drifts; norite-gui, which is not released until M78, keeps the name it
# will ship under.
#
# GOWORK=off for build-standalone's reason: it is what a release build and a single-module consumer both do.
[doc("Build every binary to ./bin/ with plain `go build`, at paths that do not vary by platform.")]
build-local:
    #!/usr/bin/env bash
    set -euo pipefail
    mkdir -p {{justfile_directory()}}/bin
    # Stamped the same way a release is, so `curl /api/v1/meta` locally reports a revision that actually
    # exists rather than "unknown" — the AGPL section 13 offer is not verifiable otherwise.
    rev=$(git -C {{justfile_directory()}} rev-parse HEAD 2>/dev/null || echo unknown)
    meta=github.com/Alexnex31/Norite/backend/internal/meta.Revision
    build() { (cd "$1" && GOWORK=off go build ${4:+-ldflags "$4"} -o "{{justfile_directory()}}/bin/$2" "$3"); echo "  bin/$2"; }
    build backend norite-server ./cmd/server "-X $meta=$rev"
    build cli     norite        ./cmd/app
    build gui     norite-gui    ./cmd/gui
    build daemon  norite-daemon ./cmd/daemond
    build voiceworker norite-voice ./cmd/norite-voice

# Build this checkout's client and put it where an install goes, so that `norite setup` is all that is left.
#
# scripts/install.sh does it, in the mode it takes in a checkout, so programs are placed one way whichever
# runs: norite, norite-daemon and norite-voice built as a release builds them (no cgo, no workspace) into
# ~/.local/bin, the daemon registered with the service manager and restarted, and no install receipt. A
# build of a checkout is not a release, so the daemon's updater never writes a release over it. The account
# step is left out: that is `norite setup`. Run it again after pulling to replace the build; arguments go to
# the script (`just install --bin-dir DIR`, `--no-daemon`), and `./scripts/install.sh --uninstall` undoes
# it. On Windows, scripts/install.ps1 does the same from a checkout.
#
# The arguments reach the script as they were given, through "$@": `{{args}}` would join them with spaces
# and let the shell split them again, so `--bin-dir "My Tools"` became two.
[doc("Build this checkout's client and install it, so that `norite setup` is all that is left.")]
[positional-arguments]
install *args:
    ./scripts/install.sh --from-source --no-account "$@"
    @echo
    @echo "Next: norite setup, with the invite link if you were sent one."

# Build this checkout's server and set an instance up on this machine with it, for the people `just install`
# and `norite setup` connect. Linux with systemd, or macOS.
#
# scripts/install-server.sh does it, building the checkout as install.sh does: norite-server and norite into
# ~/.local/bin, Postgres in Docker with --docker-postgres, instance.toml in ~/norite-instance, the server as
# a user service, and the administrator. The first run needs --url, the address the others reach this
# machine on; `just install-server --url http://192.168.1.20:8080 --docker-postgres` is the usual one. Run it
# again after pulling: it replaces the programs, restarts the service, and keeps the configuration and the
# database. To talk from this machine as well, `just install` and `norite setup` after it.
#
# The arguments reach the script as they were given, as `just install`'s do.
[doc("Build this checkout's server and set an instance up on this machine with it (--url URL the first time).")]
[positional-arguments]
install-server *args:
    ./scripts/install-server.sh --from-source "$@"

# Build every module with the workspace switched off.
#
# go.work resolves cross-module imports from the checkout, which since M7 hides a module whose own go.mod
# and go.sum are missing an entry — cli requires daemon now, so a dependency added to daemon is invisible
# from cli until something builds without the workspace. A release build does. So does anyone consuming one
# module on its own.
[doc("Build every module with the workspace switched off.")]
build-standalone:
    #!/usr/bin/env bash
    set -euo pipefail
    for module in backend cli gui daemon voiceworker; do
        echo "[$module] building without the workspace"
        (cd "$module" && GOWORK=off go build ./...)
    done
    echo "every module builds standalone"
