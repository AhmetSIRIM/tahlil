// Command verify runs tahlil on real projects and compares its answers with the expected ones.
//
//	go run ./cmd/verify -tahlil ./tahlil -cache FOLDER testdata/projects.json
//
// Advisories that were published after the answers were recorded are printed, but are no failure.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

type expectations struct {
	Recorded time.Time `json:"recorded"`
	Projects []project `json:"projects"`
}

type project struct {
	// Repository is empty for an example that is part of this repository.
	Repository string `json:"repository"`
	Commit     string `json:"commit"`
	// Folder is where tahlil runs in the project. Empty means at the top.
	Folder string `json:"folder"`
	// Permissions runs "tahlil permissions" instead of the search for vulnerabilities.
	Permissions bool `json:"permissions"`
	// Since is a commit of the repository, or a file next to the example, with the older package.lock to compare.
	Since  string `json:"since"`
	Status int    `json:"status"`
	// Says is a part of what tahlil prints.
	Says            string   `json:"says"`
	Vulnerabilities []string `json:"vulnerabilities"`
	// Unclear are the advisories that tahlil cannot compare.
	Unclear []string `json:"unclear"`
}

func main() {
	log.SetFlags(0)
	tahlil := flag.String("tahlil", "./tahlil", "path of tahlil")
	cache := flag.String("cache", "", "folder for the downloaded projects")
	flag.Parse()
	if flag.NArg() != 1 || *cache == "" {
		log.Fatal("usage: verify [-tahlil PATH] -cache FOLDER projects.json")
	}
	if err := verify(*tahlil, *cache, flag.Arg(0)); err != nil {
		log.Fatal(err)
	}
}

func verify(tahlil, cache, list string) error {
	data, err := os.ReadFile(list)
	if err != nil {
		return err
	}
	var want expectations
	if err := json.Unmarshal(data, &want); err != nil {
		return fmt.Errorf("%s: %w", list, err)
	}
	if len(want.Projects) == 0 {
		return fmt.Errorf("%s names no projects", list)
	}
	program, err := filepath.Abs(tahlil)
	if err != nil {
		return err
	}
	dates := newDates()
	failed := 0
	for _, p := range want.Projects {
		folder := "."
		if p.Repository != "" {
			if folder, err = fetch(cache, p.Repository, p.Commit); err != nil {
				return fmt.Errorf("%s: %w", p.Repository, err)
			}
		}
		folder = filepath.Join(folder, filepath.FromSlash(p.Folder))
		arguments, err := p.arguments(cache, folder)
		if err != nil {
			return fmt.Errorf("%s: %w", name(p), err)
		}
		status, output, err := run(program, arguments)
		if err != nil {
			return err
		}
		later, problems, err := judge(p, status, output, want.Recorded, dates.of)
		if err != nil {
			return err
		}
		for _, id := range later {
			fmt.Printf("note  %s: %s was published later\n", name(p), id)
		}
		if len(problems) == 0 {
			fmt.Printf("ok    %s\n", name(p))
			continue
		}
		failed++
		fmt.Printf("FAIL  %s: %s\n%s\n", name(p), strings.Join(problems, "; "), output)
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d projects have another answer than expected", failed, len(want.Projects))
	}
	return nil
}

func name(p project) string { return strings.Trim(p.Repository+"/"+p.Folder, "/") }

// arguments is the command line for tahlil.
func (p project) arguments(cache, folder string) ([]string, error) {
	if !p.Permissions {
		return []string{folder}, nil
	}
	if p.Since == "" {
		return []string{"permissions", folder}, nil
	}
	lock := filepath.Join(folder, p.Since)
	if p.Repository != "" {
		older, err := fetch(cache, p.Repository, p.Since)
		if err != nil {
			return nil, err
		}
		lock = filepath.Join(older, filepath.FromSlash(p.Folder), "package.lock")
	}
	return []string{"permissions", "--since", lock, folder}, nil
}

func run(program string, arguments []string) (int, string, error) {
	output, err := exec.Command(program, arguments...).CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return 0, "", err
	}
	if exit != nil {
		return exit.ExitCode(), string(output), nil
	}
	return 0, string(output), nil
}

// An advisory in the report. Only sure ones have a number.
var reported = regexp.MustCompile(`(?m)^(Vulnerability #\d+: )?(GHSA-[a-z0-9-]+) \(.*\n.*\n  More info: https://github\.com/([^/\n]+/[^/\n]+)/security/`)

// judge compares one answer. It returns the advisories that are newer than the recorded answer, and what is wrong.
func judge(p project, status int, output string, recorded time.Time, published func(repository, id string) (time.Time, error)) (later, problems []string, err error) {
	wantStatus := p.Status
	seen := map[string]bool{}
	for _, match := range reported.FindAllStringSubmatch(output, -1) {
		sure, id, repository := match[1] != "", match[2], match[3]
		seen[id] = true
		if sure && slices.Contains(p.Vulnerabilities, id) || !sure && slices.Contains(p.Unclear, id) {
			continue
		}
		at, err := published(repository, id)
		if err != nil {
			return nil, nil, err
		}
		if !at.After(recorded) {
			problems = append(problems, "did not expect "+strings.TrimSpace(match[0][:strings.Index(match[0], "(")]))
			continue
		}
		later = append(later, id)
		if sure {
			wantStatus = 3
		}
	}
	for _, id := range slices.Concat(p.Vulnerabilities, p.Unclear) {
		if !seen[id] {
			problems = append(problems, "did not find "+id)
		}
	}
	if status != wantStatus {
		problems = append(problems, fmt.Sprintf("status %d instead of %d", status, wantStatus))
	}
	if !strings.Contains(output, p.Says) {
		problems = append(problems, fmt.Sprintf("does not say %q", p.Says))
	}
	return later, problems, nil
}
