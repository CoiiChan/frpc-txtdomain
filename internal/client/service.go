package client

import (
	"context"
	"time"

	"github.com/fatedier/frp/client"
	"github.com/fatedier/frp/pkg/config/source"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/fatedier/frp/pkg/policy/security"
	"github.com/fatedier/frp/pkg/util/log"
)

// ServiceOptions mirrors client.ServiceOptions but adds TXT-domain support.
type ServiceOptions struct {
	Common                 *v1.ClientCommonConfig
	ConfigSourceAggregator *source.Aggregator
	UnsafeFeatures         *security.UnsafeFeatures
	ConfigFilePath         string

	// TxtDomain enables the TXT-record endpoint override.
	TxtDomain Options
}

// Service wraps a frp client.Service and forces a reconnect when the TXT
// endpoint changes.
type Service struct {
	inner *client.Service

	// connector is the most recently created reconnectable connector. When the
	// endpoint changes we abort it, which drops the control connection and lets
	// frpc's built-in reconnect loop dial the new endpoint.
	connMu    chan struct{}
	connector *reconnectableConnector
}

// NewService creates the wrapped service. The TXT-domain connector is injected
// into the underlying frp service so every dial uses the freshly resolved
// endpoint.
func NewService(opts ServiceOptions) (*Service, error) {
	if opts.Common == nil {
		return nil, &configError{"client common config is nil"}
	}

	svc := &Service{connMu: make(chan struct{}, 1)}

	onChange := func() {
		svc.abortCurrent()
	}

	base := ConnectorCreator(opts.Common, opts.TxtDomain, onChange)

	creator := func(ctx context.Context, cfg *v1.ClientCommonConfig) client.Connector {
		inner := base(ctx, cfg)
		rc := newReconnectableConnector(inner)
		svc.setCurrent(rc)
		return rc
	}

	inner, err := client.NewService(client.ServiceOptions{
		Common:                 opts.Common,
		ConfigSourceAggregator: opts.ConfigSourceAggregator,
		UnsafeFeatures:         opts.UnsafeFeatures,
		ConfigFilePath:         opts.ConfigFilePath,
		ConnectorCreator:       creator,
	})
	if err != nil {
		return nil, err
	}
	svc.inner = inner
	return svc, nil
}

func (s *Service) setCurrent(rc *reconnectableConnector) {
	select {
	case s.connMu <- struct{}{}:
	default:
	}
	s.connector = rc
	<-s.connMu
}

func (s *Service) abortCurrent() {
	select {
	case s.connMu <- struct{}{}:
	default:
	}
	rc := s.connector
	<-s.connMu
	if rc != nil {
		log.Infof("[txtdomain] aborting current connections to force reconnect")
		rc.Abort()
	}
}

// Run starts the inner service. It blocks until the service stops.
func (s *Service) Run(ctx context.Context) error {
	return s.inner.Run(ctx)
}

// GracefulClose stops the inner service.
func (s *Service) GracefulClose(d time.Duration) {
	s.inner.GracefulClose(d)
}

// StatusExporter exposes the inner status exporter (used by the admin API).
func (s *Service) StatusExporter() client.StatusExporter {
	return s.inner.StatusExporter()
}

type configError struct{ msg string }

func (e *configError) Error() string { return e.msg }
