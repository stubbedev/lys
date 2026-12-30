import unittest

import logind


class Guest:
    def __init__(self):
        self.commands = []

    def succeed(self, *commands):
        self.commands += commands


class UsersLeaveAtOnce(unittest.TestCase):
    def test_the_delay_is_gone_within_and_back_after(self):
        guest = Guest()
        with logind.users_leave_at_once(guest):
            write, reload = guest.commands
            self.assertIn(logind.STOP_DELAY, write)
            self.assertIn("UserStopDelaySec=0", write)
            self.assertEqual(reload, logind.RELOAD)
            guest.commands.clear()
        self.assertEqual(guest.commands, [f"rm {logind.STOP_DELAY}", logind.RELOAD])


if __name__ == "__main__":
    unittest.main()
