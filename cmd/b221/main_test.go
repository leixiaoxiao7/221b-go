package main

import (
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/authn"
	"github.com/leixiaoxiao7/221b-go/internal/conf"
	pkgauth "github.com/leixiaoxiao7/221b-go/internal/authn"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"

	"google.golang.org/protobuf/types/known/durationpb"
)

func TestHealthz(t *testing.T) {
	bc := &conf.Bootstrap{
		Server: &conf.Server{
			Http: &conf.Server_HTTP{
				Addr:    "127.0.0.1:0",
				Timeout: durationpb.New(10 * time.Second),
			},
			Grpc: &conf.Server_GRPC{
				Addr:    "127.0.0.1:0",
				Timeout: durationpb.New(10 * time.Second),
			},
		},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	gs, hs := newServers(logger, bc)
	// Endpoint binds the listener. App.Endpoint reads instance without a lock,
	// so the test takes the address here and then starts the same servers.
	ep, err := hs.Endpoint()
	if err != nil {
		t.Fatalf("Endpoint() error = %v", err)
	}
	app := newApp(logger, gs, hs)

	errCh := make(chan error, 1)
	go func() {
		errCh <- app.Run()
	}()

	url := ep.String() + "/healthz"
	deadline := time.Now().Add(5 * time.Second)
	var resp *http.Response
	for {
		resp, err = http.Get(url)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("GET %s: %v", url, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /healthz status = %d, want 200", resp.StatusCode)
	}
	if !strings.HasPrefix(ep.String(), "http://") {
		t.Fatalf("endpoint = %q, want http scheme", ep.String())
	}

	if err := app.Stop(); err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("app did not stop")
	}
}

func TestPhase0TokenAcceptedByServerParser(t *testing.T) {
	const secret = "dev-only-change-me"
	raw, err := pkgauth.NewJWTParser(secret).SignJWT(&principal.Principal{
		Sub: "alice", TenantID: "bank-hk-01", Roles: []string{"analyst"},
	}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	p, err := authn.Parse(nil, "Bearer "+raw, secret, "b221-api")
	if err != nil {
		t.Fatal(err)
	}
	if p.Sub != "alice" || p.EffectiveTenant() != "bank-hk-01" || !p.Has("analyst") {
		t.Fatalf("principal = %+v", p)
	}
}
