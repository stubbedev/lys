---
title: NixOS
---

# NixOS

lys-shell comes from the lys flake as `nixosModules.lys-shell`, `homeModules.lys-shell` and `packages.${system}.lys-shell`; [NixOS](/install/nixos) adds the flake as an input.

## NixOS module

```nix
{ inputs, ... }:
{
  imports = [ inputs.lys.nixosModules.lys-shell ];
  programs.lys-shell.enable = true;
}
```

| Option | Default | Effect |
| --- | --- | --- |
| `programs.lys-shell.enable` | `false` | Install lys-shell. |
| `programs.lys-shell.package` | the flake's package | Package to install. |
| `programs.lys-shell.settingsApp.enable` | `true` | Also install lys-settings. Without it, `panel settings`, the dashboard and the launcher have no settings app to open. |
| `programs.lys-shell.settingsApp.package` | the flake's lys-settings | Package to install. |
| `programs.lys-ctl.enable` | `true` with lys-shell | Install `lysctl`, which the bar's default clicks and the actions lys-settings offers run. |
| `programs.lys-shell.systemd.enable` | `false` | Run `lys-shell shell` as a systemd user service, which a notification sent before the shell is up starts. |
| `programs.lys-shell.systemd.target` | `"graphical-session.target"` | Target the service binds to. |
| `programs.lys-shell.portal.enable` | `true` | Make lys-shell the xdg-desktop-portal backend for every interface (through `xdg.portal`, with `mkDefault` routing). |
| `programs.lys-shell.autoInstallDependencies` | `false` | Enable BlueZ. NetworkManager, lys-power and PipeWire are left to you. |
| `programs.lys-shell.vpn.profiles` | `{}` | OpenConnect VPN profiles lys-shell signs in to; see [VPN profiles](#vpn-profiles). |

### VPN profiles

lys-shell is NetworkManager's secret agent for OpenConnect VPNs: it signs in to the gateway itself, asking for the password and the second factor in the network dropdown and caching the session for reconnects. `vpn.profiles` declares the profiles it signs in to:

```nix
{
  networking.networkmanager.enable = true;
  programs.lys-shell.vpn.profiles.work = {
    protocol = "gp";
    gateway = "vpn.example.com";
    username = "me";
  };
}
```

| Option | Default | Effect |
| --- | --- | --- |
| `name` | the attribute name | The name the network dropdown shows. |
| `protocol` | required | The openconnect protocol, `gp` for GlobalProtect; one lys-shell signs in to itself, which the option's type lists. Any other fails the evaluation. |
| `gateway` | `null` | The gateway's host name or address, without a scheme or a path. lys-shell signs in to the gateway directly, not through a portal. Set exactly one of `gateway` and `gatewayFile`; both or neither fails the evaluation. |
| `gatewayFile` | `null` | An absolute path, outside the Nix store, to a file holding the gateway alone, read when the profile is written. |
| `username` | `null` | The sign-in username; `null`, with no `usernameFile`, asks for it. |
| `usernameFile` | `null` | An absolute path, outside the Nix store, to a file holding the username alone, read when the profile is written. Not with `username`; both fail the evaluation. |
| `sso` | `false` | Sign in through the browser (SAML) instead of a username and a password. |

Each profile is a system NetworkManager keyfile, `/etc/NetworkManager/system-connections/lys-shell-vpn-<attribute>.nmconnection`, root-owned and mode 0600: NetworkManager's openconnect plugin brings up system profiles only, so this is a NixOS option, not a home-manager one. The module adds the openconnect plugin to `networking.networkmanager.plugins`. The keyfile carries what the dropdown's own form writes: the secret flags that make NetworkManager ask lys-shell on every connect, a persistent tunnel that survives a change of network, and no autoconnect.

`lysctl vpn` lists the VPNs, brings one up or down and follows them from a terminal or a script: `lysctl vpn connect NAME`, `lysctl vpn status`, `lysctl vpn watch`.

The attribute name alone fixes the profile's UUID, which keys lys-shell's sign-in cache, so renaming the profile or moving its gateway keeps the cache. The `lys-shell-vpn-profiles` service writes a profile when it is missing or still exactly what it last wrote, and loads it into NetworkManager. A profile edited since, in the dropdown or with `nmcli`, is kept as edited; delete it to have the declaration written again. Removing a declaration removes its profile unless it was edited.

#### Values from files

`gateway` and `username` land in the world-readable Nix store. To keep them out of it, give `gatewayFile` and `usernameFile` instead, the paths a secret manager such as sops-nix decrypts to:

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

The store holds only the paths. The `lys-shell-vpn-profiles` service reads the files as root each time it runs and writes the same keyfile the plain strings would. A file holds the value alone on one line; one trailing newline is dropped, and the value must be what `gateway` or `username` accepts: not empty, one line, no surrounding whitespace. A file that is missing, unreadable or holds anything else fails the service with its path in the journal (never the value) and writes nothing for that profile, which keeps whatever it had; the other profiles are still written and loaded, and the service fails once they are. A changed file updates a profile nobody edited the next time the service runs (`systemctl restart lys-shell-vpn-profiles`); an edited profile stays as edited.

## home-manager module

```nix
{ inputs, ... }:
{
  imports = [ inputs.lys.homeModules.lys-shell ];
  programs.lys-shell = {
    enable = true;
    autoInstallDependencies = true;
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
        location = "Denver";
        units = "imperial";
      };
      styling.theme-provider = "wallust";
    };
  };
}
```

| Option | Default | Effect |
| --- | --- | --- |
| `enable`, `package`, `settingsApp.*` | as above | As in the NixOS module. |
| `systemd.target` | `config.wayland.systemd.target` | Target the service binds to: the Wayland session's, which the lys-wm module makes `lys-wm-session.target`. |
| `systemd.enable` | `true` | Run `lys-shell shell` as a systemd user service, which a notification sent before the shell is up starts. Turn off if your compositor starts the shell. |
| `settings` | `{}` | Written to `$XDG_CONFIG_HOME/lys-shell/config.yaml`. Empty leaves the file unmanaged. |
| `autoInstallDependencies` | `false` | Install the user-space tools the config needs: the `styling.theme-provider` tool (matugen, wallust or pywal). |
| `portal.enable` | `false` | Install the portal backend at user level (portal and D-Bus files, a user service, a `portals.conf` routing every interface to lys-shell). Use this outside NixOS; on NixOS use the system option. |

System services (NetworkManager, BlueZ, lys-power, PipeWire) are not installed by home-manager.

The `mail` module reads its counts from [lys-mail](/mail/). With `mail` in the layout and `homeModules.lys-mail` imported, this module turns `services.lys-mail.enable` on; `homeModules.lys` imports and turns it on whatever the layout. Add the accounts in Settings, under Mail, or with `services.lys-mail.accounts`, not both: Settings does not write over the file home-manager links. Each password goes to the Secret Service, never into the config.

## Lock screen

[lys-login](/login/) has its own NixOS module, `nixosModules.lys-login`. `programs.lys-login.enable` puts it on the `PATH`. `programs.lys-login.lock.enable` declares `lys-shell`, the PAM service [`login.lock.pam-service`](/shell/config/login) names by default.

## Converting settings to Nix

lys-settings and `lys-shell config set` write to `~/.config/lys-shell/runtime.yaml`. To turn `config.yaml` and `runtime.yaml` into a Nix expression for `settings`, using [yq](https://github.com/mikefarah/yq) (`nixpkgs#yq-go`):

```sh
cd ~/.config/lys-shell
nix-instantiate --eval --strict \
  --argstr json "$(yq eval-all -o json '. as $f ireduce ({}; . * $f)' config.yaml runtime.yaml)" \
  --expr '{ json }: builtins.fromJSON json' | nixfmt
```

With only one of the files, use `yq -o json config.yaml` in its place.
