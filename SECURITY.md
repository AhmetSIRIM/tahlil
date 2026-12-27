# Security

Please report a vulnerability in tahlil
[privately on GitHub](https://github.com/AhmetSIRIM/tahlil/security/advisories/new), and not in a public issue.
Only the latest version gets fixes. The advisory is published together with the version that has the fix.

These are vulnerabilities, too:

- tahlil checked a version of Blood or of a package, an advisory published in its repository holds for it, and the
  report neither names the advisory nor says that something is missing.
- A project, a package or the text of an advisory makes tahlil run a program of theirs, send the token to another
  server than `api.github.com`, or print a line that looks as if tahlil had written it.
- A project makes tahlil read files outside of the project. Without `--within`, tahlil also looks for the project in
  the folders above, and that is no vulnerability.
- tahlil crashes or never ends because of a file of the project or an answer of GitHub.

These are not:

- What tahlil does not look at. The [README](README.md#what-a-clean-result-means) has the list.
- Status 0 because the project accepts a vulnerability in `tahlil.exceptions`, or because tahlil cannot tell whether an
  advisory holds. The report names both.

A vulnerability in Blood or in a package belongs to its authors. Report it to them, in private if you can.
