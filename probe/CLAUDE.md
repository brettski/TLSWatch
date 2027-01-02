# Probe

For any Go work, load the `go` and `tlswatch-go` skills. `tlswatch-go` wins where they differ. `go` is an unmodified third-party copy: do not edit it.

## Commands

Run from `probe/`.

- `go test -race ./...`; one test: `go test ./cmd/probe -run TestRoutes`. After editing only `testdata/`, add `-count=1`: Go does not notice that change.
- Fuzz after changing DNS or certificate parsing: `go test -run '^$' -fuzz FuzzCertificate -fuzztime 2m ./internal/check` (also `FuzzDNSResponse`)
- `go vet ./...`, `gofmt -d .`, `go run honnef.co/go/tools/cmd/staticcheck@2026.2.2 ./...`
- `go run ./cmd/check <hostname>`: one check, as JSON
- `go run ./cmd/probe`, then `curl localhost:8080/v1/check -d '{"hostname":"example.com","port":443,"protocol":"tls"}'`

## Rules that are easy to break

- Resolve a hostname once, refuse non-public addresses, then dial the vetted IP. Never pass the hostname to the dialer: a second lookup allows DNS rebinding.
- `InsecureSkipVerify` is intentional in the handshake. Record the chain first, then validate trust, hostname and dates as separate steps.
- Set the minimum TLS version to 1.0 explicitly, and disable session resumption.
- Use identical client settings for every address, so that differences come from the host.
- If the probe itself has no working IPv6 connection, report IPv6 addresses as `not_tested`, never as unreachable.
- Keep nothing of a served chain after `describe`: many checks at once would run out of memory.
- One address failing must not fail the check. Start goroutines that touch remote input through `orOnPanic`.
- A rule that decides a finding lives in `findings.go` and `docs/outcomes.md`. Change both, and `rulesetVersion`.
- Treat certificate fields as untrusted text, in logs too.
- Avoid URL paths ending in `z`, such as `/healthz`: Cloud Run reserves some of them.
- The probe must not depend on who called it, and stores nothing.
