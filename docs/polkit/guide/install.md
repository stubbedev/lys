# Install

Polkit runs as a systemd user service. [Install](/install/) covers the whole
desktop.

## Home-manager

For NixOS or any distribution with nix:

```nix
{
  inputs.lys.url = "github:stubbedev/lys";

  # in the home-manager configuration
  imports = [inputs.lys.homeModules.lys-polkit];
  services.lys-polkit.enable = true;
  services.hyprpolkitagent.enable = false; # one agent per session
}
```

On NixOS, also set `security.polkit.enable = true;` in the system configuration.

## From source

There is no `.deb` or `.rpm`. On Debian, Ubuntu, Fedora and others, build it.
Requires the Go version declared in `go.mod`.

```sh
git clone https://github.com/stubbedev/lys
cd lys
go build -ldflags "-X main.version=$(git describe --always)" -o lys-polkit ./polkit/cmd/lys-polkit
install -Dm755 lys-polkit ~/.local/bin/lys-polkit
mkdir -p ~/.config/systemd/user
sed "s|@bindir@|$HOME/.local/bin|" polkit/dist/lys-polkit.service.in > ~/.config/systemd/user/lys-polkit.service
systemctl --user daemon-reload
systemctl --user enable --now lys-polkit.service
```

`systemd-userdbd.socket` must be running, because the names of the administrators come
from it:

```sh
sudo systemctl enable --now systemd-userdbd.socket
```

## Next

Turn off any other agent the session starts, and
[check that it works](/polkit/guide/getting-started#check-that-it-works).
