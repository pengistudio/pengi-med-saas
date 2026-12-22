import { Card, Text } from "@pengi/ui";
import { ChevronRight, FileCheck, FileText } from "lucide-react";
import React from "react";
import { Link, Navigate, useSearchParams } from "react-router";
import { getPatientById, type Patient } from "@/api/clinical-service";
import { DocumentPageHeader } from "@/components/features/medical-documents/document-page-header";
import usePermission from "@/hooks/use-permission";
import { PERMISSIONS } from "@/lib/constants";

const DOCUMENTS = [
	{
		path: "/clinical/medical-reports/create",
		permission: PERMISSIONS.MEDICAL_RECORD.PERMISSION_CREATE_MEDICAL_REPORT,
		icon: FileText,
		title: <Text uuid="clinical.medical_documents.type.report" />,
		description: <Text uuid="clinical.generate_document.report.description" />,
	},
	{
		path: "/clinical/medical-certificates/create",
		permission:
			PERMISSIONS.MEDICAL_RECORD.PERMISSION_CREATE_MEDICAL_CERTIFICATE,
		icon: FileCheck,
		title: <Text uuid="clinical.medical_documents.type.certificate" />,
		description: (
			<Text uuid="clinical.generate_document.certificate.description" />
		),
	},
];

/** Which document to generate for the patient (?patient_id=…). */
export default function GenerateDocumentPage() {
	const [searchParams] = useSearchParams();
	const patientId = Number(searchParams.get("patient_id"));
	const { checkPermission } = usePermission();
	const [patient, setPatient] = React.useState<Patient | null>(null);

	React.useEffect(() => {
		if (!patientId) return;
		getPatientById(patientId).then((res) => {
			if (res.success && res.data) setPatient(res.data);
		});
	}, [patientId]);

	const available = DOCUMENTS.filter((d) => checkPermission([d.permission]));

	if (!patientId || available.length === 0) {
		return <Navigate to="/clinical" replace />;
	}
	// With a single option there is nothing to choose.
	if (available.length === 1) {
		return (
			<Navigate to={`${available[0].path}?patient_id=${patientId}`} replace />
		);
	}

	return (
		<div className="mx-auto w-full max-w-4xl space-y-6">
			<DocumentPageHeader
				patientId={patientId}
				patient={patient}
				title="clinical.patient.generate_document"
				description="clinical.generate_document.description"
			/>
			<div className="grid grid-cols-1 gap-5 sm:grid-cols-2">
				{available.map(({ path, icon: Icon, title, description }) => (
					<Link
						key={path}
						to={`${path}?patient_id=${patientId}`}
						className="group rounded-xl outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
					>
						<Card className="h-full gap-0 p-6 transition-all group-hover:-translate-y-0.5 group-hover:shadow-lg group-hover:ring-2 group-hover:ring-primary/60 motion-reduce:transition-none">
							<div className="mb-4 flex size-12 items-center justify-center rounded-xl bg-primary/10 text-primary">
								<Icon className="size-6" />
							</div>
							<h2 className="flex items-center justify-between gap-2 text-lg font-semibold leading-snug">
								{title}
								<ChevronRight className="size-5 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5 group-hover:text-foreground" />
							</h2>
							<p className="mt-1 text-sm text-muted-foreground">
								{description}
							</p>
						</Card>
					</Link>
				))}
			</div>
		</div>
	);
}
