// Package grpcauth authenticates gRPC calls with bearer tokens. Every method
// requires a valid token unless it is listed as public.
package grpcauth

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/thanh-tan-mit/hi-golang-template/kit/apperr"
	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
)

const metadataAuthorization = "authorization"

// Config maps full method names ("/pkg.Service/Method") to rules.
type Config struct {
	Verifier      auth.TokenVerifier
	PublicMethods map[string]bool
	Policies      map[string][]auth.Policy
}

// NewUnaryInterceptor guards unary calls.
func NewUnaryInterceptor(cfg Config) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		ctx, err := authorize(ctx, cfg, info.FullMethod)
		if err != nil {
			return nil, err
		}
		return handler(ctx, req)
	}
}

// NewStreamInterceptor guards streaming calls at stream start.
func NewStreamInterceptor(cfg Config) grpc.StreamServerInterceptor {
	return func(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		ctx, err := authorize(stream.Context(), cfg, info.FullMethod)
		if err != nil {
			return err
		}
		return handler(srv, &authenticatedStream{ServerStream: stream, ctx: ctx})
	}
}

type authenticatedStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s *authenticatedStream) Context() context.Context { return s.ctx }

func authorize(ctx context.Context, cfg Config, method string) (context.Context, error) {
	if cfg.PublicMethods[method] {
		return ctx, nil
	}
	token, err := auth.ParseBearerHeader(metadata.ValueFromIncomingContext(ctx, metadataAuthorization))
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, auth.ErrUnauthenticated.Message)
	}
	principal, err := cfg.Verifier.VerifyToken(ctx, token)
	if apperr.IsKind(err, apperr.KindUnavailable) {
		return nil, status.Error(codes.Unavailable, auth.ErrUnavailable.Message)
	}
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, auth.ErrUnauthenticated.Message)
	}
	if _, err := principal.CallerID(); err != nil {
		return nil, status.Error(codes.Unauthenticated, auth.ErrUnauthenticated.Message)
	}
	ctx = auth.WithPrincipal(ctx, principal)
	if err := auth.Authorize(ctx, cfg.Policies[method]...); err != nil {
		return nil, status.Error(codes.PermissionDenied, auth.ErrForbidden.Message)
	}
	return ctx, nil
}
