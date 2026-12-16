package core

import (
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// tracksOf draws the items that are open, with those that are tied to one another on one line, and those
// that are tied to no other together on the last one. Each item is a step after the last one that it waits
// for. It does not tell which items of a step another waits for, and leaves out of a circle the dependency
// that closes it.
func tracksOf(open []records.Item) []string {
	var numbers []int
	steps, tracks := map[int]int{}, map[int]int{}
	for n, item := range afterWhatTheyNeed(open) {
		if slices.Contains(numbers, item.Number) {
			continue
		}
		numbers = append(numbers, item.Number)
		step, track := 0, n
		for _, needed := range item.DependsOn {
			if before, isDrawn := steps[needed]; isDrawn {
				step = max(step, before+1)
				track = tie(tracks, track, tracks[needed])
			}
		}
		steps[item.Number], tracks[item.Number] = step, track
	}
	return drawTracks(numbers, steps, tracks, len(open))
}

// The numbers come each after those that it waits for, so no step is drawn before the one before it.
func drawTracks(numbers []int, steps, tracks map[int]int, most int) []string {
	drawn := make([][]string, most)
	for _, number := range numbers {
		track, step, text := tracks[number], steps[number], strconv.Itoa(number)
		if step == len(drawn[track]) {
			drawn[track] = append(drawn[track], text)
		} else {
			drawn[track][step] += ", " + text
		}
	}
	var lines, alone []string
	for _, steps := range drawn {
		switch len(steps) {
		case 0:
		case 1:
			alone = append(alone, steps[0])
		default:
			lines = append(lines, strings.Join(steps, " > "))
		}
	}
	if len(alone) > 0 {
		lines = append(lines, strings.Join(alone, ", "))
	}
	return lines
}

// tie makes two tracks one, with the number of the first.
func tie(tracks map[int]int, a, b int) int {
	for item, track := range tracks {
		if track == a || track == b {
			tracks[item] = min(a, b)
		}
	}
	return min(a, b)
}
