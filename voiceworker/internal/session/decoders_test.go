// SPDX-FileCopyrightText: 2026 Alexandre Duffez
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"context"
	"math"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Alexnex31/Norite/voiceworker/internal/audio"
	"github.com/Alexnex31/Norite/voiceworker/internal/jitter"
	"github.com/Alexnex31/Norite/voiceworker/internal/opus"
)

// decoderCount is a codec that counts the decoders it made and those still open.
type decoderCount struct {
	opus.Codec
	made, open atomic.Int64
}

func (c *decoderCount) NewDecoder(ctx context.Context) (opus.Decoder, error) {
	d, err := c.Codec.NewDecoder(ctx)
	if err != nil {
		return nil, err
	}
	c.made.Add(1)
	c.open.Add(1)
	return &countedDecoder{Decoder: d, c: c}, nil
}

type countedDecoder struct {
	opus.Decoder
	c *decoderCount
}

func (d *countedDecoder) Close() error {
	d.c.open.Add(-1)
	return d.Decoder.Close()
}

// A slot's decoder exists while its sender speaks (M36a's D8): none before the first packet, one once it
// plays, closed after idleDecoder frames of silence, and a new one when the sender speaks again. Nineteen
// made up front were 19 MiB before anybody spoke.
func TestASlotsDecoderFollowsItsSender(t *testing.T) {
	ctx := context.Background()
	real, err := opus.New(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = real.Close(ctx) })
	codec := &decoderCount{Codec: real}
	enc, err := real.NewEncoder(ctx, opus.DefaultEncoderOptions())
	require.NoError(t, err)
	pcm := make([]int16, audio.FrameSamples)
	for i := range pcm {
		pcm[i] = int16(8000 * math.Sin(2*math.Pi*440*float64(i)/48000))
	}
	packet := make([]byte, opus.MaxPacket)
	n, err := enc.Encode(pcm, packet)
	require.NoError(t, err)

	sl := &slot{buf: jitter.New(), pcm: make([]int16, 0, opus.MaxDecodeSamples+audio.FrameSamples),
		tmp: make([]int16, opus.MaxDecodeSamples)}
	m := &media{s: &Session{}, codec: codec, stop: make(chan struct{}), base: time.Now(), slots: []*slot{sl}}
	out := make([]int16, audio.FrameSamples)
	var seq uint16
	speak := func(frames int) (heard bool) {
		for range frames {
			sl.buf.Push(7, seq, uint32(seq)*audio.FrameSamples, packet[:n], time.Now())
			seq++
			m.fill(out)
			for _, v := range out {
				heard = heard || v != 0
			}
		}
		return heard
	}

	for range 50 {
		m.fill(out)
	}
	require.Zero(t, codec.made.Load(), "a decoder made for an empty slot")
	require.True(t, speak(25), "the sender was not heard")
	require.Equal(t, int64(1), codec.made.Load())
	require.Equal(t, int64(1), codec.open.Load())

	for range idleDecoder + jitter.MaxDelay + 10 {
		m.fill(out)
	}
	require.Zero(t, codec.open.Load(), "the decoder outlived its sender's silence")
	require.True(t, speak(25), "the sender was not heard after the silence")
	require.Equal(t, int64(2), codec.made.Load())
	require.Equal(t, int64(1), codec.open.Load())
}
