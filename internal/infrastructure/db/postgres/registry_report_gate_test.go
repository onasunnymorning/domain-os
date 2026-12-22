package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The gate is what spaces the requests of several workers: a second
// holder, on any connection, waits until the first gives it back.
func TestRegistryReportFetchGate(t *testing.T) {
	ctx := context.Background()
	first, second := NewRegistryReportFetchGate(getTestDB()), NewRegistryReportFetchGate(getTestDB())

	release, err := first.Acquire(ctx)
	require.NoError(t, err)

	// While it is held, nobody else gets it: a caller who gives up gets an
	// error and not the gate.
	short, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	_, err = second.Acquire(short)
	cancel()
	require.Error(t, err)

	got := make(chan func(), 1)
	go func() {
		r, err := second.Acquire(ctx)
		assert.NoError(t, err)
		got <- r
	}()
	select {
	case <-got:
		t.Fatal("the gate was taken twice")
	case <-time.After(200 * time.Millisecond):
	}

	release()
	select {
	case r := <-got:
		r()
	case <-time.After(10 * time.Second):
		t.Fatal("the gate was not handed on when it was given back")
	}

	// Given back, it can be had again at once.
	again, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	release, err = first.Acquire(again)
	require.NoError(t, err)
	release()
}
