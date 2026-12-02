import { fireEvent, screen } from "@testing-library/react";
import React from "react";
import { describe, expect, it, vi } from "vitest";
import { AssessmentSuggestion } from "@/components/features/patients/assessment-suggestion";
import { renderWithProviders } from "@/test/test-wrapper";

describe("AssessmentSuggestion", () => {
	it("shows the previous text and copies it on click", () => {
		const onUse = vi.fn();
		renderWithProviders(
			<AssessmentSuggestion previous="Gripe" current="" onUse={onUse} />,
		);
		expect(screen.getByText("Gripe")).toBeTruthy();
		fireEvent.click(screen.getByRole("button"));
		expect(onUse).toHaveBeenCalledWith("Gripe");
	});

	it("hides once the field equals the previous text", () => {
		const Harness = () => {
			const [value, setValue] = React.useState("");
			return (
				<AssessmentSuggestion
					previous="Gripe"
					current={value}
					onUse={setValue}
				/>
			);
		};
		renderWithProviders(<Harness />);
		fireEvent.click(screen.getByRole("button"));
		expect(screen.queryByRole("button")).toBeNull();
	});

	it("renders nothing without a previous assessment", () => {
		renderWithProviders(
			<AssessmentSuggestion previous="  " current="" onUse={vi.fn()} />,
		);
		expect(screen.queryByRole("button")).toBeNull();
	});
});
