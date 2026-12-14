package core

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

type Repository struct {
	Host         string
	Organization string
	Name         string
}

func ParseOrigin(origin string) (Repository, error) {
	repository, err := parseOrigin(origin)
	if err != nil {
		return Repository{}, fmt.Errorf("origin %q cannot name the repository: %w", origin, err)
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
		if err := checkFolderName(segment); err != nil {
			return Repository{}, fmt.Errorf("segment %q of its path cannot be a folder name: %w", segment, err)
		}
	}
	last := len(segments) - 1
	return Repository{
		Host:         host,
		Organization: strings.Join(segments[:last], "/"),
		Name:         segments[last],
	}, nil
}

func splitOrigin(origin string) (host, path string, err error) {
	if strings.Contains(origin, "://") {
		parsed, err := url.Parse(origin)
		if err != nil {
			return "", "", err
		}
		if parsed.Scheme != "https" && parsed.Scheme != "ssh" {
			return "", "", fmt.Errorf("scheme %q is neither https nor ssh", parsed.Scheme)
		}
		return parsed.Hostname(), parsed.Path, nil
	}
	userAndHost, path, found := strings.Cut(origin, ":")
	if !found || strings.Contains(userAndHost, "/") {
		return "", "", errors.New("it is neither a URL nor in the form user@host:path")
	}
	return userAndHost[strings.LastIndex(userAndHost, "@")+1:], path, nil
}
