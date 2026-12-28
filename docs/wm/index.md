---
layout: home

hero:
  name: Window manager
  text: Windows that arrange themselves
  tagline: It places your windows beside each other, in tabs, on a scrolling strip or floating, on as many workspaces and displays as you have. Everything is a key away.
  image:
    src: /lys-wm.svg
    alt: Window manager
  actions:
    - theme: brand
      text: Learn the keys
      link: /wm/guide/getting-started
    - theme: alt
      text: Arrange windows
      link: /wm/guide/windows
    - theme: alt
      text: All settings
      link: /wm/config

features:
  - title: Arrange windows
    details: Side by side, stacked, in tabs, on a scrolling strip or floating.
    link: /wm/guide/windows
  - title: Workspaces and scratchpads
    details: Ten workspaces on the number keys, an overview of all of them, and a drop-down terminal.
    link: /wm/guide/workspaces
  - title: Keys, mouse and gestures
    details: Bind any key, button, swipe or screen corner to any action or command.
    link: /wm/guide/keys
  - title: Displays
    details: Place, scale, turn and mirror monitors, with adaptive sync and HDR.
    link: /wm/guide/displays
  - title: Window rules
    details: Decide where an app opens, how large, and what a screen share may see of it.
    link: /wm/guide/rules
  - title: Look and motion
    details: Gaps, borders, blur and animations, each one setting.
    link: /wm/guide/look
---

`lys-wm` is the compositor of the desktop: it draws the windows and takes the
keyboard, the mouse and the displays. The [Shell](/shell/) adds the bar, the
launcher and the notifications, and [`lysctl`](/ctl/) drives both from a
terminal.
