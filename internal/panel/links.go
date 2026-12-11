// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// linkScheme starts a Novra link: a profile, as JSON, deflated and in
// base64 without padding.
const linkScheme = "novra://"

// maxLink bounds what a link may hold, unpacked.
const maxLink = 64 << 10

// readLink returns the profile a link holds, as JSON.
func readLink(link string) (map[string]json.RawMessage, error) {
	link = strings.TrimSpace(link)
	if !strings.HasPrefix(strings.ToLower(link), linkScheme) {
		return nil, errors.New("not a novra:// link")
	}
	packed, err := base64.RawURLEncoding.DecodeString(link[len(linkScheme):])
	if err != nil {
		return nil, fmt.Errorf("a link that is not base64: %w", err)
	}
	r := flate.NewReader(bytes.NewReader(packed))
	defer r.Close()
	raw, err := io.ReadAll(io.LimitReader(r, maxLink+1))
	if err != nil || len(raw) > maxLink {
		return nil, errors.New("a link that does not unpack")
	}
	var p map[string]json.RawMessage
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	return p, nil
}

// writeLink makes a link of a profile.
func writeLink(p any) (string, error) {
	raw, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	w, _ := flate.NewWriter(&b, flate.BestCompression)
	w.Write(raw)
	w.Close()
	return linkScheme + base64.RawURLEncoding.EncodeToString(b.Bytes()), nil
}

// joinLinks makes one link of a customer's links on several servers: the
// ways of each, in order, under the customer's name and an ID that stays
// the same, so that an app given it again takes it as the same.
func joinLinks(id, name string, links []string) (string, error) {
	if len(links) == 0 {
		return "", errors.New("no server gave a link")
	}
	var chains []json.RawMessage
	schema := json.RawMessage("1")
	for i, l := range links {
		p, err := readLink(l)
		if err != nil {
			return "", fmt.Errorf("link %d: %w", i+1, err)
		}
		if s, ok := p["schema"]; ok {
			schema = s
		}
		var cs []json.RawMessage
		if err := json.Unmarshal(p["chains"], &cs); err != nil {
			return "", fmt.Errorf("link %d: its ways: %w", i+1, err)
		}
		chains = append(chains, cs...)
	}
	return writeLink(map[string]any{"schema": schema, "id": profileID(id), "name": name, "chains": chains})
}

// profileID is an ID a profile may have: small letters, digits, - and _.
func profileID(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	id := strings.Trim(b.String(), "-")
	if len(id) > 64 {
		id = strings.TrimRight(id[:64], "-")
	}
	if id == "" {
		id = "novra"
	}
	return id
}

// parseBytes reads an amount as servers take quotas: "50GB" in powers of
// 1000, "50GiB" in powers of 1024, a bare number in bytes.
func parseBytes(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	i := strings.IndexFunc(s, func(r rune) bool { return !unicode.IsDigit(r) && r != '.' })
	num, unit := s, ""
	if i >= 0 {
		num, unit = strings.TrimSpace(s[:i]), strings.ToLower(strings.TrimSpace(s[i:]))
	}
	n, err := strconv.ParseFloat(num, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%q is not an amount (50GB, 1TB)", s)
	}
	mult := map[string]float64{
		"": 1, "b": 1,
		"kb": 1e3, "mb": 1e6, "gb": 1e9, "tb": 1e12,
		"kib": 1 << 10, "mib": 1 << 20, "gib": 1 << 30, "tib": 1 << 40,
	}[unit]
	if mult == 0 {
		return 0, fmt.Errorf("%q is not an amount (50GB, 1TB)", s)
	}
	v := n * mult
	if v > math.MaxInt64/2 {
		return 0, fmt.Errorf("%q is too much", s)
	}
	return int64(v), nil
}
