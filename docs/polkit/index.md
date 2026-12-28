---
layout: home

hero:
  name: Polkit
  text: The administrator's password dialog
  tagline: When a program needs an administrator, Polkit asks for your password or fingerprint in the desktop's own dialog.
  image:
    src: /lys-polkit.svg
    alt: Polkit
  actions:
    - theme: brand
      text: Get started
      link: /polkit/guide/getting-started
    - theme: alt
      text: Install
      link: /polkit/guide/install
    - theme: alt
      text: GitHub
      link: https://github.com/stubbedev/lys/tree/main/polkit

features:
  - title: Password or fingerprint
    details: Whatever PAM asks for appears in the dialog, with the program that asked and what it wants to do.
  - title: Nothing to configure
    details: A user service that starts with the desktop and looks and speaks like the rest of it.
  - title: Take a permission back
    details: Some actions stay allowed for a few minutes. One command ends that.
    link: /polkit/guide/getting-started#end-what-is-still-allowed
  - title: Says when it fails
    details: If another agent is in the way, the service fails and its log says why.
    link: /polkit/guide/getting-started#troubleshooting
---
