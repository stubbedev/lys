package mcp

import "slices"

// omission is an operation that is no tool, and why.
type omission struct{ tool, why string }

// ofAgents is why the operations on the coding agents are no tools.
const ofAgents = "the tools of the coding agents go by the group agent, and what one session may ask of another is theirs to say"

// leftOut is every operation that is no tool, beside those that follow
// something: a call has one answer, and a stream has no last one.
var leftOut = [...]omission{
	{"agent_delete", ofAgents},
	{"agent_list", ofAgents},
	{"agent_models", ofAgents},
	{"agent_rename", ofAgents},
	{"agent_restore", ofAgents},
	{"agent_run", "an assistant would start another one, whose tools and approvals are not those that the user gave it"},
	{"agent_show", ofAgents},
	{"agent_stop", ofAgents},
	{"capture_region", "it waits for the user to drag a region; capture_output and capture_window take their picture without them"},
	{"capture_toggle", "capture_start and capture_stop say which of the two is meant"},
	{"compositor_binary", "only compositor_upgrade has a use for it"},
	{"compositor_exit", "session_logout ends the session"},
	{"compositor_upgrade", "it runs any program as the compositor of the session"},
	{"config_schema", "it is the whole schema of the config file; config_sections, config_list and config_default tell of a setting"},
	{"login_apply_config", "the login screen is the administrator's"},
	{"login_check_pam", "it is a check for who sets the machine up"},
	{"login_record_cursor", "the session does it by itself"},
	{"login_switch_user", "it hands the screen to another user; session_lock locks it"},
	{"output_frames", "it is a count to measure the compositor by"},
	{"portal_show_dialog", "it is there to look at the dialogs while working on them"},
	{"shell_inspect", "it is there to find the names for a custom style by looking"},
	{"shell_restart", "the shell is what asks the user before a call and what the answers come from"},
	{"shell_stop", "the shell is what asks the user before a call and what the answers come from"},
	{"vpn_complete_sign_in", "the desktop runs it with the address that the browser was sent to"},
	{"window_pick", "it waits for the user to click a window; window_list tells of all of them"},
}

func isLeftOut(tool string) bool {
	return slices.ContainsFunc(leftOut[:], func(o omission) bool { return o.tool == tool })
}
