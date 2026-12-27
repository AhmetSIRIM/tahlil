#!/usr/bin/env bash
#
# Downloads the published tahlil, checks it, and runs it on a folder of the repository.
# The version and the checksums come from release.txt beside this file, so a new upload cannot change what runs here.

set -euo pipefail

# A step before can have set variables that make a program load files of the repository, so the script starts itself
# again with only the variables below. The token goes through stdin, because others can see the arguments of a program.
if [[ "${1:-}" != clean ]]; then
  known=()
  for name in PATH HOME RUNNER_TEMP TAHLIL_FOLDER BLOOD_TOOLCHAIN HTTPS_PROXY https_proxy ALL_PROXY all_proxy \
    NO_PROXY no_proxy CURL_CA_BUNDLE SSL_CERT_FILE SSL_CERT_DIR; do
    if [[ -n "${!name:-}" ]]; then known+=("${name}=${!name}"); fi
  done
  exec /usr/bin/env -i "${known[@]}" /bin/bash "$0" clean <<<"${TAHLIL_TOKEN:-}"
fi
read -r token

fail() {
  printf '::error::tahlil: %s\n' "$1"
  exit 1
}

# PATH can name folders of the repository, also through links, and a program from there could do anything. So this
# script takes programs only from the system. tahlil needs the PATH of the job to find Blood, and refuses the repository.
readonly SYSTEM='/usr/bin:/bin:/usr/sbin:/sbin'
path="${PATH}:${SYSTEM}"
export PATH="${SYSTEM}"

here="$(cd -- "${BASH_SOURCE[0]%/*}" && pwd -P)"
cd -P .
top="${PWD}"

# The folder is a value from a workflow, so it could be a pull request's choice.
folder="${TAHLIL_FOLDER:-}"
unset TAHLIL_FOLDER
case "/${folder}/" in
  // | //* | */../* | *[[:cntrl:]]*) fail 'folder has to be a folder inside the repository' ;;
esac
[[ -d "./${folder}" ]] || fail 'there is no such folder in the repository'
cd -P -- "./${folder}" || fail 'cannot open the folder'
[[ "${PWD}/" == "${top}/"* ]] || fail 'folder is a link that leads out of the repository'
# tahlil also looks in the folders above, so without this it could check another project after this one was moved.
[[ -f package.blood || -f workspace.blood ]] || fail 'the folder has no package.blood or workspace.blood'

case "$(uname -s)-$(uname -m)" in
  Linux-x86_64) platform='linux-x86_64' ;;
  Linux-aarch64 | Linux-arm64) platform='linux-arm64' ;;
  Darwin-x86_64) platform='macos-x86_64' ;;
  Darwin-arm64) platform='macos-arm64' ;;
  *) fail "there is no tahlil for $(uname -s) on $(uname -m), only for Linux and macOS on x86_64 and arm64" ;;
esac

# Each line holds a version, a platform and the SHA-256 of the file.
line="$(grep -E "^[0-9]+\.[0-9]+\.[0-9]+ ${platform} [0-9a-f]{64}$" "${here}/release.txt" || true)"
[[ -n "${line}" && "${line}" != *$'\n'* ]] || fail "this version of the action knows no tahlil for ${platform}"
read -r version _ expected <<<"${line}"

work="$(mktemp -d "${RUNNER_TEMP:-/tmp}/tahlil.XXXXXX")" || fail 'cannot make a temporary folder'
trap 'rm -rf "${work}" || true' EXIT

command -v curl >/dev/null || fail "there is no curl in ${SYSTEM}"
curl -q --proto '=https' --proto-redir '=https' --fail --location --silent --show-error \
  --retry 3 --connect-timeout 10 --max-time 120 --output "${work}/tahlil" \
  "https://github.com/AhmetSIRIM/tahlil/releases/download/v${version}/tahlil-${platform}" ||
  fail "cannot download tahlil ${version}"

if command -v sha256sum >/dev/null; then
  actual="$(sha256sum <"${work}/tahlil")"
else
  actual="$(shasum -a 256 <"${work}/tahlil")" || fail 'neither sha256sum nor shasum is installed'
fi
[[ "${actual%% *}" == "${expected}" ]] || fail "the downloaded tahlil ${version} is not the published one, so it was not started"
chmod +x "${work}/tahlil"

# A line like ::error:: is a command for GitHub Actions. The report can hold text from strangers, so it gives none.
stop="$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')" || stop=''
[[ "${#stop}" == 32 ]] || fail 'cannot make a random word'
printf '::stop-commands::%s\n' "${stop}"
if [[ -n "${token}" ]]; then export GITHUB_TOKEN="${token}"; fi
status=0
PATH="${path}" "${work}/tahlil" --within "${top}" 2>&1 || status=$?
printf '\n::%s::\n' "${stop}"
exit "${status}"
