package skills

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestDyadSkillFilesAreEmbeddedVerbatim(t *testing.T) {
	t.Parallel()

	root := filepath.Join("dyad")
	diskFiles := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		diskFiles++
		want, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(".", path)
		if err != nil {
			return err
		}
		got, err := Files.ReadFile(filepath.ToSlash(relative))
		if err != nil {
			t.Errorf("embedded skill file %q: %v", relative, err)
			return nil
		}
		if !bytes.Equal(got, want) {
			t.Errorf("embedded skill file %q differs from its source", relative)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk dyad skill directory: %v", err)
	}
	if diskFiles == 0 {
		t.Fatal("dyad skill directory has no files")
	}

	embeddedFiles := 0
	err = fs.WalkDir(Files, "dyad", func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			embeddedFiles++
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk embedded dyad skill: %v", err)
	}
	if embeddedFiles != diskFiles {
		t.Fatalf("embedded dyad skill has %d files; source has %d", embeddedFiles, diskFiles)
	}
}

func TestEmbeddedSkillProtocolMatchesCanonical(t *testing.T) {
	t.Parallel()

	canonical, err := os.ReadFile(filepath.Join("..", "docs", "protocol", "v1.md"))
	if err != nil {
		t.Fatalf("read canonical protocol: %v", err)
	}
	got, err := Files.ReadFile("dyad/references/protocol/v1.md")
	if err != nil {
		t.Fatalf("read embedded skill protocol: %v", err)
	}
	if !bytes.Equal(got, canonical) {
		t.Fatal("embedded skill protocol differs from docs/protocol/v1.md")
	}
}
