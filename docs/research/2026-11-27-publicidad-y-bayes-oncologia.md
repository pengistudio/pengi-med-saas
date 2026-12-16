# Publicidad en el dashboard y sugerencias bayesianas: viabilidad

Fecha: 2026-11-27. Solo investigación; no se escribió código. No es asesoría legal.

## Cómo leer las marcas

| Marca | Significado |
|---|---|
| **[P]** | Fuente primaria (documento oficial, norma, artículo original o código de este repo), consultada directamente o por un subagente que la resumió. Cuáles leí yo directamente se indica al final, en "Método". |
| **[S]** | Fuente secundaria o extracto de buscador. Verificar antes de decidir con ella. |
| **[NC]** | No confirmado. |
| **[R]** | Recomendación o regla propuesta por este informe; no es un estándar. |

## Resumen ejecutivo

1. **Según la guía de aplicación de ARCSA (agosto 2026), publicitar un medicamento de venta con receta dentro del producto no está permitido**, aunque solo lo vean médicos. No leí el texto de la resolución que la guía aplica: confirmarlo con un abogado. La guía dice que la publicidad de productos bajo prescripción "no está permitida, independientemente del medio utilizado", y que la promoción a prescriptores se hace mediante visita médica en establecimientos de salud privados; publicar ese material en un medio digital es un ejemplo de lo no permitido **[P]** ([guía](https://strapi.lexis.com.ec/uploads/GUIA_PARA_LA_APLICACION_DE_LA_RESOLUCION_ARCSA_DE_2024_048_DASP_PARA_LA_PUBLICIDAD_Y_PROMOCION_DE_MEDICAMENTOS_0e9ee070f4.pdf), copia alojada por Lexis; la normativa oficial se publica en [documentos vigentes de ARCSA](https://www.controlsanitario.gob.ec/documentos-vigentes/)).
2. Por eso, **el medicamento patrocinado como "recomendado" es no-go**, y la farmacéutica que se imaginaba como anunciante principal queda casi descartada.
3. **Los espacios publicitarios son viables con condiciones**: anunciantes ajenos a productos sanitarios, venta directa, servidos por nosotros. El negocio probablemente es pequeño (ver 1.5).
4. **Bayes sirve para completar, no para recomendar.** Piloto propuesto: sugerir dosis, frecuencia y duración a partir del historial del propio médico, después de que escriba el medicamento. **Oncología no** como piloto.

## Go / no-go

| Bloque | Función | Veredicto | Condiciones |
|---|---|---|---|
| 1 | Publicidad de no-sanitarios (software, equipos de oficina, seguros, bancos, cursos, congresos) | **Go con condiciones** | Etiqueta "Publicidad", sin scripts de terceros, planes de pago sin anuncios, revisión humana de cada pieza, validar demanda antes de construir. |
| 1 | Medicamentos de venta libre, productos naturales, homeopáticos, dispositivos médicos | **No-go hasta tener criterio legal escrito** | En una herramienta solo para profesionales, ARCSA podría tratarlo como "promoción", limitada a visita médica. |
| 1 | Medicamentos o productos bajo receta | **No-go** | LOS art. 143 y Resolución ARCSA-DE-2024-048-DASP. |
| 1 | Redes publicitarias de terceros | **No-go** | Restricción dura del proyecto. |
| 2 | Rotación y refresco propios | **Go** | Solo si el bloque 1 avanza. No refrescar solo cada 6 h. |
| 3 | Medicamento patrocinado como "recomendado" | **No-go** | Sin variante aceptable. |
| 3 | Espacio patrocinado de medicamentos, separado del ranking, en receta o consulta | **No-go** | Sigue siendo publicidad de producto bajo receta en medio digital. |
| 3 | Segmentar anuncios por diagnóstico o datos del paciente | **No-go** | Dato sensible de salud usado con fin publicitario. |
| 3 | Segmentar por especialidad del médico | **Go con condiciones** | Aviso de privacidad, opción de oposición, nunca derivada de sus pacientes. |
| 3 | Completar dosis, frecuencia y duración con historial propio | **Go con condiciones** | Sin patrocinio, sin elegir el fármaco, el médico confirma, criterio legal sobre dispositivo médico. |
| 3 | Sugerir fármaco por diagnóstico | **No-go por ahora** | Faltan datos, normalización, validación clínica y criterio regulatorio. |
| 3 | Piloto en oncología | **No-go** | Ver 3.3. |

---

## Bloque 1: espacios publicitarios

### 1.1 Ancho real de la columna derecha

Datos del código **[P]**: sidebar `w-64` (256 px) o `w-16` (64 px), a elección del usuario (`packages/ui/src/components/app-shell/app-shell.tsx`); `main` con `md:p-6` (48 px en total); grid `lg:grid-cols-3 gap-4` (`apps/web/src/pages/home/home.tsx`). Fórmula: `columna = (ancho − sidebar − 48 − 32) / 3`.

| Viewport | Sidebar abierto | Sidebar colapsado | ¿Cabe 300 px? | ¿Cabe 320 px? |
|---|---|---|---|---|
| 1024 | 229 | 293 | No / No | No / No |
| 1280 | 315 | 379 | Sí / Sí | No / Sí |
| 1440 | 368 | 432 | Sí / Sí | Sí / Sí |
| 1920 | 528 | 592 | Sí / Sí | Sí / Sí |

Cuidado con:

- **Padding de `Card`**: si el anuncio va dentro de una tarjeta como las vecinas (`px-4`, 32 px menos), a 1280 con sidebar abierto quedan 281 px y 300 ya no cabe. El anuncio debe ir **sin padding lateral**.
- **Scrollbar clásica de Windows** (unos 17 px): quita cerca de 6 px a la columna. A 1280 quedan 309; 300 sigue cabiendo.
- **768 a 1023 px**: una sola columna con sidebar visible (464 px de contenido a 768 con sidebar abierto).
- **Móvil (menos de 768)**: contenido = ancho − 32 (328 a 360 px; 358 a 390). Con 320 px de pantalla quedan 288 y 300 no cabe.

Medidas que no caben en la columna: a 1024, ni 300×250, ni 300×600, ni 336×280, ni 320×50 (solo 160×600). A cualquier ancho evaluado, 728×90 no cabe en la columna.

Como el sidebar cambia el ancho sin cambiar el viewport, la decisión debe basarse en el **ancho del contenedor** (container queries), no en breakpoints de pantalla **[R]**.

### 1.2 Estándar IAB y medidas finales

La hoja vigente localizada es "Fixed Size Ad Specifications" del New Ad Portfolio (IAB Tech Lab, 2017) **[P]** ([PDF](https://www.iab.com/wp-content/uploads/2019/04/IABNewAdPortfolio_LW_FixedSizeSpec.pdf)). Lista 300×250, 160×600, 320×50 o 300×50, 728×90, 970×250 y 300×1050, entre otras. **300×600 no está en la lista de unidades fijas**; aparece como ejemplo en la tabla flexible de peso (grupo de 700 a 900 mil píxeles). Sigue siendo de uso común. El portfolio promueve además unidades flexibles por proporción **[S]** ([flexibleads](https://flexibleads.iabtechlab.com/)). No encontré una versión posterior ni una retirada expresa de las medidas fijas **[NC]**.

| Tamaño | Medida CSS | Arte entregado (2×) | Peso inicial máx. IAB | Dónde se usa |
|---|---|---|---|---|
| **sm** | 320×50 | 640×100 | 50 kB | Móvil, si se quiere algo discreto. |
| **md** | 300×250 | 600×500 | 150 kB | **Unidad principal.** Columna desde 300 px; también tablet y móvil. |
| **lg** | 300×600 | 600×1200 | 250 kB | Solo columna de 300 px o más **y** pantalla alta. Fase posterior. |

Por ancho disponible **[R]**:

| Situación | Qué mostrar |
|---|---|
| Móvil (<768) | md en línea, tras la agenda. Nada fijo abajo: chocaría con la navegación inferior (`h-16` flotante). |
| 768 a 1023 | md centrado, en línea. |
| 1024 a 1279, columna <300 | md en una fila propia bajo el grid, o nada. No escalar el arte: el texto legal se vuelve ilegible. |
| 1280 y 1440 | md al final de la columna derecha. |
| 1920 | md; lg solo si hay inventario y la altura de ventana lo permite. |

Sobre lg: la columna ya tiene tres bloques; 600 px más quedan en buena parte bajo el pliegue, con poca visibilidad. Máximo **un anuncio por vista**.

Boceto desktop (1280 o más):

```
┌────────┬──────────────────────────────────────────────┐
│        │ Saludo                         [Acciones]    │
│        │ [ Franja de atención ]                       │
│ Side-  │ ┌───────────────────────────┬──────────────┐ │
│ bar    │ │ Agenda de hoy (2/3)       │ Semana       │ │
│        │ │                           │ Suscripción  │ │
│        │ │                           │ Presupuesto IA│ │
│        │ │                           │ Publicidad   │ │
│        │ │                           │ ┌──────────┐ │ │
│        │ │                           │ │ md       │ │ │
│        │ │                           │ │ 300×250  │ │ │
│        │ │                           │ └──────────┘ │ │
│        │ └───────────────────────────┴──────────────┘ │
│        │ [ Tareas ]             [ Facturas recientes ]│
└────────┴──────────────────────────────────────────────┘
```

Boceto móvil:

```
┌──────────────────────┐
│ Saludo + acciones    │
│ Franja de atención   │
│ Agenda de hoy        │
│ Semana               │
│ Suscripción / IA     │
│  Publicidad          │
│  ┌────────────────┐  │
│  │ md 300×250     │  │
│  └────────────────┘  │
│ Tareas / Facturas    │
│ [nav inferior fija]  │
└──────────────────────┘
```

El anuncio va al final de la columna: si no hay campaña y se colapsa, no desplaza nada de esa columna.

### 1.3 Formatos y especificación para quien entrega el arte

Pesos de imagen y regla de audio: IAB 2017 **[P]**. El resto de la tabla son reglas propuestas **[R]**, más estrictas que el mercado.

| Formato | Archivos | Peso máximo | Duración / límites | Fase |
|---|---|---|---|---|
| Imagen estática | WebP, JPG, PNG, a 2× | sm 50 kB, md 150 kB, lg 250 kB | Sin animación | 1 |
| Tarjeta nativa (logo + texto) | Logo PNG/WebP 96×96; texto en campos | Logo 20 kB | Título 40 caracteres, texto 90, botón 20 | 2 |
| Carrusel | Igual que imagen | Total 300 kB (md) | 3 láminas máximo, **avance solo manual** | 2 |
| Video | MP4 H.264 + póster WebP | Póster como imagen; video 2 MB | 15 s, sin audio por defecto, **reproduce al hacer clic** | 3, solo si se vende |
| GIF animado | No aceptar | | No se puede pausar | |
| HTML5, JS, SVG subido, etiquetas de terceros | No aceptar | | Ejecutan código junto a datos de pacientes | |

Referencias de mercado: Google Ads admite 150 kB y animación de hasta 30 s **[P]** ([ayuda](https://support.google.com/google-ads/answer/1722096?hl=en)). Las cifras IAB de 15 s de animación y 1,1 MB de video son **[S]** y chocan con las de proveedores (2,2 MB).

Hoja para el anunciante:

- Medida exacta a 2×, en sRGB, con el peso máximo de la tabla.
- Zona segura de 10 px por lado; texto mínimo equivalente a 12 px CSS.
- Borde o fondo que distinga la pieza del contenido (IAB lo exige **[P]**).
- Texto alternativo en español e inglés, y URL de destino HTTPS sin redirecciones de seguimiento de terceros.
- Sin imitar la interfaz (botones del sistema, alertas, avisos clínicos).
- Declaración de categoría y contrato de responsabilidad por el contenido.
- Entrega con 5 días hábiles de anticipación para revisión.

### 1.4 UX, accesibilidad y medición

**Accesibilidad**

- WCAG 2.2.2 pide pausar, detener u ocultar lo que se mueve más de 5 s junto a otro contenido; el contenido que **se actualiza solo no tiene la excepción de 5 s** **[P]** ([Understanding 2.2.2](https://www.w3.org/WAI/WCAG22/Understanding/pause-stop-hide.html)). La rotación horaria entra en esa categoría. Solución **[R]**: cambiar de creatividad solo al montar el dashboard o al volver a la pestaña, nunca mientras se mira.
- Video siempre sin audio y con controles visibles.
- Con `prefers-reduced-motion`, mostrar el póster; es la técnica que W3C cita para 2.3.3 **[P]** ([2.3.3](https://www.w3.org/WAI/WCAG22/Understanding/animation-from-interactions.html)).
- Reservar ancho y alto antes de cargar (evita CLS).
- Etiqueta visible "Publicidad" fuera del arte, como clave i18n en español e inglés. Región con nombre accesible y alcanzable por teclado.

**Medición**

- Impresión visible según MRC: 50 % de píxeles durante 1 s continuo (display); 2 s en video; para anuncios muy grandes (desde unos 242 500 px) basta 30 %. **[S]**: no pude leer el texto de MRC ([guía](https://mediaratingcouncil.org/sites/default/files/Standards/081815%20Viewable%20Ad%20Impression%20Guideline_v2.0_Final.pdf)).
- Implementación **[R]**: `IntersectionObserver` con umbral 0,5, temporizador que se cancela si la pestaña se oculta.
- Tres eventos: servida, visible, clic. Agregados por día, creatividad y slot. Deduplicar por usuario y hora en el servidor.
- Clic con `rel="noopener noreferrer"` y sin referrer.
- Reporte al anunciante (CSV desde backoffice): servidas, visibles, % visibilidad, clics, CTR, por día y slot. **Sin** identificar clínica, médico ni paciente; si se desglosa por especialidad, con un mínimo de usuarios por celda.
- No presentar la medición como acreditada por MRC ni como filtrada de tráfico inválido.

### 1.5 Negocio

**Qué planes ven anuncios [R]:** solo planes gratuitos. Todos los de pago, sin anuncios.

Problema: el único plan gratuito sembrado en el código es `TRIAL` (tier 0, precio 0, 14 días) **[P]** (`apps/api/migrations/code-migrations/2026/seed_trial_plan.go`, `features/users/handlers/user-handler.go:530`). Mostrar anuncios durante la prueba puede dañar la conversión. No verifiqué los planes creados desde backoffice en producción.

Estimación **ilustrativa** (supuestos inventados, no datos del producto): 100 usuarios gratuitos activos × 3 vistas al día × 22 días = 6 600 impresiones al mes. Con un CPM de 20 USD son 132 USD al mes. Eso no paga el desarrollo ni la revisión de piezas.

**Cómo cobrar [R]:** tarifa fija por periodo ("patrocinio del mes", con exclusividad de slot). CPM solo con volumen. No encontré listas de precios ni CPM confiables para audiencia médica en Ecuador o Latinoamérica **[NC]**.

**Referentes**

| Producto | Modelo | Marca |
|---|---|---|
| Practice Fusion | Historia clínica gratuita financiada con anuncios de farmacéuticas; pago mensual para quitarlos. Terminó en sanción penal por sus alertas (ver 3.1). | [S] ([Wikipedia](https://en.wikipedia.org/wiki/Practice_Fusion)) |
| Epocrates | Referencia gratuita con mensajes de farmacéuticas a médicos. | [S], dicho por el proveedor ([anunciantes](https://discover.epocrates.com/advertise)) |
| Medscape | Membresía gratuita; vende display y contenido patrocinado a audiencia médica. | [S] ([ayuda](https://help.medscape.com/hc/en-us/articles/360001482192-Tell-me-about-Medscape)) |
| Doctoralia | Cobra suscripción a profesionales. | [S] |

No encontré ninguna historia clínica latinoamericana financiada con anuncios **[NC]**. Los ejemplos de EE. UU. operan bajo otra normativa.

### 1.6 Regulación en Ecuador

**Base**

- Ley Orgánica de Salud, art. 143: "Se prohíbe la publicidad por cualquier medio de medicamentos sujetos a venta bajo prescripción" **[P]** ([WIPO Lex](https://www.wipo.int/wipolex/es/legislation/details/18941), versión modificada hasta 2018; verificar reformas posteriores).
- Resolución ARCSA-DE-2024-048-DASP (Registro Oficial 727, 22-01-2025). Su guía de aplicación (agosto 2026) **[P]**; la propia guía aclara que no sustituye a la resolución, y el texto de la resolución no lo leí. Cubre medicamentos, productos naturales procesados de uso medicinal, homeopáticos y dispositivos médicos:
  - Aplica cuando hay intención de incentivar la compra o la prescripción.
  - Productos bajo prescripción: publicidad no permitida en ningún medio.
  - Promoción: actividades dirigidas a prescriptores "a través de la visita médica en establecimientos de salud privados".
  - No permitido: publicar el material promocional en un medio tradicional o digital.
  - Incentivos a profesionales de la salud: prohibidos.
  - Toda pieza: número de registro o notificación sanitaria, indicación autorizada, advertencias.
  - Si un tercero hace la publicidad, debe haber contrato y hay responsabilidad por lo difundido. La redacción permite leer que **nosotros también responderíamos**.

**Categorías de anunciante [R]**

| Categoría | Postura |
|---|---|
| Software, contabilidad, equipos de oficina, mobiliario, bancos, seguros, cursos, congresos | Permitir tras revisión (cada sector puede tener sus propias reglas, no revisadas). |
| Farmacéutica con mensaje institucional sin producto | La guía dice que ese mensaje no es publicidad de producto. Permitir solo con revisión legal: nombrar un producto o área terapéutica lo cambia. |
| Medicamentos de venta libre, dispositivos médicos, naturales, homeopáticos | Excluir hasta consultar a ARCSA. |
| Cualquier producto bajo receta | Prohibido. |
| Alcohol, tabaco, sucedáneos de leche materna, suplementos, alimentos | Excluir por política propia. No investigué su régimen **[NC]**. |

**¿Un anuncio de medicamento a médicos necesita autorización de ARCSA?** Para uno bajo receta la pregunta no aplica: no se puede publicar. Para venta libre, resúmenes secundarios dicen que no hay aprobación previa y que el control es posterior **[S]** ([AVL](https://avl.com.ec/vigilancia-y-control-de-la-publicidad-y-promocion-de-medicamentos/)); la guía no menciona autorización. La norma anterior (A-0179, 2014) habría exigido autorización **[S]**.

**Quién aprueba cada creatividad [R]:** el anunciante certifica y asume por contrato; nosotros hacemos revisión previa con dos personas (comercial y legal o médico), registrada con versión y fecha. Sin aprobación no se puede programar.

### 1.7 Bloqueadores de anuncios

EasyList tiene reglas genéricas que ocultan en cualquier sitio clases e ids como `.ad-slot`, `.ad-banner-wrapper`, `.ad-unit`, `#banner-ad`, y bloquea rutas como `/ads/banners/` **[S]** (lectura parcial: [hide](https://raw.githubusercontent.com/easylist/easylist/master/easylist/easylist_general_hide.txt), [block](https://raw.githubusercontent.com/easylist/easylist/master/easylist/easylist_general_block.txt)). Un espacio propio también puede quedar oculto.

Manejo **[R]**:

- Vía legítima: cumplir el estándar [Acceptable Ads](https://acceptableads.com/standard/) y solicitar la inclusión. Pide etiqueta visible de anuncio, sin animación y con límites de tamaño y ubicación **[S]**. Revisar esos límites contra el diseño final; video y carrusel animado quedarían fuera. La admisión no está garantizada y solo aplica a bloqueadores que respetan el programa.
- Usar nombres coherentes con el dominio del producto, sin elegirlos ni cambiarlos para esquivar las listas.
- Prohibido: nombres aleatorios, detectar el bloqueador para reinyectar, disfrazar el anuncio de contenido.
- Si se bloquea, el hueco se colapsa y el resto del dashboard funciona. No se cuenta impresión.
- Al anunciante se le cobra por lo medido o por periodo, avisando que existe bloqueo.

---

## Bloque 2: rotación y refresco

Solo tiene sentido si el bloque 1 pasa la validación comercial.

### 2.1 Venta directa propia frente a alternativas

| Opción | Datos de pacientes | Esfuerzo | Veredicto |
|---|---|---|---|
| Red externa (AdSense y similares) | Script de tercero en la página | Bajo | **Descartada** (restricción dura) |
| Ad server autohospedado | Propios, pero suele entregar con etiquetas JS y suma un servicio que operar. No evalué ninguno **[NC]** | Medio, más operación | No para este volumen |
| Módulo propio mínimo | Bajo control | Medio | **Recomendada** |

El dashboard muestra datos de pacientes (agenda, pacientes críticos), así que la restricción aplica de lleno.

Para hacerla cumplir **[R]**: una `Content-Security-Policy` que limite `img-src` y `media-src` al origen propio. No encontré CSP en `apps/web` ni en `deploy/`; no revisé el proxy de producción. Si además se restringe `script-src`, debe permitir `connect.facebook.net` en la ruta del alta de WhatsApp (o aplicarse por ruta), o el alta dejará de funcionar.

Hallazgo aparte para revisar: `apps/web/src/lib/facebook-sdk.ts` carga el SDK de Meta bajo demanda para el alta de WhatsApp **[P]**. Al ser una SPA, el script puede seguir en memoria al navegar luego a pantallas clínicas. Conviene confirmarlo y, si ocurre, recargar la página al terminar el alta.

### 2.2 Modelo de datos

Tablas globales (sin `TenantID`), administradas desde backoffice.

| Entidad | Campos principales |
|---|---|
| `advertiser` | nombre, RUC, categoría, contacto, contrato, estado |
| `campaign` | anunciante, nombre, inicio, fin, estado (borrador, en revisión, aprobada, activa, pausada, terminada), peso, prioridad, tope diario por usuario, segmentación (plan, especialidad) |
| `creative` | campaña, formato, tamaño, archivo, hash, texto alternativo es/en, URL destino, versión, aprobado por y cuándo |
| `slot` | código (`dashboard_rail`, `dashboard_inline`), tamaños admitidos, activo |
| `campaign_slot` | campaña, slot |
| `promo_daily_stat` | fecha, creatividad, slot, servidas, visibles, clics |

Segmentación permitida: plan y especialidad del usuario. Nada derivado de pacientes. Conviene filtrar también por rol (¿recepción debe ver lo mismo que el médico?).

### 2.3 Endpoint, caché y turno

- `GET /promos?slot=dashboard_rail&size=md` (autenticado, con tenant). Devuelve `{version, rotation_seconds, items[]}` ya filtrado por vigencia, plan, especialidad y estado.
- `ETag` = hash del conjunto filtrado. Con `If-None-Match` igual, `envelope.NotModified()`. Precedentes **[P]**: `apps/api/core/envelope/response.go:33`, `apps/api/i18n/handlers/i18n-handler.go:22-41`, y CORS ya admite la cabecera (`apps/api/cmd/main.go:160`).
- `POST /promos/events` en lote.

**Quién decide el turno: el cliente, de forma determinista [R].**

```
turno = (floor(hora_unix / 3600) + hash(usuario)) mod lista_ponderada
```

La lista se expande según pesos. Varias pestañas y dispositivos calculan lo mismo sin sincronizarse. El servidor decide **qué** puede mostrarse; el cliente, **cuál** toca.

- **Pestaña oculta:** no contar ni acumular temporizadores; al volver (`visibilitychange`), recalcular con el reloj y ahí aplicar el cambio.
- **Varias pestañas o dispositivos:** caché en `localStorage` con ETag; el servidor deduplica la impresión por usuario, creatividad y hora.
- **Tope de frecuencia:** aproximado en el cliente en la fase 1. Estricto exigiría estado por usuario en el servidor; no vale la pena al inicio.
- **Retiro urgente:** pausar la campaña cambia el ETag. Además, interruptor global que apaga todos los slots, y que el archivo retirado devuelva 404.

### 2.4 ¿1 h y 6 h?

- **1 h:** razonable, aunque el dashboard se visita en ratos cortos y casi cada visita verá una sola pieza. Dejarlo configurable desde el servidor (`rotation_seconds`).
- **6 h:** demasiado como único mecanismo. Un anuncio con un error legal podría seguir visible hasta 6 h. Mejor **[R]**: petición condicional en cada montaje del dashboard y cada 15 minutos con la pestaña visible. Un 304 cuesta muy poco. Las 6 h pueden quedar como vida máxima de la caché sin conexión.

### 2.5 Administración

Sección nueva en `apps/backoffice`, siguiendo el patrón de `pages/announcements` y del modelo `Announcement` (`apps/api/features/notifications/models/announcement.go:25`), que ya resuelve alcance, programación y estado **[P]**. No reutilizar esa tabla: es otra cosa. Los archivos necesitan un almacén global; `core/tenantfiles` es por tenant.

---

## Bloque 3: sugerencias bayesianas

### 3.1 ¿Se puede? Respuesta: el patrocinio, no

**Ecuador**

- **Publicidad:** LOS art. 143 y la guía ARCSA (ver 1.6) prohíben publicitar productos bajo receta y limitan la promoción a la visita médica. Los oncológicos son de prescripción. Una "recomendación" pagada dentro de la receta es exactamente inducir a la prescripción.
- **Genéricos:** el art. 167 de la LOS pediría recetar por denominación común internacional **[S]**. Destacar una marca iría en contra.
- **Datos personales (LOPDP, RO 459, 26-05-2021):** los datos de salud son categoría especial (art. 25) y el art. 26 parte de una prohibición de tratar datos sensibles, con excepciones como el consentimiento explícito para fines especificados **[S]** (resumen de buscador sobre [esta copia oficial](https://www.consejodecomunicacion.gob.ec/wp-content/uploads/downloads/2021/07/lotaip/Ley%20Org%C3%A1nica%20de%20Protecci%C3%B3n%20de%20Datos%20Personales.pdf); no leí el articulado, y las compilaciones difieren). Usar el diagnóstico para mostrar publicidad es un fin nuevo, que la clínica (responsable) tendría que autorizar y para el que no veo base realista. Nosotros, como encargados, no podemos decidirlo. Marketing, oposición y decisiones automatizadas (arts. 16 y 20) quedan **[NC]**.
- **Confidencialidad:** Acuerdo Ministerial 5216 sobre información confidencial en salud **[S]** ([MSP](https://www.salud.gob.ec/tratamiento-de-datos-personales/)).
- **¿Dispositivo médico?** La Resolución ARCSA-DE-2026-003-DASP (abril 2026) reconocería como dispositivo médico al software con fin médico que funciona sin hardware **[S]/[NC]**: el [PDF](https://www.controlsanitario.gob.ec/wp-content/uploads/downloads/2026/04/Resolucion-No.-ARCSA-DE-2026-003-DASP-Normativa-Tecnica-Sanitaria-Sustitutiva-para-la-obtencion-del-registro-sanitario-control-y-vigilancia-de-dispositivos-medicos-de-uso-humano.pdf) no se pudo leer y hay versiones que parecen coexistir. Es la **pregunta legal más urgente** del bloque 3.

**Referencias externas (no aplican en Ecuador; sirven de vara)**

- **FDA, Clinical Decision Support Software**, guía final vigente a enero de 2026 **[P]** (título y fecha: [página](https://www.fda.gov/regulatory-information/search-fda-guidance-documents/clinical-decision-support-software)). Para quedar fuera de "dispositivo", el software debe cumplir cuatro criterios; el central es que el profesional pueda revisar por sí mismo el fundamento. La revisión de 2026 admitiría con discreción una sola recomendación si es clínicamente apropiada **[S]** ([Covington](https://www.cov.com/en/news-and-insights/insights/2026/01/5-key-takeaways-from-fdas-revised-clinical-decision-support-cds-software-guidance)).
- **EU MDR, regla 11:** software que aporta información para decisiones diagnósticas o terapéuticas, clase IIa o superior (IIb o III si el error puede causar daño grave o muerte) **[S]** ([Johner](https://www.johner-institute.com/articles/regulatory-affairs/mdr-rule-11-software/); guía [MDCG 2019-11 rev.1](https://health.ec.europa.eu/latest-updates/update-mdcg-2019-11-rev1-qualification-and-classification-software-regulation-eu-2017745-and-2025-06-17_en)).
- **EU AI Act:** la IA que sea dispositivo médico regulado es de alto riesgo; el "ómnibus" de 2026 habría movido esa obligación a agosto de 2028 **[S]** ([Gibson Dunn](https://www.gibsondunn.com/eu-ai-act-omnibus-agreement)). Una estadística bayesiana simple podría quedar fuera de la definición de "sistema de IA" **[NC]**. Eso no la saca del MDR.

**Caso Practice Fusion (2020)** **[P]** ([comunicado del DOJ, copia archivada](https://web.archive.org/web/2020/https://www.justice.gov/opa/pr/electronic-health-records-vendor-pay-145-million-resolve-criminal-and-civil-investigations-0)):

- Practice Fusion, desarrollador de historia clínica electrónica, aceptó pagar 145 millones USD.
- Admitió haber solicitado y recibido comisiones ilegales de una empresa de opioides. Pidió casi 1 millón USD por crear una alerta de apoyo a la decisión que aumentara las recetas de opioides de liberación prolongada.
- Las farmacéuticas "patrocinadoras" participaban en el diseño de la alerta: guías elegidas, criterios de disparo y a veces el texto.
- Penal: multa de 25 398 300 USD y decomiso de casi 1 millón; dos cargos graves bajo el Anti-Kickback Statute; acuerdo de enjuiciamiento diferido con supervisión independiente.
- Civil: unos 118,6 millones, que cubren además otros trece acuerdos de alertas con farmacéuticas y temas de certificación del software.
- El comunicado no nombra a la empresa de opioides; la prensa la identifica como Purdue **[S]**.

**Qué aplica a nuestra idea:** el mismo patrón (la farmacéutica paga, el software influye en el momento de recetar y se presenta como información clínica). La ley sancionadora es estadounidense y se apoya en programas federales de salud; el riesgo en Ecuador es otro (ARCSA, LOPDP, responsabilidad civil y profesional), pero el daño reputacional es igual.

**¿Basta con separar y etiquetar?** Que el ranking no dependa del patrocinio es **necesario pero no suficiente**:

- En Ecuador, un espacio de un medicamento bajo receta sigue siendo publicidad prohibida, esté donde esté.
- Junto a la receta sigue habiendo influencia en el momento de decidir. Hay asociación observacional entre pagos de la industria y prescripción de marca **[S]** (estudios transversales, no causales).
- Segmentación por especialidad: aceptable con condiciones para anunciantes permitidos. Por diagnóstico o paciente: no.

**¿Es ético?** No. El médico confía en que lo "recomendado" responde al paciente. Una etiqueta no deshace esa expectativa en un campo clínico.

### 3.2 El modelo

**Ejemplo numérico** (datos inventados). Diagnóstico: faringitis aguda. Historial de 200 recetas:

| Fármaco | Previa P(M \| D) | P(alergia a penicilina \| M) | Producto | Posterior |
|---|---|---|---|---|
| Amoxicilina | 120/200 = 0,60 | 0,01 | 0,006 | **6,25 %** |
| Azitromicina | 50/200 = 0,25 | 0,30 | 0,075 | **78,1 %** |
| Otro | 30/200 = 0,15 | 0,10 | 0,015 | **15,6 %** |

`P(M | D, alergia) = P(alergia | M, D) · P(M | D) / Σ(productos)`; la suma es 0,096.

Lo que enseña el ejemplo: Bayes todavía da **6,25 % a amoxicilina en un alérgico a penicilina**, porque en el historial hubo algún caso (o un error). **Las contraindicaciones son reglas duras, nunca probabilidades.**

**Con pocos datos**, se suaviza con una previa: `(n + α·p) / (N + α)`. Un médico con 3 de 3 recetas iguales, con α = 10 y previa 0,2, da (3 + 2) / 13 = 38 %, no 100 %.

El modelo estima **qué se suele recetar**, no qué es correcto.

**Campos**

| Se prestan | No se prestan |
|---|---|
| Dosis, frecuencia y duración tras elegir el fármaco | Elegir el fármaco por diagnóstico |
| Autocompletar el nombre desde un catálogo, ordenado por uso propio | Esquema o línea de quimioterapia |
| Indicaciones habituales como borrador | Ajuste de dosis por peso, superficie corporal, riñón o hígado (es cálculo, no estadística) |
| Perfiles de exámenes frecuentes | Alergias e interacciones (reglas) |

**Datos que faltan** **[P]** salvo indicación:

| Dato | Estado hoy |
|---|---|
| Medicamento normalizado | No hay: texto libre (`features/clinical/models/prescription.go:20-28`) |
| Alergias | Lista JSON de textos libres en `Patient.Allergies`, sin códigos |
| Peso y talla | Existen (`vital-signs.go`), opcionales; la superficie corporal se puede calcular |
| Función renal y hepática | Los resultados de exámenes son adjuntos (`exam-order.go:93-112`), no valores |
| Estadio, biomarcadores, línea de tratamiento, ECOG | No encontré campos |
| Comorbilidades y medicación actual | Antecedentes en texto |
| Diagnóstico, edad, sexo | Existen y sirven |

**Normalización del medicamento**

- **CNMB**, 12.ª revisión (2026), de CONASA: organizado por ATC, 512 principios activos, con exportación **[S]** ([portal](https://cnmb.gob.ec/es), [PDF](https://www.conasa.gob.ec/wp-content/uploads/2026/09/Cuadro%20Nacional%20de%20Medicamentos%20FINAL%202026.pdf)). Dice "todos los derechos reservados": pedir permiso de uso. No cubre todo lo que se vende.
- **ATC/DDD (OMS):** no confirmé que se pueda usar comercialmente sin permiso **[NC]** ([metodología](https://www.who.int/tools/atc-ddd-toolkit/methodology)).
- **RxNorm:** pensado para EE. UU.; las descargas completas piden licencia UMLS y las fuentes propietarias tienen restricciones **[S]** ([términos](https://www.nlm.nih.gov/research/umls/rxnorm/docs/termsofservice.html)). No lo recomiendo como base.
- Recomendación: catálogo propio basado en CNMB con código ATC, más el registro sanitario de ARCSA para marcas si se puede obtener **[NC]**. El texto libre se conserva como salida.

**De dónde salen las previas**

| Fuente | Pros | Contras |
|---|---|---|
| Historial del propio médico o tenant | Sin cruzar datos | Poco volumen; repite sus hábitos y errores |
| Guías NCCN | Calidad | Integrarlas en software requiere licencia; su licencia prohibiría usarlas como entrada de IA **[S]** ([NCCN HIT](https://www.nccn.org/HIT)) |
| Guías ESMO | Calidad | Uso comercial con autorización **[S]** ([términos](https://www.esmo.org/terms-of-use)) |
| Protocolos MSP y SOLCA | Locales | No encontré protocolos oncológicos descargables ni condiciones de reuso **[NC]** |
| Agregado entre tenants | Volumen | **Por defecto, no.** Rompe la expectativa de aislamiento (ADR 0002). Exigiría acuerdo con cada clínica, base legal, anonimización real y revisar la resolución SPDP-SPD-2025-0030-R, que para salud podría pedir autorización previa **[S]** ([resumen](https://nmslaw.com.ec/blog/2025/08/12/spdp-reglamento-datos-personales-ecuador/)) |

Nota: las guías no dan "probabilidades"; convertirlas en previas es una decisión nuestra que alguien debe firmar. En la práctica se expresan mejor como reglas.

**Arranque en frío, validación y gobierno [R]**

- Sin al menos N casos (por ejemplo 5) del mismo médico y fármaco, no sugerir nada.
- Validación retrospectiva con corte temporal; métricas: acierto exacto, calibración, tasa de aceptación, correcciones posteriores y teclas ahorradas. Revisión de una muestra por un médico o farmacéutico. Aceptación alta no significa acierto clínico.
- Sesgos: hábitos, marcas ya recetadas, pocos casos pediátricos o geriátricos (separar por edad o no sugerir).
- Explicación visible: "En 12 de sus últimas 15 recetas de X: 500 mg cada 8 h".
- Nunca precargar en silencio: sugerencia aparte que se acepta con un clic.
- Auditoría: guardar sugerencia, versión del modelo, aceptada o editada, usuario y fecha. `Prescription` ya es auditable (`prescription.go:30-31`).
- El médico decide y firma.

**Bayes, reglas o LLM**

| | Bayes (frecuencias) | Reglas por protocolo | LLM actual |
|---|---|---|---|
| Responde a | Qué se suele hacer | Qué se debe hacer | Texto plausible |
| Explicable | Sí | Sí, totalmente | Débil |
| Reproducible | Sí | Sí | No del todo |
| Necesita | Datos normalizados | Autor clínico y mantenimiento | Guardas y revisión |
| Costo por uso | Casi cero | Casi cero | Consume el presupuesto de IA |
| Riesgo en receta | Perpetúa errores | Protocolo desactualizado | Inventa fármacos o dosis |
| Mejor uso | Completar campos | Seguridad: alergias, dosis máximas | Resumir y transcribir |

Para el piloto basta contar y ordenar por frecuencia. Llamarlo "bayesiano" aporta poco hasta que haya varias variables.

### 3.3 ¿Oncología es buen piloto? No

**A favor**

- La prescripción electrónica y los esquemas estructurados reducen errores en quimioterapia: un metaanálisis de 2021 da RR 0,19, con heterogeneidad muy alta (I² 99 %) **[S]** ([PMC8275496](https://pmc.ncbi.nlm.nih.gov/articles/PMC8275496/)). Esa evidencia respalda **reglas y plantillas**, no recomendadores por frecuencia.
- La estructura por protocolo facilita definir qué es correcto.

**En contra**

- OrderRex, recomendador a partir de historias clínicas: sus autores advierten que hay que distinguir lo común de lo "correcto" **[P]** ([JAMIA 2016](https://academic.oup.com/jamia/article/23/2/339/2556888); lectura por agente).
- Sesgo de automatización: los sistemas de apoyo mejoran el desempeño en general, pero introducen errores nuevos que suelen pasar desapercibidos **[P]** ([Goddard 2012](https://academic.oup.com/jamia/article/19/1/121/732254); lectura por agente).
- IBM Watson for Oncology: concordancia de 93 % con un comité en cáncer de mama en India ([Somashekhar 2018](https://academic.oup.com/annonc/article/29/2/418/4781689)), pero documentos internos reportados por la prensa hablaban de recomendaciones inseguras **[S]** ([STAT 2018](https://www.statnews.com/2018/07/25/ibm-watson-recommended-unsafe-incorrect-treatments/)).
- Poco volumen por clínica y por combinación de tumor, estadio y línea.
- Faltan casi todos los datos necesarios.
- Margen de error mínimo y mayor probabilidad de clasificación regulatoria alta.

**Piloto de menor riesgo**

Completar dosis, frecuencia y duración **después** de que el médico escriba el medicamento, con su propio historial, en consulta general. No elige fármaco, no usa diagnóstico, no cruza tenants, no tiene patrocinio y no usa IA externa. Excluir desde el inicio oncológicos, anticoagulantes, insulina, opioides y pediatría.

Si hay un oncólogo interesado, la alternativa es otra función: **plantillas de protocolo escritas y firmadas por la propia clínica**, con cálculo de superficie corporal. Aun así requiere criterio de dispositivo médico.

---

## MVP por fases

Esfuerzo en días de una persona, estimación gruesa.

| Fase | Contenido | Esfuerzo | Riesgo principal |
|---|---|---|---|
| **A0** Validar publicidad | 5 anunciantes posibles y 10 médicos; consulta legal | 3 a 5 días, 2 a 4 semanas de calendario | Que no haya demanda. **Si no hay 2 anunciantes con intención de pago, parar.** |
| **A1** MVP de anuncios | md, imagen estática, backoffice básico, endpoint con ETag, retiro urgente, etiqueta, medición, CSP, solo planes gratuitos | 10 a 15 días | Revisión de piezas, bloqueadores, percepción de los médicos |
| **A2** Ampliar | Reportes CSV, segmentación por especialidad, lg, tarjeta nativa, carrusel manual | 6 a 10 días | Privacidad en reportes |
| **A3** Video | Solo si un anunciante lo paga | 4 a 6 días | Peso, accesibilidad |
| **B0** Catálogo de medicamentos | CNMB + ATC, selector con texto libre como salida | 8 a 12 días | Licencias; datos antiguos sin normalizar |
| **B1** Sugerir dosis y frecuencia | Historial propio, explicación, auditoría | 6 a 10 días | Dispositivo médico, sesgo de automatización |
| **B2** Evaluar | Métricas y revisión clínica, 2 a 3 meses de uso | 3 a 5 días | Poco volumen |

B0 es útil por sí solo (recetas más limpias, reportes) y no depende del patrocinio ni del modelo. **Si hay que elegir, empezar por B0** antes que por los anuncios.

## Preguntas abiertas para el interesado

1. ¿Hay anunciantes concretos? ¿La idea suponía que fueran farmacéuticas? Si sí, ¿sigue interesando sin ellas?
2. ¿Existe o habrá un plan gratuito permanente? ¿Cuántos usuarios activos tendría?
3. ¿Los médicos aceptan anuncios en una herramienta clínica? ¿Lo han preguntado?
4. ¿Lo verán recepción y administración, o solo médicos?
5. ¿Quién responde legalmente por una sugerencia: la empresa, la clínica, el médico? ¿Hay seguro de responsabilidad?
6. ¿Quién revisa las piezas publicitarias y quién mantiene el catálogo de medicamentos?
7. ¿Hay oncólogos clientes hoy? ¿Cuántas recetas generan al mes?
8. ¿Los términos y el contrato de encargado permiten algún uso agregado de datos? (Supuesto actual: no.)
9. ¿Contratamos criterio legal sobre ARCSA (publicidad y dispositivo médico) y LOPDP antes de A1 y B1?

## Lo que quedó sin confirmar

Antes de decidir, un abogado debería cerrar:

- Texto de la Resolución ARCSA-DE-2024-048-DASP (solo leí su guía) y reformas posteriores a la LOS.
- Si la publicidad de venta libre o de dispositivos en una herramienta para profesionales es "publicidad" o "promoción".
- Vigencia y alcance de ARCSA-DE-2026-003-DASP sobre software.
- Articulado de la LOPDP, su reglamento y resoluciones SPDP (incluida la de IA, SPDP-SPD-2026-0009-R, que no revisé).
- Texto primario de MRC, MDR y AI Act.
- Licencias de ATC, CNMB, NCCN y ESMO.

## Método

La búsqueda web la hicieron en gran parte subagentes. Leí directamente el código citado, la hoja IAB de tamaños fijos, la guía ARCSA y el comunicado del DOJ; el resto de lo marcado [P] (WCAG, Google Ads, WIPO Lex, página de la FDA, OrderRex, Goddard) me llegó resumido por subagentes. Un comando para extraer texto de varios PDF oficiales (LOS, resolución de software) fue bloqueado por el control de permisos de la sesión y no se reintentó.
