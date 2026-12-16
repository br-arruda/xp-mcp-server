package core

import (
	"fmt"
	"regexp"
	"strconv"
)

var (
	itemNumber      = regexp.MustCompile(`^([SK]?)(\d{1,9})$`)
	iterationNumber = regexp.MustCompile(`^(?:it)?(\d{1,9})$`)
)

// A story and a spike share one sequence of numbers, so the letter of the name of the file only
// confirms the type.
func parseItemNumber(given string) (number int, itemType string, err error) {
	found := itemNumber.FindStringSubmatch(given)
	if found == nil {
		return 0, "", fmt.Errorf("%q is not the number of a story or spike; give a number such as 66, S066 or K074", given)
	}
	number, err = strconv.Atoi(found[2])
	return number, map[string]string{"S": storyType, "K": spikeType}[found[1]], err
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

func parseIterationNumber(given string) (int, error) {
	found := iterationNumber.FindStringSubmatch(given)
	if found == nil {
		return 0, fmt.Errorf("%q is not the number of an iteration; give a number such as 6 or it06", given)
	}
	return strconv.Atoi(found[1])
}
