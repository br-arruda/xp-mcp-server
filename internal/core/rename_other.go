//go:build !linux

package core

func renameNoReplace(from, to string) error {
	return renameIfAbsent(from, to)
}
