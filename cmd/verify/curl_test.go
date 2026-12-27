package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const answer = "HTTP/2 200 \r\n\r\n[]"

// runWithCurl runs tahlil with a program named curl that notes how it was started, prints the answer and ends with
// the given status.
func runWithCurl(t *testing.T, status, answer, token string) (code int, output string, notes map[string]string) {
	t.Helper()
	program, err := filepath.Abs("../../tahlil")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(program); err != nil {
		t.Fatal("build tahlil first: ", err)
	}
	folder := t.TempDir()
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$NOTES/arguments\"\npwd > \"$NOTES/folder\"\n/bin/cat > \"$NOTES/input\"\nprintf '%s' \"$ANSWER\"\nexit " + status + "\n"
	if err := os.WriteFile(filepath.Join(folder, "curl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(program, "../..")
	command.Env = []string{"PATH=" + folder, "NOTES=" + folder, "ANSWER=" + answer, "GH_TOKEN=" + token}
	text, err := command.CombinedOutput()
	if _, ended := err.(*exec.ExitError); err != nil && !ended {
		t.Fatal(err)
	}
	notes = map[string]string{}
	for _, name := range []string{"arguments", "folder", "input"} {
		data, err := os.ReadFile(filepath.Join(folder, name))
		if err != nil {
			t.Fatal(err)
		}
		notes[name] = string(data)
	}
	return command.ProcessState.ExitCode(), string(text), notes
}

func TestCurlKeepsTheTokenOutOfItsArguments(t *testing.T) {
	code, output, notes := runWithCurl(t, "0", answer, "secret-token")
	if code != 0 {
		t.Fatalf("status %d: %s", code, output)
	}
	// Exact, because `-q` only works as the first argument, and any argument can be seen by other users.
	if notes["arguments"] != "-q\n--config\n-\n" {
		t.Errorf("arguments: %q", notes["arguments"])
	}
	if notes["folder"] != "/\n" {
		t.Errorf("curl runs in %q", notes["folder"])
	}
	for _, line := range []string{"max-filesize = 33554432", "proto = \"=https\"", "header = \"Authorization: Bearer secret-token\"", "url = \"https://api.github.com/repos/anomalyco/blood/security-advisories?per_page=100\""} {
		if !strings.Contains(notes["input"], line+"\n") {
			t.Errorf("curl does not get %s", line)
		}
	}
	if strings.Contains(notes["input"], "location") {
		t.Error("curl follows redirects")
	}
}

func TestAnAnswerThatWasCutOffIsAnError(t *testing.T) {
	for _, status := range []string{"18", "28", "63", "1"} {
		if code, output, _ := runWithCurl(t, status, answer, "secret-token"); code != 1 {
			t.Errorf("curl ends with %s, tahlil with %d: %s", status, code, output)
		}
	}
}

func TestATokenIsOnlySuggestedWithoutOne(t *testing.T) {
	limited := "HTTP/2 403 \r\nx-ratelimit-remaining: 0\r\nx-ratelimit-reset: 1798376926\r\n\r\n{}"
	for _, token := range []string{"", "secret-token"} {
		code, output, _ := runWithCurl(t, "0", limited, token)
		if code != 1 || !strings.Contains(output, "until 2026-12-27 13:09 UTC") || strings.Contains(output, "Set GITHUB_TOKEN") != (token == "") {
			t.Errorf("token %q: status %d: %s", token, code, output)
		}
	}
}

func TestAnErrorCannotSteerTheTerminal(t *testing.T) {
	program, err := filepath.Abs("../../tahlil")
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(t.TempDir(), "a\x1b[2Jb")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "package.blood"), []byte("Package { toolchain: \"new\" }"), 0o644); err != nil {
		t.Fatal(err)
	}
	text, err := exec.Command(program, folder).CombinedOutput()
	if err == nil || strings.Contains(string(text), "\x1b") || !strings.Contains(string(text), "a?[2Jb") {
		t.Errorf("%v: %q", err, text)
	}
}
