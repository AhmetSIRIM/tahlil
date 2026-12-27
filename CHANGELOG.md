# Changelog

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-12-27

### Added

- A check for published security advisories about the Blood version that a project pins, or that is installed if it pins none.
- A check for published security advisories about the packages in `package.lock`.
- `tahlil permissions`: what each package may do, and what is new since an older `package.lock`, as Markdown for a pull
  request.
- `tahlil.exceptions`: accepts an advisory until a date, with a reason.
- `--blood-version`: the Blood version to check, instead of the one that the project pins or that is installed.
- `--within`: a folder that the search for the project does not leave, and from which no program is started.
- `--json`: the results as one JSON document.
- Programs for Linux and macOS, on x86_64 and arm64, with checksums and an attestation.
- A GitHub Action that downloads the published tahlil, compares its checksum and runs it.

[Unreleased]: https://github.com/AhmetSIRIM/tahlil/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/AhmetSIRIM/tahlil/releases/tag/v0.1.0
