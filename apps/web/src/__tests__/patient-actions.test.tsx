import { useMessageStore } from "@pengi/shared";
import { UiTextProvider } from "@pengi/ui";
import { act, fireEvent, render, screen } from "@testing-library/react";
import type { ComponentType } from "react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Patient } from "@/api/clinical-service";
import { PERMISSIONS } from "@/lib/constants";

const mocks = vi.hoisted(() => ({
	granted: [] as string[],
	getPatientById: vi.fn(),
	getWhatsAppConversations: vi.fn(),
}));

vi.mock("@/api/clinical-service", () => ({
	getPatientById: mocks.getPatientById,
}));
vi.mock("@/api/whatsapp-service", () => ({
	getWhatsAppConversations: mocks.getWhatsAppConversations,
}));
vi.mock("@/hooks/use-permission", () => ({
	default: () => ({
		checkPermission: (required: string[]) =>
			required.every((p) => mocks.granted.includes(p)),
	}),
}));
vi.mock("@/components/features/patients/follow-up-dialog", () => ({
	FollowUpDialog: () => null,
}));
vi.mock("@/sections/whatsapp/template-message-dialog", () => ({
	recipientFromPatient: (p: Patient) => p,
	TemplateMessageDialog: ({ open }: { open: boolean }) =>
		open ? <p>new message dialog</p> : null,
}));

import { OpenChatButton } from "@/components/features/whatsapp/open-chat-button";
import GenerateDocumentPage from "@/pages/clincal/patient/generate-document";
import { patientColumns } from "@/sections/columns/clinical/patient-columns";

const {
	PERMISSION_CREATE_MEDICAL_RECORD: CREATE_RECORD,
	PERMISSION_CREATE_PATIENT: CREATE_PATIENT,
	PERMISSION_CREATE_MEDICAL_REPORT: CREATE_REPORT,
	PERMISSION_CREATE_MEDICAL_CERTIFICATE: CREATE_CERTIFICATE,
} = PERMISSIONS.MEDICAL_RECORD;

const patient = {
	ID: 7,
	first_name: "Ana",
	last_name: "Mora",
	document: "0102030405",
	phone: "0999999999",
} as Patient;

function Location() {
	const { pathname, search } = useLocation();
	return <p data-testid="location">{pathname + search}</p>;
}

function renderAt(url: string, element: React.ReactElement) {
	return render(
		<UiTextProvider value={{ textGet: (key) => key }}>
			<MemoryRouter initialEntries={[url]}>
				<Location />
				<Routes>
					<Route path={url.split("?")[0]} element={element} />
					<Route path="*" element={null} />
				</Routes>
			</MemoryRouter>
		</UiTextProvider>,
	);
}

const location = () => screen.getByTestId("location").textContent;

beforeEach(() => {
	act(() => {
		useMessageStore.setState({ lang: "en", messages: {} });
	});
	mocks.granted = [];
	mocks.getPatientById.mockResolvedValue({ success: true, data: patient });
	mocks.getWhatsAppConversations.mockResolvedValue({
		success: true,
		data: { items: [] },
	});
});

describe("GenerateDocumentPage", () => {
	const url = "/clinical/medical-documents/create";

	it("offers both documents for the patient", async () => {
		mocks.granted = [CREATE_REPORT, CREATE_CERTIFICATE];
		renderAt(`${url}?patient_id=7`, <GenerateDocumentPage />);

		expect(await screen.findByText("Ana Mora")).toBeInTheDocument();
		expect(
			screen.getAllByRole("link").map((link) => link.getAttribute("href")),
		).toEqual([
			"/clinical/medical-reports/create?patient_id=7",
			"/clinical/medical-certificates/create?patient_id=7",
		]);
	});

	it("goes straight to the only document the user can create", async () => {
		mocks.granted = [CREATE_CERTIFICATE];
		renderAt(`${url}?patient_id=7`, <GenerateDocumentPage />);

		await vi.waitFor(() =>
			expect(location()).toBe(
				"/clinical/medical-certificates/create?patient_id=7",
			),
		);
	});

	it("goes back to the list without a patient or without permissions", async () => {
		mocks.granted = [CREATE_REPORT, CREATE_CERTIFICATE];
		const { unmount } = renderAt(url, <GenerateDocumentPage />);
		await vi.waitFor(() => expect(location()).toBe("/clinical"));
		unmount();

		mocks.granted = [];
		renderAt(`${url}?patient_id=7`, <GenerateDocumentPage />);
		await vi.waitFor(() => expect(location()).toBe("/clinical"));
	});
});

describe("patient row actions", () => {
	const Actions = patientColumns.find((c) => c.id === "actions")
		?.cell as unknown as ComponentType<{ row: { original: Patient } }>;
	const renderRow = () =>
		renderAt("/clinical", <Actions row={{ original: patient }} />);

	it("starts a consultation from the + button", () => {
		mocks.granted = [CREATE_RECORD];
		renderRow();
		fireEvent.click(
			screen.getByRole("button", { name: /clinical\.medical_record\.new/ }),
		);
		expect(location()).toBe("/clinical/medical-records/create?patient_id=7");
	});

	it("hides the + from whoever can only register patients", () => {
		mocks.granted = [CREATE_PATIENT];
		renderRow();
		expect(
			screen.queryByRole("button", { name: /clinical\.medical_record\.new/ }),
		).toBeNull();
	});

	it("has one generate item that opens the chooser", async () => {
		mocks.granted = [CREATE_CERTIFICATE];
		renderRow();
		fireEvent.click(
			screen.getByRole("button", { name: /table\.button\.open_menu/ }),
		);
		fireEvent.click(
			await screen.findByText(/clinical\.patient\.generate_document$/),
		);
		expect(location()).toBe("/clinical/medical-documents/create?patient_id=7");
	});
});

describe("OpenChatButton", () => {
	it("goes straight to WhatsApp without the inbox", () => {
		const onOpenExternal = vi.fn();
		renderAt(
			"/patient",
			<OpenChatButton patient={patient} onOpenExternal={onOpenExternal} />,
		);
		fireEvent.click(screen.getByRole("button"));
		expect(onOpenExternal).toHaveBeenCalledOnce();
	});

	it("keeps the new-message dialog open after the menu closes", async () => {
		mocks.granted = [PERMISSIONS.WHATSAPP.PERMISSION_USE_WHATSAPP_INBOX];
		renderAt(
			"/patient",
			<OpenChatButton patient={patient} onOpenExternal={vi.fn()} />,
		);
		await act(async () => {});
		fireEvent.click(screen.getByRole("button"));
		fireEvent.click(await screen.findByText("whatsapp.patient.write"));
		expect(await screen.findByText("new message dialog")).toBeInTheDocument();
	});
});
