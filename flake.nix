{
  description = "Franklyn all deps flake";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-25.11";
    nixpkgs-unstable.url = "github:NixOS/nixpkgs/nixos-unstable";
    # glibc 2.35: provides the runtime libraries bundled into the sentinel
    # portable/deb outputs.
    nixpkgs-compat.url = "github:NixOS/nixpkgs/nixos-22.11";
    # glibc 2.38: stdenv the sentinel binary is linked against (oldest channel
    # crane supports).
    nixpkgs-build.url = "github:NixOS/nixpkgs/nixos-23.11";
    rust-overlay.url = "github:oxalica/rust-overlay";
    flake-parts.url = "github:hercules-ci/flake-parts";
    crane.url = "github:ipetkov/crane";
    go-overlay.url = "github:purpleclay/go-overlay";
  };

  nixConfig = {
    extra-substituters = [
      "https://franklyn.cachix.org"
    ];

    extra-trusted-public-keys = [
      "franklyn.cachix.org-1:rvchIepdAmB8uOOc1dA7rxhncnDB0LfrFrYb+BhiA4M="
    ];
  };

  outputs = {
    self,
    flake-parts,
    ...
  } @ inputs:
    flake-parts.lib.mkFlake {inherit inputs;} (
      {lib, ...}: {
        imports = [
          ./hugo
          ./sentinel
          ./proctor
          ./server
          ./server-go
          ./ios
        ];
        flake = {
        };
        systems = [
          "x86_64-linux"
          "aarch64-darwin"
          "aarch64-linux"
        ];
        perSystem = {
          system,
          pkgs,
          pkgs-unstable,
          pkgs-compat,
          pkgs-build,
          self',
          ...
        }: let
          # globals
          version = lib.strings.removeSuffix "\n" (builtins.readFile ./VERSION);
          rev = self.shortRev or self.dirtyShortRev or "dirty";
          count = lib.optionalString (self ? revCount) "${toString self.revCount}";
          countStr =
            if count == ""
            then "."
            else ".${count}.";
          pr = builtins.getEnv "FRANKLYN_PR";
          project-version =
            if lib.hasInfix "-dev" version
            then
              if pr == ""
              then "${version}${countStr}g${rev}"
              else "${version}.pr${pr}${countStr}g${rev}"
            else version;

          project-license-text = builtins.readFile ./LICENSE;

          changelog-file = ./changelog.yaml;

          maintainers.jakob = {
            name = "Jakob Huemer-Fistelberger";
            github = "JakobHuemer";
          };

          package-meta = {
            homepage = "https://2526-4ahitm-itp.github.io/2526-4ahitm-franklyn/";
            repository = "https://github.com/2526-4ahitm-itp/2526-4ahitm-franklyn";
            license = pkgs.lib.licenses.mit;
            email = "franklyn@htl-leonding.ac.at";
          };
        in {
          _module.args = {
            inherit
              project-version
              project-license-text
              changelog-file
              package-meta
              maintainers
              ;

            pkgs = import inputs.nixpkgs {
              inherit system;
              overlays = [
                inputs.rust-overlay.overlays.default
                inputs.go-overlay.overlays.default
              ];
            };

            pkgs-unstable = import inputs.nixpkgs-unstable {
              inherit system;
            };

            pkgs-compat = import inputs.nixpkgs-compat {
              inherit system;
            };

            pkgs-build = import inputs.nixpkgs-build {
              inherit system;
              overlays = [inputs.rust-overlay.overlays.default];
            };

            mkEnvHook = envList: pkgs.lib.concatStringsSep "\n" (map (env: "export ${env.name}=${env.value}") envList);
          };

          devShells.ci = pkgs.mkShell {
            packages = [
              pkgs.gh
              pkgs.jq
              pkgs.semver-tool
              pkgs.bash
              pkgs.git
              pkgs.gnugrep
              pkgs.coreutils
              pkgs.gnused
              pkgs.buf
            ];
          };

          packages.changelog-check = pkgs.stdenvNoCC.mkDerivation {
            name = "changelog-check";
            version = "0.1.0";

            nativeBuildInputs = [
              pkgs.check-jsonschema
            ];

            src = lib.fileset.toSource {
              root = ./.;
              fileset = lib.fileset.unions [
                ./changelog.yaml
                ./cicd/changelog.schema.json
              ];
            };

            buildPhase = ''
              check-jsonschema --schemafile cicd/changelog.schema.json changelog.yaml
            '';

            installPhase = "mkdir -p $out";
          };

          packages.protobuf-gen = pkgs.stdenvNoCC.mkDerivation {
            name = "protobuf-gen";

            version = "0.1.0";

            src = pkgs.nix-gitignore.gitignoreSource [] ./protobuf;

            nativeBuildInputs = with pkgs; [
              buf
            ];

            buildPhase = ''
              export HOME=$TMP
              buf generate .
            '';

            installPhase = ''
              mkdir $out/
              cp -r gen/. $out/
            '';

            outputHashMode = "recursive";
            outputHashAlgo = "sha256";
            outputHash = "sha256-MpGb8PyUEGHxaCclQvhHTSqH6Ixg42sCcaQiLt2bWhQ=";
          };

          devShells.default = pkgs.mkShell {
            inputsFrom =
              [
                self'.devShells.sentinel
                self'.devShells.server
                self'.devShells.server-go
                self'.devShells.hugo
                self'.devShells.proctor
                self'.devShells.ci
              ]
              ++ pkgs.lib.optional pkgs.stdenv.isDarwin self'.devShells.ios;

            packages = with pkgs; [
              protobuf
              buf
              tokei
              pkgs-unstable.bruno
            ];
          };
        };
      }
    );
}
