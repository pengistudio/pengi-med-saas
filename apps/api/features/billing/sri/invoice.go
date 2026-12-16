package sri

import "encoding/xml"

type InvoiceSRI struct {
	XMLName        xml.Name        `xml:"factura"`
	ID             string          `xml:"id,attr"`
	Version        string          `xml:"version,attr"`
	XmlnsDS        string          `xml:"xmlns:ds,attr"`
	XmlnsXSI       string          `xml:"xmlns:xsi,attr"`
	TaxInfo        TaxInfo         `json:"infoTributaria" xml:"infoTributaria"`
	InvoiceInfo    InvoiceInfo     `json:"infoFactura" xml:"infoFactura"`
	Details        Details         `json:"detalles" xml:"detalles"`
	AdditionalInfo *AdditionalInfo `json:"infoAdicional,omitempty" xml:"infoAdicional,omitempty"`
}
