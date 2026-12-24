// Package sample holds invented results, so that the program can be tried
// without a network and without the main tool.
package sample

import _ "embed"

// Results is what the main tool prints for its own sample.
//
//go:embed results.json
var Results []byte
