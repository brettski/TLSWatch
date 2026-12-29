# TLSWatch

TLSWatch checks which TLS certificate every server behind a hostname actually serves. A renewed certificate can be missing from one address while the others are correct; TLSWatch checks each address separately and reports the differences.

**Status:** early development. The probe and page are skeletons and do not check certificates yet.

## Layout

| Path | Content |
| --- | --- |
| [`docs/design.md`](docs/design.md) | Design specification |
| [`docs/decisions.md`](docs/decisions.md) | Decision log: what changed, when and why |
| [`probe/`](probe) | Probe service: Go, on Google Cloud Run |
| [`web/`](web) | Page and edge API: Cloudflare Worker, TypeScript |

## Development

The probe requires Go 1.25 or later:

```sh
cd probe
go test ./...
go run ./cmd/probe    # http://localhost:8080/health
```

The page requires Node.js 22.19 or later:

```sh
cd web
npm ci
npm run typecheck
npm run dev           # http://localhost:8787
```

## Earlier version

The Node.js application developed here from 2016 to 2021 is preserved at the [`legacy`](https://github.com/brettski/tlswatch/tree/legacy) tag under its ISC license. None of its code is used in the current version.

## License

Copyright (C) 2026 Brett Slaski

Licensed under the [GNU Affero General Public License v3.0](LICENSE) (`AGPL-3.0-only`). If you run a modified version as a network service, you must offer its source to the service's users.

The Go skill in [`.claude/skills/go`](.claude/skills/go) is a third-party work by Steve Francia under the [Apache License 2.0](.claude/skills/go/LICENSE).
