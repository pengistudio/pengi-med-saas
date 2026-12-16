package services

import (
	"encoding/base64"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"strings"
	"time"

	"pengi-med-saas/core/money"
	"pengi-med-saas/core/pdfrender"
	billing_models "pengi-med-saas/features/billing/models"
	billing_templates "pengi-med-saas/features/billing/templates"
	tenant "pengi-med-saas/features/tenants/models"
)

// tenantLogoDataURI embeds the tenant's logo as a data: URI (Gotenberg loads
// nothing else); empty when the tenant has none.
func tenantLogoDataURI(tenantObj tenant.Tenant) template.URL {
	if tenantObj.LogoPath == nil {
		return ""
	}
	logoBytes, err := os.ReadFile(*tenantObj.LogoPath)
	if err != nil {
		return ""
	}
	return template.URL(fmt.Sprintf("data:%s;base64,%s", http.DetectContentType(logoBytes), base64.StdEncoding.EncodeToString(logoBytes)))
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// rideDocument is the part of a comprobante the shared RIDE header reads.
type rideDocument struct {
	kind          string // for errors and logs: "invoice", "credit_note", ...
	id            uint
	accessKey     *string
	authorizedAt  *time.Time
	issueDate     time.Time
	establishment string
	emissionPoint string
	sequential    string
	// buyerInvoice is the invoice whose buyer and additional fields the RIDE
	// shows: the invoice itself, or the one a nota modifies (with its Patient).
	buyerInvoice billing_models.Invoice
	issue        billing_models.SriIssue // the document's own ambiente and RUC Proveedor
}

// buildRideHeader builds what every RIDE shares: issuer (with its RIMPE and
// agente de retención legends), the comprobante box (ambiente of the document
// itself, emisión NORMAL), the buyer and Información Adicional.
func buildRideHeader(doc rideDocument, tenantObj tenant.Tenant, establishmentAddress string) (billing_templates.RideHeader, error) {
	if doc.accessKey == nil || *doc.accessKey == "" {
		return billing_templates.RideHeader{}, fmt.Errorf("%s %d has no access key yet", doc.kind, doc.id)
	}
	barcode, err := GenerateBarcodeBase64(*doc.accessKey)
	if err != nil {
		return billing_templates.RideHeader{}, err
	}
	authDate := ""
	if doc.authorizedAt != nil {
		authDate = SRIDateTime(*doc.authorizedAt)
	}

	buyer := invoiceBuyer(doc.kind+"_ride", doc.id, doc.buyerInvoice)

	return billing_templates.RideHeader{
		TradeName:            tenantObj.TradeName,
		CorporateName:        tenantObj.CorporateName,
		TaxID:                tenantObj.TaxID,
		MainAddress:          tenantObj.Address,
		EstablishmentAddress: establishmentAddress,
		SpecialContributor:   deref(tenantObj.SpecialContributorNumber),
		AccountingObliged:    accountingObliged(tenantObj),
		WithholdingAgent:     tenantObj.SriWithholdingAgent(),
		RimpeTaxpayer:        tenantObj.SriRimpeTaxpayer(),
		LogoDataURI:          tenantLogoDataURI(tenantObj),
		Establishment:        doc.establishment,
		EmissionPoint:        doc.emissionPoint,
		Sequential:           doc.sequential,
		AccessKey:            *doc.accessKey,
		AuthorizationDate:    authDate,
		Environment:          rideEnvironment(doc.issue),
		TestEnvironment:      doc.issue.IsTest(),
		EmissionType:         "NORMAL",
		BarcodeBase64:        barcode,
		BuyerName:            SRIText(buyer.Name),
		BuyerIdentification:  buyer.Identification,
		IssueDate:            SRIDate(doc.issueDate),
		AdditionalInfo:       rideAdditionalInfo(doc.buyerInvoice, buyer, IssueProviderRUC(doc.issue)),
	}, nil
}

// buildNoteRideHeader is the RIDE header of a nota: the shared header, with
// the buyer of the invoice it modifies, plus that invoice's number and date.
func buildNoteRideHeader(doc rideDocument, tenantObj tenant.Tenant, establishmentAddress string) (billing_templates.NoteRideHeader, error) {
	header, err := buildRideHeader(doc, tenantObj, establishmentAddress)
	if err != nil {
		return billing_templates.NoteRideHeader{}, err
	}
	invoice := doc.buyerInvoice
	return billing_templates.NoteRideHeader{
		RideHeader:           header,
		ModifiedDocType:      "FACTURA",
		ModifiedDocNumber:    fmt.Sprintf("%s-%s-%s", invoice.EstablishmentCode, invoice.EmissionPointCode, invoice.Sequential),
		ModifiedDocIssueDate: SRIDate(invoice.IssueDate),
	}, nil
}

// ridePayments is the "Forma de pago | Valor" table: the tabla 24 label of
// code (the default forma de pago when blank) for the document's total.
func ridePayments(code string, total int64) []billing_templates.RidePayment {
	return []billing_templates.RidePayment{{Method: PaymentMethodLabel(code), Value: money.Format(total)}}
}

// rideTaxSummary is the totals box of a RIDE: one row per tax group of the XML
// (same order, base and value as totalConImpuestos).
func rideTaxSummary(groups []TaxAmount) []billing_templates.InvoiceRideTaxSummary {
	out := make([]billing_templates.InvoiceRideTaxSummary, 0, len(groups))
	for _, g := range groups {
		out = append(out, billing_templates.InvoiceRideTaxSummary{
			Label: taxGroupLabel(g),
			Base:  money.Format(g.Base),
			Value: money.Format(g.Value),
		})
	}
	return out
}

// taxGroupLabel is a RIDE tax row label: "IVA 15%", "IVA NO OBJETO",
// "IVA EXENTO" or "ICE".
func taxGroupLabel(g TaxAmount) string {
	if g.Code == TaxCodeICE {
		return "ICE"
	}
	switch g.PercentageCode {
	case "6":
		return "IVA NO OBJETO"
	case "7":
		return "IVA EXENTO"
	}
	return "IVA " + strings.TrimSuffix(strings.TrimRight(money.FormatRate(g.RateBP), "0"), ".") + "%"
}

// buildCreditNoteRideData builds the RIDE of a nota de crédito. creditNote
// must be loaded with its Items and Invoice (with Patient); codes maps each
// item's ProductID to its catalog code (SKU).
func buildCreditNoteRideData(creditNote billing_models.CreditNote, codes map[uint]string, tenantObj tenant.Tenant, establishmentAddress string) (billing_templates.CreditNoteRideData, error) {
	header, err := buildNoteRideHeader(rideDocument{
		kind: "credit_note", id: creditNote.ID, accessKey: creditNote.AccessKey, authorizedAt: creditNote.AuthorizedAt,
		issueDate: creditNote.IssueDate, establishment: creditNote.EstablishmentCode, emissionPoint: creditNote.EmissionPointCode,
		sequential: creditNote.Sequential, buyerInvoice: creditNote.Invoice, issue: creditNote.SriIssue,
	}, tenantObj, establishmentAddress)
	if err != nil {
		return billing_templates.CreditNoteRideData{}, err
	}

	// The same amounts the XML emitted.
	amounts, err := CreditNoteAmounts(creditNote)
	if err != nil {
		return billing_templates.CreditNoteRideData{}, err
	}
	var items []billing_templates.CreditNoteRideItem
	for i, item := range creditNote.Items {
		line := amounts.Lines[i]
		items = append(items, billing_templates.CreditNoteRideItem{
			Code:        codes[item.ProductID],
			Quantity:    money.FormatMicros(line.QuantityMicros),
			Description: SRIText(item.Description),
			UnitPrice:   money.FormatMicros(line.UnitPriceMicros),
			Discount:    money.Format(line.Discount),
			Total:       money.Format(line.Subtotal),
		})
	}

	return billing_templates.CreditNoteRideData{
		NoteRideHeader: header,
		Reason:         SRIText(creditNote.Reason),
		Items:          items,
		Subtotal:       money.Format(amounts.Subtotal),
		Discount:       money.Format(amounts.Discount),
		TaxSummary:     rideTaxSummary(amounts.Groups),
		Total:          money.Format(amounts.Total),
	}, nil
}

// buildDebitNoteRideData builds the RIDE of a nota de débito. debitNote must be
// loaded with its Motives and Invoice (with Patient). The forma de pago is the
// modified invoice's, for the note's total.
func buildDebitNoteRideData(debitNote billing_models.DebitNote, tenantObj tenant.Tenant, establishmentAddress string) (billing_templates.DebitNoteRideData, error) {
	header, err := buildNoteRideHeader(rideDocument{
		kind: "debit_note", id: debitNote.ID, accessKey: debitNote.AccessKey, authorizedAt: debitNote.AuthorizedAt,
		issueDate: debitNote.IssueDate, establishment: debitNote.EstablishmentCode, emissionPoint: debitNote.EmissionPointCode,
		sequential: debitNote.Sequential, buyerInvoice: debitNote.Invoice, issue: debitNote.SriIssue,
	}, tenantObj, establishmentAddress)
	if err != nil {
		return billing_templates.DebitNoteRideData{}, err
	}

	// The same amounts the XML emitted.
	amounts, err := DebitNoteAmounts(debitNote)
	if err != nil {
		return billing_templates.DebitNoteRideData{}, err
	}
	var motives []billing_templates.DebitNoteRideMotive
	for i, motive := range debitNote.Motives {
		motives = append(motives, billing_templates.DebitNoteRideMotive{
			Reason: SRIText(motive.Reason),
			Value:  money.Format(amounts.Lines[i].Subtotal),
		})
	}

	var payments []billing_templates.RidePayment
	if debitNote.Invoice.PaymentMethod != "" {
		payments = ridePayments(debitNote.Invoice.PaymentMethod, amounts.Total)
	}

	return billing_templates.DebitNoteRideData{
		NoteRideHeader: header,
		Motives:        motives,
		Payments:       payments,
		Subtotal:       money.Format(amounts.Subtotal),
		TaxSummary:     rideTaxSummary(amounts.Groups),
		Total:          money.Format(amounts.Total),
	}, nil
}

// GenerateCreditNoteRide renders the RIDE of an authorized nota de crédito.
func GenerateCreditNoteRide(renderer *pdfrender.Renderer, creditNote billing_models.CreditNote, codes map[uint]string, tenantObj tenant.Tenant, establishmentAddress string) ([]byte, error) {
	data, err := buildCreditNoteRideData(creditNote, codes, tenantObj, establishmentAddress)
	if err != nil {
		return nil, err
	}
	return renderer.Render(tenantObj.ID, billing_templates.CreditNoteRide, data)
}

// GenerateDebitNoteRide renders the RIDE of an authorized nota de débito.
func GenerateDebitNoteRide(renderer *pdfrender.Renderer, debitNote billing_models.DebitNote, tenantObj tenant.Tenant, establishmentAddress string) ([]byte, error) {
	data, err := buildDebitNoteRideData(debitNote, tenantObj, establishmentAddress)
	if err != nil {
		return nil, err
	}
	return renderer.Render(tenantObj.ID, billing_templates.DebitNoteRide, data)
}
