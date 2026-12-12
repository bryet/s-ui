# L2TP/IPsec source and local integration

Imported on 2026-12-12 from `/root/projects/s-ui/l2tp-server` (no Git metadata
was present). `SOURCE.sha256` records checksums of original Go files before
module-path changes. The import includes protocol test clients as test support;
it does not include host route/DNS modification, OS TUN opening, standalone
runtime/managers, binaries, or the standalone CLI.

The source project uses GPL-3.0 (the root s-ui LICENSE is GPL-3.0). Preserve
existing third-party headers and comply with their license terms when distributing.

Local changes: s-ui inbound registration/lifecycle; immutable user snapshots,
credential revocation and network-up recheck; SA-specific account proofs;
per-inbound resource reservation; persistent panel credential generation;
subscription exclusion; frontend configuration; health-aware core recovery.

The target go.mod versions are retained, not replaced by the source go.mod.
See `doc/l2tp/integration-plan.md` for the upgrade adaptation points. The
source checksums are provenance, not checksums of the subsequently adapted files.
