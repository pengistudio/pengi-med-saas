package services

import (
	"fmt"

	"pengi-med-saas/core/money"
	billing_models "pengi-med-saas/features/billing/models"
	invoiceSRI "pengi-med-saas/features/billing/sri"
	tenant "pengi-med-saas/features/tenants/models"
)

func reorderDebitMotives(debitNote billing_models.DebitNote, amounts DocumentAmounts) invoiceSRI.DebitMotives {
	var motives []invoiceSRI.DebitMotive
	for i, motive := range debitNote.Motives {
		motives = append(motives, invoiceSRI.DebitMotive{
			Reason: SRIText(motive.Reason),
			Value:  money.Format(amounts.Lines[i].Subtotal),
		})
	}
	return invoiceSRI.DebitMotives{Motive: motives}
}

func reorderDebitNoteInfo(debitNote billing_models.DebitNote, tenantObj tenant.Tenant, establishmentAddress string, amounts DocumentAmounts) invoiceSRI.DebitNoteInfo {
	var taxes []invoiceSRI.Tax
	for _, total := range formatGroups(amounts.Groups) {
		taxes = append(taxes, invoiceSRI.Tax{
			Code:           total.Code,
			CodePercentage: total.PercentageCode,
			Tariff:         total.Rate,
			TaxableBase:    total.TaxableBase,
			Value:          total.Value,
		})
	}

	// Same buyer as the charged invoice.
	buyer := invoiceBuyer("debit_note", debitNote.ID, debitNote.Invoice)

	modifiedDocNumber := fmt.Sprintf("%s-%s-%s", debitNote.Invoice.EstablishmentCode, debitNote.Invoice.EmissionPointCode, debitNote.Invoice.Sequential)

	return invoiceSRI.DebitNoteInfo{
		IssueDate:               SRIDate(debitNote.IssueDate),
		EstablishmentAddress:    SRIText(establishmentAddress),
		BuyerIdentificationType: buyer.IdentificationType,
		BuyerSocialReason:       SRIText(buyer.Name),
		BuyerIdentification:     buyer.Identification,
		SpecialContributor:      optional(tenantObj.SpecialContributorNumber),
		AccountingObliged:       accountingObliged(tenantObj),
		ModifiedDocCode:         "01", // Factura
		ModifiedDocNumber:       modifiedDocNumber,
		ModifiedDocIssueDate:    SRIDate(debitNote.Invoice.IssueDate),
		TotalWithoutTaxes:       money.Format(amounts.Subtotal),
		Taxes:                   invoiceSRI.DebitTaxes{Taxes: taxes},
		ValueTotal:              money.Format(amounts.Total),
	}
}

// GenerateDebitNoteXml marshals a DebitNoteSRI into the XML document sent to the signer.
func GenerateDebitNoteXml(debitNoteSRI invoiceSRI.DebitNoteSRI) (string, error) {
	return marshalComprobante(debitNoteSRI)
}

// GenerateDebitNote builds the SRI nota de débito for an access key the caller
// already holds; the key never changes across attempts (see sri-document).
func GenerateDebitNote(debitNote billing_models.DebitNote, tenantObj tenant.Tenant, establishmentCode string, emissionCode string, establishmentAddress string, sriEnv string, accessKey string) (*invoiceSRI.DebitNoteSRI, error) {
	taxInfo := buildTaxInfo(debitNote.EmissionType, debitNote.DocumentCode, debitNote.Sequential, accessKey, tenantObj, establishmentCode, emissionCode, sriEnv)
	for _, motive := range debitNote.Motives {
		if err := checkLineTax("debit note", motive.Reason, motive.TaxCode, motive.TaxPercentageCode); err != nil {
			return nil, err
		}
	}
	amounts, err := DebitNoteAmounts(debitNote)
	if err != nil {
		return nil, err
	}

	return &invoiceSRI.DebitNoteSRI{
		ID:             "comprobante",
		Version:        "1.0.0",
		XmlnsDS:        "http://www.w3.org/2000/09/xmldsig#",
		XmlnsXSI:       "http://www.w3.org/2001/XMLSchema-instance",
		TaxInfo:        taxInfo,
		DebitNoteInfo:  reorderDebitNoteInfo(debitNote, tenantObj, establishmentAddress, amounts),
		Motives:        reorderDebitMotives(debitNote, amounts),
		AdditionalInfo: xmlAdditionalInfo(debitNote.Invoice, InvoiceBuyer(debitNote.Invoice), IssueProviderRUC(debitNote.SriIssue)),
	}, nil
}
