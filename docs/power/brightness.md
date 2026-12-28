---
title: Automatic brightness
---

# Automatic brightness

The screen's brightness from the light in the room, and dimming it when nobody looks.

Automatic brightness sets the backlight from the light in the room. It is off
unless you enable it: running the `lys-power-brightness` user service is what
turns it on. It runs in your graphical session, as you, not as root.

**Where the light comes from.** An ambient light sensor is preferred: the
first IIO device under `/sys/bus/iio/devices` with `in_illuminance_input`, or
`in_illuminance_raw` with its `in_illuminance_scale` and
`in_illuminance_offset`. It is read every 2 seconds. Without one, the camera
estimates the light: the first `/dev/video*` capture node with manual
exposure control. With neither, the service exits with an error that names
what it looked for, and the unit shows as failed.

**The camera.** Once a minute, lys-power switches the camera on at the
smallest frame size it offers, for about a second. A camera's auto exposure
makes every picture look about equally bright, so the brightness of a frame
alone says little about the room. lys-power lets auto exposure settle, then
holds the exposure manually at the camera's default gain and adjusts it until a
frame is neither too dark nor too bright, and takes the frame's brightness
divided by its exposure time as the room's light. Afterwards it puts the
exposure and gain controls back as they were. If another application is
using the camera, for example during a call, that sample is skipped and the
backlight stays where it is.

**Privacy.** A frame is only averaged into a single brightness number, in
memory. No frame is ever written to disk, kept or sent anywhere. While the
backlight is paused, or the session is locked or in the background, the camera
is not switched on at all. The [attention check](#attention-aware-dimming)
before the idle dim keeps the same rules: its frames are only reduced to
present or absent in memory and cleared, nothing about them is logged, written
or sent, and it never runs while the session is locked or in the background or
another application holds the camera. Whenever either switches the camera on,
its privacy light lights, and lys-shell's camera indicator names lys-power.

**How the backlight moves.** The light is smoothed with a moving average over
about 30 seconds. The level follows the logarithm of the illuminance, from 5%
at 1 lux to 100% at 3000 lux. The backlight moves only when the new level is
more than 6 percentage points from the current one, and then in steps over
1.5 seconds rather than in one jump. It drives every backlight under
`/sys/class/backlight`, through logind, as the shell's brightness keys do.

**Low Power Mode.** While the power profile is `power-saver`
(which lys-power picks on battery), the level for the room is 12% lower, as
macOS slightly dims the display on battery. The backlight moves there, and
back when the profile changes again, in the same gradual steps, as automatic
brightness's own change: it does not pause it. A profile change during the
idle dim takes effect once the shell has put the screen back.

**Pausing and resuming.** When the backlight changes to a level lys-power did
not set, from the shell's brightness slider, a brightness key or any other
program, automatic brightness pauses and leaves the backlight alone. The
shell's brightness widget shows whether automatic brightness is following the
room or paused, and its "follow the room again" action hands control back: the
backlight then goes to the level for the current light at once. The idle dim
does not count as a change: the shell marks the session idle in logind (its
`IdleHint`) before it dims the screen after a period of inactivity and clears
the mark once it has put the screen back when you return, so automatic
brightness carries on. Lowering the backlight yourself and raising it back to
exactly where it was keeps it paused, as does changing a dim yourself before
it is put back. lys-power neither samples nor writes while the session is
locked, another session is in the foreground or logind is not running; it
follows logind's signals and sets no timer until you are back. When your display session ends, or another of your sessions
becomes it, the service exits with an error naming the session, and systemd
starts it again for the session now in front.

**The room.** Above 500 lux (bright daylight indoors) the room counts as
bright, and below 250 lux as dim again, so a room near one threshold does
not flip back and forth. The shell keeps the keyboard backlight off in a
bright room. While automatic brightness is paused it samples nothing, so
the room is unknown.

The state is on the session bus as the `State` property (`following` or
`paused`) of `dev.stubbe.lys.AutoBrightness1` at
`/dev/stubbe/lys/AutoBrightness`, the room as its `Room` property
(`unknown`, `dim` or `bright`), with `PropertiesChanged` on every change of
either, and `Resume()` hands control back:

```sh
busctl --user get-property dev.stubbe.lys.AutoBrightness1 /dev/stubbe/lys/AutoBrightness dev.stubbe.lys.AutoBrightness1 State
lysctl output resume-auto-brightness
```

The name is on the bus only while the service runs.

On NixOS, set `services.lys-power.autoBrightness.enable = true;` (see
[NixOS](/power/#nixos)). On other distributions, the packages install the user unit
without enabling it:

```sh
systemctl --user enable --now lys-power-brightness
```

Your user needs access to the camera, which logind grants the user at the
seat, and the backlight is written through logind's `SetBrightness`, so no
group membership is needed.

## Attention-aware dimming

As Face ID devices check whether you are looking before they dim, lys-shell's
idle policy can ask lys-power to look before it dims the screen. It is off
until you turn it on in lys-settings under **Idle**, or with the `attention`
key of lys-shell's [idle section](../shell/config/idle.md); the settings page
explains what the camera does first.

**The check.** When the dim's idle time is reached, the shell calls `Check()`
on `dev.stubbe.lys.Attention1` at `/dev/stubbe/lys/Attention` on the session
bus. The call starts the `lys-power-attention` user service through D-Bus
activation, so nothing runs, and no camera is touched, until the first check.
lys-power switches one camera on at the smallest frame size it offers, the
infrared camera first (a capture node that streams only greyscale frames,
lit by its own illuminator, so it sees a face in the dark), drops two frames
while the exposure settles and judges up to three, for well under a second.
Many infrared cameras keep their illuminator off until a vendor's own UVC
control turns it on; where lys-power knows that control for the camera's USB
vendor and product (the Chicony `04f2:b67c` of
[chicony-ir-toggle](https://github.com/PetePriority/chicony-ir-toggle) so
far), it sets it before each check, and it never tries a control it does not
know. A frame too dark to tell, an infrared camera whose illuminator is off for
example, hands over to the next camera. The answer is `present`, `absent` or
`unseen`:

- **present**, a face turned to the screen: the dim waits one dim interval,
  then the shell checks again. After three checks in a row without input it
  dims anyway, so a face-shaped poster cannot keep the screen on.
- **absent**, nobody, a turned head or the back of one: the screen dims at
  once. With "also turn the screen off sooner", the lock and screen-off
  stages that come after the dim follow within 30 seconds of it.
- **unseen**, when another application is using the camera, the session is
  locked or in the background, or every camera is too dark: the dim happens
  as it would without the check.

While the dim waits, the lock, screen-off and suspend stages set after it wait
too, each keeping its distance from the dim, so reading a long page neither
dims nor locks the screen. Any input starts everything from the beginning.

**The detector.** A face is found with [pico](https://github.com/nenadmarkus/pico)'s
frontal face cascade, compiled into lys-power, in pure Go: no model is
downloaded and nothing leaves the process. It finds faces turned to the
camera, not profiles. Its accuracy is held by tests on synthetic infrared and
colour frames, not pictures of anyone.

Without a camera the service answers every check with
`dev.stubbe.lys.Attention1.Error.NoCamera`. The shell dims as it would
without the check, and from the next input on it stops asking until it
restarts.
