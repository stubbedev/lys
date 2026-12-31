{
  lib,
  lysGo,
  lys-docthumb,
  makeWrapper,
  xkeyboard-config,
  libva,
  vulkan-loader,
}: let
  # The libraries the binaries dlopen through purego: libvulkan (lys-lib's GPU renderer, which falls back to the
  # CPU without it, the portal's zero-copy dmabufs, which fall back to
  # shared memory, and the recorder's capture and H.264 encoding) and
  # libva with libva-drm (the recorder's encoder on a GPU whose Vulkan
  # driver encodes no video, Intel Xe2 among them; the VA driver itself
  # comes from the system's graphics stack). The portal speaks
  # PipeWire's protocol itself and loads no libpipewire.
  libs = [
    libva
    vulkan-loader
  ];

  # The binaries that draw through lys-ui and dlopen the GPU and media
  # libraries.
  wrapped = [
    "lys-shell"
    "lys-lock"
  ];
in
  lysGo.build {
    pname = "lys-shell";

    subPackages = [
      "shell/cmd/lys-shell"
      "shell/cmd/lys-lock"
    ];

    goPackages = ["desktop/cmd/install-icons"];

    resources = ["shell/resources"];

    ldflags = [
      "-s"
      "-w"
      "-X github.com/stubbedev/lys/lib/xkb.defaultRoot=${xkeyboard-config}/share/X11/xkb"
    ];

    # The suite runs in `just check` (it needs a compositor and D-Bus).
    doCheck = false;

    nativeBuildInputs = [makeWrapper];

    # The dlopened libraries on the loader path.
    postFixup = ''
      for bin in ${lib.concatStringsSep " " wrapped}; do
        wrapProgram $out/bin/$bin \
          --prefix LD_LIBRARY_PATH : "${lib.makeLibraryPath libs}"
      done
    '';

    # What the NixOS and home-manager modules read from the package.
    postInstall = ''
      ln -s ${lib.getExe lys-docthumb} $out/bin/lys-docthumb
      # Handler for the globalprotectcallback: URI scheme (GlobalProtect
      # SAML sign-in answers).
      install -Dm0644 shell/resources/dev.stubbe.lys.vpn-sso-callback.desktop -t $out/share/applications
      # Handler for lys-launcher://run/ links: they run a launcher row.
      install -Dm0644 shell/resources/dev.stubbe.lys.launcher-link.desktop -t $out/share/applications
      # Handler for lys: links from programs that ask for one by the scheme
      # alone: each goes on to the app of its kind.
      install -Dm0644 shell/resources/dev.stubbe.lys.link.desktop -t $out/share/applications
      # Gives the window that draws on a screenshot its name and icon.
      install -Dm0644 shell/resources/dev.stubbe.lys.markup.desktop -t $out/share/applications
      go tool install-icons $out/share/icons/hicolor/scalable/actions
      # Reference copy of the systemd user unit; the modules define their own.
      install -Dm0644 shell/resources/lys-shell.service shell/resources/session-component.conf -t $out/share/lys-shell
      # The activation of org.freedesktop.Notifications through that unit, for
      # the modules to install with it.
      substitute shell/resources/org.freedesktop.Notifications.service \
        $out/share/lys-shell/org.freedesktop.Notifications.service \
        --replace-fail /usr/bin/lys-shell "$out/bin/lys-shell"

      # The xdg-desktop-portal backend: the interface declaration, the D-Bus
      # activation file, and the reference unit and portals.conf.
      install -Dm0644 shell/resources/lys-shell.portal shell/resources/lys-shell-lys-wm.portal \
        -t $out/share/xdg-desktop-portal/portals
      install -d $out/share/dbus-1/services
      substitute shell/resources/org.freedesktop.impl.portal.desktop.lys.service \
        $out/share/dbus-1/services/org.freedesktop.impl.portal.desktop.lys.service \
        --replace-fail /usr/bin/lys-shell "$out/bin/lys-shell"
      for activation in shell/resources/dev.stubbe.lys.*.service; do
        substitute "$activation" "$out/share/dbus-1/services/$(basename "$activation")" \
          --replace-fail /usr/bin/lys-shell "$out/bin/lys-shell"
      done
      substitute shell/resources/xdg-desktop-portal-lys-shell.service \
        $out/share/lys-shell/xdg-desktop-portal-lys-shell.service \
        --replace-fail /usr/bin/lys-shell "$out/bin/lys-shell"
      install -Dm0644 shell/resources/lys-shell-portals.conf -t $out/share/lys-shell
    '';

    # The dev shell puts the same libraries on its loader path.
    passthru = {inherit libs wrapped;};

    licenses = {
      spdx = ../packaging/licenses.spdx;
      copyright = ../packaging/debian/copyright;
    };

    meta = {
      description = "Wayland desktop shell";
      homepage = "https://github.com/stubbedev/lys/tree/main/shell";
      mainProgram = "lys-shell";
      platforms = lib.platforms.linux;
    };
  }
