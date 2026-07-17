# SAO — Spatial Awareness Operator

[![CI](https://github.com/rangertaha/sao/actions/workflows/ci.yml/badge.svg)](https://github.com/rangertaha/sao/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/go-1.25-00ADD8?logo=go)](go.mod)
[![Coverage](https://img.shields.io/badge/coverage-100%25-brightgreen)](Makefile)
[![License: GPL-3.0](https://img.shields.io/badge/license-GPL--3.0-blue)](LICENSE)

SAO is an open source, [TAK](https://tak.gov)-compatible server written in Go. It ships as a
single binary: a plugin host running on an **embedded NATS** message bus, where every
capability — CoT routing, the HTTP API, and future services — is a plugin that talks to the
bus like any other client.

> **⚠️ Under development: do not use in production.**
> Full TAK Server parity is the goal; the staged plan lives in [`docs/BACKLOG.md`](docs/BACKLOG.md).

## Architecture

```
                     ┌──────────────────────── sao server ────────────────────────┐
  REST clients ──────▶  api plugin (HTTP gateway)                                 │
                     │        │ request/reply                                     │
                     │        ▼                                                   │
                     │  ══ embedded NATS bus ═══════════════════════════════════  │
                     │        │ sao.cot.ingest          sao.cot.events.<format>   │
                     │        ▼                                ▲                  │
                     │  cot plugin (NATS micro service) ───────┘                  │
                     │  decode → route → fan out in xml / json                    │
                     └────────────────────────────────────────────────────────────┘
```

- **Plugins are clients of the router.** A plugin publishes CoT to `sao.cot.ingest` and
  subscribes to `sao.cot.events.<format>` exactly like an external client would. Planned
  plugins — video streaming, image upload, AI agents — attach the same way. See
  [`pkg/plugin`](pkg/plugin) for the SDK.
- **The cot plugin is a NATS micro service**, discoverable and monitorable via the standard
  `$SRV.PING/INFO/STATS` protocol.
- **Every message format, every time.** Each accepted event is re-published on the bus in
  all enabled encodings, so consumers pick their format without conversion logic.

## Message formats

| Format | Content type | Notes |
|--------|--------------|-------|
| CoT XML | `application/xml` | Canonical TAK wire format |
| JSON | `application/json` | SAO's JSON mirror of the CoT event |

Conversion between formats is lossless: the *contents* of the CoT `<detail>` element are
carried verbatim, so vendor extensions survive every round trip. (Attributes on the
`<detail>` element itself are not preserved — the CoT schema defines none, and upstream
TAK's `xmlDetail` has the same semantics.)

## Quick start

```sh
make run-server        # or: go build -o sao . && ./sao server
```

On first run SAO writes a default config to `/etc/sao/config.hcl` (override the path with
`--config` or `SAO_CONFIG` for non-root development):

```sh
SAO_CONFIG=./config.hcl ./sao server
```

Publish CoT in any supported format:

```sh
curl -X POST -H 'Content-Type: application/xml' \
  -d '<event version="2.0" uid="A-1" type="a-f-G-U-C"><point lat="38.9" lon="-77.0" hae="10" ce="5" le="5"/><detail><contact callsign="RANGER"/></detail></event>' \
  http://127.0.0.1:8080/v1/cot/events

curl -X POST -H 'Content-Type: application/json' \
  -d '{"uid":"A-2","type":"a-f-G-U-C","point":{"lat":38.9,"lon":-77.0,"hae":10,"ce":5,"le":5}}' \
  http://127.0.0.1:8080/v1/cot/events
```

Consume the fanout from any NATS client:

```sh
nats sub 'sao.cot.events.>' -s nats://127.0.0.1:4222
```

## Commands

- `sao server` — run the plugin host: embedded NATS, CoT routing, HTTP API
- `sao ui` — serve the embedded React web UI

## Configuration (HCL)

```hcl
server {
  address = ":8080"           # HTTP API gateway
}

ui {
  address = ":8081"           # embedded web UI (`sao ui`)
}

nats {
  host = "127.0.0.1"          # embedded NATS bus
  port = 4222
}

cot {
  subject_prefix = "sao.cot"  # bus subject root
  formats        = ["xml", "json"]
}

plugins {
  enabled = ["cot", "api"]    # plugins to run, in start order
}
```

## HTTP API

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/v1/health` | GET | Process health and bus URL |
| `/v1/ready` | GET | Readiness checks: `config_loaded`, `nats_ready`, `runtime_ready` |
| `/v1/cot/events` | POST | Publish a CoT event (XML or JSON by `Content-Type`) |

## NATS bus subjects

| Subject | Pattern | Description |
|---------|---------|-------------|
| `sao.cot.ingest` | request/reply | Submit a CoT payload, receive a JSON ack (format from the `Content-Type` header, auto-detected when absent) |
| `sao.cot.events.xml` | publish | Canonical CoT XML fanout |
| `sao.cot.events.json` | publish | JSON fanout |

## Go client library

```go
c, err := client.New("http://127.0.0.1:8080", client.WithBearerToken("token"))
if err != nil { /* handle */ }

health, err := c.Health(ctx)
ready, err := c.Ready(ctx)

err = c.PublishCoT(ctx, cotXML) // or:
err = c.PublishCoTWithContentType(ctx, "application/json", cotJSON)
```

## Writing a plugin

Implement [`plugin.Plugin`](pkg/plugin/plugin.go), register it on the host's registry, and
enable it in the `plugins` block:

```go
srv := toc.NewServer(cfg, bus)
_ = srv.Registry().Register("my-plugin", func() plugin.Plugin { return myplugin.New() })
```

`Start` receives the shared bus connection (`env.Conn`); subscribe to
`sao.cot.events.<format>` to consume events or publish to `sao.cot.ingest` to inject them.

## Development

```sh
make verify      # fmt, vet, tests, 100% coverage gate
make ci          # verify + race detector + lint
make ui-build    # build React assets into web/ui/dist (embedded at compile time)
```

The repository enforces **100% statement coverage** across all packages (`make cover`),
runs CI on push/PR, and updates dependencies weekly via Dependabot.

Layout: single binary entry point (`main.go`), `internal/` for server internals
(`cot` codecs, `nats` bus, `toc` plugin host, `plugins/` built-ins), `pkg/` for the public
plugin SDK and API client, `web/ui` for the embedded UI, `docs/` for the
[implementation plan](docs/PLAN.md) and [TAK parity backlog](docs/BACKLOG.md).

## Project policies

- Contribution guide: [`CONTRIBUTING.md`](CONTRIBUTING.md)
- Security policy: [`SECURITY.md`](SECURITY.md)
- License: [GPL-3.0](LICENSE)
