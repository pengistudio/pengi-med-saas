package google_calendar

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"pengi-med-saas/core/config"
	"strings"
	"time"
)

const (
	authURL     = "https://accounts.google.com/o/oauth2/v2/auth"
	tokenURL    = "https://oauth2.googleapis.com/token"
	calendarAPI = "https://www.googleapis.com/calendar/v3"
	scope       = "https://www.googleapis.com/auth/calendar.events"
)

type CalendarService struct {
	clientID     string
	clientSecret string
	redirectURL  string
}

func NewCalendarService() *CalendarService {
	cfg := config.Get()
	return &CalendarService{
		clientID:     cfg.GoogleClientID,
		clientSecret: cfg.GoogleClientSecret,
		redirectURL:  cfg.GoogleRedirectURL,
	}
}

func (s *CalendarService) IsConfigured() bool {
	return s.clientID != "" && s.clientSecret != "" && s.redirectURL != ""
}

func (s *CalendarService) GetAuthURL(state string) string {
	params := url.Values{}
	params.Set("client_id", s.clientID)
	params.Set("redirect_uri", s.redirectURL)
	params.Set("response_type", "code")
	params.Set("scope", scope)
	params.Set("access_type", "offline")
	params.Set("prompt", "consent")
	params.Set("state", state)
	return authURL + "?" + params.Encode()
}

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	TokenType    string `json:"token_type"`
	Error        string `json:"error"`
}

func (s *CalendarService) ExchangeCode(code string) (*TokenResponse, error) {
	return s.requestToken(url.Values{
		"code":          {code},
		"client_id":     {s.clientID},
		"client_secret": {s.clientSecret},
		"redirect_uri":  {s.redirectURL},
		"grant_type":    {"authorization_code"},
	})
}

func (s *CalendarService) RefreshAccessToken(refreshToken string) (*TokenResponse, error) {
	return s.requestToken(url.Values{
		"refresh_token": {refreshToken},
		"client_id":     {s.clientID},
		"client_secret": {s.clientSecret},
		"grant_type":    {"refresh_token"},
	})
}

func (s *CalendarService) requestToken(params url.Values) (*TokenResponse, error) {
	resp, err := http.PostForm(tokenURL, params)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var token TokenResponse
	if err := json.Unmarshal(body, &token); err != nil {
		return nil, err
	}
	if token.Error != "" {
		return nil, fmt.Errorf("google token error: %s", token.Error)
	}
	return &token, nil
}

type EventDateTime struct {
	DateTime string `json:"dateTime"`
	TimeZone string `json:"timeZone"`
}

type CalendarEvent struct {
	Summary     string        `json:"summary"`
	Location    string        `json:"location,omitempty"`
	Description string        `json:"description,omitempty"`
	Start       EventDateTime `json:"start"`
	End         EventDateTime `json:"end"`
	ColorID     string        `json:"colorId,omitempty"`
}

type CalendarEventResponse struct {
	ID    string `json:"id"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func BuildEvent(title, location, notes, patientName, colorID string, date time.Time, startTime, endTime string) *CalendarEvent {
	tz := config.Get().TZ
	if tz == "" {
		tz = "UTC"
	}
	dateStr := date.Format("2006-01-02")
	description := ""
	if patientName != "" {
		description = "Paciente: " + patientName
	}
	if notes != "" {
		if description != "" {
			description += "\n"
		}
		description += "Notas: " + notes
	}
	return &CalendarEvent{
		Summary:     title,
		Location:    location,
		Description: description,
		Start:       EventDateTime{DateTime: dateStr + "T" + startTime + ":00", TimeZone: tz},
		End:         EventDateTime{DateTime: dateStr + "T" + endTime + ":00", TimeZone: tz},
		ColorID:     colorID,
	}
}

func (s *CalendarService) CreateEvent(accessToken, calendarID string, event *CalendarEvent) (string, error) {
	body, err := json.Marshal(event)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequest("POST", calendarAPI+"/calendars/"+url.PathEscape(calendarID)+"/events", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	var result CalendarEventResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", err
	}
	if result.Error != nil {
		return "", fmt.Errorf("google calendar API error: %s", result.Error.Message)
	}
	return result.ID, nil
}

func (s *CalendarService) UpdateEvent(accessToken, calendarID, eventID string, event *CalendarEvent) error {
	body, err := json.Marshal(event)
	if err != nil {
		return err
	}
	req, err := http.NewRequest("PUT", calendarAPI+"/calendars/"+url.PathEscape(calendarID)+"/events/"+eventID, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("google calendar update error (status %d): %s", resp.StatusCode, string(respBody))
	}
	return nil
}

func (s *CalendarService) DeleteEvent(accessToken, calendarID, eventID string) error {
	req, err := http.NewRequest("DELETE", calendarAPI+"/calendars/"+url.PathEscape(calendarID)+"/events/"+eventID, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 && resp.StatusCode != 404 {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("google calendar delete error (status %d): %s", resp.StatusCode, string(respBody))
	}
	return nil
}

// TokenExpiry returns the expiry time given ExpiresIn seconds from now.
func TokenExpiry(expiresIn int) time.Time {
	return time.Now().Add(time.Duration(expiresIn) * time.Second)
}

// IsExpired returns true if the token expires within the next 5 minutes.
func IsExpired(expiry *time.Time) bool {
	if expiry == nil {
		return true
	}
	return expiry.Before(time.Now().Add(5 * time.Minute))
}

// StateTTL is how long a Google OAuth state stays valid after auth-url.
const StateTTL = 10 * time.Minute

// stateDomain separates this HMAC from any other use of the same key.
const stateDomain = "google-oauth-state.v1|"

// OAuthState is what the OAuth state carries through Google and back: who
// asked to connect (the Environment = user + role in the clinic), for which
// tenant, until when.
type OAuthState struct {
	TenantID      uint   `json:"t"`
	EnvironmentID uint   `json:"e"`
	UserID        uint   `json:"u"`
	ExpiresAt     int64  `json:"x"`
	Nonce         string `json:"n"`
}

var (
	ErrStateMalformed = errors.New("google oauth state: malformed")
	ErrStateSignature = errors.New("google oauth state: bad signature")
	ErrStateExpired   = errors.New("google oauth state: expired")
)

// SignState builds the OAuth state: base64url(JSON) "." base64url(HMAC-SHA256).
// key is a server secret (AUTH_KEY); the state can't be forged or pointed at
// another tenant without it, and it expires after StateTTL.
func SignState(key []byte, tenantID, environmentID, userID uint, now time.Time) (string, error) {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	payload, err := json.Marshal(OAuthState{
		TenantID:      tenantID,
		EnvironmentID: environmentID,
		UserID:        userID,
		ExpiresAt:     now.Add(StateTTL).Unix(),
		Nonce:         base64.RawURLEncoding.EncodeToString(nonce),
	})
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(payload)
	return body + "." + base64.RawURLEncoding.EncodeToString(stateMAC(key, body)), nil
}

// VerifyState checks the signature and expiry of a state made by SignState.
func VerifyState(key []byte, state string, now time.Time) (OAuthState, error) {
	body, sig, ok := strings.Cut(state, ".")
	if !ok || body == "" || sig == "" {
		return OAuthState{}, ErrStateMalformed
	}
	gotMAC, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil {
		return OAuthState{}, ErrStateMalformed
	}
	if len(key) == 0 || !hmac.Equal(gotMAC, stateMAC(key, body)) {
		return OAuthState{}, ErrStateSignature
	}
	payload, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return OAuthState{}, ErrStateMalformed
	}
	var st OAuthState
	if err := json.Unmarshal(payload, &st); err != nil || st.TenantID == 0 || st.EnvironmentID == 0 {
		return OAuthState{}, ErrStateMalformed
	}
	if now.Unix() > st.ExpiresAt {
		return OAuthState{}, ErrStateExpired
	}
	return st, nil
}

func stateMAC(key []byte, body string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(stateDomain))
	mac.Write([]byte(body))
	return mac.Sum(nil)
}
