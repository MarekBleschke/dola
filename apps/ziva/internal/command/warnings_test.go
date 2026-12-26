package command_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

const (
	noAuthWarning = "no auth"
	syncedWarning = "synced folder"
)

func hasWarning(log, text string) bool {
	for line := range strings.Lines(log) {
		if strings.Contains(line, "level=WARN") && strings.Contains(line, text) {
			return true
		}
	}
	return false
}

func TestNonLoopbackAddrWarnsAboutMissingAuth(t *testing.T) {
	clearConfigEnv(t)

	running := start(t, fstest.MapFS{}, "--addr", "0.0.0.0:0")

	if !hasWarning(running.log.String(), noAuthWarning) {
		t.Errorf("no warning about auth:\n%s", running.log)
	}
	if got := running.status(t, "localhost"); got != http.StatusServiceUnavailable {
		t.Errorf("announced URL answered %d, want ziva's 503 for an unbuilt UI", got)
	}
}

func TestLoopbackAddrDoesNotWarnAboutAuth(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:0", "localhost:0", "[::1]:0"} {
		t.Run(addr, func(t *testing.T) {
			clearConfigEnv(t)

			running := start(t, fstest.MapFS{}, "--addr", addr)

			if hasWarning(running.log.String(), noAuthWarning) {
				t.Errorf("unexpected warning:\n%s", running.log)
			}
		})
	}
}

func TestDatabaseInASyncedFolderWarnsAndKeepsRunning(t *testing.T) {
	for _, db := range []string{
		"Library/Mobile Documents/com~apple~CloudDocs/ziva.db",
		"Library/CloudStorage/GoogleDrive-me/ziva.db",
		"Library/CloudStorage/Box-Box/deep/down/ziva.db",
		"Dropbox/ziva.db",
		"Google Drive/ziva.db",
		"OneDrive/ziva.db",
	} {
		t.Run(db, func(t *testing.T) {
			clearConfigEnv(t)
			home := t.TempDir()
			t.Setenv("HOME", home)

			running := start(t, fstest.MapFS{}, "--addr", "127.0.0.1:0", "--db", filepath.Join(home, db))

			if !hasWarning(running.log.String(), syncedWarning) {
				t.Errorf("no synced-folder warning:\n%s", running.log)
			}
			if got := running.status(t, "localhost"); got != http.StatusServiceUnavailable {
				t.Errorf("status = %d, want ziva to keep serving", got)
			}
		})
	}
}

func TestDatabaseOutsideSyncedFoldersDoesNotWarn(t *testing.T) {
	for _, db := range []string{
		".local/share/ziva/ziva.db",
		"DropboxBackup/ziva.db",
		"Library/ziva.db",
		"Dropbox/../ziva.db",
	} {
		t.Run(db, func(t *testing.T) {
			clearConfigEnv(t)
			home := t.TempDir()
			t.Setenv("HOME", home)

			running := start(t, fstest.MapFS{}, "--addr", "127.0.0.1:0", "--db", home+"/"+db)

			if hasWarning(running.log.String(), syncedWarning) {
				t.Errorf("unexpected warning:\n%s", running.log)
			}
		})
	}
}

func TestRelativeDatabaseInASyncedFolderWarns(t *testing.T) {
	clearConfigEnv(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	dropbox := filepath.Join(home, "Dropbox")
	if err := os.Mkdir(dropbox, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dropbox)

	running := start(t, fstest.MapFS{}, "--addr", "127.0.0.1:0", "--db", "ziva.db")

	if !hasWarning(running.log.String(), syncedWarning) {
		t.Errorf("no synced-folder warning:\n%s", running.log)
	}
}

func TestEnvSetDatabaseInASyncedFolderWarns(t *testing.T) {
	clearConfigEnv(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ZIVA_DB", filepath.Join(home, "OneDrive", "ziva.db"))

	running := start(t, fstest.MapFS{}, "--addr", "127.0.0.1:0")

	if !hasWarning(running.log.String(), syncedWarning) {
		t.Errorf("no synced-folder warning:\n%s", running.log)
	}
}
