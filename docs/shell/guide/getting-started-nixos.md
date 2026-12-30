---
title: NixOS
---

# NixOS

Turn the shell on with one option in NixOS, and configure it in home-manager. [NixOS](/install/nixos) shows how to add the flake as an input, and how to get the whole desktop with one option.

## Install the shell

```nix
{ inputs, ... }:
{
  imports = [ inputs.lys.nixosModules.lys-shell ];
  programs.lys-shell.enable = true;
}
```

This installs the shell, Settings and `lysctl`, and makes the shell the desktop portal. Start it with home-manager's service below, with `programs.lys-shell.systemd.enable = true;`, or from your compositor.

## Configure it with home-manager

```nix
{ inputs, ... }:
{
  imports = [ inputs.lys.homeModules.lys-shell ];
  programs.lys-shell = {
    enable = true;
    settings = {
      bar.layout = [
        {
          monitor = "*";
          left = [ "dashboard" ];
          center = [ "clock" ];
          right = [ "battery" "audio" "systray" ];
        }
      ];
      modules.weather = {
        location = {
          name = "Denver";
          latitude = 39.74;
          longitude = -104.99;
        };
        units = "imperial";
      };
    };
  };
}
```

`settings` becomes `config.yaml`, with the keys of the [config reference](/shell/config/). The module also runs the shell as a user service of the Wayland session.

You can still change things in Settings: it writes `runtime.yaml` beside the linked file. [Convert those changes to Nix](#converting-settings-to-nix) when you want to keep them.

## Show your mail in the bar

Put `mail` in the layout and import `homeModules.lys-mail`; `homeModules.lys` imports it already. This module then turns `services.lys-mail.enable` on.

```nix
{
  imports = [ inputs.lys.homeModules.lys-shell inputs.lys.homeModules.lys-mail ];
  programs.lys-shell.settings.bar.layout = [
    { monitor = "*"; center = [ "clock" ]; right = [ "mail" "systray" ]; }
  ];
}
```

Add the accounts in Settings or with `services.lys-accounts.accounts`, not both. Passwords go to the Secret Service, never into the config.

## Set up the lock screen

```nix
{
  imports = [ inputs.lys.nixosModules.lys-login ];
  programs.lys-login.enable = true;
  programs.lys-login.lock.enable = true;
}
```

The first option puts `lys-login` on the `PATH`. The second declares `lys-shell`, the PAM service that [`login.lock.pam-service`](/shell/config/login) names by default. [Login](/login/) has more.

## VPN profiles

The shell signs in to OpenConnect VPNs itself: it asks for the password and the second factor in the network dropdown, and keeps the session for reconnects. Declare a VPN and it is in the dropdown:

```nix
{
  networking.networkmanager.enable = true;
  programs.lys-shell.vpn.profiles.work = {
    protocol = "gp";
    gateway = "vpn.example.org";
    username = "sam";
  };
}
```

From a terminal or a script, use `lysctl vpn connect NAME`, `lysctl vpn status` and `lysctl vpn watch`.

| Option | Default | Effect |
| --- | --- | --- |
| `name` | the attribute name | The name the network dropdown shows |
| `protocol` | required | The openconnect protocol, `gp` for GlobalProtect. The option's type lists those the shell signs in to; any other fails the evaluation |
| `gateway` | `null` | The gateway's host name or address, without a scheme or a path. The shell signs in to the gateway, not through a portal |
| `gatewayFile` | `null` | A file that holds the gateway instead. Set exactly one of the two |
| `username` | `null` | The user name. Without it or a file, the shell asks |
| `usernameFile` | `null` | A file that holds the user name instead. Not together with `username` |
| `sso` | `false` | Sign in through the browser (SAML) instead of with a user name and a password |

### Values from files

`gateway` and `username` end up in the Nix store, which everyone on the machine can read. To keep them out, name the files a secret manager such as sops-nix decrypts to:

```nix
{
  sops.secrets.vpn-work-gateway = { };
  sops.secrets.vpn-work-username = { };
  programs.lys-shell.vpn.profiles.work = {
    protocol = "gp";
    gatewayFile = config.sops.secrets.vpn-work-gateway.path;
    usernameFile = config.sops.secrets.vpn-work-username.path;
  };
}
```

After a file changes, run `systemctl restart lys-shell-vpn-profiles`.

::: details What a file may hold
Each path is absolute and outside the Nix store. The file holds the value alone on one line, without surrounding whitespace.

A file that is missing, unreadable or holds anything else fails the `lys-shell-vpn-profiles` service, and the journal names the path. That profile stays as it was; the others are written.
:::

::: details When you edit a declared profile
A profile edited in the dropdown or with `nmcli` stays as edited; delete it to have the declaration written again. Removing a declaration removes its profile unless it was edited.

Each profile is `/etc/NetworkManager/system-connections/lys-shell-vpn-<attribute>.nmconnection`, readable by root alone. It does not connect by itself.
:::

## Converting settings to Nix

Settings and `lysctl config set` write to `~/.config/lys-shell/runtime.yaml`. This prints `config.yaml` and `runtime.yaml` together as a Nix expression for `settings`, with [yq](https://github.com/mikefarah/yq) (`nixpkgs#yq-go`):

```sh
cd ~/.config/lys-shell
nix-instantiate --eval --strict \
  --argstr json "$(yq eval-all -o json '. as $f ireduce ({}; . * $f)' config.yaml runtime.yaml)" \
  --expr '{ json }: builtins.fromJSON json' | nixfmt
```

With only one of the files, use `yq -o json config.yaml` in its place.

## NixOS module

| Option | Default | Effect |
| --- | --- | --- |
| `programs.lys-shell.enable` | `false` | Install the shell |
| `programs.lys-shell.package` | the flake's package | Package to install |
| `programs.lys-shell.settingsApp.enable` | `true` | Install lys-settings too. Without it, the dashboard and the launcher have no settings app to open |
| `programs.lys-shell.settingsApp.package` | the flake's lys-settings | Package to install |
| `programs.lys-ctl.enable` | `true` with lys-shell | Install `lysctl`, which the bar's default clicks and the actions Settings offers run |
| `programs.lys-shell.systemd.enable` | `false` | Run `lys-shell shell` as a systemd user service. A notification sent before the shell is up starts it |
| `programs.lys-shell.systemd.target` | `"graphical-session.target"` | Target the service binds to |
| `programs.lys-shell.portal.enable` | `true` | Make the shell the desktop portal for every interface (through `xdg.portal`, with `mkDefault` routing) |
| `programs.lys-shell.autoInstallDependencies` | `false` | Enable BlueZ. NetworkManager, lys-power and PipeWire are left to you |
| `programs.lys-shell.vpn.profiles` | `{}` | [VPN profiles](#vpn-profiles) |

## home-manager module

| Option | Default | Effect |
| --- | --- | --- |
| `enable`, `package`, `settingsApp.*` | as above | As in the NixOS module |
| `settings` | `{}` | Written to `$XDG_CONFIG_HOME/lys-shell/config.yaml`. Empty leaves the file to you |
| `systemd.enable` | `true` | Run `lys-shell shell` as a systemd user service. A notification sent before the shell is up starts it. Turn it off if your compositor starts the shell |
| `systemd.target` | `config.wayland.systemd.target` | Target the service binds to: the Wayland session's, which the lys-wm module makes `lys-wm-session.target` |
| `autoInstallDependencies` | `false` | Install the tool that `styling.theme-provider` names (matugen, wallust or pywal) |
| `portal.enable` | `false` | Install the portal for your user: portal and D-Bus files, a user service, and a `portals.conf` that routes every interface to the shell. Use it outside NixOS; on NixOS use the system option |

home-manager does not install system services: NetworkManager, BlueZ, lys-power and PipeWire are the system's.
