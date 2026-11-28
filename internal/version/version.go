// Package version reports the build version.
package version

// Version is set at build time: go build -ldflags "-X framepage/internal/version.Version=v0.1.0".
var Version = "dev"
