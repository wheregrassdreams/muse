module tools/stylelab

go 1.27.3

require (
	github.com/egoist/mygo v0.8.3
	muse v0.0.0
)

require (
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	golang.org/x/image v0.46.0 // indirect
	golang.org/x/net v0.59.0 // indirect
	golang.org/x/text v0.43.0 // indirect
)

// The product module and its two local mirrors resolve the same way the
// root go.work does; the tool stays buildable with the workspace absent.
replace muse => ../../native

replace github.com/wheregrassdreams/muse-editor => ../../native/.mygo/deps/muse-editor-src

replace github.com/egoist/mygo => /home/zane/Workspace/code/projects/muse-lab-inset-scale/native/.mygo/deps/mygo-src
