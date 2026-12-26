module github.com/MarekBleschke/dola/apps/ziva

go 1.26.0

ignore ./web/node_modules

require github.com/danielgtaylor/huma/v2 v2.40.0

require (
	github.com/MarekBleschke/dola/packages/backend v0.0.0-00010101000000-000000000000
	github.com/MarekBleschke/dola/packages/database v0.0.0-00010101000000-000000000000
	golang.org/x/text v0.43.0
	modernc.org/sqlite v1.61.1
)

require (
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/go-chi/chi/v5 v5.5.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	golang.org/x/sys v0.49.0 // indirect
	modernc.org/libc v1.79.0 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
)

replace github.com/MarekBleschke/dola/packages/backend => ../../packages/backend

replace github.com/MarekBleschke/dola/packages/database => ../../packages/database
