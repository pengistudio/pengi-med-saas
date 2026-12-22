import { useText } from "@pengi/shared";
import {
	Button,
	Form,
	FormInput,
	FormPasswordInput,
	Spinner,
	Text,
} from "@pengi/ui";
import React from "react";
import { Link, useNavigate, useSearchParams } from "react-router";
import z from "zod";
import { userLogin } from "@/api/auth-service";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { usePasskeyAutofill } from "@/hooks/use-passkey-autofill";
import { LANDING_URL } from "@/lib/constants";
import { markPasskeyOfferPending } from "@/lib/passkey-offer-storage";
import { useTokenStore } from "@/store/token-store";
import { isTwoFactorChallenge, type LoginResponse } from "@/types/user-type";
import { PasskeyLoginButton } from "./passkey-login-button";
import { TwoFactorStep } from "./two-factor-step";

const formSchema = z.object({
	password: z
		.string()
		.min(6)
		.regex(/^\S+$/, { message: "form.validation.no_spaces" }),
	user_name: z
		.string()
		.min(3)
		.regex(/^\S+$/, { message: "form.validation.no_spaces" }),
});

const WRONG_CREDENTIALS = "E-AUTH-003";
const EMAIL_NOT_VERIFIED = "E-AUTH-011";
/** No answer from the API (e.g. offline), so its message isn't translated. */
const NO_API_ANSWER = "UNKNOWN";

const LoginForm = () => {
	const { textGet } = useText();
	const [load, setLoad] = React.useState(false);
	const [emailNotVerified, setEmailNotVerified] = React.useState(false);
	const [loginError, setLoginError] = React.useState<string>();
	const passwordRef = React.useRef<HTMLDivElement>(null);
	const [capsLock, setCapsLock] = React.useState(false);
	const { setToken } = useTokenStore();
	const navigate = useNavigate();
	const [searchParams] = useSearchParams();
	const intent = searchParams.get("intent");
	// Only in memory: a reload or "back" returns to the password step.
	const [mfaToken, setMfaToken] = React.useState<string>();
	const [passkeyPrompt, setPasskeyPrompt] = React.useState(false);
	// Stays on until the next page replaces this one.
	const [signedIn, setSignedIn] = React.useState(false);
	const { signingIn } = usePasskeyAutofill({
		enabled: !mfaToken && !passkeyPrompt && !signedIn,
		onSuccess: (session) => finishLogin(session, "passkey"),
	});

	if (mfaToken) {
		return (
			<TwoFactorStep
				mfaToken={mfaToken}
				onSuccess={(session) => finishLogin(session, "two_factor")}
				onBack={() => setMfaToken(undefined)}
			/>
		);
	}

	return (
		<Form<typeof formSchema>
			schema={formSchema}
			onSubmit={onSubmit}
			className="w-full"
			defaultValues={{
				password: "",
				user_name: "",
			}}
		>
			{(field) => (
				<div className="space-y-6">
					<div className="space-y-2">
						<h1 className="text-3xl font-semibold tracking-tight">
							<Text
								uuid={
									intent === "new_company"
										? "login.new_company.title"
										: "login.title"
								}
							/>
						</h1>
						{intent === "new_company" && (
							<p className="text-muted-foreground">
								<Text uuid="login.new_company.subtitle" />
							</p>
						)}
					</div>
					{emailNotVerified && (
						<Alert variant="destructive">
							<AlertTitle>
								<Text uuid="login.email_not_verified.title" />
							</AlertTitle>
							<AlertDescription>
								<Text uuid="login.email_not_verified.description" />
							</AlertDescription>
						</Alert>
					)}
					{loginError && (
						<Alert variant="destructive">
							<AlertDescription>{loginError}</AlertDescription>
						</Alert>
					)}
					<div className="space-y-4">
						<FormInput
							field={field}
							name="user_name"
							type="text"
							label={textGet("login.username")}
							autoComplete="username webauthn"
							autoFocus
						/>
						<div ref={passwordRef} className="relative">
							<FormPasswordInput
								field={field}
								name="password"
								label={textGet("login.password")}
								description={capsLock ? textGet("login.caps_lock") : undefined}
								onKeyDown={detectCapsLock}
								onKeyUp={detectCapsLock}
							/>
							<Link
								to="/forgot-password"
								className="absolute top-0 right-0 text-sm text-primary hover:underline underline-offset-4"
							>
								<Text uuid="login.forgot_password" />
							</Link>
						</div>
					</div>
					<div className="space-y-3">
						<Button
							type="submit"
							size="lg"
							className="h-11 w-full"
							disabled={load || signingIn}
							// Enter clicks it too, and unlike onSubmit it also runs when the
							// fields are invalid.
							onClick={clearErrors}
						>
							{load && <Spinner />}
							<Text uuid="login.login_button" />
						</Button>
						<PasskeyLoginButton
							onSuccess={(session) => finishLogin(session, "passkey")}
							loading={passkeyPrompt}
							onLoadingChange={setPasskeyPrompt}
							disabled={load || signingIn}
						/>
					</div>
					<p className="pt-2 text-sm text-muted-foreground text-center">
						<Text uuid="login.no_account" />{" "}
						<a
							href={`${LANDING_URL}/#contact`}
							className="font-medium text-primary hover:underline underline-offset-4"
						>
							<Text uuid="login.contact_us" />
						</a>
					</p>
				</div>
			)}
		</Form>
	);

	function detectCapsLock(e: React.KeyboardEvent<HTMLInputElement>) {
		setCapsLock(e.getModifierState("CapsLock"));
	}

	function clearErrors() {
		setEmailNotVerified(false);
		setLoginError(undefined);
	}

	async function onSubmit(values: z.infer<typeof formSchema>) {
		setLoad(true);
		const response = await userLogin(values);
		setLoad(false);
		if (!response.success) {
			const code = response.data?.error_code;
			if (code === EMAIL_NOT_VERIFIED) {
				setEmailNotVerified(true);
				return;
			}
			setLoginError(
				code === NO_API_ANSWER
					? textGet("login.connection_error")
					: response.message,
			);
			if (code === WRONG_CREDENTIALS) {
				passwordRef.current?.querySelector("input")?.focus();
			}
			return;
		}
		if (isTwoFactorChallenge(response.data)) {
			setMfaToken(response.data.mfa_token);
			return;
		}
		finishLogin(response.data, "password");
	}

	/**
	 * Same for every way to sign in. The ones that used the password get the
	 * passkey offer on the first screen.
	 */
	function finishLogin(
		session: LoginResponse,
		method: "password" | "two_factor" | "passkey",
	) {
		setSignedIn(true);
		setMfaToken(undefined);
		if (method !== "passkey") {
			markPasskeyOfferPending(session.user_id, method === "two_factor");
		}
		setToken(session.token);
		if (intent === "new_company") {
			navigate("/companies/new");
			return;
		}
		navigate(`/login/environments?exchange_token=${session.exchange_token}`);
	}
};

export default LoginForm;
