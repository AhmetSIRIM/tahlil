package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// split runs tahlil and keeps its two outputs apart.
func (c computer) split(arguments ...string) (stdout, stderr string) {
	c.t.Helper()
	program, err := filepath.Abs("../../tahlil")
	if err != nil {
		c.t.Fatal(err)
	}
	var out, errors strings.Builder
	command := exec.Command(program, arguments...)
	command.Dir, command.Env = c.project, []string{"PATH=" + c.programs}
	command.Stdout, command.Stderr = &out, &errors
	if _, ended := command.Run().(*exec.ExitError); !ended && !command.ProcessState.Success() {
		c.t.Fatal("tahlil did not run")
	}
	return out.String(), errors.String()
}

func TestJSONIsOneDocumentOrNothing(t *testing.T) {
	c := newComputer(t)
	c.write(filepath.Join(c.programs, "blood"), goodBlood)
	for _, arguments := range [][]string{{"--json"}, {"permissions", "--json"}, {"permissions", "--json", "--since", "package.lock"}} {
		text, _ := c.split(arguments...)
		var report struct {
			Format  int
			Command string
			Note    string
		}
		if err := json.Unmarshal([]byte(text), &report); err != nil || report.Format != 1 || report.Command == "" || report.Note == "" {
			t.Errorf("%v: %v: %s", arguments, err, text)
		}
	}
	if err := os.Remove(filepath.Join(c.programs, "blood")); err != nil {
		t.Fatal(err)
	}
	if text, _ := c.split("--json"); !json.Valid([]byte(text)) || !strings.Contains(text, `"result": "incomplete"`) {
		t.Errorf("without a version: %s", text)
	}
	nothing := func(arguments ...string) {
		if text, message := c.split(arguments...); text != "" || !strings.HasPrefix(message, "tahlil: ") {
			t.Errorf("%v: %q, %q", arguments, text, message)
		}
	}
	nothing("--json", "--unknown")
	nothing("--json", "missing")
	nothing("--json", "permissions")
	nothing("permissions", "--json", "--since", "missing")
	c.write(filepath.Join(c.programs, "curl"), "#!/bin/sh\nexit 6\n")
	nothing("--json")
}
