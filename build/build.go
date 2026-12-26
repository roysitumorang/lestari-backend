// Package build describes the running binary. It imports no other package of the service, so every one of them can use
// it.
package build

import "time"

// AppName, Commit and Time are set with -ldflags (see the Makefile)
var (
	Version = "1.0.0"
	AppName = "lestari"
	Commit,
	Time string
	// Now is when the service started
	Now = time.Now()
)
