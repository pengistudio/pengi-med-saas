package services

import (
	"fmt"

	"pengi-med-saas/core/money"
	billing_models "pengi-med-saas/features/billing/models"
	invoiceSRI "pengi-med-saas/features/billing/sri"
	tenant "pengi-med-saas/features/tenants/models"
)

// reorderCreditNoteDetails builds the nota de crédito <detalle> list
// (codigoInterno, not the factura's codigoPrincipal) from the computed line
// amounts. An item whose product is not in services, or without a tax code, is
// an error.
func reorderCreditNoteDetails(items []billing_models.CreditNoteItem, services []CatalogItem, amounts DocumentAmounts) (invoiceSRI.CreditNoteDetails, error) {
	var details []invoiceSRI.CreditNoteDetail
	for i, item := range items {
		product := findProduct(item.ProductID, services)
		if product == nil {
			return invoiceSRI.CreditNoteDetails{}, fmt.Errorf("credit note item %q: product %d not found", item.Description, item.ProductID)
		}
		if err := checkLineTax("credit note", item.Description, item.TaxCode, item.TaxPercentage); err != nil {
			return invoiceSRI.CreditNoteDetails{}, err
		}
		line := amounts.Lines[i]
		details = append(details, invoiceSRI.CreditNoteDetail{
			InternalCode:         SRICode(product.SKU),
			Description:          SRIText(item.Description),
			Quantity:             money.FormatMicros(line.QuantityMicros),
			UnitPrice:            money.FormatMicros(line.UnitPriceMicros),
			Discount:             money.Format(line.Discount),
			TotalPriceWithoutTax: money.Format(line.Subtotal),
			Taxes:                invoiceSRI.Taxes{Taxes: lineTaxesXML(line.Taxes)},
		})
	}
	return invoiceSRI.CreditNoteDetails{Details: details}, nil
}

func reorderCreditNoteInfo(creditNote billing_models.CreditNote, tenantObj tenant.Tenant, establishmentAddress string, amounts DocumentAmounts) invoiceSRI.CreditNoteInfo {
	var totalWithTaxes []invoiceSRI.CreditNoteTotalTax
	for _, total := range formatGroups(amounts.Groups) {
		totalWithTaxes = append(totalWithTaxes, invoiceSRI.CreditNoteTotalTax{
			Code:           total.Code,
			PercentageCode: total.PercentageCode,
			TaxableBase:    total.TaxableBase,
			Value:          total.Value,
		})
	}

	// Same buyer as the credited invoice.
	buyer := invoiceBuyer("credit_note", creditNote.ID, creditNote.Invoice)

	modifiedDocNumber := fmt.Sprintf("%s-%s-%s", creditNote.Invoice.EstablishmentCode, creditNote.Invoice.EmissionPointCode, creditNote.Invoice.Sequential)

	currency := "DOLAR"
	return invoiceSRI.CreditNoteInfo{
		IssueDate:               SRIDate(creditNote.IssueDate),
		EstablishmentAddress:    SRIText(establishmentAddress),
		BuyerIdentificationType: buyer.IdentificationType,
		BuyerSocialReason:       SRIText(buyer.Name),
		BuyerIdentification:     buyer.Identification,
		SpecialContributor:      optional(tenantObj.SpecialContributorNumber),
		AccountingObliged:       accountingObliged(tenantObj),
		ModifiedDocCode:         "01", // Factura
		ModifiedDocNumber:       modifiedDocNumber,
		ModifiedDocIssueDate:    SRIDate(creditNote.Invoice.IssueDate),
		TotalWithoutTaxes:       money.Format(amounts.Subtotal),
		ValueModification:       money.Format(amounts.Total),
		Currency:                &currency,
		TotalWithTaxes:          invoiceSRI.CreditNoteTotalWithTaxes{TotalTax: totalWithTaxes},
		Motivo:                  SRIText(creditNote.Reason),
	}
}

// GenerateCreditNoteXml marshals a CreditNoteSRI into the XML document sent to the signer.
func GenerateCreditNoteXml(creditNoteSRI invoiceSRI.CreditNoteSRI) (string, error) {
	return marshalComprobante(creditNoteSRI)
}

// GenerateCreditNote builds the SRI nota de crédito for an access key the caller
// already holds; the key never changes across attempts (see sri-document).
func GenerateCreditNote(creditNote billing_models.CreditNote, services []CatalogItem, tenantObj tenant.Tenant, establishmentCode string, emissionCode string, establishmentAddress string, sriEnv string, accessKey string) (*invoiceSRI.CreditNoteSRI, error) {
	taxInfo := buildTaxInfo(creditNote.EmissionType, creditNote.DocumentCode, creditNote.Sequential, accessKey, tenantObj, establishmentCode, emissionCode, sriEnv)
	amounts, err := CreditNoteAmounts(creditNote)
	if err != nil {
		return nil, err
	}
	creditNoteInfo := reorderCreditNoteInfo(creditNote, tenantObj, establishmentAddress, amounts)
	details, err := reorderCreditNoteDetails(creditNote.Items, services, amounts)
	if err != nil {
		return nil, err
	}

	return &invoiceSRI.CreditNoteSRI{
		ID:             "comprobante",
		Version:        "1.1.0",
		XmlnsDS:        "http://www.w3.org/2000/09/xmldsig#",
		XmlnsXSI:       "http://www.w3.org/2001/XMLSchema-instance",
		TaxInfo:        taxInfo,
		CreditNoteInfo: creditNoteInfo,
		Details:        details,
		AdditionalInfo: xmlAdditionalInfo(creditNote.Invoice, InvoiceBuyer(creditNote.Invoice), IssueProviderRUC(creditNote.SriIssue)),
	}, nil
}
