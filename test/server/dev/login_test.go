package dev_test_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/leixiaoxiao7/221b-go/internal/testkit"
)

func TestDevLogin_IssuesToken(t *testing.T) {
	t.Setenv("B221_DEV_LOGIN", "1")
	app := testkit.NewInProcApp(t)
	defer app.Close()

	body := `{"sub":"alice","tenant":"bank-hk-01","roles":["analyst","mlro"]}`
	resp := testkit.DoHTTP(t, app, http.MethodPost, "/dev/login", "", []byte(body))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	raw, _ := io.ReadAll(resp.Body)
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if out.AccessToken == "" || out.ExpiresIn != 3600 {
		t.Fatalf("response = %+v", out)
	}
	list := testkit.DoHTTP(t, app, http.MethodGet, "/v1/cases", out.AccessToken, nil)
	list.Body.Close()
	if list.StatusCode != http.StatusOK {
		t.Fatalf("list with dev token status = %d", list.StatusCode)
	}
}

func TestDevLogin_BadRole(t *testing.T) {
	t.Setenv("B221_DEV_LOGIN", "1")
	app := testkit.NewInProcApp(t)
	defer app.Close()

	body := `{"sub":"alice","tenant":"bank-hk-01","roles":["superuser"]}`
	resp := testkit.DoHTTP(t, app, http.MethodPost, "/dev/login", "", []byte(body))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	raw, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(raw), "unknown role") {
		t.Fatalf("body = %s", raw)
	}
}
