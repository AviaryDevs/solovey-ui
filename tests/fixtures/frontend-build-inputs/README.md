# Accepted immutable frontend build-input fixture

This generated projection is the accepted M4A input tuple from Product commit 2b0f1252777efcc6d60446ec489fa4b83231ece2. Product components/sources.lock.json remains the source authority. This fixture admits independent Frontend CI without checking out a Product tree. It contains only the already verified UI projection, not a second editable component implementation.

- Manifest schema: solovey.frontend-build-inputs/v1
- Caller-trusted manifest SHA256: e5d37046dbae72dd57a4a547fcfe199a13fcaf2f50027ee2fd8a2d96cabc2c6a
- Archive SHA256: 7ac8154fd1c5beca5dae8cb57b7c482f6a42ec8a77fa85364a8618f6d4940a0b
- Archive schema: solovey.frontend-file-archive/v1; kind inputs; gzip of canonical UTF-8 JSON with regular relative file names and base64 bytes.
- Canonical source-lock digest: 5958a16c5678a3504eff1e11ba948d6d2b026601ede8ec65e06eab4da18a2a58
- Eight contributions: fallback-html, import-xui, observability-extra, paid-subscriptions, panel-update-ui, remote-outbound-subscriptions, server-protection, telegram.

Consumers must verify an independently admitted archive hash before extracting, then verify the trusted manifest digest with the accepted validator. Do not infer trust by hashing the supplied payload. New inputs require a new digest-named file and review; never replace this fixture in place.

- Current architecture input: manifest SHA256 77ee531bf0847e0cd6cfa9f9989354e3dff9040be7697ecb915ee1a5cea3e2bf, archive SHA256 2d6fe1c90456a6203cf7a8082b12b60fb8d51f2e0b6aa4d393a111ab4168c724, source-lock digest 49c8d4545175b1796339e207eab16012527d5d19cc1e8c1c47e390b996e89569. It is a new immutable input tuple for the current component owner pins.
