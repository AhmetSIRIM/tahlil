package main

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var client = &http.Client{Timeout: time.Minute}

// maxProject limits what an archive may unpack to.
const maxProject = 200 << 20

// advisoriesPerPage is the most that GitHub allows.
const advisoriesPerPage = 100

// dates remembers when the advisories of each repository were published.
type dates map[string]map[string]time.Time

func newDates() dates { return dates{} }

// of gives the zero time for an advisory that GitHub does not list.
func (d dates) of(repository, id string) (time.Time, error) {
	if _, asked := d[repository]; !asked {
		answer, err := publicationDates(repository)
		if err != nil {
			return time.Time{}, err
		}
		d[repository] = answer
	}
	return d[repository][id], nil
}

// publicationDates asks GitHub itself, so that a mistake of tahlil cannot excuse itself.
func publicationDates(repository string) (map[string]time.Time, error) {
	request, err := http.NewRequest("GET", "https://api.github.com/repos/"+repository+"/security-advisories?per_page="+strconv.Itoa(advisoriesPerPage), nil)
	if err != nil {
		return nil, err
	}
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub answers with %s for the advisories of %s", response.Status, repository)
	}
	var advisories []struct {
		ID        string    `json:"ghsa_id"`
		Published time.Time `json:"published_at"`
	}
	if err := json.NewDecoder(response.Body).Decode(&advisories); err != nil {
		return nil, err
	}
	if len(advisories) == advisoriesPerPage {
		return nil, fmt.Errorf("%s has more advisories than one page holds", repository)
	}
	found := map[string]time.Time{}
	for _, a := range advisories {
		found[a.ID] = a.Published
	}
	return found, nil
}

var (
	repositoryName = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9_][A-Za-z0-9._-]*$`)
	commitName     = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// fetch downloads a project at a commit, unless it is there already, and returns its folder.
func fetch(cache, repository, commit string) (string, error) {
	if !repositoryName.MatchString(repository) || !commitName.MatchString(commit) {
		return "", errors.New("needs a repository as owner/name and a full commit")
	}
	target, err := filepath.Abs(filepath.Join(cache, strings.ReplaceAll(repository, "/", "_")+"-"+commit))
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(target); err == nil {
		return target, nil
	}
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return "", err
	}
	partial, err := os.MkdirTemp(cache, "partial-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(partial)
	response, err := client.Get("https://codeload.github.com/" + repository + "/tar.gz/" + commit)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the download ends with %s", response.Status)
	}
	if err := unpack(response.Body, partial); err != nil {
		return "", err
	}
	return target, os.Rename(partial, target)
}

// unpack writes the plain files of an archive below a folder, without the folder that GitHub puts around them.
// Links are left out: a project comes from a stranger, and a link could lead out of the folder.
func unpack(archive io.Reader, folder string) error {
	unzipped, err := gzip.NewReader(archive)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return err
	}
	defer root.Close()
	files := tar.NewReader(unzipped)
	left := int64(maxProject)
	for {
		entry, err := files.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		_, name, inside := strings.Cut(entry.Name, "/")
		if !inside || name == "" || entry.Typeflag != tar.TypeReg {
			continue
		}
		if left -= entry.Size; left < 0 {
			return errors.New("the project is too large")
		}
		if err := root.MkdirAll(filepath.Dir(filepath.FromSlash(name)), 0o755); err != nil {
			return err
		}
		file, err := root.Create(filepath.FromSlash(name))
		if err != nil {
			return err
		}
		if _, err := io.Copy(file, files); err != nil {
			file.Close()
			return err
		}
		if err := file.Close(); err != nil {
			return err
		}
	}
}
