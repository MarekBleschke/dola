package config

import (
	"os"
	"path/filepath"
	"strings"
)

// syncedFolders are relative to the home directory. Sync clients upload a live
// SQLite file piecemeal, which can corrupt it.
var syncedFolders = []string{
	"Library/Mobile Documents",
	"Library/CloudStorage",
	"Dropbox",
	"Google Drive",
	"OneDrive",
}

// InSyncedFolder reports whether the database at db sits in a folder that a sync
// client watches.
func InSyncedFolder(db string) bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	db, err = filepath.Abs(db)
	if err != nil {
		return false
	}
	for _, folder := range syncedFolders {
		if strings.HasPrefix(db, filepath.Join(home, folder)+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
