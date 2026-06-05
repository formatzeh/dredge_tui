package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/DeprecatedLuar/dredge-cargo/internal/crypto"
	"github.com/DeprecatedLuar/dredge-cargo/internal/storage"
)

func TestAppRegistersTUICommandAndAlias(t *testing.T) {
	app := newApp()

	cmd := app.Command("tui")
	if cmd == nil {
		t.Fatalf("tui command not registered")
	}
	if cmd.Usage != "Open the interactive terminal UI" {
		t.Fatalf("tui usage = %q, want Open the interactive terminal UI", cmd.Usage)
	}
	if cmd.Action == nil {
		t.Fatalf("tui action = nil, want action")
	}
	if app.Command("ui") != cmd {
		t.Fatalf("ui alias did not resolve to tui command")
	}
}

func TestTUICommandHelpDoesNotRequireVault(t *testing.T) {
	tests := [][]string{
		{"dredge", "tui", "--help"},
		{"dredge", "tui", "-h"},
		{"dredge", "ui", "-h"},
	}

	for _, args := range tests {
		t.Run(args[1]+" "+args[2], func(t *testing.T) {
			app := newApp()

			err := app.Run(args)
			if err != nil {
				t.Fatalf("app.Run(%v) error = %v, want nil", args, err)
			}
		})
	}
}

func TestTUICommandHelpIgnoresWrongPasswordFlag(t *testing.T) {
	vaultDir := initializedVault(t)
	t.Cleanup(func() { storage.SetVaultOverride("") })

	err := newApp().Run([]string{"dredge", "--vault", vaultDir, "--password", "wrong", "tui", "-h"})
	if err != nil {
		t.Fatalf("tui -h with wrong --password error = %v, want nil", err)
	}
}

func TestTUICommandHelpIgnoresWrongPasswordEnv(t *testing.T) {
	vaultDir := initializedVault(t)
	t.Cleanup(func() { storage.SetVaultOverride("") })
	t.Setenv("DREDGE_PASSWORD", "wrong")

	err := newApp().Run([]string{"dredge", "--vault", vaultDir, "ui", "-h"})
	if err != nil {
		t.Fatalf("ui -h with wrong DREDGE_PASSWORD error = %v, want nil", err)
	}
}

func TestTUICommandWithoutHelpRequiresVault(t *testing.T) {
	app := newApp()

	err := app.Run([]string{"dredge", "tui"})
	if err == nil {
		t.Fatalf("tui without help error = nil, want vault initialization error")
	}
}

func initializedVault(t *testing.T) string {
	t.Helper()

	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	vaultDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(vaultDir, "items"), 0o700); err != nil {
		t.Fatalf("mkdir items: %v", err)
	}
	verification, _, err := crypto.NewVerificationFileBytes("correct")
	if err != nil {
		t.Fatalf("create verification bytes: %v", err)
	}
	if err := os.WriteFile(filepath.Join(vaultDir, crypto.PasswordVerifyFile), verification, 0o600); err != nil {
		t.Fatalf("write verification file: %v", err)
	}
	return vaultDir
}
