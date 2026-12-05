package grpcauth

import (
	"context"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
)

type verifier struct{}

func (verifier) VerifyToken(_ context.Context, token string) (auth.Principal, error) {
	if token == "admin" || token == "user" {
		return auth.Principal{Issuer: "test", Subject: token, Roles: []string{token}}, nil
	}
	return auth.Principal{}, auth.ErrUnauthenticated
}

func dial(t *testing.T, cfg Config) healthpb.HealthClient {
	t.Helper()
	listener := bufconn.Listen(1 << 16)
	server := grpc.NewServer(grpc.UnaryInterceptor(NewUnaryInterceptor(cfg)), grpc.StreamInterceptor(NewStreamInterceptor(cfg)))
	healthpb.RegisterHealthServer(server, health.NewServer())
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return healthpb.NewHealthClient(conn)
}

func TestMethodsRequireTokenAndPolicy(t *testing.T) {
	client := dial(t, Config{
		Verifier: verifier{},
		Policies: map[string][]auth.Policy{healthpb.Health_Check_FullMethodName: {auth.RequireAnyRole("admin")}},
	})

	for token, want := range map[string]codes.Code{
		"": codes.Unauthenticated, "forged": codes.Unauthenticated, "user": codes.PermissionDenied, "admin": codes.OK,
	} {
		ctx := context.Background()
		if token != "" {
			ctx = metadata.AppendToOutgoingContext(ctx, metadataAuthorization, "Bearer "+token)
		}
		_, err := client.Check(ctx, &healthpb.HealthCheckRequest{})
		if status.Code(err) != want {
			t.Errorf("token %q: %v, want %v", token, status.Code(err), want)
		}
	}

	stream, err := client.Watch(context.Background(), &healthpb.HealthCheckRequest{})
	if err == nil {
		_, err = stream.Recv()
	}
	if status.Code(err) != codes.Unauthenticated {
		t.Errorf("stream: %v", err)
	}
}
