# XSD oficiales del SRI (esquema offline)

Descargados de https://www.sri.gob.ec/web/intersri/facturacion-electronica el 2026-12-15
(paquetes «XML y XSD Factura», «Nota de Crédito», «Nota de Débito», publicados febrero 2022).

- `factura_V1.1.0.xsd`, `factura_V2.1.0.xsd`, `NotaCredito_V1.1.0.xsd`, `NotaDebito_V1.0.0.xsd`: sin modificar.
- `xmldsig-core-schema.xsd`: **stub propio** (el SRI importa este archivo pero no lo incluye). Acepta cualquier contenido en `ds:Signature`; no valida la firma, solo evita que el esquema deje de compilar.

El esquema publicado puede ir por detrás del que usa el SRI (p. ej. la ficha v2.34 admite la leyenda
«CONTRIBUYENTE NEGOCIO POPULAR - RÉGIMEN RIMPE», que estos XSD no). Ante una discrepancia manda la prueba en `celcer`.

Excepción conocida: `contribuyenteRimpe` = «CONTRIBUYENTE NEGOCIO POPULAR - RÉGIMEN RIMPE». El código la emite porque la
ficha v2.34 (Anexo 22) la admite, pero el patrón de estos XSD solo acepta «CONTRIBUYENTE RÉGIMEN RIMPE».
`TestContract_NegocioPopularOnlyDiffersFromXSDInTheLegend` lo fija: exige que el único error de validación sea en
`contribuyenteRimpe` y que el mismo XML con la otra leyenda valide completo. Si el SRI publica un XSD que la acepte,
ese test falla a propósito: reemplace estos archivos y valide el caso como los demás. Pendiente de confirmar en `celcer` (Fase 8).

`regimenMicroempresas` no existe en ninguno de estos XSD (ni en V1.0.0/2.0.0) y nunca se emite.

Los usa `sri/services/xsd_contract_test.go` (`xmllint --schema`): se salta si no hay `xmllint`, y falla con `REQUIRE_XMLLINT=1` (CI). La factura declara `version="1.1.0"`, así que el esquema que manda es `factura_V1.1.0.xsd`; `factura_V2.1.0.xsd` se valida como control adicional.
