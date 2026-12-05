package main

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
)

// The resolver answers A queries for spike.test and its subdomains with
// -dns-answer, gives an empty answer for other types of those names, and
// refuses everything else. It logs every query. Chromium reaches it as
// DNS over HTTPS; a phone can use the plain UDP listener (-dns-addr).

const (
	dnsTypeA    = 1
	rcodeOK     = 0
	rcodeFormat = 1
	rcodeRefuse = 5
)

func (s *server) serveDoH(w http.ResponseWriter, r *http.Request) {
	var msg []byte
	var err error
	switch r.Method {
	case http.MethodGet:
		msg, err = base64.RawURLEncoding.DecodeString(r.URL.Query().Get("dns"))
	case http.MethodPost:
		msg, err = io.ReadAll(io.LimitReader(r.Body, 4096))
	default:
		http.Error(w, "GET or POST", http.StatusMethodNotAllowed)
		return
	}
	if err != nil {
		http.Error(w, "bad dns parameter", http.StatusBadRequest)
		return
	}
	resp, err := s.answerDNS(msg, "doh", r.RemoteAddr)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/dns-message")
	w.Header().Set("Cache-Control", "max-age=0")
	w.Write(resp)
}

func (s *server) listenDNS(addr string) {
	conn, err := net.ListenPacket("udp", addr)
	if err != nil {
		log.Fatalf("DNS %s: %v", addr, err)
	}
	log.Printf("plain DNS on %s", addr)
	buf := make([]byte, 1500)
	for {
		n, from, err := conn.ReadFrom(buf)
		if err != nil {
			continue
		}
		if resp, err := s.answerDNS(buf[:n], "udp", from.String()); err == nil {
			conn.WriteTo(resp, from)
		}
	}
}

// answerDNS parses a query with one question and builds the response.
func (s *server) answerDNS(q []byte, via, from string) ([]byte, error) {
	if len(q) < 12 || binary.BigEndian.Uint16(q[4:6]) != 1 {
		return nil, errors.New("want one question")
	}
	name, end, err := readName(q, 12)
	if err != nil || end+4 > len(q) {
		s.logs.write("dns", map[string]any{"via": via, "from": from, "error": "unparsable query"})
		return dnsHeader(q, rcodeFormat, 0), nil
	}
	qtype := binary.BigEndian.Uint16(q[end : end+2])
	question := q[12 : end+4]
	s.logs.write("dns", map[string]any{"via": via, "from": from, "name": name, "qtype": qtype})

	lower := strings.ToLower(name)
	if lower != "spike.test" && !strings.HasSuffix(lower, ".spike.test") {
		return append(dnsHeader(q, rcodeRefuse, 0), question...), nil
	}
	if qtype != dnsTypeA {
		return append(dnsHeader(q, rcodeOK, 0), question...), nil
	}
	resp := append(dnsHeader(q, rcodeOK, 1), question...)
	answer := []byte{0xC0, 0x0C, 0, dnsTypeA, 0, 1, 0, 0, 0, 5, 0, 4} // name ptr, A, IN, TTL 5s, len 4
	return append(append(resp, answer...), s.cfg.answerIP...), nil
}

func dnsHeader(q []byte, rcode byte, answers uint16) []byte {
	h := make([]byte, 12)
	copy(h[0:2], q[0:2])         // ID
	h[2] = 0x80 | (q[2] & 0x01)  // QR, copy RD
	h[3] = 0x80 | (rcode & 0x0F) // RA, rcode
	binary.BigEndian.PutUint16(h[4:6], 1)
	binary.BigEndian.PutUint16(h[6:8], answers)
	return h
}

// readName reads an uncompressed name (queries do not compress).
func readName(b []byte, off int) (string, int, error) {
	var labels []string
	for {
		if off >= len(b) {
			return "", 0, errors.New("short name")
		}
		n := int(b[off])
		off++
		if n == 0 {
			return strings.Join(labels, "."), off, nil
		}
		if n > 63 || off+n > len(b) {
			return "", 0, errors.New("bad label")
		}
		labels = append(labels, string(b[off:off+n]))
		off += n
	}
}
