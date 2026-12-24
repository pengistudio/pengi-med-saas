import { createElement, lazy } from "react";
import { createBrowserRouter, Outlet, type RouteObject } from "react-router";
import CheckPermission from "@/components/custom/check-permission";
import CheckAuth from "@/contexts/check-auth";
import { PERMISSIONS } from "@/lib/constants";
import { isDev } from "@/lib/env";
import ErrorPage from "@/pages/error/error-page";
import { DashboardLayout } from "@/sections/template/dashboard-template";

const CustomerList = lazy(() => import("@/pages/billing/customer-list"));
const CreateCustomerPage = lazy(
	() => import("@/pages/billing/create-customer"),
);
const EditCustomerPage = lazy(() => import("@/pages/billing/edit-customer"));
const CatalogItemList = lazy(() => import("@/pages/billing/catalog-item-list"));
const CreateCatalogItemPage = lazy(
	() => import("@/pages/billing/create-catalog-item"),
);
const CreateInvoicePage = lazy(() => import("@/pages/billing/create-invoice"));
const CreateCreditNotePage = lazy(
	() => import("@/pages/billing/create-credit-note"),
);
const CreditNoteListPage = lazy(
	() => import("@/pages/billing/credit-note-list"),
);
const CreateDebitNotePage = lazy(
	() => import("@/pages/billing/create-debit-note"),
);
const DebitNoteListPage = lazy(() => import("@/pages/billing/debit-note-list"));
const EditCatalogItemPage = lazy(
	() => import("@/pages/billing/edit-catalog-item"),
);
const InvoiceListPage = lazy(() => import("@/pages/billing/invoice-list"));
const SriSettingsPage = lazy(() => import("@/pages/billing/sri-settings"));
const AppointmentsPage = lazy(
	() => import("@/pages/clincal/appointments/appointments"),
);
const CreateMedicalRecordPage = lazy(
	() => import("@/pages/clincal/patient/create-medical-record"),
);
const CreatePatientPage = lazy(
	() => import("@/pages/clincal/patient/create-patient"),
);
const EditPatientPage = lazy(
	() => import("@/pages/clincal/patient/edit-patient"),
);
const GenerateDocumentPage = lazy(
	() => import("@/pages/clincal/patient/generate-document"),
);
const GenerateMedicalReportPage = lazy(
	() => import("@/pages/clincal/patient/generate-medical-report"),
);
const GenerateMedicalCertificatePage = lazy(
	() => import("@/pages/clincal/patient/generate-medical-certificate"),
);
const MedicalDocumentsListPage = lazy(
	() => import("@/pages/clincal/patient/medical-documents-list"),
);
const MedicalRecords = lazy(
	() => import("@/pages/clincal/patient/medical-record-list"),
);
const ImportDataPage = lazy(
	() => import("@/pages/clincal/patient/import-data"),
);
const Clinical = lazy(() => import("@/pages/clincal/patient/patient-list"));
const UpdateMedicalRecordPage = lazy(
	() => import("@/pages/clincal/patient/update-medical-record"),
);
const ViewMedicalRecordPage = lazy(
	() => import("@/pages/clincal/patient/view-medical-record"),
);
const WaitingRoomPage = lazy(
	() => import("@/pages/clincal/waiting-room/waiting-room"),
);
const WaitingRoomDisplayPage = lazy(
	() => import("@/pages/clincal/waiting-room/waiting-room-display"),
);
const WaitlistPage = lazy(() => import("@/pages/clincal/waitlist/waitlist"));
const PairDisplayPage = lazy(() => import("@/pages/display/pair"));
const Home = lazy(() => import("@/pages/home/home"));
const KanbanPage = lazy(() => import("@/pages/kanban/kanban-page"));
const LoginEnvironments = lazy(
	() => import("@/pages/login/login-environments"),
);
const CreateCompanyPage = lazy(
	() => import("@/pages/companies/create-company-page"),
);
const Login = lazy(() => import("@/pages/login/login-page"));
const Profile = lazy(() => import("@/pages/profile/profile"));
const NotificationsPage = lazy(
	() => import("@/pages/notifications/notifications-page"),
);
const ForgotPasswordPage = lazy(
	() => import("@/pages/forgot-password/forgot-password-page"),
);
const ResetPasswordPage = lazy(
	() => import("@/pages/reset-password/reset-password-page"),
);
const SettingsPage = lazy(() => import("@/pages/settings/settings-page"));
const Signup = lazy(() => import("@/pages/signup/signup-page"));
const TeamPage = lazy(() => import("@/pages/team/team-page"));
const AuditLogPage = lazy(() => import("@/pages/audit/audit-log-page"));
const AppointmentRequestListPage = lazy(
	() => import("@/pages/appointment-requests/appointment-request-list"),
);
const DoctorListPage = lazy(() => import("@/pages/doctors/doctor-list"));
const CreateDoctorPage = lazy(() => import("@/pages/doctors/create-doctor"));
const EditDoctorPage = lazy(() => import("@/pages/doctors/edit-doctor"));
const MySubscriptionPage = lazy(
	() => import("@/pages/subscription/my-subscription-page"),
);
const PrivacyPage = lazy(() => import("@/pages/privacy/privacy-page"));
const RegisterPage = lazy(() => import("@/pages/register/register-page"));
const VerifyEmailPage = lazy(
	() => import("@/pages/verify-email/verify-email-page"),
);

const ExamOrderListPage = lazy(
	() => import("@/pages/clincal/exam-orders/exam-order-list"),
);
const ExamOrderDetailPage = lazy(
	() => import("@/pages/clincal/exam-orders/exam-order-detail"),
);
const ExamOrderEditorPage = lazy(
	() => import("@/pages/clincal/exam-orders/exam-order-editor"),
);
const AgendaSettingsPage = lazy(
	() => import("@/pages/settings/agenda-settings"),
);
const ExamCatalogSettingsPage = lazy(
	() => import("@/pages/settings/exam-catalog-settings"),
);
const PortalSettingsPage = lazy(
	() => import("@/pages/settings/portal-settings"),
);
const WhatsAppSettingsPage = lazy(
	() => import("@/pages/settings/whatsapp-settings-page"),
);
const WhatsAppPage = lazy(() => import("@/pages/whatsapp/whatsapp-page"));
const ReportsPage = lazy(() => import("@/pages/reports/reports-page"));
const CashPage = lazy(() => import("@/pages/cash/cash-page"));
const CashHistoryPage = lazy(() => import("@/pages/cash/cash-history"));
const CashSessionDetailPage = lazy(
	() => import("@/pages/cash/cash-session-detail"),
);

// Its own group (not under /clinical, which requires READ_PATIENT): whoever
// uploads results may only have the exam order permissions. The results
// notification links to /clinical/exam-orders/:id.
const examOrderRoutes: RouteObject = {
	path: "/clinical/exam-orders",
	element: (
		<CheckPermission
			feature="clinical"
			permissions={[PERMISSIONS.EXAM_ORDERS.PERMISSION_READ_EXAM_ORDER]}
		/>
	),
	children: [
		{
			index: true,
			element: (
				<CheckPermission
					permissions={[PERMISSIONS.EXAM_ORDERS.PERMISSION_READ_EXAM_ORDER]}
				>
					<ExamOrderListPage />
				</CheckPermission>
			),
		},
		{
			path: "new",
			element: (
				<CheckPermission
					permissions={[PERMISSIONS.EXAM_ORDERS.PERMISSION_CREATE_EXAM_ORDER]}
				>
					<ExamOrderEditorPage />
				</CheckPermission>
			),
		},
		{
			path: ":id",
			element: (
				<CheckPermission
					permissions={[PERMISSIONS.EXAM_ORDERS.PERMISSION_READ_EXAM_ORDER]}
				>
					<ExamOrderDetailPage />
				</CheckPermission>
			),
		},
		{
			path: ":id/edit",
			element: (
				<CheckPermission
					permissions={[PERMISSIONS.EXAM_ORDERS.PERMISSION_CREATE_EXAM_ORDER]}
				>
					<ExamOrderEditorPage />
				</CheckPermission>
			),
		},
	],
};

const clinicalRoutes: RouteObject = {
	path: "/clinical",
	element: (
		<CheckPermission
			feature="clinical"
			permissions={[PERMISSIONS.MEDICAL_RECORD.PERMISSION_READ_PATIENT]}
		/>
	),
	children: [
		{ index: true, element: <Clinical /> },
		{
			path: "import",
			element: (
				<CheckPermission
					permissions={[
						PERMISSIONS.MEDICAL_RECORD.PERMISSION_IMPORT_PATIENT_DATA,
					]}
				>
					<ImportDataPage />
				</CheckPermission>
			),
		},
		{
			path: "create",
			element: (
				<CheckPermission
					permissions={[PERMISSIONS.MEDICAL_RECORD.PERMISSION_CREATE_PATIENT]}
				>
					<CreatePatientPage />
				</CheckPermission>
			),
		},
		{
			path: "edit/:id",
			element: (
				<CheckPermission
					permissions={[PERMISSIONS.MEDICAL_RECORD.PERMISSION_UPDATE_PATIENT]}
				>
					<EditPatientPage />
				</CheckPermission>
			),
		},
		{
			path: "medical-records/create",
			element: (
				<CheckPermission
					permissions={[
						PERMISSIONS.MEDICAL_RECORD.PERMISSION_CREATE_MEDICAL_RECORD,
					]}
				>
					<CreateMedicalRecordPage />
				</CheckPermission>
			),
		},
		{
			path: "medical-records/:patientId",
			element: (
				<CheckPermission
					permissions={[
						PERMISSIONS.MEDICAL_RECORD.PERMISSION_READ_MEDICAL_RECORD,
					]}
				>
					<MedicalRecords />
				</CheckPermission>
			),
		},
		{
			path: "medical-records/view/:id",
			element: (
				<CheckPermission
					permissions={[
						PERMISSIONS.MEDICAL_RECORD.PERMISSION_READ_MEDICAL_RECORD,
					]}
				>
					<ViewMedicalRecordPage />
				</CheckPermission>
			),
		},
		{
			path: "medical-records/update/:id",
			element: (
				<CheckPermission
					permissions={[
						PERMISSIONS.MEDICAL_RECORD.PERMISSION_UPDATE_MEDICAL_RECORD,
					]}
				>
					<UpdateMedicalRecordPage />
				</CheckPermission>
			),
		},
		{
			path: "medical-reports/create",
			element: (
				<CheckPermission
					permissions={[
						PERMISSIONS.MEDICAL_RECORD.PERMISSION_CREATE_MEDICAL_REPORT,
					]}
				>
					<GenerateMedicalReportPage />
				</CheckPermission>
			),
		},
		{
			path: "medical-certificates/create",
			element: (
				<CheckPermission
					permissions={[
						PERMISSIONS.MEDICAL_RECORD.PERMISSION_CREATE_MEDICAL_CERTIFICATE,
					]}
				>
					<GenerateMedicalCertificatePage />
				</CheckPermission>
			),
		},
		{
			path: "medical-documents",
			element: <MedicalDocumentsListPage />,
		},
		{
			// Needs either create permission, so the page itself checks them.
			path: "medical-documents/create",
			element: <GenerateDocumentPage />,
		},
		{
			path: "appointments",
			element: (
				<CheckPermission
					permissions={[PERMISSIONS.APPOINTMENTS.PERMISSION_READ_APPOINTMENT]}
				>
					<AppointmentsPage />
				</CheckPermission>
			),
		},
		{
			path: "waiting-room",
			element: (
				<CheckPermission
					permissions={[PERMISSIONS.APPOINTMENTS.PERMISSION_READ_APPOINTMENT]}
				>
					<WaitingRoomPage />
				</CheckPermission>
			),
		},
		{
			path: "waitlist",
			element: (
				<CheckPermission
					permissions={[PERMISSIONS.APPOINTMENTS.PERMISSION_READ_APPOINTMENT]}
				>
					<WaitlistPage />
				</CheckPermission>
			),
		},
	],
};

const billingRoutes: RouteObject = {
	path: "/billing",
	element: (
		<CheckPermission
			feature="billing"
			permissions={[PERMISSIONS.BILLING.PERMISSION_READ_BILLING]}
		/>
	),
	children: [
		{ index: true, element: <InvoiceListPage /> },
		{
			path: "create",
			element: (
				<CheckPermission
					permissions={[PERMISSIONS.BILLING.PERMISSION_CREATE_BILLING]}
				>
					<CreateInvoicePage />
				</CheckPermission>
			),
		},
		{
			path: "settings",
			element: (
				<CheckPermission
					permissions={[PERMISSIONS.BILLING.PERMISSION_MANAGE_SRI_SETTINGS]}
				>
					<SriSettingsPage />
				</CheckPermission>
			),
		},
		{
			path: "credit-notes",
			element: (
				<CheckPermission
					permissions={[PERMISSIONS.BILLING.PERMISSION_READ_BILLING]}
				>
					<CreditNoteListPage />
				</CheckPermission>
			),
		},
		{
			path: "credit-notes/create",
			element: (
				<CheckPermission
					permissions={[PERMISSIONS.BILLING.PERMISSION_CREATE_BILLING]}
				>
					<CreateCreditNotePage />
				</CheckPermission>
			),
		},
		{
			path: "debit-notes",
			element: (
				<CheckPermission
					permissions={[PERMISSIONS.BILLING.PERMISSION_READ_BILLING]}
				>
					<DebitNoteListPage />
				</CheckPermission>
			),
		},
		{
			path: "debit-notes/create",
			element: (
				<CheckPermission
					permissions={[PERMISSIONS.BILLING.PERMISSION_CREATE_BILLING]}
				>
					<CreateDebitNotePage />
				</CheckPermission>
			),
		},
		{
			path: "catalog-items",
			element: (
				<CheckPermission
					permissions={[PERMISSIONS.BILLING.PERMISSION_READ_BILLING]}
				>
					<CatalogItemList />
				</CheckPermission>
			),
		},
		{
			path: "catalog-items/create",
			element: (
				<CheckPermission
					permissions={[PERMISSIONS.BILLING.PERMISSION_CREATE_BILLING]}
				>
					<CreateCatalogItemPage />
				</CheckPermission>
			),
		},
		{
			path: "catalog-items/edit/:id",
			element: (
				<CheckPermission
					permissions={[PERMISSIONS.BILLING.PERMISSION_UPDATE_BILLING]}
				>
					<EditCatalogItemPage />
				</CheckPermission>
			),
		},
		{
			path: "customers",
			element: (
				<CheckPermission
					permissions={[PERMISSIONS.BILLING.PERMISSION_READ_BILLING]}
				>
					<CustomerList />
				</CheckPermission>
			),
		},
		{
			path: "customers/create",
			element: (
				<CheckPermission
					permissions={[PERMISSIONS.BILLING.PERMISSION_CREATE_BILLING]}
				>
					<CreateCustomerPage />
				</CheckPermission>
			),
		},
		{
			path: "customers/edit/:id",
			element: (
				<CheckPermission
					permissions={[PERMISSIONS.BILLING.PERMISSION_UPDATE_BILLING]}
				>
					<EditCustomerPage />
				</CheckPermission>
			),
		},
	],
};

const doctorRoutes: RouteObject = {
	path: "/doctors",
	element: (
		<CheckPermission
			permissions={[PERMISSIONS.DOCTORS.PERMISSION_MANAGE_DOCTORS]}
		/>
	),
	children: [
		{ index: true, element: <DoctorListPage /> },
		{ path: "create", element: <CreateDoctorPage /> },
		{ path: "edit/:id", element: <EditDoctorPage /> },
	],
};

const readCash = [PERMISSIONS.CASH.PERMISSION_READ_CASH];
const cashRoutes: RouteObject = {
	path: "/cash",
	element: <CheckPermission feature="cash" permissions={readCash} />,
	children: [
		{
			index: true,
			element: (
				<CheckPermission permissions={readCash}>
					<CashPage />
				</CheckPermission>
			),
		},
		{
			path: "history",
			element: (
				<CheckPermission permissions={readCash}>
					<CashHistoryPage />
				</CheckPermission>
			),
		},
		{
			path: "sessions/:id",
			element: (
				<CheckPermission permissions={readCash}>
					<CashSessionDetailPage />
				</CheckPermission>
			),
		},
	],
};

const readReports = [PERMISSIONS.REPORTS.PERMISSION_READ_REPORTS];
const reportsRoutes: RouteObject = {
	path: "/reports",
	element: <CheckPermission feature="reports" permissions={readReports} />,
	children: [
		{
			index: true,
			element: (
				<CheckPermission permissions={readReports}>
					<ReportsPage />
				</CheckPermission>
			),
		},
	],
};

const routes: RouteObject[] = [
	clinicalRoutes,
	examOrderRoutes,
	billingRoutes,
	doctorRoutes,
	cashRoutes,
	reportsRoutes,
];

// Dev-only routes. The lazy import sits inside the DEV branch so production
// builds drop the route and the chunk entirely (verified: no gallery chunk).
const devRoutes: RouteObject[] = isDev
	? [
			{
				path: "/dev/illustrations",
				element: createElement(
					lazy(() => import("@/pages/dev/illustration-gallery")),
				),
			},
			{
				path: "/dev/waiting-room",
				element: createElement(
					lazy(
						() => import("@/pages/dev/waiting-room-pilot/waiting-room-pilot"),
					),
				),
			},
		]
	: [];

const router = createBrowserRouter([
	{
		element: <Outlet />,
		errorElement: <ErrorPage />,
		children: [
			...devRoutes,
			{
				path: "/login",
				element: <Login />,
			},
			{
				path: "/login/environments",
				element: <LoginEnvironments />,
			},
			{
				path: "/companies/new",
				element: <CreateCompanyPage />,
			},
			{
				path: "/signup",
				element: <Signup />,
			},
			{
				path: "/register",
				element: <RegisterPage />,
			},
			{
				path: "/verify-email",
				element: <VerifyEmailPage />,
			},
			{
				path: "/forgot-password",
				element: <ForgotPasswordPage />,
			},
			{
				path: "/reset-password",
				element: <ResetPasswordPage />,
			},
			{
				element: (
					<CheckAuth>
						<DashboardLayout />
					</CheckAuth>
				),
				children: [
					{
						path: "/",
						element: <Home />,
					},
					{
						path: "/profile",
						element: <Profile />,
					},
					{
						path: "/settings",
						element: <SettingsPage />,
					},
					{
						path: "/settings/exam-catalog",
						element: (
							<CheckPermission
								permissions={[
									PERMISSIONS.EXAM_ORDERS.PERMISSION_MANAGE_EXAM_CATALOG,
								]}
							>
								<ExamCatalogSettingsPage />
							</CheckPermission>
						),
					},
					{
						path: "/settings/agenda",
						element: (
							<CheckPermission
								permissions={[PERMISSIONS.DOCTORS.PERMISSION_MANAGE_DOCTORS]}
							>
								<AgendaSettingsPage />
							</CheckPermission>
						),
					},
					{
						path: "/notifications",
						element: <NotificationsPage />,
					},
					{
						path: "/settings/whatsapp",
						element: (
							<CheckPermission
								feature="whatsapp"
								permissions={[PERMISSIONS.WHATSAPP.PERMISSION_MANAGE_WHATSAPP]}
							>
								<WhatsAppSettingsPage />
							</CheckPermission>
						),
					},
					{
						path: "/settings/portal",
						element: (
							<CheckPermission
								feature="patient_portal"
								featureOptIn
								permissions={[
									PERMISSIONS.PATIENT_PORTAL.PERMISSION_MANAGE_PATIENT_PORTAL,
								]}
							>
								<PortalSettingsPage />
							</CheckPermission>
						),
					},
					{
						path: "/whatsapp",
						element: (
							<CheckPermission
								feature="whatsapp"
								permissions={[
									PERMISSIONS.WHATSAPP.PERMISSION_USE_WHATSAPP_INBOX,
								]}
							>
								<WhatsAppPage />
							</CheckPermission>
						),
					},
					{
						path: "/team",
						element: (
							<CheckPermission
								permissions={[PERMISSIONS.TEAM.PERMISSION_READ_TEAM]}
							>
								<TeamPage />
							</CheckPermission>
						),
					},
					{
						path: "/audit",
						element: (
							<CheckPermission
								permissions={[PERMISSIONS.AUDIT.PERMISSION_READ_AUDIT_LOG]}
							>
								<AuditLogPage />
							</CheckPermission>
						),
					},
					{
						path: "/appointment-requests",
						element: (
							<CheckPermission
								permissions={[
									PERMISSIONS.PATIENT_PORTAL
										.PERMISSION_MANAGE_APPOINTMENT_REQUESTS,
								]}
							>
								<AppointmentRequestListPage />
							</CheckPermission>
						),
					},
					{
						path: "/tasks",
						element: (
							<CheckPermission
								feature="kanban"
								permissions={[PERMISSIONS.KANBAN.PERMISSION_READ_KANBAN]}
							>
								<KanbanPage />
							</CheckPermission>
						),
					},
					{
						path: "/subscription",
						element: <MySubscriptionPage />,
					},
					{
						path: "/privacy",
						element: <PrivacyPage />,
					},
					...routes,
				],
			},
			{
				path: "/display/waiting-room",
				element: <WaitingRoomDisplayPage />,
			},
			{
				path: "/display/pair",
				element: <PairDisplayPage />,
			},
		],
	},
]);

export { router };
