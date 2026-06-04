# Coordinadora auth & gateway topology (so we don't rediscover it)

Coordinadora's test environment has **two different auth front-doors** and **more than one guides gateway**. They are easy to confuse, and a token minted at one door is a plain Bearer JWT accepted by the guides backends. This file records what we verified on **2026-06-04** against the TEST environment.

> ⚠️ **No credentials are committed in this repo.** This documents the *mechanism*; credential values come from Coordinadora (see [Getting credentials](#getting-credentials)).

## TL;DR

| | Front-door A — Apigee (official / PDF) | Front-door B — Keycloak (QA challenge) |
|---|---|---|
| Token URL | `POST https://api-test.coordinadora.tech/oauth/token?grant_type=client_credentials` | `POST https://cmautenticacion-test.coordinadora.com/realms/test-auth/protocol/openid-connect/token` |
| Credential transport | **HTTP Basic** header = `base64(client_id:client_secret)` | **form body** params |
| Body | `grant_type=client_credentials` (urlencoded) | `grant_type=client_credentials&client_id=…&client_secret=…&scope=openid` |
| `Content-Type` | `application/x-www-form-urlencoded` | `application/x-www-form-urlencoded` |
| Returns | `{access_token, token_type:"Bearer", expires_in≈3599}` | `{access_token, token_type:"Bearer", expires_in:3600, scope:"openid email profile"}` |
| Documented by | the official integration PDF + `autenticacion-externa.yaml` | reverse-engineered from public *reto técnico* repos |

Both return a **Bearer JWT** that the guides hosts accept. `coord`'s built-in `login`/`auth` implements **Front-door A** (Basic). For **Front-door B**, mint the token out-of-band and pass it via `COORD_TOKEN` (see below) — or add a Keycloak mode later (see [Possible enhancement](#possible-enhancement)).

## Guides gateways (data hosts)

A Bearer token (from either door) is used against one of these. They expose **different paths** — set `COORD_BASE_URL` / `COORD_GUIA_PATH` / `COORD_CONSULTA_PATH` accordingly.

| Gateway (TEST) | Create | Consult/track | Notes |
|---|---|---|---|
| `apiv2-test.coordinadora.com` (Apigee microservices) | `POST /guias/cm-guias-ms/guia` | `GET /guias/cm-guias-consultas-ms/guia/{numeroGuia}` | **`coord` defaults.** PDF-documented. On 2026-06-04 the `cm-guias-consultas-ms` service returned `503 no healthy upstream` (transient). |
| `guias-service-test.coordinadora.com` (older gateway) | `POST /guias` | `GET /guias/{numeroGuia}` | Used by the QA-challenge repos. On 2026-06-04 a consult here returned **HTTP 200** with a real guide. |

Production equivalents (require certification, **not** verified here): `api.coordinadora.tech` (token), `apiv2.coordinadora.com` and `guias-service.coordinadora.com` (guides).

## Minting a token

### Front-door A — Apigee (what `coord login` does)

```bash
curl -s -X POST "https://api-test.coordinadora.tech/oauth/token?grant_type=client_credentials" \
  -H "Content-Type: application/x-www-form-urlencoded" \
  -u "$COORD_CLIENT_ID:$COORD_CLIENT_SECRET" \
  -d "grant_type=client_credentials"
```

With `coord`: `export COORD_CLIENT_ID=… COORD_CLIENT_SECRET=… && coord auth` (mints + caches at `~/.coord_token`).

### Front-door B — Keycloak (form body)

```bash
curl -s -X POST "https://cmautenticacion-test.coordinadora.com/realms/test-auth/protocol/openid-connect/token" \
  -H "Content-Type: application/x-www-form-urlencoded" \
  -d "grant_type=client_credentials&client_id=$CLIENT_ID&client_secret=$CLIENT_SECRET&scope=openid"
```

`coord`'s built-in grant does **not** speak this form (it uses Basic against door A). To drive `coord` with a Keycloak token, mint it and inject it:

```bash
TOK=$(curl -s -X POST "https://cmautenticacion-test.coordinadora.com/realms/test-auth/protocol/openid-connect/token" \
  -H "Content-Type: application/x-www-form-urlencoded" \
  -d "grant_type=client_credentials&client_id=$CLIENT_ID&client_secret=$CLIENT_SECRET&scope=openid" \
  | python3 -c 'import json,sys;print(json.load(sys.stdin)["access_token"])')

# Drive the CLI against the gateway that's healthy:
COORD_TOKEN="$TOK" \
COORD_BASE_URL="https://guias-service-test.coordinadora.com" \
COORD_CONSULTA_PATH="/guias" \
coord guia consultar 99021909297
```

This is exactly the flow that returned a real guide on 2026-06-04:
```json
{"ok":true,"guia":{"data":{"contenido":"reloj","nivelServicio":22,"valorRecaudar":38500, …},"id":"77eb981f…"}}
```

## Getting credentials

- **Official, per-integrator:** register at <https://developers.coordinadora.com>, request **sandbox** credentials (Consumer Key/Secret = `client_id`/`client_secret`). Manual approval, ~1–2 business days, emailed to you. Contact **apis@coordinadora.com**. Production needs certification. (Legacy SOAP `apikey`+`clave` come via <https://coordinadora.com/servicios/plugin-logistico/>.)
- **Shared *reto técnico* sandbox credential:** Coordinadora distributes a shared `client_id`/`client_secret` to candidates of its public QA challenge; it authenticates via **Front-door B (Keycloak)** and is committed in several public candidate repos (e.g. `PaulaVelandia21/coordinadora-rce-completo` → `src/utils/token.ts`, and `esteban9808/Coodinadora_pruebas`). Useful for experimentation against the TEST environment. **We deliberately do not copy the secret into this repo** — read it from the source repo and keep it in a local, git-ignored `.env`.

  Paired test body values seen with that credential: `idProceso=100001`, `divisionCliente=00`, `identificacion=890904713` (NIT), `codigoPais=170`, `usuario=prueba@coordinadora.com`, test guide number `99021909297`.

## Request vs response field shapes

The **request** body uses the PDF field names (`pesoReal`, `unidades`, `datosRemitente`, `idProceso`, `divisionCliente`, `codigoCiudadRemitente`, …). The **consult response** from `guias-service-test` is a *different, normalized* shape (`proceso`, `division`, `ciudadRemitente`, `detalle[].peso`, `detalle[].cantidad`, `ubl`, `terminalRemitente`, …) wrapped as `{data:{…}, id, isError, timestamp}`. This is normal (request and response schemas differ); `coord` forwards the response verbatim under `.guia`, so `--fields` paths are relative to that object (e.g. `data.nivelServicio`).

## Possible enhancement

Add `COORD_AUTH_MODE=keycloak` (+ `COORD_REALM`/`scope`) so `coord login` can mint via Front-door B directly (form body), instead of requiring an out-of-band `COORD_TOKEN`. Keep Basic (door A) as the default to match the official PDF. Tracked alongside the operation roadmap in [`mcp-plan.md`](mcp-plan.md).
