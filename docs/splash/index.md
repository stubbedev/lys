---
layout: home

hero:
  name: Splash
  text: A quiet screen from power-on to login
  tagline: Shows a logo and progress while the computer starts, asks for disk passwords, and fades into the login screen. Takes the place of Plymouth.
  image:
    src: /lys-splash.svg
    alt: Splash
  actions:
    - theme: brand
      text: Get started
      link: /splash/guide/getting-started
    - theme: alt
      text: Install
      link: /splash/guide/install
    - theme: alt
      text: GitHub
      link: https://github.com/stubbedev/lys/tree/main/splash

features:
  - title: Your colours
    details: Colours, logo and throbber in one short file, or your computer maker's own logo.
    link: /splash/guide/configuration
  - title: Disk passwords
    details: A password typed once is tried on the next disk. Without a display it asks on the console.
    link: /splash/guide/getting-started#unlock-a-disk
  - title: Every display
    details: All of them at once, with rotated panels and high resolutions handled.
  - title: No flicker at login
    details: The login screen fades in over the splash's last picture.
  - title: Works where Plymouth did
    details: Answers Plymouth's own commands, so systemd and cryptsetup's scripts work unchanged.
    link: /splash/guide/command-line
---
