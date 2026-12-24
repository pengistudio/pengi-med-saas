import { SelectLanguage, useText } from "@pengi/shared";
import GentooLogo from "@/assets/gentoo-horizontal.svg";
import GentooLogoDark from "@/assets/gentoo-horizontal-blanco.svg";
import LoginImage from "@/assets/login.webp";
import { LANDING_URL, SUPPORT } from "@/lib/constants";
import { generateWhatsAppLink } from "@/lib/utils";

/**
 * The photo is zoomed in on its two middle penguins. The flipper and tail of
 * the one on their left would still show at the edge: fade them into the snow.
 */
const HIDE_NEIGHBOUR =
	"radial-gradient(ellipse 6.9% 15.6% at 23.6% 56.5%, transparent 70%, black)";

/**
 * Shell of the public auth pages (login, signup, reset password): brand and
 * language on top, the form in the middle, legal and help links at the
 * bottom, and the penguin photo on the right from md up. Its text fields are
 * 44px high; the pages give their main buttons the same height (h-11).
 */
const AuthLayout = ({ children }: { children: React.ReactNode }) => {
	const { textGet } = useText();
	const footerLinks = [
		{ href: `${LANDING_URL}/terms-of-service`, label: "auth.footer.terms" },
		{ href: `${LANDING_URL}/privacy-policy`, label: "auth.footer.privacy" },
		{
			href: generateWhatsAppLink(
				SUPPORT.WHATSAPP,
				textGet("auth.footer.help.message"),
			),
			label: "auth.footer.help",
		},
	];

	return (
		<main className="grid md:grid-cols-2 h-svh">
			<div className="overflow-y-auto flex flex-col">
				<header className="flex items-center justify-between gap-4 p-4 md:p-6">
					<div>
						<img
							src={GentooLogo}
							alt="Gentoo"
							className="h-9 w-auto dark:hidden"
						/>
						<img
							src={GentooLogoDark}
							alt="Gentoo"
							className="hidden h-9 w-auto dark:block"
						/>
					</div>
					<SelectLanguage />
				</header>
				<div className="flex-1 flex justify-center items-center px-4 py-8">
					<div className="w-full max-w-md **:data-[slot=input]:h-11 **:data-[slot=input-group]:h-11 **:data-[slot=input-group-control]:h-full **:data-[slot=input-group-addon]:h-full">
						{children}
					</div>
				</div>
				<footer className="flex flex-wrap justify-center gap-x-6 gap-y-2 p-6 text-sm text-muted-foreground">
					{footerLinks.map((link) => (
						<a
							key={link.label}
							href={link.href}
							target="_blank"
							rel="noreferrer"
							className="hover:text-foreground hover:underline underline-offset-4"
						>
							{textGet(link.label)}
						</a>
					))}
				</footer>
			</div>
			<div className="md:block hidden sticky top-0 h-svh">
				<div className="relative h-full overflow-hidden bg-primary [container-type:size]">
					<img
						src={LoginImage}
						alt=""
						className="absolute top-3/5 left-1/2 aspect-1440/1151 w-[max(200cqw,125.2cqh)] max-w-none -translate-x-[48.6%] -translate-y-3/5 grayscale mix-blend-multiply"
						style={{ maskImage: HIDE_NEIGHBOUR }}
					/>
					<div className="absolute inset-0 bg-linear-to-t from-black/60 via-black/10 to-transparent" />
					<p className="absolute bottom-0 left-0 p-10 max-w-md text-4xl font-semibold leading-tight tracking-tight text-white text-balance">
						{textGet("auth.tagline")}
					</p>
				</div>
			</div>
		</main>
	);
};

export default AuthLayout;
