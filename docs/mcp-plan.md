# Roadmap: completing the Coordinadora CLI + MCP surface

`coord` currently covers the **guide lifecycle** on the modern REST API (the
PDF-documented surface): create (Estándar / RCE / raw), track, cancel, plus
auth. As of this milestone all of these are exposed **twice** — once as a CLI
command and once as an MCP tool — from a single definition (`commandSchemas` in
`cmd/schema.go`), so neither surface can drift from the other (P9).

This document plans the **remaining operations** a complete Coordinadora
integration needs. The operation list is drawn from two sources that agree on
the domain: the legacy SOAP contract (`ws.coordinadora.com/ags/1.5`, fully
self-documented via WSDL — see `coordinadora-api.md` §5) and the surface implied
by the public (alpha, unverified) `@codespar/mcp-coordinadora` server. Where the
two disagree on hosts/paths/fields, **the SOAP WSDL and our own verified v2
endpoints win** — the codespar paths are best-guess scaffolding and must not be
copied blindly.

## Architecture principle (unchanged)

Every new operation follows the same pattern, so cost stays low and the surfaces
stay in lockstep:

1. Add an `internal/api` method (typed request/response or raw passthrough).
2. Add input validation (PRA4) + a coded error path (PRA8).
3. Add a `cmd/<op>.go` Cobra command with `--dry-run` on any mutation (PRA7),
   `--fields` on any read (PRA5), and a `commandSchemas` entry (P3).
4. Add one `mcp.AddTool` handler in `cmd/mcp.go` that **reuses** the same
   `internal/api` method and pulls its description from `commandSchemas` (P9).
5. Tests: table-driven for the validator/builder, `httptest` for the client.

A new operation is "done" when it appears in `coord <op>`, `coord schema <op>`,
and `coord mcp` (tool) — all three, from one definition.

## Missing operations (prioritized)

| # | Operation | Proposed CLI | MCP tool | Source of truth | Mutation? | Confidence | Priority |
|---|---|---|---|---|---|---|---|
| 1 | **Cotización / quote** (price before creating a billable guide) | `coord cotizar` | `cotizar` | SOAP `Cotizador_cotizar` / v2 cotizaciones | no | med | **High** |
| 2 | **City + DANE-code lookup** (fill `codigoCiudad` correctly) | `coord ciudades [query]` | `list_ciudades` | SOAP `Cotizador_ciudades` (codigo,nombre,departamento) | no | high | **High** |
| 3 | **Label / rótulo PDF** (needed to actually ship) | `coord guia rotulo <numeroGuia>` | `guia_rotulo` | SOAP `Rotulos_generar` / v2 guia pdf | no | med | **High** |
| 4 | **Pickups / recogidas** (schedule + status + cancel) | `coord recogida programar\|estado\|anular` | `recogida_*` | SOAP `Recogidas_programar`/`_seguimiento` | yes (programar/anular) | med | Med |
| 5 | **Coverage / cobertura check** | `coord cobertura <ciudad>` | `cobertura` | SOAP `Cotizador_ciudadesDirectas` / v2 cobertura | no | low | Med |
| 6 | **Tracking event history** (richer than current consultar) | `coord guia seguimiento <n>` | `guia_seguimiento` | SOAP `Seguimiento_detallado` / v2 consultas-ms | no | med | Med |
| 7 | **List guides by date** | `coord guia list --from --to` | `guia_list` | v2 (codespar implies; verify) | no | low | Low |
| 8 | **Bulk create** | `coord guia create --json` already accepts arrays? → `coord guia bulk` | `guia_bulk` | v2 `guia/lote` (codespar implies; verify) | yes | low | Low |
| 9 | **Returns / devoluciones** | `coord guia devolucion` | `guia_devolucion` | v2 (codespar implies; verify) | yes | low | Low |
| 10 | **Service types / oficinas** | `coord servicios`, `coord oficinas` | `list_servicios`, `list_oficinas` | SOAP `Cotizador_tiemposEntrega`, v2 | no | low | Low |

## Phasing

- **Phase A — read-only enablers (do first).** Items 1, 2, 5: `ciudades`,
  `cotizar`, `cobertura`. These are non-mutating, high-value, and directly fix a
  known agent pain point (guessing `codigoCiudad`/price). Low risk: a wrong
  guess just returns data, never creates a billable artifact.
- **Phase B — fulfillment.** Item 3 (`rotulo` PDF) and item 6 (`seguimiento`).
  Label retrieval is required to actually ship; richer tracking complements
  `consultar`.
- **Phase C — pickups & batch.** Items 4, 7, 8, 9. These include mutations →
  must ship with `--dry-run` + (for MCP) a required `confirm:true`, exactly like
  `guia anular`.

## Open questions / blockers (be honest)

1. **Two auth models.** The guide REST API uses OAuth2 `client_credentials`
   (what `coord` already does). The SOAP API (Cotizador/Rotulos/Recogidas/
   Seguimiento) authenticates with `apikey` + `clave` **in the request body** —
   a different credential set. Before building Phase A from SOAP we must decide:
   add SOAP support (new `internal/soap` client + `COORD_APIKEY`/`COORD_CLAVE`
   env) **or** confirm the v2 REST gateway re-fronts these ops under the same
   Bearer token. Needs real credentials to verify either path.
2. **Unverified v2 paths.** Items 7–9 are implied only by the codespar alpha
   server (best-guess paths). Do **not** ship them until confirmed against the
   live API or the official portal spec — otherwise we'd repeat codespar's
   mistake. Mark any such command clearly and gate it behind a verified path.
3. **PDF/binary responses.** `rotulo` returns a PDF (or base64). The CLI should
   write it to a file (`--out label.pdf`) and the MCP tool should return a
   resource/link rather than dumping binary into the context window (PRA5).
4. **No silent caps.** If `cotizar`/`ciudades` paginate or cap results, `log` /
   document what was dropped — never imply full coverage when truncating.

## Effort estimate

Each Phase-A item is roughly a half-day once the auth question (#1) is settled:
api method + validator + command + schema entry + MCP tool + tests. The auth
decision is the gating task — resolve it first, ideally with sandbox
credentials, since it determines whether these ride the existing Bearer client
or need a parallel SOAP/apikey client.
