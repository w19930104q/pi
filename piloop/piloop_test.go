// Copyright 2025 Jacek Olszak
// This code is licensed under MIT license (see LICENSE for details)

package piloop_test

import (
	"testing"

	"github.com/elgopher/pi/pievent"
	"github.com/elgopher/pi/piloop"
	"github.com/stretchr/testify/assert"
)

func TestStop(t *testing.T) {
	stopEvents := 0
	piloop.Target().Subscribe(piloop.EventStop, func(piloop.Event, pievent.Handler) {
		stopEvents++
	})

	piloop.Stop()
	piloop.Stop()

	assert.Equal(t, 1, stopEvents)
}
