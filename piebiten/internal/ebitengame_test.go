// Copyright 2025 Jacek Olszak
// This code is licensed under MIT license (see LICENSE for details)

package internal

import (
	"sync"
	"testing"

	"github.com/elgopher/pi"
	"github.com/elgopher/pi/piebiten/internal/audio"
	"github.com/elgopher/pi/piebiten/internal/input"
	"github.com/elgopher/pi/pievent"
	"github.com/elgopher/pi/piloop"
	"github.com/hajimehoshi/ebiten/v2"
	ebitenaudio "github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEbitenGame_StopInLateUpdate(t *testing.T) {
	game := newTestEbitenGame(t)

	events := make([]piloop.Event, 0)
	stopOnFinalFrame := false
	stopHandler := piloop.Target().Subscribe(piloop.EventStop, func(piloop.Event, pievent.Handler) {
		game.stopped = true
	})
	allEventsHandler := piloop.Target().SubscribeAll(func(event piloop.Event, _ pievent.Handler) {
		if stopOnFinalFrame {
			events = append(events, event)
		}
	})
	debugLateUpdateHandler := piloop.DebugTarget().Subscribe(piloop.EventLateUpdate, func(piloop.Event, pievent.Handler) {
		if stopOnFinalFrame {
			piloop.Target().Publish(piloop.EventStop)
		}
	})
	t.Cleanup(func() {
		piloop.Target().Unsubscribe(stopHandler)
		piloop.Target().Unsubscribe(allEventsHandler)
		piloop.DebugTarget().Unsubscribe(debugLateUpdateHandler)
	})

	for game.ebitenFrame < ebitenTPS-1 {
		require.NoError(t, game.Update())
	}
	stopOnFinalFrame = true
	game.dirty = false
	err := game.Update()

	require.ErrorIs(t, err, ebiten.Termination)
	assert.Equal(t, []piloop.Event{
		piloop.EventUpdate,
		piloop.EventLateUpdate,
		piloop.EventStop,
	}, events)
	assert.Equal(t, pi.TPS()-1, pi.Frame)
	assert.InDelta(t, float64(pi.TPS()-1)/float64(pi.TPS()), pi.Time, 0.000001)
	assert.False(t, game.dirty)
}

func TestEbitenGame_StopWhenPaused(t *testing.T) {
	game := newTestEbitenGame(t)
	game.paused = true

	events := make([]piloop.Event, 0)
	stopOnFinalFrame := false
	stopHandler := piloop.Target().Subscribe(piloop.EventStop, func(piloop.Event, pievent.Handler) {
		game.stopped = true
	})
	allEventsHandler := piloop.Target().SubscribeAll(func(event piloop.Event, _ pievent.Handler) {
		if stopOnFinalFrame {
			events = append(events, event)
		}
	})
	debugLateUpdateHandler := piloop.DebugTarget().Subscribe(piloop.EventLateUpdate, func(piloop.Event, pievent.Handler) {
		if stopOnFinalFrame {
			piloop.Target().Publish(piloop.EventStop)
		}
	})
	t.Cleanup(func() {
		piloop.Target().Unsubscribe(stopHandler)
		piloop.Target().Unsubscribe(allEventsHandler)
		piloop.DebugTarget().Unsubscribe(debugLateUpdateHandler)
	})

	for game.ebitenFrame < ebitenTPS-1 {
		require.NoError(t, game.Update())
	}
	stopOnFinalFrame = true
	game.dirty = false
	err := game.Update()

	require.ErrorIs(t, err, ebiten.Termination)
	assert.Equal(t, []piloop.Event{piloop.EventStop}, events)
	assert.False(t, game.dirty)
}

func TestEbitenGame_StopEventKeepsSubscriberSemantics(t *testing.T) {
	game := newTestEbitenGame(t)
	stopEvents := 0
	stopHandler := piloop.Target().Subscribe(piloop.EventStop, func(piloop.Event, pievent.Handler) {
		stopEvents++
		game.stopped = true
	})
	t.Cleanup(func() {
		piloop.Target().Unsubscribe(stopHandler)
	})

	piloop.Target().Publish(piloop.EventStop)
	piloop.Target().Publish(piloop.EventStop)

	assert.Equal(t, 2, stopEvents)
	require.ErrorIs(t, game.Update(), ebiten.Termination)
}

func TestEbitenGame_StopInUpdate(t *testing.T) {
	game := newTestEbitenGame(t)
	stopOnFinalFrame := false
	pi.Update = func() {
		if stopOnFinalFrame {
			piloop.Target().Publish(piloop.EventStop)
		}
	}

	events := make([]piloop.Event, 0)
	stopHandler := piloop.Target().Subscribe(piloop.EventStop, func(piloop.Event, pievent.Handler) {
		game.stopped = true
	})
	allEventsHandler := piloop.Target().SubscribeAll(func(event piloop.Event, _ pievent.Handler) {
		if stopOnFinalFrame {
			events = append(events, event)
		}
	})
	t.Cleanup(func() {
		piloop.Target().Unsubscribe(stopHandler)
		piloop.Target().Unsubscribe(allEventsHandler)
	})

	for game.ebitenFrame < ebitenTPS-1 {
		require.NoError(t, game.Update())
	}
	stopOnFinalFrame = true
	game.dirty = false
	err := game.Update()

	require.ErrorIs(t, err, ebiten.Termination)
	assert.Equal(t, []piloop.Event{piloop.EventStop}, events)
	assert.False(t, game.dirty)
}

func TestEbitenGame_UpdateAndPause(t *testing.T) {
	t.Run("normal frame keeps update and draw events", func(t *testing.T) {
		game := newTestEbitenGame(t)
		updateCalls, drawCalls := 0, 0
		pi.Update = func() {
			updateCalls++
		}
		pi.Draw = func() {
			drawCalls++
		}

		events := make([]piloop.Event, 0)
		allEventsHandler := piloop.Target().SubscribeAll(func(event piloop.Event, _ pievent.Handler) {
			events = append(events, event)
		})
		t.Cleanup(func() {
			piloop.Target().Unsubscribe(allEventsHandler)
		})

		for game.ebitenFrame < ebitenTPS {
			require.NoError(t, game.Update())
		}

		assert.Equal(t, pi.TPS(), updateCalls)
		assert.Equal(t, pi.TPS(), drawCalls)
		assert.Len(t, events, 1+pi.TPS()*5)
		assert.Equal(t, piloop.EventInit, events[0])
		assert.Equal(t, []piloop.Event{
			piloop.EventFrameStart,
			piloop.EventUpdate,
			piloop.EventLateUpdate,
			piloop.EventDraw,
			piloop.EventLateDraw,
		}, events[len(events)-5:])
		assert.Equal(t, pi.TPS(), pi.Frame)
		assert.InDelta(t, 1.0, pi.Time, 0.000001)
		assert.True(t, game.dirty)
	})

	t.Run("paused frame keeps debug events only", func(t *testing.T) {
		game := newTestEbitenGame(t)
		game.paused = true
		updateCalls, drawCalls := 0, 0
		pi.Update = func() {
			updateCalls++
		}
		pi.Draw = func() {
			drawCalls++
		}

		events := make([]piloop.Event, 0)
		allEventsHandler := piloop.Target().SubscribeAll(func(event piloop.Event, _ pievent.Handler) {
			events = append(events, event)
		})
		debugEvents := make([]piloop.Event, 0)
		debugEventsHandler := piloop.DebugTarget().SubscribeAll(func(event piloop.Event, _ pievent.Handler) {
			debugEvents = append(debugEvents, event)
		})
		t.Cleanup(func() {
			piloop.Target().Unsubscribe(allEventsHandler)
			piloop.DebugTarget().Unsubscribe(debugEventsHandler)
		})

		for game.ebitenFrame < ebitenTPS {
			require.NoError(t, game.Update())
		}

		assert.Zero(t, updateCalls)
		assert.Zero(t, drawCalls)
		assert.Equal(t, []piloop.Event{piloop.EventInit}, events)
		assert.Equal(t, []piloop.Event{
			piloop.EventFrameStart,
			piloop.EventUpdate,
			piloop.EventLateUpdate,
			piloop.EventDraw,
			piloop.EventLateDraw,
		}, debugEvents[len(debugEvents)-5:])
		assert.Len(t, debugEvents, pi.TPS()*5)
		assert.Equal(t, pi.TPS(), pi.Frame)
		assert.InDelta(t, 1.0, pi.Time, 0.000001)
		assert.True(t, game.dirty)
	})
}

func newTestEbitenGame(t *testing.T) *EbitenGame {
	t.Helper()

	oldInit, oldUpdate, oldDraw := pi.Init, pi.Update, pi.Draw
	oldFrame, oldTime := pi.Frame, pi.Time
	t.Cleanup(func() {
		pi.Init, pi.Update, pi.Draw = oldInit, oldUpdate, oldDraw
		pi.Frame, pi.Time = oldFrame, oldTime
	})

	pi.Init, pi.Update, pi.Draw = func() {}, func() {}, func() {}
	pi.Frame, pi.Time = 0, 0

	screen := pi.NewCanvas(1, 1)
	paused, left, top, scale := false, 0.0, 0.0, 1.0
	game := &EbitenGame{
		piScreen:       screen,
		ebitenScreen:   ebiten.NewImage(screen.W(), screen.H()),
		drawScreenOpts: &ebiten.DrawImageOptions{},
		audioBackend:   audio.StartAudioBackend(testAudioContext()),
		inputBackend: &input.Backend{
			Paused:     &paused,
			LeftOffset: &left,
			TopOffset:  &top,
			Scale:      &scale,
		},
	}
	return game
}

var (
	testAudioContextOnce  sync.Once
	testAudioContextValue *ebitenaudio.Context
)

func testAudioContext() *ebitenaudio.Context {
	testAudioContextOnce.Do(func() {
		testAudioContextValue = ebitenaudio.NewContext(audio.CtxSampleRate)
	})
	return testAudioContextValue
}
