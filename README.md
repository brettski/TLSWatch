# TLSWatch

TLSWatch checks which TLS certificate every host behind a hostname actually serves. A renewed certificate can be missing from one address while the others are correct; TLSWatch checks each address separately and reports the differences.

**Status:** early development, not usable yet. See the [plan](docs/plan.md#status).

## Layout

| Path | Content |
| --- | --- |
| [`docs/spec.md`](docs/spec.md) | Specification: what the checker does |
| [`docs/outcomes.md`](docs/outcomes.md) | Every result of a check: when it applies, what the page says and the fix |
| [`docs/architecture.md`](docs/architecture.md) | Architecture: how it is built |
| [`docs/visual-design.md`](docs/visual-design.md) | Visual design: how the page looks |
| [`docs/plan.md`](docs/plan.md) | Status, build order, open decisions and backlog |
| [`docs/ipv6-test.md`](docs/ipv6-test.md) | Cloud Run IPv6 test record |
| [`docs/decisions.md`](docs/decisions.md) | Decision log: what changed, when and why |
| [`docs/runbooks/`](docs/runbooks) | Operating procedures: set up, deploy, roll back, respond to alerts, monthly update |
| [`infra/`](infra) | Setup script for the Google Cloud project |
| [`probe/`](probe) | Probe service: Go, on Google Cloud Run |
| [`web/`](web) | Page and edge API: Cloudflare Worker, TypeScript |

## Development

The probe requires Go 1.26 or later:

```sh
cd probe
go test ./...
go run ./cmd/check www.example.com    # prints the result as JSON
go run ./cmd/probe                    # http://localhost:8080/health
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

The Go skill in [`.claude/skills/go`](.claude/skills/go) is a third-party work by Steve Francia under the [Apache License 2.0](.claude/skills/go/LICENSE). The Workers skill in [`.claude/skills/workers-best-practices`](.claude/skills/workers-best-practices) is a third-party work by Cloudflare under the [Apache License 2.0](.claude/skills/workers-best-practices/LICENSE). The design skill in [`.claude/skills/interface-design`](.claude/skills/interface-design) and its commands in [`.claude/commands/interface-design`](.claude/commands/interface-design) are third-party work by Damola Akinleye under the [MIT License](.claude/skills/interface-design/LICENSE).
