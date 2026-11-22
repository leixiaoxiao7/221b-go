package testkit

import (
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	v1 "github.com/leixiaoxiao7/221b-go/api/b221/v1"
	"github.com/leixiaoxiao7/221b-go/internal/biz/adler"
	"github.com/leixiaoxiao7/221b-go/internal/biz/casefeed"
	"github.com/leixiaoxiao7/221b-go/internal/biz/observation"
	"github.com/leixiaoxiao7/221b-go/internal/biz/radix"
	"github.com/leixiaoxiao7/221b-go/internal/conf"
	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/leixiaoxiao7/221b-go/internal/testkit/memory"
	"github.com/leixiaoxiao7/221b-go/internal/server"
	"github.com/leixiaoxiao7/221b-go/internal/service"

	"github.com/go-kratos/kratos/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/durationpb"
)

// App is an in-process HTTP and gRPC server on port 0.
type App struct {
	HTTP   string
	GRPC   string
	Client v1.InvestigationClient
	Conn   *grpc.ClientConn
	stop   func() error
}

// Close stops the process.
func (a *App) Close() {
	if a.Conn != nil {
		_ = a.Conn.Close()
	}
	if a.stop != nil {
		_ = a.stop()
	}
}

// NewInProcApp listens on 127.0.0.1:0 and uses TestSecret.
func NewInProcApp(t *testing.T) *App {
	t.Helper()
	sc := LoadScenario(t)
	clock := FixedClock(sc.Now.UTC())
	ids := NewSeqIDGen()
	st := memory.NewStore()
	obs := observation.New(st, st, st, st, clock)
	fx := data.LoadRadixFixture()
	rad := radix.New(fx, st, st, st, clock, ids)
	adl := adler.New(st, st, st, st.Alerts(), st, obs, clock, ids)
	verifier := casefeed.NewAuditVerifier(st)
	// Wire the event store so WatchCase replays history and heartbeats,
	// matching the production wiring in cmd/b221/wire_gen.go.
	svc := service.NewInvestigationService(adl, obs, rad, verifier).WithEvents(st)
	bc := &conf.Server{
		Http: &conf.Server_HTTP{Addr: "127.0.0.1:0", Timeout: durationpb.New(10 * time.Second)},
		Grpc: &conf.Server_GRPC{Addr: "127.0.0.1:0", Timeout: durationpb.New(10 * time.Second)},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	hs := server.NewHTTPServer(logger, bc, TestSecret, TestAudience, svc)
	gs := server.NewGRPCServer(logger, bc, TestSecret, TestAudience, svc)
	httpEp, err := hs.Endpoint()
	if err != nil {
		t.Fatal(err)
	}
	grpcEp, err := gs.Endpoint()
	if err != nil {
		t.Fatal(err)
	}
	app := kratos.New(kratos.Logger(logger), kratos.Server(gs, hs))
	errCh := make(chan error, 1)
	go func() { errCh <- app.Run() }()
	deadline := time.Now().Add(5 * time.Second)
	var resp *http.Response
	for {
		resp, err = http.Get(httpEp.String() + "/healthz")
		if err == nil {
			resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("healthz: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	conn, err := grpc.NewClient(grpcEp.Host, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	out := &App{
		HTTP:   httpEp.String(),
		GRPC:   grpcEp.Host,
		Client: v1.NewInvestigationClient(conn),
		Conn:   conn,
		stop:   app.Stop,
	}
	t.Cleanup(func() {
		out.Close()
		select {
		case <-errCh:
		case <-time.After(5 * time.Second):
		}
	})
	return out
}
