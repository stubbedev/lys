pkgs: let
  cc = pkgs.stdenv.cc;
in ''
  export CC=${cc}/bin/${cc.targetPrefix}cc
  export CXX=${cc}/bin/${cc.targetPrefix}c++
''
