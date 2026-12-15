package media

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCleanupScope(t *testing.T) {
	s := Service{Root: t.TempDir()}
	hash := strings.Repeat("a", 64)
	write := func(path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("sample"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	avatar, cover, thumb := s.path(hash, true, false), s.path(hash, false, false), s.path(hash, false, true)
	keep := []string{cover, thumb, filepath.Join(s.Root, "avatars", "aa", "personal.jpg"), filepath.Join(s.Root, "avatars", "ab", hash+".jpg")}
	for _, path := range keep {
		write(path)
	}
	write(avatar)
	link := s.path(strings.Repeat("a", 63)+"b", true, false)
	if os.Symlink(cover, link) == nil {
		keep = append(keep, link)
	}
	refs := map[FileKey]bool{{Hash: hash}: true}
	preview, err := s.Inspect(t.Context(), refs, "")
	if err != nil || preview.Unused.Files != 1 || preview.Revision == "" {
		t.Fatal(preview, err)
	}
	result, err := s.Inspect(t.Context(), refs, preview.Revision)
	if err != nil || result.Removed.Files != 1 {
		t.Fatal(result, err)
	}
	if _, err := os.Stat(avatar); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	for _, path := range keep {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(cover); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Inspect(t.Context(), refs, ""); !errors.Is(err, ErrVolume) {
		t.Fatal(err)
	}
}
