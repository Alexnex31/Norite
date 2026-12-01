// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package voiceworker

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/Alexnex31/Norite/daemon/ipc"
	"github.com/Alexnex31/Norite/daemon/statefile"
)

// instanceVoice is rejoinVoice with the sign-in's Ended in the test's hands, which what the instance says
// is kept for, and a count of the workers started.
func instanceVoice(t *testing.T, srv Signaler, kept *crumbs) (*Voice, chan struct{}, *atomic.Int32) {
	t.Helper()
	o := standinOptions(t, "good", nil)
	ended := make(chan struct{})
	v := NewVoice(VoiceOptions{Program: o.Program, Version: o.Version, Signaler: srv, Env: o.Env,
		Breadcrumbs: kept, Log: zerolog.Nop(),
		Account: func() (SignIn, error) {
			return SignIn{Account: "42", Ended: ended, Instance: testInstance}, nil
		}})
	var started atomic.Int32
	v.started = func() { started.Add(1) }
	t.Cleanup(v.Close)
	return v, ended, &started
}

// What the instance said of voice is in the status (M37's D5), and while it said it runs none a join is
// refused by the daemon in op 4's words, before any worker starts or the instance is asked (D8). It holds
// for the sign-in it was said under alone.
func TestAJoinIsRefusedBeforeAWorkerWhileTheInstanceRunsNoVoice(t *testing.T) {
	rejoinFast(t)
	srv := &rejoinServer{}
	v, ended, started := instanceVoice(t, srv, &crumbs{})

	st := v.Status()
	require.Equal(t, ipc.VoiceInstanceUnknown, st.InstanceVoice)
	require.True(t, st.Available, "nothing heard yet is joined as on (D7)")

	v.Instance([]string{}, ended)
	st = v.Status()
	require.Equal(t, ipc.VoiceInstanceOff, st.InstanceVoice)
	require.False(t, st.Available)
	require.Equal(t, "the instance runs no voice server", st.Unavailable)

	_, err := v.Join(context.Background(), "1001", ipc.VoiceAllOn())
	var refused *Refusal
	require.ErrorAs(t, err, &refused)
	require.Equal(t, &Refusal{Msg: "the instance runs no voice server", Final: true}, refused)
	require.Zero(t, started.Load(), "a worker started for a call that cannot exist")
	require.Empty(t, srv.seen(), "the instance was asked")
	require.False(t, v.Busy())

	// Another sign-in's HELLO says nothing of this one's.
	other := make(chan struct{})
	v.Instance([]string{}, other)
	require.Equal(t, ipc.VoiceInstanceOff, v.Status().InstanceVoice)
	_, err = v.Join(context.Background(), "1001", ipc.VoiceAllOn())
	require.NoError(t, err, "a HELLO for another sign-in refused this one's join")
	require.Equal(t, int32(1), started.Load())
	v.Leave()

	v.Instance([]string{ipc.FeatureVoice}, ended)
	st = v.Status()
	require.Equal(t, ipc.VoiceInstanceOn, st.InstanceVoice)
	require.True(t, st.Available)
	_, err = v.Join(context.Background(), "1001", ipc.VoiceAllOn())
	require.NoError(t, err)
	v.Leave()

	v.Instance(nil, ended)
	require.Equal(t, ipc.VoiceInstanceUnknown, v.Status().InstanceVoice, "a server older than M37 said nothing")
	v.Instance([]string{}, ended)
	close(ended)
	require.Equal(t, ipc.VoiceInstanceUnknown, v.Status().InstanceVoice, "the sign-in it was said under ended")
}

// A call waiting to be joined again is given up as soon as the instance says it came back without voice,
// spending no attempt (M37's D9): the instance said the call cannot exist.
func TestARejoinIsGivenUpWhenTheInstanceComesBackWithoutVoice(t *testing.T) {
	rejoinFast(t)
	rejoinBackoff = []time.Duration{time.Hour}
	srv, kept := &rejoinServer{}, &crumbs{}
	v, ended, _ := instanceVoice(t, srv, kept)
	_, err := v.Join(context.Background(), "1001", ipc.VoiceAllOn())
	require.NoError(t, err)

	srv.setConnected(false)
	srv.lose()
	waitState(t, v, func(st ipc.VoiceStatus) bool { return st.State == ipc.VoiceJoining && st.Rejoin != nil },
		"the lost call is not waiting to be joined again")

	v.Instance([]string{}, ended)
	st := waitState(t, v, func(st ipc.VoiceStatus) bool { return st.State == ipc.VoiceIdle },
		"the rejoin was not given up")
	require.Equal(t, "the instance runs no voice server", st.Reason)
	require.Equal(t, &ipc.VoiceRejoin{Cause: ipc.VoiceRejoinSessionLost}, st.Rejoin, "an attempt was spent")
	require.Len(t, srv.seen(), 1, "a join was made after the instance said it runs no voice server")
	require.False(t, v.Busy())
	last, _ := kept.last()
	require.Nil(t, last, "the breadcrumb outlived the rejoin")
}

// A rejoin begun after the instance said it runs no voice server, a daemon started again finding its
// previous run's call, gives up at its first try, with no attempt counted on disk.
func TestARejoinBegunWhileTheInstanceRunsNoVoiceIsGivenUp(t *testing.T) {
	rejoinFast(t)
	srv, kept := &rejoinServer{}, &crumbs{}
	v, ended, started := instanceVoice(t, srv, kept)
	v.Instance([]string{}, ended)

	v.Resume(&statefile.VoiceCall{Instance: testInstance, Account: "42", Channel: "1001", Alive: wallNow(),
		Processing: ipc.VoiceAllOn(), Input: ipc.DefaultVoiceInput(), LocalMutes: []string{}})
	st := waitState(t, v, func(st ipc.VoiceStatus) bool { return st.State == ipc.VoiceIdle },
		"the rejoin was not given up")
	require.Equal(t, "the instance runs no voice server", st.Reason)
	require.Zero(t, started.Load())
	require.Empty(t, srv.seen())
	kept.mu.Lock()
	defer kept.mu.Unlock()
	for _, c := range kept.saved {
		require.True(t, c == nil || c.Attempts == 0, "an attempt was counted on disk")
	}
}
