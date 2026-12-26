import { useText } from "@pengi/shared";
import {
	AlertDialog,
	AlertDialogAction,
	AlertDialogCancel,
	AlertDialogContent,
	AlertDialogDescription,
	AlertDialogFooter,
	AlertDialogHeader,
	AlertDialogTitle,
	Button,
	Card,
	CardContent,
	CardDescription,
	CardHeader,
	CardTitle,
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
	Form,
	FormInput,
	FormSelect,
	Spinner,
	Table,
	TableBody,
	TableCell,
	TableHead,
	TableHeader,
	TableRow,
} from "@pengi/ui";
import {
	ArrowLeft,
	Copy,
	Fingerprint,
	KeyRound,
	LockOpen,
	Pencil,
	ShieldOff,
	Trash2,
} from "lucide-react";
import React from "react";
import { useNavigate, useParams } from "react-router";
import { toast } from "sonner";
import z from "zod";
import {
	type CompanyUser,
	companies,
	deleteCompanyUser,
	getCompanyUsers,
	getPasswordResetLink,
	getRoles,
	type PasswordResetLinkResponse,
	resetCompanyUserPasskeys,
	resetCompanyUserTwoFactor,
	type UpdateCompanyUserRequest,
	unlockCompanyUser,
	updateCompanyUser,
} from "@/api/company-service";
import type { Role } from "@/api/role-service";

const editUserSchema = z.object({
	user_name: z.string().min(2).regex(/^\S+$/, {
		message: "form.validation.no_spaces",
	}),
	email: z.string().email(),
	role_id: z.string().min(1),
	max_owned_companies: z
		.number({ message: "form.validation.number_invalid" })
		.int({ message: "form.validation.number_invalid" })
		.min(0, { message: "form.validation.number_invalid" }),
});

const CompanyUsers = () => {
	const { textGet } = useText();
	const navigate = useNavigate();
	const { id } = useParams<{ id: string }>();
	const [users, setUsers] = React.useState<CompanyUser[]>([]);
	const [roles, setRoles] = React.useState<Role[]>([]);
	const [loading, setLoading] = React.useState(true);
	const [companyName, setCompanyName] = React.useState("");

	// Edit dialog state
	const [editDialogOpen, setEditDialogOpen] = React.useState(false);
	const [editingUser, setEditingUser] = React.useState<CompanyUser | null>(
		null,
	);
	const [saving, setSaving] = React.useState(false);

	// Delete dialog state
	const [deleteDialogOpen, setDeleteDialogOpen] = React.useState(false);
	const [deletingUser, setDeletingUser] = React.useState<CompanyUser | null>(
		null,
	);
	const [deleting, setDeleting] = React.useState(false);

	// Password reset link dialog state
	const [resetLinkDialogOpen, setResetLinkDialogOpen] = React.useState(false);
	const [resetLinkData, setResetLinkData] =
		React.useState<PasswordResetLinkResponse | null>(null);
	const [generatingLink, setGeneratingLink] = React.useState(false);

	// Reset 2FA confirmation state
	const [resetTwoFactorUser, setResetTwoFactorUser] =
		React.useState<CompanyUser | null>(null);
	const [resettingTwoFactor, setResettingTwoFactor] = React.useState(false);

	// Reset passkeys confirmation state
	const [resetPasskeysUser, setResetPasskeysUser] =
		React.useState<CompanyUser | null>(null);
	const [resettingPasskeys, setResettingPasskeys] = React.useState(false);

	// Loads without flagging loading; callers set it first.
	const loadData = React.useCallback(() => {
		if (!id) return;
		Promise.all([getCompanyUsers(id), getRoles(), companies.get(id)]).then(
			([usersRes, rolesRes, companyRes]) => {
				if (usersRes.success && usersRes.data) {
					setUsers(usersRes.data as CompanyUser[]);
				}
				if (rolesRes.success && rolesRes.data) {
					setRoles(rolesRes.data as Role[]);
				}
				if (companyRes.success && companyRes.data) {
					setCompanyName(companyRes.data.trade_name);
				}

				setLoading(false);
			},
		);
	}, [id]);

	const fetchData = () => {
		if (!id) return;
		setLoading(true);
		loadData();
	};

	// Show loading again when the company changes (adjust state during render).
	const [prevId, setPrevId] = React.useState(id);
	if (id !== prevId) {
		setPrevId(id);
		if (id) setLoading(true);
	}

	React.useEffect(() => {
		loadData();
	}, [loadData]);

	const handleEdit = (user: CompanyUser) => {
		setEditingUser(user);
		setEditDialogOpen(true);
	};

	const handleGenerateResetLink = async (user: CompanyUser) => {
		if (!id) return;
		setGeneratingLink(true);
		const res = await getPasswordResetLink(id, user.user_id);
		setGeneratingLink(false);
		if (res.success && res.data) {
			setResetLinkData(res.data);
			setResetLinkDialogOpen(true);
		}
	};

	const handleUnlock = async (user: CompanyUser) => {
		if (!id) return;
		const res = await unlockCompanyUser(id, user.user_id);
		if (res.success) fetchData();
	};

	const handleResetTwoFactor = async () => {
		if (!id || !resetTwoFactorUser) return;
		setResettingTwoFactor(true);
		const res = await resetCompanyUserTwoFactor(id, resetTwoFactorUser.user_id);
		setResettingTwoFactor(false);
		if (res.success) {
			setResetTwoFactorUser(null);
			fetchData();
		}
	};

	const handleResetPasskeys = async () => {
		if (!id || !resetPasskeysUser) return;
		setResettingPasskeys(true);
		const res = await resetCompanyUserPasskeys(id, resetPasskeysUser.user_id);
		setResettingPasskeys(false);
		if (res.success) {
			setResetPasskeysUser(null);
			fetchData();
		}
	};

	const handleCopyLink = (link: string) => {
		navigator.clipboard.writeText(link);
		toast.success(textGet("backoffice.company_users.password_reset.copied"));
	};

	const handleDeleteClick = (user: CompanyUser) => {
		setDeletingUser(user);
		setDeleteDialogOpen(true);
	};

	const handleDelete = async () => {
		if (!id || !deletingUser) return;
		setDeleting(true);
		const res = await deleteCompanyUser(id, deletingUser.user_id);
		setDeleting(false);
		if (res.success) {
			setDeleteDialogOpen(false);
			setDeletingUser(null);
			fetchData();
		}
	};

	const handleSave = async (values: z.infer<typeof editUserSchema>) => {
		if (!id || !editingUser) return;
		setSaving(true);

		const payload: UpdateCompanyUserRequest = {};
		if (values.user_name !== editingUser.user_name)
			payload.user_name = values.user_name;
		if (values.email !== editingUser.email) payload.email = values.email;
		const newRoleId = Number(values.role_id);
		if (newRoleId !== editingUser.role_id) payload.role_id = newRoleId;
		if (values.max_owned_companies !== editingUser.max_owned_companies)
			payload.max_owned_companies = values.max_owned_companies;

		const res = await updateCompanyUser(id, editingUser.user_id, payload);
		setSaving(false);

		if (res.success) {
			setEditDialogOpen(false);
			fetchData();
		}
	};

	const roleOptions = roles.map((role) => ({
		value: String(role.ID),
		label: role.role,
	}));

	return (
		<>
			<div className="space-y-6">
				<div className="flex items-center justify-between">
					<div className="flex items-center gap-3">
						<Button
							variant="ghost"
							size="icon"
							onClick={() => navigate("/companies")}
						>
							<ArrowLeft className="h-4 w-4" />
						</Button>
						<div>
							<h1 className="text-2xl font-bold tracking-tight">
								{textGet("backoffice.company_users.title")}
							</h1>
							{companyName && (
								<p className="text-sm text-muted-foreground">{companyName}</p>
							)}
						</div>
					</div>
				</div>

				<Card>
					<CardHeader>
						<CardTitle>
							{textGet("backoffice.company_users.list.title")}
						</CardTitle>
						<CardDescription>
							{textGet("backoffice.company_users.list.description")}
						</CardDescription>
					</CardHeader>
					<CardContent>
						{loading ? (
							<p className="text-sm text-muted-foreground py-8 text-center animate-pulse">
								{textGet("backoffice.company_users.loading")}
							</p>
						) : users.length === 0 ? (
							<p className="text-sm text-muted-foreground py-8 text-center">
								{textGet("backoffice.company_users.empty")}
							</p>
						) : (
							<Table>
								<TableHeader>
									<TableRow>
										<TableHead>
											{textGet("backoffice.company_users.col.username")}
										</TableHead>
										<TableHead>
											{textGet("backoffice.company_users.col.email")}
										</TableHead>
										<TableHead>
											{textGet("backoffice.company_users.col.role")}
										</TableHead>
										<TableHead>
											{textGet("backoffice.company_users.col.environment")}
										</TableHead>
										<TableHead>
											{textGet("backoffice.company_users.col.owned_companies")}
										</TableHead>
										<TableHead className="text-right">
											{textGet("table.actions")}
										</TableHead>
									</TableRow>
								</TableHeader>
								<TableBody>
									{users.map((user) => (
										<TableRow key={user.environment_id}>
											<TableCell className="font-medium">
												{user.user_name}
												{user.two_factor_enabled && (
													<span className="ml-2 inline-flex items-center rounded-full bg-primary/10 px-2 py-1 text-xs font-medium text-primary">
														{textGet(
															"backoffice.company_users.two_factor.badge",
														)}
													</span>
												)}
												{user.locked && (
													<span className="ml-2 inline-flex items-center rounded-full bg-destructive/10 px-2 py-1 text-xs font-medium text-destructive">
														{textGet("backoffice.company_users.locked")}
													</span>
												)}
											</TableCell>
											<TableCell>{user.email}</TableCell>
											<TableCell>
												<span className="inline-flex items-center rounded-full bg-primary/10 px-2 py-1 text-xs font-medium text-primary">
													{user.role_name}
												</span>
											</TableCell>
											<TableCell className="text-muted-foreground">
												{user.environment_name}
											</TableCell>
											<TableCell className="text-muted-foreground">
												{user.owned_companies} / {user.max_owned_companies}
											</TableCell>
											<TableCell className="text-right">
												<Button
													variant="ghost"
													size="icon"
													onClick={() => handleEdit(user)}
												>
													<Pencil className="h-4 w-4" />
												</Button>
												{user.locked && (
													<Button
														variant="ghost"
														size="icon"
														onClick={() => handleUnlock(user)}
														title={textGet(
															"backoffice.company_users.unlock.button_title",
														)}
													>
														<LockOpen className="h-4 w-4" />
													</Button>
												)}
												{user.two_factor_enabled && (
													<Button
														variant="ghost"
														size="icon"
														onClick={() => setResetTwoFactorUser(user)}
														title={textGet(
															"backoffice.company_users.two_factor_reset.button_title",
														)}
													>
														<ShieldOff className="h-4 w-4" />
													</Button>
												)}
												<Button
													variant="ghost"
													size="icon"
													onClick={() => setResetPasskeysUser(user)}
													title={textGet(
														"backoffice.company_users.passkeys_reset.button_title",
													)}
												>
													<Fingerprint className="h-4 w-4" />
												</Button>
												<Button
													variant="ghost"
													size="icon"
													disabled={generatingLink}
													onClick={() => handleGenerateResetLink(user)}
													title={textGet(
														"backoffice.company_users.password_reset.button_title",
													)}
												>
													<KeyRound className="h-4 w-4" />
												</Button>
												<Button
													variant="ghost"
													size="icon"
													onClick={() => handleDeleteClick(user)}
													title={textGet(
														"backoffice.company_users.delete.button_title",
													)}
												>
													<Trash2 className="h-4 w-4 text-destructive" />
												</Button>
											</TableCell>
										</TableRow>
									))}
								</TableBody>
							</Table>
						)}
					</CardContent>
				</Card>
			</div>

			{/* Edit User Dialog */}
			<Dialog open={editDialogOpen} onOpenChange={setEditDialogOpen}>
				<DialogContent className="sm:max-w-md">
					<DialogHeader>
						<DialogTitle>
							{textGet("backoffice.company_users.edit.title")}
						</DialogTitle>
						<DialogDescription>
							{textGet("backoffice.company_users.edit.description")}
						</DialogDescription>
					</DialogHeader>
					{editingUser && (
						<Form<typeof editUserSchema>
							schema={editUserSchema}
							onSubmit={handleSave}
							defaultValues={{
								user_name: editingUser.user_name,
								email: editingUser.email,
								role_id: String(editingUser.role_id),
								max_owned_companies: editingUser.max_owned_companies,
							}}
						>
							{(field) => (
								<>
									<div className="space-y-4 py-2">
										<FormInput
											field={field}
											name="user_name"
											type="text"
											label={textGet("backoffice.company_users.col.username")}
										/>
										<FormInput
											field={field}
											name="email"
											type="email"
											label={textGet("backoffice.company_users.col.email")}
										/>
										<FormSelect
											field={field}
											name="role_id"
											label={textGet("backoffice.company_users.col.role")}
											placeholder={textGet(
												"backoffice.company_users.select_role",
											)}
											options={roleOptions}
										/>
										<FormInput
											field={field}
											name="max_owned_companies"
											type="number"
											label={textGet(
												"backoffice.company_users.max_owned_companies",
											)}
											description={textGet(
												"backoffice.company_users.max_owned_companies.description",
											)}
										/>
									</div>
									<DialogFooter>
										<Button
											type="button"
											variant="outline"
											onClick={() => setEditDialogOpen(false)}
										>
											{textGet("backoffice.company_users.cancel")}
										</Button>
										<Button type="submit" disabled={saving}>
											{saving && <Spinner />}
											{textGet("backoffice.company_users.save")}
										</Button>
									</DialogFooter>
								</>
							)}
						</Form>
					)}
				</DialogContent>
			</Dialog>

			{/* Password Reset Link Dialog */}
			<Dialog open={resetLinkDialogOpen} onOpenChange={setResetLinkDialogOpen}>
				<DialogContent className="sm:max-w-lg">
					<DialogHeader>
						<DialogTitle className="flex items-center gap-2">
							<KeyRound className="h-4 w-4" />
							{textGet("backoffice.company_users.password_reset.dialog_title")}
						</DialogTitle>
						<DialogDescription>
							{textGet(
								"backoffice.company_users.password_reset.dialog_description",
							)}{" "}
							(<strong>{resetLinkData?.username}</strong>)
						</DialogDescription>
					</DialogHeader>
					<div className="space-y-3 py-2">
						<div className="rounded-md border bg-muted/50 px-3 py-2">
							<p className="break-all text-sm font-mono text-muted-foreground">
								{resetLinkData?.link}
							</p>
						</div>
						<Button
							type="button"
							className="w-full"
							onClick={() =>
								resetLinkData && handleCopyLink(resetLinkData.link)
							}
						>
							<Copy className="mr-2 h-4 w-4" />
							{textGet("backoffice.company_users.password_reset.copy")}
						</Button>
					</div>
					<DialogFooter>
						<Button
							type="button"
							variant="outline"
							className="w-full"
							onClick={() => setResetLinkDialogOpen(false)}
						>
							{textGet("backoffice.company_users.password_reset.close")}
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>

			{/* Reset 2FA Confirmation */}
			<AlertDialog
				open={resetTwoFactorUser !== null}
				onOpenChange={(open) => {
					if (!open && !resettingTwoFactor) setResetTwoFactorUser(null);
				}}
			>
				<AlertDialogContent>
					<AlertDialogHeader>
						<AlertDialogTitle>
							{textGet(
								"backoffice.company_users.two_factor_reset.confirm_title",
							)}
						</AlertDialogTitle>
						<AlertDialogDescription>
							{textGet(
								"backoffice.company_users.two_factor_reset.confirm_description",
							)}{" "}
							(<strong>{resetTwoFactorUser?.user_name}</strong>)
						</AlertDialogDescription>
					</AlertDialogHeader>
					<AlertDialogFooter>
						<AlertDialogCancel disabled={resettingTwoFactor}>
							{textGet("backoffice.company_users.cancel")}
						</AlertDialogCancel>
						<AlertDialogAction
							onClick={(e) => {
								e.preventDefault();
								handleResetTwoFactor();
							}}
							disabled={resettingTwoFactor}
							className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
						>
							{resettingTwoFactor && <Spinner />}
							{textGet("backoffice.company_users.two_factor_reset.confirm")}
						</AlertDialogAction>
					</AlertDialogFooter>
				</AlertDialogContent>
			</AlertDialog>

			{/* Reset passkeys Confirmation */}
			<AlertDialog
				open={resetPasskeysUser !== null}
				onOpenChange={(open) => {
					if (!open && !resettingPasskeys) setResetPasskeysUser(null);
				}}
			>
				<AlertDialogContent>
					<AlertDialogHeader>
						<AlertDialogTitle>
							{textGet("backoffice.company_users.passkeys_reset.confirm_title")}
						</AlertDialogTitle>
						<AlertDialogDescription>
							{textGet(
								"backoffice.company_users.passkeys_reset.confirm_description",
							)}{" "}
							(<strong>{resetPasskeysUser?.user_name}</strong>)
						</AlertDialogDescription>
					</AlertDialogHeader>
					<AlertDialogFooter>
						<AlertDialogCancel disabled={resettingPasskeys}>
							{textGet("backoffice.company_users.cancel")}
						</AlertDialogCancel>
						<AlertDialogAction
							onClick={(e) => {
								e.preventDefault();
								handleResetPasskeys();
							}}
							disabled={resettingPasskeys}
							className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
						>
							{resettingPasskeys && <Spinner />}
							{textGet("backoffice.company_users.passkeys_reset.confirm")}
						</AlertDialogAction>
					</AlertDialogFooter>
				</AlertDialogContent>
			</AlertDialog>

			{/* Delete User Confirmation */}
			<AlertDialog open={deleteDialogOpen} onOpenChange={setDeleteDialogOpen}>
				<AlertDialogContent>
					<AlertDialogHeader>
						<AlertDialogTitle>
							{textGet("backoffice.company_users.delete.confirm_title")}
						</AlertDialogTitle>
						<AlertDialogDescription>
							{textGet("backoffice.company_users.delete.confirm_description")} (
							<strong>{deletingUser?.user_name}</strong>)
						</AlertDialogDescription>
					</AlertDialogHeader>
					<AlertDialogFooter>
						<AlertDialogCancel disabled={deleting}>
							{textGet("backoffice.company_users.cancel")}
						</AlertDialogCancel>
						<AlertDialogAction
							onClick={handleDelete}
							disabled={deleting}
							className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
						>
							{deleting && <Spinner />}
							{textGet("backoffice.company_users.delete.confirm")}
						</AlertDialogAction>
					</AlertDialogFooter>
				</AlertDialogContent>
			</AlertDialog>
		</>
	);
};

export default CompanyUsers;
