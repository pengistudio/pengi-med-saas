# Plan: que la facturación electrónica emita al 100% y sea fácil de usar

Origen: [investigación](../../research/2026-12-15-facturacion-electronica-sri.md) (hallazgos G1–G12, R1–R8, E1–E5, S1–S9; anexos con `path:line`).
Ejecución: por subagentes (CLAUDE.md). Un `engineer` genera, un `verifier` revisa con los mismos criterios, máx. 2 rondas por fase. Sin commits automáticos: cada fase deja cambios sin commitear en el worktree para revisión.

## Hechos que condicionan el plan

- **Producción (consulta de solo lectura, 2026-12-15): 0 facturas, 0 notas de crédito, 0 notas de débito.** El módulo nunca ha emitido de verdad. No hay datos que migrar ni documentos vivos que proteger, lo que abarata cambiar contadores, ambiente y estructura del XML. Pero también significa que **ningún comprobante real ha pasado nunca por el SRI desde este código**.
- 4 de 5 tenants no tienen `nombre comercial`: hoy emitirían XML inválido (G3).
- Validar el XML con los XSD oficiales encuentra errores que ningún test actual ve; esa prueba de contrato va primero y protege todo lo demás.

## Reglas de trabajo

- Worktree propio desde `origin/main`: `../pengi-sri-hardening`, rama `fix/sri-xsd-contract` (no se toca `chore/copy-usted`, que tiene trabajo sin commitear). Fases siguientes: ramas apiladas o PR por fase, a decidir al terminar cada una.
- Migraciones: archivos nuevos en `migrations/code-migrations/2026/`, registrados en `GlobalDBMap`, y reflejados en `database.Baseline` (nunca editar uno ya commiteado).
- Cada variable nueva: campo en `core/config.Config` + `.env.example` + `deploy/.env.prod.example` + `just check-env`.
- Strings de usuario: claves i18n en ambos JSON, español en «usted».
- Checks de cierre por fase: `go vet ./... && go build ./... && go test ./...` en `apps/api`; si toca web, `typecheck`, `test:run` y `just check` dentro de `pengi-web-dev`. Los largos van a `runner`.
- Nada se envía al SRI hasta la Fase 8, y ahí solo a `celcer` (pruebas).

## Fase 1: contrato XSD y arreglo de NC/ND (G1, G2, G3, G8, G9, S7)  ← primera

Agente: `engineer`. Alcance: `apps/api/features/billing/sri/**`, `sri/services/**`, CI.
1. Versionar los XSD oficiales (factura V1.1.0 y V2.1.0, NotaCredito V1.1.0, NotaDebito V1.0.0) en `sri/testdata/xsd/`, con el stub de `xmldsig` y un README con la URL y fecha de descarga.
2. Test de contrato en Go: genera factura (casos: IVA 0%, 15%, mixto, comprador tercero con `&`, sin nombre comercial, con y sin plazo), NC y ND, y valida con `xmllint --schema`; se salta con mensaje claro si falta `xmllint`. Agregar `libxml2-utils` al job de CI y al contenedor de tests (`just tests-api`).
3. Corregir hasta que pase: NC con structs propias (`infoNotaCredito` en el orden del XSD, `detalle` con `codigoInterno`/`codigoAdicional`, `totalImpuesto` sin `descuentoAdicional`/`tarifa`); ND sin `<moneda>` y con el orden correcto; `omitempty` en `nombreComercial`, `unidadTiempo` y demás opcionales; `reorderDetails` devuelve error si falta un producto; `totalConImpuestos` en orden determinista; eliminar `codigoAuxiliar` aleatorio.
Criterios: los 3 tipos validan contra XSD en todos los casos; XML idéntico entre dos ejecuciones (determinista); `go test ./...` verde; sin cambios fuera del alcance. Verificador: `verifier` + revisión manual del diff de las structs.

## Fase 2: importes y catálogo (G6, G7, G10, G11, G12, R8)

`engineer`. Cálculo en centavos enteros (precio, cantidad, descuento, base, IVA por grupo, total) con una sola función de redondeo; test de propiedad: `importeTotal = suma de bases + impuestos` en cientos de casos aleatorios (incluye 3 × 33.333). Catálogo: validar y derivar `tax_code`/`tax_percentage_code`/tarifa en el backend con la tabla 17; default **IVA 0%** para servicios; la UI deja de calcular tarifa por su cuenta. `formaPago` validada contra tabla 24; trim y tope de 300 en todo texto; fecha en `America/Guayaquil` explícita; `time/tzdata`.

## Fase 3: régimen y Anexo 26 (G4, G5)

Previo (humano): decidir el RUC proveedor y si Pengi debe registrarse (resolución 2718 / NAC-DGERCGC26-00000027).
`engineer`: ajustes del emisor con listas cerradas (RIMPE: dos leyendas; agente de retención: número ≤8 dígitos; sin `regimenMicroempresas`); `RUC Proveedor` en `infoAdicional` y en el RIDE, tomado de una variable de configuración (`SRI_PROVIDER_RUC`, con las reglas de env); no se envía si está vacía y se avisa en logs. Migración para normalizar valores existentes. Pasa por el test de contrato.

## Fase 4: emitir fácil (S1, S2, R2, H2, H3, H9)

`engineer` (backend + web, ramas de archivos disjuntos si se paraleliza):
- Permiso nuevo `SEND_SRI_DOCUMENT` separado de `MANAGE_SRI_SETTINGS`; contador, recepcionista y admin lo reciben; migración + baseline + `permission-data.go` + `constants.ts`; UI y rutas con el mismo permiso.
- Acción «Guardar y enviar» en factura, NC y ND; acción por fila para borradores; filtro «borradores».
- Establecimiento y punto de emisión desde la configuración del emisor (selector si hay varios); validación `\d{3}` en el backend.
- Checklist «listo para emitir» (firma vigente, RUC, dirección, establecimiento, ambiente) en el formulario, la lista y el panel.
- NC: cargar los ítems de la factura elegida, búsqueda de facturas en el servidor (no solo 100), acción «nota de crédito» en la fila; tope por lo facturado y NC previas (R7).
- Lista única genérica para NC/ND con polling; página de detalle del comprobante.

## Fase 5: ambiente por tenant (R1, A7)

`engineer`. Con producción vacía no hay datos que migrar. `Tenant.SriEnvironment` (default pruebas, solo admin/backoffice puede pasar a producción, con confirmación), ambiente persistido en cada documento, gateway/RIDE/Sweep leen el del documento, contadores separados por ambiente, documentos de pruebas fuera de reportes y correo al paciente, aviso visible «ambiente de pruebas» en la UI. Quitar `SRI_ENV` global o dejarlo solo como default de nuevos tenants. Migración + baseline + ADR corto.

## Fase 6: robustez (E1–E4, R3–R7, H1, H5–H7)

`engineer`. Mapa SRI → acción para el usuario (35, 39, 43/45, 52, 56, 63, 65, 69, 70) con i18n, y lectura correcta de arrays de mensajes; errores del signer con causa (contraseña vs P12 corrupto); selección de clave/certificado del P12 por `localKeyId`; índices únicos de contador y secuencial; límite de consumidor final re-verificado antes de firmar; validación de documento del paciente y RUC del emisor (validador compartido en `@pengi/shared`); no borrar facturas autorizadas o cobradas, y NC/anulación según plazo; sweeper para `pending` sin mensaje y reintento de `connection_error`; tope de 24 h para `validated`.

## Fase 7: pruebas y simplificación (E5, S3–S9)

`engineer` para tests; `worker` para limpieza. Test del camino feliz con gateway falso (crear → enviar → autorizado → RIDE/XML → correo → NC) en Go y un e2e de Playwright real (arreglar `invoices.spec.ts:81`); RIDE de factura unificado con el de notas; borrar código muerto listado (S6); extraer `taxInfo`/`groupTaxes`/`detail`/`nextSequential`; actualizar ADR 0001 a ficha v2.34.

## Fase 8: prueba real en `celcer` (pruebas del SRI) y salida

Autorizado por el usuario (2026-12-15). Requiere un P12 válido y un RUC de ensayo: **hoy no sé si existe; se pide al usuario**. Con ellos: tenant de ensayo, una factura IVA 0%, una con 15%, una a consumidor final, una NC y una ND; recolectar autorizaciones y rechazos reales, confirmar el comportamiento de reenvío tras NAT (ADR 0001), la leyenda «Negocio Popular» y el Anexo 26. Después: listar los pasos de salida a producción (ambiente por tenant ya existe) y deploy con las precauciones de memoria (tag de imágenes + `pg_dump`).

## Orden y dependencias

1 → 2 → 3 (3 espera la decisión del RUC proveedor) → 4 → 5 → 6 → 7 → 8. Las fases 4 y 6 pueden partirse en subtareas en paralelo con archivos disjuntos. La 5 va antes de la 8 para que el ensayo no consuma numeración real.

## Fuera de alcance (por ahora)

Retenciones, liquidación de compra, guía de remisión, reembolsos y lista única de comprobantes (el consultorio normalmente recibe retenciones, no las emite; ver pendientes de la investigación).
