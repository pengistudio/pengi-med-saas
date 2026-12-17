import { useText } from "@pengi/shared";
import {
	Button,
	Card,
	CardContent,
	CardDescription,
	CardHeader,
	CardTitle,
	Input,
	Label,
	Select,
	SelectContent,
	SelectItem,
	SelectTrigger,
	SelectValue,
	Spinner,
} from "@pengi/ui";
import React from "react";
import { type Doctor, getDoctors } from "@/api/doctors-service";
import type {
	ImportDefaults,
	ImportInspection,
	ImportKind,
	ImportMapping,
} from "@/api/import-service";
import { useImportLabels } from "@/components/features/import/labels";

/** The select can't hold an empty value. */
const NONE = "none";

interface MappingStepProps {
	kind: ImportKind;
	inspection: ImportInspection;
	mapping: ImportMapping;
	onMappingChange: (mapping: ImportMapping) => void;
	defaults: ImportDefaults;
	onDefaultsChange: (defaults: ImportDefaults) => void;
	busy: boolean;
	onBack: () => void;
	onContinue: () => void;
}

export function MappingStep({
	kind,
	inspection,
	mapping,
	onMappingChange,
	defaults,
	onDefaultsChange,
	busy,
	onBack,
	onContinue,
}: MappingStepProps) {
	const { textGet } = useText();
	const { translate } = useImportLabels();
	const [doctors, setDoctors] = React.useState<Doctor[]>([]);

	React.useEffect(() => {
		if (kind !== "records") return;
		// Optional field: without the list the file imports with no doctor.
		getDoctors({ active: true, notifyError: false }).then((res) => {
			if (res.success) setDoctors(res.data ?? []);
		});
	}, [kind]);

	const columnLabel = (index: number) =>
		inspection.headers[index] ||
		textGet("clinical.import.mapping.column_number", { number: index + 1 });

	const missing = inspection.fields.some(
		(field) =>
			field.required &&
			mapping[field.key] === undefined &&
			!(field.key === "institution" && defaults.institution?.trim()),
	);

	function setColumn(key: string, value: string) {
		const next = { ...mapping };
		if (value === NONE) delete next[key];
		else next[key] = Number(value);
		onMappingChange(next);
	}

	const doctorName = doctors.find(
		(d) => d.ID === defaults.doctor_id,
	)?.full_name;

	return (
		<Card>
			<CardHeader>
				<CardTitle>{textGet("clinical.import.step.mapping")}</CardTitle>
				<CardDescription>
					{textGet("clinical.import.mapping.description", {
						total: inspection.total_rows,
					})}
				</CardDescription>
			</CardHeader>
			<CardContent className="space-y-6">
				<div className="grid gap-4 sm:grid-cols-2">
					{inspection.fields.map((field) => {
						const column = mapping[field.key];
						const id = `import-field-${field.key}`;
						const example =
							column === undefined ? "" : inspection.sample[0]?.[column];
						return (
							<div key={field.key} className="min-w-0 space-y-1.5">
								<Label htmlFor={id}>
									{translate(field.label_key)}
									{field.required && (
										<span className="text-destructive"> *</span>
									)}
								</Label>
								<Select
									value={column === undefined ? NONE : String(column)}
									onValueChange={(value) =>
										setColumn(field.key, String(value ?? NONE))
									}
								>
									<SelectTrigger id={id} className="w-full">
										<SelectValue>
											{column === undefined
												? textGet("clinical.import.mapping.none")
												: columnLabel(column)}
										</SelectValue>
									</SelectTrigger>
									<SelectContent>
										<SelectItem value={NONE}>
											{textGet("clinical.import.mapping.none")}
										</SelectItem>
										{inspection.headers.map((_, index) => (
											<SelectItem key={index} value={String(index)}>
												{columnLabel(index)}
											</SelectItem>
										))}
									</SelectContent>
								</Select>
								{example && (
									<p className="truncate text-xs text-muted-foreground">
										{textGet("clinical.import.mapping.example", {
											value: example,
										})}
									</p>
								)}
							</div>
						);
					})}
				</div>

				{kind === "patients" ? (
					<div className="max-w-sm space-y-1.5">
						<Label htmlFor="import-default-institution">
							{textGet("clinical.import.defaults.institution")}
						</Label>
						<Input
							id="import-default-institution"
							value={defaults.institution ?? ""}
							onChange={(event) =>
								onDefaultsChange({ institution: event.target.value })
							}
						/>
						<p className="text-xs text-muted-foreground">
							{textGet("clinical.import.defaults.institution.help")}
						</p>
					</div>
				) : (
					doctors.length > 0 && (
						<div className="max-w-sm space-y-1.5">
							<Label htmlFor="import-default-doctor">
								{textGet("clinical.import.defaults.doctor")}
							</Label>
							<Select
								value={defaults.doctor_id ? String(defaults.doctor_id) : NONE}
								onValueChange={(value) =>
									onDefaultsChange(
										value && value !== NONE ? { doctor_id: Number(value) } : {},
									)
								}
							>
								<SelectTrigger id="import-default-doctor" className="w-full">
									<SelectValue>
										{doctorName ??
											textGet("clinical.import.defaults.no_doctor")}
									</SelectValue>
								</SelectTrigger>
								<SelectContent>
									<SelectItem value={NONE}>
										{textGet("clinical.import.defaults.no_doctor")}
									</SelectItem>
									{doctors.map((doctor) => (
										<SelectItem key={doctor.ID} value={String(doctor.ID)}>
											{doctor.full_name}
										</SelectItem>
									))}
								</SelectContent>
							</Select>
						</div>
					)
				)}

				<p className="text-sm text-muted-foreground">
					{kind === "patients"
						? textGet("clinical.import.mapping.unmapped.patients")
						: textGet("clinical.import.mapping.unmapped.records")}
				</p>

				<div className="flex justify-between gap-2">
					<Button type="button" variant="outline" onClick={onBack}>
						{textGet("clinical.import.back")}
					</Button>
					<Button type="button" disabled={missing || busy} onClick={onContinue}>
						{busy && <Spinner className="mr-2" />}
						{textGet("clinical.import.continue")}
					</Button>
				</div>
			</CardContent>
		</Card>
	);
}
