package role_data

// Canonical global role names. Roles are a fixed catalog shared by every
// tenant — not created per-company. See migrations DB20260708_1/DB20260708_2.
const (
	RoleAdmin         = "admin"
	RoleDoctor        = "doctor"
	RoleRecepcionista = "recepcionista"
	RoleContador      = "contador"
)

// CanonicalRoles lists every role that should be selectable/assignable.
// Used to filter out legacy "moderator"/"user" placeholder rows wherever
// roles are listed or validated (team invites, role reassignment).
var CanonicalRoles = []string{RoleAdmin, RoleDoctor, RoleRecepcionista, RoleContador}

// RolePermissionMatrix maps each non-admin canonical role to the permission
// IDs it should hold. admin is intentionally omitted — it always gets every
// Permission row that exists, matching the existing repo convention that new
// permission catalogs auto-wire to admin.
var RolePermissionMatrix = map[string][]string{
	RoleDoctor: {
		"READ_PATIENT", "CREATE_PATIENT", "UPDATE_PATIENT",
		"READ_MEDICAL_RECORD", "CREATE_MEDICAL_RECORD", "UPDATE_MEDICAL_RECORD", "DELETE_MEDICAL_RECORD",
		"UPDATE_PRESCRIPTION", "DOWNLOAD_PATIENT_REPORT",
		"CREATE_MEDICAL_REPORT", "CREATE_MEDICAL_CERTIFICATE", "SIGN_MEDICAL_DOCUMENT",
		"READ_PATIENT_ATTACHMENT", "UPLOAD_PATIENT_ATTACHMENT", "DELETE_PATIENT_ATTACHMENT",
		"READ_EXAM_ORDER", "CREATE_EXAM_ORDER", "UPLOAD_EXAM_RESULTS", "REVIEW_EXAM_RESULTS", "MANAGE_EXAM_CATALOG",
		"READ_APPOINTMENT", "MANAGE_APPOINTMENT", "RECORD_VITAL_SIGNS",
		"USE_WHATSAPP_INBOX",
		"MANAGE_APPOINTMENT_REQUESTS", // approves the appointments patients ask for in the portal
		"READ_KANBAN", "CREATE_KANBAN", "UPDATE_KANBAN",
		"USE_AI_SUMMARY", "USE_AI_SCRIBE", // AI drafts the doctor reviews (plan + clinic opt-in)
	},
	RoleRecepcionista: {
		"READ_PATIENT", "CREATE_PATIENT", "UPDATE_PATIENT",
		"UPLOAD_PATIENT_ATTACHMENT", // brings in the patient's papers without seeing clinical files
		"READ_EXAM_ORDER", "UPLOAD_EXAM_RESULTS",
		"READ_APPOINTMENT", "MANAGE_APPOINTMENT", "RECORD_VITAL_SIGNS", // agenda, waiting room and triage
		"USE_WHATSAPP_INBOX",          // answers patients from the clinic's WhatsApp number
		"MANAGE_APPOINTMENT_REQUESTS", // approves the appointments patients ask for in the portal
		"READ_BILLING", "CREATE_BILLING", "UPDATE_BILLING",
		"SEND_SRI_DOCUMENT", // sends what it bills to the SRI; the signature stays with contador/admin
		"READ_KANBAN", "CREATE_KANBAN", "UPDATE_KANBAN",
		"READ_CASH", "CREATE_PAYMENT", "MANAGE_CASH_SESSION", // runs the cash desk; voids and cash out stay with admin
	},
	RoleContador: {
		"READ_BILLING", "CREATE_BILLING", "UPDATE_BILLING", "DELETE_BILLING", "MANAGE_SRI_SETTINGS", "SEND_SRI_DOCUMENT",
		"READ_PATIENT",
		"READ_CASH", // reviews sessions and closing reports
	},
}

// IsCanonicalRole reports whether roleName is one of the fixed catalog roles.
func IsCanonicalRole(roleName string) bool {
	for _, r := range CanonicalRoles {
		if r == roleName {
			return true
		}
	}
	return false
}
