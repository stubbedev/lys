---
title: idle
outline: [2, 3]
---

# idle

<div v-pre>

Built-in idle policy: keyboard backlight off, dim, lock, screens off,
suspend, lock before sleep.

Each stage runs after the session has been idle for its timeout, with
separate timeouts on AC and on battery.

A video, a game, an app that asks for it and the `idle-inhibit` module
hold every stage. Set `enable: false` to leave idle to swayidle or
hypridle.

## General

| Field | Type | Default | Description |
|---|---|---|---|
| `enable` | bool | `true` | Run the built-in idle policy. Turn it off when swayidle or hypridle handles idle, so the two do not both act. |
| `keyboard-backlight` | [`IdleTimeouts`](/shell/config/types#idle-timeouts) | `{...}` | Idle time before the keyboard backlight turns off. The next input turns it back on. It stays off while lys-power's automatic brightness finds the room bright. |
| `dim` | [`IdleTimeouts`](/shell/config/types#idle-timeouts) | `{...}` | Idle time before the backlights dim. |
| `attention` | [`IdleAttention`](/shell/config/types#idle-attention) | `"off"` | Look through the camera for a face before dimming. A face postpones the dim, three times at most. The picture is never kept or sent, and the camera is left alone while the session is locked or an app uses it. |
| `dim-percent` | [`IdleDimPercent`](/shell/config/types#idle-dim-percent) | `30` | Share of its level, in percent, a dimmed backlight keeps. Input restores the exact level it had. |
| `lock` | [`IdleTimeouts`](/shell/config/types#idle-timeouts) | `{...}` | Idle time before the session locks (through logind, which starts the lock screen). |
| `screen-off` | [`IdleTimeouts`](/shell/config/types#idle-timeouts) | `{...}` | Idle time before the outputs power off. Input powers them back on. |
| `suspend` | [`IdleTimeouts`](/shell/config/types#idle-timeouts) | `{...}` | Idle time before the system sleeps. |
| `suspend-action` | [`SleepAction`](/shell/config/types#sleep-action) | `"auto"` | How the session sleeps, through logind: the suspend stage, the power menu's Suspend and lys-wm's lid close, which follows a change at once unless lys-wm's `lid_action` names another sleep. |
| `lock-before-sleep` | bool | `true` | Lock the session before the system sleeps, and hold the sleep until the lock screen is up. With another locker, set `login.lock.external-confirms` if it tells logind that it locked. |

## Default configuration

```yaml
idle:
  enable: true
  keyboard-backlight:
    ac: never
    battery: 1m
  dim:
    ac: 4m
    battery: 2m
  attention: off
  dim-percent: 30
  lock:
    ac: 5m
    battery: 3m
  screen-off:
    ac: 10m
    battery: 5m
  suspend:
    ac: never
    battery: 15m
  suspend-action: auto
  lock-before-sleep: true
```


</div>
