---
title: Automatic brightness
---

# Automatic brightness

The screen follows the light in the room, and can stay on while you look at it.
Both are off until you turn them on.

## Turn it on

::: code-group

```nix [NixOS]
services.lys-power.autoBrightness.enable = true;
```

```sh [Other systems]
systemctl --user enable --now lys-power-brightness
```

:::

It reads the laptop's light sensor. Without one, it takes a short look through the
camera once a minute. With neither, the service fails and says what it looked for:

```sh
systemctl --user status lys-power-brightness
```

## Set the brightness yourself

Use the slider, a brightness key or any program. Automatic brightness then pauses
and leaves the screen alone. To hand it back, press **Resume** in the brightness
dropdown, or:

```sh
lysctl output resume-auto-brightness
```

The dimming when you step away does not count as a change.

On the `power-saver` profile the screen is 12% dimmer than the room asks for. In a
bright room, the keyboard's light stays off.

## Keep the screen on while you read

Before the screen dims, Shell can look through the camera for a face turned to
the screen. If you are there, it waits.

Turn it on under **Attention** on Settings' **Idle & Power** page, or in Shell's
config:

```yaml
idle:
  attention: postpone-dim
```

| Value | What it does |
| --- | --- |
| `off` | No look; the screen dims at its time |
| `postpone-dim` | A face postpones the dim. Nobody there dims at once |
| `sooner-when-absent` | The same, and with nobody there the lock and screen-off follow within 30 seconds |

Locking, screen-off and suspend wait along with the dim. After three looks in a
row without input it dims anyway, so a poster cannot keep the screen on.

An infrared camera is used first, so it works in the dark. When the camera is in
use, or the picture too dark, the screen dims as it would without the look.

## What the camera sees

- A picture is only reduced to one brightness number, or to "present" or "absent",
  in memory. None is saved, logged or sent.
- The camera is never switched on while the session is locked or in the
  background, nor for brightness while automatic brightness is paused.
- When another app uses the camera, Power leaves it alone.
- The camera's light comes on whenever it looks, and Shell's camera indicator
  names `lys-power`.

[How it works](/power/how-it-works#automatic-brightness) has the measuring, the
levels and the face detector.
