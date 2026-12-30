"""Asks the shell for the administrator's password, as lys-polkit does for pkexec."""

import dbus

shell = dbus.SessionBus().get_object("dev.stubbe.lys.Shell1", "/dev/stubbe/lys/PortalDialogs")
caller = ("/dev/stubbe/lys/PolicyKit1/AuthenticationAgent/request1", "", "", True)
details = [("Action", "org.freedesktop.policykit.exec"), ("Program", "/usr/bin/apt"), ("Command line", "apt upgrade")]
request = (
    "Authentication is needed to run `/usr/bin/apt' as the super user",
    "",
    dbus.Array(details, signature="(ss)"),
    dbus.Array([(dbus.UInt32(1000), "Sam Rivers")], signature="(us)"),
    dbus.UInt32(1000),
    dbus.Array([], signature="(bs)"),
    "Password:",
    False,
)
dbus.Interface(shell, "dev.stubbe.lys.PortalDialogs1").Authenticate(
    dbus.Struct(caller, signature="sssb"), dbus.Struct(request, signature="ssa(ss)a(us)ua(bs)sb"), timeout=60
)
