// Package version reports the build version.
package version

// Dev is the version of a development build (`go run`, plain `go build`).
const Dev = "dev"

// Version is set for releases at build time:
// go build -ldflags "-X framepage/internal/version.Version=0.1.0"
// (the image's build argument VERSION; docs/development.md, "Releases").
var Version = Dev
