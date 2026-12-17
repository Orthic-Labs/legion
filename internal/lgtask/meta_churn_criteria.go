package lgtask

import (
	"regexp"

	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
)

// The task side of META_CHURN (the churn check itself is
// internal/hooks/meta_churn.go). Two small pieces:
//
//   - a bug task should carry a reproducer criterion and a feature task a
//     measurable acceptance criterion. A task has no kind field, so the kind is
//     read from the title; absence is a warning line, never a refusal.
//   - `lg-task new` records the tree and HEAD the task starts from as a
//     task_baseline event, so edits already in the working tree are not counted
//     as the task's own churn.

// metaChurnBaselineEvent must match internal/hooks/meta_churn.go.
const metaChurnBaselineEvent = "task_baseline"

var (
	metaBugTitle     = regexp.MustCompile(`(?i)\b(bug|bugs|bugfix|fix|fixes|fixing|regression|regressions|crash|crashes|broken|defect|panic|hang|hangs|fails|failing)\b`)
	metaFeatureTitle = regexp.MustCompile(`(?i)\b(feature|features|add|adds|adding|implement|implements|implementing|introduce|introduces|support)\b`)
	// metaMeasurable is a number or a threshold word in a criterion's text.
	metaMeasurable = regexp.MustCompile(`(?i)[0-9]|\b(zero|exactly|at least|at most|no more than|fewer than|less than|more than|under|within)\b`)
)

// taskKindWarnings returns the warning lines for a task whose title reads as a
// bug (it needs a criterion with a check command: the reproducer, which fails
// before the fix) or as a feature (it needs a criterion with a check command or
// a stated number or threshold). A title that reads as neither has none.
func taskKindWarnings(title string, criteria []lifecycle.Criterion) []string {
	hasCheck, measurable := false, false
	for _, c := range criteria {
		if lifecycle.CritString(c, "cmd") != "" {
			hasCheck, measurable = true, true
		} else if metaMeasurable.MatchString(lifecycle.CritString(c, "text")) {
			measurable = true
		}
	}
	switch {
	case metaBugTitle.MatchString(title):
		if !hasCheck {
			return []string{"warning: a bug task has no reproducer criterion; add --accept \"the failure is gone :: <command that fails before the fix>\""}
		}
	case metaFeatureTitle.MatchString(title):
		if !measurable {
			return []string{"warning: a feature task has no measurable acceptance criterion; add --accept \"<observable result> :: <check command>\" or state a number or threshold"}
		}
	}
	return nil
}

// taskWarnings are the warning lines of a task as stored. An implicit task
// (named for its branch) is not a declared bug or feature and has none.
func taskWarnings(task *lifecycle.Task) []string {
	if task == nil || task.Implicit {
		return nil
	}
	return taskKindWarnings(task.Title, task.Criteria)
}

// recordTaskBaseline notes the tree and HEAD a new task starts from. It is
// best-effort: outside a git repository there is nothing to record.
func (t *taskCmd) recordTaskBaseline(taskID string) {
	env := t.env.ladderEnv()
	head := env.HeadSHA(t.proj)
	tree := env.WorktreeTree(t.proj, ladder.IgnoreList(t.cfg))
	if head == "" && tree == "" {
		return
	}
	t.st.S.AppendEvent(t.env.ctx(), metaChurnBaselineEvent, map[string]any{"tree": tree, "head": head}, t.env.session(), "", taskID)
}
