package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"sync"
	"time"

	"tailscale.com/tsnet"
)

type Server struct {
	hostname string
	port     string
	upstream string
	authKey  string

	tsSrv   *tsnet.Server
	tsLn    net.Listener
	localLn net.Listener
	wg      sync.WaitGroup
	cancel  context.CancelFunc
}

func NewServer(hostname, port, upstream, authKey string) *Server {
	return &Server{
		hostname: hostname,
		port:     port,
		upstream: upstream,
		authKey:  authKey,
	}
}

func (s *Server) Start(ctx context.Context) error {
	ctx, s.cancel = context.WithCancel(ctx)
	tsSrv, err := GetTailScaleServer(s.hostname, s.authKey)
	if err != nil {
		return err
	}
	s.tsSrv = tsSrv
	tsLn, err := s.tsSrv.Listen("tcp", ":"+s.port)
	if err != nil {
		return err
	}
	s.tsLn = tsLn

	localLn, err := net.Listen("tcp", "0.0.0.0:"+s.port)
	if err != nil {
		_ = s.tsLn.Close()
		return err
	}
	s.localLn = localLn

	slog.Info("Proxy listening on Tailscale network", "port", s.port, "upstream", s.upstream)
	slog.Info("Proxy listening on local network", "address", "0.0.0.0:"+s.port, "upstream", s.upstream)

	go s.acceptConnections(ctx, s.tsLn, "Tailscale")
	go s.acceptConnections(ctx, s.localLn, "local")

	return nil
}

func (s *Server) Shutdown(timeout time.Duration) {
	slog.Info("Received shutdown signal, closing connections")
	if s.cancel != nil {
		s.cancel()
	}

	if s.tsLn != nil {
		_ = s.tsLn.Close()
	}
	if s.localLn != nil {
		_ = s.localLn.Close()
	}

	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		slog.Info("All connections closed gracefully")
	case <-time.After(timeout):
		slog.Warn("Shutdown timeout, forcing exit")
	}

	if s.tsSrv != nil {
		_ = s.tsSrv.Close()
	}

	slog.Info("Shutting down")
}

func (s *Server) acceptConnections(ctx context.Context, ln net.Listener, source string) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return
			default:
				slog.Error("Accept error", "network", source, "error", err)
				continue
			}
		}

		s.wg.Go(func() {
			defer s.wg.Done()
			s.handleConnection(ctx, conn)
		})
	}
}

func (s *Server) handleConnection(ctx context.Context, client net.Conn) {
	defer func(client net.Conn) {
		_ = client.Close()
	}(client)

	upstream, outerError := net.Dial("tcp", s.upstream)
	if outerError != nil {
		slog.Error("Failed to connect to upstream", "upstream", s.upstream, "error", outerError)
		return
	}
	defer func(upstream net.Conn) {
		_ = upstream.Close()
	}(upstream)

	done := make(chan error, 2)

	go func() {
		var err error
		_, err = io.Copy(upstream, client)
		done <- err
	}()

	go func() {
		var err error
		_, err = io.Copy(client, upstream)
		done <- err
	}()

	select {
	case <-ctx.Done():
	case <-done:
	}
}
