{inputs, ...}: {
  perSystem = {
    pkgs,
    self',
    pkgs-unstable,
    system,
    mkEnvHook,
    project-version,
    package-meta,
    ...
  }: let
    scripts = [
      (pkgs.writeScriptBin "fr-proctor-pr-check" ''
        set -eu

        echo "=== PROTOBUF CHECKS"
        (cd ../protobuf && buf lint && buf format -d --exit-code && \
          buf generate --template buf.gen.ts.yaml)
        drift=$(git status --porcelain -- src/proto/)
        test -z "$drift" || { echo "$drift"; git diff -- src/proto/; exit 1; }
            
        echo "=== BUN INSTALL"
        bun install

        echo "== BUN TYPECHECK"
        bun run type-check

        echo "=== BUN LINT"
        bun run lint:check -- --output-file eslint_report.json --format json

        echo "=== BUN LICENSE CHECK"
        bun run licensee

        echo "=== BUN BUILD"
        bun run build
      '')
      (pkgs.writeScriptBin "fr-proctor-build" ''
        set -eu
        bun install
        bun run build "$@"
      '')
    ];

    commonBuildInputs = with pkgs; [
      bun
      nodejs_24
    ];

    commonDevInputs = [
      pkgs-unstable.protoc-gen-es
    ];
  in {
    devShells.proctor = pkgs.mkShell {
      name = "Franklyn Proctor DevShell";

      inputsFrom = [
        self'.devShells.ci
      ];

      packages =
        commonBuildInputs
        ++ commonDevInputs
        ++ scripts;
    };
  };
}
