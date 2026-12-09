{
  description = "protoc-gen-emela: generate Emela code from Protocol Buffers";

  inputs = {
    nixpkgs.url = "github:nixos/nixpkgs?ref=nixos-unstable";
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs = { self, nixpkgs, flake-utils, ... }:
    flake-utils.lib.eachDefaultSystem (
      system:
      let
        pkgs = nixpkgs.legacyPackages.${system};
        protoc-gen-emela = pkgs.buildGoModule rec {
          pname = "protoc-gen-emela";
          version = "0.1.0";
          src = pkgs.lib.fileset.toSource {
            root = ./.;
            fileset = pkgs.lib.fileset.unions [
              ./go.mod
              ./go.sum
              (pkgs.lib.fileset.fileFilter (f: f.hasExt "go") ./.)
              ./runtime
            ];
          };
          ldflags = [ "-X main.buildVersion=v${version}" ];
          vendorHash = "sha256-g2fhPNmLJVZAyP+0yy9a1wr5OoBmA3iWpyUN8lqvM6M=";
          meta = {
            description = "Generate Emela code from Protocol Buffers";
            license = pkgs.lib.licenses.asl20;
            mainProgram = "protoc-gen-emela";
          };
        };
      in
      {
        packages.default = protoc-gen-emela;
        packages.protoc-gen-emela = protoc-gen-emela;

        devShells.default = pkgs.mkShell {
          packages = [
            pkgs.buf
            pkgs.go
          ];
        };
      }
    );
}
