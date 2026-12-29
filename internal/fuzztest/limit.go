// Package fuzztest is of the fuzz targets of the other packages.
package fuzztest

import (
	"testing"
	"time"
)

const limit = 5 * time.Second

// Limit has the target fail with an input that takes too long: go reports one that never ends as one that passed.
func Limit(t *testing.T) {
	timer := time.AfterFunc(limit, func() { panic("this input took more than " + limit.String()) })
	t.Cleanup(func() { timer.Stop() })
}
