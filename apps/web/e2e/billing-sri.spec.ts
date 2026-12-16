import { expect, type Page, type Response, test } from "@playwright/test";
import { login } from "./login";

/**
 * Electronic invoicing, end to end against a running stack: create an invoice,
 * "Guardar y enviar al SRI" gated by permission and by the readiness
 * checklist, the status shown in the list, and a credit note from an
 * authorized invoice.
 *
 * Nothing is sent to the SRI unless E2E_SRI_SEND=1: by default invoices are
 * saved as drafts. Sending needs a clinic whose readiness checklist passes
 * (valid P12, RUC, address, establishment) and reaches the SRI test
 * environment (celcer); only do it on a test clinic.
 *
 * Environment:
 *   E2E_USERNAME, E2E_PASSWORD  a user with READ_BILLING and CREATE_BILLING
 *                               (SEND_SRI_DOCUMENT for the gating checks)
 *   E2E_PATIENT_NAME            text that finds one patient of the clinic, with
 *                               an identification document, in the invoice form
 *   E2E_CATALOG_ITEM (optional) catalog item to bill (default "Consulta")
 *   E2E_ENVIRONMENT (optional)  clinic name to pick when the user has several
 *   E2E_SRI_SEND=1 (optional)   really send the invoice and wait for the SRI
 *   E2E_NOSEND_USERNAME, E2E_NOSEND_PASSWORD (optional)
 *                               a user with CREATE_BILLING but WITHOUT
 *                               SEND_SRI_DOCUMENT; that check is skipped
 *                               without them
 * The credit note test needs an authorized invoice in the clinic; it is
 * skipped when there is none (without a real SRI nothing gets authorized).
 */
const username = process.env.E2E_USERNAME;
const password = process.env.E2E_PASSWORD;
const patientName = process.env.E2E_PATIENT_NAME;
const catalogItem = process.env.E2E_CATALOG_ITEM ?? "Consulta";
const environment = process.env.E2E_ENVIRONMENT;
const sriSend = process.env.E2E_SRI_SEND === "1";
const noSendUsername = process.env.E2E_NOSEND_USERNAME;
const noSendPassword = process.env.E2E_NOSEND_PASSWORD;

// UI labels in either interface language (es / en), case-insensitive so a
// copy review does not break them.
const label = {
	patient: /Seleccionar paciente|Select patient/i,
	description: /Escrib[ea] o selecci|Type or select/i,
	saveInvoice: /^(Guardar factura|Save invoice)$/i,
	saveAndSend: /^(Guardar y enviar al SRI|Save and send to the SRI)$/i,
	notReady: /No se puede enviar al SRI|cannot be sent to the SRI/i,
	blockedTitle:
		/Aún no se pueden emitir comprobantes|Documents cannot be issued yet/i,
	chargeLater: /^(Cobrar después|Charge later)$/i,
	invoiceSearch:
		/Buscar por secuencial o paciente|Search by sequential or patient/i,
	draft: /^(Borrador|Draft)$/i,
	authorized: /^(Autorizada|Authorized)$/i,
	refused: /^(No autorizad|Fallid|Not authorized|Failed)/i,
	creditNoteAction: /^(Nota de crédito|Credit note)$/i,
	billed: /Facturado:|Billed:/i,
	reason: /^(Motivo|Reason)/i,
	quantity: /^(Cant\.|Qty\.)/i,
	saveCreditNote: /^(Guardar nota de crédito|Save credit note)$/i,
	creditNoteSearch:
		/Buscar por secuencial o estado|Search by sequential or status/i,
};

const escapeRegExp = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

interface ReadinessCheck {
	code: string;
	ok: boolean;
	severity: "error" | "warning";
}
interface Readiness {
	ready: boolean;
	environment: "test" | "production";
	checks: ReadinessCheck[];
}
interface SriDocument {
	ID: number;
	establishment_code: string;
	emission_point_code: string;
	sequential: string;
	status: string;
}

/** 001-001-000000123, as the lists show it. */
const documentNumber = (doc: SriDocument) =>
	`${doc.establishment_code}-${doc.emission_point_code}-${doc.sequential}`;

/**
 * The document's row, found through the list's search box. Test and production
 * documents keep separate sequentials, so the newest match is taken.
 */
async function findRow(page: Page, search: RegExp, doc: SriDocument) {
	await page.getByPlaceholder(search).fill(doc.sequential);
	const row = page
		.getByRole("row")
		.filter({ hasText: documentNumber(doc) })
		.first();
	await expect(row).toBeVisible();
	return row;
}

/** The `data` of an API envelope. */
async function envelopeData<T>(res: Response): Promise<T> {
	return ((await res.json()) as { data: T }).data;
}

const isApiCall = (method: string, path: RegExp) => (res: Response) =>
	res.request().method() === method && path.test(new URL(res.url()).pathname);

/** Opens the invoice form and returns the clinic's readiness checklist. */
async function openInvoiceForm(page: Page): Promise<Readiness> {
	const readiness = page.waitForResponse(
		isApiCall("GET", /\/billing\/readiness$/),
	);
	await page.goto("/billing/create");
	const data = await envelopeData<Readiness>(await readiness);
	await expect(
		page.getByRole("button", { name: label.saveInvoice }),
	).toBeVisible();
	return data;
}

/** Fills one patient and one catalog item. */
async function fillInvoice(page: Page) {
	await page.getByRole("combobox", { name: label.patient }).click();
	await page.keyboard.type(patientName ?? "");
	await page.getByRole("option").first().click();
	await page.getByRole("combobox", { name: label.description }).first().click();
	await page
		.getByRole("option", { name: new RegExp(escapeRegExp(catalogItem), "i") })
		.first()
		.click();
}

/**
 * Presses the given submit button and returns the saved invoice. With the cash
 * desk enabled, saving opens the charge dialog: it is left for later.
 */
async function submitInvoice(page: Page, button: RegExp): Promise<SriDocument> {
	const created = page.waitForResponse(
		isApiCall("POST", /\/billing\/invoices$/),
	);
	await page.getByRole("button", { name: button }).click();
	const invoice = await envelopeData<SriDocument>(await created);
	const dialog = page.getByRole("dialog");
	if (
		await dialog
			.waitFor({ state: "visible", timeout: 5000 })
			.then(() => true)
			.catch(() => false)
	) {
		await dialog.getByRole("button", { name: label.chargeLater }).click();
	}
	await page.waitForURL((url) => url.pathname === "/billing");
	return invoice;
}

test.describe("Electronic invoicing", () => {
	test.skip(
		!username || !password || !patientName,
		"Set E2E_USERNAME, E2E_PASSWORD and E2E_PATIENT_NAME to run against a real stack",
	);
	// The tests share one clinic and its sequentials: no parallel runs, and
	// one browser only (the config runs three projects at once).
	test.describe.configure({ mode: "serial" });
	test.skip(
		({ browserName }) => browserName !== "chromium",
		"Writes to the clinic: chromium only",
	);

	test.beforeEach(async ({ page }) => {
		await login(page, username ?? "", password ?? "", environment);
	});

	test("Guardar y enviar follows the readiness checklist", async ({ page }) => {
		const readiness = await openInvoiceForm(page);
		const send = page.getByRole("button", { name: label.saveAndSend });
		const canSend = await send
			.waitFor({ state: "visible", timeout: 3000 })
			.then(() => true)
			.catch(() => false);
		test.skip(!canSend, "The E2E user lacks SEND_SRI_DOCUMENT");

		if (readiness.ready) {
			await expect(send).toBeEnabled();
			await expect(page.getByText(label.notReady)).toHaveCount(0);
		} else {
			// Not ready: the button stays, disabled, with the reason and the
			// failed checks above the form.
			await expect(send).toBeDisabled();
			await expect(page.getByText(label.notReady)).toBeVisible();
			const blocking = readiness.checks.some(
				(c) => !c.ok && c.severity === "error",
			);
			if (blocking) {
				await expect(
					page.getByRole("alert").filter({ hasText: label.blockedTitle }),
				).toBeVisible();
			}
		}
	});

	test("a saved invoice is listed as a draft", async ({ page }) => {
		await openInvoiceForm(page);
		await fillInvoice(page);
		const invoice = await submitInvoice(page, label.saveInvoice);
		expect(invoice.status).toBe("draft");

		const row = await findRow(page, label.invoiceSearch, invoice);
		await expect(row.getByText(label.draft)).toBeVisible();
	});

	test("an invoice sent to the SRI gets authorized", async ({ page }) => {
		test.skip(
			!sriSend,
			"Set E2E_SRI_SEND=1 to send to the SRI test environment (celcer)",
		);
		test.setTimeout(4 * 60 * 1000);
		const readiness = await openInvoiceForm(page);
		test.skip(!readiness.ready, "The clinic is not ready to issue (readiness)");

		await fillInvoice(page);
		const invoice = await submitInvoice(page, label.saveAndSend);

		// The SRI answers asynchronously and the list stops polling after two
		// minutes: reload until the status settles, failing fast on a refusal.
		let refused = false;
		await expect(async () => {
			await page.reload();
			const row = await findRow(page, label.invoiceSearch, invoice);
			if ((await row.getByText(label.refused).count()) > 0) {
				refused = true;
				return;
			}
			await expect(row.getByText(label.authorized)).toBeVisible({
				timeout: 1000,
			});
		}).toPass({ timeout: 3 * 60 * 1000, intervals: [10_000] });
		expect(refused, "The SRI refused the invoice (see its status)").toBe(
			false,
		);
	});

	test("a credit note from an authorized invoice", async ({ page }) => {
		await page.goto("/billing?status=authorized");
		const action = page.getByRole("button", { name: label.creditNoteAction });
		const hasAuthorized = await action
			.first()
			.waitFor({ state: "visible", timeout: 10000 })
			.then(() => true)
			.catch(() => false);
		test.skip(
			!hasAuthorized,
			"No authorized invoice in the clinic (or no CREATE_BILLING): needs a real SRI",
		);

		await action.first().click();
		await expect(page).toHaveURL(
			/\/billing\/credit-notes\/create\?invoice_id=\d+/,
		);
		// The invoice's lines load, each with what is still available to credit.
		await expect(page.getByText(label.billed).first()).toBeVisible();

		const quantities = page.getByLabel(label.quantity);
		const count = await quantities.count();
		let filled = false;
		for (let i = 0; i < count && !filled; i++) {
			const input = quantities.nth(i);
			if (await input.isEnabled()) {
				await input.fill("1");
				filled = true;
			}
		}
		test.skip(!filled, "The invoice is already fully credited");

		await page.getByLabel(label.reason).fill("Corrección del servicio (e2e)");
		const created = page.waitForResponse(
			isApiCall("POST", /\/billing\/credit-notes$/),
		);
		await page.getByRole("button", { name: label.saveCreditNote }).click();
		const note = await envelopeData<SriDocument>(await created);
		expect(note.status).toBe("draft");

		await page.waitForURL((url) => url.pathname === "/billing/credit-notes");
		const row = await findRow(page, label.creditNoteSearch, note);
		await expect(row.getByText(label.draft)).toBeVisible();
	});
});

test.describe("Electronic invoicing permissions", () => {
	test.skip(
		!noSendUsername || !noSendPassword,
		"Set E2E_NOSEND_USERNAME and E2E_NOSEND_PASSWORD (a user without SEND_SRI_DOCUMENT)",
	);

	test("without SEND_SRI_DOCUMENT only Guardar is offered", async ({
		page,
	}) => {
		await login(page, noSendUsername ?? "", noSendPassword ?? "", environment);
		await openInvoiceForm(page);
		await expect(
			page.getByRole("button", { name: label.saveAndSend }),
		).toHaveCount(0);
	});
});
