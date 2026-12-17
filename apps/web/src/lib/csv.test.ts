import { describe, expect, it } from "vitest";
import { escapeCsvCell, toCsv } from "./csv";

describe("escapeCsvCell", () => {
	it.each(["=1+1", "+593", "-2", "@SUM(A1)"])("neutralizes %s", (value) => {
		expect(escapeCsvCell(value)).toBe(`'${value}`);
	});

	it("leaves plain text and numbers as they are", () => {
		expect(escapeCsvCell("Peña a=b")).toBe("Peña a=b");
		expect(escapeCsvCell(12)).toBe("12");
	});

	it("quotes separators, quotes and line breaks", () => {
		expect(escapeCsvCell("a,b")).toBe('"a,b"');
		expect(escapeCsvCell("a;b")).toBe('"a;b"');
		expect(escapeCsvCell('dice "no"')).toBe('"dice ""no"""');
		expect(escapeCsvCell("a\nb")).toBe('"a\nb"');
	});

	it("escapes a formula before quoting it", () => {
		expect(escapeCsvCell('=HYPERLINK("x"),1')).toBe('"\'=HYPERLINK(""x""),1"');
	});
});

describe("toCsv", () => {
	it("joins the rows after a BOM", () => {
		expect(
			toCsv([
				["row", "message"],
				[2, "=x"],
			]),
		).toBe("﻿row,message\r\n2,'=x");
	});
});
