with logs_on_failure(machine, greeter_logs):
    await_gate(machine)
    splash = machine.succeed("cat /run/plymouth/pid").strip()
    machine.succeed("touch /run/greeter-go")
    machine.wait_until_succeeds("pgrep -u alice swaybg", timeout=seconds(120))
    machine.wait_until_fails(f"kill -0 {splash}", timeout=seconds(60))
    machine.fail("test -e /run/lys-splash/last-frame.json")
    splash_quit_once(machine, "a compositor replaced the splash's frame")

    machine.succeed("pkill -TERM -u alice -f 'lys-wm --config'")
    machine.wait_until_succeeds("journalctl -b -t lys-login -o cat | grep -q 'greeter: ready: .* the username field'", timeout=seconds(120))
    log = whole_output(machine, "journalctl -b -t lys-login -o cat --no-pager")
    assert "takes over the splash's" not in log, "the greeter after the logout drew the boot splash's stale frame"
    splash_quit_once(machine, "a compositor replaced the splash's frame")

    # No VT had text to show: the reboot splash is the first to have the
    # framebuffer console take over.
    machine.fail("grep -q 'frame buffer device' /sys/class/vtconsole/*/name")
    logo = placed_logo(machine, screenshot(machine, "autologin-logged-out").size)
    reboot_to_reset(machine)
    console = machine.get_console_log()
    assert unbound_console in console, "the reboot splash did not have the kernel's framebuffer console take over and unbind it, so the exitrd's first text puts it on screen"
    assert "the kernel's framebuffer console may take the screen before the reset" not in console, "the framebuffer console did not take over while the reboot splash held the screen"
    shown = content(screenshot(machine, "autologin-rebooting"), background)
    assert inside(shown, logo), f"at the reset the screen shows {shown}, more than the logo in {logo}"
    machine.crash()
