package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/nsgo-dev/nsgo/core"
)

type recordedNotice struct {
	mu        sync.Mutex
	shown     macos.Notice
	updates   []macos.Notice
	dismissed bool
}

func (n *recordedNotice) Update(notice macos.Notice) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.updates = append(n.updates, notice)
}

func (n *recordedNotice) Dismiss() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.dismissed = true
}

func (n *recordedNotice) state() (macos.Notice, []macos.Notice, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.shown, append([]macos.Notice(nil), n.updates...), n.dismissed
}

func recordProgressNotices(t *testing.T) *[]*recordedNotice {
	t.Helper()
	original := showProgressNotice
	var (
		mu      sync.Mutex
		notices []*recordedNotice
	)
	showProgressNotice = func(notice macos.Notice) progressNotice {
		recorded := &recordedNotice{shown: notice}
		mu.Lock()
		defer mu.Unlock()
		notices = append(notices, recorded)
		return recorded
	}
	t.Cleanup(func() { showProgressNotice = original })
	return &notices
}

func postedScope(t *testing.T) (*core.Scope, <-chan func()) {
	t.Helper()
	posts := make(chan func(), 1)
	app := core.NewRoot(core.RootOptions{Post: func(fn func()) { posts <- fn }})
	t.Cleanup(app.Dispose)
	return app, posts
}

func TestProgressReportsSuccessOnTheGraph(t *testing.T) {
	app, posts := postedScope(t)
	notices := recordProgressNotices(t)
	finished := make(chan struct{})
	runProgress(app, context.Background(), progressTask[int]{
		NoticeID: "progress-test",
		Loading:  i18n.NoticeLoading,
		Failure:  i18n.NoticeOperationFailed,
		Action:   "test",
		Module:   "app.test",
		Work: func(context.Context) (int, error) {
			return 7, nil
		},
		Finish: func(notice progressNotice, result int) {
			if result != 7 {
				t.Errorf("result = %d", result)
				return
			}
			notice.Update(macos.Notice{Kind: macos.NoticeSuccess, Title: "done"})
			close(finished)
		},
	})
	select {
	case post := <-posts:
		post()
	case <-time.After(5 * time.Second):
		t.Fatal("progress did not post a completion")
	}
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("finish did not run")
	}
	shown, updates, dismissed := (*notices)[0].state()
	if shown.ID != "progress-test" || shown.Kind != macos.NoticeLoading {
		t.Fatalf("loading notice = %+v", shown)
	}
	if dismissed {
		t.Error("success dismissed the notice instead of replacing it")
	}
	if len(updates) != 1 || updates[0].Kind != macos.NoticeSuccess || updates[0].Title != "done" {
		t.Errorf("updates = %+v", updates)
	}
}

func TestProgressShowsFailureOnTheGraph(t *testing.T) {
	app, posts := postedScope(t)
	notices := recordProgressNotices(t)
	boom := errors.New("boom")
	runProgress(app, context.Background(), progressTask[int]{
		NoticeID: "progress-test",
		Loading:  i18n.NoticeLoading,
		Failure:  i18n.NoticeOperationFailed,
		Action:   "test",
		Module:   "app.test",
		Work: func(context.Context) (int, error) {
			return 0, boom
		},
		Finish: func(progressNotice, int) {
			t.Error("finish ran for a failed task")
		},
	})
	select {
	case post := <-posts:
		post()
	case <-time.After(5 * time.Second):
		t.Fatal("progress did not post a completion")
	}
	_, updates, dismissed := (*notices)[0].state()
	if len(updates) != 1 || updates[0].Kind != macos.NoticeError || updates[0].Message != "boom" {
		t.Errorf("updates = %+v", updates)
	}
	if updates[0].Title != i18n.T(i18n.NoticeOperationFailed) {
		t.Errorf("failure title = %q", updates[0].Title)
	}
	if dismissed {
		t.Error("failure dismissed the notice")
	}
}

func TestProgressDropsCanceledWork(t *testing.T) {
	app, posts := postedScope(t)
	notices := recordProgressNotices(t)
	parent, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	runProgress(app, parent, progressTask[struct{}]{
		NoticeID: "progress-test",
		Loading:  i18n.NoticeLoading,
		Failure:  i18n.NoticeOperationFailed,
		Action:   "test",
		Module:   "app.test",
		Work: func(ctx context.Context) (struct{}, error) {
			close(started)
			<-ctx.Done()
			return struct{}{}, ctx.Err()
		},
		Finish: func(progressNotice, struct{}) {
			t.Error("finish ran for canceled work")
		},
	})
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("work did not start")
	}
	cancel()
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, _, dismissed := (*notices)[0].state()
		if dismissed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("canceled work did not dismiss its notice")
		}
		time.Sleep(time.Millisecond)
	}
	select {
	case <-posts:
		t.Error("canceled work posted a completion")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestProgressSkipsEndedParent(t *testing.T) {
	app, posts := postedScope(t)
	notices := recordProgressNotices(t)
	parent, cancel := context.WithCancel(context.Background())
	cancel()
	runProgress(app, parent, progressTask[struct{}]{
		NoticeID: "progress-test",
		Loading:  i18n.NoticeLoading,
		Failure:  i18n.NoticeOperationFailed,
		Work: func(context.Context) (struct{}, error) {
			t.Error("work ran after the parent ended")
			return struct{}{}, nil
		},
	})
	if len(*notices) != 0 {
		t.Error("ended parent showed a loading notice")
	}
	select {
	case <-posts:
		t.Error("ended parent posted a completion")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestProgressBoundsWorkWithTimeout(t *testing.T) {
	app, posts := postedScope(t)
	recordProgressNotices(t)
	deadlineSeen := make(chan bool, 1)
	runProgress(app, context.Background(), progressTask[struct{}]{
		NoticeID: "progress-test",
		Loading:  i18n.NoticeLoading,
		Failure:  i18n.NoticeOperationFailed,
		Timeout:  time.Minute,
		Work: func(ctx context.Context) (struct{}, error) {
			_, ok := ctx.Deadline()
			deadlineSeen <- ok
			return struct{}{}, errors.New("stop")
		},
		Finish: func(progressNotice, struct{}) {},
	})
	select {
	case ok := <-deadlineSeen:
		if !ok {
			t.Error("bounded task context had no deadline")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("work did not run")
	}
	select {
	case post := <-posts:
		post()
	case <-time.After(5 * time.Second):
		t.Fatal("progress did not post a completion")
	}
}
