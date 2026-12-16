import { describe, expect, it } from "vitest";
import {
	isValidCedula,
	isValidCustomerIdentification,
	isValidIssuerRuc,
	isValidPassport,
	isValidRuc,
} from "./identification";

// Same cases as apps/api/core/ecid/ruc_test.go: both sides must agree.
describe("isValidIssuerRuc", () => {
	it.each([
		"1710034065001",
		"3050000003001",
		"1790011223001",
		"0968599020001",
		"1760001550001",
	])("accepts %s", (id) => expect(isValidIssuerRuc(id)).toBe(true));
	it.each([
		["empty", ""],
		["12 digits", "171003406500"],
		["not ending in 001", "1710034065002"],
		["letters", "17100340X5001"],
		["natural, bad cédula", "1710034066001"],
		["province 25", "2590011223001"],
		["province 00", "0090011223001"],
		["third digit 7", "1770011223001"],
		["third digit 8", "1780011223001"],
		["untrimmed", " 1710034065001"],
		["shape only, no cédula", "1234567890001"],
	])("rejects %s", (_, id) => expect(isValidIssuerRuc(id)).toBe(false));
});

describe("isValidCedula", () => {
	it.each(["1710034065", "0926687856", "3000000012"])("accepts %s", (id) =>
		expect(isValidCedula(id)).toBe(true),
	);
	it.each([
		["wrong check digit", "1710034066"],
		["province 25", "2510034065"],
		["third digit 6", "1760034065"],
		["9 digits", "171003406"],
		["letters", "17100340AB"],
	])("rejects %s", (_, id) => expect(isValidCedula(id)).toBe(false));
});

describe("isValidRuc", () => {
	it("accepts 10 digits followed by 001", () => {
		expect(isValidRuc("1710034065001")).toBe(true);
		// No check digit, like the API.
		expect(isValidRuc("1234567890001")).toBe(true);
	});
	it.each(["1710034065002", "171003406500", "17100340650011", "17100340X5001"])(
		"rejects %s",
		(id) => expect(isValidRuc(id)).toBe(false),
	);
});

describe("isValidPassport", () => {
	it("takes 5 to 20 uppercase letters or digits", () => {
		expect(isValidPassport("AB12345")).toBe(true);
		expect(isValidPassport("AB12")).toBe(false);
		expect(isValidPassport("ab12345")).toBe(false);
	});
});

describe("isValidCustomerIdentification", () => {
	it.each([
		["cédula", "1710034065"],
		["RUC", "1710034065001"],
		["passport", "AB123456"],
		["foreign id", "X-998877"],
	])("accepts a %s", (_, id) =>
		expect(isValidCustomerIdentification(id)).toBe(true),
	);
	it.each([
		["empty", ""],
		["Consumidor Final", "9999999999999"],
		["10 digits with a wrong check digit", "1710034066"],
		["13 digits not ending in 001", "1710034065002"],
		["spaces", "AB 123456"],
		["over 20 characters", "A".repeat(21)],
	])("rejects %s", (_, id) =>
		expect(isValidCustomerIdentification(id)).toBe(false),
	);
});
