package utils

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"pengi-med-saas/core/config"
	"time"
)

type APIResponse[T any] struct {
	Message string `json:"message"`
	Data    T      `json:"data"`
}

type SriSignerClient struct {
	httpClient *http.Client
	baseURL    string
}

type SriSignRequest struct {
	P12Buffer []byte `json:"p12Buffer"`
	Password  string `json:"password"`
	XMLBuffer []byte `json:"xmlBuffer"`
}

type SriSignResponse struct {
	XML string `json:"xml"`
}

// SriAuthorizationResponse mirrors osodreamer-sri-xml-signer's SriAuthorizationResponse.
// Note there is no separate "authorization number" in the current SRI scheme — the
// número de autorización shown on the RIDE is the same 49-digit claveAcceso.
type SriAuthorizationResponse struct {
	ClaveAcceso        string `json:"claveAcceso"`
	EstadoAutorizacion string `json:"estadoAutorizacion"`
	Ambiente           string `json:"ambiente"`
	// FechaAutorizacion is re-serialized by the signer's SOAP client (an
	// xs:dateTime becomes a JS Date, so it may arrive as UTC "…Z"). The SRI's
	// original text is inside ComprobanteCrudo.
	FechaAutorizacion string `json:"fechaAutorizacion"`
	// NumeroAutorizacion: the library names this field rucEmisor, but it holds
	// autorizacion.numeroAutorizacion.
	NumeroAutorizacion LenientString `json:"rucEmisor"`
	// Comprobante is the SRI's comprobante string when it arrives as escaped
	// text; when the SRI wraps it in CDATA with an XML declaration, the signer's
	// SOAP client parses it into an object and this is empty. Unused: the
	// authorized XML wraps our stored signed XML instead.
	Comprobante LenientString `json:"comprobante"`
	// ComprobanteCrudo is the whole <autorizacion> element re-serialized by
	// xmldom, with the comprobante parsed into child nodes (not byte-exact).
	ComprobanteCrudo LenientString `json:"comprobanteCrudo"`
	// Mensajes is null or an array of {identificador, mensaje,
	// informacionAdicional, tipo}; kept raw so an unexpected shape never fails
	// the decoding of an authorization.
	Mensajes json.RawMessage `json:"mensajes"`
}

// LenientString decodes a JSON string and leaves anything else (object, number,
// null) empty instead of failing, so an unexpected shape in an optional field
// never fails the decoding of a whole SRI authorization.
type LenientString string

func (s *LenientString) UnmarshalJSON(data []byte) error {
	var v string
	if json.Unmarshal(data, &v) == nil {
		*s = LenientString(v)
	} else {
		*s = ""
	}
	return nil
}

// SignerMessage is one <mensaje> of an SRI answer as the signer relays it.
type SignerMessage struct {
	Identifier     string `json:"identificador"`
	Message        string `json:"mensaje"`
	AdditionalInfo string `json:"informacionAdicional"`
	Type           string `json:"tipo"`
}

// SignerError is a non-200 answer of the sri-xml-signer service. Message is its
// text (for an SRI verdict, every mensaje as "[SRI-tipo] mensaje (ID nn) -
// info", one per line); Code is the signer's own cause for a signing failure
// (e.g. "P12_PASSWORD"), empty from older signers; Messages are the SRI's
// mensajes when the signer relays them structured (empty from older signers,
// which only put the first one in Message).
type SignerError struct {
	Status   int
	Code     string
	Message  string
	Messages []SignerMessage
}

func (e *SignerError) Error() string { return e.Message }

// decodeSignerError reads a non-200 answer. A body that does not decode still
// yields a SignerError carrying the HTTP status.
func decodeSignerError(resp *http.Response) error {
	var body struct {
		Message string `json:"message"`
		Code    string `json:"code"`
		Data    struct {
			Mensajes []SignerMessage `json:"mensajes"`
		} `json:"data"`
	}
	raw, _ := io.ReadAll(resp.Body)
	if err := json.Unmarshal(raw, &body); err != nil {
		// data may be a string (older 400 answers): retry without it.
		var plain struct {
			Message string `json:"message"`
			Code    string `json:"code"`
		}
		_ = json.Unmarshal(raw, &plain)
		body.Message, body.Code = plain.Message, plain.Code
	}
	if body.Message == "" {
		body.Message = fmt.Sprintf("sri-xml-signer answered HTTP %d", resp.StatusCode)
	}
	return &SignerError{Status: resp.StatusCode, Code: body.Code, Message: body.Message, Messages: body.Data.Mensajes}
}

func NewSriSignerClient() *SriSignerClient {
	url := config.Get().SRISignerServiceURL
	return &SriSignerClient{
		httpClient: &http.Client{Timeout: 30 * time.Second},
		baseURL:    url,
	}
}

func (ssc *SriSignerClient) Post(endpoint string, payload any) (*http.Response, error) {
	url := fmt.Sprintf("%s/%s", ssc.baseURL, endpoint)

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	return ssc.httpClient.Do(req)
}

func (ssc *SriSignerClient) SignXML(p12Buffer []byte, password string, xmlBuffer []byte) (*SriSignResponse, error) {
	payload := SriSignRequest{
		P12Buffer: p12Buffer,
		Password:  password,
		XMLBuffer: xmlBuffer,
	}
	var apiResp APIResponse[SriSignResponse]
	resp, err := ssc.Post("sign", payload)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, decodeSignerError(resp)
	}
	err = json.NewDecoder(resp.Body).Decode(&apiResp)
	if err != nil {
		return nil, err
	}

	return &apiResp.Data, nil
}

func (ssc *SriSignerClient) ValidateXMLWithSRI(xmlBuffer []byte, env string) (map[string]any, error) {
	payload := map[string]any{
		"xml": xmlBuffer,
	}
	var apiResp APIResponse[map[string]any]
	resp, err := ssc.Post(fmt.Sprintf("validate/%s", env), payload)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, decodeSignerError(resp)
	}

	err = json.NewDecoder(resp.Body).Decode(&apiResp)
	if err != nil {
		return nil, err
	}

	return apiResp.Data, nil
}

func (ssc *SriSignerClient) AuthorizeXMLWithSRI(accessCode string, env string) (*SriAuthorizationResponse, error) {
	payload := map[string]any{
		"accessKey": accessCode,
	}
	var apiResp APIResponse[SriAuthorizationResponse]
	resp, err := ssc.Post(fmt.Sprintf("authorization/%s", env), payload)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, decodeSignerError(resp)
	}

	err = json.NewDecoder(resp.Body).Decode(&apiResp)
	if err != nil {
		return nil, err
	}

	return &apiResp.Data, nil
}
