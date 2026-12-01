package main

import (
	"flag"
	"log"
	"os"

	"dnsrouter/internal/config"
	"dnsrouter/internal/sysdns"
)

// setSystemDNS is the power switch's real effect: point the OS resolver at the
// proxy, or put the original back.
func setSystemDNS(enabled bool) error {
	if enabled {
		return sysdns.Apply("/", "127.0.0.1")
	}
	return sysdns.Restore("/")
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
