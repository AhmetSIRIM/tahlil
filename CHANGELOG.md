# Changelog

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- The published security advisories about the Blood version that a project pins, or that is installed if it pins none.
- The published security advisories about the packages in `package.lock`.
- `tahlil permissions`: what each package may do, and as Markdown for a pull request what is new since an older
  `package.lock`.
- `tahlil.exceptions`: accepts an advisory until a day, with a reason.
- `--within`: a folder that the search for the project does not leave, and from which no program is started.
- `--json`: the results as one JSON document.
- A GitHub Action that downloads the published tahlil, compares its checksum and runs it.

[Unreleased]: https://github.com/AhmetSIRIM/tahlil/commits/main
