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
        nodejs = pkgs.nodejs_22;

        # The plugin runs its TypeScript sources with Node's type stripping (22.18 or later).
        # Node does not strip types under a node_modules directory, so the sources go to
        # share/protoc-gen-emela instead of lib/node_modules.
        protoc-gen-emela = pkgs.buildNpmPackage {
          pname = "protoc-gen-emela";
          version = "0.1.0";
          src = pkgs.lib.fileset.toSource {
            root = ./.;
            fileset = pkgs.lib.fileset.unions [
              ./package.json
              ./package-lock.json
              ./src
              ./runtime
            ];
          };
          inherit nodejs;
          npmDepsHash = "sha256-ULjca3oyYkNbEKujJLMZAaU9KVWeZfmXBnDvb+X1I1w=";
          dontNpmBuild = true;
          nativeBuildInputs = [ pkgs.makeWrapper ];
          installPhase = ''
            runHook preInstall
            npm prune --omit=dev --no-audit --no-fund
            share=$out/share/protoc-gen-emela
            mkdir -p $share
            cp -r package.json src runtime node_modules $share/
            makeWrapper ${nodejs}/bin/node $out/bin/protoc-gen-emela \
              --add-flags "--disable-warning=ExperimentalWarning" \
              --add-flags "$share/src/main.ts"
            runHook postInstall
          '';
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
            nodejs
          ];
        };
      }
    );
}
