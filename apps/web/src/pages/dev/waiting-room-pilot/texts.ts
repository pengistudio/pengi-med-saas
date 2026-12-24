/**
 * Every new Spanish string of the waiting room pilot. The page is dev-only and
 * never ships, so they stay here; if the pilot is adopted they become i18n keys
 * in messages_es.json and messages_en.json. Statuses and actions the current
 * screen already names use their existing keys instead.
 */
export const T = {
	// Ring variant
	next: "Sigue",
	passToConsultation: "Pasar a consulta",
	forConsultation: "Para su consulta",
	vitalsPending: "Signos vitales sin tomar",
	inConsultationNow: "En consulta ahora",
	finish: "Terminar consulta",
	after: "Después",
	afterEmpty: "Nadie más en espera.",
	finished: "Consultas terminadas",
	otherDoctors: "Sigue con otros médicos",
	otherDoctorsEmpty: "Nadie más en espera con otros médicos.",
	chooseDoctor: "Médico",
	waitingCount: (n: number) => `${n} en espera`,
	emptyHint: (time?: string) =>
		time
			? `La próxima cita es a las ${time}. Al marcar su llegada, el nombre aparecerá aquí.`
			: "No quedan citas por ingresar.",
	moreActions: (name: string) => `Más acciones para ${name}`,
	moveTo: "Cambiar estado a",
	seeDoctor: (doctor: string) => `Ver citas: ${doctor}`,

	// Announcements (aria-live)
	moved: (name: string, status: string) => `${name}: ${status}.`,
	nowNext: (name: string) => `Sigue ${name}.`,
	nobodyNext: "Nadie en espera.",
	vitalsMarked: (name: string) => `Signos vitales de ${name}: tomados.`,
	vitalsEdit: (name: string) =>
		`En la pantalla real se abren los signos vitales de ${name}.`,
	recordsOpened: (name: string) =>
		`En la pantalla real se abre el historial de ${name}.`,
	displayOpened: "En la pantalla real se abre el enlace para la TV.",
	refreshed: "En la pantalla real se vuelve a cargar la lista.",

	// Prototype controls
	pilot: "Prototipo",
	controls: "Controles",
	variant: "Variante",
	ring: "Aro",
	columns: "Columnas",
	both: "Ambas",
	patients: "Pacientes",
	doctors: "Médicos",
	theme: "Tema",
	light: "Claro",
	dark: "Oscuro",
	reset: "Reiniciar",
	test: "Prueba de 5 segundos",
	testWith: (variant: string) => `Probar ${variant.toLowerCase()}`,

	// Five-second test
	question: "¿Quién sigue?",
	questionFor: (doctor: string) => `${doctor}: ¿quién sigue?`,
	nobody: "Nadie",
	unknown: "No lo sé",
	right: "Correcto",
	wrong: "No coincide",
	answerWas: (name: string) => `Sigue: ${name}.`,
	secondsTaken: (seconds: string) =>
		`${seconds} s en responder desde que se ocultó la pantalla.`,
	again: "Repetir",
	back: "Volver al prototipo",
	results: "Resultados de esta sesión",
	resultLine: (variant: string, right: boolean, seconds: string) =>
		`${variant}: ${right ? "correcto" : "no coincide"}, ${seconds} s`,
	columnsCaveat:
		"Las columnas no muestran el médico de cada cita, por eso se acepta la primera persona en espera de toda la clínica.",

	// Notes
	notes: "Notas del prototipo",
	noteList: [
		"Datos ficticios. La hora está fija en las 10:32 y nada se guarda.",
		"Regla de «Sigue»: entre quienes están en espera, la cita con la hora más temprana. Es el orden que ya usa la columna «En espera».",
		"Por decidir: si alguien llega tarde, su cita más temprana le devuelve el primer lugar. Para ordenar por llegada haría falta guardar la hora de llegada, que hoy no existe.",
		"Hipótesis sin validar: que el aro dice quién sigue sin explicarlo. El manual propone aceptarla si 4 de 5 médicos dicen el nombre después de ver la pantalla 5 segundos.",
		"Para la prueba, muestre una sola variante a cada persona: los nombres se repiten entre variantes.",
		"El manual muestra también «2 exámenes por revisar». No se incluye porque la lista de citas de hoy no trae ese dato.",
	],
} as const;
