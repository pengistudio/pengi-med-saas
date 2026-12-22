import { useText } from "@pengi/shared";
import { Button, Separator, Spinner, useToast } from "@pengi/ui";
import {
	browserSupportsWebAuthn,
	startAuthentication,
} from "@simplewebauthn/browser";
import { KeyRound } from "lucide-react";
import { beginPasskeyLogin, loginWithPasskey } from "@/api/passkey-service";
import type { LoginResponse } from "@/types/user-type";

/**
 * "Sign in with a passkey", under an "or" divider: begin -> browser ceremony
 * -> login. Hands over the same session a password login answers. Hidden where
 * WebAuthn is missing; a cancelled prompt (NotAllowedError) is silent. The
 * caller owns `loading`: it must stop the passkey autofill meanwhile.
 */
export function PasskeyLoginButton({
	onSuccess,
	loading,
	onLoadingChange,
	disabled,
}: {
	onSuccess: (session: LoginResponse) => void;
	loading: boolean;
	onLoadingChange: (loading: boolean) => void;
	disabled?: boolean;
}) {
	const { textGet } = useText();
	const { errorToast } = useToast();

	if (!browserSupportsWebAuthn()) return null;

	async function onClick() {
		onLoadingChange(true);
		try {
			const begin = await beginPasskeyLogin();
			if (!begin.success) return;
			let credential: Awaited<ReturnType<typeof startAuthentication>>;
			try {
				credential = await startAuthentication({
					optionsJSON: begin.data.options,
				});
			} catch (err) {
				if (!(err instanceof Error && err.name === "NotAllowedError")) {
					errorToast(null, textGet("auth.passkey.browser_error"));
				}
				return;
			}
			const res = await loginWithPasskey(begin.data.challenge_id, credential);
			if (res.success) onSuccess(res.data);
		} finally {
			onLoadingChange(false);
		}
	}

	return (
		<>
			<div className="flex items-center gap-3 text-sm text-muted-foreground">
				<Separator className="flex-1" />
				{textGet("login.or")}
				<Separator className="flex-1" />
			</div>
			<Button
				type="button"
				variant="outline"
				size="lg"
				className="h-11 w-full"
				disabled={loading || disabled}
				onClick={onClick}
			>
				{loading ? <Spinner /> : <KeyRound className="h-4 w-4" />}
				{textGet("auth.passkey.login_button")}
			</Button>
		</>
	);
}
