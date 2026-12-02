// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix

package updater

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Alexnex31/Norite/daemon/installreceipt"
)

// packaged makes the world's daemon one a package manager installed: no receipt, a marker beside it.
func packaged(t *testing.T, w *world) {
	t.Helper()
	if err := installreceipt.Remove(w.state); err != nil {
		t.Fatal(err)
	}
	writeMarker(t, filepath.Join(w.bin, MarkerName), "pacman")
}

// packageUpgrade does what a package manager does: a new file renamed over the old one's name.
func packageUpgrade(t *testing.T, w *world, script string) {
	t.Helper()
	next := filepath.Join(w.bin, ".next")
	if err := os.WriteFile(next, []byte(script), 0o755); err != nil { //nolint:gosec // a stand-in program
		t.Fatal(err)
	}
	if err := os.Rename(next, filepath.Join(w.bin, daemonName)); err != nil {
		t.Fatal(err)
	}
}

// watching runs u until the test ends, with the watch looking every few milliseconds.
func watching(t *testing.T, u *Updater) {
	t.Helper()
	was := replacedEvery
	replacedEvery = 5 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { u.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done; replacedEvery = was })
}

func (w *world) restartedWithin(d time.Duration) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if w.restarts.Load() > 0 {
			return true
		}
		time.Sleep(time.Millisecond)
	}
	return false
}

func atProgram(w *world) func(*Options) {
	return func(o *Options) { o.Program = filepath.Join(w.bin, daemonName) }
}

// After `pacman -Syu` the running daemon starts the version installed over it, rather than staying the old
// one until the next login and saying a release is out that is already installed (ADR 0035 §4).
func TestAPackagedDaemonStartsTheVersionInstalledOverIt(t *testing.T) {
	w := newWorld(t)
	packaged(t, w)
	u := w.updater("0.1.0", atProgram(w))
	watching(t, u)

	packageUpgrade(t, w, "#!/bin/sh\necho 0.1.1\n")
	if !w.restartedWithin(5 * time.Second) {
		t.Fatal("the daemon did not end its run for the version installed over it")
	}
	if !u.Finish(func() bool { return false }) {
		t.Error("Finish did not ask for the program on disk to be started")
	}
}

// Asked to stop, it stops, as an update does: the new version starts next time.
func TestAStopWinsOverStartingTheReplacedVersion(t *testing.T) {
	w := newWorld(t)
	packaged(t, w)
	u := w.updater("0.1.0", atProgram(w))
	watching(t, u)
	packageUpgrade(t, w, "#!/bin/sh\necho 0.1.1\n")
	if !w.restartedWithin(5 * time.Second) {
		t.Fatal("no restart")
	}
	if u.Finish(func() bool { return true }) {
		t.Error("a daemon asked to stop was started again")
	}
}

// A reinstall of the same version, and a file that does not run yet, are not restarted for; the second is
// looked at again, and restarted for once it runs.
func TestOnlyAProgramThatRunsAsAnotherVersionIsStarted(t *testing.T) {
	w := newWorld(t)
	packaged(t, w)
	u := w.updater("0.1.0", atProgram(w))
	watching(t, u)

	packageUpgrade(t, w, "#!/bin/sh\necho 0.1.0\n")
	if w.restartedWithin(200 * time.Millisecond) {
		t.Fatal("restarted for a reinstall of the same version")
	}
	packageUpgrade(t, w, "#!/bin/sh\nexit 1\n")
	if w.restartedWithin(200 * time.Millisecond) {
		t.Fatal("restarted for a program that does not run")
	}
	packageUpgrade(t, w, "#!/bin/sh\necho 0.1.2\n")
	if !w.restartedWithin(5 * time.Second) {
		t.Fatal("a program that runs, looked at again, was not started")
	}
}

// Another program under an inode number already seen is still another program. On ext4 two renames apart
// it is the ordinary case, which CI met in the test above: a reinstall noted, then an upgrade given the
// noted file's freed number. Built here without renames, so it does not depend on which number a
// filesystem hands out: the same inode rewritten, with its size and modification time put back.
func TestAnotherProgramUnderAnInodeAlreadySeenIsStarted(t *testing.T) {
	w := newWorld(t)
	packaged(t, w)
	path := filepath.Join(w.bin, daemonName)
	if err := os.WriteFile(path, []byte("#!/bin/sh\necho 0.1.0\n"), 0o755); err != nil { //nolint:gosec // a stand-in program
		t.Fatal(err)
	}
	u := w.updater("0.1.0", atProgram(w))
	seen := u.program
	if _, ok := changedAt(seen); !ok {
		t.Skip("no change time on this system")
	}

	// Past the kernel's coarse clock, so the change time moves.
	time.Sleep(50 * time.Millisecond)
	if err := os.WriteFile(path, []byte("#!/bin/sh\necho 0.1.1\n"), 0o755); err != nil { //nolint:gosec // a stand-in program
		t.Fatal(err)
	}
	if err := os.Chtimes(path, time.Time{}, seen.ModTime()); err != nil {
		t.Fatal(err)
	}
	now, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(seen, now) || !now.ModTime().Equal(seen.ModTime()) || now.Size() != seen.Size() {
		t.Fatal("the fixture is not the same inode, size and modification time it means to be")
	}

	watching(t, u)
	if !w.restartedWithin(5 * time.Second) {
		t.Fatal("a new program under an inode number already seen was not started")
	}
}

// counting is a program that says version and notes each run in the file runs returns the count of.
func counting(t *testing.T, version string) (script string, runs func() int) {
	t.Helper()
	log := filepath.Join(t.TempDir(), "runs")
	return "#!/bin/sh\necho run >>'" + log + "'\necho " + version + "\n", func() int {
		b, err := os.ReadFile(log) //nolint:gosec // the test's own file
		if err != nil {
			return 0
		}
		return strings.Count(string(b), "run\n")
	}
}

// A voice session puts the restart off, as it puts off an update, and nothing is run while it lasts: the
// program was started once a minute through a whole call (Phase E's /code-review).
func TestAVoiceSessionPutsTheRestartOff(t *testing.T) {
	w := newWorld(t)
	packaged(t, w)
	w.busy.Store(true)
	u := w.updater("0.1.0", atProgram(w))
	watching(t, u)

	script, runs := counting(t, "0.1.1")
	packageUpgrade(t, w, script)
	if w.restartedWithin(200 * time.Millisecond) {
		t.Fatal("restarted during a voice session")
	}
	if n := runs(); n != 0 {
		t.Fatalf("the program was run %d times during the voice session", n)
	}
	w.busy.Store(false)
	if !w.restartedWithin(5 * time.Second) {
		t.Fatal("not restarted once the session ended")
	}
}

// A program that runs and says something that is not a version is noted, and not run again every minute
// to say it again.
func TestAProgramThatSaysNoVersionIsRunOnce(t *testing.T) {
	w := newWorld(t)
	packaged(t, w)
	u := w.updater("0.1.0", atProgram(w))
	watching(t, u)

	script, runs := counting(t, "not-a-version")
	packageUpgrade(t, w, script)
	if w.restartedWithin(200 * time.Millisecond) {
		t.Fatal("restarted for a program that says no version")
	}
	if n := runs(); n != 1 {
		t.Fatalf("the program was run %d times, want once", n)
	}
	packageUpgrade(t, w, "#!/bin/sh\necho 0.1.1\n")
	if !w.restartedWithin(5 * time.Second) {
		t.Fatal("the next program installed was not started")
	}
}

// Only a packaged daemon watches: the updater restarts its own install, and a development build or a copy
// run from elsewhere is replaced by somebody who did not ask for it to restart.
func TestOnlyAPackagedDaemonWatchesItsProgram(t *testing.T) {
	for name, setup := range map[string]func(*testing.T, *world){
		"the installer's": func(*testing.T, *world) {},
		"unknown": func(t *testing.T, w *world) {
			if err := installreceipt.Remove(w.state); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			setup(t, w)
			watching(t, w.updater("0.1.0", atProgram(w)))
			packageUpgrade(t, w, "#!/bin/sh\necho 0.1.1\n")
			if w.restartedWithin(200 * time.Millisecond) {
				t.Error("restarted for a program it does not watch")
			}
		})
	}
}
