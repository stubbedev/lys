import os
import signal
import sys

import gi

gi.require_version("Gtk", "3.0")
gi.require_version("GdkPixbuf", "2.0")
from gi.repository import GdkPixbuf, GLib, Gtk

prgname, activations, pid = sys.argv[1:4]
GLib.set_prgname(prgname)


def activated(_):
    with open(activations, "a") as log:
        log.write("activate\n")


pixbuf = GdkPixbuf.Pixbuf.new(GdkPixbuf.Colorspace.RGB, True, 8, 32, 32)
pixbuf.fill(0xFF00FFFF)
icon = Gtk.StatusIcon.new_from_pixbuf(pixbuf)
icon.set_title("lys XEmbed probe")
icon.connect("activate", activated)
GLib.unix_signal_add(GLib.PRIORITY_DEFAULT, signal.SIGTERM, Gtk.main_quit)
with open(pid, "w") as out:
    out.write(str(os.getpid()))
Gtk.main()
