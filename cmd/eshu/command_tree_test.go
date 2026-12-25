// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"sync"
	"testing"
)

// commandTreeMu guards test access to the process-wide cobra command tree
// rooted at rootCmd so parallel tests never race on cobra's lazy flag/command
// memoization.
var commandTreeMu sync.Mutex

// lockCommandTree grants the calling test exclusive use of the shared cobra
// command tree and releases it when the test finishes.
func lockCommandTree(t *testing.T) {
	t.Helper()
	commandTreeMu.Lock()
	t.Cleanup(commandTreeMu.Unlock)
}
