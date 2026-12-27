package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestJudge(t *testing.T) {
	recorded := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	published := map[string]time.Time{"GHSA-old": recorded.Add(-time.Hour), "GHSA-new": recorded.Add(time.Hour)}
	one := "Vulnerability #1: GHSA-old (high)\nBlood has 1\n"
	both := one + "Vulnerability #2: GHSA-new (high)\n"
	bad := project{Status: 3, Says: "Blood has", Vulnerabilities: []string{"GHSA-old"}}
	clean := project{Status: 0, Says: "nothing"}
	for name, c := range map[string]struct {
		project         project
		status          int
		output          string
		later, problems int
	}{
		"as expected":            {bad, 3, one, 0, 0},
		"missed":                 {bad, 3, "Blood has", 0, 1},
		"clean instead":          {bad, 0, "nothing", 0, 3},
		"newer advisory":         {bad, 3, both, 1, 0},
		"clean":                  {clean, 0, "nothing", 0, 0},
		"wrong alarm":            {clean, 3, one, 0, 3},
		"clean, newer advisory":  {clean, 3, "Vulnerability #1: GHSA-new (low)\n", 1, 0},
		"newer, but no alarm":    {clean, 0, "Vulnerability #1: GHSA-new (low)\n", 1, 1},
		"unknown advisory":       {clean, 3, "Vulnerability #1: GHSA-odd (low)\n", 0, 3},
		"error instead of clean": {clean, 1, "tahlil: cannot reach GitHub", 0, 2},
	} {
		later, problems := judge(c.project, c.status, c.output, recorded, published)
		if len(later) != c.later || len(problems) != c.problems {
			t.Errorf("%s: later %q, problems %q", name, later, problems)
		}
	}
}

func TestUnpackStaysInside(t *testing.T) {
	var data bytes.Buffer
	zipped := gzip.NewWriter(&data)
	archive := tar.NewWriter(zipped)
	for _, entry := range []tar.Header{
		{Name: "top/", Typeflag: tar.TypeDir},
		{Name: "top/link", Typeflag: tar.TypeSymlink, Linkname: "/etc"},
		{Name: "top/a/package.blood", Typeflag: tar.TypeReg, Size: 2, Mode: 0o644},
		{Name: "top/../../out", Typeflag: tar.TypeReg, Size: 2, Mode: 0o644},
	} {
		if err := archive.WriteHeader(&entry); err != nil {
			t.Fatal(err)
		}
		if entry.Typeflag == tar.TypeReg {
			if _, err := archive.Write([]byte("ok")); err != nil {
				t.Fatal(err)
			}
		}
	}
	archive.Close()
	zipped.Close()
	parent := t.TempDir()
	folder := filepath.Join(parent, "a", "b")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := unpack(&data, folder); err == nil {
		t.Error("a path that leads out of the folder was accepted")
	}
	if _, err := os.Stat(filepath.Join(folder, "a", "package.blood")); err != nil {
		t.Error(err)
	}
	if _, err := os.Lstat(filepath.Join(folder, "link")); err == nil {
		t.Error("a link was unpacked")
	}
	if entries, _ := os.ReadDir(parent); len(entries) != 1 {
		t.Error("something was written outside")
	}
}
