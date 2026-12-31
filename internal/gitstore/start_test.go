package gitstore_test

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
)

const spikeFile = "sample/spikes/K003/README.md"

func started(content, host string) string {
	return strings.Replace(content, "status: pending\n", "status: in_progress\nstarted_at: 2026-12-16T10:00:00.000Z\nstarted_on: "+host+"\nstarted_by: ana\n", 1)
}

func onDesk(itemType string, number int) gitstore.AlreadyStarted {
	return gitstore.AlreadyStarted{Project: "acme/repo/sample", Type: itemType, Number: number, On: "desk", By: "ana", At: "2026-12-16T10:00:00.000Z"}
}

func TestOfTwoHostsThatStartedTheSameItemsTheOneThatArrivesLastIsToldAndKeepsItsOtherChanges(t *testing.T) {
	here, there, _ := twoHosts(t)
	mustWrite(t, here.Store, "create spike", spikeFile, spikeText)
	mustWrite(t, here.Store, "notes", "sample/spikes/K003/notes.md", spikeText)
	here.mustExchange(t)
	there.mustExchange(t)
	for name, h := range map[string]host{"desk": there, "laptop": here} {
		for file, content := range map[string]string{story: before, spikeFile: spikeText} {
			mustWrite(t, h.Store, "start", file, started(content, name))
		}
	}
	mustWrite(t, here.Store, "more", story, strings.Replace(started(titled("from here"), "laptop"), "\na\n", "\nfrom here\n", 1))
	there.mustExchange(t)

	out := here.mustExchange(t)

	if want := []gitstore.AlreadyStarted{onDesk("spike", 3), onDesk("story", 1)}; !reflect.DeepEqual(out.Started, want) {
		t.Errorf("Exchange() = %+v, want the starts of the other host, %+v", out.Started, want)
	}
	if again := here.mustExchange(t); len(again.Started) != 0 {
		t.Errorf("Exchange() = %+v, want it told once", again.Started)
	}
	if out := there.mustExchange(t); len(out.Started) != 0 {
		t.Errorf("Exchange() = %+v, want nothing told to the host whose start stayed", out.Started)
	}
	checkSame(t, here, there)
	checkContent(t, here.root, story, strings.Replace(started(titled("from here"), "desk"), "\na\n", "\nfrom here\n", 1))
	checkContent(t, here.root, spikeFile, started(spikeText, "desk"))
}

func TestAStartThatWasLostIsToldAlsoWhenSomethingElseCannotBeJoined(t *testing.T) {
	here, there, _ := twoHosts(t)
	const second = "sample/stories/S002.md"
	for name, h := range map[string]host{"desk": there, "laptop": here} {
		mustWrite(t, h.Store, "start", story, started(before, name))
		mustWrite(t, h.Store, "title", second, titled("from "+name))
	}
	there.mustExchange(t)

	for call, out := range map[string]gitstore.Outcome{"Exchange()": here.Exchange(), "Sync()": here.Sync()} {
		if want := []gitstore.AlreadyStarted{onDesk("story", 1)}; !reflect.DeepEqual(out.Started, want) || !strings.Contains(out.Reason, "story 2 of sample") {
			t.Errorf("%s = %+v, want the start of the other host and the conflict", call, out)
		}
	}
	checkContent(t, here.root, story, started(before, "desk"))
}

func TestAStartThatWasLostIsToldAlsoInAPauseWhichEndsWhenItWould(t *testing.T) {
	here, there := inConflict(t)
	const second = "sample/stories/S002.md"
	mustWrite(t, there.Store, "start", second, started(titled("two from there"), "desk"))
	there.mustExchange(t)
	mustWrite(t, here.Store, "start", second, started(titled("b"), "laptop"))
	here.Exchange()
	gitstore.NetworkTakesOnly(t, 2*time.Second)
	fetches := countFetches(t, hang)
	here.ExchangeNow()
	ends := pauseEnds(t, here)

	for range 2 {
		out := here.ExchangeNow()
		if want := []gitstore.AlreadyStarted{onDesk("story", 2)}; !reflect.DeepEqual(out.Started, want) || !strings.Contains(out.Reason, "story 1 of sample") {
			t.Errorf("ExchangeNow() = %+v, want the start of the other host and the conflict", out)
		}
	}

	if now := pauseEnds(t, here); fetches.Load() != 1 || now != ends {
		t.Errorf("they went to the remote %d times, and the pause ends at %s, want once and %s", fetches.Load(), now, ends)
	}
}

func pauseEnds(t *testing.T, h host) string {
	t.Helper()
	var left struct{ PausedUntil string }
	if err := json.Unmarshal([]byte(contentOf(t, filepath.Join(h.root, ".git", "xp-exchange"))), &left); err != nil {
		t.Fatal(err)
	}
	return left.PausedUntil
}
