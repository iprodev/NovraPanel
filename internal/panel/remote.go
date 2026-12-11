// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// LineScheme is the scheme of the line `novra-server panel` prints.
const LineScheme = "novra-api"

// ParseLine reads the line a server gives a panel: where its management
// API is, its token, and its certificate's pin.
func ParseLine(line string) (host, token, pin string, err error) {
	u, err := url.Parse(strings.TrimSpace(line))
	if err != nil || u.Scheme != LineScheme {
		return "", "", "", errors.New("this is not a line from `novra-server panel` (it starts with novra-api://)")
	}
	h, port, err := net.SplitHostPort(u.Host)
	if err != nil || h == "" {
		return "", "", "", errors.New("the line has no address with a port")
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return "", "", "", errors.New("the line's port is not a port")
	}
	q := u.Query()
	token, pin = q.Get("token"), strings.ToLower(q.Get("pin"))
	if len(token) < 16 {
		return "", "", "", errors.New("the line has no token")
	}
	if b, err := hex.DecodeString(pin); err != nil || len(b) != sha256.Size {
		return "", "", "", errors.New("the line has no pin, or one that is not a SHA-256")
	}
	return u.Host, token, pin, nil
}

// RemoteError is what a server's API answered when it said no.
type RemoteError struct {
	Status  int
	Message string
}

func (e *RemoteError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("the server answered %d", e.Status)
	}
	return e.Message
}

// Unreachable is a server that could not be asked.
type Unreachable struct{ Err error }

func (e *Unreachable) Error() string { return "the server could not be reached: " + e.Err.Error() }
func (e *Unreachable) Unwrap() error { return e.Err }

// remoteTimeout bounds a call to a server's API.
const remoteTimeout = 15 * time.Second

// Remote asks one server's management API, trusting the one certificate
// whose key has the server's pin.
type Remote struct {
	base, token string
	http        *http.Client
}

// NewRemote returns a client for sv's API.
func NewRemote(sv Server) *Remote {
	pin := sv.Pin
	return &Remote{
		base:  "https://" + sv.Host,
		token: sv.Token,
		http: &http.Client{Timeout: remoteTimeout, Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: true, // the pin is checked instead, below
				MinVersion:         tls.VersionTLS12,
				VerifyConnection: func(cs tls.ConnectionState) error {
					if len(cs.PeerCertificates) == 0 {
						return errors.New("the server shows no certificate")
					}
					sum := sha256.Sum256(cs.PeerCertificates[0].RawSubjectPublicKeyInfo)
					if hex.EncodeToString(sum[:]) != pin {
						return errors.New("the server's certificate is not the one its line names: another machine answers at its address, or its certificate was made anew")
					}
					return nil
				},
			},
			MaxIdleConnsPerHost: 4,
			IdleConnTimeout:     90 * time.Second,
		}},
	}
}

// Close lets the client's idle connections go.
func (r *Remote) Close() { r.http.CloseIdleConnections() }

// Do asks the server: method on path, with body as JSON if it is not nil,
// and returns what it answered, as JSON.
func (r *Remote) Do(ctx context.Context, method, path string, body any) (json.RawMessage, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, r.base+path, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+r.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := r.http.Do(req)
	if err != nil {
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return nil, &Unreachable{err}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, &Unreachable{err}
	}
	if resp.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		json.Unmarshal(data, &e)
		if resp.StatusCode == http.StatusUnauthorized {
			e.Error = "the server does not take the token the panel has: run `novra-server panel` on it and give the panel its new line"
		}
		return nil, &RemoteError{Status: resp.StatusCode, Message: e.Error}
	}
	if len(data) == 0 {
		return nil, nil
	}
	if !json.Valid(data) {
		return nil, &RemoteError{Status: http.StatusBadGateway, Message: "the server answered something that is not JSON"}
	}
	return data, nil
}
