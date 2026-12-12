{lib, ...}: let
  root = ../.;
  inRoot = rel: root + "/${rel}";
  components = ["lib" "ui" "desktop" "wm" "shell" "login" "settings" "viewer" "files" "polkit" "power" "secrets" "splash"];
  tracked = lib.fileset.gitTracked root;
  docsReadByTests = map inRoot (
    lib.filter (lib.hasPrefix "docs/") (
      lib.concatMap (c: c.paths or []) (lib.attrValues (lib.importJSON ../ci/components.json))
    )
  );
  src = lib.fileset.toSource {
    inherit root;
    fileset = lib.fileset.difference tracked (
      lib.fileset.unions (
        [
          ../flake.nix
          ../flake.lock
          ../nix
          (lib.fileset.difference ../docs (lib.fileset.unions docsReadByTests))
          (lib.fileset.maybeMissing ../.github)
        ]
        ++ map (c: lib.fileset.maybeMissing (inRoot "${c}/nix")) components
      )
    );
  };

  modulesSource = lib.fileset.toSource {
    inherit root;
    fileset = lib.fileset.unions [../go.mod ../go.sum];
  };
  goMod = lib.splitString "\n" (builtins.readFile ../go.mod);
  modulePath = lib.head (lib.concatMap (line: lib.toList (builtins.match "module ([^ ]+)" line)) goMod);
  requiredModules =
    (lib.foldl' (state: line: let
        required = builtins.match "${lib.optionalString (!state.inBlock) "require "}[[:space:]]*([^ ]+) v[^ ]+( // indirect)?" line;
      in
        if state.inBlock && line == ")"
        then state // {inBlock = false;}
        else if !state.inBlock && line == "require ("
        then state // {inBlock = true;}
        else state // {paths = state.paths ++ lib.optional (required != null) (lib.head required);}) {
        inBlock = false;
        paths = [];
      }
      goMod)
    .paths;

  goPackages = lib.importJSON ./go-packages.json;
  goPackageDirs = lib.attrNames goPackages;
  externalImports =
    lib.unique (lib.concatMap (entry: (entry.external or []) ++ (entry.testExternal or [])) (lib.attrValues goPackages));
  goPackage = consumer: dir:
    goPackages.${dir} or (throw "lysGo: ${consumer} names the Go package ${dir}, which nix/go-packages.json does not list; run just go-packages");
  expandPattern = consumer: pattern: let
    prefix = lib.removeSuffix "/..." pattern;
    matches = lib.filter (dir: dir == prefix || lib.hasPrefix "${prefix}/" dir) goPackageDirs;
  in
    if prefix == pattern
    then [pattern]
    else if matches == []
    then throw "lysGo: ${consumer} names ${pattern}, which matches no Go package in nix/go-packages.json"
    else matches;
  importClosure = consumer: roots:
    map (entry: entry.key) (builtins.genericClosure {
      startSet = map (key: {inherit key;}) roots;
      operator = {key}: map (key: {inherit key;}) ((goPackage consumer key).imports or []);
    });
  goFiles = withTests: dir: let
    entries = builtins.readDir (inRoot dir);
    wanted = name:
      entries.${name}
      == "regular"
      && !lib.hasPrefix "." name
      && !lib.hasPrefix "_" name
      && (lib.hasSuffix ".s" name || lib.hasSuffix ".go" name && (withTests || !lib.hasSuffix "_test.go" name));
  in
    map (name: inRoot "${dir}/${name}") (lib.filter wanted (lib.attrNames entries));
  existing = consumer: rel:
    if builtins.pathExists (inRoot rel)
    then inRoot rel
    else throw "lysGo: ${consumer} names the source ${rel}, which does not exist";

  closure = {
    name,
    packages,
    tests,
  }: let
    roots = lib.concatMap (expandPattern name) packages;
  in
    if roots == [] && tests == []
    then throw "lysGo: ${name} builds no Go package; set subPackages, goPackages or goTests"
    else importClosure name (roots ++ tests ++ lib.concatMap (dir: (goPackage name dir).testImports or []) tests);

  source = {
    name,
    built,
    tests,
    resources,
  }:
    lib.fileset.toSource {
      inherit root;
      fileset = lib.fileset.intersection tracked (lib.fileset.unions (
        [../go.mod ../go.sum]
        ++ lib.concatMap (goFiles false) built
        ++ lib.concatMap (goFiles true) tests
        ++ map inRoot (lib.concatMap (dir: (goPackage name dir).embeds or []) built)
        ++ map inRoot (lib.concatMap (dir: (goPackage name dir).testEmbeds or []) tests)
        ++ map (existing name) resources
      ));
    };

  libraries = lib.genAttrs (lib.unique (lib.concatMap (entry: entry.imports or [] ++ entry.testImports or []) (lib.attrValues goPackages))) (dir:
    lib.fileset.toSource {
      inherit root;
      fileset = lib.fileset.intersection tracked (lib.fileset.unions (
        goFiles false dir ++ map inRoot ((goPackage dir dir).embeds or [])
      ));
    });
  isLibrary = dir: libraries ? ${dir};
  importPath = dir: "${modulePath}/${dir}";

  componentsImporting = target:
    lib.unique (map (dir: lib.head (lib.splitString "/" dir)) (lib.filter (
        dir: lib.elem target (importClosure dir ([dir] ++ (goPackage dir dir).testImports or []))
      )
      goPackageDirs));
in {
  perSystem = {
    inputs',
    pkgs,
    self',
    system,
    ...
  }: let
    go = inputs'.devtools.packages.go;
    buildGoModule = pkgs.buildGoModule.override {inherit go;};
    distGo = let
      release = {
        version = "1.27.4";
        x86_64-linux = {
          platform = "linux-amd64";
          hash = "sha256-ciZzbCM5cZzaKPvzpU1xqmO87+N26YzvAANCaNqySEA=";
        };
        aarch64-linux = {
          platform = "linux-arm64";
          hash = "sha256-M5JYKYiic6h6tQQ+4bLJwXosPABYC/kybEei4KqurJI=";
        };
      };
      inherit (release.${system}) platform hash;
    in
      if release.version != go.version
      then throw "dist-go: nix/go.nix pins go.dev's Go ${release.version}, but the dev shells' Go is ${go.version}; set its version and the hashes go.dev/dl/?mode=json lists for go${go.version}.linux-amd64.tar.gz and go${go.version}.linux-arm64.tar.gz"
      else
        pkgs.runCommandLocal "go-${release.version}-${platform}" {
          src = pkgs.fetchurl {
            url = "https://go.dev/dl/go${release.version}.${platform}.tar.gz";
            inherit hash;
          };
        } ''
          mkdir "$out"
          tar -xzf "$src" -C "$out" --strip-components=1
        '';
    goEnv = {
      proxyVendor = true;
      env.CGO_ENABLED = "0";
    };
    goModules =
      (buildGoModule (goEnv
        // {
          pname = "lys-go-modules";
          version = "0";
          src = modulesSource;
          vendorHash = "sha256-boGvg7MxQuP2qK6SSueVCllSJzvwB7n6UOn29nvJqK8=";
          overrideModAttrs = _: {name = "lys-go-modules";};
        }))
      .goModules;
    moduleCache = pkgs.runCommand "lys-go-module-cache" {nativeBuildInputs = [go];} ''
      export HOME="$TMPDIR" GOMODCACHE="$out" GOPROXY=file://${goModules} GOSUMDB=off GOTOOLCHAIN=local
      mkdir module
      cd module
      cp ${modulesSource}/go.mod ${modulesSource}/go.sum .
      go mod download ${lib.escapeShellArgs requiredModules}
      find "$out/cache/download" -name '*.zip' -delete
    '';
    buildConfig =
      goEnv
      // {
        vendorHash = null;
        src = modulesSource;
      };
    seedBuildCache = layers:
      ''
        mkdir -p "$GOCACHE"
      ''
      + lib.optionalString (layers != []) ''
        export GOMODCACHE=${moduleCache} GOPROXY=off
        cp -rs --no-preserve=mode --remove-destination ${lib.concatMapStringsSep " " (layer: "${layer}/.") layers} "$GOCACHE"
      ''
      + ''
        date +%s > "$GOCACHE/trim.txt"
      '';
    requireCached = dirs:
      lib.optionalString (dirs != []) ''
        stale=$(go list -e -f '{{if and (not .Error) .Stale}}{{.ImportPath}}: {{.StaleReason}}{{end}}' ${lib.escapeShellArgs (map importPath dirs)})
        if [[ -n "$stale" ]]; then
          echo "lysGo: the Go build cache layers miss these lys packages, which this build would compile again:" >&2
          echo "$stale" >&2
          exit 1
        fi
      '';
    requireImported = lib.optionalString (externalImports != []) ''
      stale=$(go list -e -f '{{if and (not .Error) .Stale}}{{.ImportPath}}: {{.StaleReason}}{{end}}' ${lib.escapeShellArgs externalImports})
      if [[ -n "$stale" ]]; then
        echo "lysGo: the Go build cache layer of the modules misses these packages the tree imports, which this build would compile again:" >&2
        echo "$stale" >&2
        exit 1
      fi
    '';
    buildCacheLayer = {
      name,
      config,
      packages,
      configure,
    }:
      (buildGoModule (config
        // {
          pname = "lys-go-build-cache-${name}";
          inherit (go) version;
          importPaths = lib.concatLines packages;
          passAsFile = ["importPaths"];
          postConfigure = configure;
          buildPhase = ''
            runHook preBuild
            mapfile -t buildable < <(xargs go list -e -f '{{if and (not .Error) (not .DepsErrors) .GoFiles}}{{.ImportPath}}{{end}}' < "$importPathsPath")
            if (( ''${#buildable[@]} > 0 )); then
              go build -p "$NIX_BUILD_CORES" "''${buildable[@]}"
            fi
            runHook postBuild
          '';
          installPhase = ''
            runHook preInstall
            rm "$GOCACHE/trim.txt"
            find "$GOCACHE" -type f -name '*-a' -exec sed -i -E 's/.{20}$/                   0/' {} +
            mkdir "$out"
            (cd "$GOCACHE" && find . -type f -exec cp --parents -t "$out" {} +)
            runHook postInstall
          '';
          doCheck = false;
          dontFixup = true;
        }))
      .overrideAttrs {disallowedReferences = [];};
    buildCaches = env: let
      extra = lib.removeAttrs env (lib.attrNames goEnv.env);
      suffix = lib.concatMapStrings (name: "-${lib.toLower extra.${name}}") (lib.attrNames extra);
      std = buildCacheLayer {
        name = "std${suffix}";
        config =
          goEnv
          // {
            inherit env;
            vendorHash = null;
            src = pkgs.writeTextDir "go.mod" ''
              module lys-go-build-cache-std

              go ${go.version}
            '';
          };
        packages = ["std"];
        configure = seedBuildCache [];
      };
      thirdParty = buildCacheLayer {
        name = "modules${suffix}";
        config = buildConfig // {inherit env;};
        packages = externalImports;
        configure = seedBuildCache [std];
      };
      lysPackages = lib.mapAttrs (dir: _: let
        dependencies = lib.remove dir (importClosure dir [dir]);
      in
        buildCacheLayer {
          name = "${lib.replaceStrings ["/"] ["-"] dir}${suffix}";
          config =
            buildConfig
            // {
              inherit env;
              postUnpack = ''
                cp -r --no-preserve=mode ${lib.concatMapStringsSep " " (dir: "${libraries.${dir}}/.") ([dir] ++ dependencies)} "$sourceRoot"
              '';
            };
          packages = [(importPath dir)];
          configure = configure dependencies;
        })
      libraries;
      seeded = dirs: [std thirdParty] ++ map (dir: lysPackages.${dir}) (lib.filter isLibrary dirs);
      layered = dirs: cached: seedBuildCache (seeded dirs) + requireCached cached;
      configure = dirs: layered dirs (lib.filter isLibrary dirs);
    in {
      inherit layered configure seeded requireImported;
    };
    sharedCaches = buildCaches goEnv.env;
    installCompletions = lib.concatMapStrings (bin: ''
      completions="$(mktemp -d)"
      for shell in bash zsh fish; do
        "$out/bin/${bin}" completions "$shell" > "$completions/$shell"
      done
      installShellCompletion \
        --bash --name ${bin} "$completions/bash" \
        --zsh --name _${bin} "$completions/zsh" \
        --fish --name ${bin}.fish "$completions/fish"
      rm -r "$completions"
    '');
  in {
    packages.dist-go = distGo;
    packages.lys-go-build-caches = let
      layers = lib.concatMap (package: package.passthru.goBuildCaches or []) (lib.attrValues (lib.removeAttrs self'.packages ["lys-go-build-caches"]));
      unique = lib.attrValues (lib.listToAttrs (map (layer: lib.nameValuePair layer.name layer) layers));
    in
      pkgs.runCommand "lys-go-build-caches" {} ''
        printf '%s\n' ${lib.concatMapStringsSep " " (layer: "'${layer}'") unique} > "$out"
      '';
    checks.repository-go-build-cache-guard = let
      name = "lys-go-build-cache-unlayered";
      unlayered = pkgs.testers.testBuildFailure (buildGoModule (finalAttrs: let
        built = closure {
          inherit name;
          packages = finalAttrs.subPackages;
          tests = [];
        };
      in
        buildConfig
        // {
          pname = name;
          inherit (go) version;
          subPackages = ["polkit/cmd/lys-polkit"];
          src = source {
            inherit name built;
            tests = [];
            resources = [];
          };
          postConfigure = sharedCaches.layered [] (lib.filter isLibrary built);
          doCheck = false;
        }));
    in
      pkgs.runCommand "repository-go-build-cache-guard" {} ''
        grep -qF 'lysGo: the Go build cache layers miss these lys packages' ${unlayered}/testBuildFailure.log || {
          echo "a build without its lys packages' cache layers failed for another reason:" >&2
          cat ${unlayered}/testBuildFailure.log >&2
          exit 1
        }
        touch "$out"
      '';
    _module.args = {
      inherit go buildGoModule;
      testFontsConf = pkgs.makeFontsConf {
        fontDirectories = [pkgs.dejavu_fonts pkgs.noto-fonts-color-emoji];
      };
      lysGo = {
        inherit src componentsImporting;
        inherit installCompletions;
        build = args: let
          completions = lib.optionals (pkgs.stdenv.buildPlatform.canExecute pkgs.stdenv.hostPlatform) (args.completions or []);
        in
          if args ? postConfigure
          then throw "lysGo: ${args.pname} sets postConfigure, which lysGo.build uses to seed the Go build cache"
          else
            buildGoModule (finalAttrs: let
              targets = {
                name = finalAttrs.pname;
                packages = (finalAttrs.subPackages or []) ++ finalAttrs.goPackages;
                tests = finalAttrs.goTests;
              };
              built = closure targets;
              env = goEnv.env // (args.env or {});
              caches =
                if env == goEnv.env
                then sharedCaches
                else buildCaches env;
            in
              buildConfig
              // {
                goPackages = [];
                goTests = [];
                resources = [];
              }
              // lib.removeAttrs args ["completions"]
              // lib.optionalAttrs (completions != []) {
                nativeBuildInputs = (args.nativeBuildInputs or []) ++ [pkgs.installShellFiles];
                postInstall = (args.postInstall or "") + installCompletions completions;
              }
              // {
                src = source {
                  inherit built;
                  inherit (targets) name tests;
                  inherit (finalAttrs) resources;
                };
                inherit env;
                postConfigure = caches.configure built + caches.requireImported;
                passthru =
                  (args.passthru or {})
                  // {
                    inherit goModules;
                    goBuildCaches = caches.seeded built;
                  };
                version = "0-unstable-${lib.substring 0 8 (builtins.unsafeDiscardStringContext (baseNameOf finalAttrs.src))}";
                ldflags = (args.ldflags or []) ++ ["-X github.com/stubbedev/lys/lib/buildinfo.version=${finalAttrs.version}"];
              });
        test = args: ''
          runHook preCheck
          go test ${lib.escapeShellArgs args}
          runHook postCheck
        '';
      };
    };
  };
}
