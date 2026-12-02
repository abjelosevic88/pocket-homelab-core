# Security policy

Pocket Core holds the sign-in, device tokens and service credentials for a whole Pocket Homelab box, so security reports are welcome and handled first.

## Reporting a problem

Please report privately, not in a public issue:

- GitHub: **Security → Report a vulnerability** on this repository (a private advisory), or
- email the maintainer listed on the GitHub profile.

Say what you found, which version (`/healthz` or Settings shows it), and how to reproduce it. You get an answer within a week; a fix for anything that lets someone in, raise their rights or read credentials ships as a patch release as soon as it is ready, with an advisory once boxes have had time to update.

## Supported versions

Only the latest release gets fixes. Core updates itself from the app catalog; a box that stays current is covered.

## Scope

In scope: Core's API, OIDC provider, pairing, device and app tokens, the relay and remote access, the installer agent, the SDK in `sdk/`.

Out of scope: apps installed through Core (report to that app's repository), and setups that ignore the deployment notes in the README (for example Core on the open internet over plain http).

## What CI checks

Every push runs `go vet`, the tests (including replay, privilege and privilege-escalation tests for tokens, devices and pairing), `govulncheck` against the Go standard library and modules, and Trivy on the built image (high and critical issues that have a fix fail the build).

Every release (a `v*` tag, and every image built from `main`) runs the same tests again before anything is published, the security regressions first. The main one is **the compromised-app test** (`internal/server/compromised_app_test.go`): it assumes Pocket Podcasts has been fully taken over (its app token, sign-in client secret, install key and the admin's sign-in token at Podcasts) and checks that none of it gets a link token for Money, Documents or Remote, turns on links Podcasts declares after it was installed, re-registers as another app, makes another app accept a Podcasts sign-in, reaches any Core admin route, reads Money's events or redirects its webhook, or reads another app's credentials. If it fails, nothing is released.

## Verifying a release

Images (`ghcr.io/abjelosevic88/pocket-homelab-core` and `…-installer`) are signed by digest with [cosign](https://docs.sigstore.dev/) keyless signing: the signature is tied to this repository's release workflow through GitHub's OIDC token and logged in Sigstore's public transparency log. Each image also carries an SBOM and SLSA build provenance.

```sh
cosign verify ghcr.io/abjelosevic88/pocket-homelab-core:0.60.0 \
  --certificate-identity https://github.com/abjelosevic88/pocket-homelab-core/.github/workflows/release.yml@refs/tags/v0.60.0 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Images built from `main` (`edge`, `latest`) are signed as `…/release.yml@refs/heads/main`; to accept either, use `--certificate-identity-regexp '^https://github.com/abjelosevic88/pocket-homelab-core/\.github/workflows/release\.yml@refs/(tags/v.*|heads/main)$'`.

Release archives come with a `.sha256` and a Sigstore bundle (`.sigstore.json`):

```sh
cosign verify-blob pocket-core_v0.60.0_linux_amd64.tar.gz \
  --bundle pocket-core_v0.60.0_linux_amd64.tar.gz.sigstore.json \
  --certificate-identity https://github.com/abjelosevic88/pocket-homelab-core/.github/workflows/release.yml@refs/tags/v0.60.0 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Releases before 0.60.0 are not signed.
