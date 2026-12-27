# Local patch: pure-Go secp128r1 identity

This directory vendors the runtime Go sources of
`github.com/mkdir700/wx-ime-sdk/go` at
`v0.0.0-20261113084629-48f55c99a8fa` (LICENSE included) so EcoPaste can build
the WeChat IME Sync plugin on Windows, Linux and macOS without cgo or OpenSSL.

Only `internal/protocol/identity.go` is changed from upstream: its
cgo/OpenSSL implementation of `GenerateIdentity`, `PublicKey` and `Agree` is
replaced with a pure-Go secp128r1 implementation using the same PKCS#8 PEM
key format and uppercase-hex ECDH output. `internal/protocol/identity_test.go`,
`PATCHES.md` and a notice at the top of `README.md` are additions. Key
parsing, validation and shared-secret derivation remain compatible with
OpenSSL and the Rust SDK (covered by `internal/protocol/identity_test.go` with
OpenSSL-generated vectors).

When upgrading the upstream SDK, copy the new runtime sources into this
directory, re-apply the pure-Go `identity.go` implementation, and rerun the
plugin tests.