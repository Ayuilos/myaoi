package core

// Origin says how the text being processed reached the app.
type Origin string

const (
	OriginManual    Origin = "manual"
	OriginSelection Origin = "selection"
	OriginCapture   Origin = "capture"
	OriginExternal  Origin = "external"
)

// SourceContext is the desktop context envelope carried by every execution.
// The core does not interpret it yet; keeping it end-to-end lets future
// routing use the originating application without changing request shapes.
type SourceContext struct {
	AppID   string
	AppName string
	Origin  Origin
}

// AppInfo names the app the user is in: its bundle identifier on macOS,
// its executable elsewhere.
type AppInfo struct {
	ID   string
	Name string
}
