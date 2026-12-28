package core

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

var (
	itemNumber      = regexp.MustCompile(`^([SKB]?)(\d{1,9})$`)
	iterationNumber = regexp.MustCompile(`^(?:it)?(\d{1,9})$`)
)

// The stories, the spikes and the bugs share one sequence of numbers, so the letter of the name of the file only
// confirms the type.
func parseItemNumber(given string) (number int, itemType string, err error) {
	found := itemNumber.FindStringSubmatch(given)
	if found == nil {
		return 0, "", fmt.Errorf("%q is not the number of a story, spike or bug; give a number such as 66, S066, K074 or B112", given)
	}
	number, err = strconv.Atoi(found[2])
	if found[1] != "" {
		itemType = records.TypeAt(given)
	}
	return number, itemType, err
}

func parseItemNumbers(given []string) ([]int, error) {
	var numbers []int
	for _, each := range given {
		number, _, err := parseItemNumber(each)
		if err != nil {
			return nil, err
		}
		numbers = append(numbers, number)
	}
	return numbers, nil
}

// parsePlace takes the number of an iteration, or the backlog, which has none and is 0.
func parsePlace(given string) (int, error) {
	if given == records.Backlog {
		return 0, nil
	}
	number, err := parseIterationNumber(given)
	if err != nil {
		return 0, fmt.Errorf("%w, or %s", err, records.Backlog)
	}
	if number == 0 {
		return 0, errors.New("iteration 0 does not exist; the first is 1")
	}
	return number, nil
}

func parseIterationNumber(given string) (int, error) {
	if given == records.Backlog {
		return 0, errors.New(`the backlog is not an iteration; "xp list items --iteration backlog" has what is in it`)
	}
	found := iterationNumber.FindStringSubmatch(given)
	if found == nil {
		return 0, fmt.Errorf("%q is not the number of an iteration; give a number such as 6 or it06", given)
	}
	return strconv.Atoi(found[1])
}
