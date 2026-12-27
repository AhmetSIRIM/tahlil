#!/usr/bin/env bash
#
# Builds the files of a release that this computer can build, into dist/, and shows their lines for release.txt.
#
# Linux files carry their libc, so that they run on every distribution. Its parts come from fixed packages of Ubuntu,
# because others would give other files.

set -euo pipefail

build() {
  local platform="$1" target="$2"
  blood build tahlil.main --release --target "${target}" -o "dist/tahlil-${platform}"
}

add_package() {
  local folder="$1" url="$2" checksum="$3"
  curl -q --proto '=https' --fail --location --silent --show-error --retry 3 --output "${folder}.deb" "${url}"
  sha256sum --check --quiet <<<"${checksum}  ${folder}.deb"
  dpkg-deb --extract "${folder}.deb" "${folder}"
}

# Ubuntu has another name for each machine.
build_for_linux() {
  local platform="$1" machine="$2" pool="$3" name="$4" musl="$5" gcc="$6"
  local parts
  parts="$(mktemp -d)"
  add_package "${parts}" "${pool}/universe/m/musl/musl-dev_1.2.4-2_${name}.deb" "${musl}"
  add_package "${parts}" "${pool}/main/g/gcc-13/libgcc-13-dev_13.2.0-23ubuntu4_${name}.deb" "${gcc}"
  # Blood looks for these beside the libc first, and then takes those of the computer.
  cp "${parts}/usr/lib/gcc/${machine}-linux-gnu/13/"{crtbeginT.o,crtend.o,libgcc.a,libgcc_eh.a} \
    "${parts}/usr/lib/${machine}-linux-musl/"
  BLOOD_MUSL_SYSROOT="${parts}" build "${platform}" "${machine}-unknown-linux-musl"
}

mkdir dist
blood pkg fetch
if [[ "$(uname -s)" == Darwin ]]; then
  build macos-arm64 aarch64-macos
  build macos-x86_64 x86_64-macos
else
  build_for_linux linux-arm64 aarch64 https://ports.ubuntu.com/pool arm64 \
    56e4fa8e6fcd2825ca9e262e8807d2038d4a0e91274bd51fce1653b219f5ae92 \
    f8faa5fee7174ec5fdd3eecbc27f38d530f7b500ad6763e2b57a9ac88622dc37
  build_for_linux linux-x86_64 x86_64 https://archive.ubuntu.com/ubuntu/pool amd64 \
    4b451ecb6a0f8469883058cf22a807f3bd9cc16d115cc08b7efc35fe8eb44db2 \
    d36c9acb969dd37fdc0496120715d8bba67a5cc43a0c2569717314e6ad80020c
fi

version="$(sed -nE 's/^    version: "([^"]+)"$/\1/p' package.blood)"
for file in dist/*; do
  checksum="$(shasum -a 256 <"${file}")"
  printf '%s %s %s\n' "${version}" "${file#dist/tahlil-}" "${checksum%% *}"
done
