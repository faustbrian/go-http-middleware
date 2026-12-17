# Release process

[Documentation map](index.md) · [Repository README](../README.md)
[Next: API reference](api.md)

1. Confirm CI is green on a clean tree with the declared Go version.
2. Confirm architecture restrictions, 100.0% production coverage, fuzz smoke,
   race, real HTTP integration, docs, API compatibility, lint and
   vulnerability checks.
3. Review `go list -m all`, `NOTICE`, third-party licenses, threat model,
   benchmark output, and changelog.
4. Make incompatible API changes only for an intentional, reviewed major version.
5. Create a signed annotated semantic-version tag.
6. Publication is maintainer-owned: the existing CI workflow provides
   verification and selected release rehearsal, not automatic tag publication.
   Publish the reviewed source archive, checksum and signed Sigstore provenance
   attestation only after the release gates pass. Never bypass failed
   verification; verify the actual public tag, assets and module consumer
   before describing a release as available.

Repository topics should include `go`, `golang`, `http`, `middleware`,
`net-http`, `security`, and `observability`.
