# tahlil

Checks Blood projects for published vulnerabilities, in the manner of govulncheck
(https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck).

- Before writing Blood, read `skills/blood/SKILL.md` in https://github.com/anomalyco/blood under the tag pinned in
  `package.blood`, and the topics in `blood guide list`.

  Why: Blood is pre-alpha and may change with every release.

- Whatever tahlil cannot find out is said in the report, or is an error. It never counts as clean.

  Why: a false "nothing found" is worse than no tool, because people stop looking.

- A clean result is never called safe. The report and the README say what was not looked at.

  Why: advisories only cover what somebody has found and published.

- The project, its packages and the texts of advisories are untrusted input. Never run code from them. Damaged input
  gets a clear error, never a crash, and foreign text goes through `printable` before it is printed.

  Why: people check projects because they do not trust them.

- Every kind of answer that a real project can give has one in `testdata/projects.json`, and the others have a test. The expected answers come from reading the
  advisories, not from the output of tahlil.

  Why: a copied output would also confirm a mistake.

- Commits are atomic and build on their own. Everything in the repository is in short, plain English.

  Why: any commit can be reviewed or reverted alone, and anyone can read it.
