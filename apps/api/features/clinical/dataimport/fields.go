// Package dataimport reads the Excel/CSV files a clinic imports (patients and
// past consultations) and turns their cells into values: the file reader, the
// target fields of each kind, the column suggestion and the cell parsers
// (dates, documents, numbers). Validating rows against the database is the
// handler's job (features/clinical/handlers/import-*.go).
package dataimport

// Target field keys. A Mapping sends each one to a column index.
const (
	FieldDocument    = "document"
	FieldFirstName   = "first_name"
	FieldLastName    = "last_name"
	FieldInstitution = "institution"
	FieldPhone       = "phone"
	FieldEmail       = "email"
	FieldBirthDate   = "birth_date"
	FieldGender      = "gender"
	FieldInsurance   = "insurance"
	FieldAllergies   = "allergies"
	FieldAPP         = "app"
	FieldAPF         = "apf"
	FieldAPQX        = "apqx"
	FieldNotes       = "notes"

	FieldDate          = "date"
	FieldMotive        = "motive"
	FieldSubjective    = "subjective"
	FieldObjective     = "objective"
	FieldDiagnosis     = "diagnosis"
	FieldPlan          = "plan"
	FieldPrescription  = "prescription"
	FieldObservation   = "observation"
	FieldWeight        = "weight"
	FieldHeight        = "height"
	FieldBloodPressure = "blood_pressure"
	FieldTemperature   = "temperature"
	FieldHeartRate     = "heart_rate"
	FieldO2Saturation  = "o2_saturation"
)

// Field is a target of the column mapping.
type Field struct {
	Key      string `json:"key"`
	LabelKey string `json:"label_key"` // i18n key of its name
	Required bool   `json:"required"`
	// synonyms are header names (normalized, see normalizeHeader) that
	// suggest this field.
	synonyms []string
}

func field(key string, required bool, synonyms ...string) Field {
	return Field{Key: key, LabelKey: "clinical.import.field." + key, Required: required, synonyms: synonyms}
}

// Institution is required on every patient but may come from the file's
// default instead of a column, so the field itself is not Required.
var patientFields = []Field{
	field(FieldDocument, true, "cedula", "documento", "ci", "c i", "identificacion", "numero de cedula", "nro cedula", "no cedula", "cedula de identidad", "numero de documento", "nro documento", "dni", "pasaporte", "cedula pasaporte", "cedula o pasaporte", "document", "id"),
	field(FieldFirstName, true, "nombres", "nombre", "primer nombre", "nombres del paciente", "first name", "firstname", "given name"),
	field(FieldLastName, true, "apellidos", "apellido", "apellidos del paciente", "last name", "lastname", "surname"),
	field(FieldInstitution, false, "institucion", "entidad", "empresa", "institution"),
	field(FieldPhone, false, "telefono", "celular", "movil", "whatsapp", "telefono celular", "numero de telefono", "phone", "mobile"),
	field(FieldEmail, false, "correo", "email", "e mail", "correo electronico", "mail"),
	field(FieldBirthDate, false, "fecha de nacimiento", "fecha nacimiento", "nacimiento", "f nacimiento", "fec nacimiento", "fnac", "birth date", "birthdate", "date of birth", "dob"),
	field(FieldGender, false, "sexo", "genero", "gender", "sex"),
	field(FieldInsurance, false, "seguro", "aseguradora", "seguro medico", "convenio", "insurance"),
	field(FieldAllergies, false, "alergias", "alergia", "allergies"),
	field(FieldAPP, false, "app", "antecedentes personales", "antecedentes patologicos personales", "antecedentes personales patologicos", "personal medical history"),
	field(FieldAPF, false, "apf", "antecedentes familiares", "antecedentes patologicos familiares", "family medical history"),
	field(FieldAPQX, false, "apqx", "antecedentes quirurgicos", "antecedentes patologicos quirurgicos", "cirugias", "surgical history"),
	field(FieldNotes, false, "notas", "nota", "observaciones", "observacion", "comentarios", "notes"),
}

var recordFields = []Field{
	field(FieldDocument, true, "cedula", "documento", "ci", "c i", "identificacion", "numero de cedula", "nro cedula", "no cedula", "cedula de identidad", "numero de documento", "nro documento", "dni", "pasaporte", "cedula pasaporte", "cedula o pasaporte", "cedula del paciente", "document", "id"),
	field(FieldDate, true, "fecha", "fecha de consulta", "fecha consulta", "fecha de atencion", "fecha atencion", "fecha de la consulta", "date", "visit date"),
	field(FieldMotive, true, "motivo", "motivo de consulta", "motivo consulta", "motivo de la consulta", "reason", "reason for visit", "chief complaint"),
	field(FieldSubjective, false, "subjetivo", "enfermedad actual", "anamnesis", "sintomas", "subjective"),
	field(FieldObjective, false, "objetivo", "examen fisico", "exploracion fisica", "objective"),
	field(FieldDiagnosis, false, "diagnostico", "diagnosticos", "dx", "cie10", "cie 10", "codigo cie10", "diagnosis"),
	field(FieldPlan, false, "plan", "tratamiento", "plan de tratamiento", "indicaciones", "treatment"),
	field(FieldPrescription, false, "receta", "prescripcion", "medicacion", "medicamentos", "prescription"),
	field(FieldObservation, false, "observacion", "observaciones", "notas", "nota", "comentarios", "notes"),
	field(FieldWeight, false, "peso", "peso kg", "weight"),
	field(FieldHeight, false, "talla", "estatura", "altura", "talla cm", "height"),
	field(FieldBloodPressure, false, "presion arterial", "presion", "pa", "ta", "tension arterial", "blood pressure", "bp"),
	field(FieldTemperature, false, "temperatura", "temp", "temperature"),
	field(FieldHeartRate, false, "frecuencia cardiaca", "fc", "pulso", "heart rate", "hr"),
	field(FieldO2Saturation, false, "saturacion", "saturacion de oxigeno", "spo2", "sat o2", "sato2", "o2 saturation", "oxygen saturation"),
}

// Fields are the targets of a kind ("patients" or "records"); nil for any
// other kind.
func Fields(kind string) []Field {
	switch kind {
	case "patients":
		return patientFields
	case "records":
		return recordFields
	}
	return nil
}

// HasField tells whether key is a target of kind.
func HasField(kind, key string) bool {
	for _, f := range Fields(kind) {
		if f.Key == key {
			return true
		}
	}
	return false
}
