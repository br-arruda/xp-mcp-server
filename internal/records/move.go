package records

import (
	"fmt"
	"path"
)

// Move gives paths to rename; the one of a spike is its whole folder.
type Move struct{ From, To string }

func (p Project) MoveItem(item Item, iteration int) (Move, error) {
	if item.Iteration == iteration {
		return Move{}, fmt.Errorf("%s is already in iteration %d", item.place(), iteration)
	}
	target, err := p.iteration(iteration)
	if err != nil {
		return Move{}, err
	}
	move := Move{From: item.place(), To: path.Join(path.Dir(target.Path), path.Base(item.place()))}
	for _, other := range target.Items {
		if other.place() == move.To {
			return Move{}, fmt.Errorf("%s already exists, and would be lost", move.To)
		}
	}
	return move, nil
}

func (i Item) place() string {
	if i.Type == spike {
		return path.Dir(i.Path)
	}
	return i.Path
}
