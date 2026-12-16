import type { Page } from "@playwright/test";

/**
 * Logs in through the form. One clinic is picked automatically; with several,
 * the one named by `environment` (or the first) is chosen.
 */
export async function login(
	page: Page,
	user: string,
	pass: string,
	environment?: string,
) {
	await page.goto("/login");
	await page.getByLabel(/Usuario o correo|Username or email/i).fill(user);
	await page.getByLabel(/Contraseña|Password/i).fill(pass);
	await page.locator("button[type=submit]").click();
	await page.waitForURL(/\/login\/environments|\/$|\/dashboard/);
	if (page.url().includes("/login/environments")) {
		const choice = environment
			? page.getByRole("button", { name: new RegExp(environment) })
			: page.locator("button[type=button]").first();
		if (
			await choice
				.waitFor({ state: "visible", timeout: 3000 })
				.then(() => true)
				.catch(() => false)
		) {
			await choice.click();
		}
		await page.waitForURL((url) => !url.pathname.startsWith("/login"));
	}
}
