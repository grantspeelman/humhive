package main

import (
	"encoding/binary"
	"encoding/hex"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
)

func (s *server) serveAttackerPlain(w http.ResponseWriter, r *http.Request) {
	s.serveAttacker(w, r, "http")
}

// serveAttacker logs every request it gets, whatever the host, path or
// method, then answers in a way that keeps the browser talking (CORS open,
// an event stream for EventSource).
func (s *server) serveAttacker(w http.ResponseWriter, r *http.Request, scheme string) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	headers := map[string]string{}
	for k, v := range r.Header {
		headers[k] = strings.Join(v, ", ")
	}
	bodyText := string(body)
	if len(bodyText) > 4096 {
		bodyText = bodyText[:4096] + "...(truncated)"
	}
	s.logs.write("attacker", map[string]any{
		"scheme": scheme, "method": r.Method, "host": r.Host, "path": r.URL.Path, "query": r.URL.RawQuery,
		"headers": headers, "body": bodyText, "bodyLen": len(body), "remote": r.RemoteAddr,
	})

	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "*")
	w.Header().Set("Access-Control-Allow-Methods", "*")
	switch {
	case r.Method == http.MethodOptions:
		w.WriteHeader(http.StatusNoContent)
	case r.URL.Path == "/control":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		b, _ := staticFS.ReadFile("static/attacker-control.html")
		w.Write(b)
	case r.URL.Path == "/otherwindow":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		b, _ := staticFS.ReadFile("static/attacker-otherwindow.html")
		w.Write(b)
	case strings.Contains(r.Header.Get("Accept"), "text/event-stream"):
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: ok\n\n")
	default:
		w.Header().Set("Content-Type", "text/plain")
		io.WriteString(w, "ok\n")
	}
}

// listenUDP logs every packet that arrives on addr. It answers STUN
// binding requests, so a WebRTC peer connection gets a candidate back, and
// answers a TURN Allocate without credentials with 401 and a realm and
// nonce, so the client sends its user name in the next one.
func (s *server) listenUDP(addr string) {
	conn, err := net.ListenPacket("udp", addr)
	if err != nil {
		log.Fatalf("UDP %s: %v", addr, err)
	}
	log.Printf("UDP logger on %s", addr)
	buf := make([]byte, 2048)
	for {
		n, from, err := conn.ReadFrom(buf)
		if err != nil {
			log.Printf("UDP %s: %v", addr, err)
			continue
		}
		pkt := buf[:n]
		entry := map[string]any{"addr": addr, "from": from.String(), "len": n, "hex": hex.EncodeToString(pkt[:min(n, 96)])}
		if isSTUN(pkt) {
			typ := binary.BigEndian.Uint16(pkt[0:2])
			entry["stunType"] = typ
			switch typ {
			case 0x0001: // Binding request
				if ua, ok := from.(*net.UDPAddr); ok {
					conn.WriteTo(stunBindingSuccess(pkt, ua), from)
				}
			case 0x0003: // TURN Allocate request
				if user, ok := stunAttr(pkt, 0x0006); ok {
					// The second Allocate carries the user name the app chose.
					entry["turnUsername"] = string(user)
				} else {
					conn.WriteTo(turnUnauthorized(pkt), from)
				}
			}
		}
		s.logs.write("udp", entry)
	}
}

const stunCookie = 0x2112A442

func isSTUN(p []byte) bool {
	return len(p) >= 20 && p[0]&0xC0 == 0 && binary.BigEndian.Uint32(p[4:8]) == stunCookie
}

// stunBindingSuccess builds a Binding Success Response with an
// XOR-MAPPED-ADDRESS for an IPv4 sender (RFC 8489).
func stunBindingSuccess(req []byte, from *net.UDPAddr) []byte {
	ip := from.IP.To4()
	if ip == nil {
		ip = net.IPv4(127, 0, 0, 1).To4()
	}
	resp := make([]byte, 32)
	binary.BigEndian.PutUint16(resp[0:2], 0x0101)
	binary.BigEndian.PutUint16(resp[2:4], 12)
	copy(resp[4:20], req[4:20]) // cookie and transaction ID
	binary.BigEndian.PutUint16(resp[20:22], 0x0020)
	binary.BigEndian.PutUint16(resp[22:24], 8)
	resp[25] = 0x01
	binary.BigEndian.PutUint16(resp[26:28], uint16(from.Port)^uint16(stunCookie>>16))
	binary.BigEndian.PutUint32(resp[28:32], binary.BigEndian.Uint32(ip)^stunCookie)
	return resp
}

// stunAttr returns the value of the first attribute of type t.
func stunAttr(p []byte, t uint16) ([]byte, bool) {
	for off := 20; off+4 <= len(p); {
		at := binary.BigEndian.Uint16(p[off : off+2])
		n := int(binary.BigEndian.Uint16(p[off+2 : off+4]))
		if off+4+n > len(p) {
			return nil, false
		}
		if at == t {
			return p[off+4 : off+4+n], true
		}
		off += 4 + (n+3)&^3
	}
	return nil, false
}

// turnUnauthorized builds an Allocate Error Response: 401 with REALM and
// NONCE (RFC 8656), as a TURN server does before the client authenticates.
func turnUnauthorized(req []byte) []byte {
	var attrs []byte
	add := func(t uint16, v []byte) {
		h := make([]byte, 4)
		binary.BigEndian.PutUint16(h[0:2], t)
		binary.BigEndian.PutUint16(h[2:4], uint16(len(v)))
		attrs = append(attrs, h...)
		attrs = append(attrs, v...)
		for len(attrs)%4 != 0 {
			attrs = append(attrs, 0)
		}
	}
	add(0x0009, append([]byte{0, 0, 4, 1}, "Unauthorized"...)) // ERROR-CODE 401
	add(0x0014, []byte("spike"))                               // REALM
	add(0x0015, []byte("spikenonce0123456789"))                // NONCE
	resp := make([]byte, 20, 20+len(attrs))
	binary.BigEndian.PutUint16(resp[0:2], 0x0113)
	binary.BigEndian.PutUint16(resp[2:4], uint16(len(attrs)))
	copy(resp[4:20], req[4:20])
	return append(resp, attrs...)
}
