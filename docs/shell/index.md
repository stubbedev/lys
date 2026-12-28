---
layout: home

hero:
  name: Shell
  text: The bar, the launcher and everything around your windows
  tagline: Bar, notifications, launcher, wallpaper and the dialogs of your apps, in one program for any compositor with wlr-layer-shell.
  image:
    src: /lys.svg
    alt: lys-shell
  actions:
    - theme: brand
      text: Get started
      link: /shell/guide/getting-started
    - theme: alt
      text: Everyday use
      link: /shell/guide/everyday
    - theme: alt
      text: Config reference
      link: /shell/config/

features:
  - title: Bar
    details: Workspaces, media, clock, battery, network, sound, notifications, the system tray and some thirty more modules, laid out per monitor. A click on one opens its dropdown.
    link: /shell/guide/bars-and-layouts
    linkText: Lay out the bar
  - title: Launcher
    details: One field that finds apps, windows, files, settings, mail and events, does sums and conversions, runs the desktop and asks an AI.
    link: /shell/guide/launcher
    linkText: Use the launcher
  - title: Everyday tools
    details: Notifications with history and do not disturb, screenshots and recordings, a color picker, night light, a power menu and the lock screen.
    link: /shell/guide/everyday
    linkText: Everyday use
  - title: Looks
    details: More than 40 themes, colors taken from the wallpaper, and CSS for the rest.
    link: /shell/guide/themes
    linkText: Pick a theme
  - title: Your own modules and commands
    details: Show the output of any command in the bar, add scripts to the launcher, and drive all of it with lysctl.
    link: /shell/guide/custom-modules
    linkText: Make a module
  - title: Settings that apply at once
    details: Change things in the Settings window or in one YAML file with completion in your editor. Both take effect as you save.
    link: /shell/guide/editing-config
    linkText: Edit the config
  - title: Dialogs for every app
    details: The desktop portal for GTK, Qt, Electron and Flatpak apps, with file dialogs, the screen share picker, screenshots, printing and global shortcuts.
    link: /shell/config/portal
    linkText: Portal settings
  - title: Network and VPN
    details: Wi-Fi, wired and VPN from the bar, including GlobalProtect sign-in through the browser.
    link: /shell/guide/getting-started-nixos#vpn-profiles
    linkText: Declare a VPN on NixOS
---
