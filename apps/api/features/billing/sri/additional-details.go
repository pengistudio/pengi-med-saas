package sri

type Tax struct {
	Code           string `json:"codigo" xml:"codigo"`
	CodePercentage string `json:"codigoPorcentaje" xml:"codigoPorcentaje"`
	Tariff         string `json:"tarifa" xml:"tarifa"`
	TaxableBase    string `json:"baseImponible" xml:"baseImponible"`
	Value          string `json:"valor" xml:"valor"`
}

type Taxes struct {
	Taxes []Tax `json:"impuesto" xml:"impuesto"`
}

type Detail struct {
	MainCode             string  `json:"codigoPrincipal,omitempty" xml:"codigoPrincipal,omitempty"`
	SecondaryCode        string  `json:"codigoAuxiliar,omitempty" xml:"codigoAuxiliar,omitempty"`
	Description          string  `json:"descripcion" xml:"descripcion"`
	UnitMeasure          *string `json:"unidadMedida,omitempty" xml:"unidadMedida,omitempty"`
	Quantity             string  `json:"cantidad" xml:"cantidad"`
	UnitPrice            string  `json:"precioUnitario" xml:"precioUnitario"`
	PriceWithoutSubsidy  *string `json:"precioSinSubsidio,omitempty" xml:"precioSinSubsidio,omitempty"`
	Discount             string  `json:"descuento" xml:"descuento"`
	TotalPriceWithoutTax string  `json:"precioTotalSinImpuesto" xml:"precioTotalSinImpuesto"`
	Taxes                Taxes   `json:"impuestos" xml:"impuestos"`
}

type Details struct {
	Details []Detail `json:"detalle" xml:"detalle"`
}
