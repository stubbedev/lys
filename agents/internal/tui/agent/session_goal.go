package agent

import (
	_ "embed"
)

// GoalPrompt is the prompt the turn that sets a goal runs with.
func GoalPrompt(condition string) string {
	return "Work toward this goal until it is fully met. Keep going without " +
		"waiting for confirmation; after each turn a judge checks whether " +
		"the goal is met, and you are asked to continue while it is not.\n\n" +
		"<goal>\n" + condition + "\n</goal>"
}
