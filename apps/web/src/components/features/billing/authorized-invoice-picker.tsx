import { useText } from "@pengi/shared";
import {
	Combobox,
	ComboboxContent,
	ComboboxEmpty,
	ComboboxInput,
	ComboboxItem,
	ComboboxList,
} from "@pengi/ui";
import { useEffect, useState } from "react";
import { useLocation, useSearchParams } from "react-router";
import { getAllInvoices, type Invoice } from "@/api/billing-service";
import { documentNumber, invoiceBuyerName } from "@/lib/billing/sri-documents";

export { invoiceBuyerName };

const SEARCH_DEBOUNCE_MS = 300;
/** One server page; typing narrows it (number, buyer name or identification). */
const RESULTS_LIMIT = 20;

export function invoiceOptionLabel(invoice: Invoice) {
	const buyer = invoiceBuyerName(invoice);
	return buyer
		? `${documentNumber(invoice)} — ${buyer}`
		: documentNumber(invoice);
}

/**
 * Authorized invoices of the tenant's current SRI ambiente searched on the
 * server (status=authorized, sri_environment=current), for the
 * credit and debit note forms: only an authorized invoice can be corrected.
 */
export function AuthorizedInvoicePicker({
	value,
	onChange,
	placeholder,
	disabled = false,
}: {
	value: Invoice | null;
	onChange: (invoice: Invoice | null) => void;
	placeholder: string;
	disabled?: boolean;
}) {
	const { textGet, formatMoney } = useText();
	const [search, setSearch] = useState("");
	const [query, setQuery] = useState("");
	const [invoices, setInvoices] = useState<Invoice[]>([]);

	useEffect(() => {
		const id = setTimeout(() => setQuery(search.trim()), SEARCH_DEBOUNCE_MS);
		return () => clearTimeout(id);
	}, [search]);

	useEffect(() => {
		// Picking an invoice writes its label into the input: nothing to search.
		if (value && query === invoiceOptionLabel(value)) return;
		let cancelled = false;
		getAllInvoices({
			search: query,
			status: "authorized",
			sri_environment: "current",
			limit: RESULTS_LIMIT,
		}).then((res) => {
			if (cancelled) return;
			setInvoices(res.success ? (res.data?.items ?? []) : []);
		});
		return () => {
			cancelled = true;
		};
	}, [query, value]);

	return (
		<Combobox
			items={invoices}
			filter={null}
			value={value}
			onValueChange={(inv) => onChange((inv as Invoice | null) ?? null)}
			onInputValueChange={setSearch}
			itemToStringLabel={(inv: Invoice) => invoiceOptionLabel(inv)}
			isItemEqualToValue={(a: Invoice, b: Invoice) => a.ID === b.ID}
			disabled={disabled}
		>
			<ComboboxInput placeholder={placeholder} disabled={disabled} />
			<ComboboxContent>
				<ComboboxEmpty>{textGet("billing.invoice_picker.empty")}</ComboboxEmpty>
				<ComboboxList>
					{(inv: Invoice) => (
						<ComboboxItem key={inv.ID} value={inv}>
							<span className="flex w-full justify-between gap-3">
								<span className="truncate">{invoiceOptionLabel(inv)}</span>
								<span className="tabular-nums text-muted-foreground">
									{formatMoney(inv.total)}
								</span>
							</span>
						</ComboboxItem>
					)}
				</ComboboxList>
			</ComboboxContent>
		</Combobox>
	);
}

/**
 * The invoice the form opens with: passed in the navigation state by the
 * invoice list ("Nota de crédito" row action), else looked up by its
 * sequential (?q=) among the authorized invoices and matched by id.
 */
export function usePreselectedInvoice() {
	const location = useLocation();
	const [params] = useSearchParams();
	const fromState = (location.state as { invoice?: Invoice } | null)?.invoice;
	const id = Number(params.get("invoice_id"));
	const q = params.get("q") ?? "";
	const [found, setFound] = useState<Invoice | null>(null);

	useEffect(() => {
		if (fromState || !id || !q) return;
		let cancelled = false;
		getAllInvoices({
			search: q,
			status: "authorized",
			sri_environment: "current",
			limit: 20,
		}).then((res) => {
			if (cancelled || !res.success) return;
			setFound(res.data.items.find((inv) => inv.ID === id) ?? null);
		});
		return () => {
			cancelled = true;
		};
	}, [fromState, id, q]);

	return fromState && (!id || fromState.ID === id) ? fromState : found;
}
