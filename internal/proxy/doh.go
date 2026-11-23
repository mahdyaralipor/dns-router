package proxy

import (
	"encoding/base64"
	"io"
	"net/http"
	"time"

	"github.com/miekg/dns"
)

// dohExchange forwards a query over DNS-over-HTTPS (RFC 8484, GET with ?dns=).
func dohExchange(msg *dns.Msg, url string) *dns.Msg {
	b, err := msg.Pack()
	if err != nil {
		return nil
	}
	enc := base64.RawURLEncoding.EncodeToString(b)

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(url + "?dns=" + enc)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return nil
	}
	out := new(dns.Msg)
	if err := out.Unpack(body); err != nil {
		return nil
	}
	return out
}
