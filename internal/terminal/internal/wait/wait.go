package wait

import (
	"context"
	"testing"
	"time"
)

const Guard = time.Minute

func Until(t testing.TB, what string, cond func() bool) {
	t.Helper()
	if !Poll(cond) {
		t.Fatalf("%s never happened (waited %v)", what, Guard)
	}
}

func Poll(cond func() bool) bool {
	deadline := time.Now().Add(Guard)
	pause := time.Millisecond
	for !cond() {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(pause)
		pause = min(2*pause, 20*time.Millisecond)
	}
	return true
}

func For[T any](t testing.TB, what string, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(Guard):
		t.Fatalf("%s never happened (waited %v)", what, Guard)
		var zero T
		return zero
	}
}

func Context(t testing.TB) context.Context {
	ctx, cancel := context.WithTimeout(t.Context(), Guard)
	t.Cleanup(cancel)
	return ctx
}
