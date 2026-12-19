package agent

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackageValidation(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "plugins", "depreciation-1.0.0.zip"))
	if err != nil {
		t.Fatal(err)
	}
	s, doc, err := ReadPackage(raw)
	if err != nil || s.Output != "allocation" || doc != strings.ReplaceAll(Official, "\r\n", "\n") {
		t.Fatal("release ZIP does not match official source", err)
	}
	var base *Registry
	active, _, err := base.Snapshot(map[string]string{s.ID: doc}, map[string]bool{s.ID: true})
	if err != nil || active.skills[s.ID].ID != "" {
		t.Fatal("inherited local skill activation", err)
	}
	for _, paths := range [][]string{{"../SKILL.md"}, {"SKILL.md", "tool.exe"}, {"SKILL.md", "SKILL.md"}, {"a/SKILL.md", "b/README.md"}, {"nested/sub/SKILL.md"}, {"big/SKILL.md"}} {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		for _, path := range paths {
			f, err := w.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			data := Official
			if path == "big/SKILL.md" {
				data += strings.Repeat("x", MaxDocument)
			}
			if _, err = f.Write([]byte(data)); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if _, _, err := ReadPackage(b.Bytes()); err == nil {
			t.Fatal(paths)
		}
	}
}
