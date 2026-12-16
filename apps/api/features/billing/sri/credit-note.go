package sri

import "encoding/xml"

// CreditNoteSRI representa el XML "notaCredito" (código SRI 04), ficha técnica v1.1.0.
// Its infoNotaCredito, detalle and totalImpuesto differ from the factura ones,
// so it has its own structs; encoding/xml follows field order, which must be
// the XSD sequence (testdata/xsd/NotaCredito_V1.1.0.xsd).
type CreditNoteSRI struct {
	XMLName        xml.Name          `xml:"notaCredito"`
	ID             string            `xml:"id,attr"`
	Version        string            `xml:"version,attr"`
	XmlnsDS        string            `xml:"xmlns:ds,attr"`
	XmlnsXSI       string            `xml:"xmlns:xsi,attr"`
	TaxInfo        TaxInfo           `json:"infoTributaria" xml:"infoTributaria"`
	CreditNoteInfo CreditNoteInfo    `json:"infoNotaCredito" xml:"infoNotaCredito"`
	Details        CreditNoteDetails `json:"detalles" xml:"detalles"`
	AdditionalInfo *AdditionalInfo   `json:"infoAdicional,omitempty" xml:"infoAdicional,omitempty"`
}

type CreditNoteInfo struct {
	IssueDate            string `json:"fechaEmision" xml:"fechaEmision"`
	EstablishmentAddress string `json:"dirEstablecimiento,omitempty" xml:"dirEstablecimiento,omitempty"`
	/*
	  RUC 04
	  CÉDULA 05
	  PASAPORTE 06
	  VENTA A CONSUMIDOR FINAL* 07
	  IDENTIFICACIÓN DELEXTERIOR* 08
	*/
	BuyerIdentificationType string  `json:"tipoIdentificacionComprador" xml:"tipoIdentificacionComprador"`
	BuyerSocialReason       string  `json:"razonSocialComprador" xml:"razonSocialComprador"`
	BuyerIdentification     string  `json:"identificacionComprador" xml:"identificacionComprador"`
	SpecialContributor      *string `json:"contribuyenteEspecial,omitempty" xml:"contribuyenteEspecial,omitempty"`
	AccountingObliged       string  `json:"obligadoContabilidad" xml:"obligadoContabilidad"`
	// Documento que se está modificando (la factura original)
	ModifiedDocCode      string                   `json:"codDocModificado" xml:"codDocModificado"` // "01" Factura
	ModifiedDocNumber    string                   `json:"numDocModificado" xml:"numDocModificado"` // "001-001-000000123"
	ModifiedDocIssueDate string                   `json:"fechaEmisionDocSustento" xml:"fechaEmisionDocSustento"`
	TotalWithoutTaxes    string                   `json:"totalSinImpuestos" xml:"totalSinImpuestos"`
	ValueModification    string                   `json:"valorModificacion" xml:"valorModificacion"`
	Currency             *string                  `json:"moneda,omitempty" xml:"moneda,omitempty"`
	TotalWithTaxes       CreditNoteTotalWithTaxes `json:"totalConImpuestos" xml:"totalConImpuestos"`
	Motivo               string                   `json:"motivo" xml:"motivo"`
}

// CreditNoteTotalTax is a <totalImpuesto> of a nota de crédito: unlike the
// factura one it has neither descuentoAdicional nor tarifa.
type CreditNoteTotalTax struct {
	Code           string  `json:"codigo" xml:"codigo"`
	PercentageCode string  `json:"codigoPorcentaje" xml:"codigoPorcentaje"`
	TaxableBase    string  `json:"baseImponible" xml:"baseImponible"`
	Value          string  `json:"valor" xml:"valor"`
	VatRefundValue *string `json:"valorDevolucionIva,omitempty" xml:"valorDevolucionIva,omitempty"`
}

type CreditNoteTotalWithTaxes struct {
	TotalTax []CreditNoteTotalTax `json:"totalImpuesto" xml:"totalImpuesto"`
}

// CreditNoteDetail is a <detalle> of a nota de crédito: codigoInterno and
// codigoAdicional instead of the factura's codigoPrincipal/codigoAuxiliar, and
// no unidadMedida/precioSinSubsidio.
type CreditNoteDetail struct {
	InternalCode         string `json:"codigoInterno,omitempty" xml:"codigoInterno,omitempty"`
	AdditionalCode       string `json:"codigoAdicional,omitempty" xml:"codigoAdicional,omitempty"`
	Description          string `json:"descripcion" xml:"descripcion"`
	Quantity             string `json:"cantidad" xml:"cantidad"`
	UnitPrice            string `json:"precioUnitario" xml:"precioUnitario"`
	Discount             string `json:"descuento" xml:"descuento"`
	TotalPriceWithoutTax string `json:"precioTotalSinImpuesto" xml:"precioTotalSinImpuesto"`
	Taxes                Taxes  `json:"impuestos" xml:"impuestos"`
}

type CreditNoteDetails struct {
	Details []CreditNoteDetail `json:"detalle" xml:"detalle"`
}
