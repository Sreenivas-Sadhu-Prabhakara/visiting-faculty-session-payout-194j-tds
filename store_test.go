package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/visiting-faculty-session-payout-194j-tds/internal/ledger"
)

func TestDamagedDataFileIsRefused(t *testing.T) {
	for name, body := range map[string]string{"empty": "", "cut off": `{"version":1,"faculty":[{"id":"F1"`, "not json": "hello"} {
		path := filepath.Join(t.TempDir(), "ledger.json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(path); err == nil {
			t.Errorf("%s data file opened as a ledger", name)
		}
	}
	path := filepath.Join(t.TempDir(), "ledger.json")
	if err := os.WriteFile(path, []byte(`{"version":99}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Error("a file from a newer version opened")
	}
}

func TestFailedWriteChangesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, err := OpenStore(filepath.Join(dir, "ledger.json"))
	if err != nil {
		t.Fatal(err)
	}
	name := func() (n string) { s.Read(func(b *ledger.Book) { n = b.Settings.Centre }); return }
	rename := func(to string, fail error) error {
		return s.Write(func(b *ledger.Book) error { b.Settings.Centre = to; return fail })
	}
	if err := rename("Good", nil); err != nil {
		t.Fatal(err)
	}
	if err := rename("Rejected", errors.New("no")); err == nil || name() != "Good" {
		t.Fatalf("a rejected edit left %q in memory", name())
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := rename("Unsaved", nil); err == nil || name() != "Good" {
		t.Fatalf("a failed save left %q in memory", name())
	}
}
