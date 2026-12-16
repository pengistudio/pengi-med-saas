# El ambiente del SRI es de cada empresa y de cada comprobante, no del servidor

El ambiente (pruebas o producción) era global: `SRI_ENV` se leía al arrancar y valía para todas las empresas y todos los comprobantes. Una empresa nueva no podía probar mientras otras emitían en producción, y cambiar `SRI_ENV` rompía lo ya emitido: un comprobante con clave de acceso de pruebas (dígito 24 = 1) salía con `<ambiente>2</ambiente>` hacia el endpoint de producción, y su RIDE regenerado decía «PRODUCCIÓN».

Ahora el ambiente es un dato:

- **Empresa** (`tenants.sri_environment`, `test` | `prod`): el ambiente en que nacen sus comprobantes nuevos. Empieza en `SRI_ENV` (solo se lee para eso). El administrador de la clínica la pasa de pruebas a producción desde la configuración del SRI (`POST /tenants/sri/production`, permiso `PROMOTE_SRI_PRODUCTION`, solo del rol admin) cuando el servidor verifica un RUC válido, una firma cargada y vigente y al menos un comprobante autorizado en pruebas con su RUC actual (se lee de la clave de acceso); el backoffice puede moverla en ambos sentidos (`PUT /backoffice/companies/:id/sri-environment`). Volver a pruebas es solo del backoffice. Los dos caminos exigen escribir el RUC exacto de la empresa (`tenant_services.ConfirmProduction`); la configuración SRI que guarda la clínica (`PUT /tenants/sri/info`) no incluye el ambiente.
- **Comprobante** (`sri_environment` en facturas, notas de crédito y de débito): el de la empresa al crearlo, y no cambia. XML (`<ambiente>`), clave de acceso, endpoint de recepción y autorización, RIDE y XML autorizado leen el del comprobante; una vez que tiene clave, manda el dígito 24 de la clave (coinciden, porque la clave se genera desde él). Un borrador creado en pruebas sigue en pruebas aunque la empresa pase a producción: se elimina y se crea de nuevo.
- **Numeración**: un contador por empresa, tipo de comprobante, establecimiento, punto de emisión y ambiente (índice único `idx_invoice_counters_scope`), así que probar nunca consume secuenciales de producción.
- **Notas**: una nota se emite en el ambiente de su factura; si la empresa ya cambió de ambiente, se rechaza (`E-BILL-038`). El selector de facturas solo muestra las del ambiente actual.
- **Efectos**: los comprobantes de pruebas no tienen validez tributaria, así que no se envían por correo (ni al autorizarse ni a pedido, `E-BILL-039`) y no cuentan como facturado en los reportes. La caja no depende del ambiente: todo cobro válido suma en los totales y el cierre ciego, porque el dinero está en el cajón; por eso en los reportes «cobrado» incluye los cobros sobre facturas de pruebas aunque «facturado» no las incluya (y «por cobrar» solo mira facturas de producción). La web los marca con «PRUEBAS» y muestra el aviso de ambiente de pruebas mientras la empresa está en pruebas.
- **RUC Proveedor** (Anexo 26): se guarda en cada comprobante al firmarlo (`provider_ruc`), para que un RIDE regenerado diga lo mismo que el XML autorizado aunque `SRI_PROVIDER_RUC` cambie después. Los firmados antes de existir la columna (nulo) usan el valor actual.

La migración `DB20261215_3` marca como producción los comprobantes cuya clave lo dice, pasa a producción a las empresas que los tienen, da a esos alcances un contador de producción en el mismo número (ningún ambiente reutiliza un secuencial anterior a la separación) y crea el índice único. Producción no tenía comprobantes al aplicarse: todas las empresas empiezan en pruebas.

## Considered Options

- **Mantener `SRI_ENV` global y no cambiarlo con documentos vivos**: descartado; impide probar a una empresa nueva y depende de una disciplina operativa que ya falló en el diseño (RIDE y claves incoherentes tras un cambio).
- **Que solo el backoffice pase a la empresa a producción** (la decisión inicial): reemplazada el 2026-12-16. Obligaba a cada clínica a esperar a Pengi para empezar a facturar y no escalaba con el autoservicio. Ahora el administrador de la clínica lo hace solo, con condiciones que el servidor verifica (ver **Empresa**).
- **Que la clínica pase sola a producción sin condiciones**: descartado; un comprobante de producción emitido con firma o datos del emisor incorrectos tiene efecto tributario. Exigir un comprobante autorizado en pruebas demuestra que firma, RUC y XML funcionan de punta a punta antes del primero real.
- **Un solo contador para ambos ambientes**: descartado; el ensayo en pruebas consumiría la numeración real.
- **Excluir de la caja los cobros sobre facturas de pruebas** (o bloquearlos): descartado; el cierre ciego dejaría de cuadrar con el dinero real y una empresa en pruebas no podría usar la caja.

## Consequences

- `SRI_ENV=prod` hace que las empresas nuevas nazcan en producción. Para que toda empresa pase antes por pruebas, el servidor debe usar `SRI_ENV=test`.
- Pengi ya no revisa a mano cada paso a producción: el régimen tributario y las leyendas (RIMPE, agente de retención, contribuyente especial) quedan bajo responsabilidad de la clínica; el servidor solo verifica RUC, firma y un comprobante autorizado en pruebas. Es el costo de que la clínica empiece a facturar sin esperar a soporte. El cambio queda en el log de la API con la empresa y el usuario que lo hizo; si una clínica se equivocó, el backoffice la devuelve a pruebas.
- La clínica no puede volver a pruebas por su cuenta: alternar ambientes confunde qué comprobantes tienen validez tributaria. Volver es una decisión de soporte (backoffice).
- Mientras una empresa está en pruebas, su «facturado» en reportes es 0 aunque «cobrado» refleje lo recibido en caja.
- Un comprobante no cambia de ambiente: corregir uno emitido en el ambiente equivocado es anularlo en el SRI y emitir otro.
