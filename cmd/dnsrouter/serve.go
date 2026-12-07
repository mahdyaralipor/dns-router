package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"dnsrouter/internal/attrib"
	"dnsrouter/internal/config"
	"dnsrouter/internal/dnsusage"
	"dnsrouter/internal/proxy"
	"dnsrouter/internal/sockets"
	"dnsrouter/internal/sysdns"
	"dnsrouter/internal/web"
)

// cfgHolder lets the control API update rules while the proxy reads them per-query.
type cfgHolder struct {
	mu sync.RWMutex
	c  *config.Config
}

func (h *cfgHolder) get() *config.Config {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.c
}

func (h *cfgHolder) set(c *config.Config) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.c = c
}

func serve(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	listen := fs.String("listen", "127.0.0.1:53", "DNS proxy listen address (needs root for :53)")
	ui := fs.String("ui", "127.0.0.1:8377", "control API listen address for the desktop panel (localhost only)")
	cfgPath := fs.String("config", config.DefaultPath(), "config file path")
	logPath := fs.String("log", "", "append service logs to this file")
	fs.Parse(args)

	if *logPath != "" {
		f, err := os.OpenFile(*logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			log.Printf("log file %s: %v", *logPath, err)
		} else {
			defer f.Close()
			log.SetOutput(io.MultiWriter(os.Stderr, f))
		}
	}

	initial, err := config.Load(*cfgPath)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Fatalf("config: %v", err)
		}
		initial = &config.Config{}
		log.Printf("no config yet at %s — starting empty", *cfgPath)
	}

	holder := &cfgHolder{c: initial}

	// The panel token sits next to the config, mode 0600, and is read per
	// request so it can be rotated without a restart. The panel URL is optional
	// and lives in the config, so any compatible service works.
	tokenPath := filepath.Join(filepath.Dir(*cfgPath), "dns-token")
	usageFn := func() (*dnsusage.Usage, error) {
		base := holder.get().UsageURL
		if base == "" {
			return nil, dnsusage.ErrNoEndpoint
		}
		b, err := os.ReadFile(tokenPath)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", dnsusage.ErrNoToken, err)
		}
		tok := strings.TrimSpace(string(b))
		if tok == "" {
			return nil, dnsusage.ErrNoToken
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return dnsusage.Fetch(ctx, base, tok)
	}

	r := attrib.New()
	ps := &proxy.Server{
		CfgFn:       holder.get,
		ResolveProc: r.ProcessName,
	}

	// Control API: edits config on disk, then hot-swaps it into the proxy.
	ws := &web.Server{
		ConfigPath:    *cfgPath,
		OnSaved:       holder.set,
		SetSystemDNS:  setSystemDNS,
		CloseAppConns: sockets.CloseApp,
		CloseDomainConns: func(domain string) (int, error) {
			var n int
			var firstErr error
			for _, app := range ps.RecentApps(domain) {
				closed, err := sockets.CloseApp(app)
				n += closed
				if err != nil && firstErr == nil {
					firstErr = err
				}
			}
			return n, firstErr
		},
		UsageFn: usageFn,
	}
	// The "since connection" counter starts now if the DNS is already on.
	if !initial.Paused && sysdns.IsApplied("/") {
		go ws.MarkConnected()
	}

	errc := make(chan error, 2)
	go func() { errc <- ws.Listen(*ui) }()
	go func() { errc <- ps.ListenAndServe(*listen) }()

	// Keep the OS resolver in sync with the persisted power state, but off the
	// startup path: on Windows each adapter costs a PowerShell call, and the
	// app window must not wait seconds for it.
	if sysdns.IsApplied("/") {
		go func() {
			if err := setSystemDNS(!initial.Paused); err != nil {
				log.Printf("sync system DNS: %v", err)
			}
		}()
	}

	log.Printf("proxy  : udp+tcp %s", *listen)
	log.Printf("ui     : http://%s", *ui)
	log.Printf("config : %s", *cfgPath)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	select {
	case s := <-sig:
		log.Printf("signal %v — shutting down", s)
		ps.Shutdown()
	case err := <-errc:
		log.Fatalf("server: %v", err)
	}
}
