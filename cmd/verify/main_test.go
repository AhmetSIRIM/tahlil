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
	published := func(repository, id string) (time.Time, error) {
		if repository != "o/r" {
			t.Errorf("asked for %s", repository)
		}
		return map[string]time.Time{"GHSA-old": recorded.Add(-time.Hour), "GHSA-new": recorded.Add(time.Hour)}[id], nil
	}
	entry := func(start, id string) string {
		return start + id + " (high)\n    Text\n  More info: https://github.com/o/r/security/advisories/" + id + "\n"
	}
	sure := func(id string) string { return entry("Vulnerability #1: ", id) }
	open := func(id string) string { return entry("", id) }
	bad := project{Status: 3, Says: "Checked", Vulnerabilities: []string{"GHSA-old"}}
	unclear := project{Status: 0, Says: "Checked", Unclear: []string{"GHSA-old"}}
	clean := project{Status: 0, Says: "Checked"}
	for name, c := range map[string]struct {
		project         project
		status          int
		output          string
		later, problems int
	}{
		"as expected":               {bad, 3, sure("GHSA-old") + "Checked", 0, 0},
		"missed":                    {bad, 3, "Checked", 0, 1},
		"clean instead":             {bad, 0, "Checked", 0, 2},
		"only unclear":              {bad, 0, open("GHSA-old") + "Checked", 0, 2},
		"newer advisory":            {bad, 3, sure("GHSA-old") + sure("GHSA-new") + "Checked", 1, 0},
		"unclear":                   {unclear, 0, open("GHSA-old") + "Checked", 0, 0},
		"sure instead of unclear":   {unclear, 3, sure("GHSA-old") + "Checked", 0, 2},
		"clean":                     {clean, 0, "Checked", 0, 0},
		"wrong alarm":               {clean, 3, sure("GHSA-old") + "Checked", 0, 2},
		"clean, newer advisory":     {clean, 3, sure("GHSA-new") + "Checked", 1, 0},
		"clean, newer unclear one":  {clean, 0, open("GHSA-new") + "Checked", 1, 0},
		"newer, but wrong status":   {clean, 0, sure("GHSA-new") + "Checked", 1, 1},
		"advisory that nobody made": {clean, 3, sure("GHSA-odd") + "Checked", 0, 2},
		"error instead of clean":    {clean, 1, "tahlil: cannot reach GitHub", 0, 2},
	} {
		later, problems, err := judge(c.project, c.status, c.output, recorded, published)
		if err != nil || len(later) != c.later || len(problems) != c.problems {
			t.Errorf("%s: later %q, problems %q, error %v", name, later, problems, err)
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
