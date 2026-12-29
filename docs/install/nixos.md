# NixOS

The repository is one flake, `github:stubbedev/lys`. Its modules set up the whole
desktop with one option, or each app by itself.

## The whole desktop

```nix
{
  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    home-manager.url = "github:nix-community/home-manager";
    lys.url = "github:stubbedev/lys";
  };
  outputs = {nixpkgs, home-manager, lys, ...}: {
    nixosConfigurations.host = nixpkgs.lib.nixosSystem {
      modules = [
        ./configuration.nix
        lys.nixosModules.lys
        home-manager.nixosModules.home-manager
        {
          programs.lys.enable = true;

          home-manager.users.alice = {
            imports = [lys.homeModules.lys];
            programs.lys.enable = true;
          };
        }
      ];
    };
  };
}
```

On NixOS, `programs.lys.enable` gives:

- lys-wm with its session, portal routing and login limits;
- lys-shell with lys-settings and its accounts service, as the portal backend for every interface;
- lys-login as `display-manager.service`, showing the greeter in the session's lys-wm, and the lock screen's PAM service;
- lys-files with its udev rule for phones and cameras;
- lys-power managing the battery's charge limit and the power profile;
- lys-secrets as the Secret Service, unlocked when you log in;
- lys-accounts with the accounts, started on first use;
- lys-calendar with the calendars, todos and reminders, started on first use,
  and lys-calendar-client for `.ics` files and `webcal:` addresses;
- lys-contacts with the contacts, started on first use, and lys-contacts-client, their window;
- lys-notes with the notes, started on first use, and lys-notes-client, their window;
- lys-mail as the mail service, with lys-mail-client as the `mailto:` handler;
- lys-splash in the systemd initrd, with a silent console.

In home-manager, it gives lys-wm with its session as `wayland.systemd.target`,
lys-shell bound to it, lys-polkit as the session's polkit agent, lys-mail, and
lys-viewer and lys-files as the [default applications](#default-applications).

Each part is set with `mkDefault`, so the app's own option turns it off:
`boot.lys-splash.enable = false;` keeps everything else.

### A root erased at boot

`programs.lys.persistence` lists the directories the enabled lys services
keep state in under `/var/lib`, each with its owner and mode, in the shape the
[impermanence](https://github.com/nix-community/impermanence) module takes:

```nix
{config, ...}: {
  environment.persistence."/persist".directories = config.programs.lys.persistence;
}
```

Each app's page has its options:

| App | Module | Options |
| --- | --- | --- |
| lys-wm | NixOS, home-manager | [Install](/wm/guide/install#nixos) |
| lys-shell | NixOS, home-manager | [NixOS](/shell/guide/getting-started-nixos) |
| lys-login | NixOS, home-manager | [NixOS](/login/install/nixos) |
| lys-settings | NixOS, home-manager | [Install](/settings/guide/install) |
| lys-polkit | home-manager | [Install](/polkit/guide/install) |
| lys-power | NixOS | [NixOS](/power/#nixos) |
| lys-secrets | NixOS, home-manager | [Nix options](/secrets/guide/configuration#nix-options) |
| lys-splash | NixOS | [Install](/splash/guide/install#nixos) |
| lys-accounts | NixOS, home-manager | [Running it](/accounts/#running-it) |
| lys-calendar | NixOS, home-manager | [Running it](/calendar/#running-it) |
| lys-contacts | NixOS, home-manager | [Running it](/contacts/#running-it) |
| lys-notes | NixOS, home-manager | [Running it](/notes/#running-it) |
| lys-agents | NixOS, home-manager | [Running it](/agents/#running-it) |
| lys-mail | NixOS, home-manager | [Running it](/mail/#running-it) |
| lys-viewer | home-manager | [Default applications](#default-applications) |
| lys-files | NixOS, home-manager | [Default applications](#default-applications) |

## What the flake provides

| Output | What it is |
| --- | --- |
| `packages.<system>.lys-<app>` | Each app: `lys-shell`, `lys-wm`, `lys-login`, `lys-settings`, `lys-viewer`, `lys-files`, `lys-polkit`, `lys-power`, `lys-secrets`, `lys-accounts`, `lys-calendar`, `lys-contacts`, `lys-notes`, `lys-agents`, `lys-mail`, `lys-splash` |
| `nixosModules.lys-<app>` | NixOS modules for lys-shell, lys-wm, lys-login, lys-settings, lys-files, lys-power, lys-secrets, lys-accounts, lys-calendar, lys-contacts, lys-notes, lys-agents, lys-mail and lys-splash |
| `homeModules.lys-<app>` | home-manager modules for lys-shell, lys-wm, lys-login, lys-settings, lys-polkit, lys-secrets, lys-viewer, lys-files, lys-accounts, lys-calendar, lys-contacts, lys-notes, lys-agents and lys-mail |
| `nixosModules.lys`, `homeModules.lys` | The whole desktop, below |
| `overlays.default` | Adds every lys package to `pkgs` |

Every module can be imported any number of times, from any number of files.

## Default applications

`homeModules.lys-viewer` and `homeModules.lys-files` install the app and can
make it the default for every MIME type its desktop entry declares: pictures,
videos and documents for lys-viewer, `inode/directory` for lys-files. The type
list is read from the installed desktop entry, so a type the app learns is
picked up with the package.

```nix
home-manager.users.alice = {
  imports = [lys.homeModules.lys-viewer lys.homeModules.lys-files];
  programs.lys-viewer = {
    enable = true;
    defaultApplication = true;
  };
  programs.lys-files = {
    enable = true;
    defaultApplication = true;
  };
};
```

| Option | Type | Default | What it does |
| --- | --- | --- | --- |
| `programs.lys-<app>.enable` | bool | `false` | Installs the package into `home.packages` |
| `programs.lys-<app>.package` | package | the flake's lys-viewer or lys-files | Package whose binary and desktop entry are used |
| `programs.lys-<app>.defaultApplication` | bool | `false` | Writes `mimeapps.list` naming the app's desktop entry the default for each type it declares; needs `enable` |

`xdg-mime query default image/png` then answers `dev.stubbe.lys.viewer.desktop`,
and `xdg-mime query default inode/directory` answers
`dev.stubbe.lys.files.desktop`. Types set in `xdg.mimeApps.defaultApplications`
keep their place ahead of the app.

## Only some of the apps

Import the module of the app instead, and turn it on:

```nix
{
  imports = [lys.homeModules.lys-shell lys.homeModules.lys-files];
  programs.lys-shell.enable = true;
  programs.lys-files.enable = true;
}
```

## Packages only

To install the packages without the modules, add the overlay and name them:

```nix
{
  nixpkgs.overlays = [lys.overlays.default];
  environment.systemPackages = with pkgs; [lys-wm lys-shell lys-settings];
}
```

To try lys-wm nested in your current Wayland session without installing
anything:

```sh
nix run github:stubbedev/lys#lys-wm
nix run github:stubbedev/lys#lys-wm -- --renderer soft   # if the GPU driver is unusable from Nix
```
