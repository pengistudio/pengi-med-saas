import { expect, test } from "@playwright/test";
import { login } from "./login";

/**
 * Invoice list smoke tests against a running stack. Needs E2E_USERNAME and
 * E2E_PASSWORD (a user with READ_BILLING; CREATE_BILLING for the second test)
 * and optionally E2E_ENVIRONMENT. The full flow is in billing-sri.spec.ts.
 */
const username = process.env.E2E_USERNAME;
const password = process.env.E2E_PASSWORD;
const environment = process.env.E2E_ENVIRONMENT;

const label = {
	title: /^(Facturas|Invoices)$/i,
	create: /^(Crear factura|Create invoice)$/i,
	saveInvoice: /^(Guardar factura|Save invoice)$/i,
};

test.describe("Invoices", () => {
	test.skip(
		!username || !password,
		"Set E2E_USERNAME and E2E_PASSWORD to run against a real stack",
	);

	test.beforeEach(async ({ page }) => {
		await login(page, username ?? "", password ?? "", environment);
	});

	test("the invoice list loads", async ({ page }) => {
		await page.goto("/billing");
		await expect(
			page.getByRole("heading", { name: label.title }).first(),
		).toBeVisible();
		await expect(page.getByRole("table")).toBeVisible();
	});

	test("the create button opens the invoice form", async ({ page }) => {
		await page.goto("/billing");
		const create = page.getByRole("button", { name: label.create });
		const canCreate = await create
			.waitFor({ state: "visible", timeout: 5000 })
			.then(() => true)
			.catch(() => false);
		test.skip(!canCreate, "The E2E user lacks CREATE_BILLING");

		await create.click();
		await expect(page).toHaveURL(/\/billing\/create$/);
		// The button only shows with CREATE_BILLING, which also opens the form
		// route: once clicked, the form must render.
		await expect(page.locator("form").first()).toBeVisible();
		await expect(
			page.getByRole("button", { name: label.saveInvoice }),
		).toBeVisible();
	});
});
