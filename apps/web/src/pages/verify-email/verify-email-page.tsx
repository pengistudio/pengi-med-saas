import {
	Button,
	Card,
	CardDescription,
	CardFooter,
	CardHeader,
	CardTitle,
	Illustration,
	Spinner,
	Text,
} from "@pengi/ui";
import React from "react";
import { useNavigate, useSearchParams } from "react-router";
import { verifyEmail } from "@/api/auth-service";

type State = "loading" | "success" | "error";

const VerifyEmailPage = () => {
	const [searchParams] = useSearchParams();
	const navigate = useNavigate();
	const token = searchParams.get("token") ?? "";
	const [verifyState, setState] = React.useState<State>("loading");
	// Without a token there is nothing to verify.
	const state: State = token ? verifyState : "error";

	React.useEffect(() => {
		if (!token) return;
		verifyEmail(token).then((res) => {
			setState(res.success ? "success" : "error");
		});
	}, [token]);

	return (
		<div className="flex min-h-screen items-center justify-center p-4">
			<Card className="max-w-md w-full">
				{state === "loading" && (
					<CardHeader className="items-center">
						<Spinner />
						<CardTitle className="mt-4">
							<Text uuid="verify_email.loading" />
						</CardTitle>
					</CardHeader>
				)}
				{state === "success" && (
					<>
						<CardHeader className="items-center text-center">
							<Illustration name="success" className="mx-auto w-40" />
							<CardTitle>
								<Text uuid="verify_email.success.title" />
							</CardTitle>
							<CardDescription>
								<Text uuid="verify_email.success.description" />
							</CardDescription>
						</CardHeader>
						<CardFooter>
							<Button className="w-full" onClick={() => navigate("/login")}>
								<Text uuid="verify_email.go_to_login" />
							</Button>
						</CardFooter>
					</>
				)}
				{state === "error" && (
					<>
						<CardHeader className="items-center text-center">
							<Illustration name="link-expired" className="mx-auto w-40" />
							<CardTitle>
								<Text uuid="verify_email.error.title" />
							</CardTitle>
							<CardDescription>
								<Text uuid="verify_email.error.description" />
							</CardDescription>
						</CardHeader>
						<CardFooter>
							<Button
								variant="outline"
								className="w-full"
								onClick={() => navigate("/login")}
							>
								<Text uuid="register.go_to_login" />
							</Button>
						</CardFooter>
					</>
				)}
			</Card>
		</div>
	);
};

export default VerifyEmailPage;
