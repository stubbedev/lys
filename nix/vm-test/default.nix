pkgs: args:
pkgs.testers.runNixOSTest (args
  // {
    defaults.imports = [
      (args.defaults or {})
      ({lib, ...}: {boot.kernel.sysctl."kernel.sysrq" = lib.mkDefault 1;})
    ];
    testScript = {nodes, ...} @ test:
      ''
        ${builtins.readFile ./console.py}
        ${builtins.readFile ./logind.py}

        for guest in machines_qemu:
            bound_console(guest)

      ''
      + (
        if builtins.isFunction args.testScript
        then args.testScript test
        else args.testScript
      );
  })
