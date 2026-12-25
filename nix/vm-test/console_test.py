import socket
import unittest
from datetime import timedelta
from unittest import mock

import console


class Guest:
    name = "machine"

    def __init__(self, answer):
        self.shell, self.far = socket.socketpair()
        self.answer = answer
        self.keys = []
        self.crashed = False
        self.logged = []

    def connect(self):
        pass

    def _execute(self, command, check_return, check_output, timeout):
        if self.answer is not None:
            self.far.send(self.answer)
        return (0, self.shell.recv(4096).decode())

    def execute(self, command, timeout):
        return self._execute(command=command, check_return=True, check_output=True, timeout=timeout)

    def send_monitor_command(self, command):
        self.keys.append(command)

    def wait_for_console_text(self, regex, timeout):
        pass

    def crash(self):
        self.crashed = True

    def log(self, message):
        self.logged.append(message)

    def close(self):
        self.shell.close()
        self.far.close()


LISTED = ["sendkey alt-sysrq-8", "sendkey alt-sysrq-t"]


@mock.patch.object(console, "CONSOLE_GRACE", timedelta(milliseconds=20))
class BoundConsoleTest(unittest.TestCase):
    def guest(self, answer):
        guest = Guest(answer)
        self.addCleanup(guest.close)
        console.bound_console(guest)
        return guest

    def test_an_answer_is_returned(self):
        guest = self.guest(b"done\n")
        self.assertEqual(guest.execute("true", timedelta(0)), (0, "done\n"))
        self.assertEqual((guest.keys, guest.crashed), ([], False))

    def test_a_guest_that_does_not_answer_ends_the_command(self):
        guest = self.guest(None)
        with self.assertRaisesRegex(console.GuestHung, r"machine did not answer within 0\.03 s.*: su kim"):
            guest.execute("su kim", timedelta(milliseconds=10))
        self.assertEqual((guest.keys, guest.crashed), (LISTED, True))

    def test_a_kernel_that_lists_nothing_is_said(self):
        guest = self.guest(None)
        with mock.patch.object(guest, "wait_for_console_text", side_effect=Exception("timed out")):
            with self.assertRaises(console.GuestHung):
                guest.execute("true", timedelta(0))
        self.assertEqual(guest.logged, ["the guest's kernel did not list its processes: timed out"])
        self.assertTrue(guest.crashed)

    def test_a_command_without_a_timeout_has_no_end(self):
        guest = self.guest(b"done\n")
        guest.shell.settimeout(1)
        guest.execute("true", None)
        self.assertIsNone(guest.shell.gettimeout())


if __name__ == "__main__":
    unittest.main()
