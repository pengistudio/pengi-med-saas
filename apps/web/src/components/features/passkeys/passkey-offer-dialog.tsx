import { useText } from "@pengi/shared";
import {
	Button,
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
	Form,
	FormInput,
	FormPasswordInput,
	Spinner,
} from "@pengi/ui";
import { KeyRound } from "lucide-react";
import React from "react";
import z from "zod";
import { getTwoFactorStatus } from "@/api/two-factor-service";
import { usePasskeyRegistration } from "@/hooks/use-passkey-registration";
import { deviceLabel } from "@/lib/device-label";
import {
	dismissPasskeyOffer,
	hasSnoozedPasskeyOffer,
	snoozePasskeyOffer,
} from "@/lib/passkey-offer-storage";

// Field names (= input ids) are unique on the page: the labels point at them.
const buildSchema = (needsPassword: boolean, needsCode: boolean) =>
	z.object({
		offer_password: needsPassword ? z.string().min(1) : z.string(),
		offer_code: needsCode ? z.string().trim().min(6).max(64) : z.string(),
	});

export default function PasskeyOfferDialog({
	userId,
	twoFactor,
	onClose,
}: {
	userId: number;
	/** The login asked for a second-factor code: a passkey spares it. */
	twoFactor: boolean;
	onClose: () => void;
}) {
	const { textGet } = useText();
	const register = usePasskeyRegistration();
	const [reauth, setReauth] = React.useState(false);
	const [needsCode, setNeedsCode] = React.useState<boolean>();
	// The first time it is only "create" or "not now".
	const [canSilence] = React.useState(() => hasSnoozedPasskeyOffer(userId));
	const [loading, setLoading] = React.useState(false);

	// The code is only asked of users with 2FA, and only once the password is.
	React.useEffect(() => {
		if (!reauth) return;
		getTwoFactorStatus().then((res) => {
			// If the status can't be read, ask for the code: the server decides.
			setNeedsCode(res.success ? res.data.enabled : true);
		});
	}, [reauth]);

	const schema = React.useMemo(
		() => buildSchema(reauth, needsCode === true),
		[reauth, needsCode],
	);

	async function onSubmit(values: z.infer<ReturnType<typeof buildSchema>>) {
		setLoading(true);
		try {
			const result = await register({
				name: deviceLabel() ?? textGet("auth.passkey_offer.default_name"),
				...(reauth
					? {
							password: values.offer_password,
							code: needsCode ? values.offer_code : undefined,
						}
					: {}),
			});
			if (result === "done") onClose();
			else if (result === "reauth") setReauth(true);
		} finally {
			setLoading(false);
		}
	}

	function dontAskAgain() {
		dismissPasskeyOffer(userId);
		onClose();
	}

	// "Not now", Esc and the X all mean "not now": snooze, don't nag.
	function notNow() {
		snoozePasskeyOffer(userId);
		onClose();
	}

	return (
		<Dialog
			open
			onOpenChange={(open) => {
				if (!open) notNow();
			}}
		>
			<DialogContent className="sm:max-w-md">
				<DialogHeader>
					<DialogTitle>{textGet("auth.passkey_offer.title")}</DialogTitle>
					<DialogDescription>
						{reauth
							? textGet("auth.passkey_offer.reauth_description")
							: textGet("auth.passkey_offer.description")}
						{!reauth && twoFactor && (
							<> {textGet("auth.passkey_offer.two_factor_note")}</>
						)}
					</DialogDescription>
				</DialogHeader>
				{reauth && needsCode === undefined ? (
					<Spinner />
				) : (
					<Form<ReturnType<typeof buildSchema>>
						key={`${reauth}-${needsCode}`}
						schema={schema}
						onSubmit={onSubmit}
						defaultValues={{
							offer_password: "",
							offer_code: "",
						}}
					>
						{(field) => (
							<div className="space-y-4">
								{reauth && (
									<FormPasswordInput
										field={field}
										name="offer_password"
										label={textGet("profile.security.current_password")}
										autoFocus
									/>
								)}
								{reauth && needsCode && (
									<FormInput
										field={field}
										name="offer_code"
										type="text"
										label={textGet("profile.two_factor.proof.code_label")}
										description={textGet(
											"profile.two_factor.proof.code_description",
										)}
										autoComplete="one-time-code"
										spellCheck={false}
									/>
								)}
								<p className="text-xs text-muted-foreground">
									{textGet("auth.passkey_offer.own_device_note")}
								</p>
								<DialogFooter className="gap-2 sm:flex-wrap">
									{canSilence && (
										<Button
											type="button"
											variant="ghost"
											onClick={dontAskAgain}
											disabled={loading}
										>
											{textGet("auth.passkey_offer.dont_ask")}
										</Button>
									)}
									<Button
										type="button"
										variant="outline"
										onClick={notNow}
										disabled={loading}
									>
										{textGet("auth.passkey_offer.not_now")}
									</Button>
									<Button type="submit" disabled={loading} autoFocus={!reauth}>
										{loading ? <Spinner /> : <KeyRound className="h-4 w-4" />}
										{textGet("auth.passkey_offer.create")}
									</Button>
								</DialogFooter>
							</div>
						)}
					</Form>
				)}
			</DialogContent>
		</Dialog>
	);
}
