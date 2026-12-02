// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"strings"
	"testing"
)

// A user id is the instance's text for one: never zero, never a leading zero, never past a signed 64 bits,
// since a local mute is kept and compared as that text (M34's manual pass) and the voice server refuses an
// id past what a snowflake holds (M34's /code-review).
func TestAUserIDIsTheInstancesText(t *testing.T) {
	for s, want := range map[string]bool{
		"7": true, "381432364246499328": true, "9223372036854775807": true,
		"0": false, "00": false, "07": false, "": false, "9223372036854775808": false,
		"18446744073709551615": false,
		"-7":                   false, "+7": false, "7 ": false, "seven": false,
	} {
		if got := IsUserID(s); got != want {
			t.Errorf("IsUserID(%q) = %t, want %t", s, got, want)
		}
	}
}

// A channel id is the instance's text for one too: the instance answers a join with that text, and the
// join is matched to its answer by it, so 0123 was joined as channel 123 and its answer refused (Phase E's
// /code-review). A join's path and the breadcrumb are both held to it.
func TestAChannelIDIsTheInstancesText(t *testing.T) {
	for s, want := range map[string]bool{
		"7": true, "381432364246499328": true, "9223372036854775807": true,
		"0": false, "0123": false, "": false, "9223372036854775808": false, "+7": false, "seven": false,
	} {
		if got := IsChannelID(s); got != want {
			t.Errorf("IsChannelID(%q) = %t, want %t", s, got, want)
		}
		if _, got := VoiceJoinChannel(PathVoiceJoin(s)); got != want {
			t.Errorf("VoiceJoinChannel(%q) = %t, want %t", PathVoiceJoin(s), got, want)
		}
	}
}

// A push-to-talk key is written one way, whatever way it was typed, and a key that cannot be registered on
// any OS, or that typing would hold, is refused with the default named (M35).
func TestAPushToTalkKeyIsWrittenOneWay(t *testing.T) {
	for in, want := range map[string]string{
		"ctrl+shift+space": "ctrl+shift+space",
		"Shift+Ctrl+Space": "ctrl+shift+space",
		"super+alt+p":      "alt+super+p",
		"ctrl+7":           "ctrl+7",
		"f13":              "f13",
		"shift+F24":        "shift+f24",
		"alt+f1":           "alt+f1",
	} {
		got, err := CanonicalKey(in)
		if err != nil || got != want {
			t.Errorf("%q: %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{
		"", "space", "shift+a", "a", "ctrl+", "+ctrl+a", "ctrl+ctrl+a", "ctrl+hyper+a", "ctrl+f0", "ctrl+f25",
		"ctrl+f01", "ctrl+enter", "ctrl+a+b", "ctrl+é", strings.Repeat("ctrl+", 20) + "a",
	} {
		if got, err := CanonicalKey(in); err == nil || !strings.Contains(err.Error(), DefaultPushToTalkKey) {
			t.Errorf("%q: %q, %v; want refused, naming the default", in, got, err)
		}
	}
}

// A streams path is a number of people as PathVoiceStreams writes it, 0 to everybody else in a full room
// (M36a): 19 is one, 20 and 07 are not.
func TestAStreamsPathIsANumberOfPeople(t *testing.T) {
	for n := 0; n <= MaxStreams; n++ {
		if got, ok := VoiceStreams(PathVoiceStreams(n)); !ok || got != n {
			t.Fatalf("%d read as %d, %v", n, got, ok)
		}
	}
	for _, p := range []string{"20", "07", "+7", "-1", "", "1 ", "x"} {
		if _, ok := VoiceStreams(pathVoiceStreams + p); ok {
			t.Fatalf("%q read as a number of people", p)
		}
	}
	if MaxStreams != 19 {
		t.Fatalf("MaxStreams is %d", MaxStreams)
	}
}
