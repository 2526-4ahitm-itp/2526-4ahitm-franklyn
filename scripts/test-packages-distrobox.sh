#!/usr/bin/env bash

# test-packages-distrobox.sh
# Manual smoke test of the published Sentinel packages in throwaway distrobox containers.
# Requires: distrobox, podman or docker, curl.
# Maintainer: Eldin Beganovic <franklyn@htl-leonding.ac.at>

set -euo pipefail

SITE="https://franklyn.htl-leonding.ac.at"
OBS="https://download.opensuse.org/repositories/home:franklyn"
GH_REPO="2526-4ahitm-itp/2526-4ahitm-franklyn"
ALL_TARGETS=(debian ubuntu fedora tumbleweed arch script)

usage() {
  cat <<EOF
Usage: $(basename "$0") [-k] [-V version] [target...]

Installs Franklyn Sentinel from the deployed channels inside throwaway
distrobox containers and checks that the binary runs.

Targets: ${ALL_TARGETS[*]} (default: all)

  -V version  expected version (default: latest GitHub release, "none" skips the check)
  -k          keep containers and their homes after the run
  -h          show this help
EOF
}

keep=false
expected=""
while getopts ":kV:h" opt; do
  case "$opt" in
    k) keep=true ;;
    V) expected="$OPTARG" ;;
    h) usage; exit 0 ;;
    *) usage >&2; exit 2 ;;
  esac
done
shift $((OPTIND - 1))
targets=("${@:-${ALL_TARGETS[@]}}")

command -v distrobox >/dev/null || { echo "distrobox not found" >&2; exit 1; }

if [ -z "$expected" ]; then
  expected="$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$GH_REPO/releases/latest")"
  expected="${expected##*/tag/}"
  [ -n "$expected" ] || { echo "could not determine latest release" >&2; exit 1; }
fi
[ "$expected" = "none" ] && expected=""
expected="${expected#v}"

image() {
  case "$1" in
    debian) echo docker.io/library/debian:stable ;;
    ubuntu | script) echo docker.io/library/ubuntu:24.04 ;;
    fedora) echo registry.fedoraproject.org/fedora:latest ;;
    tumbleweed) echo registry.opensuse.org/opensuse/tumbleweed:latest ;;
    arch) echo docker.io/library/archlinux:latest ;;
    *) return 1 ;;
  esac
}

install_cmds() {
  case "$1" in
    debian | ubuntu)
      cat <<EOF
sudo apt-get update -qq
sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -qq curl gpg ca-certificates
sudo install -d -m 0755 /etc/apt/keyrings
curl -fsSL $SITE/repo/gpg.key | sudo gpg --dearmor --yes -o /etc/apt/keyrings/franklyn.gpg
echo "deb [arch=\$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/franklyn.gpg] $SITE/repo stable main" | sudo tee /etc/apt/sources.list.d/franklyn.list
sudo apt-get update -qq
sudo DEBIAN_FRONTEND=noninteractive apt-get install -y franklyn-sentinel
EOF
      ;;
    fedora)
      cat <<EOF
sudo dnf -y install dnf5-plugins
sudo dnf config-manager addrepo --from-repofile=$SITE/fedora/franklyn.repo
sudo dnf -y install franklyn
EOF
      ;;
    tumbleweed)
      cat <<EOF
sudo zypper -n addrepo $OBS/openSUSE_Tumbleweed/home:franklyn.repo
sudo zypper -n --gpg-auto-import-keys refresh
sudo zypper -n install franklyn
EOF
      ;;
    arch)
      cat <<EOF
sudo pacman -Syu --noconfirm --needed git base-devel
rm -rf /tmp/franklyn-bin
git clone https://aur.archlinux.org/franklyn-bin.git /tmp/franklyn-bin
cd /tmp/franklyn-bin && makepkg -si --noconfirm
EOF
      ;;
    script)
      cat <<EOF
sudo apt-get update -qq
sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -qq curl ca-certificates zstd
curl -fsSL $SITE/scripts/sentinel-install.sh | bash
EOF
      ;;
  esac
}

verify_cmds() {
  cat <<EOF
export PATH="\$HOME/.local/bin:\$PATH"
bin=\$(readlink -f "\$(command -v franklyn)")
echo "binary: \$bin"
out=\$("\$bin" --version)
echo "\$out"
if ldd "\$bin" 2>/dev/null | grep 'not found'; then echo "missing libraries" >&2; exit 1; fi
if [ -n "$expected" ] && [ "\$out" != "Franklyn Sentinel v$expected" ]; then
  echo "expected v$expected" >&2; exit 1
fi
EOF
  if [ "$1" = script ]; then
    cat <<EOF
curl -fsSL $SITE/scripts/sentinel-install.sh | bash -s -- --uninstall
if [ -e "\$bin" ]; then echo "uninstall left \$bin behind" >&2; exit 1; fi
EOF
  fi
}

logdir="$(mktemp -d -t franklyn-pkgtest.XXXXXX)"
declare -A result

run_target() {
  local t="$1" img name home
  img="$(image "$t")" || { echo "unknown target: $t" >&2; return 1; }
  name="fr-pkgtest-$t"
  home="$logdir/home-$t"
  mkdir -p "$home"

  distrobox rm -f "$name" >/dev/null 2>&1 || true
  distrobox create --yes --no-entry --name "$name" --image "$img" --home "$home" || return 1
  distrobox enter --clean-path --name "$name" -- bash -euxo pipefail -c "$(install_cmds "$t"; verify_cmds "$t")"
}

for t in "${targets[@]}"; do
  echo "==> $t"
  if run_target "$t" 2>&1 | tee "$logdir/$t.log"; then
    result[$t]=PASS
  else
    result[$t]=FAIL
  fi
  if ! $keep; then
    distrobox rm -f "fr-pkgtest-$t" >/dev/null 2>&1 || true
  fi
done

echo
echo "expected version: ${expected:-<any>}"
failed=0
for t in "${targets[@]}"; do
  printf '%-12s %s\n' "$t" "${result[$t]}"
  [ "${result[$t]}" = PASS ] || failed=1
done
echo "logs: $logdir"
exit "$failed"
