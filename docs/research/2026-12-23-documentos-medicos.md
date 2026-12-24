# Documentos que genera Gentoo: normativa, práctica y brechas

Fecha: 2026-12-23. Alcance: los 12 documentos del catálogo (`apps/api/routes/documents.go`), con foco en los cuatro clínicos. Punto de partida: foto de una receta electrónica real de un consultorio de Samborondón (sin datos personales aquí).

Etiquetas: **[N]** norma leída directamente · **[O]** guía oficial leída · **[S]** fuente secundaria o solo vista en resultados de búsqueda · **[I]** inferencia propia.

## 1. Conclusión

1. **La receta es lo urgente.** Tiene contenido mínimo obligatorio (AM 00031-2020 y Resolución ACESS-2023-0030) y a la nuestra le faltan 8 datos. Si falta alguno, la norma impide a la farmacia dispensar (AM 31, Art. 10).
2. **La receta tiene además 5 errores de datos** que no dependen de la norma (§3.2). El más delicado: en modo estructurado, las indicaciones salen sin el nombre del medicamento.
3. **El certificado no cubre lo que pide el IESS** para validar reposos: faltan días en letras, datos del establecimiento, especialidad y cédula del médico, y datos laborales.
4. **La orden de exámenes y el informe están bien de estructura**; les faltan membrete completo y algunos campos.
5. Los cuatro clínicos comparten carencias: sin logo, dirección, teléfono ni especialidad. Un membrete común resuelve buena parte.

## 2. Inventario

| Documento | Papel | Norma o referencia | Estado |
|---|---|---|---|
| Receta | A5 horizontal, 2 columnas | AM 00031-2020 + AM 00052-2022 + ACESS-2023-0030 | **Incompleta y con errores** |
| Certificado médico | A4 | Requisitos del IESS | **Incompleto** |
| Orden de exámenes | A4 | Form. 010A y 012A/2021 (AM 00115-2021) | Casi completa |
| Informe médico | A4 | Sin formato único; lo define quien lo pide | Correcto, mejorable |
| RIDE factura, NC y ND | A4 | Ficha técnica SRI | Ver `2026-12-15-facturacion-electronica-sri.md`; no se repitió |
| Cierre de caja y 4 reportes | A4 | Internos, sin norma | No evaluados |

## 3. Receta médica

### 3.1 Contenido obligatorio frente a Gentoo

Base: ACESS-2023-0030, Art. 5 [N], que amplía el Art. 6 del AM 00031-2020 [N]. Aplica a establecimientos públicos y privados; el formato es de libre elección (Art. 10).

| Dato exigido | Foto | Gentoo hoy |
|---|---|---|
| Numeración secuencial | Sí | **Parcial**: imprime el ID interno de la consulta, compartido entre clínicas; no es secuencial por consultorio |
| Ciudad y fecha DD/MM/AAAA | Sí | **Falta la ciudad** |
| Establecimiento o prescriptor | Sí | Sí |
| Vigencia de la receta | No se ve | **Falta** |
| Nombres completos del paciente | Sí | Sí |
| Edad (años y meses en menores de 5) | Sí | **Parcial**: solo años; un bebé sale «0 años» |
| Diagnóstico CIE | Sí | **Parcial**: ver §3.2 |
| Antecedentes de alergias | No se ve | **Falta**, aunque el dato existe en paciente y consulta |
| DCI sin siglas | Sí | Texto libre, sin control |
| Forma farmacéutica | Solo en indicaciones | **Falta** como campo |
| Concentración | Sí | Texto libre dentro del nombre |
| Vía de administración | No se ve | **Falta** |
| Cantidad en números y letras | Sí: «30 (Treinta)» | **Falta** |
| Dosis, frecuencia y duración | Sí | Sí (campos en modo estructurado) |
| Prescriptor y n.º de registro | Sí | Sí, si el médico lo llenó |
| Firma física o electrónica, y sello | Imagen de rúbrica | Firma electrónica con QR; sin sello |
| Signos de alarma | Sí | **Falta** |
| Recomendaciones no farmacológicas | Sí | Parcial: solo si se escriben en indicaciones |
| Teléfono permanente del prescriptor | Sí | **Falta** (§3.2) |

Los 8 que faltan del todo: ciudad, vigencia, alergias, forma farmacéutica, vía, cantidad, signos de alarma y teléfono del prescriptor.

La foto es una buena referencia de diseño, pero **no conviene copiarla como modelo de cumplimiento**: no muestra vigencia, alergias ni vía. Su firma parece una rúbrica escaneada, y la resolución dice «no se aceptarán rúbricas o trazos por firma». Desde una foto impresa no se puede saber si el PDF original estaba firmado electrónicamente.

### 3.2 Errores en el código actual

> Los puntos 1 a 4 se corrigieron el 2026-12-23; el 5 (numeración) queda para la entrega 3. Las líneas citadas son las previas al arreglo.

En `apps/api/features/clinical/handlers/download-record-handler.go`, salvo el primero:

1. **Indicaciones sin medicamento.** En modo estructurado, el formulario guarda en `content` solo los nombres y en `indications` solo dosis, frecuencia, duración y notas (`apps/web/src/sections/forms/clinical/medical-record-create-form.tsx:343-346`). La columna del paciente dice «1 tableta — cada 8 horas» sin decir de qué. Con varios medicamentos se pueden confundir. La norma exige que el nombre vaya primero (Art. 5.e).
2. **El teléfono del pie es el del paciente** (`:123`), impreso como si fuera el del consultorio.
3. **La dirección siempre dice «Ecuador»** (`:144`). El comentario afirma que no existe el dato, pero `Tenant.Address` existe (dirección matriz).
4. **El diagnóstico sale de la ficha del paciente** (`:118`), no de los CIE-10 de la consulta. Puede ser antiguo, no tener código o quedar como línea en blanco.
5. **El número es `record.ID`** (`:138`), no un correlativo de recetas.

### 3.3 Reglas de uso

- **Vigencia máxima** (Arts. 18-19 [N]): 3 días en consulta externa, 1 en emergencia u hospitalización; antimicrobianos, 3 días. Los tratamientos largos admiten dispensación parcial (Art. 55).
- **Archivo**: 5 años (Art. 15 [N]). Hoy solo se guarda el PDF de las recetas firmadas; las demás se regeneran en cada descarga.
- **Entrega de indicaciones** al paciente por un medio idóneo y verificable (Art. 16 [N]). El portal del paciente puede cubrirlo [I].
- **Indicaciones desprendibles**: ya son opcionales (AM 00052-2022, Art. 5 [N]). No estamos obligados a las dos columnas en A5.
- **Estupefacientes y psicotrópicos**: van en receta especial, en blocks que se adquieren a ACESS (AM 31, Art. 4.b; ACESS-2022-0046 [N]). La receta de Gentoo **no sirve** para ellos y hoy no se avisa.
- **QR**: no aparece como requisito en la lista del Art. 5. El nuestro viene de la firma electrónica.

## 4. Certificado médico

Base: trámite de validación del IESS en gob.ec, actualizado el 2025-12-22 [O].

| Dato que pide el IESS | Gentoo hoy |
|---|---|
| Lugar y fecha de emisión | **Falta el lugar** |
| Establecimiento: nombre, dirección, teléfonos, correo | **Solo el nombre** |
| Paciente: nombres y cédula | Sí |
| Dirección del paciente, empresa, puesto de trabajo | **Falta** |
| Número de historia clínica | **Falta** |
| Diagnóstico y código CIE-10 | **Texto libre**: nada obliga a incluir el código |
| Presenta síntomas (sí/no) y descripción de la enfermedad | **Falta**; se puede escribir en observaciones |
| Total de días, en número y letras | **Solo número**: «3 día(s)» |
| Desde y hasta, en número y letras | **Solo número** |
| Médico: nombre, especialidad, cédula | **Solo nombre** y registro |
| Firma | Sí, electrónica |

- La validación en línea cubre de 1 a 30 días de reposo y se hace hasta 8 días después de terminado.
- El trámite en línea exige **firma electrónica** del médico: un punto fuerte de Gentoo para la venta.
- Varias fuentes piden hoja membretada y sello [S].
- Conviene distinguir **reposo** de **asistencia** (constancia de haber acudido, sin diagnóstico por privacidad) [I]. El *Certificado Único de Salud* del MSP es otro documento (AM 0000010) [S], fuera de alcance.

## 5. Orden de exámenes

Referencia: bloques de los formularios 010A y 012A/2021, según `2026-10-02-funciones-clinicas.md`; no se volvieron a leer.

- **Ya tiene:** número propio (ORD-000123), prioridad, CIE-10, exámenes agrupados, indicaciones y firma.
- **Falta en general:** sexo del paciente (existe en `Patient.Gender` y suele importar en valores de referencia [I]) y membrete.
- **Falta en imagen:** motivo de la solicitud y resumen clínico (012A).
- **Falta en laboratorio:** tratamiento actual y fecha y hora de la muestra (010A).
- **Idea:** separar laboratorio e imagen en hojas distintas, porque el paciente suele ir a dos lugares [I].

## 6. Informe médico

No encontré un formato único obligatorio para consultorios privados. Referencias:

- **MSP, Anexo 2** (calificador, especialista o tratante) [O]: lugar y fecha; diagnósticos CIE-10 de cuatro dígitos; cuadro clínico; tratamientos con fecha de inicio (farmacológico, rehabilitación, quirúrgico); secuelas; médico con cédula, especialidad, sello y código.
- **Aseguradoras** (Bupa, Humana) [S]: informe detallado con la participación del médico tratante, estudios de respaldo, y firma y sello.

El nuestro es un **volcado cronológico de consultas**. Sirve para trasladar la historia, pero un seguro o un colega busca primero un resumen. Falta:

- título «Informe médico», número, destinatario y motivo;
- resumen inicial: diagnósticos, estado actual, tratamiento y conclusión;
- resultados de exámenes relevantes;
- especialidad y cédula del médico, y membrete.

Las siglas APP, APF y APQX deberían escribirse completas: las lee gente de fuera [I].

## 7. Diseño: qué tomar de la foto

- Membrete con logo a la izquierda; tipo de documento, número y fecha a la derecha.
- Dos bloques: establecimiento y paciente.
- Medicamentos **en tabla**, una fila por medicamento.
- Blanco y negro con líneas finas: se imprime y fotocopia bien. La nuestra gasta tinta en bandas celestes y repite los datos del paciente.
- Bloque final con los datos del prescriptor.

Hoy la receta usa celeste y Arial, y los otros tres, negro y serif: no parecen de la misma clínica. Propuesta: un membrete y un pie comunes para los cuatro.

## 8. Plan propuesto

| # | Entrega | Incluye | Tamaño |
|---|---|---|---|
| 1 | **Corregir los errores de la receta** | §3.2: medicamento en indicaciones, teléfono, dirección y diagnóstico de la consulta | S |
| 2 | **Membrete común** | Logo, dirección, ciudad, teléfono, correo, especialidad y cédula del médico, en los 4 documentos | M |
| 3 | **Receta conforme a ACESS** | Correlativo por clínica, forma, vía, cantidad con letras automáticas, alergias, signos de alarma, vigencia, edad con meses, tabla | L |
| 4 | **Certificado para el IESS** | Letras automáticas, CIE-10 del catálogo, empresa y puesto, tipo reposo o asistencia | M |
| 5 | **Informe con resumen** y ajustes de la orden | §5 y §6 | M |

A tener en cuenta:

- Las clínicas con **plantilla propia** no reciben los cambios de diseño. Los campos nuevos deben sumarse sin quitar los actuales.
- Los documentos ya firmados no cambian.
- La ciudad, el teléfono y el correo del consultorio no están en `Tenant`: hay que agregarlos.
- El modo de receta en texto libre no puede garantizar los campos obligatorios. Hay que decidir si se elimina, se avisa o se deja.
- Propuesta: **avisar** de los datos faltantes antes de firmar, sin bloquear [I].

## 9. Límites de esta investigación

- **No leí el instructivo del IESS** (V3): el sitio no respondió. Un documento de febrero de 2026 en Studocu mencionaría reglas nuevas; tampoco pude abrirlo.
- **Vigencia:** ACESS-2023-0030 figura en la página de normativa de ACESS y no encontré reforma posterior, pero no revisé el Registro Oficial. Conviene confirmarlo con un abogado o con ACESS.
- El AM 00031-2020 lo leí en la transcripción de una revista médica (el PDF oficial está escaneado). De la reforma AM 00052-2022 leí los artículos 3 a 11, no el 1 ni el 2.
- La única receta real analizada es la de la foto. Faltan ejemplos reales de certificados, informes y órdenes: **pedirlos a dos o tres médicos** daría la mejor referencia de uso.
- Comparé receta, certificado e informe renderizados con datos de ejemplo. No probé recetas con muchos medicamentos; al ser una hoja de alto fijo, podrían encimarse con la firma.

## Fuentes

- [ACESS-2023-0030, norma técnica de la receta](http://www.acess.gob.ec/wp-content/uploads/2023/11/Resolucion-No.-ACESS-2023-0030.pdf) (Arts. 5-19, pp. 9-11)
- [AM 00031-2020, transcripción](https://www.noticieromedico.com/post/reglamento-para-establecer-el-contenido-y-requisitos-de-la-receta-medica) · [PDF oficial](http://www.acess.gob.ec/wp-content/uploads/2022/Documentos/ACUERDOS_MINISTERIALES/AC_00031_2020-JUL-07-receta.pdf) (RO 251, 22-jul-2020)
- [AM 00052-2022, reforma](http://www.acess.gob.ec/wp-content/uploads/2022/Documentos/ACUERDOS_MINISTERIALES/AC-00052-2022%20MAR%2024%20reforma%20receta.pdf)
- [ACESS-2022-0046, recetas especiales](http://www.acess.gob.ec/wp-content/uploads/2022/10/RESOLUCION-ACESS-2022-0046-NORMATIVA-TECNICA-RECETAS.pdf)
- [Página de normativa de ACESS](http://www.acess.gob.ec/normativa/)
- [IESS, validación de certificados médicos](https://www.gob.ec/iess/tramites/solicitud-validacion-certificados-medicos-afiliados-relacion-dependencia)
- [Trámites Básicos, validación IESS](https://www.tramitesbasicos.com/validacion-certificados-medicos-iess/) (tercero, abr. 2025)
- [MSP, Anexo 2 Informe médico](https://www.salud.gob.ec/wp-content/uploads/2022/02/Anexo2_Informe_medico-ACT.doc)
- [Bupa Ecuador, checklist de reembolsos](https://contenidos.bupasalud.com/ultimate/wp-content/uploads/2017/07/Ecuador%20Checklist%20-%20Reembolsos%20-%20territorio%20nacional.pdf) · [Humana/PUCE, formulario](https://www.puce.edu.ec/intranet/documentos/seguro/seguro-salud_humana-renacer-puce_formulario-reclamacion_2023-11.pdf) (vistos solo en resultados de búsqueda)
- [MSP, Certificado Único de Salud](https://salud.gob.ec/wp-content/uploads/2019/04/CERTIFICADO-UNICO-DE-SALUD_Acuerdo_ministerial10_RO674.pdf) (solo en resultados de búsqueda)
