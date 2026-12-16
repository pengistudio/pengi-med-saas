# Prompt de research: publicidad en el dashboard y sugerencias bayesianas (piloto en oncología)

Copiar todo lo que está debajo de la línea en una sesión nueva y ejecutarlo con la skill `deep-research` (o `mattpocock-skills:research`). El agente `researcher` no sirve aquí: no puede escribir el archivo y se queda corto para la parte legal.

---

Investiga la viabilidad de tres funciones nuevas para este producto. No escribas código: solo investiga y recomienda. Responde en español.

## Contexto del producto

- SaaS multi-tenant para clínicas y consultorios en Ecuador (Go/Gin/GORM + React/Tailwind, facturación SRI).
- Dashboard: `apps/web/src/pages/home/home.tsx`. Grid `lg:grid-cols-3`; la columna derecha ya tiene `WeekOverview`, `SubscriptionSummary` y `AIBudgetBar`. En móvil se apila y hay navegación inferior.
- Los diagnósticos se guardan codificados (CIE-10 / CIE-11, jsonb en `MedicalRecord.Diagnoses`).
- La receta (`PrescriptionItem.Medication`) es **texto libre**, por ejemplo "Amoxicilina 500mg". No hay catálogo de medicamentos.
- `oncology` existe en el catálogo de especialidades.
- Ya hay funciones de IA (resumen, scribe, diagnósticos) en `apps/api/features/ai`, planes con feature gating y límites por plan.
- El aislamiento por tenant está en la capa de datos (`docs/adr/0002-*`). Usar datos de varios tenants es una decisión de privacidad, no algo que se pueda asumir.

Revisa el código solo lo necesario para aterrizar las recomendaciones.

## Bloque 1: espacios publicitarios

Queremos cajas de publicidad sm, md y lg en el lado derecho del dashboard.

1. ¿Qué medidas en px corresponden a sm, md y lg? Parte de los estándares IAB vigentes (verifica 300×250, 300×600, 160×600, 320×50 y los que apliquen) y di cuál usar en cada breakpoint, incluido móvil. Calcula antes el ancho real de nuestra columna derecha (descontando el sidebar) a 1024, 1280, 1440 y 1920 px, y di qué medidas no caben.
2. Formatos: imagen, carrusel, video y otros que valgan la pena. Para cada uno: peso máximo, formatos de archivo, duración, y especificación para quien entrega el arte.
3. Reglas de UX y accesibilidad: video sin sonido, control de pausa (WCAG 2.2.2), `prefers-reduced-motion`, reserva de espacio para evitar CLS, etiqueta visible "Publicidad".
4. Medición: estándar de viewability (MRC), registro de impresiones y clics, reportes para el anunciante.
5. Negocio: ¿qué planes ven anuncios? ¿Los planes pagos deberían estar libres? ¿Cómo se cobra (CPM, tarifa fija por periodo)? Muestra cómo lo hacen otros SaaS médicos.
6. Regulación: es probable que los anunciantes sean farmacéuticas. ¿Qué categorías de anunciante se permiten en Ecuador? ¿Un anuncio de medicamento dirigido a médicos necesita autorización de ARCSA? ¿Quién aprueba cada creatividad?
7. Bloqueadores de anuncios: ¿ocultan espacios propios (por ejemplo, rutas `/ads` o clases `banner`)? ¿Cómo manejarlo sin recurrir a evasión engañosa?

## Bloque 2: rotación y refresco

Definiciones:
- **Rotación (cada 1 h):** el cliente cambia de creatividad dentro del conjunto que ya tiene en caché.
- **Refresh (cada 6 h):** el cliente pide al servidor un conjunto nuevo de campañas.

Explica cómo implementarlo: modelo de datos (anunciante, campaña, creatividad, slot, vigencia, peso, segmentación), endpoint, caché con ETag (el repo ya lo usa en el catálogo de mensajes), quién decide el turno (cliente o servidor), pestaña oculta (Page Visibility API), varias pestañas o dispositivos, topes de frecuencia, y cómo retirar un anuncio urgente sin esperar 6 h. Evalúa si 1 h y 6 h son buenos valores. Dónde se administran las campañas (`apps/backoffice`).

Restricción dura: **sin scripts de redes publicitarias de terceros en páginas con datos de pacientes**. Compara servir los anuncios nosotros (venta directa, o un ad server autohospedado) contra redes externas.

## Bloque 3: sugerencias bayesianas y medicamento "recomendado" (piloto: oncología)

Idea: usar el teorema de Bayes para ayudar al médico a completar algunos campos (por ejemplo, el medicamento de la receta) y, ahí mismo, mostrar un medicamento patrocinado como "recomendado".

### 3.1 Primero, ¿se puede? (responder antes de diseñar nada)

- ¿Es legal y ético que un patrocinio influya, o aparezca como recomendación, dentro de una herramienta de apoyo a la decisión clínica?
- Ecuador: Ley Orgánica de Salud, reglas de ARCSA sobre promoción de medicamentos de venta bajo receta, Ley Orgánica de Protección de Datos Personales (datos de salud como datos sensibles, uso para publicidad), y si un software de apoyo a la decisión se considera dispositivo médico.
- Referencias externas: guía de la FDA sobre CDS, EU MDR, EU AI Act.
- Verifica el caso Practice Fusion (acuerdo con el Departamento de Justicia de EE. UU., 2020) sobre alertas clínicas pagadas por una farmacéutica: hechos, sanción y qué aplica a nuestra idea.
- Evalúa la variante compatible: el ranking del modelo **nunca** depende del patrocinio, y el contenido patrocinado va en un espacio separado y claramente etiquetado. ¿Es suficiente? ¿Puede la publicidad segmentarse por especialidad o diagnóstico?

### 3.2 El modelo

- Explica con un ejemplo numérico simple cómo aplicaría Bayes a P(medicamento | diagnóstico, características del paciente).
- ¿Qué campos del sistema se prestan para sugerencias y cuáles no?
- ¿Qué datos faltan? (estadio, biomarcadores, línea de tratamiento, superficie corporal, función renal y hepática, alergias estructuradas).
- Normalización del medicamento: ATC, Cuadro Nacional de Medicamentos Básicos de Ecuador, RxNorm.
- Origen de las probabilidades previas: historial del tenant (poco volumen), guías (NCCN, ESMO, protocolos del MSP y SOLCA, con sus licencias de uso), o datos agregados entre tenants (consentimiento y anonimización).
- Arranque en frío, validación, métricas, sesgos, explicabilidad, registro de auditoría y el médico siempre decide.
- Compara Bayes contra reglas por protocolo y contra las funciones LLM que ya tenemos.

### 3.3 ¿Oncología es buen piloto?

La prescripción oncológica sigue protocolos, se dosifica según el paciente y tiene poco margen de error. Un modelo de frecuencias muestra lo que más se receta, no necesariamente lo correcto. Busca evidencia a favor y en contra, y si hay un piloto de menor riesgo, propónlo.

## Entregable

- Archivo `docs/research/2026-11-27-publicidad-y-bayes-oncologia.md`.
- Fuentes primarias con URL. Marca lo que no puedas confirmar o donde las fuentes se contradigan.
- Tabla go / no-go / go con condiciones por cada bloque.
- Medidas finales sm/md/lg en una tabla, con un boceto de ubicación en desktop y móvil.
- MVP propuesto por fases, con esfuerzo aproximado y riesgos.
- Preguntas abiertas para el interesado: quién compra la publicidad, qué planes la ven, si los médicos aceptan anuncios, quién responde legalmente por una sugerencia.
