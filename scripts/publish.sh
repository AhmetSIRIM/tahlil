#!/usr/bin/env bash
#
# Publishes the files in dist/ as the release of a tag. `check` compares them with release.txt and writes the list of
# checksums and the text of the release, `create` uploads. A release that exists already is an error. `rehearse` does the
# check for a pull request that changes release.txt, so that a mistake is found before there is a tag.
#
# Usage: publish.sh check|create <tag>, or publish.sh rehearse

set -euo pipefail

fail() {
  echo "$1" >&2
  exit 1
}

check() {
  local tag="$1" version="$2"
  [[ "${tag}" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail "${tag} is not a tag like v1.2.3, and the action could not use it"
  [[ "${tag}" == "v${version}" ]] || fail "package.blood has the version ${version}, and the tag is ${tag}"

  # The action trusts only these checksums, so a file that differs must not be published.
  (cd dist && sha256sum -- *) >SHA256SUMS
  while read -r name; do printf '%s %s\n' "${version}" "${name}"; done >found \
    < <(sed -nE 's/^([0-9a-f]{64}) [ *]tahlil-(.*)$/\2 \1/p' SHA256SUMS)
  sed '/^#/d' scripts/release.txt | LC_ALL=C sort | diff - <(LC_ALL=C sort found) ||
    fail 'scripts/release.txt (<) does not fit the files (>)'
  [[ "$(wc -l <SHA256SUMS)" -eq 4 && "$(wc -l <found)" -eq 4 ]] || fail 'a release has four files'
  mv SHA256SUMS dist/

  # The section of this version in the changelog, without its heading.
  awk -v heading="## [${version}]" '/^## |^\[[^]]+\]: / { on = index($0, heading) == 1; next } on' CHANGELOG.md >notes.md
  grep -q '[^[:space:]]' notes.md || fail "CHANGELOG.md has no text for ${version}"
}

version="$(sed -nE 's/^    version: "([^"]+)"$/\1/p' package.blood)"
case "${1:-}" in
  check) check "$2" "${version}" ;;
  create)
    # Somebody could have moved the tag while the files were built.
    at="$(git ls-remote origin "refs/tags/$2" "refs/tags/$2^{}" | tail -n 1 | cut -f 1)"
    [[ "${at}" == "$(git rev-parse HEAD)" ]] || fail "$2 is not the commit that was built any more"
    gh release create "$2" --repo "${GITHUB_REPOSITORY}" --verify-tag --title "$2" --notes-file notes.md dist/*
    ;;
  rehearse)
    # The first parent of the commit that GitHub checks is the branch that the pull request goes to.
    if git diff --quiet HEAD^1 -- scripts/release.txt; then
      echo 'scripts/release.txt stays as it is'
    else
      check "v${version}" "${version}"
    fi
    ;;
  *) fail 'usage: publish.sh check|create <tag>, or publish.sh rehearse' ;;
esac
