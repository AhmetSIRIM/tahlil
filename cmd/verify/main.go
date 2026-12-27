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
	Repository string `json:"repository"`
	Commit     string `json:"commit"`
	// Folder is where tahlil runs in the project. Empty means at the top.
	Folder string `json:"folder"`
	Status int    `json:"status"`
	// Says is a part of what tahlil prints.
	Says            string   `json:"says"`
	Vulnerabilities []string `json:"vulnerabilities"`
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
	published, err := publicationDates("anomalyco/blood")
	if err != nil {
		return err
	}
	failed := 0
	for _, p := range want.Projects {
		folder, err := fetch(cache, p.Repository, p.Commit)
		if err != nil {
			return fmt.Errorf("%s: %w", p.Repository, err)
		}
		status, output, err := run(program, filepath.Join(folder, filepath.FromSlash(p.Folder)))
		if err != nil {
			return err
		}
		later, problems := judge(p, status, output, want.Recorded, published)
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

func name(p project) string { return strings.TrimSuffix(p.Repository+"/"+p.Folder, "/") }

func run(program, folder string) (int, string, error) {
	output, err := exec.Command(program, folder).CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return 0, "", err
	}
	if exit != nil {
		return exit.ExitCode(), string(output), nil
	}
	return 0, string(output), nil
}

var found = regexp.MustCompile(`(?m)^Vulnerability #\d+: (GHSA-[a-z0-9-]+) `)

// judge compares one answer. It returns the advisories that are newer than the recorded answer, and what is wrong.
func judge(p project, status int, output string, recorded time.Time, published map[string]time.Time) (later, problems []string) {
	var ids []string
	for _, match := range found.FindAllStringSubmatch(output, -1) {
		ids = append(ids, match[1])
	}
	for _, id := range ids {
		if slices.Contains(p.Vulnerabilities, id) {
			continue
		}
		if at, known := published[id]; known && at.After(recorded) {
			later = append(later, id)
		} else {
			problems = append(problems, "did not expect "+id)
		}
	}
	for _, id := range p.Vulnerabilities {
		if !slices.Contains(ids, id) {
			problems = append(problems, "did not find "+id)
		}
	}
	if len(later) > 0 && p.Status == 0 {
		// The new advisory turns a clean answer into another one.
		if status != 3 {
			problems = append(problems, fmt.Sprintf("status %d instead of 3", status))
		}
		return later, problems
	}
	if status != p.Status {
		problems = append(problems, fmt.Sprintf("status %d instead of %d", status, p.Status))
	}
	if !strings.Contains(output, p.Says) {
		problems = append(problems, fmt.Sprintf("does not say %q", p.Says))
	}
	return later, problems
}
