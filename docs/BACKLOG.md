# SAO Backlog: 100% TAK Server Compatibility

Goal: make SAO a drop-in replacement for [TAK Server](https://github.com/TAK-Product-Center/Server)
from the point of view of every TAK client and federate — ATAK, WinTAK, iTAK, WebTAK,
TAK-aware tools, and other TAK Servers.

Upstream reference: **TAK Server 5.7** (April 2026). Upstream module map used to derive
this backlog: `takserver-core` (messaging + API), `takserver-protobuf`, `takserver-usermanager`,
`takserver-retention`, `takserver-plugin-manager`/`takserver-plugins`, `takserver-schemamanager`,
`takserver-cluster`, `takserver-takcl-core` (CLI), `takserver-tool-ui`, and the
`federation-*` / `federation-hub-*` module family.

## What "100% compatible" means

Compatibility is defined at the boundaries clients and federates can observe, in four tiers:

1. **Wire-compatible (must):** CoT XML, TAK Protocol v1 (protobuf), transport handshakes,
   TLS/auth behavior, and federation protocols are byte-level interoperable.
2. **API-compatible (must):** Marti REST endpoints accept the same requests and return
   responses existing clients parse successfully (paths, verbs, auth, payload shapes).
3. **Behavior-compatible (must):** routing, group filtering, latest-SA, offline change
   sync, and mission semantics match what clients rely on.
4. **Operational parity (adapted):** admin tooling, config format, persistence engine,
   clustering, and the plugin SDK provide equivalent capability but may deliberately
   diverge (Go + embedded NATS vs. Java + Ignite; HCL config vs. `CoreConfig.xml`).
   Divergences are listed in each epic and get migration tooling where practical.

## Compatibility matrix

Status: ✅ done · 🚧 partial · ⬜ not started · 🔷 adapted (parity via different design)

| # | Area | Upstream reference | Tier | Status |
|---|------|--------------------|------|--------|
| E1 | CoT core (XML parse/route/fanout) | takserver-core messaging | Wire | 🚧 |
| E2 | Transports & TAK Protocol v1 | takserver-core, takserver-protobuf | Wire | ⬜ |
| E3 | Groups, authn/authz, cert enrollment | takserver-core, takserver-usermanager | Wire+API | ⬜ |
| E4 | Marti REST API core | takserver-core API process | API | ⬜ |
| E5 | Enterprise Sync (file store) | takserver-core sync | API | ⬜ |
| E6 | Data packages (mission packages) | takserver-core | Wire+API | ⬜ |
| E7 | Missions / Data Sync | takserver-core missions | API+Behavior | ⬜ |
| E8 | GeoChat | takserver-core | Wire+Behavior | ⬜ |
| E9 | ExCheck (checklists) | takserver-core excheck | API | ⬜ |
| E10 | Video feeds | takserver-core vcm | API | ⬜ |
| E11 | Federation (server-to-server) | federation-common, takserver-fig-core | Wire | ⬜ |
| E12 | Federation Hub | federation-hub-* | Wire | ⬜ |
| E13 | Persistence & retention | takserver-schemamanager, takserver-retention | Behavior | 🔷⬜ |
| E14 | Admin, ops, CLI, WebTAK | takserver-tool-ui, takserver-takcl-core | Operational | 🔷⬜ |
| E15 | Plugins | takserver-plugin-manager, takserver-plugins | Operational | 🔷🚧 |
| E16 | Cluster / HA | takserver-cluster | Operational | 🔷⬜ |
| E17 | Conformance & interop test harness | testing/ | — | ⬜ |

## Default port map (upstream parity targets)

| Port | Protocol | Purpose |
|------|----------|---------|
| 8087 | TCP / UDP | Legacy one-shot and streaming CoT inputs |
| 8089 | TLS | Streaming CoT with X.509 mutual auth (primary client port) |
| 8443 | HTTPS (client cert) | Marti REST API, Swagger, WebTAK |
| 8444 | HTTPS | Cert enrollment / federation truststore endpoint |
| 8446 | HTTPS (user/pass) | Username-password auth, WebTAK login, cert enrollment |
| 9000 | TLS | Federation protocol v1 |
| 9001 | TLS (gRPC) | Federation protocol v2 |

---

## E1. CoT core

Foundation for everything else. SAO has a basic parser/router in `internal/cot`.

- [ ] Full CoT 2.0 event schema support: `event` attributes (uid, type, how, time/start/stale,
      qos, opex, access), `point`, and **lossless `detail` passthrough** (unknown XML preserved
      byte-for-byte through parse→route→serialize)
- [ ] `<marti><dest>` explicit addressing: by callsign, by uid, by mission; strip/rewrite
      rules matching upstream
- [ ] Flow tags (`_flow-tags_`): stamp server id, drop already-seen events (loop prevention)
- [ ] Group-scoped brokering: publish only to subscribers sharing an `IN`/`OUT` group (see E3)
- [ ] Latest-SA cache: per-uid last event; deliver cache to newly connected clients honoring
      group visibility
- [ ] Repeater service: periodic re-broadcast of designated events (911, ring-the-bell),
      with Marti API control (E4)
- [ ] Injectors: per-uid detail injection into passing events, admin-configurable
- [ ] Submission filtering/validation knobs matching upstream (`validation`, drop rules,
      stale rejection)
- [ ] Message deduplication and per-connection ordering guarantees
- [ ] Delivery metrics + traceable message ids (extend current router observability)

## E2. Transports & TAK Protocol v1

- [ ] TCP 8087 one-shot input (newline/stream-delimited CoT XML, fire-and-forget)
- [ ] STCP: persistent bidirectional streaming CoT XML over TCP
- [ ] TLS 8089 streaming input with X.509 mutual auth; cert→user/group resolution
- [ ] UDP one-shot input; multicast mesh-SA ingest/egress
- [ ] TAK Protocol Version 1 (protobuf, from `takserver-protobuf` / commoncommo definitions).
      Decision 2026-07-17: current message scope is XML+JSON only; a protowire-based
      TakMessage/CotEvent codec was prototyped and removed. Reintroduce this track when
      streaming-transport work begins — protobuf negotiation is required for parity with
      ATAK ≥ 4.0 streaming clients.
  - [ ] TakMessage/CotEvent message codec with xmlDetail passthrough
  - [ ] Structured Detail submessages (contact, group, status, takv, track, precisionLocation)
  - [ ] Version negotiation: `TakControl` `TakProtocolSupport` announce → `TakRequest` →
        `TakResponse`, per-connection protocol switch mid-stream
  - [ ] Streaming framing variant (magic byte `0xBF` + varint length) over STCP/TLS
  - [ ] Mesh/datagram framing variant over UDP/multicast
- [x] JSON codec (SAO extension, not an upstream TAK wire format) with lossless conversion
- [ ] WebSocket CoT (`wss`) endpoint for WebTAK
- [ ] QUIC streaming input (upstream 5.x)
- [ ] Per-input config model: named inputs with protocol/port/group/filter options
      (parity with upstream `<input>` semantics, expressed in SAO HCL)
- [ ] Connection lifecycle events published as CoT presence (client connect/disconnect)

## E3. Groups, authentication, authorization

- [ ] Group model: named groups with `IN`/`OUT` direction, `__ANON__` default group,
      active-group switching (channels feature in ATAK ≥ 4.6)
- [ ] File-based auth compatible with upstream `UserAuthenticationFile.xml`
      (import tool + native SAO store)
- [ ] LDAP / Active Directory auth and group mapping
- [ ] X.509 client cert auth: fingerprint→user mapping, cert-content group extraction,
      revocation via CRL, optional cert-only (no user file) mode
- [ ] Certificate enrollment API: `/Marti/api/tls/*` CSR signing flow used by
      ATAK/WinTAK/iTAK enrollment (basic-auth on 8446, cert renewal, TAK-specific
      cert profile/extensions)
- [ ] OAuth2/OIDC bearer-token auth for API and WebTAK
- [ ] Admin authorization tiers (webadmin vs user), matching endpoint-level access control
- [ ] Per-port auth policy (cert on 8443, user/pass on 8446, anonymous where configured)

## E4. Marti REST API core

Serve under `/Marti/...` with upstream-shaped payloads (many endpoints return the
`ApiResponse{version,type,data}` envelope; match it exactly).

- [ ] `/Marti/api/version`, `/Marti/api/version/config`, `/Marti/api/clientEndPoints`
- [ ] Contacts: `/Marti/api/contacts/all` (and presence-derived contact list)
- [ ] Subscriptions admin: list/kick active connections, per-subscription groups
- [ ] Repeater + injector management endpoints
- [ ] CoT query/history: `/Marti/api/cot/xml/{uid}` and time-window queries
- [ ] KML/KMZ export endpoints (`/Marti/api/cot/kml`, icons/styling)
- [ ] Security/config admin endpoints used by the upstream UI (adapted where UI differs)
- [ ] Groups API: `/Marti/api/groups/*` (list, active-bits update used by channel switching)
- [ ] Device profiles: `/Marti/api/device/profile/*` (enrollment/connection profiles,
      tool profiles served as mission packages)
- [ ] Swagger/OpenAPI spec published at parity paths
- [ ] Auth cookie/session behavior WebTAK expects (form login on 8446)

## E5. Enterprise Sync

Hash-addressed file store used by data packages, missions, and tools.

- [ ] `POST /Marti/sync/upload` (+ metadata), `GET /Marti/sync/content?hash=`,
      `/Marti/sync/search`, `/Marti/sync/missionupload`, `/Marti/sync/delete`
- [ ] Metadata model: uid, name, hash (SHA-256), keywords, MIME type, size, submitter,
      tool, expiration
- [ ] Keyword and tool-scoped visibility (`public` keyword semantics)
- [ ] Group-scoped access control on stored content
- [ ] Storage backend behind an interface (local disk first; S3-compatible later)

## E6. Data packages (mission packages)

- [ ] Mission-package announce flow: client uploads zip via sync → server returns URL →
      client sends announce CoT with `<fileshare>` detail → server routes to dest clients
- [ ] Server-side package build (manifest `MANIFEST/manifest.xml`) for profiles/missions
- [ ] Package download endpoints with cert and token auth variants
- [ ] Size limits, hash verification, dedupe by hash

## E7. Missions / Data Sync

The largest API surface; ATAK's Data Sync plugin depends on exact semantics.

- [ ] Mission CRUD: `/Marti/api/missions/{name}` create/read/delete, description,
      chat room, base layer, bbox, path, classification
- [ ] Mission content: associate/remove enterprise-sync resources and CoT uids;
      `/Marti/api/missions/{name}/contents`
- [ ] Change log: ordered mission changes feed (`/changes`), logbook entries (`/log`)
- [ ] Subscriptions: subscribe/unsubscribe, subscription roles
      (`MISSION_OWNER`, `MISSION_SUBSCRIBER`, `MISSION_READONLY`), role enforcement
- [ ] Mission tokens: JWT issuance on subscribe; token-auth on mission endpoints
- [ ] Password-protected missions; invitations (by callsign/uid/group) with invite CoT
- [ ] Live updates: mission-change CoT events to subscribers; offline catch-up on reconnect
- [ ] Keywords, uids-with-keywords, external data (`/externaldata`)
- [ ] Mission packages: `/Marti/api/missions/{name}/archive` (zip export),
      create-mission-from-package
- [ ] Feeds: mission feeds (video/map feeds attached to missions)
- [ ] Map layers API: `/Marti/api/maplayers/*` and mission layers
- [ ] COP support: default missions, `copView` behaviors
- [ ] Mission expiration + archival hooks (ties into E13 retention)

## E8. GeoChat

- [ ] Route GeoChat CoT (`b-t-f`, `__chat`/`__chatreceipt` details) point-to-point,
      to groups/teams, and "All Chat Rooms"
- [ ] Delivery/read receipts passthrough
- [ ] Chat persistence for history/archival (E13)
- [ ] Mission chat rooms (E7 integration)

## E9. ExCheck (checklists)

- [ ] Checklist template upload/list (`/Marti/api/excheck/template/*`)
- [ ] Checklist instantiation, task status updates, active checklist sync
- [ ] Mission-backed storage matching upstream behavior

## E10. Video

- [ ] Video connection manager: feed CRUD (`/Marti/vcm` legacy + `/Marti/api/video/*`),
      feed metadata (url, alias, protocols: rtsp/srt/etc.)
- [ ] Feed announce to clients; mission feed integration (E7)

## E11. Federation (server-to-server)

- [ ] Federation v1: CoT XML over mutual-TLS, port 9000, connection policy
- [ ] Federation v2: gRPC/protobuf (fig protocol from `takserver-fig-core`), port 9001,
      bidirectional event streams, ROL (mission/resource operations) messages
- [ ] Federate identity: CA-based trust, per-federate config
- [ ] Group federation: inbound/outbound group mapping and filtering
- [ ] Federated missions + federated enterprise-sync content
- [ ] Disruption tolerance: missed-event replay window on reconnect
- [ ] Federation contacts and presence exchange
- [ ] Outgoing and incoming connection modes; hub-and-spoke via E12

## E12. Federation Hub

Standalone brokered federation (upstream ships it as separate services).

- [ ] Hub broker: multi-federate TLS/gRPC brokering without a full TAK core
- [ ] Policy graph: group/edge-based routing policy (upstream `federation-hub-policy` model)
- [ ] Hub admin UI/API (adapted)
- [ ] Decide packaging: `sao fedhub` subcommand vs separate binary

## E13. Persistence & retention 🔷

Upstream uses PostgreSQL+PostGIS with `takserver-schemamanager` migrations. SAO adapts:
pluggable store, embedded-first.

- [ ] Storage interfaces for: CoT archive, latest-SA, missions, sync content metadata,
      chat history, video feeds, users/groups, federation state
- [ ] Embedded backend (SQLite or bbolt + spatial indexing) for single-binary deploys
- [ ] PostgreSQL/PostGIS backend for parity-scale deployments
- [ ] CoT archival with geo/time query support (backs E4 history/KML)
- [ ] Retention service parity (`takserver-retention`): TTL policies per data class,
      mission archive/expiration jobs, scheduled purges
- [ ] Optional: schema-compatible Postgres mode or a migration tool from upstream DB
      (import missions/sync/users from a real TAK Server)

## E14. Admin, ops, CLI, WebTAK 🔷

- [ ] `sao` admin CLI parity with `takcl` / `UserManager.jar` workflows: user add/remove,
      cert generation, group management, input management (adapted UX, documented mapping)
- [ ] Admin web UI (extend `web/ui`): dashboards for connections, inputs, groups,
      missions, federation, metrics — capability parity with `takserver-tool-ui`
- [ ] Serve WebTAK (upstream bundles it at `/webtak`) or document integration
- [ ] Config parity: every upstream `CoreConfig.xml` knob has an SAO HCL equivalent or a
      documented "not applicable"; `CoreConfig.xml` → HCL migration command
- [ ] Certificate tooling: parity with upstream `makeRootCa`/`makeCert` scripts
- [ ] Metrics endpoint (Prometheus) covering upstream dashboard stats; structured audit logs
- [ ] Packaging: systemd units, rpm/deb, Docker/compose, hardened defaults

## E15. Plugins 🔷

Upstream exposes a Java plugin SDK (messaging interceptors, API extensions). SAO adapts
with a NATS-microservices plugin model (implemented): every plugin is a client of the
router — it publishes to `<prefix>.ingest` and subscribes to `<prefix>.events.<format>`.

- [x] Plugin SDK (`pkg/plugin`): Plugin interface, Env (bus connection + logger), Registry
- [x] Built-in plugins: `cot` (NATS micro service: ingest, per-format fanout) and
      `api` (HTTP gateway bridging REST onto the bus)
- [x] Host lifecycle: HCL-selected plugins, ordered start, reverse-order stop
- [ ] Planned service plugins: video streaming, image upload, AI agent
- [ ] Message interceptor/transform hook points (pre-route, pre-fanout)
- [ ] Out-of-process plugins (gRPC or external NATS clients with authz)
- [ ] Document mapping from upstream plugin capabilities to SAO hooks

## E16. Cluster / HA 🔷

- [ ] Multi-node SAO with external NATS cluster: shared brokering, connection affinity,
      distributed latest-SA and mission state (upstream uses Ignite + k8s)
- [ ] K8s deployment manifests/helm; readiness contracts already exist (`/v1/ready`)

## E17. Conformance & interop testing

Continuous proof of the "100%" claim — build alongside every epic, not after.

- [ ] Golden CoT corpus: real ATAK/WinTAK captures replayed byte-for-byte (XML + proto v1),
      asserting routed output equivalence
- [ ] Protocol conformance suite: negotiation, framing, malformed-input fuzzing
- [ ] Marti API contract tests generated against upstream Swagger/OpenAPI spec
- [ ] Interop matrix in CI docs: ATAK-CIV, WinTAK, iTAK, WebTAK versions × features
      (connect, SA, chat, packages, missions, enrollment, video)
- [ ] Side-by-side differential harness: same input to upstream TAK Server (Docker) and
      SAO; diff outputs and API responses
- [ ] Federation interop test: SAO ↔ upstream TAK Server 5.x federation (v1 + v2)
- [ ] Load/soak: sustained streaming clients, message-rate benchmarks vs upstream

---

## Suggested phasing

| Phase | Epics | Exit criterion |
|-------|-------|----------------|
| P1 — Core SA | E1, E2, E3 (cert auth + file auth), E17 (corpus) | ATAK connects over TLS 8089 (XML + proto v1), sees group-filtered SA, latest-SA on connect |
| P2 — API + files | E4, E5, E6, E3 (enrollment), E13 (embedded store) | ATAK enrolls a cert, shares a data package, contacts list works |
| P3 — Collaboration | E7, E8, E9, E10 | Data Sync missions, GeoChat, ExCheck, video feeds work from stock ATAK |
| P4 — Federation | E11, E12 | Bidirectional federation with upstream TAK Server 5.x passes interop tests |
| P5 — Ops parity | E13 (Postgres, retention), E14, E15, E16 | Admin capability parity; migration tool from upstream |
| P6 — Certification | E17 complete | Full interop matrix green; differential harness shows no client-visible divergence |

## Standing risks

- **Spec opacity:** parts of the protocol are defined by upstream code/behavior, not docs.
  Mitigation: differential harness (E17) against a running upstream instance is the oracle.
- **Upstream drift:** TAK Server releases ~quarterly. Mitigation: pin a reference version
  per phase (start: 5.7), track deltas in this file.
- **Detail fidelity:** most client breakage comes from lossy `detail` handling. Mitigation:
  lossless passthrough is a P1 gate (E1), enforced by corpus tests.
- **ITAR/export scope:** SAO implements only what's in the public TAK-Product-Center
  repos and public client behavior.
