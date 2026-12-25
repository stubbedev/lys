from datetime import timedelta

CONSOLE_GRACE = timedelta(seconds=30)


class GuestHung(Exception):
    pass


def bound_console(guest):
    """Give every command of guest an end on the driver's side too.

    The driver has the guest's own timeout end a command, and then reads the
    answer from the guest's console for as long as that takes: a stalled console,
    or a process the timeout did not reach that holds the output open, hangs the
    test until its job is stopped, and says nothing. Here the guest is given
    CONSOLE_GRACE beyond the command's timeout. After that its kernel lists what
    every process waits for, in the test's log, and it is powered off, since its
    console no longer matches commands with answers.
    """
    execute = guest._execute

    def bounded(command, check_return, check_output, timeout):
        guest.connect()
        limit = None if timeout is None else (timeout + CONSOLE_GRACE).total_seconds()
        guest.shell.settimeout(limit)
        try:
            return execute(command, check_return, check_output, timeout)
        except TimeoutError:
            list_processes(guest)
            guest.crash()
            raise GuestHung(
                f"{guest.name} did not answer within {limit:g} s, its processes are in the log above: {command}"
            ) from None

    setattr(guest, "_execute", bounded)


def list_processes(guest):
    for key in ("8", "t"):
        guest.send_monitor_command(f"sendkey alt-sysrq-{key}")
    try:
        guest.wait_for_console_text("Showing busy workqueues", timeout=CONSOLE_GRACE)
    except Exception as e:
        guest.log(f"the guest's kernel did not list its processes: {e}")
