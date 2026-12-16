module example.com/app

go 1.24

require (
	github.com/go-chi/chi/v5 v5.0.12
	github.com/Masterminds/semver/v3 v3.2.1
	golang.org/x/text v0.14.0 // indirect
	example.com/localdep v0.0.0
)

require github.com/spf13/cobra v1.8.0

replace example.com/localdep => ./third_party/localdep
