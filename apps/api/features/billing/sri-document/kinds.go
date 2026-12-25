package sri_document

import (
	"fmt"
	"strings"

	"pengi-med-saas/core/money"
	billing_models "pengi-med-saas/features/billing/models"
	sri_services "pengi-med-saas/features/billing/sri/services"
	tenant_models "pengi-med-saas/features/tenants/models"

	"gorm.io/gorm"
)

// Tenant storage folders of each kind's signed XML and RIDE. Constants so the
// kinds' own callbacks can name their files without an initialization cycle.
const (
	invoicesFolder    = "invoices"
	creditNotesFolder = "credit-notes"
	debitNotesFolder  = "debit-notes"
)

// Kinds lists every comprobante electrónico the lifecycle processes.
var Kinds = []Kind{Invoice, CreditNote, DebitNote}

var Invoice = Kind{
	Name:           "invoice",
	Queue:          "invoice_tasks",
	Folder:         invoicesFolder,
	Model:          &billing_models.Invoice{},
	MessageIDField: "invoice_id",
	BuildXML: func(db *gorm.DB, id uint, tenant tenant_models.Tenant, accessKey string, sriEnv string) (string, error) {
		address, err := requireAddress(tenant)
		if err != nil {
			return "", err
		}
		var invoice billing_models.Invoice
		if err := db.Unscoped().Preload("Patient").First(&invoice, id).Error; err != nil {
			return "", err
		}
		if err := db.Unscoped().Where("invoice_id = ?", id).Find(&invoice.Items).Error; err != nil {
			return "", err
		}
		if err := refreshBuyerSnapshot(db, &invoice); err != nil {
			return "", err
		}
		// The buyer may have changed since the invoice was created (a patient
		// whose document was removed becomes Consumidor Final): the limits
		// checked on create are checked again on what is about to be declared.
		if err := checkInvoiceBuyer(sri_services.InvoiceBuyer(invoice), invoice.Total); err != nil {
			return "", err
		}
		if err := recordProviderRUC(db, &billing_models.Invoice{}, id, &invoice.SriIssue); err != nil {
			return "", err
		}
		var priced []pricedItem
		for _, item := range invoice.Items {
			priced = append(priced, pricedItem{item.ProductID, item.UnitPrice, item.TaxRate, item.IceTax})
		}
		products, err := pricedProducts(db, priced)
		if err != nil {
			return "", err
		}
		sriInvoice, err := sri_services.GenerateInvoice(invoice, products, tenant,
			invoice.EstablishmentCode, invoice.EmissionPointCode, address, sriEnv, accessKey)
		if err != nil {
			return "", err
		}
		return sri_services.GenerateInvoiceXml(*sriInvoice)
	},
	// The RIDE (printed representation) is stored next to the signed XML. It has
	// tax and legal validity (ficha técnica §8.19), but a failure to render it
	// never fails the already-authorized comprobante; it is re-rendered on download.
	OnAuthorized: func(db *gorm.DB, docs Documents, id uint, tenant tenant_models.Tenant) error {
		var invoice billing_models.Invoice
		if err := db.Unscoped().Preload("Patient").First(&invoice, id).Error; err != nil {
			return err
		}
		if err := db.Unscoped().Where("invoice_id = ?", id).Find(&invoice.Items).Error; err != nil {
			return err
		}
		if invoice.AccessKey == nil {
			return fmt.Errorf("invoice %d has no access key", invoice.ID)
		}
		pdf, err := sri_services.GenerateInvoiceRide(docs.Renderer, invoice, tenant, establishmentAddress(tenant))
		if err != nil {
			return fmt.Errorf("render RIDE: %w", err)
		}
		return docs.Files.Write(tenant.ID, RideName(*invoice.AccessKey), pdf)
	},
	EmailTitle: "billing.document.email.title.invoice",
	Email: func(db *gorm.DB, docs Documents, id uint, tenant tenant_models.Tenant) (EmailContent, error) {
		var invoice billing_models.Invoice
		if err := db.Unscoped().Preload("Patient").Preload("Items").First(&invoice, id).Error; err != nil {
			return EmailContent{}, fmt.Errorf("load invoice %d: %w", id, err)
		}
		if invoice.AccessKey == nil {
			return EmailContent{}, fmt.Errorf("invoice %d has no access key", invoice.ID)
		}
		return EmailContent{
			BuyerEmail: sri_services.InvoiceBuyer(invoice).Email,
			Number:     documentNumber(invoice.EstablishmentCode, invoice.EmissionPointCode, invoice.Sequential),
			Total:      invoice.Total,
			IssueDate:  invoice.IssueDate,
			AccessKey:  *invoice.AccessKey,
			Ride:       func() ([]byte, error) { return InvoiceRide(docs, invoice, tenant) },
		}, nil
	},
}

var CreditNote = Kind{
	Name:           "credit_note",
	Queue:          "credit_note_tasks",
	Folder:         creditNotesFolder,
	Model:          &billing_models.CreditNote{},
	MessageIDField: "credit_note_id",
	BuildXML: func(db *gorm.DB, id uint, tenant tenant_models.Tenant, accessKey string, sriEnv string) (string, error) {
		address, err := requireAddress(tenant)
		if err != nil {
			return "", err
		}
		var creditNote billing_models.CreditNote
		if err := db.Unscoped().Preload("Invoice").Preload("Invoice.Patient").First(&creditNote, id).Error; err != nil {
			return "", err
		}
		if err := db.Unscoped().Where("credit_note_id = ?", id).Find(&creditNote.Items).Error; err != nil {
			return "", err
		}
		if sri_services.InvoiceBuyer(creditNote.Invoice).IsFinalConsumer() {
			return "", ErrFinalConsumerNote
		}
		if err := recordProviderRUC(db, &billing_models.CreditNote{}, id, &creditNote.SriIssue); err != nil {
			return "", err
		}
		var priced []pricedItem
		for _, item := range creditNote.Items {
			priced = append(priced, pricedItem{item.ProductID, item.UnitPrice, item.TaxRate, item.IceTax})
		}
		products, err := pricedProducts(db, priced)
		if err != nil {
			return "", err
		}
		sriCreditNote, err := sri_services.GenerateCreditNote(creditNote, products, tenant,
			creditNote.EstablishmentCode, creditNote.EmissionPointCode, address, sriEnv, accessKey)
		if err != nil {
			return "", err
		}
		return sri_services.GenerateCreditNoteXml(*sriCreditNote)
	},
	// Same semantics as the invoice: a failed render never fails the
	// authorized note; CreditNoteRide renders it again on download.
	OnAuthorized: func(db *gorm.DB, docs Documents, id uint, tenant tenant_models.Tenant) error {
		creditNote, err := loadCreditNote(db.Unscoped(), id)
		if err != nil {
			return err
		}
		if creditNote.AccessKey == nil {
			return fmt.Errorf("credit note %d has no access key", creditNote.ID)
		}
		pdf, err := renderCreditNoteRide(db, docs, creditNote, tenant)
		if err != nil {
			return fmt.Errorf("render RIDE: %w", err)
		}
		return docs.Files.Write(tenant.ID, rideFile(creditNotesFolder, *creditNote.AccessKey), pdf)
	},
	EmailTitle: "billing.document.email.title.credit_note",
	// The buyer is the credited invoice's.
	Email: func(db *gorm.DB, docs Documents, id uint, tenant tenant_models.Tenant) (EmailContent, error) {
		creditNote, err := loadCreditNote(db.Unscoped(), id)
		if err != nil {
			return EmailContent{}, err
		}
		if creditNote.AccessKey == nil {
			return EmailContent{}, fmt.Errorf("credit note %d has no access key", creditNote.ID)
		}
		key := *creditNote.AccessKey
		return EmailContent{
			BuyerEmail: sri_services.InvoiceBuyer(creditNote.Invoice).Email,
			Number:     documentNumber(creditNote.EstablishmentCode, creditNote.EmissionPointCode, creditNote.Sequential),
			Total:      creditNote.Total,
			IssueDate:  creditNote.IssueDate,
			AccessKey:  key,
			Ride: func() ([]byte, error) {
				return cachedRide(docs, tenant.ID, rideFile(creditNotesFolder, key), func() ([]byte, error) {
					return renderCreditNoteRide(db, docs, creditNote, tenant)
				})
			},
		}, nil
	},
}

var DebitNote = Kind{
	Name:           "debit_note",
	Queue:          "debit_note_tasks",
	Folder:         debitNotesFolder,
	Model:          &billing_models.DebitNote{},
	MessageIDField: "debit_note_id",
	BuildXML: func(db *gorm.DB, id uint, tenant tenant_models.Tenant, accessKey string, sriEnv string) (string, error) {
		address, err := requireAddress(tenant)
		if err != nil {
			return "", err
		}
		var debitNote billing_models.DebitNote
		if err := db.Unscoped().Preload("Invoice").Preload("Invoice.Patient").First(&debitNote, id).Error; err != nil {
			return "", err
		}
		if err := db.Unscoped().Where("debit_note_id = ?", id).Find(&debitNote.Motives).Error; err != nil {
			return "", err
		}
		if sri_services.InvoiceBuyer(debitNote.Invoice).IsFinalConsumer() {
			return "", ErrFinalConsumerNote
		}
		if err := recordProviderRUC(db, &billing_models.DebitNote{}, id, &debitNote.SriIssue); err != nil {
			return "", err
		}
		sriDebitNote, err := sri_services.GenerateDebitNote(debitNote, tenant,
			debitNote.EstablishmentCode, debitNote.EmissionPointCode, address, sriEnv, accessKey)
		if err != nil {
			return "", err
		}
		return sri_services.GenerateDebitNoteXml(*sriDebitNote)
	},
	// Same semantics as the invoice: a failed render never fails the
	// authorized note; DebitNoteRide renders it again on download.
	OnAuthorized: func(db *gorm.DB, docs Documents, id uint, tenant tenant_models.Tenant) error {
		debitNote, err := loadDebitNote(db.Unscoped(), id)
		if err != nil {
			return err
		}
		if debitNote.AccessKey == nil {
			return fmt.Errorf("debit note %d has no access key", debitNote.ID)
		}
		pdf, err := sri_services.GenerateDebitNoteRide(docs.Renderer, debitNote, tenant, establishmentAddress(tenant))
		if err != nil {
			return fmt.Errorf("render RIDE: %w", err)
		}
		return docs.Files.Write(tenant.ID, rideFile(debitNotesFolder, *debitNote.AccessKey), pdf)
	},
	EmailTitle: "billing.document.email.title.debit_note",
	// The buyer is the charged invoice's.
	Email: func(db *gorm.DB, docs Documents, id uint, tenant tenant_models.Tenant) (EmailContent, error) {
		debitNote, err := loadDebitNote(db.Unscoped(), id)
		if err != nil {
			return EmailContent{}, err
		}
		if debitNote.AccessKey == nil {
			return EmailContent{}, fmt.Errorf("debit note %d has no access key", debitNote.ID)
		}
		key := *debitNote.AccessKey
		return EmailContent{
			BuyerEmail: sri_services.InvoiceBuyer(debitNote.Invoice).Email,
			Number:     documentNumber(debitNote.EstablishmentCode, debitNote.EmissionPointCode, debitNote.Sequential),
			Total:      debitNote.Total,
			IssueDate:  debitNote.IssueDate,
			AccessKey:  key,
			Ride: func() ([]byte, error) {
				return cachedRide(docs, tenant.ID, rideFile(debitNotesFolder, key), func() ([]byte, error) {
					return sri_services.GenerateDebitNoteRide(docs.Renderer, debitNote, tenant, establishmentAddress(tenant))
				})
			},
		}, nil
	},
}

// refreshBuyerSnapshot records the invoice's current buyer (customer, else
// patient, else Consumidor Final) on it, right before it is signed. BuildXML
// only runs on a claimed invoice the SRI cannot have (an attempt it did not
// answer resends its stored XML instead), so the snapshot is frozen as of the
// last build and never rewritten once received
// (validated/authorized). A customer that no longer resolves fails the build
// instead of silently declaring another buyer.
func refreshBuyerSnapshot(db *gorm.DB, invoice *billing_models.Invoice) error {
	var customer *billing_models.Customer
	if invoice.CustomerID != nil {
		var c billing_models.Customer
		if err := db.Unscoped().Where("tenant_id = ?", invoice.TenantID).First(&c, *invoice.CustomerID).Error; err != nil {
			return fmt.Errorf("load customer %d of invoice %d: %w", *invoice.CustomerID, invoice.ID, err)
		}
		customer = &c
	} else {
		sri_services.WarnOnDanglingPatientRef("invoice", invoice.ID, invoice.PatientID, invoice.Patient)
	}
	invoice.Customer = customer
	invoice.BuyerSnapshot = sri_services.ResolveLiveBuyer(customer, invoice.Patient).Snapshot()
	if err := db.Unscoped().Model(&billing_models.Invoice{}).Where("id = ?", invoice.ID).
		Updates(invoice.BuyerSnapshot.Columns()).Error; err != nil {
		return fmt.Errorf("store buyer of invoice %d: %w", invoice.ID, err)
	}
	return nil
}

// checkInvoiceBuyer refuses an invoice the SRI would reject for its buyer:
// Consumidor Final above FinalConsumerMaxTotal (error 69) or a 10-digit
// document that is not a valid cédula.
func checkInvoiceBuyer(buyer sri_services.Buyer, total float64) error {
	if buyer.IsFinalConsumer() && money.Cents(total) > money.Cents(billing_models.FinalConsumerMaxTotal) {
		return ErrFinalConsumerLimit
	}
	if !sri_services.ValidBuyerIdentification(buyer) {
		return ErrInvalidBuyerID
	}
	return nil
}

// recordProviderRUC stores on the document the "RUC Proveedor" its XML is
// about to declare (the current SRI_PROVIDER_RUC, "" when unset) and sets it
// on issue, so the XML and any later RIDE print the same value. Like the
// buyer snapshot it is rewritten on each attempt and frozen once received.
func recordProviderRUC(db *gorm.DB, model any, id uint, issue *billing_models.SriIssue) error {
	ruc := sri_services.ProviderRUC()
	if err := db.Unscoped().Model(model).Where("id = ?", id).Update("provider_ruc", ruc).Error; err != nil {
		return fmt.Errorf("store RUC Proveedor of document %d: %w", id, err)
	}
	issue.ProviderRUC = &ruc
	return nil
}

// pricedItem is the price and taxes frozen on a document line when it was issued.
type pricedItem struct {
	ProductID uint
	UnitPrice float64
	TaxRate   float64
	IceTax    float64
}

// pricedProducts loads each line's catalog product with the price and taxes
// frozen on the line, which is what the XML must declare.
func pricedProducts(db *gorm.DB, items []pricedItem) ([]billing_models.CatalogItem, error) {
	var products []billing_models.CatalogItem
	for _, item := range items {
		var product billing_models.CatalogItem
		if err := db.Unscoped().First(&product, item.ProductID).Error; err != nil {
			return nil, fmt.Errorf("load catalog item %d: %w", item.ProductID, err)
		}
		product.UnitPrice = item.UnitPrice
		product.Tax = item.TaxRate
		product.IceTax = item.IceTax
		products = append(products, product)
	}
	return products, nil
}

// establishmentAddress is the tenant's dirección matriz as stored, trimmed. Pengi
// has no per-establishment address yet. It may be empty: only the RIDE of an
// already authorized document uses it as is; XML goes through requireAddress.
func establishmentAddress(tenant tenant_models.Tenant) string {
	return strings.TrimSpace(tenant.Address)
}

// requireAddress is the address an XML must carry: the SRI requires the issuer's
// dirección matriz, so a blank one is an error instead of invented text.
func requireAddress(tenant tenant_models.Tenant) (string, error) {
	address := establishmentAddress(tenant)
	if address == "" {
		return "", ErrMissingAddress
	}
	return address, nil
}

// RideFileName is the tenant file holding an authorized document's RIDE PDF,
// next to its signed XML.
func RideFileName(kind Kind, accessKey string) string {
	return rideFile(kind.Folder, accessKey)
}

func rideFile(folder, accessKey string) string {
	return folder + "/" + accessKey + ".pdf"
}

// SignedXMLName is the tenant file holding a document's signed XML: the
// comprobante the SRI authorized (it is removed when the SRI rejects it).
func SignedXMLName(kind Kind, accessKey string) string {
	return signedXMLName(kind, accessKey)
}

// RideName is the tenant file holding an authorized invoice's RIDE PDF.
func RideName(accessKey string) string {
	return rideFile(invoicesFolder, accessKey)
}

// InvoiceXMLName is the tenant file holding an invoice's signed XML.
func InvoiceXMLName(accessKey string) string {
	return signedXMLName(Invoice, accessKey)
}

// cachedRide returns the stored RIDE, rendering and caching it when it is
// missing (e.g. documents authorized before RIDEs were stored).
func cachedRide(docs Documents, tenantID uint, name string, render func() ([]byte, error)) ([]byte, error) {
	if pdf, err := docs.Files.Read(tenantID, name); err == nil {
		return pdf, nil
	}
	pdf, err := render()
	if err != nil {
		return nil, fmt.Errorf("render RIDE: %w", err)
	}
	_ = docs.Files.Write(tenantID, name, pdf) // a cache: the next download renders again if this fails
	return pdf, nil
}

// InvoiceRide returns an authorized invoice's stored RIDE, rendering and
// caching it when it is missing. invoice must be loaded with its Patient and Items.
func InvoiceRide(docs Documents, invoice billing_models.Invoice, tenant tenant_models.Tenant) ([]byte, error) {
	if invoice.AccessKey == nil {
		return nil, fmt.Errorf("invoice %d has no access key", invoice.ID)
	}
	return cachedRide(docs, tenant.ID, RideName(*invoice.AccessKey), func() ([]byte, error) {
		return sri_services.GenerateInvoiceRide(docs.Renderer, invoice, tenant, establishmentAddress(tenant))
	})
}

// CreditNoteRide returns an authorized credit note's stored RIDE, rendering and
// caching it when it is missing. db loads the note's lines and invoice; pass a
// tenant-bound handle from a request.
func CreditNoteRide(db *gorm.DB, docs Documents, id uint, tenant tenant_models.Tenant) ([]byte, error) {
	creditNote, err := loadCreditNote(db, id)
	if err != nil {
		return nil, err
	}
	if creditNote.AccessKey == nil {
		return nil, fmt.Errorf("credit note %d has no access key", creditNote.ID)
	}
	return cachedRide(docs, tenant.ID, RideFileName(CreditNote, *creditNote.AccessKey), func() ([]byte, error) {
		return renderCreditNoteRide(db, docs, creditNote, tenant)
	})
}

// DebitNoteRide returns an authorized debit note's stored RIDE, rendering and
// caching it when it is missing. db loads the note's motives and invoice; pass
// a tenant-bound handle from a request.
func DebitNoteRide(db *gorm.DB, docs Documents, id uint, tenant tenant_models.Tenant) ([]byte, error) {
	debitNote, err := loadDebitNote(db, id)
	if err != nil {
		return nil, err
	}
	if debitNote.AccessKey == nil {
		return nil, fmt.Errorf("debit note %d has no access key", debitNote.ID)
	}
	return cachedRide(docs, tenant.ID, RideFileName(DebitNote, *debitNote.AccessKey), func() ([]byte, error) {
		return sri_services.GenerateDebitNoteRide(docs.Renderer, debitNote, tenant, establishmentAddress(tenant))
	})
}

func loadCreditNote(db *gorm.DB, id uint) (billing_models.CreditNote, error) {
	var creditNote billing_models.CreditNote
	if err := db.Preload("Invoice").Preload("Invoice.Patient").Preload("Items").First(&creditNote, id).Error; err != nil {
		return creditNote, fmt.Errorf("load credit note %d: %w", id, err)
	}
	return creditNote, nil
}

func loadDebitNote(db *gorm.DB, id uint) (billing_models.DebitNote, error) {
	var debitNote billing_models.DebitNote
	if err := db.Preload("Invoice").Preload("Invoice.Patient").Preload("Motives").First(&debitNote, id).Error; err != nil {
		return debitNote, fmt.Errorf("load debit note %d: %w", id, err)
	}
	return debitNote, nil
}

// renderCreditNoteRide renders the RIDE with each line's catalog code.
func renderCreditNoteRide(db *gorm.DB, docs Documents, creditNote billing_models.CreditNote, tenant tenant_models.Tenant) ([]byte, error) {
	var ids []uint
	for _, item := range creditNote.Items {
		ids = append(ids, item.ProductID)
	}
	codes := map[uint]string{}
	if len(ids) > 0 {
		var products []billing_models.CatalogItem
		if err := db.Unscoped().Where("id IN ?", ids).Find(&products).Error; err != nil {
			return nil, fmt.Errorf("load catalog codes: %w", err)
		}
		for _, p := range products {
			codes[p.ID] = p.SKU
		}
	}
	return sri_services.GenerateCreditNoteRide(docs.Renderer, creditNote, codes, tenant, establishmentAddress(tenant))
}
