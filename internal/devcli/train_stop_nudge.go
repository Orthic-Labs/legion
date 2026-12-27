package devcli

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Orthic-Labs/legion/internal/hooks"
)

const nudgeFolds = 5

// trainStopNudge teaches the stop nudge's model on a file of labelled endings,
// one JSON object a line (chat, user, final, label, weight). It first says how well the
// method judges chats it was not taught on, and next to it the installed model;
// with --out it writes the new model file. It reads local files, sends nothing.
func trainStopNudge(labels, target string, out, errOut io.Writer) int {
	fail := func(err error) int {
		fmt.Fprintln(errOut, "legion-dev: train-stop-nudge:", err)
		return 1
	}
	examples, err := readNudgeLabels(labels)
	if err != nil {
		return fail(err)
	}
	fmt.Fprintf(out, "%d labelled endings\n", len(examples))
	var held, installed nudgeTallyOf
	for fold := range nudgeFolds {
		var rest, test []hooks.NudgeExample
		for _, e := range examples {
			if nudgeFold(e.Chat) == fold {
				test = append(test, e)
			} else {
				rest = append(rest, e)
			}
		}
		model, err := hooks.TrainNudge(rest)
		if err != nil {
			return fail(err)
		}
		for _, e := range test {
			held.add(hooks.NudgeScoreWith(string(model), e.User, e.Final), e.Label)
			installed.add(hooks.NudgeScore(e.User, e.Final), e.Label)
		}
	}
	fmt.Fprintln(out, "new model, on chats it was not taught on:", held)
	fmt.Fprintln(out, "built-in model, which may know these chats:", installed)
	if target == "" {
		return 0
	}
	model, err := hooks.TrainNudge(examples)
	if err != nil {
		return fail(err)
	}
	if err := os.WriteFile(target, model, 0o644); err != nil {
		return fail(err)
	}
	fmt.Fprintf(out, "wrote %s (%d bytes)\n", target, len(model))
	return 0
}

func readNudgeLabels(path string) (examples []hooks.NudgeExample, err error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	lines := bufio.NewReader(file)
	for n := 1; ; n++ {
		raw, readErr := lines.ReadBytes('\n')
		if strings.TrimSpace(string(raw)) != "" {
			var e hooks.NudgeExample
			if err := json.Unmarshal(raw, &e); err != nil {
				return nil, fmt.Errorf("line %d: %w", n, err)
			}
			examples = append(examples, e)
		}
		if errors.Is(readErr, io.EOF) {
			return examples, nil
		}
		if readErr != nil {
			return nil, readErr
		}
	}
}

func nudgeFold(chat string) int {
	sum := 0
	for _, c := range []byte(chat) {
		sum = (sum*31 + int(c)) % 1_000_003
	}
	return sum % nudgeFolds
}

// nudgeTallyOf counts pushes against the labels.
type nudgeTallyOf struct{ right, wrong, missed, theirs int }

func (t *nudgeTallyOf) add(odds hooks.NudgeOdds, label string) {
	switch pushed, push := odds.Pushes(), label == "P"; {
	case pushed && push:
		t.right++
	case pushed:
		t.wrong++
		if label == "U" {
			t.theirs++
		}
	case push:
		t.missed++
	}
}

func (t nudgeTallyOf) String() string {
	return fmt.Sprintf("%.0f%% of its pushes are right, and it catches %.0f%% (%d right, %d missed, %d wrong, %d of those the user's)",
		100*float64(t.right)/float64(max(1, t.right+t.wrong)), 100*float64(t.right)/float64(max(1, t.right+t.missed)), t.right, t.missed, t.wrong, t.theirs)
}
