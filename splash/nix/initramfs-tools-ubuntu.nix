{pkgs}: let
  inherit (pkgs) lib;
  pin = lib.importJSON ./initramfs-tools-ubuntu.json;
  image = pkgs.dockerTools.pullImage {
    imageName = "ubuntu";
    imageDigest = pin.image.digest;
    inherit (pin.image) hash;
    os = "linux";
    arch = "amd64";
    finalImageTag = pin.image.tag;
  };
  deb = {
    url,
    sha256,
  }: let
    name = lib.strings.sanitizeDerivationName (baseNameOf url);
  in {
    name = "debs/${name}";
    path = pkgs.fetchurl {inherit name url sha256;};
  };
in
  pkgs.linkFarm "lys-splash-initramfs-tools-ubuntu" ([
      {
        name = "image.tar";
        path = image;
      }
    ]
    ++ map deb pin.debs)
