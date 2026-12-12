package app

// Application owns the native resources that must close on the main thread
// after NSGo's event loop and graph have stopped.
type Application struct {
	nativeCleanup []func()
}

// Close releases native resources after nsgo.Run returns to main. AppKit's
// main thread waits for the graph during OnQuit, so graph cleanup cannot wait
// for synchronous work on that thread.
func (application *Application) Close() {
	cleanup := application.nativeCleanup
	application.nativeCleanup = nil
	for _, close := range cleanup {
		close()
	}
}
