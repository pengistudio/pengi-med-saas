package google_calendar

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var testKey = []byte("test-secret-key-for-oauth-state-signing")

func TestState_RoundTrip(t *testing.T) {
	now := time.Now()
	state, err := SignState(testKey, 7, 70, 700, now)
	if err != nil {
		t.Fatal(err)
	}
	st, err := VerifyState(testKey, state, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if st.TenantID != 7 || st.EnvironmentID != 70 || st.UserID != 700 {
		t.Errorf("state = %+v", st)
	}
}

// The old state was the tenant slug in clear: it, or any edited state, must
// fail now.
func TestState_RejectsForgedOrTampered(t *testing.T) {
	now := time.Now()
	state, _ := SignState(testKey, 7, 70, 700, now)
	other, _ := SignState(testKey, 8, 80, 800, now)
	body, _, _ := strings.Cut(state, ".")
	_, otherSig, _ := strings.Cut(other, ".")

	for name, s := range map[string]string{
		"slug":          "clinica-norte",
		"empty":         "",
		"swapped sig":   body + "." + otherSig,
		"truncated sig": state[:len(state)-2],
	} {
		if _, err := VerifyState(testKey, s, now); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := VerifyState([]byte("another-key"), state, now); !errors.Is(err, ErrStateSignature) {
		t.Errorf("other key: err = %v, want signature error", err)
	}
	if _, err := VerifyState(nil, state, now); err == nil {
		t.Error("empty key accepted")
	}
}

func TestState_Expires(t *testing.T) {
	now := time.Now()
	state, _ := SignState(testKey, 7, 70, 700, now)
	if _, err := VerifyState(testKey, state, now.Add(StateTTL+time.Second)); !errors.Is(err, ErrStateExpired) {
		t.Errorf("err = %v, want expired", err)
	}
}
