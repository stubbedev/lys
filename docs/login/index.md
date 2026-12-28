---
layout: home

hero:
  name: Login
  text: Log in and lock, one screen
  tagline: The login screen and the lock screen of the desktop, with your background, your clock and your fingerprint.
  image:
    src: /lys-login.svg
    alt: Login
  actions:
    - theme: brand
      text: Get started
      link: /login/guide/getting-started
    - theme: alt
      text: Install
      link: /login/install/nixos
    - theme: alt
      text: GitHub
      link: https://github.com/stubbedev/lys/tree/main/login

features:
  - title: Change how it looks
    details: Background, clock, user list and power buttons, from Settings or one config file.
    link: /login/guide/configuration
  - title: Lock the screen
    details: By hand, when idle or before sleep, with the song that plays and the battery in view.
    link: /login/guide/lock-screen
  - title: Fingerprint and autologin
    details: Log in with a finger, or skip the login screen after the disk's passphrase.
    link: /login/guide/sign-in
  - title: Opens your keyring
    details: The password you log in with also unlocks Secrets, or gnome-keyring.
    link: /login/guide/sign-in#the-keyring
---

<Shot name="login-greeter" alt="The login screen: the clock, a user's picture, the username and password fields and the power buttons" />
