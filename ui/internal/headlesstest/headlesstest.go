// Package headlesstest is lys-ui's compositor-in-the-loop test harness:
// it attaches to a private headless compositor session (booted by the
// justfile's test-env recipe: sway on the wlroots headless backend
// with the pixman renderer, or Hyprland on its own DRM node inside
// the tests/hyprland-vm.nix VM - LYS_UI_TEST_COMPOSITOR picks the
// driver), launches a lys-ui client under test inside it, drives a
// synthetic seat through zwlr_virtual_pointer_v1 and
// zwp_virtual_keyboard_v1, and asserts on the client's observable
// behavior through its LYS_DEBUG trace log.
//
// The package has two kinds of users. The unit-testable pieces (trace
// parsing, keymap table, compositor drivers) are plain exported
// functions and run everywhere. The compositor-in-the-loop tests live
// in this package's _test files and are gated by the LYS_TEST_HEADLESS
// environment variable:
//
//   - LYS_TEST_HEADLESS unset or empty: the integration tests skip, so a
//     plain `go test ./...` on a machine with no compositor passes.
//   - LYS_TEST_HEADLESS set (CI, or `just headless`): the tests are
//     required. The harness attaches to the running compositor via
//     WAYLAND_DISPLAY/XDG_RUNTIME_DIR; if the env is not there, the
//     run fails - a skip under LYS_TEST_HEADLESS would be a silent hole.
//
// The session is isolated from the developer's desktop: the
// compositor runs against its own runtime dir, and the recipe's
// teardown removes it after the run.
package headlesstest

// outputW and outputH mirror the output mode of the test-env recipe.
const (
	outputW = 1280
	outputH = 800
)
