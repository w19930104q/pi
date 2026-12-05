// Copyright 2025 Jacek Olszak
// This code is licensed under MIT license (see LICENSE for details)

package audio //nolint:testpackage // White-box tests exercise the player's internal timing state.

import (
	"encoding/binary"
	"testing"

	"github.com/elgopher/pi/piaudio"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func readMuteRegressionFrames(t *testing.T, p *player, frames int) []byte {
	t.Helper()

	out := make([]byte, frames*4)
	n, err := p.Read(out)
	require.NoError(t, err)
	require.Equal(t, len(out), n)

	return out
}

func decodeMuteRegressionStereoFrame(out []byte, frame int) (left, right int16) {
	return int16(binary.LittleEndian.Uint16(out[frame*4:])),
		int16(binary.LittleEndian.Uint16(out[frame*4+2:]))
}

func muteRegressionInt16PCM(value int8) int16 {
	return int16(int32(value) * 256)
}

func TestMuteRegression_ChannelAdvancesWhileSilent(t *testing.T) {
	const mutedSeconds = 2
	frames := mutedSeconds * CtxSampleRate
	data := make([]int8, frames+1)
	for i := range data {
		data[i] = int8(i%127 - 64)
	}

	c := channel{
		active:     true,
		sampleData: data,
		sampleRate: CtxSampleRate,
		pitch:      1,
		volume:     0,
		loop: loop{
			start:    0,
			stop:     len(data) - 1,
			loopType: piaudio.LoopNone,
		},
	}

	for i := 0; i < frames; i++ {
		sample, ok := c.nextSample()
		require.True(t, ok, "muted channel must remain active while its position advances")
		assert.InDelta(t, 0.0, sample, 1e-12, "muted sample must be silent")
	}

	assert.InDelta(t, float64(frames), c.position, 1e-9)
	assert.True(t, c.active)
}

func TestMuteRegression_PlayerResumesAtContinuedPosition(t *testing.T) {
	const preMuteFrames = 1_000
	const muteFrames = 2 * CtxSampleRate

	sampleData := make([]int8, 3*CtxSampleRate)
	for i := range sampleData {
		sampleData[i] = int8(i%100 - 50)
	}
	sample := piaudio.NewSample(sampleData, CtxSampleRate)

	p := newPlayer()
	p.LoadSample(sample)
	p.SendCommands([]command{
		{kind: cmdKindSetSample, ch: piaudio.Chan1, sample: sample, time: 0},
		{
			kind: cmdKindSetLoop, ch: piaudio.Chan1, time: 0,
			loop: loop{start: 0, stop: len(sampleData) - 1, loopType: piaudio.LoopForward},
		},
		{kind: cmdKindSetPitch, ch: piaudio.Chan1, pitch: 1, time: 0},
		{kind: cmdKindSetVolume, ch: piaudio.Chan1, vol: 1, time: 0},
	})

	readMuteRegressionFrames(t, p, preMuteFrames)

	p.mutex.Lock()
	posBeforeMute := p.channels[0].position
	p.mutex.Unlock()
	assert.InDelta(t, float64(preMuteFrames), posBeforeMute, 1e-9)

	muteTime := p.CurrentTime()
	p.SendCommands([]command{
		{kind: cmdKindSetVolume, ch: piaudio.Chan1, vol: 0, time: muteTime},
	})

	muted := readMuteRegressionFrames(t, p, muteFrames)
	for frame := 0; frame < muteFrames; frame++ {
		left, right := decodeMuteRegressionStereoFrame(muted, frame)
		assert.Equal(t, int16(0), left, "muted left frame %d", frame)
		assert.Equal(t, int16(0), right, "unused right output frame %d", frame)
	}

	p.mutex.Lock()
	posAfterMute := p.channels[0].position
	activeAfterMute := p.channels[0].active
	p.mutex.Unlock()
	assert.True(t, activeAfterMute)
	assert.InDelta(t, float64(preMuteFrames+muteFrames), posAfterMute, 1e-9)

	restoreTime := p.CurrentTime()
	p.SendCommands([]command{
		{kind: cmdKindSetVolume, ch: piaudio.Chan1, vol: 1, time: restoreTime},
	})

	restored := readMuteRegressionFrames(t, p, 1)
	left, right := decodeMuteRegressionStereoFrame(restored, 0)
	expectedSample := sampleData[int(posAfterMute)]
	assert.Equal(t, muteRegressionInt16PCM(expectedSample), left)
	assert.Equal(t, int16(0), right)

	p.mutex.Lock()
	posAfterRestore := p.channels[0].position
	p.mutex.Unlock()
	assert.InDelta(t, posAfterMute+1, posAfterRestore, 1e-9)
}

func TestMuteRegression_LoopWrapsWhileSilent(t *testing.T) {
	data := []int8{10, 20, 30, 40, 50}
	c := channel{
		active:     true,
		sampleData: data,
		sampleRate: CtxSampleRate,
		pitch:      1,
		volume:     0,
		loop: loop{
			start:    0,
			stop:     len(data) - 1,
			loopType: piaudio.LoopForward,
		},
	}

	for i := 0; i < 2*len(data); i++ {
		_, ok := c.nextSample()
		require.True(t, ok)
	}

	assert.True(t, c.active)
	assert.Less(t, c.position, float64(c.loop.stop))
}

func TestMuteRegression_NonLoopEndsWhileSilent(t *testing.T) {
	data := []int8{10, 20, 30, 40, 50}
	c := channel{
		active:     true,
		sampleData: data,
		sampleRate: CtxSampleRate,
		pitch:      1,
		volume:     0,
		loop: loop{
			start:    0,
			stop:     len(data) - 1,
			loopType: piaudio.LoopNone,
		},
	}

	ended := false
	for i := 0; i < 2*len(data); i++ {
		_, ok := c.nextSample()
		if !ok {
			ended = true
			break
		}
	}

	assert.True(t, ended)
	assert.False(t, c.active)
}

func TestMuteRegression_StereoMixRouting(t *testing.T) {
	p := newPlayer()
	p.channels[0] = channel{
		active: true, sampleData: []int8{10}, sampleRate: CtxSampleRate, volume: 0,
		loop: loop{stop: 1},
	}
	p.channels[1] = channel{
		active: true, sampleData: []int8{20}, sampleRate: CtxSampleRate, volume: 1,
		loop: loop{stop: 1},
	}
	p.channels[2] = channel{
		active: true, sampleData: []int8{30}, sampleRate: CtxSampleRate, volume: 1,
		loop: loop{stop: 1},
	}
	p.channels[3] = channel{
		active: true, sampleData: []int8{40}, sampleRate: CtxSampleRate, volume: 1,
		loop: loop{stop: 1},
	}

	out := make([]byte, 4)
	p.read(out)

	left, right := decodeMuteRegressionStereoFrame(out, 0)
	assert.Equal(t, muteRegressionInt16PCM(40), left, "channels 0 and 3 are mixed into the left output")
	assert.Equal(t, muteRegressionInt16PCM(50), right, "channels 1 and 2 are mixed into the right output")
}

func TestMuteRegression_DelayedVolumeCommands(t *testing.T) {
	p := newPlayer()
	data := make([]int8, 2_000)
	for i := range data {
		data[i] = 100
	}
	sample := piaudio.NewSample(data, CtxSampleRate)
	p.LoadSample(sample)

	p.SendCommands([]command{
		{kind: cmdKindSetSample, ch: piaudio.Chan1, sample: sample, time: 0},
		{kind: cmdKindSetVolume, ch: piaudio.Chan1, vol: 1, time: 0},
		{kind: cmdKindSetVolume, ch: piaudio.Chan1, vol: 0, time: float64(480) / CtxSampleRate},
		{kind: cmdKindSetVolume, ch: piaudio.Chan1, vol: 0.5, time: float64(1_440) / CtxSampleRate},
	})

	readMuteRegressionFrames(t, p, 600)
	p.mutex.Lock()
	assert.InDelta(t, 0.0, p.channels[0].volume, 1e-12)
	p.mutex.Unlock()

	readMuteRegressionFrames(t, p, 900)
	p.mutex.Lock()
	assert.InDelta(t, 0.5, p.channels[0].volume, 1e-12)
	p.mutex.Unlock()
}
