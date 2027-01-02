package core

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

type Repository struct {
	Host         string
	Organization string
	Name         string
}

// ParseOrigin shows no part of the address in what it refuses, because any part may be of a credential.
func ParseOrigin(origin string) (Repository, error) {
	repository, err := parseOrigin(origin)
	if err != nil {
		return Repository{}, fmt.Errorf("the address of the remote origin, which git remote get-url origin shows, cannot name the repository: %w", err)
	}
	return repository, nil
}

func parseOrigin(origin string) (Repository, error) {
	host, path, err := splitOrigin(origin)
	if err != nil {
		return Repository{}, err
	}
	if host == "" {
		return Repository{}, errors.New("it has no host")
	}
	segments := strings.Split(strings.TrimSuffix(strings.Trim(path, "/"), ".git"), "/")
	if len(segments) < 2 {
		return Repository{}, errors.New("its path does not have an organization and a repository")
	}
	for _, segment := range segments {
		if strings.Contains(segment, "@") {
			return Repository{}, errors.New("its path has an @, as when a credential is not written as an address needs")
		}
		if err := checkFolderName(segment); err != nil {
			return Repository{}, fmt.Errorf("a part of its path cannot be a folder name: %w", err)
		}
	}
	last := len(segments) - 1
	return Repository{
		Host:         host,
		Organization: strings.Join(segments[:last], "/"),
		Name:         segments[last],
	}, nil
}

// isFolder tells an address as git does: it is of another machine only as a URL, or with a colon before the first slash.
func isFolder(origin string) bool {
	if scheme, _, isURL := strings.Cut(origin, "://"); isURL {
		return scheme == "file"
	}
	beforeSlash, _, _ := strings.Cut(origin, "/")
	return origin != "" && (filepath.VolumeName(origin) != "" || !strings.Contains(beforeSlash, ":"))
}

func splitOrigin(origin string) (host, path string, err error) {
	if strings.Contains(origin, "://") {
		parsed, err := url.Parse(origin)
		if err != nil {
			return "", "", errors.New("it is not a valid URL")
		}
		if parsed.Scheme != "https" && parsed.Scheme != "ssh" {
			return "", "", errors.New("its scheme is neither https nor ssh")
		}
		return parsed.Hostname(), parsed.Path, nil
	}
	userAndHost, path, found := strings.Cut(origin, ":")
	if !found || strings.Contains(userAndHost, "/") {
		return "", "", errors.New("it is neither a URL nor in the form user@host:path")
	}
	return userAndHost[strings.LastIndex(userAndHost, "@")+1:], path, nil
}
