package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

// serverWait is how long a server gets to connect, to finish the TLS handshake and to start answering.
const serverWait = 10 * time.Second

var (
	errNotFound    = errors.New("file not found")
	errRevConflict = errors.New("the file changed on the server")
)

// WebDAV is a file on a WebDAV server, opened the way the WebDAV storage of KeeWeb does.
type WebDAV struct {
	URL      string
	User     string
	Password string
}

func (w WebDAV) request(method, target string, body []byte, header map[string]string) (*http.Response, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, target, rd)
	if err != nil {
		return nil, err
	}
	if w.User != "" {
		req.SetBasicAuth(w.User, w.Password)
	}
	if method == http.MethodGet || method == http.MethodHead {
		req.Header.Set("Cache-Control", "no-cache")
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	// A server that does not connect or answer within 10 seconds fails then. A long transfer may take the 30 seconds.
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DialContext = (&net.Dialer{Timeout: serverWait}).DialContext
	tr.TLSHandshakeTimeout = serverWait
	tr.ResponseHeaderTimeout = serverWait
	client := &http.Client{Timeout: 30 * time.Second, Transport: tr}
	res, err := client.Do(req)
	if err != nil && strings.Contains(err.Error(), "Failed to fetch") {
		// The browser reports every blocked or failed request this way.
		return nil, fmt.Errorf("the server did not answer, or it does not allow this site to use it. A server used from a browser has to send the CORS headers Access-Control-Allow-Origin, Access-Control-Allow-Methods (GET, HEAD, PUT, DELETE, MOVE, OPTIONS) and Access-Control-Allow-Headers (Authorization, Destination, Overwrite, Cache-Control, Content-Type). The desktop and Android apps do not need them (%w)", err)
	}
	return res, err
}

func statusError(res *http.Response) error {
	switch {
	case res.StatusCode == http.StatusNotFound:
		return errNotFound
	case res.StatusCode == http.StatusPreconditionFailed:
		return errRevConflict
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return fmt.Errorf("the server refused the user or the password (HTTP %d)", res.StatusCode)
	case res.StatusCode >= 200 && res.StatusCode < 300:
		return nil
	}
	return fmt.Errorf("HTTP status %d", res.StatusCode)
}

// revOf is the revision of a file. KeeWeb uses Last-Modified, which only has a resolution of one second,
// so the ETag is added to catch two saves within the same second.
func revOf(res *http.Response) string {
	return res.Header.Get("Last-Modified") + "|" + res.Header.Get("ETag")
}

// Stat returns the current revision of the file.
func (w WebDAV) Stat() (string, error) {
	res, err := w.request(http.MethodHead, w.URL, nil, nil)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if err := statusError(res); err != nil {
		return "", err
	}
	return revOf(res), nil
}

// Load downloads the file and returns its revision.
func (w WebDAV) Load() ([]byte, string, error) {
	res, err := w.request(http.MethodGet, w.URL, nil, nil)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	if err := statusError(res); err != nil {
		return nil, "", err
	}
	data, err := io.ReadAll(res.Body)
	return data, revOf(res), err
}

// Save uploads the file when its revision is still rev. An empty rev means that the file must not exist yet.
// Like KeeWeb, it uploads to a temporary name and moves that over the file, so a failed upload cannot damage it.
func (w WebDAV) Save(data []byte, rev string) (string, error) {
	cur, err := w.Stat()
	switch {
	case errors.Is(err, errNotFound):
		if rev != "" {
			return "", errRevConflict
		}
		res, err := w.request(http.MethodPut, w.URL, data, nil)
		if err != nil {
			return "", err
		}
		res.Body.Close()
		if err := statusError(res); err != nil {
			return "", err
		}
		return w.Stat()
	case err != nil:
		return "", err
	case cur != rev:
		return "", errRevConflict
	}
	u, err := url.Parse(w.URL)
	if err != nil {
		return "", err
	}
	tmp := *u
	tmp.Path = path.Join(path.Dir(u.Path), "."+path.Base(u.Path)+"."+fmt.Sprint(time.Now().UnixNano()))
	tmpWeb := WebDAV{URL: tmp.String(), User: w.User, Password: w.Password}
	res, err := tmpWeb.request(http.MethodPut, tmpWeb.URL, data, nil)
	if err != nil {
		return "", err
	}
	res.Body.Close()
	if err := statusError(res); err != nil {
		return "", err
	}
	cleanup := func() {
		if r, err := tmpWeb.request(http.MethodDelete, tmpWeb.URL, nil, nil); err == nil {
			r.Body.Close()
		}
	}
	// Check again right before the move, since the upload takes time.
	if cur, err := w.Stat(); err != nil || cur != rev {
		cleanup()
		if err == nil {
			err = errRevConflict
		}
		return "", err
	}
	res, err = w.request("MOVE", tmp.String(), nil, map[string]string{"Destination": u.String(), "Overwrite": "T"})
	if err != nil {
		cleanup()
		return "", err
	}
	res.Body.Close()
	if err := statusError(res); err != nil {
		cleanup()
		return "", err
	}
	return w.Stat()
}

// nameOf is the file name in the address, without the extension.
func (w WebDAV) nameOf() string {
	u, err := url.Parse(w.URL)
	if err != nil {
		return "WebDAV"
	}
	base := path.Base(u.Path)
	if base == "." || base == "/" || base == "" {
		return u.Host
	}
	return strings.TrimSuffix(base, path.Ext(base))
}
