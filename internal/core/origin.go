package core

import (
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
	host, path, err := splitOrigin(origin)
	if err != nil {
		return Repository{}, fmt.Errorf("origin %q: %w", origin, err)
	}
	segments := strings.Split(strings.TrimSuffix(strings.Trim(path, "/"), ".git"), "/")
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
		return parsed.Hostname(), parsed.Path, nil
	}
	userAndHost, path, _ := strings.Cut(origin, ":")
	return userAndHost[strings.LastIndex(userAndHost, "@")+1:], path, nil
}
