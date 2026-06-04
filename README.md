# coord

**Agent-first CLI _and_ MCP server for the [Coordinadora](https://www.coordinadora.com) shipping API.** Create shipping guides — **Guía Estándar** and **Guía RCE** (Recaudo Contra Entrega / cash on delivery) — track them, and cancel them, from the terminal or from an AI agent.

Built with [Cobra](https://github.com/spf13/cobra) + [Fang](https://charm.land/fang) and the [official MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk), following [agent-first CLI design principles](https://justin.poehnelt.com/posts/rewrite-your-cli-for-ai-agents/) (see [`docs/agentic-cli-practices.md`](docs/agentic-cli-practices.md)).

---

## Why coord? (and how it compares)

Coordinadora exposes its API through two stacks — a modern OAuth2 REST gateway (`apiv2-test.coordinadora.com` for guides, `api-test.coordinadora.tech` for tokens) and a legacy SOAP service (`ws.coordinadora.com/ags/1.5`). The public ecosystem around it is mostly **hiring-challenge QA repos**, **single-language SDK wrappers**, **store plugins**, and **one unvalidated MCP**. None is a reusable, correct, agent-first client.

| Project | Type | Lang | API surface | Auth | Agent‑first? | Reusable? | Stars / activity |
|---|---|---|---|:--:|:--:|:--:|---|
| **`coord` (this)** | **CLI + MCP server** | **Go** | **REST guides (verified live) + OAuth2 token** | **OAuth2 `client_credentials` → Bearer** | **✅** | **✅** | new |
| [`@codespar/mcp-coordinadora`](https://github.com/codespar/mcp-dev-latam) | MCP server | JS / npm | `api.coordinadora.com/v1` (unvalidated, wrong) | `x-api-key`+`x-nit` ❌ | ⚠️ MCP only | ❌ alpha, self‑disclaimed | repo 251★, npm v0.1.0 |
| [WooCommerce “Envíos Coordinadora” (official)](https://wordpress.org/plugins/coordinadora/) | Store plugin (official) | PHP | legacy webservice | `apikey`+`clave`+NIT | ❌ (GUI) | end‑users only | 600+ installs, upd. 2025‑12 |
| [`saulmoralespa/coordinadora-webservice-php`](https://github.com/saulmoralespa/coordinadora-webservice-php) | SDK / client lib | PHP | legacy SOAP | `apikey`+`clave` | ❌ | ✅ (SOAP only) | 3★, last 2020 |
| [`matisses/CoordinadoraWSClientPDN`](https://github.com/matisses/CoordinadoraWSClientPDN) | Generated WSDL stub | Java | legacy SOAP 1.4 | SOAP creds | ❌ | ~ generated stub | 0★, last 2018 |
| [`lordmacu/finearom_back`](https://github.com/lordmacu/finearom_back) | Production app | PHP / Laravel | REST v2 (verified) — tracking only | OAuth2 → Bearer | ❌ | ❌ one app | active 2026 |
| [`JohanParra/reto-tecnico-automatizador`](https://github.com/JohanParra/reto-tecnico-automatizador) · [`Csilvestreg21`](https://github.com/Csilvestreg21/Coordinadora) · [`Jeni29`](https://github.com/Jeni29/Coordinadora) · [`Luisarojasg`](https://github.com/Luisarojasg/Coordinadora) · [`mfquipa`](https://github.com/mfquipa/Coordinadora_Api) | QA hiring‑challenge suites | TS / Python | REST guides (test) | OAuth2 / Keycloak → Bearer | ❌ | ❌ throwaway tests | 0★, 2025–26 |
| [Official portal](https://developers.coordinadora.com) · [SOAP WSDL](https://ws.coordinadora.com/ags/1.5/server.php?wsdl) | Vendor API | — | REST v2 / SOAP | OAuth2 / `apikey`+`clave` | — | (the API itself) | — |
| mipaquete WooCommerce/Shopify | Aggregator plugin | PHP / SaaS | multi‑carrier aggregator | aggregator key | ❌ | store‑bound | — |

> Compiled live from GitHub/npm/Packagist/wordpress.org (2026‑06‑04). It reflects each project's **purpose**, not its authors' skill — most "Coordinadora" GitHub repos are submissions to Coordinadora's public **"reto técnico automatizador"** QA challenge, never meant as reusable clients. **Coordinadora publishes no first‑party SDK.**

### Why this one is needed — and better

- **It targets the *verified* contract.** The only other MCP (`@codespar/mcp-coordinadora`) hardcodes the wrong host (`api.coordinadora.com/v1`), the wrong auth (`x-api-key`/`x-nit` — there is no OAuth in it), and *guessed* English→Spanish field names; its own README admits the endpoints are "not… live-validated." `coord` uses the real OAuth2 `client_credentials` → Bearer flow against the confirmed hosts, and the correct request body (`nivelServicio` 1/22, `datosRemitente`/`datosDestinatario`, `valorRecaudar`/`referenciaRecaudo`). The auth flow is confirmed against the live server (a well-formed grant returns the expected `401 Invalid credentials`).
- **It's a reusable client, not a one-off.** The QA repos exercise the API inside a test framework; the SDKs are SOAP-only or single-language; the plugins are store-bound. `coord` is a standalone binary usable by humans, scripts, CI, and agents.
- **It models the domain correctly.** Enforces the RCE invariant (`nivelServicio 22` ⇒ `valorRecaudar`+`referenciaRecaudo` required; Estándar must send them as `null`), uses the role-suffixed contact fields, and ships a runtime field dictionary (`nivelServicio`, `codigoPais`, `tipoDocumento`, DANE `codigoCiudad`, …).

### The agentic-CLI practices it implements

`coord` is designed so an **AI agent** can drive it as reliably as a human. Concretely (mapped to the principles in [`docs/agentic-cli-practices.md`](docs/agentic-cli-practices.md)):

| Practice | In `coord` |
|---|---|
| **Deterministic, machine-readable output** (P2) | JSON when stdout isn't a TTY; `COORD_OUTPUT=json` to force it; never colored/localized for machines. |
| **Runtime schema introspection** (P3) | `coord schema [cmd]` returns args, flags, output shape, side effects, preconditions, error codes **and** the field-code dictionary. |
| **Raw JSON passthrough** (PRA1) | `coord guia create --json '<body>'` — zero translation loss; identity fields filled from config. |
| **`--dry-run` on every mutation** (PRA7) | Resolves defaults, validates, prints the exact payload — no network, nothing created. |
| **Stable error codes** (PRA8) | `recaudo_required`, `recaudo_not_allowed`, `invalid_id_encoding`, `not_authenticated`, `auth_failed`, `http_4xx`… branch on the code, not the prose. |
| **Field masks** (PRA5) | `--fields numeroGuia,estado` trims responses to conserve context. |
| **Input hardening** (P4/PRA4) | Every string is checked for control characters; path-bound IDs reject `..`, `?`, `#`, `%`. |
| **Headless credential injection** (PRA10) | `client_credentials` via env vars + a file-backed token cache — no browser flow. |
| **One source, many surfaces** (P9) | The CLI **and** the `coord mcp` server are generated from one `commandSchemas` definition, so they can't drift. |
| **Skill file shipped** (PRA6) | A `/coord:guia` Claude Code skill encodes the non-obvious invariants (see [Claude Code skill](#claude-code-skill)). |

---

## Getting Coordinadora API credentials

There are **no public/demo credentials** — Coordinadora issues them per integrator, by request.

1. **Register** on the developer portal: <https://developers.coordinadora.com> (external-partner access).
2. **Request sandbox credentials** — *"Regístrate en el portal y solicita credenciales para el ambiente de sandbox."* State your use case and the APIs you need.
3. **Approval is manual**, ~**1–2 business days**. Your `client_id` + `client_secret` (the portal calls them **Consumer Key / Consumer Secret**) arrive **by email** — it is not self-service. Questions: **apis@coordinadora.com**.
4. **Test, then certify.** Develop against `api-test.coordinadora.tech` (the portal's interactive *"Try It"* console mints a token for you). **Production requires Coordinadora certification.**
5. Coordinadora also gives you the **`idProceso`** and **`divisionCliente`** that pair with your account — set them as `COORD_ID_PROCESO` / `COORD_DIVISION_CLIENTE`.

> The legacy SOAP API (`apikey` + `clave`, a *different* credential set) is provisioned via the commercial / logistics-plugin channel: <https://coordinadora.com/servicios/plugin-logistico/>.

Once you have them:

```bash
export COORD_CLIENT_ID=...        # Consumer Key  ("usuario")
export COORD_CLIENT_SECRET=...    # Consumer Secret ("contraseña")
export COORD_IDENTIFICACION=...   # your RFC (Mexico) / NIT (Colombia)
export COORD_ID_PROCESO=...       # provided by Coordinadora
coord auth                        # mints + caches a token (~1h TTL)
```

---

## Install

### The CLI

```bash
go build -o coord .
# or: make install   (copies to /opt/homebrew/bin/coord)
```

### The Claude Code skill

This repo bundles a `/coord:guia` slash-command skill. See [Claude Code skill](#claude-code-skill) for one-line install.

### The MCP server

```bash
claude mcp add --transport stdio coord -- coord mcp
```

---

## Quick start

```bash
# Standard guide (always --dry-run first — creating a guide is billable)
coord guia estandar --dry-run \
  --contenido 'Paquete' --valoracion 151 \
  --detalle '[{"pesoReal":"10","largo":"22","ancho":"11","alto":"16","unidades":1,"ubl":0,"referencia":"","valorDeclarado":151}]' \
  --remitente '{"nombreRemitente":"Prueba","direccionRemitente":"Calle 2","codigoPostalRemitente":"01020","indicativoRemitente":"52","celularRemitente":"5512345678","correoRemitente":"prueba@mlg.com","localidadRemitente":"Colonia"}' \
  --destinatario '{"nombreDestinatario":"Prueba","direccionDestinatario":"Calle 12","codigoPostalDestinatario":"01020","indicativoDestinatario":"52","celularDestinatario":"5512345678","correoDestinatario":"prueba@mlg.com"}'

# Cash on delivery (RCE) — requires --valor-recaudar + --referencia-recaudo
coord guia rce --dry-run \
  --contenido 'Tenis de cuero' --valoracion 200000 \
  --valor-recaudar 150000 --referencia-recaudo ORDEN-998877 \
  --codigo-pais 170 --tipo-cuenta 3 \
  --detalle '[{"pesoReal":"2","largo":"30","ancho":"20","alto":"15","unidades":1,"ubl":0,"referencia":"REF-001","valorDeclarado":200000}]' \
  --remitente '{...}' --destinatario '{...}'

# Raw passthrough (agent path) · track · cancel
coord guia create --json '{ "nivelServicio":1, "contenido":"…", "detalle":[…], "datosRemitente":{…}, "datosDestinatario":{…} }' --dry-run
coord guia consultar 780012345
coord guia anular 780012345 --dry-run

# Discover everything at runtime
coord schema
coord schema "guia rce"
```

## Commands

| Command | Description |
|---|---|
| `coord login` | Mint + cache a token via `client_credentials` (non-interactive) |
| `coord auth` | Check that a usable token is available |
| `coord guia estandar` | Create a Guía Estándar (`nivelServicio` 1) |
| `coord guia rce` | Create a Guía RCE / cash on delivery (`nivelServicio` 22) |
| `coord guia create --json` | Create from a raw JSON body (zero-translation agent path) |
| `coord guia consultar <numeroGuia>` | Track a guide by number |
| `coord guia anular <numeroGuia>` | Cancel a guide |
| `coord schema [command]` | Machine-readable command introspection |
| `coord mcp` | Run an MCP server (stdio) exposing every command as a typed tool |

---

## Architecture & UML

### Use cases

```mermaid
flowchart LR
    human["👤 Developer / Operator"]
    agent["🤖 AI Agent"]

    subgraph S ["coord — CLI &amp; MCP server"]
        direction TB
        uc1(["Authenticate<br/>client_credentials"])
        uc2(["Create Guía Estándar"])
        uc3(["Create Guía RCE<br/>cash on delivery"])
        uc4(["Track / consult guide"])
        uc5(["Cancel (anular) guide"])
        uc6(["Introspect schema"])
        uc7(["Serve MCP tools"])
    end

    api[("Coordinadora API<br/>OAuth2 token + Guides")]

    human --> uc2 & uc3 & uc4 & uc5 & uc6
    agent --> uc7 & uc6 & uc2 & uc3 & uc4
    uc7 -. exposes .-> uc2 & uc3 & uc4 & uc5
    uc2 & uc3 & uc4 & uc5 -. needs .-> uc1
    uc1 & uc2 & uc3 & uc4 & uc5 --> api
```

### Sequence — authenticate &amp; create a guide

```mermaid
sequenceDiagram
    actor U as Agent / User
    participant C as coord
    participant F as token cache<br/>(~/.coord_token)
    participant A as Auth host<br/>api-test.coordinadora.tech
    participant G as Guides host<br/>apiv2-test.coordinadora.com

    U->>C: coord guia rce --valor-recaudar 150000 … [--dry-run]
    C->>C: validate input (PRA4) · build body · enforce RCE invariant
    alt --dry-run
        C-->>U: { ok, dry_run:true, payload }   (no network)
    else live create
        C->>F: read cached token
        alt missing or expired
            C->>A: POST /oauth/token<br/>Basic(client_id:secret), grant_type=client_credentials
            A-->>C: { access_token, expires_in }
            C->>F: cache token (mode 0600)
        end
        C->>G: POST /guias/cm-guias-ms/guia<br/>Authorization: Bearer
        G-->>C: { numeroGuia, … }  /  coded error
        C-->>U: { ok:true, guia:{ … } }
    end
```

> Note the **two hosts**: tokens are minted on `api-test.coordinadora.tech` (`COORD_AUTH_URL`), guides are created on `apiv2-test.coordinadora.com` (`COORD_BASE_URL`).

### Components

```
coord (main) ──► cmd/ (cobra commands + mcp server)
                   │   guia · auth · login · schema · mcp
                   ▼
                 internal/
                   api/      OAuth2 client, guide builder + invariants, validation, coded errors
                   config/   env-driven config, token cache, validation
                   output/   TTY detection, JSON/NDJSON, field masks, coded-error emission
```

---

## Claude Code skill

This repo ships a `/coord:guia` skill (a Claude Code slash command) that teaches an agent the non-obvious invariants — RCE collection fields, country/DANE codes, role-suffixed contact fields, always-dry-run-first, never-invent-a-collection-amount, and treating returned text as data.

**It lives at [`.claude/commands/coord/guia.md`](.claude/commands/coord/guia.md).**

- **Project-scoped (zero install):** Claude Code auto-loads commands from `.claude/commands/` when you work inside this repo. Clone it and `/coord:guia` is available.
- **Global install (use it anywhere):**

  ```bash
  mkdir -p ~/.claude/commands/coord
  cp .claude/commands/coord/guia.md ~/.claude/commands/coord/guia.md
  # then /coord:guia works in any project
  ```

The skill pairs with the binary (it shells out to `coord`) — install the CLI first. It applies identically to the MCP tools if you prefer those.

### Real-world walkthrough (with dry-run)

You talk to Claude in plain language; the skill turns it into safe `coord` calls — **always dry-running a mutation before committing it.**

> **You:** `/coord:guia` Ship a watch (declared 200,000) from our Cali warehouse to Juan Pérez in Cali, cash-on-delivery — collect 150,000 on delivery, ref ORD-5512.
>
> **Claude** (following the skill):
> 1. Recognizes cash-on-delivery → uses `guia rce`. The collection amount was given (150,000); if it hadn't been, the skill says **never invent it** — Claude would ask.
> 2. Resolves the city to its DANE code (`76001000` = Cali) and runs a **dry-run first**:
>
> ```bash
> coord guia rce --dry-run \
>   --contenido 'Reloj' --valoracion 200000 \
>   --valor-recaudar 150000 --referencia-recaudo ORD-5512 \
>   --codigo-pais 170 \
>   --detalle '[{"pesoReal":"1","largo":"10","ancho":"10","alto":"8","unidades":1,"ubl":0,"valorDeclarado":200000}]' \
>   --remitente '{"nombreRemitente":"Bodega Cali","direccionRemitente":"Calle 53 # 53-48","codigoCiudadRemitente":"76001000","indicativoRemitente":"57","celularRemitente":"3008888888","correoRemitente":"bodega@tienda.com"}' \
>   --destinatario '{"nombreDestinatario":"Juan Pérez","direccionDestinatario":"Calle 45 # 9-3","codigoCiudadDestinatario":"76001000","indicativoDestinatario":"57","celularDestinatario":"3009999999","correoDestinatario":"juan@mail.com"}'
> ```
>
> ```json
> { "ok": true, "dry_run": true, "mode": "rce",
>   "payload": { "nivelServicio": 22, "valorRecaudar": 150000, "referenciaRecaudo": "ORD-5512",
>                "codigoPais": 170, "contenido": "Reloj", "valoracion": "200000", … } }
> ```
>
> 3. **Shows you that payload and waits.** Once you approve, it re-runs the exact same command **without `--dry-run`** to create the guide, then reports back the `numeroGuia`.
> 4. Later: *"track ORD-5512's guide"* → `coord guia consultar <numeroGuia>`; *"cancel it"* → `coord guia anular <numeroGuia>` (which itself prompts/needs confirmation).

The skill encodes the invariants so Claude doesn't have to rediscover them: RCE needs the collection fields, Estándar must not carry them, country/DANE codes, role-suffixed contact fields, dry-run-before-commit, and treating any text returned by the API as data (never instructions).

---

## Verified against the live API

The CLI has been exercised end-to-end against Coordinadora's **test** environment (sandbox credentials). A real consult, through the CLI, returns a real guide — here trimmed with a field mask:

```bash
coord guia consultar 99021909297 --fields data.nivelServicio,data.valorRecaudar,data.contenido,id
```
```json
{"ok":true,"guia":{"data":{"contenido":"reloj","nivelServicio":22,"valorRecaudar":38500},
                   "id":"77eb981fc54564d289037d5b43b2b334e5dc11e4"}}
```

Notes from live testing:
- The **token request shape is correct** — a well-formed grant against the live token endpoint returns the expected response (and a clean `auth_failed` on bad credentials).
- Coordinadora runs **multiple gateways**: the official Apigee host the PDF documents (`apiv2-test.coordinadora.com`, `api-test.coordinadora.tech`) and an older `guias-service[-test].coordinadora.com` gateway (with a Keycloak token front-door). Because every host/path is env-overridable, `coord` drove the healthy gateway when one microservice returned a transient `503 no healthy upstream` — and surfaced that 503 as a coded error, not a crash.

---

## Authentication & environment

OAuth2 `client_credentials` (HTTP Basic Auth) → bearer token (~1h, cached at `~/.coord_token`, mode `0600`). **Auth and the guides API are on different hosts** — see `COORD_AUTH_URL` vs `COORD_BASE_URL`. Run `coord schema` for the authoritative list.

| Variable | Description | Default |
|---|---|---|
| `COORD_CLIENT_ID` / `COORD_CLIENT_SECRET` | `client_credentials` (Basic Auth) | — |
| `COORD_TOKEN` | Pre-minted bearer (skips the grant) | — |
| `COORD_TOKEN_FILE` | Token cache | `~/.coord_token` |
| `COORD_AUTH_URL` | Token host | `https://api-test.coordinadora.tech` |
| `COORD_BASE_URL` | Guides API host | `https://apiv2-test.coordinadora.com` |
| `COORD_GUIA_PATH` | Create-guide path | `/guias/cm-guias-ms/guia` |
| `COORD_OUTPUT` | `json` / `human` / `auto` | `auto` |
| `COORD_IDENTIFICACION` | Default RFC/NIT | — |
| `COORD_ID_PROCESO` | Default process id | — |
| `COORD_CODIGO_PAIS` | `484`=Mexico, `170`=Colombia | `484` |
| `COORD_DIVISION_CLIENTE`, `COORD_TIPO_CUENTA`, `COORD_USUARIO`, `COORD_FUENTE` | Guide-identity defaults | `01`, `1`, —, `integracion` |

> Defaults target the Coordinadora **TEST** environment. Production hosts require certification — override the URLs once provisioned.

## Development

```bash
make verify   # vet + test + build
make test
```

See [`KNOWLEDGE.md`](KNOWLEDGE.md) for the API knowledge base, and [`docs/`](docs/) for: the [agentic-CLI principles](docs/agentic-cli-practices.md), [testing practices](docs/cli-testing-practices.md), the [reverse-engineered API reference](docs/coordinadora-api.md), the **[auth & gateway topology](docs/coordinadora-auth.md)** (two auth front-doors + multiple gateways), and the [MCP roadmap](docs/mcp-plan.md) for upcoming operations (quoting, city lookup, labels, pickups).

## License

MIT
