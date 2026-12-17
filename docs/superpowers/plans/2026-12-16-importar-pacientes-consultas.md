# Importar pacientes y consultas (Fase 1, sin IA)

## Objetivo
Que una clínica traiga desde Excel o CSV sus pacientes y sus consultas pasadas.

**Fuera de alcance:** citas, recetas como `Prescription`, adjuntos, facturas.
**Después:** IA para sugerir columnas y limpiar datos (Fase 2); asistente dentro de la app. MCP solo si un cliente lo pide.

## Flujo
Dos importaciones con el mismo motor: primero **pacientes**, luego **consultas** (se enlazan por documento con cualquier paciente del consultorio).

1. Descargar plantilla (opcional) y subir `.xlsx` o `.csv`.
2. Emparejar columnas (sugeridas por sinónimos; el usuario corrige).
3. Vista previa: filas válidas, con error y duplicadas. No guarda nada.
4. Confirmar en una sola transacción.
5. Resultado: resumen, CSV de filas rechazadas y **Deshacer**.

## Decisiones técnicas
- El archivo se lee **en el servidor** (`excelize`, dependencia nueva; `encoding/csv`).
- Sin estado entre pasos: la confirmación reenvía archivo y emparejamiento y vuelve a validar con la misma función.
- Límites: 5 MB (`MaxBytesReader`, como en adjuntos) y 5 000 filas. Inserción por lotes.
- CSV: detectar `;` o `,` y Windows-1252 o UTF-8.
- Fechas: `dd/mm/aaaa`, ISO o serial de Excel, en `America/Guayaquil`, sin corrimiento de día.
- La sugerencia de columnas es una función aparte, para que la IA entre ahí en la Fase 2.
- El CSV de errores escapa celdas que empiezan con `= + - @`.

### Pacientes
- Obligatorios: documento, nombres, apellidos. Institución: columna o valor por defecto del archivo.
- Duplicado (se omite): mismo documento normalizado en la base o en el archivo. No actualiza pacientes existentes.
- Cédula inválida (`ecid.ValidCedula`): advertencia, no bloquea (puede ser pasaporte).
- `max_patients`: se muestra en la vista previa y se revisa otra vez al confirmar.
- `whatsapp_opt_in` siempre `false`.
- Alergias: se guardan como arreglo JSON.
- Columnas sin destino: se agregan a Notas.

### Consultas
- Obligatorios: documento, fecha, motivo. Paciente no encontrado: fila con error.
- Duplicado (se omite): mismo paciente, fecha y motivo.
- Cada fila crea su `SOAPRecord`. Tratamiento o receta van como texto en Plan.
- Diagnóstico: si el código CIE-10 existe en el catálogo va en `diagnoses`; si no, el texto va en Assessment.
- Signos vitales: opcionales, si la columna es numérica válida.
- Médico: opcional, uno para todo el archivo. `created_by_user_id` = quien importa.
- `visit_type`: `first` para la más antigua de un paciente sin consultas previas; el resto `followup`.
- Sin estado de próxima cita (ni "pendiente" ni "dado de alta"). Verificar que la lista de pacientes no muestre insignias para estas consultas.
- Columnas sin destino: se agregan a Observación.
- No toca citas ni envía nada.

### Procedencia y deshacer
- Modelo nuevo `ImportBatch` (tipo, archivo, usuario, conteos, fecha) e `import_id` nulable en `patients` y `medical_records`.
- Las consultas importadas muestran la etiqueta "Importado".
- Deshacer (soft delete del lote) solo si nada de él se editó ni recibió consultas, citas, facturas o adjuntos.

## API (contrato)
`multipart/form-data`; `kind` = `patients` | `records`.

| Método y ruta (bajo `/clinical`) | Entrada | Salida |
|---|---|---|
| `GET /imports/template?kind=` | | `.xlsx` |
| `POST /imports/inspect` | file, kind | encabezados, filas de muestra, emparejamiento sugerido, campos destino |
| `POST /imports/preview` | file, kind, mapping, defaults | conteos, errores por fila, advertencias, cupo del plan |
| `POST /imports` | igual que preview | lote creado, filas rechazadas |
| `GET /imports` | | historial |
| `DELETE /imports/:id` | | deshacer |

### Formas JSON (dentro de `data` del envelope; request: `file`, `kind`, `mapping` y `defaults` como texto JSON)
```ts
type Kind = "patients" | "records";
type Mapping = Record<string /* field key */, number /* índice de columna */>;
type Defaults = { institution?: string; doctor_id?: number };
// POST /imports/inspect
{ headers: string[]; sample: string[][]; total_rows: number; suggested: Mapping;
  fields: { key: string; label_key: string; required: boolean }[] }
// POST /imports/preview
{ total: number; valid: number; duplicates: number; errors: number;
  rows: { row: number; status: "error" | "duplicate" | "warning"; messages: string[] /* claves i18n */ }[];
  plan: { limit: number /* -1 = sin límite */; current: number; incoming: number; exceeded: boolean } }
// POST /imports  -> { batch: ImportBatch; rejected: <mismas filas que preview> }
// GET /imports   -> ImportBatch[]
type ImportBatch = BaseModel & { kind: Kind; file_name: string; user_id: number; user_name: string;
  imported: number; skipped: number; undone_at: string | null };
```
El CSV de rechazadas lo arma la web a partir de `rows`/`rejected`. `GET /imports/template` devuelve el archivo sin envelope. Las consultas y pacientes exponen `import_id: number | null`.

## Gating (confirmado)
Plan + rol, permiso nuevo `IMPORT_PATIENT_DATA`, solo admin, en todos los planes. Requiere catálogo, `constants.ts` y migración nueva.

## Reportes (confirmado)
Las consultas importadas **no cuentan** en reportes (`import_id IS NULL`). Verificar además el conteo de pacientes nuevos del dashboard (`dashboard-handler.go`), que usa `created_at`.

## Ejecución (skill `create-feature`, extensión de `clinical`)
1. `engineer`: backend (modelo, lectura de archivos, validación, endpoints, permiso, i18n, tests con aislamiento entre tenants).
2. `worker`: web (página con asistente de 4 pasos e historial, botón en la lista de pacientes, etiqueta "Importado", textos en usted).
3. `verifier` contra los criterios; `runner` para las suites.
4. Prueba en navegador.

## Criterios de aceptación
- El mismo archivo subido dos veces no duplica nada.
- Ñ y tildes sobreviven en CSV de Excel en español; las fechas no cambian de día.
- Superar `max_patients` no guarda nada.
- Ningún paciente importado queda con consentimiento de WhatsApp.
- Un tenant no ve ni enlaza datos de otro.
- `go vet/test/build`, typecheck y vitest pasan.
