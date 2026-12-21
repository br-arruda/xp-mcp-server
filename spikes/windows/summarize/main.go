// Summarize reads the output of go test -json and prints, for the spike of the port to Windows, the counts of each
// package and the failures grouped by what they say. It is disposable.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
)

type event struct {
	Action, Package, Test, Output string
	Elapsed                       float64
}

type test struct {
	result string
	output []string
	took   float64
}

var (
	located  = regexp.MustCompile(`^\s+[\w.-]+\.go:\d+: (.*)`)
	paths    = regexp.MustCompile(`(?i)[a-z]:\\[^\s"']+|/tmp/[^\s"']+`)
	hashes   = regexp.MustCompile(`\b[0-9a-f]{7,64}\b`)
	numbers  = regexp.MustCompile(`\d+`)
	spaces   = regexp.MustCompile(`\s+`)
	timedOut = regexp.MustCompile(`panic: test timed out`)
)

func normal(line string) string {
	line = paths.ReplaceAllString(line, "<path>")
	line = hashes.ReplaceAllString(line, "<hash>")
	line = numbers.ReplaceAllString(line, "N")
	line = strings.TrimSpace(spaces.ReplaceAllString(line, " "))
	if len(line) > 150 {
		line = line[:150]
	}
	return line
}

// cause is the first line that a test file wrote, with the line after it when the first only names a command.
func cause(output []string) string {
	for n, line := range output {
		found := located.FindStringSubmatch(line)
		if found == nil {
			continue
		}
		text := found[1]
		if n+1 < len(output) && len(text) < 60 && !located.MatchString(output[n+1]) && !strings.HasPrefix(strings.TrimSpace(output[n+1]), "---") {
			text += " | " + strings.TrimSpace(output[n+1])
		}
		return text
	}
	for _, line := range output {
		if strings.Contains(line, "panic:") {
			return strings.TrimSpace(line)
		}
	}
	for n := len(output) - 1; n >= 0; n-- {
		if text := strings.TrimSpace(output[n]); text != "" && !strings.HasPrefix(text, "---") && !strings.HasPrefix(text, "===") {
			return text
		}
	}
	return "(no output)"
}

func main() {
	label := os.Args[1]
	tests := map[string]*test{}
	order := []string{}
	packages := map[string]string{}
	packageOutput := map[string][]string{}
	for _, name := range os.Args[2:] {
		file, err := os.Open(name)
		if err != nil {
			fmt.Printf("SPIKE-01: %s cannot read %s: %v\n", label, name, err)
			continue
		}
		lines := bufio.NewScanner(file)
		lines.Buffer(make([]byte, 1<<20), 1<<26)
		for lines.Scan() {
			var one event
			if json.Unmarshal(lines.Bytes(), &one) != nil {
				fmt.Printf("SPIKE-01: %s not-json: %s\n", label, normal(lines.Text()))
				continue
			}
			if one.Test == "" {
				switch one.Action {
				case "pass", "fail", "skip":
					packages[one.Package] = one.Action
				case "output":
					packageOutput[one.Package] = append(packageOutput[one.Package], one.Output)
				}
				continue
			}
			key := one.Package + " " + one.Test
			if tests[key] == nil {
				tests[key] = &test{result: "unfinished"}
				order = append(order, key)
			}
			switch one.Action {
			case "output":
				tests[key].output = append(tests[key].output, one.Output)
			case "pass", "fail", "skip":
				tests[key].result, tests[key].took = one.Action, one.Elapsed
			}
		}
		_ = file.Close()
	}

	counts := map[string]map[string]int{}
	hasFailedChild := map[string]bool{}
	for _, key := range order {
		if tests[key].result == "fail" || tests[key].result == "unfinished" {
			for parent := key; strings.Contains(parent, "/"); {
				parent = parent[:strings.LastIndex(parent, "/")]
				hasFailedChild[parent] = true
			}
		}
	}
	groups, examples, skips := map[string]int{}, map[string]string{}, map[string]int{}
	for _, key := range order {
		one := tests[key]
		pkg, name, _ := strings.Cut(key, " ")
		if counts[pkg] == nil {
			counts[pkg] = map[string]int{}
		}
		level := "top "
		if strings.Contains(name, "/") {
			level = "sub "
		}
		counts[pkg][level+one.result]++
		switch one.result {
		case "skip":
			skips[normal(cause(one.output))]++
		case "fail", "unfinished":
			if hasFailedChild[key] {
				continue
			}
			why := cause(one.output)
			fmt.Printf("SPIKE-01: %s %s %s %s :: %s\n", label, strings.ToUpper(one.result), short(pkg), name, normal(why))
			group := normal(why)
			if len(group) > 70 {
				group = group[:70]
			}
			groups[group]++
			if examples[group] == "" {
				examples[group] = short(pkg) + "." + name
			}
		}
	}
	for pkg, result := range packages {
		fmt.Printf("SPIKE-01: %s PACKAGE %s result=%s %v\n", label, short(pkg), result, sorted(counts[pkg]))
		for _, line := range packageOutput[pkg] {
			if timedOut.MatchString(line) || strings.Contains(line, "[build failed]") || strings.Contains(line, "[setup failed]") {
				fmt.Printf("SPIKE-01: %s PACKAGE %s says: %s\n", label, short(pkg), strings.TrimSpace(line))
			}
		}
	}
	for pkg := range packageOutput {
		if _, ended := packages[pkg]; !ended {
			fmt.Printf("SPIKE-01: %s PACKAGE %s never ended; its last lines:\n", label, short(pkg))
			lines := packageOutput[pkg]
			for _, line := range lines[max(0, len(lines)-15):] {
				fmt.Printf("SPIKE-01: %s    %s\n", label, strings.TrimRight(line, "\n"))
			}
		}
	}
	for _, group := range byCount(groups) {
		fmt.Printf("SPIKE-01: %s GROUP count=%d example=%s :: %s\n", label, groups[group], examples[group], group)
	}
	for _, group := range byCount(skips) {
		fmt.Printf("SPIKE-01: %s SKIPPED count=%d :: %s\n", label, skips[group], group)
	}
	slow := append([]string{}, order...)
	sort.Slice(slow, func(i, j int) bool { return tests[slow[i]].took > tests[slow[j]].took })
	for _, key := range slow[:min(15, len(slow))] {
		fmt.Printf("SPIKE-01: %s SLOW %.1fs %s\n", label, tests[key].took, short(key))
	}
}

func short(pkg string) string { return strings.TrimPrefix(pkg, "github.com/br-arruda/xp-mcp-server/") }

func sorted(counts map[string]int) []string {
	said := []string{}
	for name, count := range counts {
		said = append(said, fmt.Sprintf("%s=%d", name, count))
	}
	sort.Strings(said)
	return said
}

func byCount(counts map[string]int) []string {
	names := []string{}
	for name := range counts {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		if counts[names[i]] != counts[names[j]] {
			return counts[names[i]] > counts[names[j]]
		}
		return names[i] < names[j]
	})
	return names
}
