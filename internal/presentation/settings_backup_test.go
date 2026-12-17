package presentation

import "testing"

func TestFirstBackupPath(t *testing.T) {
	path, ok := FirstBackupPath([]string{`C:\notes.txt`, `C:\Backups\history.ECOPASTEBAK`, `C:\Backups\other.ecopastebak`})
	if !ok || path != `C:\Backups\history.ECOPASTEBAK` {
		t.Fatalf("FirstBackupPath = %q, %t", path, ok)
	}
	if _, ok := FirstBackupPath([]string{`C:\notes.txt`, `C:\README.md`}); ok {
		t.Fatal("non-backup files matched")
	}
	if _, ok := FirstBackupPath(nil); ok {
		t.Fatal("empty paths matched")
	}
}
