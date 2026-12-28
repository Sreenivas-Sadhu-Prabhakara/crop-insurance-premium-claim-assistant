package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/crop-insurance-premium-claim-assistant/internal/crop"
)

func TestDamagedDataFilesAreRefused(t *testing.T) {
	for name, body := range map[string]string{
		"empty":        "",
		"cut off":      `{"version":1,"deadlines":[{"id":"a"`,
		"not json":     "hello",
		"bad setting":  `{"version":1,"settings":{"in.cap.kharif.food":"two"}}`,
		"null":         "null",
		"empty object": "{}",
		"other tool":   `{"rows":[1,2,3]}`,
	} {
		path := filepath.Join(t.TempDir(), "register.json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(path); err == nil {
			t.Errorf("%s data file opened as a register", name)
		}
	}
}

func TestFailedWriteChangesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, err := OpenStore(filepath.Join(dir, "register.json"))
	if err != nil {
		t.Fatal(err)
	}
	crops := func() (n int) { s.Read(func(r *crop.Register) { n = len(r.Deadlines) }); return }
	add := func(fail error) error {
		return s.Write(func(r *crop.Register) error {
			r.Deadlines = append(r.Deadlines, crop.Deadline{ID: crop.NewID()})
			return fail
		})
	}
	if err := add(nil); err != nil {
		t.Fatal(err)
	}
	if err := add(errors.New("no")); err == nil || crops() != 1 {
		t.Fatalf("a rejected edit left %d rows in memory (err %v)", crops(), err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil { // the folder is now a file, so every save fails
		t.Fatal(err)
	}
	if err := add(nil); err == nil || crops() != 1 {
		t.Fatalf("a failed save left %d rows in memory (err %v)", crops(), err)
	}
}
