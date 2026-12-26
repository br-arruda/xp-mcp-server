//go:build unix

package gitstore

import "errors"

// The two ways in which xp asks what runs where there is no Windows, by the number of each process.
func RunningNow() (byTheSystem, byPS map[uint32]Running, err error) {
	bySystem, errOfSystem := runningProcesses()
	listed, errOfPS := listedByPS()
	return byNumber(bySystem), byNumber(listed), errors.Join(errOfSystem, errOfPS)
}

type Running struct {
	Name   string
	Parent uint32
}

func byNumber(running []process) map[uint32]Running {
	all := map[uint32]Running{}
	for _, one := range running {
		all[one.id] = Running{one.name, one.parent}
	}
	return all
}
