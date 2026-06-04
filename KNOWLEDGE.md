# Coordinadora API — Knowledge Base

Last updated: 2026-06-04

The `coord` CLI creates Coordinadora shipping guides (**Guía Estándar** and
**Guía RCE / Recaudo Contra Entrega**). This file is the durable knowledge
behind it — endpoints, auth, the field dictionary, and the gotchas an agent
cannot infer. Source of truth for the request body is the official integration
PDF ("Documentación Técnica de Integración: API Coordinadora"); endpoint paths
were filled in from the official OpenAPI auth spec, live probes, and multiple
open-source integrations (see `docs/coordinadora-api.md`).

## Two API surfaces (don't confuse them)

| Surface | Host(s) | Protocol | Auth | What it does |
|---|---|---|---|---|
| **Apigee REST gateway** | `api-test.coordinadora.tech` (token) + `apiv2-test.coordinadora.com` (guides) | REST/JSON | OAuth2 Bearer | **Guide creation** — what this CLI uses (matches the PDF). |
| **AGS SOAP webservice** | `ws.coordinadora.com/ags/1.5/server.php` | SOAP 1.1 | `apikey`+`clave` in body | Legacy: cotización, ciudades, rótulos/labels, seguimiento, recogidas. See `docs/coordinadora-api.md` §5. |

The CLI targets the **REST** surface. The SOAP surface is documented for future
commands (e.g. `cotizar`, `rotulos`, `seguimiento`) but is a different API with
a different auth model.

## Architecture: TWO hosts in one environment ⚠️

The single most surprising fact: **auth and guides live on different hosts**.

- **Token** → `https://api-test.coordinadora.tech/oauth/token`  (the `.tech` Apigee gateway)
- **Guides** → `https://apiv2-test.coordinadora.com/guias/cm-guias-ms/guia`  (the `.com` microservice host)

Config keeps them separate: `COORD_AUTH_URL` and `COORD_BASE_URL`. Pointing
both at the same host is wrong and will 404/401.

## Authentication (OAuth2 client_credentials)

1. `POST {COORD_AUTH_URL}/oauth/token?grant_type=client_credentials`
   - **HTTP Basic Auth**: `ClientID:ClientSecret` (the `usuario`/`contraseña`
     issued by Coordinadora). Sent in the `Authorization: Basic` header — never logged.
   - Body: `grant_type=client_credentials` (urlencoded).
   - Returns standard OAuth2: `{access_token, token_type, expires_in}`.
   - **Token TTL ~1 hour.** The CLI caches it at `~/.coord_token` (mode 0600)
     and refreshes 30s before expiry.
2. All guide calls send `Authorization: Bearer <access_token>`.

Token resolution precedence (documented for agents):
`COORD_TOKEN` env → cached file → mint via `client_credentials`. The whole flow
is non-interactive — no browser — so it runs in CI and agent sandboxes (PRA10).

> ⚠️ There are **two auth front-doors** (Apigee Basic vs a Keycloak realm) and
> **more than one guides gateway**. `coord login` implements the Apigee/Basic
> flow (the PDF's); for the Keycloak flow, mint out-of-band and pass `COORD_TOKEN`.
> Full topology + verified curl recipes: [`docs/coordinadora-auth.md`](docs/coordinadora-auth.md).

## Endpoints (confirmed TEST)

| Op | Method + path (on `apiv2-test.coordinadora.com`) | CLI command | Confidence |
|---|---|---|---|
| Create guide | `POST /guias/cm-guias-ms/guia` | `guia estandar` / `guia rce` / `guia create` | High (4+ OSS repos + PDF body) |
| Consult/track | `GET /guias/cm-guias-consultas-ms/guia/{numeroGuia}` | `guia consultar` | High (2 repos) |
| Cancel | `POST /guias/cm-guias-ms/guia/{numeroGuia}/anular` | `guia anular` | Medium (1 repo) |

One path serves **both** guide types; the body's `nivelServicio` selects the
type (1 = Estándar, 22 = RCE). There is NOT a separate RCE URL.

Production hosts (`apiv2.coordinadora.com`, `api.coordinadora.tech`) were NOT
confirmed — production requires Coordinadora certification. All paths/hosts are
overridable via env so the CLI never hard-blocks on a stale value.

## Request body — field dictionary (from the PDF)

Top-level (Crear Guía Estándar / RCE):

| Field | Type | Meaning |
|---|---|---|
| `identificacion` | string | RFC (Mexico) / NIT (Colombia) of the contract holder |
| `idProceso` | int | Internal logistics process id (provided by Coordinadora) |
| `divisionCliente` | string | Division/branch code (provided by Coordinadora) |
| `codigoPais` | int | ISO-3166 numeric: **484 = Mexico**, **170 = Colombia** |
| `valoracion` | string | Total declared value (local currency) |
| `tipoCuenta` | int | Billing modality (1, or per contract e.g. 3) |
| `contenido` | string | Physical description of the goods |
| `nivelServicio` | int | **1 = Estándar, 22 = RCE** |
| `valorRecaudar` | int/null | RCE only: amount to collect on delivery |
| `referenciaRecaudo` | string/null | RCE only: collection reference |
| `detalle` | array | Packages (see below) |
| `datosRemitente` | object | Sender (role-suffixed field names) |
| `datosDestinatario` | object | Recipient (role-suffixed field names) |
| `tipoGuia` | int | Always **1** |
| `referenciaGuia` | string | Client-internal reference |
| `usuario` | string | Requesting user email |
| `fuente` | string | Origin system id (e.g. "envios", "integracion") |
| `observaciones` | string | Notes |
| `tipoProducto` | string | Cargo category: "0" or "4" |
| `quienPagaEnvio` | string | **1 = Remitente**, **2 = Destinatario**/third party |
| `tipoEnvioEspecial` | bool | Non-standard logistics handling |

`detalle[]` (one per package): `pesoReal` (kg, string), `largo`/`ancho`/`alto`
(cm, string), `unidades` (int), `ubl` (int, **0** per PDF; 0/1 seen in the wild),
`referencia` (string), `valorDeclarado` (int).

Contact blocks use **role-suffixed** field names — `nombreRemitente`,
`direccionDestinatario`, `celularRemitente`, etc. Common fields: `identificacion*`,
`tipoDocumento*` (**13 = Cédula**, 31 ≈ NIT/empresa seen), `nombre*`, `direccion*`,
`codigoCiudad*` (**DANE code — Colombia**, 8-digit e.g. `76001000` = Cali),
`codigoPostal*` (**Mexico**), `indicativo*` (country dial code, e.g. 52/57),
`celular*`, `correo*`, `localidad*` (**Colonia — Mexico only**), and the optional
address breakdown `tipoVia*`/`via*`/`numero*`/`descripcionTipoVia*`.

Real payloads also carry extras NOT in the PDF: `datosRecibe{}`, `documentos{}`,
`codigoRemision`, `codigoProducto`. The CLI forwards any extra keys verbatim
through the nested blocks / `--json`, so these work without code changes.

## Invariants the CLI enforces (so agents don't have to remember)

- **RCE (nivelServicio 22) requires** `valorRecaudar > 0` **and** `referenciaRecaudo`.
  → error code `recaudo_required`.
- **Non-RCE must NOT carry** `valorRecaudar`/`referenciaRecaudo`.
  → error code `recaudo_not_allowed`. (Estándar emits them as JSON `null`.)
- `detalle` must be a non-empty array; `datosRemitente`/`datosDestinatario` required.
  → error code `missing_required_field`.
- Every string is scanned for control characters (PRA4) → `invalid_control_chars`.
- `numeroGuia` in path-bound commands rejects `..`, `?`, `#`, `%`, control chars
  → `invalid_id_encoding`.

## Gotchas

1. **Typed-nil JSON trap.** A `*int64(nil)` stored in an `any` is NOT `== nil`.
   `BuildGuia` converts recaudo pointers to untyped values so Estándar emits
   real `null` and the RCE invariant check works. (Regression-tested.)
2. **Go rejects raw control bytes in JSON** before our sanitizer runs; the
   sanitizer's job is control chars that arrive via valid `\uXXXX` escapes.
3. **Token vs guide host** (see above) — the #1 misconfiguration.
4. `--dry-run` resolves config defaults + validates + prints the exact payload
   without creating anything (billable op). Always dry-run first.
5. `guia anular` refuses to run in JSON/non-interactive mode without `--yes`
   (no stdin deadlock — P1).

## Consumption surfaces (CLI + MCP)

Every command is exposed two ways from one definition (`commandSchemas` in
`cmd/schema.go`, the single source of truth — P9):

- **CLI**: `coord guia estandar|rce|create|consultar|anular`, `auth`, `login`, `schema`.
- **MCP**: `coord mcp` runs a stdio Model Context Protocol server with tools
  `guia_estandar`, `guia_rce`, `guia_create`, `guia_consultar`, `guia_anular`,
  `auth_status` (official `github.com/modelcontextprotocol/go-sdk` v1.6.x; input
  schemas auto-generated from Go structs). Same env-based auth, same coded
  errors, same dry-run/confirm gating. Adding a command updates both surfaces.

The public `@codespar/mcp-coordinadora` server is an **unverified alpha
scaffold** (wrong auth `x-api-key`/`x-nit`, wrong single host
`api.coordinadora.com/v1`, English field names) — do not depend on it; `coord
mcp` targets the real contract. See `docs/mcp-plan.md` for the roadmap to add
the operations neither surface covers yet (cotización, ciudades/DANE, rótulo
PDF, recogidas).

## Env vars

See `coord schema` for the authoritative list. Key ones:
`COORD_CLIENT_ID`, `COORD_CLIENT_SECRET`, `COORD_TOKEN`, `COORD_AUTH_URL`,
`COORD_BASE_URL`, `COORD_GUIA_PATH`, `COORD_OUTPUT`, and the guide-identity
defaults `COORD_IDENTIFICACION`, `COORD_ID_PROCESO`, `COORD_DIVISION_CLIENTE`,
`COORD_CODIGO_PAIS`, `COORD_TIPO_CUENTA`, `COORD_USUARIO`, `COORD_FUENTE`.

## References

- Official integration PDF (request body + auth) — the canonical spec.
- `docs/coordinadora-api.md` — reverse-engineered reference (both surfaces).
- `docs/agentic-cli-practices.md` — the design principles this CLI follows.
- Auth OpenAPI spec: developers.coordinadora.com → `autenticacion-externa.yaml`.
- OSS integrations that confirmed the guide endpoint: `Csilvestreg21/Coordinadora`,
  `Jeni29/Coordinadora`, `mfquipa/Coordinadora_Api`, `Luisarojasg/Coordinadora`.
