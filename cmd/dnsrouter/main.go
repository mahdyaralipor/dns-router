// Command dnsrouter runs the local DNS router: a proxy that sends only
// rule-matched queries (by app or domain) to the custom DNS and everything
// else to the system's original DNS, plus a localhost control API for the
// native desktop panel.
package main

import (
	"fmt"
	"log"
	"os"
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
	fmt.Fprint(os.Stderr, `dnsrouter — هدایت DNS فقط برای مسیرهای سفارشیِ تو

commands:
  serve       پروکسی DNS + رابط وب (بدون هیچ تغییری روی تنظیمات شبکه)
              -listen 127.0.0.1:53    آدرس پروکسی
              -ui     127.0.0.1:8377   آدرس رابط وب
              -config /etc/dnsrouter/config.json
  install     ذخیره DNS پیش‌فرض سیستم و هدایت resolv.conf به پروکسی (root، فقط با اجرای صریح)
  uninstall   بازگردانی تنظیمات DNS سیستم به حالت قبل (root)
`)
}
