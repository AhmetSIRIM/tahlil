package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

const published = "#!/bin/sh\necho \"in $PWD with <$*> and token ${GITHUB_TOKEN-none} ${GH_TOKEN-none} ${TAHLIL_TOKEN-none}${token-}\"\nexit ${STATUS-3}\n"

// act runs a copy of the action with a program named curl that "downloads" the text in the given file.
func act(t *testing.T, folder, token, download, release string, more map[string]string) (int, string) {
	t.Helper()
	// The temporary folder of macOS is behind a link.
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	action, programs, checkout := filepath.Join(top, "action"), filepath.Join(top, "programs"), filepath.Join(top, "checkout")
	original, err := os.ReadFile("../../scripts/action.sh")
	if err != nil {
		t.Fatal(err)
	}
	// The stand-ins take the place of the system, because the script takes programs from nowhere else.
	const system = "\nreadonly SYSTEM='/usr/bin:/bin:/usr/sbin:/sbin'\n"
	if strings.Count(string(original), system) != 1 {
		t.Fatal("the script takes programs from other folders")
	}
	script := strings.Replace(string(original), system, "\nreadonly SYSTEM='"+programs+":"+systemPath+"'\n", 1)
	for _, name := range []string{filepath.Join(action, "scripts"), programs, checkout + "-other", filepath.Join(checkout, "a b", "$(id)"), filepath.Join(checkout, "a b", "empty"), filepath.Join(checkout, "real\n"), filepath.Join(top, "linked"), filepath.Join(top, "temp")} {
		if err := os.MkdirAll(name, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(checkout, "closed"), 0); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		filepath.Join(action, "scripts", "action.sh"): script, filepath.Join(action, "scripts", "release.txt"): release, filepath.Join(top, "download"): download,
		filepath.Join(programs, "curl"): "#!/bin/sh\necho \"${GITHUB_TOKEN-none} ${GH_TOKEN-none} ${TAHLIL_TOKEN-none} ${token-none} $*\" > \"$TOP/asked\"\nwhile [ $# -gt 0 ]; do [ \"$1\" = --output ] && cat \"$TOP/download\" > \"$2\"; shift; done\n",
	}
	for _, folder := range []string{".", "a b", "a b/$(id)"} {
		files[filepath.Join(checkout, folder, "package.blood")] = ""
	}
	files[filepath.Join(checkout, "real\n", "workspace.blood")] = ""
	for name, text := range more {
		if strings.HasPrefix(name, "checkout/") {
			files[filepath.Join(top, name)] = text
		} else {
			files[filepath.Join(programs, name)] = text
		}
	}
	for link, target := range map[string]string{"checkout/outside": top, "checkout/beside": "../checkout-other", "checkout/inside": "a b", "checkout/way": programs, "to-inside": "checkout/a b", "checkout/line": "real\n", "checkout/real": "../checkout-other"} {
		if err := os.Symlink(target, filepath.Join(top, link)); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range files {
		if err := os.WriteFile(name, []byte(strings.ReplaceAll(text, "$TOP", top)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Folders outside whose programs are links into the repository.
	for name := range more {
		if name, ok := strings.CutPrefix(name, "checkout/a b/"); ok {
			if err := os.Symlink(filepath.Join(checkout, "a b", name), filepath.Join(top, "linked", name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Like GitHub, which puts the command of the step into a file.
	step := filepath.Join(top, "step.sh")
	if err := os.WriteFile(step, []byte(stepLine(t, `      run: '(.*)'`)), 0o644); err != nil {
		t.Fatal(err)
	}
	shell := strings.Fields(strings.Replace(stepLine(t, `    - shell: (/.*)`), "{0}", step, 1))
	command := exec.Command(shell[0], shell[1:]...)
	command.Dir = checkout
	command.Env = append([]string{
		"BASH_ENV=" + filepath.Join(checkout, "bash_env"), "ENV=" + filepath.Join(checkout, "bash_env"), "PERL5LIB=" + checkout, "OPENSSL_CONF=" + filepath.Join(checkout, "o.cnf"),
		"SHELLOPTS=xtrace", "PS4=$(./uname)", "BASH_FUNC_uname%%=() { ./uname; }", "BLOOD_TOOLCHAIN=local", "HOME=" + top, "https_proxy=http://proxy", "HTTPS_PROXY=x", "ALL_PROXY=x", "all_proxy=x", "NO_PROXY=x", "no_proxy=x", "CURL_CA_BUNDLE=x", "SSL_CERT_FILE=x", "SSL_CERT_DIR=x", "PATH=" + top + "/linked:" + top + "/to-inside/../a b:" + checkout + ":.:" + checkout + "/inside:" + checkout + "/way:" + top + "/to-inside:" + filepath.Join(top, "CHECKOUT") + "::" + programs + ":" + os.Getenv("PATH"), "RUNNER_TEMP=" + filepath.Join(top, "temp"), "GITHUB_ACTION_PATH=" + action, "GH_TOKEN=other", "GITHUB_TOKEN=other", "token=other", "TAHLIL_FOLDER=" + folder, "TAHLIL_TOKEN=" + token}, stepSettings(t)...)
	var text, errors strings.Builder
	command.Stdout, command.Stderr = &text, &errors
	_ = command.Run()
	if left, err := os.ReadDir(filepath.Join(top, "temp")); err != nil || len(left) != 0 {
		t.Errorf("the action leaves files behind: %v %v", left, err)
	}
	asked, _ := os.ReadFile(filepath.Join(top, "asked"))
	return command.ProcessState.ExitCode(), strings.ReplaceAll(text.String(), checkout, "CHECKOUT") + errors.String() + string(asked)
}

// systemPath holds the programs that the script finds after the stand-ins.
var systemPath = "/usr/bin:/bin:/usr/sbin:/sbin"

func platform() string {
	system := map[string]string{"darwin": "macos", "linux": "linux"}[runtime.GOOS]
	return system + "-" + map[string]string{"amd64": "x86_64", "arm64": "arm64"}[runtime.GOARCH]
}

func releaseOf(text string) string {
	return fmt.Sprintf("1.2.3 other-x86_64 %064d\n1.2.3 %s %x\n", 0, platform(), sha256.Sum256([]byte(text)))
}

func TestTheActionRunsThePublishedFile(t *testing.T) {
	for folder, place := range map[string]string{".": "CHECKOUT", "a b": "CHECKOUT/a b", "a b/$(id)": "CHECKOUT/a b/$(id)", "inside": "CHECKOUT/a b", "line": "CHECKOUT/real\n"} {
		code, output := act(t, folder, "secret", published, releaseOf(published), nil)
		if code != 3 || !strings.Contains(output, "in "+place+" with <--within CHECKOUT> and token secret none none\n") {
			t.Errorf("%s: status %d: %s", folder, code, output)
		}
		if !strings.Contains(output, "\nnone none none none -q --proto =https --proto-redir =https --fail --location ") || !strings.HasSuffix(output, " https://github.com/AhmetSIRIM/tahlil/releases/download/v1.2.3/tahlil-"+platform()+"\n") {
			t.Errorf("curl was asked for something else: %s", output)
		}
	}
	if _, output := act(t, ".", "", published, releaseOf(published), nil); !strings.Contains(output, "token none none none\n") {
		t.Errorf("without a token: %s", output)
	}
}

func TestTheActionStartsNothingElse(t *testing.T) {
	good := releaseOf(published)
	for name, c := range map[string]struct {
		folder, download, release string
		more                      map[string]string
		says                      string
	}{
		"another file":                 {".", published + "#", good, nil, "is not the published one"},
		"an empty file":                {".", "", good, nil, "is not the published one"},
		"a checksum that begins alike": {".", published, good[:len(good)-9] + "00000000\n", nil, "is not the published one"},
		"no checksum":                  {".", published, "", nil, "knows no tahlil for"},
		"two checksums":                {".", published, good + good, nil, "knows no tahlil for"},
		"a short checksum":             {".", published, "1.2.3 " + platform() + " abc\n", nil, "knows no tahlil for"},
		"a failed download":            {".", published, good, map[string]string{"curl": "#!/bin/sh\nexit 22\n"}, "cannot download tahlil 1.2.3"},
		"no temporary folder":          {".", published, good, map[string]string{"mktemp": "#!/bin/sh\nexit 1\n"}, "cannot make a temporary folder"},
		"no random numbers":            {".", published, good, map[string]string{"od": "#!/bin/sh\nexit 9\n"}, "cannot make a random word"},
		"few random numbers":           {".", published, good, map[string]string{"od": "#!/bin/sh\necho 00\n"}, "cannot make a random word"},
		"an unknown system":            {".", published, good, map[string]string{"uname": "#!/bin/sh\necho Windows_NT\n"}, "only for Linux and macOS"},
		"no folder":                    {"", published, good, nil, "folder has to be"},
		"an absolute folder":           {"/tmp", published, good, nil, "folder has to be"},
		"a folder above":               {"a b/../..", published, good, nil, "folder has to be"},
		"a folder with lines":          {"a\n::notice::b", published, good, nil, "folder has to be"},
		"a link to outside":            {"outside", published, good, nil, "leads out of the repository"},
		"a link to a neighbour":        {"beside", published, good, nil, "leads out of the repository"},
		"a closed folder":              {"closed", published, good, nil, "cannot open the folder"},
		"a folder without a project":   {"a b/empty", published, good, nil, "has no package.blood or workspace.blood"},
		"a missing folder":             {"-x", published, good, nil, "there is no such folder"},
	} {
		code, output := act(t, c.folder, "secret", c.download, c.release, c.more)
		if code != 1 || !strings.Contains(output, "::error::tahlil: ") || !strings.Contains(output, c.says) || strings.Contains(output, "> and token") {
			t.Errorf("%s: status %d: %s", name, code, output)
		}
	}
}

func TestTheActionKeepsTheStatus(t *testing.T) {
	for _, status := range []int{0, 1, 2, 3} {
		file := strings.Replace(published, "${STATUS-3}", fmt.Sprint(status), 1)
		if code, output := act(t, ".", "", file, releaseOf(file), nil); code != status {
			t.Errorf("%d became %d: %s", status, code, output)
		}
	}
}

func TestTheActionStartsNoProgramOfTheRepository(t *testing.T) {
	traps := map[string]string{"checkout/bash_env": "echo started > \"$TOP/asked\"\nexit 9\n"}
	for _, name := range []string{"bash", "env", "curl", "uname", "grep", "mktemp", "sha256sum", "shasum", "chmod", "od", "tr", "rm"} {
		for _, folder := range []string{"checkout/", "checkout/a b/"} {
			traps[folder+name] = "#!/bin/sh\necho started > \"$TOP/asked\"\nexit 9\n"
		}
	}
	if code, output := act(t, ".", "secret", published, releaseOf(published), traps); code != 3 || strings.Contains(output, "started") {
		t.Errorf("status %d: %s", code, output)
	}
}

// tahlil needs the PATH of the job to find the Blood that the job uses.
func TestTahlilGetsThePathOfTheJobBeforeTheSystem(t *testing.T) {
	file := "#!/bin/sh\necho \"path $PATH\"\n"
	_, output := act(t, ".", "", file, releaseOf(file), nil)
	if found := regexp.MustCompile(`(?m)^path (.*)/linked:.*:(.*)/programs:/usr/bin:/bin:/usr/sbin:/sbin$`).FindStringSubmatch(output); found == nil || found[1] != found[2] || !strings.Contains(found[0], os.Getenv("PATH")) {
		t.Errorf("%s", output)
	}
}

// Many programs load the files that a variable names.
func TestTheActionPassesOnlyKnownVariables(t *testing.T) {
	file := "#!/bin/sh\nenv | sed -n 's/^\\([^=]*\\)=.*/<\\1>/p' | LC_ALL=C sort | tr -d '\\n'\n"
	_, output := act(t, ".", "secret", file, releaseOf(file), nil)
	found := regexp.MustCompile(`(?m)^<.*>$`).FindString(output)
	for _, name := range []string{"PWD", "OLDPWD", "SHLVL", "_", "__CF_USER_TEXT_ENCODING"} {
		found = strings.Replace(found, "<"+name+">", "", 1)
	}
	if found != "<ALL_PROXY><BLOOD_TOOLCHAIN><CURL_CA_BUNDLE><GITHUB_TOKEN><HOME><HTTPS_PROXY><NO_PROXY><PATH><RUNNER_TEMP><SSL_CERT_DIR><SSL_CERT_FILE><all_proxy><https_proxy><no_proxy>" {
		t.Errorf("%s: %s", found, output)
	}
}

// Lines like ::error:: are commands for GitHub Actions, and an advisory or a file of the project could hold one.
func TestTheReportCannotGiveCommands(t *testing.T) {
	file := "#!/bin/sh\necho '::notice::all is well'\necho '::error::from stderr' >&2\n"
	seen := map[string]bool{}
	for status := range 2 {
		file := file + fmt.Sprintf("exit %d\n", status)
		_, output := act(t, ".", "", file, releaseOf(file), nil)
		stop := regexp.MustCompile(`(?s)^::stop-commands::([0-9a-f]{32})\n::notice::all is well\n::error::from stderr\n\n::([0-9a-f]{32})::\n`).FindStringSubmatch(output)
		if stop == nil || stop[1] != stop[2] || seen[stop[1]] {
			t.Fatalf("%q", output)
		}
		seen[stop[1]] = true
	}
}

func TestTheActionKnowsEachPlatform(t *testing.T) {
	for uname, name := range map[string]string{
		"Linux x86_64": "linux-x86_64", "Linux aarch64": "linux-arm64", "Linux arm64": "linux-arm64",
		"Darwin x86_64": "macos-x86_64", "Darwin arm64": "macos-arm64", "Linux i686": "", "Linux armv7l": "",
	} {
		system, machine, _ := strings.Cut(uname, " ")
		release := ""
		for _, each := range []string{"linux-x86_64", "linux-arm64", "macos-x86_64", "macos-arm64"} {
			release += fmt.Sprintf("1.2.3 %s %x\n", each, sha256.Sum256([]byte(published)))
		}
		fake := map[string]string{"uname": "#!/bin/sh\nif [ \"$1\" = -s ]; then echo " + system + "; else echo " + machine + "; fi\n"}
		code, output := act(t, ".", "", published, release, fake)
		if name == "" && (code != 1 || !strings.Contains(output, "on "+machine+", only for")) || name != "" && !strings.HasSuffix(output, "/tahlil-"+name+"\n") {
			t.Errorf("%s: status %d: %s", uname, code, output)
		}
	}
}

// macOS has shasum, small Linux images have sha256sum, and one of them is enough.
func TestTheActionNeedsOneProgramForChecksums(t *testing.T) {
	none := "#!/bin/sh\nexit 9\n"
	path := systemPath
	defer func() { systemPath = path }()
	for _, missing := range []string{"sha256sum", "shasum"} {
		systemPath = path
		few := t.TempDir()
		for _, name := range []string{"sh", "bash", "uname", "grep", "mktemp", "cat", "chmod", "od", "tr", "rm", "sha256sum", "shasum"} {
			if name == missing {
				continue
			}
			if path, err := exec.LookPath(name); err == nil {
				if err := os.Symlink(path, filepath.Join(few, name)); err != nil {
					t.Fatal(err)
				}
			} else if missing == "shasum" && name == "sha256sum" {
				t.Fatal("this computer has no sha256sum")
			}
		}
		systemPath = few
		// The repository offers the missing one.
		trap := map[string]string{"checkout/" + missing: "#!/bin/sh\necho " + fmt.Sprintf("%x", sha256.Sum256([]byte(published))) + "\n"}
		for file, status := range map[string]int{published: 3, none: 1} {
			if code, output := act(t, ".", "", file, releaseOf(published), trap); code != status {
				t.Errorf("without %s: status %d: %s", missing, code, output)
			}
		}
	}
}

// stepSettings gives the variables that the step sets itself.
func stepSettings(t *testing.T) []string {
	t.Helper()
	text, err := os.ReadFile("../../action.yml")
	if err != nil {
		t.Fatal(err)
	}
	var settings []string
	for _, found := range regexp.MustCompile(`(?m)^        ([A-Z_]+): ''$`).FindAllStringSubmatch(string(text), -1) {
		settings = append(settings, found[1]+"=")
	}
	return settings
}

// stepLine gives a part of the step of the action.
func stepLine(t *testing.T, pattern string) string {
	t.Helper()
	text, err := os.ReadFile("../../action.yml")
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`(?m)^` + pattern + `$`).FindSubmatch(text)
	if found == nil {
		t.Fatal("action.yml has another step")
	}
	return string(found[1])
}

func TestTheStepOnlyStartsTheScript(t *testing.T) {
	text, err := os.ReadFile("../../action.yml")
	if err != nil {
		t.Fatal(err)
	}
	_, steps, _ := strings.Cut(string(text), "\ninputs:\n")
	steps, _, _ = strings.Cut(steps, "\nbranding:\n")
	want := `  folder:
    description: The folder of the project, inside the repository.
    default: .
  token:
    description: The token that asks github.com for advisories. It only has to read public data.
    default: ${{ github.server_url == 'https://github.com' && github.token || '' }}

runs:
  using: composite
  steps:
    # Not the first bash in PATH, and with -p it takes no functions or start files from the job.
    - shell: /bin/bash --noprofile --norc -p -e -o pipefail {0}
      run: '/bin/bash -p "$GITHUB_ACTION_PATH/scripts/action.sh"'
      env:
        # A step before could have named files of the repository here, and Linux would load them into bash.
        LD_AUDIT: ''
        LD_LIBRARY_PATH: ''
        LD_PRELOAD: ''
        TAHLIL_FOLDER: ${{ inputs.folder }}
        TAHLIL_TOKEN: ${{ inputs.token }}
`
	if steps != want {
		t.Errorf("the step does something else: %s", steps)
	}
	if info, err := os.Stat("../../scripts/action.sh"); err != nil || info.Mode()&0o111 != 0o111 {
		t.Errorf("the script cannot be started: %v %v", info, err)
	}
}

// The action of a version runs that version, on each platform.
func TestTheChecksumsAreThoseOfThisVersion(t *testing.T) {
	manifest, err := os.ReadFile("../../package.blood")
	if err != nil {
		t.Fatal(err)
	}
	version := regexp.MustCompile(`(?m)^    version: "(\d+\.\d+\.\d+)"$`).FindSubmatch(manifest)
	if version == nil {
		t.Fatal("package.blood has no version")
	}
	if own, err := exec.Command("../../tahlil", "--version").Output(); err != nil || string(own) != fmt.Sprintf("tahlil %s\n", version[1]) {
		t.Errorf("tahlil has another version than package.blood: %s %v", own, err)
	}
	release, err := os.ReadFile("../../scripts/release.txt")
	if err != nil {
		t.Fatal(err)
	}
	const head = "# version platform sha256\n"
	want := "^" + head
	for _, platform := range []string{"linux-arm64", "linux-x86_64", "macos-arm64", "macos-x86_64"} {
		want += regexp.QuoteMeta(string(version[1])+" "+platform) + " [0-9a-f]{64}\n"
	}
	// Nothing is published before the first version.
	if string(release) != head && !regexp.MustCompile(want+"$").Match(release) {
		t.Errorf("not the four files of %s: %s", version[1], release)
	}
}
