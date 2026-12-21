//go:build !js

package main

import (
	"net"
	"net/http"
	"time"
)

// newServerClient gives a server 10 seconds to connect and to start answering. A long transfer may take 30 seconds.
func newServerClient() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DialContext = (&net.Dialer{Timeout: serverWait}).DialContext
	tr.TLSHandshakeTimeout = serverWait
	tr.ResponseHeaderTimeout = serverWait
	return &http.Client{Timeout: 30 * time.Second, Transport: tr}
}
