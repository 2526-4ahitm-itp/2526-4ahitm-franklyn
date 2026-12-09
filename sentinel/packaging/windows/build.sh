#!/usr/bin/env bash
# CI script for running in MSYS2 UCRT64 (x86_64) or CLANGARM64 (aarch64)

set -eu

RUST_VERSION="1.91.1"
CARGO_CMD="cargo build --release"
VERSION="$(./scripts/franver3.sh)"

echo "Installing MSYS2 dependencies..."
pacman -S --needed --noconfirm \
    "$MINGW_PACKAGE_PREFIX-gstreamer" \
    "$MINGW_PACKAGE_PREFIX-gst-plugins-base" \
    "$MINGW_PACKAGE_PREFIX-gst-plugins-good" \
    "$MINGW_PACKAGE_PREFIX-gst-plugins-bad" \
    "$MINGW_PACKAGE_PREFIX-pkgconf" \
    "$MINGW_PACKAGE_PREFIX-cc" \
    "$MINGW_PACKAGE_PREFIX-cmake" \
    "$MINGW_PACKAGE_PREFIX-openssl" \
    "$MINGW_PACKAGE_PREFIX-ntldd" \
    zip

echo "Installing cargo-bundle-licenses..."
cargo install cargo-bundle-licenses

echo "Building sentinel..."
pushd sentinel
$CARGO_CMD
popd

OUT="dist"

if [[ -d "$OUT" ]]; then
    rm -r "$OUT"
fi

mkdir -p "$OUT/lib/gstreamer-1.0"

cp ./sentinel/target/release/franklyn-sentinel.exe "$OUT/franklyn.exe"

echo "Resolving core dependencies..."
deps() {
    ntldd -R "$1" | awk '/=>/ {print $3}' | cygpath -u -f - | grep -i "^$MINGW_PREFIX/bin/.*\\.dll$" || true
}

deps "$OUT/franklyn.exe" | xargs -I {} cp -n "{}" "$OUT/"

echo "Copying plugins..."
cp "$MINGW_PREFIX"/lib/gstreamer-1.0/libgstcoreelements.dll "$OUT/lib/gstreamer-1.0/"
cp "$MINGW_PREFIX"/lib/gstreamer-1.0/libgstvideoconvertscale.dll "$OUT/lib/gstreamer-1.0/"
cp "$MINGW_PREFIX"/lib/gstreamer-1.0/libgstvideorate.dll "$OUT/lib/gstreamer-1.0/"
cp "$MINGW_PREFIX"/lib/gstreamer-1.0/libgstjpeg.dll "$OUT/lib/gstreamer-1.0/"
cp "$MINGW_PREFIX"/lib/gstreamer-1.0/libgstapp.dll "$OUT/lib/gstreamer-1.0/"
cp "$MINGW_PREFIX"/lib/gstreamer-1.0/libgstd3d11.dll "$OUT/lib/gstreamer-1.0/"

echo "Resolving plugin dependencies..."
for plugin in "$OUT/lib/gstreamer-1.0/"*.dll; do
    deps "$plugin" | xargs -I {} cp -n "{}" "$OUT/"
done

curl https://gitlab.freedesktop.org/gstreamer/gstreamer/-/raw/main/LICENSE -o "$OUT/GSTREAMER_LICENSE"
cp ./LICENSE "$OUT/LICENSE"

cp sentinel/packaging/windows/README.portable.txt "$OUT/README.txt"

echo "Deployment packaged in $OUT/"

cd dist/
zip -r ../franklyn-sentinel-$VERSION-$MSYSTEM_CARCH-windows-portable.zip .
