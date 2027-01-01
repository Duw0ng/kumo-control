# Contributing

Kumo Control aims to be a serious community-maintained control plane.

1. Discuss material architectural changes before large implementations. Propose
   an ADR for protocol, storage or trust-boundary changes.
2. Use a topic branch, focused commits and a descriptive English PR. Spanish is
   welcome in discussions. Keep user-facing strings in the locale dictionary.
3. Test Go with `go test -race ./...`, `go vet ./...`, and
   `gofmt -w cmd internal`. Test the web with `npm test` and `npm run build`.
4. Never attach real SSH keys, API tokens, logs containing secrets, or database
   dumps. Do not use external production servers in CI. Use disposable fixtures.
5. Update docs/openapi.yaml and CHANGELOG.md with changed API behavior.
   Include new tests for permissions, invalid input, timeout and failure handling.
6. Keep detection non-invasive. Changes require explicit authorization, scoped
   rights and audit. Do not add controls that pretend to be operational.

By contributing, you agree to license your contributions under Apache-2.0.
Follow respectful, constructive discussion and report security issues privately.
