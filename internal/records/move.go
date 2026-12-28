package records

import (
	"fmt"
	"path"
)

// Move gives paths to rename; the one of a spike is its whole folder.
type Move struct{ From, To string }

// MoveItem takes the item to an iteration or, with 0, to the backlog.
func (p Project) MoveItem(item Item, iteration int) (Move, error) {
	file, err := p.ItemFile(iteration, item.Type, item.Number)
	if err != nil {
		return Move{}, err
	}
	move := Move{From: item.place(), To: Item{Type: item.Type, Path: file}.place()}
	if path.Dir(move.From) == path.Dir(move.To) {
		return Move{}, fmt.Errorf("%s is already in %s", item.place(), PlaceInWords(iteration))
	}
	for _, other := range p.Items() {
		if other.place() == move.To {
			return Move{}, fmt.Errorf("%s already exists, and would be lost", move.To)
		}
	}
	return move, nil
}

// PlaceInWords names an iteration or, with 0, the backlog, as a sentence does.
func PlaceInWords(iteration int) string {
	if iteration == 0 {
		return "the backlog"
	}
	return fmt.Sprintf("iteration %d", iteration)
}

func (i Item) place() string {
	if i.Type == spike {
		return path.Dir(i.Path)
	}
	return i.Path
}
