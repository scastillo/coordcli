# Coordinadora API — Reverse-Engineered Reference

> Logistics/courier API for **Coordinadora Mercantil** (Colombia).
> Compiled from public artifacts: the Apigee gateway at `api*.coordinadora.tech`
> and the public WSDL at `https://ws.coordinadora.com/ags/1.5/server.php?wsdl`.
>
> **Status:** unauthenticated discovery only. Calling any business operation
> requires integrator credentials (`apikey` + `clave`) issued by Coordinadora.
> Get them via <https://coordinadora.com/servicios/plugin-logistico/>.

---

## 1. The two surfaces

Coordinadora exposes the **same business domain** through two stacks:

| Surface | Host(s) | Protocol | Auth | Notes |
|---|---|---|---|---|
| **Apigee REST gateway** | `api-test`, `api`, `api-dev`.`coordinadora.tech` | REST/JSON | OAuth2 bearer | Modern. Routes hidden behind OAuth; mapped via error-oracle. |
| **AGS SOAP webservice** | `ws.coordinadora.com/ags/1.5/server.php` | SOAP 1.1 (document/literal) | `apikey`+`clave` in body | Legacy but **fully self-documented via WSDL**. 27 operations. |

The SOAP WSDL is the authoritative contract — it has every field. The REST
gateway is the same operations re-fronted; its proxy basepaths
(`/cotizador`, `/recolecciones`, `/clientes`) line up 1:1 with the SOAP groups.

### Related / sibling services (not documented here)
- `cotizador.coordinadora.com` — web quoting UI.
- `sandbox.coordinadora.com/ags/1.4/server.php` — older sandbox of the same SOAP API.
- mipaquete.com — third-party aggregator that also fronts Coordinadora.
- Tracking aggregators (AfterShip, 17track, TrackingMore) wrap the tracking ops.

---

## 2. How it was discovered (methodology)

1. **Header/error fingerprint** — `curl -D` on `api-test.coordinadora.tech`
   returned `via: 1.1 google` + body `response 404 (backend NotFound), service
   rules for the path non-existent` → **Google Apigee / ESPv2 gateway**.
2. **404 error-oracle enumeration** — the gateway returns that exact stock-404
   for *unconfigured* paths, but a different response for *configured* ones:
   - configured + needs auth → `401 {"fault":{"faultstring":"Invalid access
     token","detail":{"errorcode":"oauth.v2.InvalidAccessToken"}}}` (Apigee).
   Diffing responses against the stock-404 baseline reveals real routes without
   any spec. Found: `/healthz`, `/oauth`, `/cotizador`, `/recolecciones`, `/clientes`.
3. **WSDL contract extraction** — the legacy SOAP endpoint publishes a full WSDL
   (`?wsdl`, 61 KB) → 27 operations with complete field-level request/response types.
4. **OSINT** — web search surfaced the official Shopify app, the WooCommerce
   plugin, and an open-source PHP client
   ([`saulmoralespa/coordinadora-webservice-php`](https://github.com/saulmoralespa/coordinadora-webservice-php)).

---

## 3. Authentication

**Every** SOAP operation carries two credential fields in its request body:

| Field | Meaning |
|---|---|
| `apikey` | Integrator API key issued by Coordinadora |
| `clave` | Secret/password paired with the key |

Plus billing identity on most write/quote ops:

| Field | Meaning |
|---|---|
| `nit` | Colombian tax ID of the account (NIT) |
| `div` | División / sub-account code |
| `cuenta` | Account/contract code |

On the **REST gateway** the same pair is exchanged at `POST /oauth` for an OAuth2
bearer token (`grant_type=client_credentials`), then sent as
`Authorization: Bearer <token>` to the proxies. (Exact `/oauth` field names need a
real credential to confirm — `client_id`/`client_secret` is the Apigee default.)

---

## 4. REST gateway (Apigee) — confirmed surface

Base: `https://api-test.coordinadora.tech` (swap host for `api` = prod, `api-dev`).

| Method | Path | Auth | Response (unauth) | Purpose |
|---|---|---|---|---|
| GET | `/healthz` | none | `200 alive` | gateway health |
| POST | `/oauth` | creds | `401 {"error":"Invalid credentials"}` | OAuth2 token |
| * | `/cotizador/*` | bearer | `401` Apigee fault | quoting (↔ `Cotizador_*`) |
| * | `/recolecciones/*` | bearer | `401` Apigee fault | pickups (↔ `Recogidas_*`) |
| * | `/clientes/*` | bearer | `401` Apigee fault | client/account mgmt |

> Sub-paths and HTTP methods under each proxy are **not** observable without a
> valid token (Apigee runs the OAuth policy before route-matching, so everything
> under a basepath returns the same 401). Use the SOAP field contracts below as
> the payload reference, or capture a live call from the Shopify app to see the
> exact REST JSON shapes.

---

## 5. SOAP AGS 1.5 — full operation reference

- **Endpoint:** `https://ws.coordinadora.com/ags/1.5/server.php`
- **Style:** `document` / `literal`, SOAP 1.1
- **Content-Type:** `text/xml; charset=utf-8`
- **SOAPAction:** `https://ws.coordinadora.com/ags/1.5/server.php#<OperationName>`
- **Envelope shape:** operation element wraps a single `<p>` param of the `*In` type.

27 operations in 7 groups. `apikey`/`clave` omitted from tables below (present on all).

### 5.1 Cotizador — quoting & geography

#### `Cotizador_cotizar` — domestic rate quote
**In:** `nit`, `div`, `cuenta`, `producto`, `origen`, `destino`, `valoracion`,
`nivel_servicio: int[]`, `detalle: Empaque[]`
where `Empaque = { ubl, alto, ancho, largo, peso, unidades }` (all string).
**Out:** `flete_total:int`, `flete_fijo:float`, `flete_variable:float`,
`peso_liquidado:float`, `otros_valores:float`, `producto:int`, `ubl:int`,
`volumen:float`, `peso_real:float`, `dias_entrega:int`.

#### `Cotizador_cotizarInter` — international rate quote
**In:** `nit`, `div`, `producto`, `ciudad_origen`, `pais_destino`,
`ciudad_destino`, `codigo_postal`, `valoracion`, `detalle: Empaque[]`.
**Out:** `peso`, `volumen`, `peso_liquidado`, `total_seguro`, `total_combustible`,
`total_area_extendida`, `recargo_sobredimension`, `tarifa`, `porcentaje_descuento`,
`total`, `trm`, `dias_entrega` (floats + `dias_entrega:int`).

#### `Cotizador_departamentos` — list departments *(no params)*
**Out:** array of `{ codigo, nombre, abreviado }`.

#### `Cotizador_ciudades` / `Cotizador_ciudadesDirectas` / `Cotizador_ciudadesReexpedicion` — city catalogs *(no params)*
**Out:** array of `{ codigo, nombre, abreviado, tipo_poblacion,
codigo_departamento, nombre_departamento, estado }`.
(`Directas` = cities with direct service; `Reexpedicion` = via reshipment.)

#### `Cotizador_tiemposEntrega` — delivery times by route
**In:** `origen`, `destino`.
**Out:** array of `{ origen, destino, terminal_origen, terminal_destino,
tipo_poblacion, producto, codigo_producto, dias:int }`.

#### `Cotizador_tiemposEntregaxProducto` — delivery times by route + product
**In:** `origen`, `destino`, `producto`. **Out:** same shape as above.

### 5.2 Recogidas — pickup scheduling & status

#### `Recogidas_programar` — schedule a pickup
**In:** `modalidad:int`, `fecha_recogida`, `ciudad_origen`, `ciudad_destino`,
`nombre_destinatario`, `nit_destinatario`, `direccion_destinatario`,
`telefono_destinatario`, `nombre_empresa`, `nombre_contacto`, `direccion`,
`telefono`, `producto:int`, `referencia`, `nivel_servicio`, `guia_inicial`,
`nit_cliente`, `div_cliente`, `persona_autoriza`, `telefono_autoriza`,
`tipo_notificacion`, `destino_notificacion`, `valor_declarado:float`,
`unidades:int`, `observaciones`, `estado:int`, `centro_costos`,
`cuenta_contable`, `datafono:bool`, `agente`, `contenido`, `equipo`,
`sub_equipo`, `nit_remite`.
**Out:** `{ id:int, mensaje }`.

#### `Recogidas_programarAlterna` — schedule pickup (alt)
Same as `programar` **plus** leading `observaciones_guia`. **Out:** `{ id, mensaje }`.

#### `Recogidas_seguimiento` — pickup status by id/ref
**In:** `id_recogida:int`, `nit_cliente`, `div_cliente`, `referencia`.
**Out:** `{ id_recogida, codigo_estado:int, descripcion_estado, referencia,
guias: string[], causal, codigo_causal:int }`.

#### `Recogidas_seguimientoExt` — extended pickup status
**In:** same as `seguimiento`. **Out:** adds `contacto`, `telefono`, `fecha`
to the `seguimiento` shape.

#### `Recogidas_seguimientoPorFecha` — pickups by date range
**In:** `fecha_inicial`, `fecha_final`. **Out:** array of the `seguimiento` shape.

#### `Recogidas_seguimientoFCDetalladoPorReferencia` — detailed by reference
**In:** `nit_cliente`, `div_cliente`, `referencia`.
**Out:** array of the *extended* (`seguimientoExt`) shape.

### 5.3 Rotulos — shipping labels

#### `Rotulos_generar` / `Rotulos_generarRd` — generate label PDF
**In:** `id_tipo_rotulo`, `detalles: { tipo, codigos: string[] }`.
**Out:** `{ pdf (base64), error:bool, mensaje }`.

#### `Rotulos_imprimirCm` — print label(s) by codes
**In:** `codigos: string[]`. **Out:** `{ pdf, error, mensaje }`.

#### `Rotulos_integracion` — label data by code
**In:** `codigo`.
**Out:** array of `{ etiqueta1d, etiqueta2d, nombre_nivel_servicio,
abreviado_cuenta, abreviado_producto, codigo_terminal_origen,
abreviado_terminal_origen, codigo_terminal_destino, abreviado_terminal_destino,
zona_reparto, subzona_reparto, referencia_detalle }`.

#### `Rotulos_previo` — pre-generate a label (full data in)
**In:** `cuenta:int`, `producto:int`, `unidades:int`, `peso:float`,
`nivel_servicio:int`, destinatario (`direccion_destinatario`, `ciudad_destino`,
`telefono_destinatario`, `nombre_destinatario`), remitente (`direccion_remitente`,
`ciudad_origen`, `telefono_remitente`, `nombre_remitente`), `codigo_remision`,
`numero_unidad:int`, `referencia`, `referencia_detalle`, `observaciones`,
`tipo_respuesta`, `id_rotulo:int`.
**Out:** the `integracion` field set **plus** `error`, `pdf`, `fecha_impresion`.

#### `Rotulos_previoRD` — pre-generate (RD variant)
Same **In** as `previo`. **Out:** wraps a `dataRd { ... }` object plus `pdfRd`
and the flat `previo` fields.

### 5.4 Seguimiento — shipment tracking

All four take the same **In**:
`codigo_remision`, `nit`, `div`, `referencia`, `imagen:int`, `anexo:int`.

#### `Seguimiento_simple` / `Seguimiento_simple_nuevo`
**Out:** `{ codigo_remision, estado: Detalle, novedad: Novedad, tiene_anexo:int,
imagen, anexos: {anexo}[], referencia, nombre_origen, nombre_destino,
producto:int, guias_vinculadas: GuiaVinc[], dias_promesa_servicio:int,
persona_recibe }`
where `Detalle = { codigo, descripcion, fecha, fecha_texto, hora, hora_ap }`,
`Novedad = { codigo, descripcion, fecha, hora }`,
`GuiaVinc = { codigo_remision, tipo_vinculo:int, producto:int, tipo_cuenta:int }`.

#### `Seguimiento_detallado` / `Seguimiento_detallado_nuevo`
**Out:** like `simple` but `estados: Detalle[]` and `novedades: Novedad[]`
(arrays — full history instead of latest only).

### 5.5 Guias / Recaudos / Informes

#### `Guias_reportarNovedad` — report a delivery exception
**In:** `codigo_remision`, `codigo_novedad:int`, `direccion`, `ciudad`,
`destinatario`, `fecha`, `autorizado`. **Out:** `{ error:bool, mensaje }`.

#### `Recaudos_consultar` — query COD collections (recaudo contra entrega)
**In:** `referencia`, `codigo_remision`.
**Out:** array of `{ id_corte:int, referencia, fechahora_recaudo, anulado:bool,
forma_pago:int, valor:float, numero_aprobacion:int }`.

#### `Informes_negocios` — business/shipments report
**In:** `nit`, `div`, `fecha_inicial`, `fecha_final`.
**Out:** array of ~50-field shipment records (`codigo_remision`, `nit_cliente`,
`ciudad_origen`, `destino`, `fecha_recogida`, `fecha_entrega`,
`nombre_destinatario`, `producto`, `peso`, `valoracion`, `estado`,
`dias_ofrecidos`, `dias_transcurridos`, `novedad`, `eficiencia`, `recaudo`,
`forma_pago`, `flete_total`, `factura`, `observaciones`, … — see WSDL for full list).

---

## 6. Calling the SOAP API (example)

```bash
curl -s https://ws.coordinadora.com/ags/1.5/server.php \
  -H 'Content-Type: text/xml; charset=utf-8' \
  -H 'SOAPAction: https://ws.coordinadora.com/ags/1.5/server.php#Cotizador_cotizar' \
  --data-binary @- <<'XML'
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"
               xmlns:ns="https://ws.coordinadora.com/ags/1.5/server.php">
  <soap:Body>
    <ns:Cotizador_cotizar>
      <p>
        <nit>NIT</nit><div>DIV</div><cuenta>CUENTA</cuenta>
        <producto>0</producto><origen>05001000</origen><destino>11001000</destino>
        <valoracion>50000</valoracion>
        <nivel_servicio><item>1</item></nivel_servicio>
        <detalle><item>
          <ubl>0</ubl><alto>10</alto><ancho>10</ancho><largo>10</largo>
          <peso>1</peso><unidades>1</unidades>
        </item></detalle>
        <apikey>APIKEY</apikey><clave>CLAVE</clave>
      </p>
    </ns:Cotizador_cotizar>
  </soap:Body>
</soap:Envelope>
XML
```

(`origen`/`destino` use Coordinadora city codes from `Cotizador_ciudades`.)

---

## 7. Postman collection

A ready collection is generated alongside this doc:
[`coordinadora-api.postman_collection.json`](./coordinadora-api.postman_collection.json)

- **8 folders:** `REST Gateway (Apigee)` + 7 SOAP groups (Cotizador, Guias,
  Informes, Recaudos, Recogidas, Rotulos, Seguimiento) = 27 SOAP requests, each
  with a pre-filled document/literal envelope and correct `SOAPAction`.
- **Collection variables:** `soap_endpoint`, `rest_base`, `apikey`, `clave`,
  `nit`, `div`, `cuenta`, `access_token`. Set `apikey`/`clave`/`nit`/`div` once
  and every request inherits them.

Import: Postman → Import → File → pick the JSON. Or `newman run` it in CI.

---

## 8. Field glossary (ES → EN)

| Spanish | English |
|---|---|
| cotizar / cotizador | quote / quoting |
| recogida / recolección | pickup / collection |
| guía | waybill / shipment |
| rótulo | label |
| seguimiento | tracking |
| novedad | delivery exception/incident |
| recaudo | cash-on-delivery collection |
| remisión / codigo_remision | consignment / tracking number |
| nivel_servicio | service level |
| producto | service product/type |
| valoración | declared value |
| flete | freight cost |
| terminal | hub/terminal |
| nit / div | tax ID / sub-account |

---

## 9. Next steps

1. **Get credentials** — register as a Coordinadora integrator
   (<https://coordinadora.com/servicios/plugin-logistico/>) to receive
   `apikey`/`clave` + the test `nit`/`div`.
2. **Confirm the REST shapes** — once you have a token, capture a real
   `/cotizador` and `/recolecciones` call (the Shopify app or WooCommerce plugin
   makes them) via mitmproxy/Burp to document the exact REST JSON.
3. **Generate a Go client** — the WSDL operations map cleanly to typed structs;
   mirror the existing `internal/api/*.go` style if integrating into this CLI.

> Sources: official WSDL (`ws.coordinadora.com/ags/1.5/server.php?wsdl`),
> Apigee gateway responses, Coordinadora ecommerce/plugin pages, Shopify app
> listing (`apps.shopify.com/coordinadora-1`), and the open-source PHP client.
