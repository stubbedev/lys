_: let
  user = "mona";
  connector = "/sys/class/drm/card0-Virtual-1/status";
in {
  name = "late_monitor";
  module.users.users.${user} = {
    isNormalUser = true;
    password = "lys-late-monitor-vm";
  };
  script = _: ''
    def journal():
        return machine.succeed("scenario-journal -t lys-login -o cat --no-pager")

    machine.succeed("systemctl stop lys-login.service", "echo off > ${connector}", "test \"$(cat ${connector})\" = disconnected")
    shown = journal().count("greeter: ready:")
    started = journal().count("lys-greeter starting")
    try:
        machine.succeed("systemctl start lys-login.service")
        machine.wait_until_succeeds(
            f"[ \"$(scenario-journal -t lys-login -o cat --no-pager | grep -c 'lys-greeter starting')\" -gt {started} ]",
            timeout=90,
        )
        if journal().count("greeter: ready:") != shown:
            raise Exception("the greeter said its form is on screen with no monitor connected")
    finally:
        machine.succeed("echo detect > ${connector}")
    # The kernel sends no hotplug for this, as amdgpu sends none while the card is
    # suspended: a key press is what has lys-wm look.
    machine.succeed("test \"$(cat ${connector})\" = connected")
    machine.send_key("shift")
    machine.wait_until_succeeds(
        f"[ \"$(scenario-journal -t lys-login -o cat --no-pager | grep -c 'greeter: ready: the form is on screen')\" -gt {shown} ]",
        timeout=60,
    )
    machine.screenshot("late-monitor-greeter")
  '';
}
