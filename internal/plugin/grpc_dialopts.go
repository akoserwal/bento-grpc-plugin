package plugin

import (
	"context"
	"crypto/tls"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
)

type authConfig struct {
	bearerToken string
	headers     map[string]string
}

type keepaliveConfig struct {
	time                time.Duration
	timeout             time.Duration
	permitWithoutStream bool
}

type clientOpts struct {
	authority           string
	userAgent           string
	loadBalancingPolicy string
	maxSendMsgBytes     int
	maxRecvMsgBytes     int
	keepalive           keepaliveConfig
	auth                authConfig
}

func buildDialOptions(_ context.Context, useTLS bool, cfg clientOpts) ([]grpc.DialOption, error) {
	var opts []grpc.DialOption

	// TLS or insecure
	if useTLS {
		// Use default system roots; for advanced CA/mTLS provide a custom config downstream.
		tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
		opts = append(opts, grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg)))
	} else {
		opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	}

	if cfg.authority != "" {
		opts = append(opts, grpc.WithAuthority(cfg.authority))
	}
	if cfg.userAgent != "" {
		opts = append(opts, grpc.WithUserAgent(cfg.userAgent))
	}
	if cfg.loadBalancingPolicy != "" {
		opts = append(opts, grpc.WithDefaultServiceConfig(fmt.Sprintf(`{"loadBalancingPolicy":"%s"}`, cfg.loadBalancingPolicy)))
	}
	if cfg.keepalive.time > 0 || cfg.keepalive.timeout > 0 || cfg.keepalive.permitWithoutStream {
		opts = append(opts, grpc.WithKeepaliveParams(keepalive.ClientParameters{
			Time:                cfg.keepalive.time,
			Timeout:             cfg.keepalive.timeout,
			PermitWithoutStream: cfg.keepalive.permitWithoutStream,
		}))
	}
	var callOpts []grpc.CallOption
	if cfg.maxSendMsgBytes > 0 {
		callOpts = append(callOpts, grpc.MaxCallSendMsgSize(cfg.maxSendMsgBytes))
	}
	if cfg.maxRecvMsgBytes > 0 {
		callOpts = append(callOpts, grpc.MaxCallRecvMsgSize(cfg.maxRecvMsgBytes))
	}
	if len(callOpts) > 0 {
		opts = append(opts, grpc.WithDefaultCallOptions(callOpts...))
	}

	if cfg.auth.bearerToken != "" || len(cfg.auth.headers) > 0 {
		opts = append(opts, grpc.WithPerRPCCredentials(headerCreds{
			token:      cfg.auth.bearerToken,
			headers:    cfg.auth.headers,
			secureOnly: true,
		}))
	}

	return opts, nil
}

type headerCreds struct {
	token      string
	headers    map[string]string
	secureOnly bool
}

func (h headerCreds) GetRequestMetadata(_ context.Context, _ ...string) (map[string]string, error) {
	md := map[string]string{}
	if h.token != "" {
		md["authorization"] = "Bearer " + h.token
	}
	for k, v := range h.headers {
		md[k] = v
	}
	return md, nil
}

func (h headerCreds) RequireTransportSecurity() bool { return h.secureOnly }
