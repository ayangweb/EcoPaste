package clipboard

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// Watcher polls the pasteboard's change counter and reports new
// snapshots. Starting it never captures what was already on the
// pasteboard.
type Watcher struct {
	Source   Source
	Interval time.Duration
	Capture  func(ctx context.Context, payload Payload, source SourceApp)
	Guard    *Guard

	mu           sync.Mutex
	last         int
	paused       atomic.Bool
	pauseOnce    sync.Once
	pauseChanges chan struct{}
}

func (w *Watcher) Paused() bool { return w.paused.Load() }

// SetPaused wakes the watcher so pausing also stops its polling timer.
func (w *Watcher) SetPaused(paused bool) {
	changes := w.pauseNotifications()
	if w.paused.Swap(paused) == paused {
		return
	}
	select {
	case changes <- struct{}{}:
	default:
	}
}

func (w *Watcher) pauseNotifications() chan struct{} {
	w.pauseOnce.Do(func() { w.pauseChanges = make(chan struct{}, 1) })
	return w.pauseChanges
}

// Start records the current pasteboard counter as the baseline and runs the
// watcher in a new goroutine, returning a channel closed when watching stops.
// The baseline is captured before Start returns so changes made immediately
// afterwards are not lost.
func (w *Watcher) Start(ctx context.Context) <-chan struct{} {
	w.recordBaseline()
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.watch(ctx)
	}()
	return done
}

// Run watches until ctx ends.
func (w *Watcher) Run(ctx context.Context) {
	w.recordBaseline()
	w.watch(ctx)
}

func (w *Watcher) recordBaseline() {
	w.mu.Lock()
	w.last = w.Source.ChangeCount()
	w.mu.Unlock()
}

func (w *Watcher) watch(ctx context.Context) {
	interval := w.Interval
	if interval <= 0 {
		interval = 120 * time.Millisecond
	}
	changes := w.pauseNotifications()
	var ticker *time.Ticker
	var ticks <-chan time.Time
	stop := func() {
		if ticker != nil {
			ticker.Stop()
			ticker, ticks = nil, nil
		}
	}
	defer stop()
	configure := func() {
		if w.Paused() {
			stop()
		} else if ticker == nil {
			ticker = time.NewTicker(interval)
			ticks = ticker.C
		}
	}
	configure()
	for {
		select {
		case <-ctx.Done():
			return
		case <-changes:
			configure()
		case <-ticks:
			_, _ = w.Poll(ctx)
		}
	}
}

// Poll reads the pasteboard when its change counter moved past the last
// snapshot.
func (w *Watcher) Poll(ctx context.Context) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if w.Paused() {
		return false, nil
	}
	var payload Payload
	var source SourceApp
	readSnapshot := false
	read := func(isSelfWrite func(int) bool) error {
		for attempt := 0; attempt < 3; attempt++ {
			count := w.Source.ChangeCount()
			if count == w.last {
				return nil
			}
			if isSelfWrite(count) {
				w.last = count
				return nil
			}
			var err error
			payload, source, err = w.Source.Read()
			if err != nil {
				return err
			}
			after := w.Source.ChangeCount()
			if after != count {
				continue
			}
			w.last = after
			readSnapshot = true
			return nil
		}
		return nil
	}
	var err error
	if w.Guard != nil {
		err = w.Guard.Synchronize(read)
	} else {
		err = read(func(int) bool { return false })
	}
	if err != nil {
		return false, err
	}
	if !readSnapshot {
		return false, nil
	}
	if w.Capture != nil {
		w.Capture(ctx, payload, source)
	}
	return true, nil
}
