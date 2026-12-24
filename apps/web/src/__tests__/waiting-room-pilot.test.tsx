import { fireEvent, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { pilotAppointments } from "@/pages/dev/waiting-room-pilot/fixtures";
import {
	fullName,
	nextFor,
	testChoices,
} from "@/pages/dev/waiting-room-pilot/model";
import WaitingRoomPilot from "@/pages/dev/waiting-room-pilot/waiting-room-pilot";
import { renderWithProviders } from "@/test/test-wrapper";

const LONG_NAME = "María Fernanda de los Ángeles Villavicencio Montesdeoca";

function openPilot(query: string) {
	return renderWithProviders(
		<MemoryRouter initialEntries={[`/dev/waiting-room?${query}`]}>
			<WaitingRoomPilot />
		</MemoryRouter>,
	);
}

/** Buttons painted as primary, i.e. the filled variant of @pengi/ui. */
function primaryButtons(container: HTMLElement) {
	return [...container.querySelectorAll("button.bg-primary")];
}

describe("who is next", () => {
	it("is the earliest appointment among the patients waiting, per doctor", () => {
		const day = pilotAppointments(25, 4);
		expect(day).toHaveLength(25);
		const next = [1, 2, 3, 4].map((id) => {
			const a = nextFor(day, id);
			return a && fullName(a);
		});
		expect(next).toEqual(["Lucía Andrade", LONG_NAME, "Hugo Terán", undefined]);
	});

	it("skips a late patient until they arrive, then puts them first", () => {
		const day = pilotAppointments(25, 1);
		const late = day.find((a) => a.start_time === "09:30");
		expect(late?.status).toBe("scheduled");
		expect(nextFor(day)?.start_time).toBe("10:30");
		const arrived = day.map((a) =>
			a === late ? { ...a, status: "arrived" as const } : a,
		);
		expect(nextFor(arrived)?.ID).toBe(late?.ID);
	});

	it("offers the right name among the five-second test choices", () => {
		const day = pilotAppointments(25, 4);
		expect(testChoices(day, 2)).toContain(LONG_NAME);
		expect(testChoices(day, 2)).toHaveLength(4);
	});
});

describe("ring variant", () => {
	it("shows one ring and one primary button", () => {
		const { container } = openPilot("variant=ring&patients=25&doctors=4");
		expect(screen.getAllByTestId("next-ring")).toHaveLength(1);
		expect(primaryButtons(container)).toHaveLength(1);
		expect(primaryButtons(container)[0]).toHaveTextContent("Pasar a consulta");
		expect(
			screen.getByRole("heading", { level: 2, name: "Lucía Andrade" }),
		).toBeInTheDocument();
	});

	it("brings the next person in when one goes to consultation", () => {
		openPilot("variant=ring&patients=25&doctors=4");
		fireEvent.click(screen.getByRole("button", { name: "Pasar a consulta" }));
		const heading = screen.getByRole("heading", {
			level: 2,
			name: "Andrés Paredes",
		});
		expect(heading).toHaveFocus();
		expect(screen.getByRole("status")).toHaveTextContent(
			"Sigue Andrés Paredes.",
		);
		expect(
			screen.getByRole("button", { name: "Terminar consulta: Lucía Andrade" }),
		).toBeInTheDocument();
	});

	it("ignores the second click of a double click", () => {
		openPilot("variant=ring&patients=25&doctors=4");
		const button = screen.getByRole("button", { name: "Pasar a consulta" });
		fireEvent.click(button, { detail: 1 });
		fireEvent.click(button, { detail: 2 });
		expect(
			screen.getByRole("heading", { level: 2, name: "Andrés Paredes" }),
		).toBeInTheDocument();
	});

	it("has no ring and no primary button when nobody is waiting", () => {
		const { container } = openPilot(
			"variant=ring&patients=25&doctors=4&doctor=4",
		);
		expect(screen.queryByTestId("next-ring")).not.toBeInTheDocument();
		expect(primaryButtons(container)).toHaveLength(0);
	});
});
