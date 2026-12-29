{
  description = "August: work orders on figaro forms";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs =
    { self, nixpkgs }:
    let
      forAllSystems =
        f:
        nixpkgs.lib.genAttrs [ "x86_64-linux" "aarch64-linux" ] (system: f nixpkgs.legacyPackages.${system});
    in
    {
      packages = forAllSystems (pkgs: rec {
        default = august;
        august = pkgs.buildGoModule {
          pname = "august";
          version = self.shortRev or self.dirtyShortRev or "dev";
          src = self;
          vendorHash = "sha256-o3dRJYliLNFe1j0pzyDJYX3z3+5ZyvovAdeDf82hAYM=";
          env.CGO_ENABLED = 0;
          subPackages = [ "." "sdk" "cmd/august" ];
          ldflags = [
            "-s"
            "-w"
            "-X main.version=${self.shortRev or "dev"}"
          ];
          meta.mainProgram = "august";
        };
      });

      checks = forAllSystems (pkgs: {
        inherit (self.packages.${pkgs.stdenv.hostPlatform.system}) august;
        format = pkgs.runCommand "august-gofmt" { nativeBuildInputs = [ pkgs.go ]; } ''
          bad=$(gofmt -l ${self})
          [ -z "$bad" ] || { echo "not formatted: $bad"; exit 1; }
          touch $out
        '';
      });
    };
}
