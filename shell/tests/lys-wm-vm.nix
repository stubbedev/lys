{
  pkgs,
  self,
}: let
  user = "alice";
  password = "lys-shell-vm";
  uid = 1000;
  runtimeDir = "/run/user/${toString uid}";

  inherit (import ./vm-tools.nix {inherit pkgs self;}) vmclick portalClient testApp;

  packages = self.packages.${pkgs.stdenv.hostPlatform.system};
  nextBuild = package: finish:
    pkgs.runCommand package.name
    {
      inherit (package) meta;
      passthru = pkgs.lib.optionalAttrs (package ? providedSessions) {
        inherit (package) providedSessions;
      };
    }
    ''
      old=${package}
      [ "''${#old}" -eq "''${#out}" ] || { echo "$out is not as long as $old" >&2; exit 1; }
      cp -a "$old" "$out"
      chmod -R u+w "$out"
      export LC_ALL=C
      find "$out" -type f -exec sed -i "s|$old|$out|g" {} +
      find "$out" -type l -print0 | while IFS= read -r -d "" link; do
        target=$(readlink "$link")
        case $target in
          "$old"*) ln -sfn "$out''${target#"$old"}" "$link" ;;
        esac
      done
      if grep -rqF "$old" "$out"; then
        echo "$out still names $old" >&2
        exit 1
      fi
      ${finish}
    '';
  nextWM = nextBuild packages.lys-wm ''printf '%s' "$out" >> "$out/bin/lys-wm"'';
  nextShell = nextBuild packages.lys-shell "";

  openProbe = pkgs.writeShellScript "lys-open-probe" ''
    printf '%s|%s\n' "$2" "''${GIO_LAUNCHED_DESKTOP_FILE:-}" > "/tmp/lys/opened-$1"
  '';
  probeEntry = name: mimeType: ''
    [Desktop Entry]
    Type=Application
    Name=Probe ${name}
    Exec=${openProbe} ${name} %u
    MimeType=${mimeType};
  '';

  probeType = "application/x-lys-probe";
  probeMime = pkgs.writeTextDir "share/mime/packages/lys-probe.xml" ''
    <?xml version="1.0" encoding="UTF-8"?>
    <mime-info xmlns="http://www.freedesktop.org/standards/shared-mime-info">
      <mime-type type="${probeType}">
        <comment>lys probe document</comment>
        <glob pattern="*.lysprobe"/>
      </mime-type>
    </mime-info>
  '';

  clipboardScript = pkgs.writeText "lys-shell-clipboard.py" ''
    import json
    import os
    import time

    clip_bus = "XDG_RUNTIME_DIR=${runtimeDir} DBUS_SESSION_BUS_ADDRESS=unix:path=${runtimeDir}/bus"
    clip_sock = machine.succeed("ls ${runtimeDir}/lys-wm/*.sock").split()[0]
    clip_env = f"{clip_bus} LYS_WM_SOCKET={clip_sock} WAYLAND_DISPLAY={os.path.basename(clip_sock)[: -len('.sock')]}"

    def clip_run(command):
        return machine.succeed(f"su - ${user} -c '{clip_env} {command}'")

    def clip_try(command):
        return machine.execute(f"su - ${user} -c '{clip_env} {command}'")

    def clip_bg(command, log):
        machine.succeed(f"su - ${user} -c '{clip_env} {command} > /tmp/lys/{log} 2>&1 &'")

    def clip_wait(what, check, tries=30, pause=0.5):
        for _ in range(tries):
            if check():
                return
            time.sleep(pause)
        raise Exception("timed out waiting for " + what)

    def pasted_text():
        code, text = clip_try("timeout 5 wl-paste -n")
        return text if code == 0 else None

    def copy_then_exit(args, want_served):
        machine.succeed(f"su - ${user} -c '{clip_env} wl-copy --foreground {args} > /tmp/lys/wl-copy.log 2>&1 & echo $! > /tmp/lys/wl-copy.pid'")
        clip_wait("the copy on the clipboard", want_served)
        time.sleep(1)
        if machine.execute("kill $(cat /tmp/lys/wl-copy.pid)")[0] != 0:
            raise Exception("wl-copy left before it was killed: " + machine.execute("cat /tmp/lys/wl-copy.log")[1])
        machine.wait_until_fails("kill -0 $(cat /tmp/lys/wl-copy.pid)", timeout=10)

    def launcher_open():
        return any(l["namespace"] == "lys-shell-launcher" for l in json.loads(clip_run("lysctl compositor layers --json")))

    def active_app():
        return next((w["app_id"] for w in json.loads(clip_run("lysctl window list --json")) if w["focused"]), None)

    try:
        with subtest("a copy outlives the client that made it"):
            copy_then_exit("lys-survives", lambda: pasted_text() == "lys-survives")
            clip_wait("the shell to take the text over", lambda: pasted_text() == "lys-survives")

            clip_run("grim -t png -g \"0,0 16x16\" /tmp/lys/clip.png")
            copy_then_exit("--type image/png < /tmp/lys/clip.png", lambda: "image/png" in clip_try("timeout 5 wl-paste --list-types")[1])
            clip_wait("the shell to take the image over", lambda: clip_try("timeout 5 wl-paste --type image/png | cmp - /tmp/lys/clip.png")[0] == 0)

        with subtest("a secret copy goes with its client"):
            copy_then_exit("--type x-kde-passwordManagerHint hunter2", lambda: "x-kde-passwordManagerHint" in clip_try("timeout 5 wl-paste --list-types")[1])
            for _ in range(6):
                types = clip_try("timeout 5 wl-paste --list-types")
                if types[0] == 0:
                    raise Exception(f"the clipboard offers {types[1]!r} after the secret's client exited, want it empty")
                time.sleep(0.5)

        with subtest("a clipboard pick pastes into the focused terminal"):
            clip_run("wl-copy picked-entry")
            clip_wait("the pick on the clipboard", lambda: pasted_text() == "picked-entry")
            time.sleep(1)
            clip_run("wl-copy newer-entry")
            clip_wait("the newer copy on the clipboard", lambda: pasted_text() == "newer-entry")
            time.sleep(1)

            terminals = len(json.loads(clip_run("lysctl window list --json")))
            clip_run('lysctl compositor dispatch "exec foot"')
            clip_wait("a new foot window", lambda: len(json.loads(clip_run("lysctl window list --json"))) == terminals + 1, tries=60)
            clip_wait("the new foot focused", lambda: active_app() == "foot", tries=60)
            time.sleep(2)
            machine.send_chars("cat > /tmp/lys/pasted\n")
            time.sleep(1)

            clip_bg("lysctl launcher -show clipboard", "dismissed.log")
            clip_wait("the clipboard launcher", launcher_open)
            time.sleep(1)
            machine.send_chars("picked")
            time.sleep(1)
            machine.send_key("esc")
            clip_wait("the dismissed launcher to close", lambda: not launcher_open())
            clip_wait("foot focused after the dismissal", lambda: active_app() == "foot")
            time.sleep(1)

            clip_bg("lysctl launcher -show clipboard", "picked.log")
            clip_wait("the clipboard launcher again", launcher_open)
            time.sleep(1)
            machine.send_chars("picked")
            time.sleep(1)
            machine.send_key("ret")
            clip_wait("the launcher to close on the pick", lambda: not launcher_open())
            clip_wait("foot focused after the pick", lambda: active_app() == "foot")
            time.sleep(2)
            machine.send_key("ret")
            machine.send_key("ctrl-d")
            clip_wait("cat to finish", lambda: machine.execute("pgrep -x -u ${user} cat")[0] != 0)
            got = machine.succeed("cat /tmp/lys/pasted")
            machine.screenshot("22-clipboard-pick-pasted")
            if got != "picked-entry\n":
                raise Exception(f"foot received {got!r}, want the picked entry pasted once and nothing from the dismissal")
            if pasted_text() != "picked-entry":
                raise Exception("the pick is not on the clipboard after the paste")
    finally:
        print(machine.execute("journalctl --no-pager -o cat SYSLOG_IDENTIFIER=lys-shell | grep -i -e clipboard -e launcher | tail -n 40")[1])
  '';

  flatWallpaper =
    pkgs.runCommand "flat-wallpaper.png" {nativeBuildInputs = [pkgs.imagemagick];}
    ''
      magick -size 64x64 xc:'#20242c' "png:$out"
    '';
in {
  name = "lys-shell";
  outputs = [
    "Virtual-1"
    "Virtual-2"
  ];
  backgroundOnly = false;
  lysWMArgs = "--holder";
  next = {
    programs.lys-wm.package = nextWM;
    programs.lys-shell.package = nextShell;
  };

  lysWMConfig = builtins.toJSON {
    input.keyboard = {
      layout = "us,de";
      options = "grp:alt_shift_toggle";
    };
    client_hotkeys = true;
    binds = [
      {
        chord = "SUPER + R";
        action = "submap resize";
      }
    ];
    submaps.resize = [
      {
        chord = "Escape";
        action = "submap reset";
      }
    ];
  };

  home.".config/mimeapps.list" = ''
    [Default Applications]
    x-scheme-handler/https=lys-probe-browser.desktop;
  '';
  home.".local/share/applications/lys-probe-browser.desktop" = probeEntry "browser" "x-scheme-handler/https";
  home.".local/share/applications/lys-probe-other.desktop" = probeEntry "other" "x-scheme-handler/https";
  home.".local/share/applications/lys-probe-a.desktop" = probeEntry "a" "x-scheme-handler/lysprobe";
  home.".local/share/applications/lys-probe-b.desktop" = probeEntry "b" "x-scheme-handler/lysprobe";
  home.".local/share/applications/lys-probe-c.desktop" = probeEntry "c" probeType;
  home.".local/share/applications/lys-probe-d.desktop" = probeEntry "d" probeType;

  home.".config/lys-shell/config.yaml" = builtins.toJSON {
    login.lock = {
      enabled = true;
    };
    animations.indicators = false;
    osd.duration = 8000;
    wallpaper.wallpaper = "${flatWallpaper}";
    bar.layout = [
      {
        monitor = "*";
        left = [
          "workspaces"
          "window-title"
        ];
        center = ["clock"];
        right = [
          "keybind-mode"
          "keyboard-input"
          "notifications"
        ];
      }
    ];
  };

  machineConfig = {
    imports = [
      self.nixosModules.lys-shell
      self.nixosModules.lys-login
    ];

    programs.lys-shell = {
      enable = true;
      systemd.enable = true;
      systemd.target = "lys-wm-session.target";
    };
    programs.lys-login = {
      enable = true;
      lock.enable = true;
    };

    environment.sessionVariables.LIBGL_ALWAYS_SOFTWARE = "1";
    hardware.graphics.extraPackages = [pkgs.mesa];
    fonts.packages = [pkgs.inter];

    users.users.${user}.extraGroups = [
      "video"
      "render"
      "input"
    ];

    services.pipewire.enable = true;

    security.auditd.enable = true;
    security.audit.enable = true;
    security.audit.rules = [
      "-a always,exit -F arch=b64 -S execve,execveat -F uid=${toString uid} -k user-exec"
    ];

    environment.systemPackages = [
      portalClient
      testApp
      vmclick
      pkgs.foot
      pkgs.grim
      pkgs.wl-clipboard
      pkgs.file
      pkgs.libnotify
      probeMime
    ];
  };

  scripts = [
    (pkgs.writeText "lys-shell.py" ''
      import json
      import os
      import re
      import time

      machine.succeed("install -d -m 0777 /tmp/lys", "echo ${user}:${password} | chpasswd")

      def shell_log():
          return machine.execute("journalctl --no-pager -o cat SYSLOG_IDENTIFIER=lys-shell")[1]

      bus = "XDG_RUNTIME_DIR=${runtimeDir} DBUS_SESSION_BUS_ADDRESS=unix:path=${runtimeDir}/bus"

      def logs():
          print(machine.execute("journalctl -b --no-pager -t lys-wm | tail -n 80; tail -n 80 /tmp/lys/*.log; tail -n 40 /tmp/lys/events.jsonl")[1])
          print(shell_log()[-8000:])
          print(machine.execute(f"su - ${user} -c '{bus} systemctl --user status --no-pager lys-shell.service lys-wm-session.target graphical-session.target'")[1])

      def wait(what, check, tries=60, pause=1.0):
          for _ in range(tries):
              if check():
                  return
              time.sleep(pause)
          raise Exception("timed out waiting for " + what)

      try:
          wait("lys-wm's socket", lambda: machine.execute("ls ${runtimeDir}/lys-wm/*.sock")[0] == 0, tries=120)
          sock = machine.succeed("ls ${runtimeDir}/lys-wm/*.sock").split()[0]
          display = os.path.basename(sock)[: -len(".sock")]
          env = f"{bus} LYS_WM_SOCKET={sock} WAYLAND_DISPLAY={display}"

          def run(command):
              return machine.succeed(f"su - ${user} -c '{env} {command}'")

          def run_bg(command, log):
              machine.succeed(f"su - ${user} -c '{env} {command} > /tmp/lys/{log} 2>&1 &'")

          def lysctl(args):
              return json.loads(run(f"lysctl {args} --json"))

          def focused(field):
              return next((w[field] for w in lysctl("window list") if w["focused"]), None)

          def dispatch(action):
              run(f'lysctl compositor dispatch "{action}"')

          def events(kind):
              found = []
              for line in machine.execute("cat /tmp/lys/events.jsonl")[1].splitlines():
                  try:
                      event = json.loads(line)
                  except ValueError:
                      continue
                  if event.get("event") == kind:
                      found.append(event)
              return found

          def region(x, y, w, h):
              return run(f"grim -t ppm -g \"{x},{y} {w}x{h}\" - | tail -n +4 | sha256sum").split()[0]

          def settled(rect):
              shown = [region(*rect)]
              def still():
                  shown.append(region(*rect))
                  return shown[-1] == shown[-2]
              wait(f"{rect} to stop changing", still, tries=20, pause=0.25)
              return shown[-1]

          def colors(x, y, w, h):
              return int(run(f"grim -t ppm -g \"{x},{y} {w}x{h}\" - | tail -n +4 | od -An -v -tx1 -w3 | sort -u | wc -l"))

          def shot(name):
              machine.screenshot(name)
              for o in outputs():
                  path = f"/tmp/lys/{name}-{o['name']}.png"
                  run(f"grim -o {o['name']} {path}")
                  machine.copy_from_machine(path)

          def outputs():
              return sorted(lysctl("output list"), key=lambda o: o["name"])

          def windows():
              return lysctl("window list")

          def focused_workspace():
              return [w["id"] for w in lysctl("workspace list") if w["focused"]]

          def count(line):
              return shell_log().count(line)

          run_bg("lysctl compositor watch --json", "events.jsonl")

          wait("both outputs", lambda: [o["name"] for o in outputs()] == ["Virtual-1", "Virtual-2"])
          first, second = outputs()
          print("outputs:", first, second)

          def bar_strip(o):
              r = o["rect"]
              return (r["x"], r["y"], r["width"], 24)

          for o in (first, second):
              wait(f"the bar on {o['name']}", lambda o=o: colors(*bar_strip(o)) > 2, tries=120)
          shot("01-bars")

          def cgroup(command):
              return machine.succeed(f"cat /proc/$(pgrep -o -u ${user} -f '^[^ ]*{command}')/cgroup").strip()

          for unit in ("lys-shell.service", "xdg-desktop-portal-lys-shell.service"):
              protection = run(f"systemctl --user show -p Slice -p MemoryLow -p ManagedOOMPreference -p OOMScoreAdjust {unit}").split()
              if sorted(protection) != ["ManagedOOMPreference=avoid", "MemoryLow=268435456", "OOMScoreAdjust=100", "Slice=session.slice"]:
                  raise Exception(f"{unit} runs with {protection}, want the session component's memory protection")
          journal = machine.succeed("journalctl -b --no-pager -o cat").splitlines()
          listening = next(i for i, line in enumerate(journal) if line.startswith("lys-wm: listening on"))
          shell_started = next(i for i, line in enumerate(journal) if line.startswith("Started lys-shell desktop shell"))
          between = [line for line in journal[listening:shell_started] if line.startswith(("Starting ", "Started "))]
          print("unit jobs between lys-wm listening and lys-shell:", between)
          if shell_started < listening or len(between) > 2 or any("Portal" in line for line in between):
              raise Exception(f"lys-shell started at journal line {shell_started}, lys-wm listened at {listening}, with these jobs between: {between}")
          timeouts = [line for line in journal if "notification daemon capabilities" in line or "context deadline exceeded" in line]
          if timeouts:
              raise Exception(f"a D-Bus call timed out at login: {timeouts}")
          shell_deps = run("systemctl --user show -P After -P Wants lys-shell.service")
          if "xdg-desktop-portal.service" in shell_deps:
              raise Exception(f"lys-shell.service orders itself after the portal frontend: {shell_deps}")
          offered = run("busctl --user get-property org.freedesktop.portal.Desktop /org/freedesktop/portal/desktop org.freedesktop.portal.Notification SupportedOptions")
          for option in ("im.reply-with-text", "call.accept", "call.incoming"):
              if f'"{option}"' not in offered:
                  raise Exception(f"the portal offers {offered.strip()}, without {option}")
          shell_pid = run("systemctl --user show -P MainPID lys-shell.service").strip()
          shell_oom = machine.succeed(f"cat /proc/{shell_pid}/oom_score_adj").strip()
          if shell_oom != "100":
              raise Exception(f"lys-shell's oom_score_adj is {shell_oom}, want 100")

          def shell_execs(since):
              records = machine.execute("ausearch --raw -k user-exec")[1]
              return [
                  line for line in records.splitlines()
                  if line.startswith("type=SYSCALL") and "lys-shell" in line
                  and float(line.split("msg=audit(", 1)[1].split(":", 1)[0]) > since
              ]

          def middle_of(o):
              r = o["rect"]
              return (r["x"] + r["width"] // 4, r["y"] + r["height"] // 4, r["width"] // 2, r["height"] // 2)

          def middles():
              return [region(*middle_of(o)) for o in (first, second)]

          calm = middles()
          since = float(machine.succeed("date +%s.%N"))
          dispatch("global dev.stubbe.lys.shell:launcher")
          wait("the launcher through its global shortcut", lambda: middles() != calm, tries=30)
          shot("02-launcher-from-its-shortcut")
          machine.send_key("esc")
          wait("the launcher to close", lambda: middles() == calm, tries=30)
          hidden = False
          for action in ("bar-toggle", "bar-toggle", "bar-hide", "bar-show"):
              hidden = action == "bar-hide" or action == "bar-toggle" and not hidden
              dispatch(f"global dev.stubbe.lys.shell:{action}")
              for o in (first, second):
                  wait(f"{action} on {o['name']}", lambda o=o: (colors(*bar_strip(o)) <= 2) == hidden, tries=30)
          started = shell_execs(since)
          if started:
              print("\n".join(started))
              print(machine.execute("ausearch -i -k user-exec | tail -n 60")[1])
              raise Exception(f"the shortcuts started lys-shell {len(started)} times, want none")
          run("lys-shell --version")
          wait("the exec count to see a CLI run", lambda: len(shell_execs(since)) > 0, tries=10)

          dispatch("exec foot")
          wait("a foot window", lambda: len(windows()) == 1, tries=60)
          foot = windows()[0]
          print("foot:", foot)
          out = next(o for o in outputs() if o["name"] == foot["output"])
          if foot["rect"]["y"] - out["rect"]["y"] < 20:
              raise Exception(f"the window starts at {foot['rect']} on {out}: the bar reserves no space")
          wait("foot focused", lambda: focused("app_id") == "foot")
          if "/app.slice/" not in cgroup("foot"):
              raise Exception(f"foot runs in {cgroup('foot')}, want a scope under app.slice")
          time.sleep(2)
          shot("02-foot-focused")

          above_foot = foot["rect"]["y"] - out["rect"]["y"]
          bar_y = out["rect"]["y"] + above_foot // 2

          def title_strip(o):
              r = o["rect"]
              return (r["x"], r["y"], r["width"] // 3, above_foot)

          def right_strip(o):
              r = o["rect"]
              return (r["x"] + r["width"] * 2 // 3, r["y"], r["width"] // 3, above_foot)

          titled = region(*title_strip(out))
          machine.send_chars("PS1='$ '\n")
          machine.send_chars("printf '\\033]2;renamed-by-test\\007'\n")
          wait("the new title", lambda: focused("title") == "renamed-by-test")
          wait("the bar to show the new title", lambda: region(*title_strip(out)) != titled, tries=20)
          shot("03-title-renamed")

          renamed = region(*title_strip(out))
          shown = lysctl("workspace list")
          print("workspaces:", shown)
          dispatch("workspace 5")
          wait("workspace 5 focused", lambda: focused_workspace() == [5])
          wait("the bar to follow the empty workspace", lambda: region(*title_strip(out)) != renamed, tries=20)
          shot("04-workspace-5")
          print("workspaces:", lysctl("workspace list"))

          def click(x, y):
              layout = outputs()
              width = max(o["rect"]["x"] + o["rect"]["width"] for o in layout)
              height = max(o["rect"]["y"] + o["rect"]["height"] for o in layout)
              run(f"vmclick {x} {y} {width} {height}")

          clicked = None
          for x in range(out["rect"]["x"] + 6, out["rect"]["x"] + 160, 6):
              click(x, bar_y)
              time.sleep(0.5)
              if focused_workspace() == [foot["workspace"]]:
                  clicked = x
                  break
          if clicked is None:
              raise Exception(f"no click on the bar switched back to workspace {foot['workspace']}")
          print("workspace segment clicked at x =", clicked)
          wait("the bar's dispatch in the event stream", lambda: any(e["action"] == f"workspace {foot['workspace']}" for e in events("dispatch")))
          shot("05-workspace-clicked")

          plain = region(*right_strip(out))
          dispatch("submap resize")
          wait("the submap event", lambda: any(e["submap"] == "resize" for e in events("submap")))
          wait("the keybind mode to show", lambda: region(*right_strip(out)) != plain, tries=20)
          shot("06-submap-resize")
          machine.send_key("esc")
          wait("the submap reset", lambda: any(e["submap"] == "" for e in events("submap")))
          wait("the keybind mode to hide", lambda: region(*right_strip(out)) == plain, tries=20)

          centre = out["rect"]["x"] + out["rect"]["width"] // 2
          below_clock = (centre - 100, out["rect"]["y"] + above_foot, 200, 120)
          away = (out["rect"]["x"] + out["rect"]["width"] - 60, out["rect"]["y"] + out["rect"]["height"] - 60)

          def typed_reaches_foot(name):
              machine.send_chars(f"touch /tmp/lys/{name}\n")
              wait(f"{name} from keys typed into foot", lambda: machine.execute(f"test -e /tmp/lys/{name}")[0] == 0, tries=20)

          closed = region(*below_clock)
          click(centre, bar_y)
          wait("the clock's dropdown to open", lambda: region(*below_clock) != closed, tries=20)
          settled(below_clock)
          seconds = int(machine.succeed("date +%S"))
          if seconds > 40:
              time.sleep(61 - seconds)
          opened = settled(below_clock)
          shot("06a-dropdown-open")
          typed_reaches_foot("key-beside-dropdown")
          if region(*below_clock) != opened:
              raise Exception("a key typed beside the open dropdown closed or changed it")
          if focused("app_id") != "foot":
              raise Exception("the open dropdown took the focus from foot")

          click(*away)
          wait("a click away to close the dropdown", lambda: region(*below_clock) == closed, tries=20)
          shot("06b-dropdown-clicked-away")
          typed_reaches_foot("key-after-click-away")

          click(centre, bar_y)
          wait("the dropdown to reopen for Esc beside it", lambda: region(*below_clock) != closed, tries=20)
          reopened = settled(below_clock)
          machine.send_key("esc")
          wait("Esc beside the dropdown to close it", lambda: region(*below_clock) != reopened, tries=20)
          if focused("app_id") != "foot":
              raise Exception("Esc beside the dropdown took the focus from foot")
          typed_reaches_foot("esc-beside")

          click(centre, bar_y)
          wait("the dropdown to reopen", lambda: region(*below_clock) != closed, tries=20)
          settled(below_clock)
          click(centre, below_clock[1] + 20)
          time.sleep(0.5)
          machine.send_key("esc")
          wait("Esc to close the dropdown it reached", lambda: region(*below_clock) == closed, tries=20)
          typed_reaches_foot("key-after-esc")

          dispatch("workspace 6")
          wait("workspace 6 focused", lambda: focused_workspace() == [6])
          time.sleep(1)
          r = out["rect"]
          toast_area = (r["x"] + r["width"] // 4, r["y"] + r["height"] // 2, r["width"] // 2, r["height"] // 2 - 40)
          if colors(*toast_area) != 1:
              raise Exception("the toast area is not empty before the layout switch")
          before = region(*right_strip(out))
          machine.send_key("alt-shift")
          wait("the layout event", lambda: any(e["layout"]["index"] == 1 for e in events("layout")))
          print("layout events:", events("layout"))
          wait("the layout toast", lambda: colors(*toast_area) > 1, tries=20, pause=0.25)
          shot("07-layout-toast")
          wait("the keyboard layout module", lambda: region(*right_strip(out)) != before, tries=20)
          machine.send_key("alt-shift")
          wait("the layout back", lambda: events("layout")[-1]["layout"]["index"] == 0)

          run("lysctl widget toast --duration 6s Hello-from-the-test")
          wait("the CLI toast", lambda: colors(*toast_area) > 1, tries=20, pause=0.25)
          shot("08-cli-toast")

          dispatch("workspace " + str(foot["workspace"]))
          wait("foot focused again", lambda: focused("app_id") == "foot")
          path = lysctl(f"capture output {out['name']}")["file"]
          print(path)
          machine.succeed(f"test -s '{path}'")
          size = machine.succeed(f"file '{path}'")
          if f"{out['rect']['width']} x {out['rect']['height']}" not in size:
              raise Exception(f"the output screenshot is {size}, want the output's size")
          path = lysctl("capture window")["file"]
          print(path)
          size = machine.succeed(f"file '{path}'")
          if f"{foot['rect']['width']} x {foot['rect']['height']}" not in size:
              raise Exception(f"the window screenshot is {size}, want foot's {foot['rect']}")
          machine.copy_from_machine(path)

          run("lysctl session lock")
          wait("the session lock", lambda: count("lock: session locked (2 monitors)") == 1)
          if "/session.slice/" not in cgroup("lys-login lock"):
              raise Exception(f"the lock screen runs in {cgroup('lys-login lock')}, want a scope under session.slice")
          time.sleep(1)
          shot("10-locked")
          machine.send_chars("${password}\n")
          wait("the unlock", lambda: count("lock: session unlocked") == 1)
          shot("11-unlocked")

          run("lysctl session lock")
          wait("the second lock", lambda: count("lock: session locked (2 monitors)") == 2)
          machine.succeed("pkill -KILL -f 'lys-login lock'")
          wait("the shell to re-acquire the lock", lambda: "still locked; re-acquiring" in shell_log() and count("lock: session locked (2 monitors)") == 3, tries=60)
          time.sleep(1)
          shot("12-relocked-after-the-lock-client-died")
          run("systemctl --user kill --signal=KILL lys-shell.service")
          wait("the restarted shell to find the lock held", lambda: count("another lys-login already holds the session locked") >= 1, tries=60)
          machine.send_chars("${password}\n")
          wait("the unlock after the restart", lambda: count("lock: session unlocked") == 2)
          for o in (first, second):
              wait(f"the bar on {o['name']} after the restart", lambda o=o: colors(*bar_strip(o)) > 2)
          shot("13-unlocked-after-restart")

          def capture(name, o):
              path = f"/tmp/lys/{name}.ppm"
              run(f"grim -t ppm -o {o['name']} {path}")
              machine.copy_from_machine(path)
              with open(os.path.join(os.environ["out"], f"{name}.ppm"), "rb") as f:
                  data = f.read()
              header = data.split(b"\n", 3)
              width, height = map(int, header[1].split())
              return width, height, header[3]

          def changed_box(before, after):
              width, height, a = before
              _, _, b = after
              rows = [y for y in range(foot["rect"]["y"], height) if a[y * width * 3 : (y + 1) * width * 3] != b[y * width * 3 : (y + 1) * width * 3]]
              if not rows:
                  return None
              cols = [x for x in range(width) if any(a[(y * width + x) * 3 : (y * width + x) * 3 + 3] != b[(y * width + x) * 3 : (y * width + x) * 3 + 3] for y in range(rows[0], rows[-1] + 1, 4))]
              return cols[0], rows[0], cols[-1], rows[-1]

          def layers_open(namespace):
              still = set()
              for e in events("layer"):
                  if e["namespace"] != namespace:
                      continue
                  if e["change"] == "open":
                      still.add(e["id"])
                  elif e["change"] == "close":
                      still.discard(e["id"])
              return still

          def calm_capture(name):
              wait("the portal dialogs to leave the screen", lambda: not layers_open("lys-shell-portal-dialog"), tries=30)
              return capture(name, out)

          def confirm_points():
              return re.findall(r"portal dialogs: confirm at \((-?\d+),(-?\d+)\)", shell_log())

          def allow(mode, log, name, by_key=False):
              calm = calm_capture("before-" + name)
              shown = len(confirm_points())
              machine.succeed(f"su - ${user} -c '{env} portal-client {mode} > /tmp/lys/{log} 2>&1 &'")

              def dialog_shown():
                  box = changed_box(calm, capture(name, out))
                  return box is not None and box[2] - box[0] > 100

              wait(f"the {mode} consent dialog", dialog_shown, tries=30)
              time.sleep(1)
              shot(name)
              box = changed_box(calm, capture(name, out))
              print(f"{mode} consent dialog at", box)
              if by_key:
                  machine.send_key("tab")
                  machine.send_key("ret")
              else:
                  wait(f"the {mode} dialog's confirm button on screen", lambda: len(confirm_points()) > shown)
                  x, y = map(int, confirm_points()[-1])
                  dialog = [l for l in lysctl("compositor layers") if l["namespace"] == "lys-shell-portal-dialog"][0]["rect"]
                  click(dialog["x"] + x, dialog["y"] + y)

          portals = "/run/current-system/sw/share/xdg-desktop-portal/portals"
          installed = sorted(machine.succeed(f"ls {portals}").split())
          print("portal backends:", installed)
          if "wlr.portal" in installed or "gtk.portal" in installed:
              raise Exception(f"xdg-desktop-portal-wlr or -gtk is installed: {installed}")

          allow("screenshot", "shot.json", "09-screenshot-consent", by_key=True)
          wait("the screenshot answer", lambda: machine.execute("grep -q code /tmp/lys/shot.json")[0] == 0, tries=30)
          answer = json.loads(machine.succeed("cat /tmp/lys/shot.json"))
          print("portal screenshot:", answer)
          uri = answer["results"]["uri"]
          if not uri.startswith("file://"):
              raise Exception(f"the screenshot portal answered {answer}")
          machine.succeed(f"test -s '{uri[len('file://'):]}'")

          calm = calm_capture("before-share-picker")
          machine.succeed(f"su - ${user} -c '{env} portal-client screencast > /tmp/lys/cast.json 2>&1 &'")

          def picker_shown():
              box = changed_box(calm, capture("share-picker", out))
              return box is not None and box[2] - box[0] > 100

          wait("the share picker", picker_shown, tries=30)
          time.sleep(1)
          shot("09b-share-picker")
          machine.send_key("esc")
          wait("the screencast answer", lambda: machine.execute("grep -q code /tmp/lys/cast.json")[0] == 0, tries=30)
          answer = json.loads(machine.succeed("cat /tmp/lys/cast.json"))
          print("portal screencast:", answer)
          if answer["code"] != 1:
              raise Exception(f"Esc in the share picker answered {answer}, want cancelled")
          wait("the share picker to close", lambda: not picker_shown(), tries=30)

          allow("globalshortcuts", "shortcuts.json", "14-shortcut-editor")
          wait("the bound shortcut", lambda: machine.execute("grep -q bound /tmp/lys/shortcuts.json")[0] == 0, tries=30)
          bound = json.loads(machine.succeed("head -n1 /tmp/lys/shortcuts.json"))
          if bound["bound"] != 0:
              raise Exception(f"BindShortcuts answered {bound}")
          described = [s["trigger_description"] for s in bound["results"]["shortcuts"]]
          if described != ["Ctrl+Alt+P"]:
              raise Exception(f"the bound shortcut is described as {described}, want the preferred Ctrl+Alt+P")
          machine.send_key("ctrl-alt-p")
          wait("the shortcut's activation", lambda: machine.execute("grep -q activated /tmp/lys/shortcuts.json")[0] == 0, tries=30)
          print("global shortcut:", machine.succeed("cat /tmp/lys/shortcuts.json"))

          def shell_state():
              return run("systemctl --user show -P ActiveState lys-shell.service").strip()

          calm = calm_capture("before-chooser")

          def chooser_shown():
              box = changed_box(calm, capture("chooser", out))
              print("changed against before-chooser:", box)
              return box is not None and box[2] - box[0] > 400 and box[3] - box[1] > 300

          run("systemctl --user stop lys-shell.service")
          wait("lys-shell to stop", lambda: shell_state() == "inactive", tries=30)
          machine.succeed(f"su - ${user} -c '{env} portal-client filechooser > /tmp/lys/chooser.json 2>&1 &'")
          wait("the file chooser request to start lys-shell", lambda: shell_state() == "active", tries=30)
          wait("the file chooser dialog from the activated shell", chooser_shown, tries=30)
          time.sleep(1)
          shot("15-file-chooser-after-activation")
          machine.send_key("esc")
          wait("the file chooser answer", lambda: machine.execute("grep -q code /tmp/lys/chooser.json")[0] == 0, tries=30)
          answer = json.loads(machine.succeed("cat /tmp/lys/chooser.json"))
          print("portal file chooser:", answer)
          if answer["code"] != 1:
              raise Exception(f"Esc in the file chooser answered {answer}, want cancelled")
          wait("the file chooser to close", lambda: not chooser_shown(), tries=30)

          run("systemctl --user stop lys-shell.service")
          wait("lys-shell to stop for the notification", lambda: shell_state() == "inactive", tries=30)
          notified = run("notify-send --print-id \"Before the shell\" \"sent while lys-shell was stopped\"").strip()
          print("notification sent before the shell:", notified)
          if shell_state() != "active":
              raise Exception(f"notify-send returned {notified!r} with lys-shell {shell_state()}, want it started by the notification")
          wait("the started shell to serve its notification history", lambda: machine.execute(f"su - ${user} -c '{env} lysctl notification list'")[0] == 0, tries=30)
          listed = lysctl("notification list")
          if (int(notified), "notify-send", "Before the shell") not in [(n["id"], n["app"], n["summary"]) for n in listed]:
              raise Exception(f"the notification sent before the shell is not in its history: {listed}")
          if lysctl("notification status")["popups"] < 1:
              raise Exception("the notification sent before the shell shows no popup")
          shot("15b-notification-after-activation")

          session_env = run("systemctl --user show-environment").splitlines()
          if "NIXOS_XDG_OPEN_USE_PORTAL=1" not in session_env:
              raise Exception(f"the session environment lacks NIXOS_XDG_OPEN_USE_PORTAL=1: {session_env}")

          def xdg_open(target):
              run(f"systemd-run --user --wait --collect --quiet ${pkgs.xdg-utils}/bin/xdg-open {target}")

          xdg_open("https://lys.invalid/probe")
          wait("xdg-open to open the https default", lambda: machine.execute("test -s /tmp/lys/opened-browser")[0] == 0, tries=30)
          uri, launched_from = machine.succeed("cat /tmp/lys/opened-browser").strip().split("|")
          print("xdg-open https:", uri, launched_from)
          if uri != "https://lys.invalid/probe" or not launched_from.endswith("/lys-probe-browser.desktop"):
              raise Exception(f"xdg-open opened {uri} from {launched_from!r}, want the link in the default browser through the portal")
          machine.fail("test -e /tmp/lys/opened-other")

          calm_capture("before-app-chooser")

          def app_chooser_shown():
              return layers_open("lys-shell-portal-dialog")

          xdg_open("lysprobe:pick")
          wait("lys-shell's app chooser for a scheme with no default", app_chooser_shown, tries=30)
          time.sleep(1)
          shot("16-xdg-open-app-chooser")
          if not app_chooser_shown():
              raise Exception("the app chooser closed once xdg-open's gdbus left the bus")
          machine.send_key("esc")
          wait("the app chooser to close", lambda: not app_chooser_shown(), tries=30)
          machine.fail("test -e /tmp/lys/opened-a -o -e /tmp/lys/opened-b")

          def dialogs_opened():
              return sum(1 for e in events("layer") if e["namespace"] == "lys-shell-portal-dialog" and e["change"] == "open")

          def opened_probe():
              return [p for p in ("c", "d") if machine.execute(f"test -s /tmp/lys/opened-{p}")[0] == 0]

          notes = "/tmp/lys/notes.lysprobe"
          machine.succeed(f"printf lys > {notes}", f"chmod 0644 {notes}")
          xdg_open(notes)
          wait("lys-shell's app chooser for a file type with no default", app_chooser_shown, tries=30)
          time.sleep(1)
          shot("17-always-use-chooser")
          # From the search: the list, its two rows, then "Always use";
          # Space ticks it. Cancel, Open and the search wrap back to the
          # list, whose Down selects the first app and Return opens it.
          for key in ["tab"] * 4 + ["spc"] + ["tab"] * 4 + ["down", "ret"]:
              machine.send_key(key)
              time.sleep(0.3)
          wait("the app picked with always use to open the file", lambda: len(opened_probe()) == 1, tries=30)
          wait("the app chooser to close", lambda: not app_chooser_shown(), tries=30)
          picked = opened_probe()[0]
          target, launched_from = machine.succeed(f"cat /tmp/lys/opened-{picked}").strip().split("|")
          print("always use:", picked, target, launched_from)
          if not target.endswith(notes) or not launched_from.endswith(f"/lys-probe-{picked}.desktop"):
              raise Exception(f"always use opened {target} from {launched_from!r}, want {notes} in lys-probe-{picked}")
          machine.succeed(f"grep -qx '${probeType}=lys-probe-{picked}.desktop;' /home/${user}/.config/mimeapps.list")
          machine.succeed(f"rm /tmp/lys/opened-{picked}")

          asked = dialogs_opened()
          xdg_open(notes)
          wait("xdg-open to open the file in the app always used", lambda: len(opened_probe()) == 1, tries=30)
          time.sleep(2)
          shot("18-always-used-without-chooser")
          if opened_probe() != [picked]:
              raise Exception(f"xdg-open after always use opened {opened_probe()}, want lys-probe-{picked}")
          if dialogs_opened() != asked:
              raise Exception("xdg-open after always use showed the app chooser again")

          switch = BASE + "/specialisation/{}/bin/switch-to-configuration test"
          holder = int(machine.succeed("pgrep -x -o -u ${user} lys-wm").strip())

          def compositors():
              code, out = machine.execute(f"pgrep -x -P {holder} lys-wm")
              return [int(pid) for pid in out.split()] if code == 0 else []

          running = {"compositor": None}

          def compositor(handed_over, why):
              old = running["compositor"]
              found = []

              def settled():
                  found[:] = compositors()
                  return len(found) == 1 and (found[0] != old) == handed_over

              want = "the new lys-wm alone, the old one gone" if handed_over else "the same lys-wm alone"
              try:
                  wait(f"{why}: {want} under the session's holder", settled, tries=60)
              except Exception as e:
                  raise Exception(f"{e}: the holder's lys-wm children are {found}, the compositor was {old}") from e
              running["compositor"] = found[0]
              return found[0]

          def exe(pid):
              return machine.succeed(f"readlink /proc/{pid}/exe").strip()

          def shell_pid():
              return int(run("systemctl --user show -P MainPID lys-shell.service").strip())

          def layout():
              return [(w["id"], w["app_id"], w["workspace"], w["output"], w["rect"]) for w in sorted(windows(), key=lambda w: w["id"])]

          def upgrade_unit():
              return run("systemctl --user show -P ActiveState lys-wm-upgrade.service").strip()

          def notice_shown():
              r = first["rect"]
              return " b0 20 20" in run(f"grim -t ppm -g \"{r['x']},{r['y'] + 5} {r['width']}x1\" - | tail -n +4 | od -An -v -tx1 -w3 | sort -u")

          def agree(wm, shell, why, handed_over):
              wait(f"{why}: the shell to run", lambda: shell_state() == "active" and shell_pid() != 0, tries=60)
              got = (exe(compositor(handed_over, why)), exe(shell_pid()))
              print(f"{why}: the compositor runs {got[0]}, the shell {got[1]}")
              if not got[0].startswith(wm + "/") or not got[1].startswith(shell + "/"):
                  raise Exception(f"{why}: the compositor runs {got[0]} and the shell {got[1]}, want both from {wm} and {shell}")

          def survived(before, why):
              if layout() != before:
                  raise Exception(f"{why}: windows {layout()}, were {before}")
              for w in windows():
                  machine.succeed(f"kill -0 {w['pid']}")
              if int(machine.succeed("pgrep -x -o -u ${user} lys-wm").strip()) != holder:
                  raise Exception(f"{why}: the session's holder changed")
              for o in (first, second):
                  wait(f"{why}: the bar on {o['name']}", lambda o=o: colors(*bar_strip(o)) > 2)

          agree("${packages.lys-wm}", "${packages.lys-shell}", "the login", True)
          if upgrade_unit() != "active":
              raise Exception(f"the upgrade unit is {upgrade_unit()} at the login, where the session runs the system's lys-wm")
          before = layout()
          print("windows before the switches:", before)

          machine.succeed(switch.format("lys-shell-next"))
          agree("${nextWM}", "${nextShell}", "the switch to the next generation", True)
          survived(before, "the switch to the next generation")
          if upgrade_unit() != "active":
              raise Exception(f"the upgrade unit is {upgrade_unit()} after the handover")
          if notice_shown():
              raise Exception("a notice shows after the handover")
          shot("19-switched-to-the-next-generation")

          dispatch("exec ${pkgs.xterm}/bin/xterm")
          wait("the X11 window to open", lambda: any("xterm" in w["app_id"].lower() for w in windows()), tries=60)
          with_xterm = layout()
          [xterm] = [w["pid"] for w in windows() if "xterm" in w["app_id"].lower()]
          code, out = machine.execute(switch.format("lys-shell") + " 2>&1")
          print(out)
          if code != 0:
              raise Exception(f"the switch with an X11 window open failed with status {code}")
          if upgrade_unit() != "active":
              raise Exception(f"the upgrade unit is {upgrade_unit()} after the switch with an X11 window")
          agree("${packages.lys-wm}", "${packages.lys-shell}", "the switch back with an X11 window open", True)
          machine.succeed(f"kill -0 {xterm}")
          if layout() != with_xterm:
              raise Exception(f"the switch with an X11 window open changed the windows: {layout()}, were {with_xterm}")
          if notice_shown():
              raise Exception("a notice shows after the switch with an X11 window")
          shot("20-switched-back-with-xterm")
          machine.succeed(f"kill {xterm}")
          wait("the X11 window to close", lambda: layout() == before, tries=30)
          machine.wait_until_fails("pgrep -x -u ${user} Xwayland", timeout=45)
          survived(before, "the switch back with an X11 window")
          shot("21-switched-back")

      finally:
          logs()
    '')
    clipboardScript
  ];
}
