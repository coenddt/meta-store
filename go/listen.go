package metastore

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"
)

// Listener is a running control-plane HTTP server bound to loopback by default.
type Listener struct {
	server   *http.Server
	listener net.Listener
}

// Listen binds 127.0.0.1:<port>. Unlike a generic gateway, the control plane
// deliberately does not expose 0.0.0.0; external exposure belongs to deployment.
func Listen(server *Server, port int) (*Listener, error) {
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, err
	}
	httpServer := &http.Server{Handler: server.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = httpServer.Serve(listener) }()
	return &Listener{server: httpServer, listener: listener}, nil
}

// Addr returns the bound loopback address.
func (l *Listener) Addr() string { return l.listener.Addr().String() }

// Close shuts down the listener.
func (l *Listener) Close(ctx context.Context) error {
	return l.server.Shutdown(ctx)
}
