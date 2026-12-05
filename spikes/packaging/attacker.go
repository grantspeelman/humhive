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
// binding requests, so a WebRTC peer connection gets a candidate back.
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
			entry["stunType"] = binary.BigEndian.Uint16(pkt[0:2])
			if binary.BigEndian.Uint16(pkt[0:2]) == 0x0001 {
				if ua, ok := from.(*net.UDPAddr); ok {
					conn.WriteTo(stunBindingSuccess(pkt, ua), from)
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
