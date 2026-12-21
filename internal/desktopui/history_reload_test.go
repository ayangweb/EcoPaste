package desktopui

import "testing"

func TestUpdateReloadQueueCoalescesBurst(t *testing.T) {
	var queue updateReloadQueue
	var pending []func()
	runs := 0
	post := func(fn func()) { pending = append(pending, fn) }
	run := func() { runs++ }

	for range 5 {
		queue.request(post, run)
	}
	if len(pending) != 1 {
		t.Fatalf("posted reloads = %d, want 1", len(pending))
	}
	posted := pending[0]
	pending = nil
	posted()
	if runs != 1 {
		t.Fatalf("reloads = %d, want 1", runs)
	}

	queue.request(post, run)
	if len(pending) != 1 {
		t.Fatalf("reload not scheduled after run: %d posted", len(pending))
	}
}

func TestUpdateReloadQueueSchedulesReloadDuringRun(t *testing.T) {
	var queue updateReloadQueue
	var pending []func()
	nested := 0
	post := func(fn func()) { pending = append(pending, fn) }
	queue.request(post, func() {
		queue.request(post, func() { nested++ })
	})
	if len(pending) != 1 {
		t.Fatalf("posted reloads = %d, want 1", len(pending))
	}
	first := pending[0]
	pending = nil
	first()
	if len(pending) != 1 {
		t.Fatalf("reload during run not scheduled: %d posted", len(pending))
	}
	pending[0]()
	if nested != 1 {
		t.Fatalf("nested reloads = %d, want 1", nested)
	}
}
