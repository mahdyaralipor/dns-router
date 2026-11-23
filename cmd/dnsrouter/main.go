// Command dnsrouter runs the local DNS router: a proxy that sends only
// rule-matched queries (by app or domain) to the custom DNS and everything
// else to the system's original DNS, plus a localhost web UI to manage rules.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"dnsrouter/internal/attrib"
	"dnsrouter/internal/config"
	"dnsrouter/internal/proxy"
	"dnsrouter/internal/sysdns"
	"dnsrouter/internal/web"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("dnsrouter: ")

	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	switch os.Args[1] {
	case "serve":
		serve(os.Args[2:])
	case "install":
		install(os.Args[2:])
	case "uninstall":
		uninstall()
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `dnsrouter — هدایت DNS فقط برای قواعدِ سفارشیِ تو

commands:
  serve       پروکسی DNS + رابط وب (بدون هیچ تغییری روی تنظیمات شبکه)
              -listen 127.0.0.1:53    آدرس پروکسی
              -ui     127.0.0.1:8377   آدرس رابط وب
              -config /etc/dnsrouter/config.json
  install     ذخیره DNS پیش‌فرض سیستم و هدایت resolv.conf به پروکسی (root، فقط با اجرای صریح)
  uninstall   بازگردانی تنظیمات DNS سیستم به حالت قبل (root)
`)
}

// cfgHolder lets the web UI update rules while the proxy reads them per-query.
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
	ui := fs.String("ui", "127.0.0.1:8377", "web UI listen address (localhost only)")
	cfgPath := fs.String("config", config.DefaultPath(), "config file path")
	fs.Parse(args)

	initial, err := config.Load(*cfgPath)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Fatalf("config: %v", err)
		}
		initial = &config.Config{}
		log.Printf("no config yet at %s — starting empty", *cfgPath)
	}
	holder := &cfgHolder{c: initial}

	// Web UI: edits config on disk, then hot-swaps it into the proxy.
	ws := &web.Server{
		ConfigPath: *cfgPath,
		OnSaved:    holder.set,
	}

	r := attrib.New()
	ps := &proxy.Server{
		CfgFn:       holder.get,
		ResolveProc: r.ProcessName,
	}

	errc := make(chan error, 2)
	go func() { errc <- ws.Listen(*ui) }()
	go func() { errc <- ps.ListenAndServe(*listen) }()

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

func install(args []string) {
	fs := flag.NewFlagSet("install", flag.ExitOnError)
	cfgPath := fs.String("config", config.DefaultPath(), "config file path")
	proxyAddr := fs.String("proxy", "127.0.0.1", "proxy address to put in resolv.conf")
	root := fs.String("root", "/", "filesystem root (dry-run: pass a temp dir)")
	dry := fs.Bool("dry-run", false, "show what would change, touch nothing")
	fs.Parse(args)

	// Already applied? Keep the captured defaults — re-capturing now would
	// read our own 127.0.0.1 back and poison the default path (routing loop).
	if sysdns.IsApplied(*root) {
		log.Printf("already installed — leaving captured upstreams untouched")
		return
	}

	ups, err := sysdns.CaptureUpstreams(*root)
	if err != nil {
		log.Fatalf("capture upstreams: %v", err)
	}
	log.Printf("captured default upstreams: %v", ups)

	if *dry {
		log.Printf("dry-run: would point %s/etc/resolv.conf at %s", *root, *proxyAddr)
		return
	}

	// Save defaults into config so unmatched traffic keeps the original DNS.
	c, err := config.Load(*cfgPath)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Fatalf("config: %v", err)
		}
		c = &config.Config{}
	}
	c.DefaultUpstreams = ups
	if err := c.Save(*cfgPath); err != nil {
		log.Fatalf("save config: %v", err)
	}

	if err := sysdns.Apply(*root, *proxyAddr); err != nil {
		log.Fatalf("apply: %v", err)
	}
	log.Printf("applied. run `dnsrouter serve` (root) now, and `dnsrouter uninstall` to revert.")
}

func uninstall() {
	if err := sysdns.Restore("/"); err != nil {
		log.Fatalf("restore: %v", err)
	}
	log.Printf("system resolver restored to original state")
}
