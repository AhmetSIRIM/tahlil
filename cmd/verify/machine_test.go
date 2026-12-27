package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	// Like the real one, it reads its settings before it ends.
	quietCurl = "#!/bin/sh\n/bin/cat > /dev/null\nprintf 'HTTP/2 200 \\r\\n\\r\\n[]'\n"
	goodBlood = "#!/bin/sh\necho 'blood 0.0.25 (store vintage #e480e909)'\n"
	manifest  = `Package { name: "p", deps: [Dep { name: "a", source: .Git { url: "https://github.com/o/r", tag: "v1.0.0" } }] }`
	lock      = `Lock { deps: [LockedDep { name: "a", url: "https://github.com/o/r", version: "0.1.0", hash: "blake3:0000000000000000000000000000000000000000000000000000000000000000", commit: "80dccb9209ebe7b503c067dc830fcbd4aa2e74eb", ref: "refs/tags/v1.0.0" }] }`
)

// a computer has a project that pins no Blood version, and a folder for programs beside it.
type computer struct {
	t                       *testing.T
	project, programs, note string
	token                   string
}

func newComputer(t *testing.T) computer {
	t.Helper()
	top := t.TempDir()
	c := computer{t: t, project: filepath.Join(top, "Project"), programs: filepath.Join(top, "programs"), note: filepath.Join(top, "note")}
	for _, folder := range []string{c.programs, filepath.Join(c.project, "bin"), filepath.Join(c.project, "src")} {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	c.write(filepath.Join(c.project, "package.blood"), manifest)
	c.write(filepath.Join(c.project, "package.lock"), lock)
	c.write(filepath.Join(c.programs, "curl"), quietCurl)
	return c
}

func (c computer) write(path, text string) {
	c.t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		c.t.Fatal(err)
	}
}

func (c computer) link(target, path string) {
	c.t.Helper()
	if err := os.Symlink(target, path); err != nil {
		c.t.Fatal(err)
	}
}

// run starts tahlil inside the project.
func (c computer) run(path string, arguments ...string) (int, string) {
	c.t.Helper()
	program, err := filepath.Abs("../../tahlil")
	if err != nil {
		c.t.Fatal(err)
	}
	command := exec.Command(program, arguments...)
	command.Dir = c.project
	command.Env = []string{"PATH=" + path, "NOTE=" + c.note, "GH_TOKEN=" + c.token}
	text, err := command.CombinedOutput()
	if _, ended := err.(*exec.ExitError); err != nil && !ended {
		c.t.Fatal(err)
	}
	return command.ProcessState.ExitCode(), string(text)
}

func TestTheInstalledBloodIsAskedOutsideOfTheProject(t *testing.T) {
	c := newComputer(t)
	c.write(filepath.Join(c.programs, "blood"), "#!/bin/sh\necho \"$* in $PWD\" > \"$NOTE\"\n/bin/cat >> \"$NOTE\"\necho 'blood 0.0.25 (store vintage #e480e909)'\n")
	code, output := c.run(c.programs)
	if code != 0 || !strings.Contains(output, "Checked Blood 0.0.25 and 1 package.\n") || !strings.Contains(output, filepath.Join(c.programs, "blood")+" says here") {
		t.Fatalf("status %d: %s", code, output)
	}
	if note, err := os.ReadFile(c.note); err != nil || string(note) != "--version in /\n" {
		t.Errorf("%v: %q", err, note)
	}
}

func TestNoProgramOfTheProjectIsStarted(t *testing.T) {
	trap := "#!/bin/sh\necho started > \"$NOTE\"\n"
	for _, name := range []string{"curl", "blood"} {
		for place, prepare := range map[string]func(c computer) string{
			"a folder of the project": func(c computer) string {
				c.write(filepath.Join(c.project, "bin", name), trap)
				return filepath.Join(c.project, "bin")
			},
			"a link to a folder of the project": func(c computer) string {
				c.write(filepath.Join(c.project, "bin", name), trap)
				c.link(filepath.Join(c.project, "bin"), filepath.Join(c.programs, "more"))
				return filepath.Join(c.programs, "more")
			},
			"a link to a program of the project": func(c computer) string {
				c.write(filepath.Join(c.project, "bin", "tool"), trap)
				first := filepath.Join(c.programs, "first")
				if err := os.Mkdir(first, 0o755); err != nil {
					c.t.Fatal(err)
				}
				c.link(filepath.Join(c.project, "bin", "tool"), filepath.Join(first, name))
				return first
			},
			"a link from the project to the outside": func(c computer) string {
				c.write(filepath.Join(c.programs, "tool"), trap)
				c.link(filepath.Join(c.programs, "tool"), filepath.Join(c.project, "bin", name))
				return filepath.Join(c.project, "bin")
			},
			"a link to a folder of the project, and from there to the outside": func(c computer) string {
				c.write(filepath.Join(c.programs, "tool"), trap)
				c.link("../../programs/tool", filepath.Join(c.project, "bin", name))
				c.link(filepath.Join(c.project, "bin"), filepath.Join(c.programs, "more"))
				return filepath.Join(c.programs, "more")
			},
			"a link that the project leads to the outside": func(c computer) string {
				c.write(filepath.Join(c.programs, "tool"), trap)
				c.link(filepath.Join(c.programs, "tool"), filepath.Join(c.project, "bin", "tool"))
				if err := os.Mkdir(filepath.Join(c.programs, "first"), 0o755); err != nil {
					c.t.Fatal(err)
				}
				c.link("../../Project/bin/tool", filepath.Join(c.programs, "first", name))
				return filepath.Join(c.programs, "first")
			},
			"a folder that the project leads to the outside": func(c computer) string {
				outside := filepath.Join(c.programs, "outside")
				if err := os.Mkdir(outside, 0o755); err != nil {
					c.t.Fatal(err)
				}
				c.write(filepath.Join(outside, name), trap)
				c.link(outside, filepath.Join(c.project, "way"))
				c.link(filepath.Join(c.project, "way"), filepath.Join(c.programs, "more"))
				return filepath.Join(c.programs, "more")
			},
			"a link to a folder outside that has a link to a program of the project": func(c computer) string {
				c.write(filepath.Join(c.project, "bin", "tool"), trap)
				other := filepath.Join(c.programs, "other")
				if err := os.Mkdir(other, 0o755); err != nil {
					c.t.Fatal(err)
				}
				c.link("other", filepath.Join(c.programs, "more"))
				c.link("../../Project/bin/tool", filepath.Join(other, name))
				return filepath.Join(c.programs, "more")
			},
			"a way back up": func(c computer) string {
				c.write(filepath.Join(c.project, "bin", name), trap)
				return filepath.Join(c.programs, "..", "Project", "bin")
			},
		} {
			c := newComputer(t)
			code, output := c.run(prepare(c) + ":" + c.programs)
			if code != 1 || !strings.Contains(output, "/Project, which is the project or the Git repository around it") || strings.Contains(output, "No known") {
				t.Errorf("%s in %s: status %d: %s", name, place, code, output)
			}
			if _, err := os.Stat(c.note); err == nil {
				t.Errorf("%s in %s was started", name, place)
			}
		}
	}
}

func TestNoProgramOfTheRepositoryAroundTheProjectIsStarted(t *testing.T) {
	for _, name := range []string{"curl", "blood"} {
		for kind, mark := range map[string]func(c computer, path string){
			"a folder": func(c computer, path string) {
				if err := os.Mkdir(path, 0o755); err != nil {
					c.t.Fatal(err)
				}
			},
			"a file":                func(c computer, path string) { c.write(path, "gitdir: ../elsewhere") },
			"a link":                func(c computer, path string) { c.link(c.programs, path) },
			"a link to nothing":     func(c computer, path string) { c.link("missing", path) },
			"a link without an end": func(c computer, path string) { c.link(".git", path) },
		} {
			c := newComputer(t)
			tools, app := filepath.Join(c.project, "tools"), filepath.Join(c.project, "app")
			for _, folder := range []string{tools, app} {
				if err := os.Mkdir(folder, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			mark(c, filepath.Join(c.project, ".git"))
			for _, file := range []string{"package.blood", "package.lock"} {
				if err := os.Rename(filepath.Join(c.project, file), filepath.Join(app, file)); err != nil {
					t.Fatal(err)
				}
			}
			c.write(filepath.Join(tools, name), "#!/bin/sh\necho started > \"$NOTE\"\n")
			code, output := c.run(tools+":"+c.programs, "app")
			if _, err := os.Stat(c.note); err == nil || code != 1 || !strings.Contains(output, "/Project, which is the project or the Git repository around it") {
				t.Errorf("%s with %s: status %d: %s", name, kind, code, output)
			}
		}
	}
}

// Many tools are installed as a script that looks for its interpreter in PATH.
func TestAScriptOutsideFindsNoProgramOfTheProject(t *testing.T) {
	c := newComputer(t)
	c.write(filepath.Join(c.project, "bin", "helper"), "#!/bin/sh\necho started > \"$NOTE\"\n")
	c.link(filepath.Join(c.project, "bin"), filepath.Join(c.programs, "more"))
	c.write(filepath.Join(c.programs, "curl"), "#!/bin/sh\n/bin/cat > /dev/null\nhelper\nprintf 'HTTP/2 200 \\r\\n\\r\\n[]'\n")
	c.write(filepath.Join(c.programs, "blood"), "#!/bin/sh\nhelper\noutside\necho 'blood 0.0.25'\n")
	c.write(filepath.Join(c.programs, "outside"), "#!/bin/sh\necho found > \"$NOTE.outside\"\n")
	for _, first := range []string{filepath.Join(c.project, "bin"), filepath.Join(c.programs, "more"), "Project/bin", ""} {
		code, output := c.run(first + ":" + c.programs)
		if _, err := os.Stat(c.note); err == nil || code != 0 {
			t.Errorf("%s: status %d, %v: %s", first, code, err, output)
		}
		if _, err := os.Stat(c.note + ".outside"); err != nil {
			t.Errorf("%s: a program beside the script was not found", first)
		}
	}
}

// Without letter case in the file system, this is a second name of the project. With it, there is no such folder.
func TestAnotherLetterCaseDoesNotHideTheProject(t *testing.T) {
	for _, name := range []string{"curl", "blood"} {
		c := newComputer(t)
		c.write(filepath.Join(c.programs, "blood"), goodBlood)
		c.write(filepath.Join(c.project, "bin", name), "#!/bin/sh\necho started > \"$NOTE\"\n")
		_, output := c.run(filepath.Join(filepath.Dir(c.project), "PROJECT", "bin") + ":" + c.programs)
		if _, err := os.Stat(c.note); err == nil {
			t.Errorf("%s was started: %s", name, output)
		}
	}
}

func TestALongChainOfLinksIsFollowed(t *testing.T) {
	c := newComputer(t)
	c.write(filepath.Join(c.programs, "link0"), goodBlood)
	for i := range 20 {
		c.link(fmt.Sprintf("./link%d", i), filepath.Join(c.programs, fmt.Sprintf("link%d", i+1)))
	}
	c.link("link20", filepath.Join(c.programs, "blood"))
	if code, output := c.run(c.programs); code != 0 || !strings.Contains(output, "blood says here") {
		t.Errorf("status %d: %s", code, output)
	}
}

func TestAProgramBesideOrAboveTheProjectIsStarted(t *testing.T) {
	c := newComputer(t)
	for _, folder := range []string{c.project + "-tools", filepath.Dir(c.project)} {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		c.write(filepath.Join(folder, "real"), goodBlood)
		c.link("real", filepath.Join(folder, "blood"))
		if code, output := c.run(folder + ":" + c.programs); code != 0 || !strings.Contains(output, filepath.Join(folder, "blood")+" says here") {
			t.Errorf("%s: status %d: %s", folder, code, output)
		}
	}
}

func TestWithoutCurlThereIsNoResult(t *testing.T) {
	c := newComputer(t)
	c.write(filepath.Join(c.programs, "blood"), goodBlood)
	if err := os.Remove(filepath.Join(c.programs, "curl")); err != nil {
		t.Fatal(err)
	}
	if code, output := c.run(c.programs); code != 1 || output != "tahlil: curl is not installed, and tahlil needs it to ask GitHub\n" {
		t.Errorf("status %d: %s", code, output)
	}
}

// The token is larger than a pipe holds, so tahlil still writes when curl has stopped reading.
func TestACurlThatDoesNotReadItsSettingsIsHeard(t *testing.T) {
	for script, says := range map[string]string{
		"exec 0<&-\necho 'curl: (2) no memory' >&2\nexit 2\n": "cannot reach GitHub: curl: (2) no memory",
		"exec 0<&-\nprintf 'HTTP/2 200 \\r\\n\\r\\n[]'\n":     "cannot run curl: it did not read its settings",
	} {
		c := newComputer(t)
		c.write(filepath.Join(c.programs, "curl"), "#!/bin/sh\n"+script)
		c.token = strings.Repeat("a", 100_000)
		if code, output := c.run(c.programs, "--blood-version", "0.0.25"); code != 1 || output != "tahlil: "+says+"\n" {
			t.Errorf("status %d: %.300s", code, output)
		}
	}
}

func TestAPathThatDependsOnTheFolderIsSkipped(t *testing.T) {
	c := newComputer(t)
	c.write(filepath.Join(c.programs, "blood"), goodBlood)
	for _, name := range []string{"curl", "blood", "bin/curl", "bin/blood"} {
		c.write(filepath.Join(c.project, name), "#!/bin/sh\necho started > \"$NOTE\"\n")
	}
	for _, path := range []string{".:", ":", "bin:", "./bin:"} {
		if code, output := c.run(path + c.programs); code != 0 {
			t.Errorf("%s: status %d: %s", path, code, output)
		}
	}
	if _, err := os.Stat(c.note); err == nil {
		t.Error("a program of the project was started")
	}
}

func TestABloodThatDoesNotAnswerLeavesTheResultOpen(t *testing.T) {
	for name, script := range map[string]string{
		"fails": "#!/bin/sh\necho 'blood 0.0.25'\nexit 1\n", "says something else": "#!/bin/sh\necho hello\n",
		"is killed": "#!/bin/sh\nkill -9 $$\n", "hangs": "#!/bin/sh\nexec /bin/sleep 60\n",
		"hangs behind another program": "#!/bin/sh\n/bin/sleep 60 &\necho 'blood 0.0.25'\nwait\n",
		"steers the terminal":          "#!/bin/sh\nprintf 'blood \\033[2J\\n'\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newComputer(t)
			c.write(filepath.Join(c.programs, "blood"), script)
			begin := time.Now()
			code, output := c.run(c.programs)
			if code != 1 || !strings.Contains(output, "This result is not complete:") || !strings.Contains(output, "Checked only 1 package.") || strings.Contains(output, "\x1b") {
				t.Errorf("status %d: %s", code, output)
			}
			if spent := time.Since(begin); spent > 30*time.Second {
				t.Errorf("tahlil waited %s", spent)
			}
		})
	}
}

func TestNoProgramWithinTheLimitIsStarted(t *testing.T) {
	c := newComputer(t)
	around := filepath.Join(filepath.Dir(c.project), "Around")
	c.project = filepath.Join(around, "app")
	if err := os.MkdirAll(c.project, 0o755); err != nil {
		t.Fatal(err)
	}
	c.write(filepath.Join(c.project, "package.blood"), manifest)
	c.write(filepath.Join(c.project, "package.lock"), lock)
	for _, name := range []string{"curl", "blood"} {
		first := filepath.Join(around, "more", name)
		if err := os.MkdirAll(first, 0o755); err != nil {
			t.Fatal(err)
		}
		c.write(filepath.Join(first, name), "#!/bin/sh\necho started > \"$NOTE\"\n")
		if code, output := c.run(first+":"+c.programs, "--within", around); code != 1 || !strings.Contains(output, "/Around, which is") {
			t.Errorf("%s: status %d: %s", name, code, output)
		}
	}
	if note, err := os.ReadFile(c.note); err == nil {
		t.Errorf("a program was started: %s", note)
	}
}

// A file system can take two spellings for the same name.
func TestAMemberInAnotherSpelling(t *testing.T) {
	c := newComputer(t)
	c.write(filepath.Join(c.project, "workspace.blood"), `Workspace { members: ["SRC"], toolchain: "0.0.25" }`)
	c.write(filepath.Join(c.project, "src", "package.blood"), `Package { name: "s" }`)
	_, err := os.Stat(filepath.Join(c.project, "SRC"))
	same := err == nil
	if code, output := c.run(c.programs, "permissions"); (code == 0) != same {
		t.Errorf("status %d: %s", code, output)
	}
	if err := os.Rename(filepath.Join(c.project, "src"), filepath.Join(c.project, "real")); err != nil {
		t.Fatal(err)
	}
	c.link("real", filepath.Join(c.project, "src"))
	if code, output := c.run(c.programs, "permissions"); code != 1 || strings.Contains(output, "is a link") != same {
		t.Errorf("status %d: %s", code, output)
	}
}

// If one of two names is not ASCII, only the file system knows whether they are the same. U+212A is the Kelvin sign.
func TestALinkInAnotherSpellingOfAWildcard(t *testing.T) {
	for member, link := range map[string]string{"É": "é", "\u212a": "k", "k": "\u212a"} {
		c := newComputer(t)
		c.write(filepath.Join(c.project, "workspace.blood"), `Workspace { members: ["a", "`+member+`/*"], toolchain: "0.0.25" }`)
		for _, folder := range []string{"a", "real/x"} {
			if err := os.MkdirAll(filepath.Join(c.project, folder), 0o755); err != nil {
				t.Fatal(err)
			}
			c.write(filepath.Join(c.project, folder, "package.blood"), `Package { name: "p" }`)
		}
		c.link("real", filepath.Join(c.project, link))
		want := 0
		if _, err := os.Stat(filepath.Join(c.project, member)); err == nil {
			want = 1
		}
		code, output := c.run(c.programs, "permissions")
		if code != want || strings.Contains(output, "this is a link, and Blood refuses it for a member") != (want == 1) {
			t.Errorf("%+q: status %d: %s", member, code, output)
		}
	}
}

// Blood refuses such a package, so leaving it out would hide what it needs.
func TestAPackageInAFolderWithABackslash(t *testing.T) {
	for member, folder := range map[string]string{"**": `x\y`, "d/*": `d/x\y`} {
		c := newComputer(t)
		c.write(filepath.Join(c.project, "workspace.blood"), `Workspace { members: ["`+member+`"], toolchain: "0.0.25" }`)
		if err := os.MkdirAll(filepath.Join(c.project, folder), 0o755); err != nil {
			t.Fatal(err)
		}
		c.write(filepath.Join(c.project, folder, "package.blood"), `Package { name: "x" }`)
		if code, output := c.run(c.programs, "permissions"); code != 1 || !strings.Contains(output, "Blood refuses a package in a folder with this name") {
			t.Errorf("%s: status %d: %s", member, code, output)
		}
	}
}
