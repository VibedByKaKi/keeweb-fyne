//go:build js

package main

import (
	"net/http"
	"time"
)

// In a browser the requests go through fetch, and a transport of our own would dial the network that a page does not
// have, so only the 30 seconds for the whole request apply.
func newServerClient() *http.Client { return &http.Client{Timeout: 30 * time.Second} }
