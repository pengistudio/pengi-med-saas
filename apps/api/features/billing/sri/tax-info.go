package sri

type TaxInfo struct {
	/*
	  pruebas 1
	  produccion 2
	*/
	Environment   string `json:"ambiente" xml:"ambiente"`
	EmissionType  string `json:"tipoEmision" xml:"tipoEmision"`
	CorporateName string `json:"razonSocial" xml:"razonSocial"`
	TradeName     string `json:"nombreComercial,omitempty" xml:"nombreComercial,omitempty"`
	TaxID         string `json:"ruc" xml:"ruc"`
	AccessKey     string `json:"claveAcceso" xml:"claveAcceso"`
	/*
	  FACTURA 01
	  LIQUIDACIÓN DE COMPRA DE
	  BIENES Y PRESTACIÓN DE
	  SERVICIOS 03
	  NOTA DE CRÉDITO 04
	  NOTA DE DÉBITO 05
	  GUÍA DE REMISIÓN 06
	  COMPROBANTE DE RETENCIÓN 07
	*/
	DocumentCode        string `json:"codDoc" xml:"codDoc"`
	Establishment       string `json:"estab" xml:"estab"`
	EmissionPoint       string `json:"ptoEmi" xml:"ptoEmi"`
	Sequential          string `json:"secuencial" xml:"secuencial"`
	HeadquartersAddress string `json:"dirMatriz" xml:"dirMatriz"`
	// No regimenMicroempresas: it is in no published XSD and the régimen was
	// repealed (ficha v2.34 lists it without defining its content).
	// agenteRetencion: digits, no leading zeros, ≤ 8 (Anexo 21).
	WithholdingAgent *string `json:"agenteRetencion,omitempty" xml:"agenteRetencion,omitempty"`
	// contribuyenteRimpe: "CONTRIBUYENTE RÉGIMEN RIMPE" or "CONTRIBUYENTE NEGOCIO
	// POPULAR - RÉGIMEN RIMPE" (Anexo 22; the Feb. 2022 XSDs only know the first).
	RimpeTaxpayer *string `json:"contribuyenteRimpe,omitempty" xml:"contribuyenteRimpe,omitempty"`
}
