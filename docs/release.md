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

## Sign the source archive

A maintainer runs this step after checking the signed release tag against
the green commit on `main`. The manual [source provenance workflow](../.github/workflows/source-provenance.yml)
signs only an archive of the commit selected at dispatch. It does not create
tags, upload release assets or publish a release.

Use a clean checkout with Git, GitHub CLI and `sha256sum`. Set `version`
to the signed tag and choose a new output directory. Stop on any failed
command. Compare the commit and remote main IDs before dispatching.
Do not proceed if they differ.

```bash
repo=faustbrian/go-http-middleware
commit=$(git rev-parse "$version^{commit}")
git ls-remote origin refs/heads/main
echo "$commit"
```

Dispatch the workflow and check that it finished successfully on that
commit. If main advanced, do not use the other commit's attestation.

```bash
gh workflow run source-provenance.yml --repo "$repo" --ref main
```

Reproduce the archive locally. Run the download in a new directory so
only one bundle matches. Check the source, workflow and commit before
publishing the archive.

```bash
out=$(mktemp -d)
git -c tar.umask=0022 archive --format=tar --prefix=go-http-middleware/ \
  --output="$out/go-http-middleware.tar" "$commit"
cd "$out"
sha256sum go-http-middleware.tar > SHA256SUMS
gh attestation download go-http-middleware.tar --repo "$repo"
gh attestation verify go-http-middleware.tar --repo "$repo" \
  --signer-workflow "$repo/.github/workflows/source-provenance.yml" \
  --source-ref refs/heads/main --source-digest "$commit" \
  --deny-self-hosted-runners --bundle sha256*.jsonl
```

Publish the verified tar file, SHA256SUMS and the downloaded bundle as
release assets. Download them again into an empty directory, run
`sha256sum -c SHA256SUMS`, and repeat the same attestation verification.

Repository topics should include `go`, `golang`, `http`, `middleware`,
`net-http`, `security`, and `observability`.
