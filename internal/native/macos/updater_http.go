//go:build darwin

package macos

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"
)

// updaterHTTPReadTimeout bounds how long one request may wait without
// receiving data, matching NSGo's own URLSession clients (imageload's
// HTTPReadTimeout).
const updaterHTTPReadTimeout = 30 * time.Second

// UpdaterHTTP reads one URL for NSGo's updater through NSURLSession: it
// sends header with one GET, does not follow redirects (a 3xx answer comes
// back with its Location header, as core.SetUpdaterHTTP requires), writes a
// 200 or 206 answer's body to body while reporting progress, and returns
// the status and response headers.
//
// NSGo v0.7.0's macOS updater installs its URLSession transport only for
// update packages (apple.EnableHTTPToFile), not the in-memory HTTP client
// the release manifest is read through (imageload.HTTP/HTTPNoRedirect), so
// apps that enable none of NSGo's image or audio services, as EcoPaste does,
// fail every check with "updater: no HTTP client". NSGo v0.7.1 sets both in
// apple.EnableUpdateHTTP; remove this transport once that release is
// required.
func UpdaterHTTP(ctx context.Context, rawURL string, header map[string][]string, body io.Writer, progress func(loaded, total int64)) (int, map[string][]string, error) {
	if err := ctx.Err(); err != nil {
		return 0, nil, err
	}
	session, err := updaterHTTPSession()
	if err != nil {
		return 0, nil, err
	}

	task := &updaterHTTPTask{done: make(chan updaterHTTPResult, 1), progress: progress}
	var nsTask objc.ID
	apple.WithAutoreleasePool(func() {
		u := objc.ID(objc.GetClass("NSURL")).Send(sel("URLWithString:"), nsString(rawURL))
		if u == 0 {
			return
		}
		request := objc.ID(objc.GetClass("NSMutableURLRequest")).Send(sel("requestWithURL:"), u)
		for name, values := range header {
			for _, value := range values {
				request.Send(sel("addValue:forHTTPHeaderField:"), nsString(value), nsString(name))
			}
		}
		nsTask = session.Send(sel("dataTaskWithRequest:"), request).Send(sel("retain"))
		if nsTask == 0 {
			return
		}
		updaterHTTPTaskMu.Lock()
		updaterHTTPTasks[nsTask] = task
		updaterHTTPTaskMu.Unlock()
		nsTask.Send(sel("resume"))
	})
	if nsTask == 0 {
		return 0, nil, errors.New("updater HTTP: could not create a task for " + rawURL)
	}
	defer nsTask.Send(sel("release"))

	select {
	case result := <-task.done:
		if result.err != nil {
			return 0, nil, result.err
		}
		if result.response == nil {
			return 0, nil, errors.New("updater HTTP: no response")
		}
		if status := result.response.status; (status == 200 || status == 206) && body != nil {
			if _, err := body.Write(result.response.body); err != nil {
				return 0, nil, err
			}
		}
		return result.response.status, result.response.header, nil
	case <-ctx.Done():
		apple.WithAutoreleasePool(func() {
			nsTask.Send(sel("cancel"))
		})
		<-task.done
		return 0, nil, ctx.Err()
	}
}

type updaterHTTPResponse struct {
	status int
	header map[string][]string
	body   []byte
}

type updaterHTTPResult struct {
	response *updaterHTTPResponse
	err      error
}

// updaterHTTPTask carries one request between the delegate queue, which
// fills it in, and UpdaterHTTP, which reads it once done is sent on.
type updaterHTTPTask struct {
	done     chan updaterHTTPResult
	progress func(loaded, total int64)
	response *updaterHTTPResponse
	body     []byte
	loaded   int64
	expected int64
	stopped  bool
}

// stopAtRedirect keeps the redirect response for UpdaterHTTP to return and
// asks NSURLSession not to follow it.
func (t *updaterHTTPTask) stopAtRedirect(response objc.ID) {
	if t.response == nil {
		t.response = parseUpdaterHTTPResponse(response)
	}
	t.stopped = true
}

func (t *updaterHTTPTask) receive(response objc.ID) {
	if t.response == nil {
		t.response = parseUpdaterHTTPResponse(response)
	}
	if expected := send[int64](response, sel("expectedContentLength")); expected > 0 {
		t.expected = expected
	}
}

// downloadsBody reports whether the response is one UpdaterHTTP hands back
// with its body; error pages and redirects only carry status and headers.
func (t *updaterHTTPTask) downloadsBody() bool {
	return t.response != nil && (t.response.status == 200 || t.response.status == 206)
}

func (t *updaterHTTPTask) receiveData(data objc.ID) {
	if t.stopped || data == 0 || !t.downloadsBody() {
		return
	}
	length := send[uint](data, sel("length"))
	bytes := send[*byte](data, sel("bytes"))
	if length == 0 || bytes == nil {
		return
	}
	t.body = append(t.body, unsafeSlice(bytes, length)...)
	t.loaded += int64(length)
	if t.progress != nil {
		t.progress(t.loaded, t.expected)
	}
}

var (
	updaterHTTPSessionOnce sync.Once
	updaterHTTPSessionID   objc.ID
	updaterHTTPSessionErr  error

	updaterHTTPTaskMu sync.Mutex
	updaterHTTPTasks  = map[objc.ID]*updaterHTTPTask{}
)

// updaterHTTPSession starts the one NSURLSession every check shares. Its
// delegate is created by hand rather than through sharedSession so
// redirects come back to us instead of being followed.
func updaterHTTPSession() (objc.ID, error) {
	updaterHTTPSessionOnce.Do(func() {
		updaterHTTPSessionID, updaterHTTPSessionErr = newUpdaterHTTPSession()
	})
	return updaterHTTPSessionID, updaterHTTPSessionErr
}

func newUpdaterHTTPSession() (objc.ID, error) {
	delegateClass, err := objc.RegisterClass("EcoPasteUpdaterHTTPDelegate", class("NSObject"),
		[]*objc.Protocol{objc.GetProtocol("NSURLSessionDataDelegate")}, nil, updaterHTTPDelegateMethods())
	if err != nil {
		return 0, fmt.Errorf("updater HTTP: %w", err)
	}
	var session objc.ID
	apple.WithAutoreleasePool(func() {
		delegate := objc.ID(delegateClass).Send(sel("new"))
		config := objc.ID(class("NSURLSessionConfiguration")).Send(sel("ephemeralSessionConfiguration"))
		config.Send(sel("setURLCache:"), objc.ID(0))
		// NSURLRequestReloadIgnoringLocalCacheData: an update check must see
		// what the server answers now, not a cached manifest.
		config.Send(sel("setRequestCachePolicy:"), uint(1))
		config.Send(sel("setHTTPCookieStorage:"), objc.ID(0))
		config.Send(sel("setHTTPShouldSetCookies:"), false)
		config.Send(sel("setTimeoutIntervalForRequest:"), float64(updaterHTTPReadTimeout.Seconds()))
		session = objc.ID(class("NSURLSession")).Send(sel("sessionWithConfiguration:delegate:delegateQueue:"),
			config, delegate, objc.ID(0)).Send(sel("retain"))
	})
	if session == 0 {
		return 0, errors.New("updater HTTP: NSURLSession did not start")
	}
	return session, nil
}

func updaterHTTPDelegateMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: sel("URLSession:task:willPerformHTTPRedirection:newRequest:completionHandler:"),
			Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID, task objc.ID, response objc.ID, _ objc.ID, handler objc.ID) {
				if t := updaterHTTPTaskFor(task); t != nil {
					t.stopAtRedirect(response)
				}
				updaterHTTPCallBlock(handler, 0)
			}},
		{Cmd: sel("URLSession:dataTask:didReceiveResponse:completionHandler:"),
			Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID, task objc.ID, response objc.ID, handler objc.ID) {
				const cancel, allow = 0, 1
				t := updaterHTTPTaskFor(task)
				if t == nil || t.stopped {
					updaterHTTPCallBlock(handler, cancel)
					return
				}
				t.receive(response)
				updaterHTTPCallBlock(handler, allow)
			}},
		{Cmd: sel("URLSession:dataTask:didReceiveData:"),
			Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID, task objc.ID, data objc.ID) {
				if t := updaterHTTPTaskFor(task); t != nil {
					t.receiveData(data)
				}
			}},
		{Cmd: sel("URLSession:task:didCompleteWithError:"),
			Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID, task objc.ID, failure objc.ID) {
				updaterHTTPTaskMu.Lock()
				t := updaterHTTPTasks[task]
				delete(updaterHTTPTasks, task)
				updaterHTTPTaskMu.Unlock()
				if t == nil {
					return
				}
				if t.stopped {
					t.done <- updaterHTTPResult{response: t.response}
					return
				}
				if failure != 0 {
					t.done <- updaterHTTPResult{err: fmt.Errorf("updater HTTP: %s",
						goString(send[objc.ID](failure, sel("localizedDescription"))))}
					return
				}
				if t.response != nil && (t.response.status == 200 || t.response.status == 206) {
					t.response.body = t.body
				}
				t.done <- updaterHTTPResult{response: t.response}
			}},
	}
}

func updaterHTTPTaskFor(task objc.ID) *updaterHTTPTask {
	updaterHTTPTaskMu.Lock()
	defer updaterHTTPTaskMu.Unlock()
	return updaterHTTPTasks[task]
}

func parseUpdaterHTTPResponse(response objc.ID) *updaterHTTPResponse {
	r := &updaterHTTPResponse{header: map[string][]string{}}
	if response == 0 || !send[bool](response, sel("respondsToSelector:"), sel("statusCode")) {
		return r
	}
	r.status = send[int](response, sel("statusCode"))
	fields := send[objc.ID](response, sel("allHeaderFields"))
	if fields == 0 {
		return r
	}
	keys := send[objc.ID](fields, sel("allKeys"))
	count := send[uint](keys, sel("count"))
	for i := uint(0); i < count; i++ {
		key := send[objc.ID](keys, sel("objectAtIndex:"), i)
		value := send[objc.ID](fields, sel("objectForKey:"), key)
		name := goString(key)
		r.header[name] = append(r.header[name], goString(value))
	}
	return r
}

// updaterHTTPBlockLiteral is the layout of an Objective-C block as the
// runtime builds it; NSURLSession hands these to the delegate, so they have
// to be called through invoke rather than apple.NewBlock.
type updaterHTTPBlockLiteral struct {
	isa             uintptr
	flags, reserved int32
	invoke          uintptr
}

func updaterHTTPCallBlock(block objc.ID, args ...uintptr) {
	if block == 0 {
		return
	}
	literal := send[*updaterHTTPBlockLiteral](block, sel("self"))
	if literal == nil || literal.invoke == 0 {
		return
	}
	purego.SyscallN(literal.invoke, append([]uintptr{uintptr(block)}, args...)...)
}
