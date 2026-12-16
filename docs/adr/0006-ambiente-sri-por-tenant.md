# El ambiente del SRI es de cada empresa y de cada comprobante, no del servidor

El ambiente (pruebas o producción) era global: `SRI_ENV` se leía al arrancar y valía para todas las empresas y todos los comprobantes. Una empresa nueva no podía probar mientras otras emitían en producción, y cambiar `SRI_ENV` rompía lo ya emitido: un comprobante con clave de acceso de pruebas (dígito 24 = 1) salía con `<ambiente>2</ambiente>` hacia el endpoint de producción, y su RIDE regenerado decía «PRODUCCIÓN».

Ahora el ambiente es un dato:

- **Empresa** (`tenants.sri_environment`, `test` | `prod`): el ambiente en que nacen sus comprobantes nuevos. Empieza en `SRI_ENV` (solo se lee para eso) y solo el backoffice lo cambia (`PUT /backoffice/companies/:id/sri-environment`). Pasar a producción exige escribir el RUC exacto de la empresa; ningún permiso de la clínica, ni el de administrador, llega a ese endpoint, y la configuración SRI de la clínica no lo incluye.
- **Comprobante** (`sri_environment` en facturas, notas de crédito y de débito): el de la empresa al crearlo, y no cambia. XML (`<ambiente>`), clave de acceso, endpoint de recepción y autorización, RIDE y XML autorizado leen el del comprobante; una vez que tiene clave, manda el dígito 24 de la clave (coinciden, porque la clave se genera desde él). Un borrador creado en pruebas sigue en pruebas aunque la empresa pase a producción: se elimina y se crea de nuevo.
- **Numeración**: un contador por empresa, tipo de comprobante, establecimiento, punto de emisión y ambiente (índice único `idx_invoice_counters_scope`), así que probar nunca consume secuenciales de producción.
- **Notas**: una nota se emite en el ambiente de su factura; si la empresa ya cambió de ambiente, se rechaza (`E-BILL-038`). El selector de facturas solo muestra las del ambiente actual.
- **Efectos**: los comprobantes de pruebas no tienen validez tributaria, así que no se envían por correo (ni al autorizarse ni a pedido, `E-BILL-039`) y no cuentan como facturado en los reportes. La caja no depende del ambiente: todo cobro válido suma en los totales y el cierre ciego, porque el dinero está en el cajón; por eso en los reportes «cobrado» incluye los cobros sobre facturas de pruebas aunque «facturado» no las incluya (y «por cobrar» solo mira facturas de producción). La web los marca con «PRUEBAS» y muestra el aviso de ambiente de pruebas mientras la empresa está en pruebas.
- **RUC Proveedor** (Anexo 26): se guarda en cada comprobante al firmarlo (`provider_ruc`), para que un RIDE regenerado diga lo mismo que el XML autorizado aunque `SRI_PROVIDER_RUC` cambie después. Los firmados antes de existir la columna (nulo) usan el valor actual.

La migración `DB20261215_3` marca como producción los comprobantes cuya clave lo dice, pasa a producción a las empresas que los tienen, da a esos alcances un contador de producción en el mismo número (ningún ambiente reutiliza un secuencial anterior a la separación) y crea el índice único. Producción no tenía comprobantes al aplicarse: todas las empresas empiezan en pruebas.

## Considered Options

- **Mantener `SRI_ENV` global y no cambiarlo con documentos vivos**: descartado; impide probar a una empresa nueva y depende de una disciplina operativa que ya falló en el diseño (RIDE y claves incoherentes tras un cambio).
- **Que la clínica pase sola a producción con un permiso**: descartado; pasar a producción tiene efecto tributario y debe verificarlo Pengi (firma, RUC, régimen) antes de que el primer comprobante real salga.
- **Un solo contador para ambos ambientes**: descartado; el ensayo en pruebas consumiría la numeración real.
- **Excluir de la caja los cobros sobre facturas de pruebas** (o bloquearlos): descartado; el cierre ciego dejaría de cuadrar con el dinero real y una empresa en pruebas no podría usar la caja.

## Consequences

- `SRI_ENV=prod` hace que las empresas nuevas nazcan en producción. Para que solo el backoffice decida el paso a producción, el servidor debe usar `SRI_ENV=test`.
- Mientras una empresa está en pruebas, su «facturado» en reportes es 0 aunque «cobrado» refleje lo recibido en caja.
- Un comprobante no cambia de ambiente: corregir uno emitido en el ambiente equivocado es anularlo en el SRI y emitir otro.
