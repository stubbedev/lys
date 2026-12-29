{lib, ...}: let
  root = ../.;
  inRoot = rel: root + "/${rel}";
  components = ["lib" "ui" "desktop" "wm" "shell" "login" "settings" "viewer" "files" "polkit" "power" "secrets" "accounts" "calendar" "contacts" "notes" "agents" "mail" "splash" "mcp" "ctl"];
  tracked = lib.fileset.gitTracked root;
  docsReadByTests = map inRoot (
    lib.filter (lib.hasPrefix "docs/") (
      lib.concatMap (c: c.paths or []) (lib.attrValues (lib.importJSON ../ci/components.json).components)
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

  base = import ./go-base-modules.nix;
  baseRequirements = map (path: let
    requirement = lib.findFirst (required: required != null) (throw "lysGo: nix/go-base-modules.nix names ${path}, which go.mod does not require") (map (builtins.match "(require )?[[:space:]]*${lib.escapeRegex path} (v[^ ]+)( // indirect)?") goMod);
  in "require ${path} ${lib.elemAt requirement 1}")
  base.modules;
  baseGoMod = lib.concatLines (lib.filter (line: builtins.match "(module|go|toolchain) .*" line != null) goMod ++ baseRequirements);
  baseGoSum = lib.concatLines (lib.filter (line: lib.any (path: lib.hasPrefix "${path} " line) base.modules) (lib.splitString "\n" (builtins.readFile ../go.sum)));
  isExternal = import': lib.hasInfix "." (lib.head (lib.splitString "/" import'));
  isBase = import': !isExternal import' || lib.any (path: import' == path || lib.hasPrefix "${path}/" import') base.modules;

  goPackages = lib.importJSON ./go-packages.json;
  goPackageDirs = lib.attrNames goPackages;
  externalImports = lib.sort lib.lessThan (
    lib.unique (lib.concatMap (entry: (entry.external or []) ++ (entry.testExternal or [])) (lib.attrValues goPackages))
  );
  baseImports = lib.filter (import': isExternal import' && isBase import') externalImports;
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
  importersBy = field: lib.zipAttrs (lib.concatMap (dir: map (imported: {${imported} = dir;}) (goPackages.${dir}.${field} or [])) goPackageDirs);
  importers = importersBy "imports";
  testImporters = importersBy "testImports";
  layerParent = dir: let
    by = importers.${dir} or [];
  in
    if lib.length by == 1 && !(testImporters ? ${dir}) && isLibrary (lib.head by)
    then lib.head by
    else null;
  layerChildren = lib.zipAttrs (lib.concatMap (dir: let
    parent = layerParent dir;
  in
    lib.optional (parent != null) {${parent} = dir;}) (lib.attrNames libraries));
  layerMembers = dir: [dir] ++ lib.concatMap layerMembers (layerChildren.${dir} or []);
  layerTops = dirs: let
    present = lib.genAttrs dirs (_: true);
  in
    lib.filter (dir: isLibrary dir && (let parent = layerParent dir; in parent == null || !(present ? ${parent}))) dirs;

  licensesOf = import ../packaging/licenses.nix lib;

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
    ...
  }: let
    go = inputs'.devtools.packages.go;
    buildGoModule = pkgs.buildGoModule.override {inherit go;};
    distGo = inputs'.devtools.packages.go-dist;
    goEnv = {
      proxyVendor = true;
      env.CGO_ENABLED = "0";
    };
    goModules = downloadModules {
      name = "lys-go-modules";
      src = modulesSource;
      vendorHash = "sha256-fJ+Xi/iilHCKU2ywa0aZW3lvi8zS+5RZj7E3MTz2ENA=";
    };
    moduleCache = extractModules {
      name = "lys-go-module-cache";
      src = modulesSource;
      modules = requiredModules;
      inherit goModules;
    };
    baseSource =
      pkgs.runCommand "lys-go-base-module-source" {
        inherit baseGoMod baseGoSum;
        passAsFile = ["baseGoMod" "baseGoSum"];
      } ''
        mkdir "$out"
        cp "$baseGoModPath" "$out/go.mod"
        cp "$baseGoSumPath" "$out/go.sum"
      '';
    baseGoModules = downloadModules {
      name = "lys-go-base-modules";
      src = baseSource;
      inherit (base) vendorHash;
    };
    baseModuleCache = extractModules {
      name = "lys-go-base-module-cache";
      src = baseSource;
      goModules = baseGoModules;
      inherit (base) modules;
    };
    downloadModules = {
      name,
      src,
      vendorHash,
    }:
      (buildGoModule (goEnv
        // {
          pname = name;
          version = "0";
          inherit src vendorHash;
          overrideModAttrs = _: {inherit name;};
        }))
      .goModules;
    extractModules = {
      name,
      src,
      goModules,
      modules,
    }:
      pkgs.runCommand name {nativeBuildInputs = [go];} ''
        export HOME="$TMPDIR" GOMODCACHE="$out" GOPROXY=file://${goModules} GOSUMDB=off GOTOOLCHAIN=local
        mkdir module
        cd module
        cp ${src}/go.mod ${src}/go.sum .
        go mod download ${lib.escapeShellArgs modules}
        find "$out/cache/download" -name '*.zip' -delete
      '';
    buildConfig =
      goEnv
      // {
        vendorHash = null;
        src = modulesSource;
      };
    baseBuildConfig = buildConfig // {src = baseSource;};
    seedBuildCache = modules: layers:
      ''
        mkdir -p "$GOCACHE"
      ''
      + lib.optionalString (layers != []) ''
        export GOMODCACHE=${modules} GOPROXY=off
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
    compiledPackages = "$TMPDIR/compiled-packages";
    requireCompiledOnly = ''
      compiled=$(awk 'NR == FNR { built[$0]; next } !($0 in built)' "$importPathsPath" "${compiledPackages}")
      if [[ -n "$compiled" ]]; then
        echo "lysGo: the Go build cache layers miss these packages, which this layer compiled again:" >&2
        echo "$compiled" >&2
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
          dontUpdateAutotoolsGnuConfigScripts = true;
          buildPhase = ''
            runHook preBuild
            mapfile -t packages < "$importPathsPath"
            if ! go build -v -p "$NIX_BUILD_CORES" "''${packages[@]}" 2> "${compiledPackages}"; then
              cat "${compiledPackages}" >&2
              exit 1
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
        configure = seedBuildCache moduleCache [];
      };
      baseModules = buildCacheLayer {
        name = "base-modules${suffix}";
        config = baseBuildConfig // {inherit env;};
        packages = baseImports;
        configure = seedBuildCache baseModuleCache [std];
      };
      thirdParty = buildCacheLayer {
        name = "modules${suffix}";
        config = buildConfig // {inherit env;};
        packages = externalImports;
        configure = seedBuildCache moduleCache baseSeeds;
      };
      baseSeeds = [std baseModules];
      seeds = baseSeeds ++ [thirdParty];
      dependencies = dir: let
        members = layerMembers dir;
      in
        lib.subtractLists members (importClosure dir members);
      lysPackage = dir: layers: let
        needsBaseAlone = lib.all (dir: lib.all isBase ((goPackage dir dir).external or [])) (layerMembers dir ++ dependencies dir);
        modules =
          if needsBaseAlone
          then {
            config = baseBuildConfig;
            cache = baseModuleCache;
            layers = baseSeeds;
          }
          else {
            config = buildConfig;
            cache = moduleCache;
            layers = seeds;
          };
      in
        buildCacheLayer {
          name = "${lib.replaceStrings ["/"] ["-"] dir}${suffix}";
          config =
            modules.config
            // {
              inherit env;
              postUnpack = ''
                cp -r --no-preserve=mode --preserve=timestamps ${lib.concatMapStringsSep " " (dir: "${libraries.${dir}}/.") (layerMembers dir ++ dependencies dir)} "$sourceRoot"
              '';
              postBuild = requireCompiledOnly;
            };
          packages = map importPath (layerMembers dir);
          configure = seedBuildCache modules.cache (modules.layers ++ layers);
        };
      lysLayers = dirs: map (dir: lysPackages.${dir}) (layerTops dirs);
      lysPackages = lib.mapAttrs (dir: _: lysPackage dir (lysLayers (dependencies dir))) libraries;
      seeded = dirs: seeds ++ lysLayers dirs;
      layered = dirs: cached: seedBuildCache moduleCache (seeded dirs) + requireCached cached;
      configure = dirs: layered dirs (lib.filter isLibrary dirs);
    in {
      inherit layered configure seeded requireImported lysPackage;
    };
    sharedCaches = buildCaches goEnv.env;
    installCopyright = pname: copyright: ''
      for output in $(getAllOutputNames); do
        install -Dm0644 ${copyright} "''${!output}/share/licenses/${pname}/copyright"
      done
    '';
    installCompletions = lib.concatMapAttrsStringSep "" (bin: command: ''
      completions="$(mktemp -d)"
      for shell in bash zsh fish; do
        "$out/bin/${bin}" ${command} "$shell" > "$completions/$shell"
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
      unlayeredLayer = pkgs.testers.testBuildFailure (sharedCaches.lysPackage "lib/upower" []);
      expectFailure = what: failure: messages:
        lib.concatMapStrings (message: ''
          grep -qF ${lib.escapeShellArg message} ${failure}/testBuildFailure.log || {
            echo ${lib.escapeShellArg "${what} failed without printing: ${message}"} >&2
            cat ${failure}/testBuildFailure.log >&2
            exit 1
          }
        '')
        messages;
    in
      pkgs.runCommand "repository-go-build-cache-guard" {} ''
        ${expectFailure "a build without its lys packages' cache layers" unlayered ["lysGo: the Go build cache layers miss these lys packages"]}
        ${expectFailure "lib/upower's layer without the layers of the lys packages it imports" unlayeredLayer [
          "lysGo: the Go build cache layers miss these packages, which this layer compiled again:"
          (importPath "lib/dbusx")
        ]}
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
          completions = lib.optionalAttrs (pkgs.stdenv.buildPlatform.canExecute pkgs.stdenv.hostPlatform) (args.completions or {});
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
              // lib.removeAttrs args ["completions" "licenses"]
              // lib.optionalAttrs (completions != {}) {
                nativeBuildInputs = (args.nativeBuildInputs or []) ++ [pkgs.installShellFiles];
              }
              // {
                postInstall =
                  (args.postInstall or "")
                  + installCompletions completions
                  + lib.optionalString (args ? licenses) (installCopyright args.pname args.licenses.copyright);
              }
              // lib.optionalAttrs (args ? licenses) {
                meta = args.meta // {license = licensesOf args.licenses.spdx;};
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
                    inherit goModules baseGoModules;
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
