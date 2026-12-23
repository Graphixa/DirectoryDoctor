package scanner

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestByteComparison(t *testing.T) {
	dir := t.TempDir()
	for i, name := range []string{"old", "new", "different", "tie", "empty", "cloud", "stale", "excluded"} {
		path := filepath.Join(dir, name)
		content := "same"
		if name == "different" {
			content = "diff"
		}
		if name == "empty" {
			content = ""
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		if name == "tie" {
			i = 1
		}
		stamp := time.Unix(1680000000+int64(i*60), 0)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	s, err := Scan(context.Background(), Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	var scope []string
	names := map[string]string{}
	for i, n := range s.Nodes {
		if n.Name == "excluded" {
			continue
		}
		if n.Name == "cloud" {
			s.Nodes[i].Attrs = []string{"cloud"}
		}
		scope = append(scope, n.ID)
		names[n.ID] = n.Name
	}
	if err := os.WriteFile(filepath.Join(dir, "stale"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := CheckDuplicates(context.Background(), &s, scope)
	if err != nil || len(r.Pairs) != 2 || r.Skipped != 3 || r.Checked != 4 {
		t.Fatal(r, err)
	}
	if r.Pairs[0].Older != "" || names[r.Pairs[1].Older] != "old" {
		t.Fatal(r)
	}
	if _, err := os.Stat(filepath.Join(dir, "old")); err != nil {
		t.Fatal(err)
	}
}

func TestDifferentSelectedRoots(t *testing.T) {
	base := t.TempDir()
	roots := []string{filepath.Join(base, "Management"), filepath.Join(base, "Library")}
	for _, path := range roots {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "Checklist.docx"), []byte("same"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := Scan(context.Background(), Options{Roots: roots})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, n := range s.Nodes {
		if n.Kind == "file" {
			ids = append(ids, n.ID)
		}
	}
	report, err := CheckDuplicates(context.Background(), &s, ids)
	if err != nil || len(report.Pairs) != 1 {
		t.Fatal(err, report)
	}
}
