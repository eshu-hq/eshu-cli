// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunAssistantStatusAndUninstallLifecycle(t *testing.T) {
	lockCommandTree(t)

	root := t.TempDir()
	t.Cleanup(func() {
		assistantGuidanceRoot = ""
		assistantPlatformFilter = ""
		assistantInstallVerify = false
		assistantStatusVerify = false
	})
	assistantGuidanceRoot = root
	assistantPlatformFilter = "claude"

	installCmd := assistantSubcommand(t, "install")
	statusCmd := assistantSubcommand(t, "status")
	uninstallCmd := assistantSubcommand(t, "uninstall")

	var out bytes.Buffer
	installCmd.SetOut(&out)
	statusCmd.SetOut(&out)
	uninstallCmd.SetOut(&out)
	t.Cleanup(func() {
		installCmd.SetOut(nil)
		statusCmd.SetOut(nil)
		uninstallCmd.SetOut(nil)
	})

	if err := runAssistantInstall(installCmd, nil); err != nil {
		t.Fatalf("runAssistantInstall: %v", err)
	}
	out.Reset()

	if err := runAssistantStatus(statusCmd, nil); err != nil {
		t.Fatalf("runAssistantStatus: %v", err)
	}
	if !strings.Contains(out.String(), "CLAUDE.md") {
		t.Fatalf("status output missing CLAUDE.md:\n%s", out.String())
	}
	out.Reset()

	if err := runAssistantUninstall(uninstallCmd, nil); err != nil {
		t.Fatalf("runAssistantUninstall: %v", err)
	}
	if !strings.Contains(out.String(), "removed") {
		t.Fatalf("uninstall output missing removed:\n%s", out.String())
	}

	// Unknown platform exercises error path across install/status/uninstall.
	assistantPlatformFilter = "unknown-platform"
	if err := runAssistantInstall(installCmd, nil); err == nil {
		t.Fatal("expected error for unknown platform on install")
	}
	if err := runAssistantStatus(statusCmd, nil); err == nil {
		t.Fatal("expected error for unknown platform on status")
	}
	if err := runAssistantUninstall(uninstallCmd, nil); err == nil {
		t.Fatal("expected error for unknown platform on uninstall")
	}
}
