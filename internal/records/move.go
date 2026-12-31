package records

import "fmt"

// Move gives paths to rename; the one of a spike is its whole folder.
type Move struct{ From, To string }

// SetIteration puts an item in an iteration or, with 0, in the backlog.
func SetIteration(number int) Edit {
	if number == 0 {
		return RemoveField(iterationField)
	}
	return SetField(iterationField, number)
}

// PlaceInWords names an iteration or, with 0, the backlog, as a sentence does.
func PlaceInWords(iteration int) string {
	if iteration == 0 {
		return "the backlog"
	}
	return fmt.Sprintf("iteration %d", iteration)
}
