module tools/mdshot

go 1.27.3

require (
	github.com/egoist/mygo v0.8.3
	muse v0.0.0
)

require (
	codeberg.org/go-pdf/fpdf v0.11.1 // indirect
	github.com/BurntSushi/freetype-go v0.0.0-20160129220410-b763ddbfe298 // indirect
	github.com/BurntSushi/graphics-go v0.0.0-20160129215708-b43f31a4a966 // indirect
	github.com/BurntSushi/xgb v0.0.0-20210121224620-deaf085860bc // indirect
	github.com/BurntSushi/xgbutil v0.0.0-20190907113008-ad855c713046 // indirect
	github.com/ByteArena/poly2tri-go v0.0.0-20170716161910-d102ad91854f // indirect
	github.com/andybalholm/brotli v1.2.1 // indirect
	github.com/benoitkugler/textlayout v0.3.2 // indirect
	github.com/benoitkugler/textprocessing v0.0.6 // indirect
	github.com/dlclark/regexp2 v1.12.0 // indirect
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/go-ego/gse v1.3.1 // indirect
	github.com/go-fonts/latin-modern v0.3.3 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/golang/freetype v0.0.0-20170609003504-e2365dfdc4a0 // indirect
	github.com/luo-studio/go-tex v0.0.0-20260508062349-60635a3613c5 // indirect
	github.com/m8rge/go-scaled-png v1.0.0 // indirect
	github.com/srwiley/rasterx v0.0.0-20220730225603-2ab79fcdd4ef // indirect
	github.com/srwiley/scanx v0.0.0-20190309010443-e94503791388 // indirect
	github.com/tdewolff/canvas v0.0.0-20260406091912-5d4f7059846e // indirect
	github.com/tdewolff/font v0.0.0-20260314002930-9f995dac393e // indirect
	github.com/tdewolff/minify/v2 v2.24.11 // indirect
	github.com/tdewolff/parse/v2 v2.8.11 // indirect
	github.com/vcaesar/cedar v0.50.1 // indirect
	github.com/wheregrassdreams/muse-editor v0.1.0-muse.1.0.20261207131234-bb0197db6cf4 // indirect
	github.com/yuin/goldmark v1.8.6 // indirect
	golang.org/x/image v0.46.0 // indirect
	golang.org/x/net v0.59.0 // indirect
	golang.org/x/sys v0.48.0 // indirect
	golang.org/x/text v0.43.0 // indirect
	modernc.org/knuth v0.5.5 // indirect
	modernc.org/token v1.1.0 // indirect
	star-tex.org/x/tex v0.7.1 // indirect
	tuios.dev/sketch v0.4.0 // indirect
)

// The product module and its two local mirrors resolve the same way the
// root go.work does; the tool stays buildable with the workspace absent.
replace muse => ../../native

replace github.com/wheregrassdreams/muse-editor => ../../native/.mygo/deps/muse-editor-src

replace github.com/egoist/mygo => /home/zane/Workspace/code/projects/muse-lab-inset-scale/native/.mygo/deps/mygo-src
