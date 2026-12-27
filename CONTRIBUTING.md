# Contributing

Report bugs and wishes as [GitHub issues](https://github.com/AhmetSIRIM/tahlil/issues). For a vulnerability, follow
[SECURITY.md](SECURITY.md). Send changes as pull requests, and fill in the template.

## Build and test

You need [Blood](https://github.com/anomalyco/blood) in the version that `toolchain` in `package.blood` names, Go in the
version that `go.mod` names or a newer one, `bash`, `curl`, `sha256sum`, `shasum` and
[ShellCheck](https://www.shellcheck.net). CI runs these commands on every pull request:

```sh
blood pkg fetch
blood check
blood lint
blood test
blood test -k input --seeds 5000
blood build -o tahlil
shellcheck scripts/*.sh
go vet ./...
go test ./...
go run ./cmd/verify -cache /tmp/projects testdata/projects.json
```

`--seeds 5000` tries many damaged inputs, and a failure names the seed that repeats it. Some Go tests start the built
`tahlil`, so build it first. The last command asks GitHub; with a token in `GITHUB_TOKEN` you can make more requests. CI
also checks the workflows with [arbitre](https://github.com/jdx/arbitre).

## What a change needs

- A test for new behaviour and for every bug that the change fixes.
- For a new kind of answer about a real project, an entry in `testdata/projects.json`. Take the expected answer from the
  advisory, not from the output of tahlil.
- No errors or warnings from `blood check`, `blood lint` and `go vet`, from `shellcheck` for scripts, and from arbitre for
  workflows.
- Atomic commits: each one does one thing, and the project builds and passes its tests after each.
- Short, plain English in everything: messages, comments, documents and commits.
- A line in `CHANGELOG.md`, if a user notices the change.
