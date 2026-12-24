import { SelectLanguage, useText } from "@pengi/shared";
import {
	AppShell,
	Avatar,
	AvatarFallback,
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuGroup,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
	navTitle,
} from "@pengi/ui";
import { Power } from "lucide-react";
import { Suspense, useMemo } from "react";
import { Outlet, useLocation } from "react-router";
import GentooIcon from "@/assets/gentoo-icono-app.svg";
import { createNavItems } from "@/config/nav-config";
import { useSession } from "@/lib/session";

/** The frame of every signed-in page; the route tree renders pages in its Outlet. */
export function DashboardLayout() {
	const { logout } = useSession();
	const { textGet } = useText();

	const { pathname } = useLocation();
	const navItems = useMemo(() => createNavItems(textGet), [textGet]);
	return (
		<AppShell
			brand={{
				mark: (
					<>
						<img src={GentooIcon} alt="" className="size-8 shrink-0" />
						<span className="min-w-0 truncate text-lg font-semibold text-sidebar-foreground">
							Gentoo Admin
						</span>
					</>
				),
			}}
			nav={navItems}
			title={
				navTitle(navItems, pathname) ?? textGet("backoffice.nav.dashboard")
			}
			actions={
				<>
					<SelectLanguage />
					<DropdownMenu>
						<DropdownMenuTrigger className="relative h-10 w-10 cursor-pointer rounded-full focus-visible:outline-none">
							<Avatar className="h-10 w-10">
								<AvatarFallback>BO</AvatarFallback>
							</Avatar>
						</DropdownMenuTrigger>
						<DropdownMenuContent align="end" className="w-56">
							<DropdownMenuGroup>
								<DropdownMenuLabel>
									{textGet("backoffice.dropdown.account")}
								</DropdownMenuLabel>
							</DropdownMenuGroup>
							<DropdownMenuSeparator />
							{/* RequireSession sends the now-anonymous user to /login. */}
							<DropdownMenuItem onClick={() => logout()} variant="destructive">
								<Power className="w-4 h-4 text-red-500" />
								{textGet("backoffice.dropdown.logout")}
							</DropdownMenuItem>
						</DropdownMenuContent>
					</DropdownMenu>
				</>
			}
		>
			{/* Lazy pages load inside the shell, so the frame stays while they do. */}
			<Suspense fallback={null}>
				<Outlet />
			</Suspense>
		</AppShell>
	);
}
