# Monthly update of the probe

In the first week of each month, and when a valid site shows "Untrusted". Nothing announces a change of these lists, and the running probe keeps the Go version it was built with.

Each step starts with where to do it. **Computer** is a terminal in your clone of `main`, with `gh` signed in.

**1. Trusted roots**

1. **Computer, in `probe/`:** is there a newer list? `go list -m -u golang.org/x/crypto/x509roots/fallback` shows it in brackets. If there is none, go to part 2.
2. **Computer, in `probe/`:** update, and see what changed.

   ```sh
   roots() { grep -E 'cn:|distrustAfter' "$(go list -m -f '{{.Dir}}' golang.org/x/crypto/x509roots/fallback)/bundle/bundle.go"; }
   roots >/tmp/roots-before
   go get golang.org/x/crypto/x509roots/fallback@latest && go mod tidy
   roots | diff -w /tmp/roots-before -
   ```

   `<` is a root that was removed, and `>` one that was added. After a `distrustAfter` date, new certificates of that root are not trusted. Sites that use a removed root will show "Untrusted".
3. **Computer, in `probe/`:** `git diff go.mod` must show only the new version of this module. Then run `go test -race ./...` and `go run ./cmd/check www.google.com`, which must show `"trusted": true`.

**2. Blocked addresses and reserved names**

1. **Browser:** compare the "Last Updated" date of each registry with this table. If none is newer, go to part 3.

   | Registry | Compared up to | In the code |
   | --- | --- | --- |
   | [IPv4 special-purpose addresses](https://www.iana.org/assignments/iana-ipv4-special-registry/iana-ipv4-special-registry.xhtml) | 2026-12-08 | `blockedPrefixes` in `probe/internal/check/address.go` |
   | [IPv6 special-purpose addresses](https://www.iana.org/assignments/iana-ipv6-special-registry/iana-ipv6-special-registry.xhtml) | 2025-10-09 | The same. Only ranges inside `2000::/3` matter, because the rest is refused |
   | [Special-use domain names](https://www.iana.org/assignments/special-use-domain-names/special-use-domain-names.xhtml) | 2026-12-10 | `reservedDomains` in `probe/internal/check/host.go`, and [Hostnames](../spec.md#hostnames) |

2. **Editor:** change the code, its tests and the table. The cases for names are in `testdata/hostnames.json`.
   - **Addresses:** every range that is not "Globally Reachable" must be blocked. Never remove a range only because the registry does not list it: multicast and the addresses of cloud platforms come from other sources.
   - **Names:** add a name that never belongs to a public server. Leave out `example.com`, `.net` and `.org`, which are real sites, and the names below `arpa` other than `home.arpa`, which are for lookups between machines. `internal` is not in the registry: [ICANN reserved it in 2024](https://www.icann.org/en/board-activities-and-meetings/materials/approved-resolutions-special-meeting-of-the-icann-board-29-07-2024-en#section2.a).

**3. Deploy**

- **Something changed:** open a pull request. Its merge deploys the probe.
- **Nothing changed. Computer:** `gh workflow run probe-deploy.yml`. It builds the probe again with the newest Go 1.27.

**Check. Computer:** `gh run list --workflow probe-deploy.yml --limit 1` shows `success`. Each result then has the new date in `vantage.root_bundle`.
