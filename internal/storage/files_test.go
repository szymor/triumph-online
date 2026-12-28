//go:build !js

package storage

import (
	"path/filepath"
	"testing"
)

func TestFiles(t *testing.T) {
	s := Files(filepath.Join(t.TempDir(), "new", "folder"))
	if data, err := s.Read("a"); data != nil || err != nil {
		t.Fatalf("read %q, %v from an empty folder", data, err)
	}
	if err := s.Remove("a"); err != nil {
		t.Error(err)
	}
	for _, want := range []string{"one", "two"} {
		if err := s.Write("a", []byte(want)); err != nil {
			t.Fatal(err)
		}
		if got, err := s.Read("a"); string(got) != want || err != nil {
			t.Errorf("read %q, %v; want %q", got, err, want)
		}
	}
	if err := s.Remove("a"); err != nil {
		t.Error(err)
	}
	if data, err := s.Read("a"); data != nil || err != nil {
		t.Errorf("read %q, %v after removing it", data, err)
	}
}
