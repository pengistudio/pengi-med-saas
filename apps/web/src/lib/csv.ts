/**
 * A spreadsheet runs a cell that starts with one of these as a formula, so it
 * gets a leading apostrophe (CSV injection).
 */
const FORMULA_START = /^[=+\-@]/;

/** One cell: formula-safe, and quoted when it holds a separator or a quote. */
export function escapeCsvCell(value: string | number): string {
	const text = String(value);
	const safe = FORMULA_START.test(text) ? `'${text}` : text;
	return /[",;\r\n]/.test(safe) ? `"${safe.replaceAll('"', '""')}"` : safe;
}

/** Rows to CSV text, with the BOM Excel needs to read UTF-8. */
export function toCsv(rows: (string | number)[][]): string {
	const lines = rows.map((row) => row.map(escapeCsvCell).join(","));
	return `﻿${lines.join("\r\n")}`;
}
