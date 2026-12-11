//go:build e2e

package main

// Link the MyGo automation plugin for UI verification builds
// (go build -tags e2e). Release builds never include it.
import _ "github.com/egoist/mygo/plugins/automation"
