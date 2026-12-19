package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/savage-software-com/toolbox-help-go/helptest"
)

// session signs a member in to srv, as the end-to-end test does, and is
// the session.
func session(t *testing.T, srv *helptest.Server) string {
	t.Helper()

	client := srv.Client()
	email := "conformance@example.test"

	if _, err := client.RequestCode(t.Context(), email); err != nil {
		t.Fatal(err)
	}

	s, err := client.SignIn(t.Context(), email, srv.LastCode(email))
	if err != nil {
		t.Fatal(err)
	}

	return s.Session
}

// The scenario against helptest gives the result the other clients give
// against the same Help.
func TestTheScenario(t *testing.T) {
	srv := helptest.New()
	defer srv.Close()

	env := map[string]string{
		"HELP_API": srv.BaseURL(), "HELP_KEY": helptest.SecretKey, "HELP_SESSION": session(t, srv),
		"HELP_TITLE": "Conformance go: does the client follow the contract?",
	}

	var out bytes.Buffer
	if err := run(t.Context(), func(name string) string { return env[name] }, &out); err != nil {
		t.Fatal(err)
	}

	want := `{"client":"go","site":"Savage Software","solved":"8-can-i-pay-for-shop-subscriptions-with-paypal",` +
		`"accepted":true,"private":true,"mine":true,"hidden":"not_found","invalid":"Non è tutto giusto; vedi ogni campo.",` +
		`"bad_key":"bad_key"}` + "\n"
	if out.String() != want {
		t.Fatalf("got  %s want %s", out.String(), want)
	}

	if strings.Count(out.String(), "\n") != 1 {
		t.Fatal("not one line")
	}
}

// Without its environment, or with a session that ended, it fails.
func TestTheScenarioFails(t *testing.T) {
	srv := helptest.New()
	defer srv.Close()

	if err := run(t.Context(), func(string) string { return "" }, &bytes.Buffer{}); err == nil {
		t.Fatal("ran without its environment")
	}

	env := map[string]string{
		"HELP_API": srv.BaseURL(), "HELP_KEY": helptest.SecretKey, "HELP_SESSION": "ended",
		"HELP_TITLE": "Conformance go: does the client follow the contract?",
	}

	err := run(t.Context(), func(name string) string { return env[name] }, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "signed_out") {
		t.Fatalf("a session that ended: %v", err)
	}
}
