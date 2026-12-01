// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package daemonproc is the Norite background daemon's lifecycle.
//
// It starts cleanly, proves there is exactly one daemon per OS user, prepares the process for the handle
// count it will eventually hold, starts each component, and stops them in reverse on a signal. M3 built the
// sequence with nothing in it; M19 added the first two components, the session (internal/session) and the
// gateway connection (internal/gatewayclient); M20 the attach socket (internal/attach) and the request relay
// behind it (internal/relay). The bot-automation listener arrives at M22 and the plugin host at M88.
//
// What it is not is a placeholder to be thrown away. Every later milestone adds a component *inside* this
// startup and shutdown sequence, so the ordering it establishes — lock before anything observable, limits
// raised before the first handle, shutdown in reverse — is the part meant to survive.
//
// See docs/architecture.md §3 and ADR 0010.
package daemonproc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/rs/zerolog"

	"github.com/Alexnex31/Norite/daemon/credentials"
	"github.com/Alexnex31/Norite/daemon/internal/attach"
	"github.com/Alexnex31/Norite/daemon/internal/gatewayclient"
	"github.com/Alexnex31/Norite/daemon/internal/hotkey"
	"github.com/Alexnex31/Norite/daemon/internal/paths"
	"github.com/Alexnex31/Norite/daemon/internal/relay"
	"github.com/Alexnex31/Norite/daemon/internal/session"
	"github.com/Alexnex31/Norite/daemon/internal/state"
	"github.com/Alexnex31/Norite/daemon/internal/updater"
	"github.com/Alexnex31/Norite/daemon/internal/voiceworker"
	"github.com/Alexnex31/Norite/daemon/ipc"
	"github.com/Alexnex31/Norite/daemon/logfile"
	"github.com/Alexnex31/Norite/daemon/termsafe"
)

// Options configures a daemon run.
type Options struct {
	// StateDir overrides where the lock and log live. Empty means the per-user default (paths.StateDir).
	// Tests set it; nothing in production does.
	StateDir string

	// LogFile overrides the rotating log's path. Empty means logfile.Path, the one place `norite logs tail`
	// looks without being told: the state directory, or ~/Library/Logs on macOS. With StateDir given, empty
	// means the log inside that directory on every platform, so a test never writes to a real home.
	//
	// The lock is not affected — it stays in the state directory, which is what makes it a reliable
	// per-user rendezvous point regardless of where logs were pointed.
	LogFile string

	// Updates turns on the updater's schedule: reading the release listing, and installing what it
	// verifies (M24). cmd/daemond sets it. A test leaves it off, so no test asks the network anything;
	// the requests about updating are answered either way.
	Updates bool

	// Version is reported in the startup log, so a support question about behavior can be tied to a build.
	Version string

	// LogLevel filters the structured log. Note the zero value is zerolog.DebugLevel, not Info — callers
	// state the level they want rather than relying on the zero value to be sensible.
	LogLevel zerolog.Level

	// Stderr, when non-nil, receives a copy of every log line in addition to the log file.
	//
	// This is what makes `systemctl --user status norite-daemon` and `launchctl print` show something
	// useful: both capture the process's stderr, and an operator debugging a daemon that will not start
	// reaches for those before they know a log file exists. The file remains the durable, rotated copy.
	Stderr io.Writer

	// Ready, when non-nil, is called once the daemon is fully started and about to begin waiting.
	//
	// A test hook. Without it a test would have to poll for a log line or sleep, and a sleep long enough to
	// be reliable on a loaded CI machine is long enough to make the suite unpleasant.
	Ready func()

	// SkipSession stops the daemon reaching for a stored credential at startup.
	//
	// For the tests that are about lifecycle rather than authentication: without it, every one of them
	// would touch the real machine's keyring on a developer's laptop and hit a D-Bus timeout on a CI box.
	// Nothing in production sets it — a daemon that never establishes a session has no reason to exist.
	SkipSession bool
}

// Run starts the daemon and blocks until ctx is canceled.
//
// Returns nil on a clean, signal-initiated stop — that is the expected way for this process to end, so it
// must not look like a failure to a service manager that would count a non-zero exit as a crash and restart
// it. ErrAlreadyRunning is returned, unwrapped, when another daemon holds this user's lock.
func Run(ctx context.Context, opts Options) error {
	// The run ends when the caller's context does, which is a signal, or when an attached client asks
	// (ipc.PathStop). Both are this one cancellation, so nothing below can tell them apart or needs to.
	// asked is the caller's context: done when a signal asked the daemon to stop, and not when the daemon
	// ended its own run.
	asked := ctx
	ctx, stopRun := context.WithCancel(ctx)
	defer stopRun()

	stateDir := opts.StateDir
	if stateDir == "" {
		resolved, err := paths.StateDir()
		if err != nil {
			return err
		}
		stateDir = resolved
	}

	// The lock comes first, before the log file is opened and before any limit is touched. Two daemons
	// racing to start must not both write startup lines into one log, and the loser must do nothing at all
	// beyond failing — a second process that has already begun changing shared state before discovering it
	// is the second process is exactly what the lock exists to prevent.
	lock, err := acquireInstanceLock(paths.LockFile(stateDir))
	if err != nil {
		return err
	}
	defer func() { _ = lock.release() }()

	logPath := opts.LogFile
	switch {
	case logPath != "":
	case opts.StateDir != "":
		logPath = logfile.In(stateDir)
	default:
		resolved, err := logfile.Path()
		if err != nil {
			return err
		}
		logPath = resolved
	}
	logFile := newLogWriter(logPath)
	defer func() { _ = logFile.Close() }()

	var sink io.Writer = logFile
	if opts.Stderr != nil {
		sink = zerolog.MultiLevelWriter(logFile, opts.Stderr)
	}
	log := newLogger(sink, opts.LogLevel)

	starting := log.Info().
		Int("pid", os.Getpid()).
		Str("version", opts.Version).
		Str("state_dir", stateDir).
		Str("log_file", logPath)
	// Reported, never raised: Go's runtime has already raised the soft limit to the hard one, and a
	// Setrlimit of the daemon's own would be inherited by every child it starts (M23). It is here so that
	// a later "too many open files" has an obvious first thing to look at.
	if limit := openFileLimit(); limit > 0 {
		starting = starting.Uint64("open_file_limit", limit)
	}
	starting.Msg("daemon starting")

	// A fatal crash goes to a file beside the log as well as to stderr, which under Task Scheduler is
	// nowhere and under launchd is a file nothing bounds. A crash never reaches the logger, so without
	// this the log shows a second "daemon starting" and no reason; with it, the start after a crash says
	// so here. A crash file that cannot be opened costs the daemon nothing else.
	previous, release, err := captureCrashes(logfile.CrashPath(logPath))
	if previous != "" {
		// The path is the environment's text, and a log is read in a terminal.
		log.Warn().Str("traceback", termsafe.Text(previous)).Msg("the daemon's previous run crashed")
	}
	if err != nil {
		log.Warn().Str("error", termsafe.Text(err.Error())).Msg("a crash will not be recorded beside the log")
	} else {
		defer release()
	}

	// Before anything else runs, and with the lock held: a version installed by the updater that did not
	// stay up is undone here, and this process then makes way for the one put back (M24). The gateway
	// client does not exist yet, so the instance's version is asked through a pointer filled in below.
	var gateway atomic.Pointer[gatewayclient.Client]
	var signIn atomic.Pointer[*session.Source]
	var local *localRequests
	// stopRequested is that a stop request ended the run (M23), which like a signal means stay stopped.
	var stopRequested atomic.Bool
	// voice is the daemon's voice calls once the session exists (M28), which the updater asks before it
	// restarts anything.
	var voice atomic.Pointer[voiceworker.Voice]
	update := updater.New(updater.Options{
		Version: opts.Version, StateDir: stateDir, Executable: executable(), Program: program(), Log: log.With().Str("subsystem", "update").Logger(),
		Instance: func() (string, bool) {
			version := ""
			if gw := gateway.Load(); gw != nil {
				version = gw.ServerVersion()
			}
			// Signed in, or still finding out: until the session says it is signed out, there may be an
			// instance whose version decides what this daemon may become.
			signedIn := false
			if s := signIn.Load(); s != nil {
				standing, _ := (*s).Status()
				signedIn = standing != session.SignedOut
			}
			return version, signedIn
		},
		Busy: func() bool {
			v := voice.Load()
			return v != nil && v.Busy()
		},
		Restart: stopRun,
		Changed: func() {
			if local != nil {
				if box := local.sink.Load(); box != nil {
					box.Local(ipc.EventUpdate, json.RawMessage("{}"))
				}
			}
		},
	})
	if update.AtStart(previous != "") {
		return ErrRestart
	}

	// The session runs for the daemon's whole life, in its own goroutine, and "ready" does not wait for it.
	// M7 signed in before reporting ready so an attach client would find the session established; that
	// stopped being possible to promise at M19, when signing in became something that can take indefinitely
	// (a keyring that has not unlocked, an instance that is down) and can end at any moment (a revocation, a
	// logout). A client has to handle "not signed in" whenever it attaches, so it may as well at startup.
	var components sync.WaitGroup
	// What the daemon answers itself, when it serves the attach socket at all.
	if opts.SkipSession {
		log.Debug().Msg("session establishment skipped")
	} else {
		// The attach socket opens first, before anything starts, so a daemon that cannot listen stops here
		// with the reason rather than running unreachable: a socket path past the platform's limit, a file
		// that is not a socket where the socket goes, or on Windows a pipe name another process holds. After
		// the lock, which is what makes a socket file already there a stale one. Those are not fixed by
		// starting again, so they are ErrMisconfigured, which the service manager is told not to retry; any
		// other failure — out of descriptors, a full disk — may be, and is an ordinary one.
		listener, err := attach.Listen(stateDir)
		if err != nil {
			log.Error().Err(err).Msg("cannot open the attach socket")
			if errors.Is(err, attach.ErrUnusable) {
				return fmt.Errorf("%w: %w", ErrMisconfigured, err)
			}
			return err
		}

		// Each component's lines carry its name under a key of their own. Not "component", which the log's
		// base already sets to "daemon": zerolog appends a field rather than replacing one, so the line would
		// carry the key twice and a reader would keep whichever its parser happens to prefer.
		part := func(name string) zerolog.Logger { return log.With().Str("subsystem", name).Logger() }
		st := state.New(part("state"), state.DefaultLimits)
		// The requests the daemon answers itself. They are about this machine, so they are served whichever
		// branch below is taken: signed in or not, credential store or none.
		local = newLocal(stateDir, func() { stopRequested.Store(true); stopRun() }, log, part("config"))
		local.update = update

		store, err := credentials.OpenIn(stateDir)
		if err != nil {
			// Still served, so a client is told what is wrong rather than that no daemon is running, which
			// would send somebody to start one that is already up (M20 /code-review).
			log.Error().Err(err).Msg("the credential store could not be opened")
			// With no store there is no sign-in, so the port can be turned off and asked about, and not on.
			local.automation = newAutomation(ctx, stateDir, storeless{}, opts.Version, part("automation"))
			local.voice = noVoice(opts.Version)
			server := attach.New(attach.Options{
				Session: storeless{}, State: st, Relay: storeless{}, Version: opts.Version, Log: part("attach"),
				Local: local,
			})
			local.bind(server)
			components.Go(func() { server.Serve(ctx, listener) })
			components.Go(func() { watchConfig(ctx, server, part("config")) })
		} else {
			// The store's own account of anything it could not finish — a credential left in a backend this
			// process cannot reach, most likely. Nobody is watching a daemon's terminal, so it goes to the
			// log at a level that gets read.
			store.Notify = func(msg string) { log.Warn().Msg(msg) }
			src := session.New(session.Options{Store: store, Log: part("session")})
			signIn.Store(&src)
			components.Go(func() { src.Run(ctx) })
			components.Go(func() {
				// Without it the daemon still works, as it did before M19 had it: a logout is noticed at the
				// next renewal and a login at the next restart.
				if err := src.Watch(ctx); err != nil {
					log.Warn().Err(err).Msg("cannot watch the credential store; a logout or login will be " +
						"noticed late — at the next renewal, or the next restart")
				}
			})

			// The gateway connection, which waits on the session for a credential: a daemon nobody has
			// signed in to holds no connection and makes no attempts. What it carries goes to the attach
			// server, which keeps the state and fans each event out to the clients watching.
			// The port for scripts is given the session's status and nothing else of it: which instance,
			// never the credential.
			local.automation = newAutomation(ctx, stateDir, src, opts.Version, part("automation"))
			server := attach.New(attach.Options{
				Session: src, State: st, Version: opts.Version, Log: part("attach"),
				Relay: relay.New(relay.Options{Credentials: src, Version: opts.Version, Log: part("relay")}),
				Local: local,
			})
			local.bind(server)
			// Voice calls, each a worker of its own (M28). Signed in or not, the requests are answered; a
			// join needs a sign-in, and a connection to the instance, which op 4 travels on (M33).
			voiceGateway := &voiceworker.Gateway{Instance: func() string {
				_, account := src.Status()
				return account.InstanceURL
			}}
			signaler, unavailable := voiceworker.DefaultSignaler(voiceGateway)
			calls := voiceworker.NewVoice(voiceworker.VoiceOptions{
				Program: voiceworker.ProgramBeside(executable()), Version: opts.Version,
				Signaler: signaler, Unavailable: unavailable, Account: signedInAccount(src),
				Log:     part("voice"),
				Changed: func(ipc.VoiceStatus) { server.Local(ipc.EventVoice, json.RawMessage("{}")) },
				// Push-to-talk's key, registered while a call by push-to-talk lasts (M35).
				Hotkey: hotkey.Default(),
				// The call to join again after a restart (M36), in state.json.
				Breadcrumbs: breadcrumbs{stateDir: stateDir},
			})
			voice.Store(calls)
			local.voice = calls
			gw := gatewayclient.New(gatewayclient.Options{
				Credentials: src, Sink: server, Version: opts.Version,
				Log: part("gateway"), OnVersionRefused: update.Nudge, Voice: voiceGateway.Deliver,
				NewSession: voiceGateway.SessionLost,
				Resumed:    voiceGateway.Resumed,
				Online:     calls.Online,
				// What the instance runs (M37): the socket's Ready says it, and a call is refused locally
				// while the instance says it runs no voice server.
				Hello: func(generation uint64, features []string) {
					server.Hello(generation, features)
					calls.Instance(features, src.Ended(generation))
				},
			})
			// Before anything runs: the voice signaler reads it from the join's goroutine.
			voiceGateway.Link = gw
			gateway.Store(gw)
			// A call ends with the daemon, before the log and the lock are let go; its worker is reaped, and
			// would go by itself anyway once its pipe closed.
			components.Go(func() {
				<-ctx.Done()
				calls.Close()
			})
			// The call the previous run was in and did not leave, joined again once its sign-in is read and the
			// instance is reachable (M36). Before the gateway runs, so its first live session finds it waiting.
			resumeCall(stateDir, calls, part("voice"))
			components.Go(func() { gw.Run(ctx) })
			components.Go(func() { server.Serve(ctx, listener) })
			components.Go(func() { watchConfig(ctx, server, part("config")) })
		}
	}

	if local != nil && local.automation != nil {
		// After the lock and before ready: whatever a killed daemon left is removed, and the port opens if
		// its user turned it on. It closes with everything else.
		local.automation.start()
		components.Go(func() {
			<-ctx.Done()
			local.automation.stop()
		})
	}

	if opts.Updates {
		components.Go(func() { update.Run(ctx) })
	}

	log.Info().Msg("daemon ready")
	if opts.Ready != nil {
		opts.Ready()
	}

	<-ctx.Done()

	// Shutdown is the reverse of startup. Each component stops on the same cancellation and is waited for
	// here, before the log and the lock are released: a session mid-write to the credential store must
	// finish before a second daemon can take the lock and read it.
	log.Info().Msg("daemon stopping")
	components.Wait()
	// Everything that writes has stopped and the lock is still held: the one moment the programs on disk
	// can be replaced. A run that ended to install a release ends by asking to be replaced.
	if update.Finish(func() bool { return asked.Err() != nil || stopRequested.Load() }) {
		log.Info().Msg("daemon stopped, to start again as the version now installed")
		return ErrRestart
	}
	log.Info().Msg("daemon stopped")
	return nil
}

// ErrRestart is a run that ended so that the program now on disk can take its place: a release was
// installed, or one that did not stay up was undone (M24). cmd/daemond replaces the process on Unix, and
// on Windows starts the installed version as a process of its own and exits 0.
var ErrRestart = errors.New("the daemon must start again as the version now installed")

// program is the path this program was started by, not resolved: the one cmd/daemond starts again when the
// run ends to restart, asked here before anything could replace it.
func program() string {
	path, err := os.Executable()
	if err != nil {
		return ""
	}
	return path
}

// executable is this daemon's own path with links resolved, or "" when it cannot be found. Asked at the
// start of a run, before anything is renamed over it.
func executable() string {
	path, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	return path
}

// ErrMisconfigured is a daemon that cannot run as configured, where starting it again changes nothing: the
// attach socket cannot be opened. cmd/daemond exits 4 for it, and the systemd unit is told not to retry 4
// (RestartPreventExitStatus), so a misconfiguration is one error in the log rather than one every five
// seconds for ever (M20 /code-review).
var ErrMisconfigured = errors.New("the daemon cannot run as configured")

// storeless stands in for the session and the relay when the credential store cannot be opened: the socket
// is served, and every client is told why nothing works.
type storeless struct{}

func (storeless) Status() (session.Standing, session.Account) {
	return session.SignedOut, session.Account{}
}

func (storeless) Do(context.Context, ipc.Request) ipc.Response {
	return ipc.Response{Error: &ipc.RelayError{Code: ipc.RelayNotSignedIn,
		Message: "the daemon could not open its credential store; its log says why"}}
}
