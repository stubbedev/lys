# lys-shell's picker in xdg-desktop-portal-hyprland

Let xdg-desktop-portal-hyprland (XDPH) show lys-shell's picker when an app shares the
screen. You need this only if you keep XDPH;
[lys-shell's own portal](../portal/README.md) has the picker already.

In `~/.config/hypr/xdph.conf`:

```ini
screencopy {
  custom_picker_binary = /usr/bin/lys-shell portal share-picker
}
```

Give the absolute path: XDPH's `PATH` under systemd seldom has `lys-shell`. To have "Allow a
restore token" checked beforehand, add `--allow-token`.

## Share a single monitor without asking

An app such as Chrome asks which screen to share, and the picker asks again. Two ways to
skip the second question:

- **Restore tokens:** check "Allow a restore token" once. Later shares of that site do not
  ask.
- **The patch** `auto-select-single-monitor.patch`, for XDPH 1.3.12: with one monitor, a
  request for monitors alone shares it at once.

```nix
nixpkgs.overlays = [
  (final: prev: {
    xdg-desktop-portal-hyprland = prev.xdg-desktop-portal-hyprland.overrideAttrs (old: {
      patches = (old.patches or [ ]) ++ [ ./contrib/xdph/auto-select-single-monitor.patch ];
    });
  })
];
```

```ini
screencopy {
  auto_select_single_monitor = true
}
```
