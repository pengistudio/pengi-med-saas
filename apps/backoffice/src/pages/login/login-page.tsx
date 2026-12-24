import { SelectLanguage } from "@pengi/shared";
import { Navigate, useSearchParams } from "react-router";
import GentooLogo from "@/assets/gentoo-horizontal.svg";
import LoginImage from "@/assets/login.webp";
import { safeNext, useSession } from "@/lib/session";
import LoginForm from "@/sections/forms/login/login-form";

const Login = () => {
	const { status } = useSession();
	const [searchParams] = useSearchParams();

	if (status === "authenticated") {
		return <Navigate to={safeNext(searchParams.get("next"))} replace />;
	}

	return (
		<>
			<div className="absolute top-6 left-6 flex items-center gap-2 font-bold">
				<img src={GentooLogo} alt="Gentoo" className="h-9 w-auto" />
				Admin
			</div>
			<div className="absolute top-6 right-6">
				<SelectLanguage />
			</div>
			<main className="grid min-h-svh md:grid-cols-2 items-center justify-center gap-4">
				<div className="px-4 flex justify-center items-center w-full md:px-0 flex-col gap-4">
					<LoginForm />
				</div>
				<div className="md:block hidden">
					<div className="relative">
						<div className="absolute w-full min-h-screen bg-primary-foreground opacity-90" />
						<img
							src={LoginImage}
							alt="Medical"
							className="w-full min-h-screen object-cover"
						/>
					</div>
				</div>
			</main>
		</>
	);
};

export default Login;
