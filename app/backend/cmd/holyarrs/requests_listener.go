package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/logs"
)

// startRequestsListener opens the requests address when one is set. It gets
// the finished app, so the pages shown while HolyArrs starts, updates or
// cannot start (one of them can put old data back) never appear there. An
// address that cannot be opened is logged; the main address goes on.
func startRequestsListener(ctx context.Context, c config, app http.Handler) (stop func()) {
	if c.RequestsAddr == "" {
		return func() {}
	}
	ln, err := net.Listen("tcp", c.RequestsAddr)
	if err != nil {
		log.Printf("holyarrs: the requests address %s=%s cannot be opened, so it is off: %v", EnvRequestsAddr, c.RequestsAddr, err)
		return func() {}
	}
	srv := newServer(c.RequestsAddr, accounts.OnRequestsAddress(app))
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("holyarrs: the requests address stopped: %v", err)
		}
	}()
	context.AfterFunc(ctx, func() {
		sh, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sh)
	})
	logs.Alwaysf("holyarrs: requests address on %s%s", ln.Addr(), c.URLBase)
	return func() { _ = srv.Close() }
}
