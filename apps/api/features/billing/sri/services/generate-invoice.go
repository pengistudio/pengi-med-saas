package services

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"pengi-med-saas/core/money"
	invoice "pengi-med-saas/features/billing/models"
	invoiceSRI "pengi-med-saas/features/billing/sri"
	tenant "pengi-med-saas/features/tenants/models"
)

type Invoice = invoice.Invoice
type CatalogItem = invoice.CatalogItem

// Modulo11 calcula el dígito verificador
func Modulo11(input string) string {
	factor := 2
	sum := 0

	for i := len(input) - 1; i >= 0; i-- {
		num := int(input[i] - '0')
		sum += num * factor
		factor++
		if factor > 7 {
			factor = 2
		}
	}

	mod := 11 - (sum % 11)
	if mod == 11 {
		return "0"
	}
	if mod == 10 {
		return "1"
	}
	return strconv.Itoa(mod)
}

// GenerateAccessKey genera la clave de acceso para el SRI. Es genérica a
// cualquier tipo de comprobante (factura, nota de crédito, nota de débito, ...) —
// solo depende del código de documento SRI, no de qué struct de Go lo representa.
func GenerateAccessKey(issueDate time.Time, documentCode string, ruc string, establishmentCode string, emissionCode string, sequential string, emissionType string, sriEnv string) (string, error) {
	max := big.NewInt(90000000) // Rango: 0 - 89999999
	n, err := rand.Int(rand.Reader, max)
	if err != nil {
		return "", fmt.Errorf("failed to generate random access key: %w", err)
	}

	result := int(n.Int64() + 10000000)                  // Asegura que tenga 8 dígitos
	date := issueDate.In(sriLocation).Format("02012006") // ddmmaaaa, día de Ecuador (= fechaEmision)
	randomCode := strconv.Itoa(result)                   // Puedes generar uno aleatorio de 8 dígitos

	base := date + documentCode + ruc + sriEnv + establishmentCode + emissionCode + sequential + randomCode + emissionType
	verifier := Modulo11(base)

	return base + verifier, nil // total: 49 caracteres
}

// buildTaxInfo builds the infoTributaria shared by every comprobante. Blank
// optional fields are left out (an empty element violates the XSD minLength).
// The issuer legends go through the same normalization as the settings
// handler: a stored value that is not valid (data older than DB20261215_1) is
// left out rather than breaking the emission. regimenMicroempresas is never
// emitted.
func buildTaxInfo(emissionType string, documentCode string, sequential string, accessKey string, tenantObj tenant.Tenant, establishmentCode string, emissionCode string, sriEnv string) invoiceSRI.TaxInfo {
	return invoiceSRI.TaxInfo{
		Environment:         sriEnv,
		EmissionType:        emissionType,
		CorporateName:       SRIText(tenantObj.CorporateName),
		TradeName:           SRIText(tenantObj.TradeName),
		TaxID:               tenantObj.TaxID,
		AccessKey:           accessKey,
		DocumentCode:        documentCode,
		Establishment:       establishmentCode,
		EmissionPoint:       emissionCode,
		Sequential:          sequential,
		HeadquartersAddress: SRIText(tenantObj.Address),
		WithholdingAgent:    nilIfBlank(tenantObj.SriWithholdingAgent()),
		RimpeTaxpayer:       nilIfBlank(tenantObj.SriRimpeTaxpayer()),
	}
}

func findProduct(id uint, services []CatalogItem) *CatalogItem {
	for i := range services {
		if services[i].ID == id {
			return &services[i]
		}
	}
	return nil
}

// reorderDetails builds the <detalle> list from the computed line amounts; an
// item whose product is not in services, or without a tax code, is an error
// (a factura without detalles, or with an empty <codigo>, fails the XSD).
func reorderDetails(invoice Invoice, services []CatalogItem, amounts DocumentAmounts) (invoiceSRI.Details, error) {
	var details []invoiceSRI.Detail
	for i, item := range invoice.Items {
		product := findProduct(uint(item.ProductID), services)
		if product == nil {
			return invoiceSRI.Details{}, fmt.Errorf("invoice item %q: product %d not found", item.Description, item.ProductID)
		}
		if err := checkLineTax("invoice", item.Description, item.TaxCode, item.TaxPercentage); err != nil {
			return invoiceSRI.Details{}, err
		}
		line := amounts.Lines[i]
		details = append(details, invoiceSRI.Detail{
			MainCode:             SRICode(product.SKU),
			Description:          SRIText(item.Description),
			Quantity:             money.FormatMicros(line.QuantityMicros),
			UnitPrice:            money.FormatMicros(line.UnitPriceMicros),
			Discount:             money.Format(line.Discount),
			TotalPriceWithoutTax: money.Format(line.Subtotal),
			Taxes:                invoiceSRI.Taxes{Taxes: lineTaxesXML(line.Taxes)},
		})
	}
	return invoiceSRI.Details{Details: details}, nil
}

func reorderInvoiceInfo(invoice Invoice, tenantObj tenant.Tenant, establishmentAddress string, amounts DocumentAmounts) invoiceSRI.InvoiceInfo {
	payment := []invoiceSRI.Payment{
		{
			PaymentMethod: paymentMethodOrDefault(invoice.PaymentMethod),
			Total:         money.Format(amounts.Total),
			Term:          strings.TrimSpace(invoice.Term),
			TimeUnit:      strings.TrimSpace(invoice.TimeUnit),
		},
	}

	var totalWithTaxes []invoiceSRI.TotalWithTax
	for _, total := range formatGroups(amounts.Groups) {
		rate := total.Rate
		totalWithTaxes = append(totalWithTaxes, invoiceSRI.TotalWithTax{
			Code:               total.Code,
			PercentageCode:     total.PercentageCode,
			AdditionalDiscount: "0.00",
			TaxableBase:        total.TaxableBase,
			Rate:               &rate,
			Value:              total.Value,
		})
	}

	buyer := invoiceBuyer("invoice", invoice.ID, invoice)

	return invoiceSRI.InvoiceInfo{
		IssueDate:               SRIDate(invoice.IssueDate),
		BuyerIdentification:     buyer.Identification,
		BuyerAddress:            buyerAddress(buyer),
		BuyerIdentificationType: buyer.IdentificationType,
		BuyerSocialReason:       SRIText(buyer.Name),
		EstablishmentAddress:    SRIText(establishmentAddress),
		SpecialContributor:      optional(tenantObj.SpecialContributorNumber),
		AccountingObliged:       accountingObliged(tenantObj),
		Currency:                "DOLAR",
		TotalAmount:             money.Format(amounts.Total),
		TotalWithoutTaxes:       money.Format(amounts.Subtotal),
		TotalWithTaxes: invoiceSRI.TotalWithTaxes{
			TotalTax: totalWithTaxes,
		},
		TotalDiscount: money.Format(amounts.Discount),
		Payments:      invoiceSRI.Payments{Payment: payment},
	}
}

// GenerateInvoiceXml marshals an InvoiceSRI into the XML document sent to the signer.
func GenerateInvoiceXml(invoiceSRI invoiceSRI.InvoiceSRI) (string, error) {
	return marshalComprobante(invoiceSRI)
}

// GenerateInvoice builds the SRI factura for an access key the caller already
// holds; the key never changes across attempts (see sri-document).
func GenerateInvoice(invoice Invoice, services []CatalogItem, tenantObj tenant.Tenant, establishmentCode string, emissionCode string, establishmentAddress string, sriEnv string, accessKey string) (*invoiceSRI.InvoiceSRI, error) {
	infoTributariaData := buildTaxInfo(invoice.EmissionType, invoice.DocumentCode, invoice.Sequential, accessKey, tenantObj, establishmentCode, emissionCode, sriEnv)
	// Amounts are recomputed from the items' frozen inputs (quantity, unit
	// price, discount, tax), never read from the stored aggregates.
	amounts, err := InvoiceAmounts(invoice)
	if err != nil {
		return nil, err
	}
	invoiceInfo := reorderInvoiceInfo(invoice, tenantObj, establishmentAddress, amounts)
	invoiceDetails, err := reorderDetails(invoice, services, amounts)
	if err != nil {
		return nil, err
	}

	invoiceSRIObj := &invoiceSRI.InvoiceSRI{
		ID:          "comprobante",
		Version:     "1.1.0",
		XmlnsDS:     "http://www.w3.org/2000/09/xmldsig#",
		XmlnsXSI:    "http://www.w3.org/2001/XMLSchema-instance",
		TaxInfo:     infoTributariaData,
		InvoiceInfo: invoiceInfo,
		Details:     invoiceDetails,
		// infoAdicional goes last in the XSD; encoding/xml follows field order.
		AdditionalInfo: xmlAdditionalInfo(invoice, InvoiceBuyer(invoice), IssueProviderRUC(invoice.SriIssue)),
	}

	return invoiceSRIObj, nil
}
