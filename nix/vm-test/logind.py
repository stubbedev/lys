from contextlib import contextmanager

STOP_DELAY = "/run/systemd/logind.conf.d/50-stop-delay.conf"
RELOAD = "systemctl reload systemd-logind"


@contextmanager
def users_leave_at_once(guest):
    """Have logind drop a user as the last session ends, not 10 s later.

    For the reset between two scenarios of one boot: the scenarios themselves
    run with the delay every system has.
    """
    guest.succeed(
        f"install -D /dev/stdin {STOP_DELAY} <<< $'[Login]\\nUserStopDelaySec=0'",
        RELOAD,
    )
    yield
    guest.succeed(f"rm {STOP_DELAY}", RELOAD)
