import { useText } from "@pengi/shared";
import { Button, Form, FormInput, Text } from "@pengi/ui";
import { Loader2, Save } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import * as z from "zod";
import {
	type ClinicContact,
	getClinicContact,
	updateClinicContact,
} from "@/api/tenant-service";

// Same limits as the API.
const text = (max: number) =>
	z.string().trim().max(max, "tenant.contact.too_long");

const contactSchema = z.object({
	office_address: text(300),
	city: text(100),
	contact_phone: text(50),
	contact_email: text(254).refine(
		(v) => v === "" || z.string().email().safeParse(v).success,
		"tenant.contact.email.invalid",
	),
});

type FormValues = z.infer<typeof contactSchema>;

/**
 * The clinic's contact data printed on the medical documents. The form only
 * exists once the data has loaded: saving replaces all four values, so a
 * failed load must never offer a blank form.
 */
export function ClinicContactForm() {
	const { textGet } = useText();
	const [contact, setContact] = useState<ClinicContact | null>(null);
	const [loadFailed, setLoadFailed] = useState(false);
	const [saving, setSaving] = useState(false);

	const load = useCallback(async () => {
		setLoadFailed(false);
		const res = await getClinicContact();
		if (res.success && res.data) setContact(res.data);
		else setLoadFailed(true);
	}, []);

	useEffect(() => {
		load();
	}, [load]);

	async function onSubmit(values: FormValues) {
		setSaving(true);
		try {
			const res = await updateClinicContact(values);
			if (res.success && res.data) setContact(res.data);
		} finally {
			setSaving(false);
		}
	}

	if (loadFailed) {
		return (
			<div className="grid justify-items-start gap-3">
				<p role="alert" className="text-sm text-destructive">
					<Text uuid="settings.contact.load_error" />
				</p>
				<Button type="button" variant="outline" onClick={load}>
					<Text uuid="settings.contact.retry" />
				</Button>
			</div>
		);
	}

	if (!contact) {
		return (
			<p
				role="status"
				className="flex items-center gap-2 text-sm text-muted-foreground"
			>
				<Loader2 className="size-4 animate-spin" />
				<Text uuid="common.loading" />
			</p>
		);
	}

	return (
		<Form
			schema={contactSchema}
			defaultValues={{
				office_address: contact.office_address,
				city: contact.city,
				contact_phone: contact.contact_phone,
				contact_email: contact.contact_email,
			}}
			onSubmit={onSubmit}
		>
			{(field) => (
				<div className="space-y-4">
					<div className="grid gap-4 md:grid-cols-2">
						<div className="md:col-span-2">
							<FormInput
								field={field}
								name="office_address"
								label={textGet("settings.contact.office_address.label")}
								description={
									!field.watch("office_address").trim() &&
									contact.registered_address
										? textGet(
												"settings.contact.office_address.registered_fallback",
												{ address: contact.registered_address },
											)
										: undefined
								}
								maxLength={300}
								autoComplete="street-address"
								isOptional
							/>
						</div>
						<FormInput
							field={field}
							name="city"
							label={textGet("settings.contact.city.label")}
							maxLength={100}
							autoComplete="address-level2"
							isOptional
						/>
						<FormInput
							field={field}
							name="contact_phone"
							label={textGet("settings.contact.phone.label")}
							maxLength={50}
							inputMode="tel"
							autoComplete="tel"
							isOptional
						/>
						<div className="md:col-span-2">
							{/* Not type="email": the browser's own check would pre-empt the schema's message. */}
							<FormInput
								field={field}
								name="contact_email"
								label={textGet("settings.contact.email.label")}
								maxLength={254}
								inputMode="email"
								autoComplete="email"
								isOptional
							/>
						</div>
					</div>
					<Button type="submit" className="w-fit" disabled={saving}>
						{saving ? (
							<Loader2 className="mr-2 h-4 w-4 animate-spin" />
						) : (
							<Save className="mr-2 h-4 w-4" />
						)}
						<Text uuid="form.save" />
					</Button>
				</div>
			)}
		</Form>
	);
}
