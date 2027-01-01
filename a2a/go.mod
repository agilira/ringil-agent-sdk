module github.com/agilira/ringil-agent-sdk/a2a

go 1.27.0

require (
	github.com/a2aproject/a2a-go/v2 v2.9.0
	github.com/agilira/go-errors v1.1.3
	github.com/agilira/ringil-agent-sdk v0.0.0
)

require (
	github.com/agilira/go-spreadsheets v0.1.5 // indirect
	github.com/agilira/go-timecache v1.0.4 // indirect
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/gen2brain/webp v0.6.4 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/richardlehane/mscfb v1.0.7 // indirect
	github.com/richardlehane/msoleps v1.0.6 // indirect
	github.com/tiendc/go-deepcopy v1.7.2 // indirect
	github.com/xuri/efp v0.0.1 // indirect
	github.com/xuri/nfp v0.0.2-0.20250530014748-2ddeb826f9a9 // indirect
	golang.org/x/crypto v0.61.0 // indirect
	golang.org/x/image v0.47.0 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)

// Until the library has a tag, this module builds against the code next to it.
replace github.com/agilira/ringil-agent-sdk => ..
