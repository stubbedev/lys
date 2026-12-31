package programs

import (
	"errors"
	"fmt"
	"regexp"

	"github.com/stubbedev/lys/desktop/config"
)

// MostPatience is how many seconds a hook may take at most.
const MostPatience = 600

// Matched reports an event whose hooks may be for some tools, or some kinds
// of agent, alone.
func Matched(e config.AgentHookEvent) bool {
	return e == config.AgentHookPreToolUse || e == config.AgentHookPostToolUse || e == config.AgentHookSubagentStop
}

// Matcher is the expression for the names that a hook of an event runs for, nil
// for each. It refuses a hook that cannot run.
func Matcher(event config.AgentHookEvent, command []string, matcher string, patience int) (*regexp.Regexp, error) {
	switch err := CheckCommand(command); {
	case err != nil:
		return nil, err
	case patience < 0 || patience > MostPatience:
		return nil, fmt.Errorf("its timeout is not between 1 and %d seconds", MostPatience)
	case matcher == "":
		return nil, nil
	case !Matched(event):
		return nil, errors.New("nothing of this event is matched")
	}
	return regexp.Compile("^(?:" + matcher + ")$")
}

// CheckHooks refuses hooks of the user among which one cannot run.
func CheckHooks(named []config.AgentHook) error {
	if err := Few("hooks", len(named)); err != nil {
		return err
	}
	for i, n := range named {
		_, err := Matcher(n.Event, n.Command, n.Matcher, int(n.TimeoutSeconds))
		if err == nil {
			err = CheckOwn(n.Command)
		}
		if err != nil {
			return fmt.Errorf("%s[%d]: %w", config.AgentHooksPath, i, err)
		}
	}
	return nil
}
