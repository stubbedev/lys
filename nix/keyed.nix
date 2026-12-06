class:
builtins.mapAttrs (name: module: {
  key = "github:stubbedev/lys#${class}.${name}";
  imports = [module];
})
