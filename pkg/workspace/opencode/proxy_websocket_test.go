package opencode

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"
)

func wsAcceptKey(key string) string {
	h := sha1.New()
	h.Write([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

func readWSFrame(br *bufio.Reader) (byte, []byte, error) {
	var hdr [2]byte
	if _, err := io.ReadFull(br, hdr[:]); err != nil {
		return 0, nil, err
	}
	op := hdr[0] & 0x0f
	masked := hdr[1]&0x80 != 0
	length := uint64(hdr[1] & 0x7f)
	switch length {
	case 126:
		var b [2]byte
		if _, err := io.ReadFull(br, b[:]); err != nil {
			return 0, nil, err
		}
		length = uint64(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		if _, err := io.ReadFull(br, b[:]); err != nil {
			return 0, nil, err
		}
		length = binary.BigEndian.Uint64(b[:])
	}
	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(br, mask[:]); err != nil {
			return 0, nil, err
		}
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(br, payload); err != nil {
		return 0, nil, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return op, payload, nil
}

func writeWSFrame(w io.Writer, op byte, payload []byte, masked bool) error {
	hdr := []byte{0x80 | op}
	var maskBit byte
	if masked {
		maskBit = 0x80
	}
	switch {
	case len(payload) < 126:
		hdr = append(hdr, maskBit|byte(len(payload)))
	case len(payload) <= 0xffff:
		hdr = append(hdr, maskBit|126, byte(len(payload)>>8), byte(len(payload)))
	default:
		hdr = append(hdr, maskBit|127)
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], uint64(len(payload)))
		hdr = append(hdr, b[:]...)
	}
	if _, err := w.Write(hdr); err != nil {
		return err
	}
	if masked {
		mask := [4]byte{0x37, 0xfa, 0x21, 0x3d}
		if _, err := w.Write(mask[:]); err != nil {
			return err
		}
		out := make([]byte, len(payload))
		for i := range payload {
			out[i] = payload[i] ^ mask[i%4]
		}
		payload = out
	}
	_, err := w.Write(payload)
	return err
}

// opencodeOriginAllowed ahmt den Origin-Check von opencode nach
// (packages/server/src/cors.ts: isAllowedRequestOrigin): der Origin-Host
// muss zum Host-Header passen (sameHost), sonst greifen die zusaetzlichen
// CORS-Regeln (localhost, *.opencode.ai, konfigurierte Liste).
func opencodeOriginAllowed(req *http.Request) bool {
	origin := req.Header.Get("Origin")
	if origin == "" {
		return true
	}
	originURL, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if strings.EqualFold(originURL.Host, req.Host) {
		return true
	}
	if strings.HasPrefix(origin, "http://localhost:") || strings.HasPrefix(origin, "http://127.0.0.1:") {
		return true
	}
	return false
}

func startTerminalEchoUpstream(t *testing.T, wantUser, wantPass string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen upstream: %v", err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				br := bufio.NewReader(conn)
				req, err := http.ReadRequest(br)
				if err != nil {
					return
				}
				if req.Header.Get("Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte(wantUser+":"+wantPass)) {
					conn.Write([]byte("HTTP/1.1 401 Unauthorized\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"))
					return
				}
				if !opencodeOriginAllowed(req) {
					// opencode antwortet beim PTY-WebSocket mit 403 -
					// das Terminal im Web-UI kann sich nicht verbinden.
					conn.Write([]byte("HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"))
					return
				}
				resp := "HTTP/1.1 101 Switching Protocols\r\n" +
					"Upgrade: websocket\r\n" +
					"Connection: Upgrade\r\n" +
					"Sec-WebSocket-Accept: " + wsAcceptKey(req.Header.Get("Sec-WebSocket-Key")) + "\r\n\r\n"
				if _, err := conn.Write([]byte(resp)); err != nil {
					return
				}
				for {
					op, payload, err := readWSFrame(br)
					if err != nil {
						return
					}
					if err := writeWSFrame(conn, op, payload, false); err != nil {
						return
					}
				}
			}()
		}
	}()
	return ln.Addr().String()
}

func wsDialWithHost(t *testing.T, rawURL, publicHost string) (net.Conn, *bufio.Reader, int) {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	conn, err := net.Dial("tcp", u.Host)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))
	req := fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s\r\nOrigin: https://%s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n",
		u.RequestURI(), publicHost, publicHost, key)
	if _, err := conn.Write([]byte(req)); err != nil {
		t.Fatalf("write handshake: %v", err)
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil {
		t.Fatalf("read handshake response: %v", err)
	}
	return conn, br, resp.StatusCode
}

func TestProxyTerminalWebSocketThroughRoot(t *testing.T) {
	upstreamAddr := startTerminalEchoUpstream(t, "opencode", "secret")
	host, portStr, err := net.SplitHostPort(upstreamAddr)
	if err != nil {
		t.Fatalf("split host port: %v", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}

	workloadId := uuid.New()
	store := NewStore()
	store.Put(&OpenCodeRuntimeConfig{
		Command:  StartOpencodeCommand{WorkloadId: workloadId},
		Host:     host,
		Port:     port,
		Username: "opencode",
		Password: "secret",
	})

	proxyManager := NewProxyManager(store, t.TempDir())
	proxy, ok := proxyManager.Proxy(context.Background(), workloadId)
	if !ok {
		t.Fatal("proxy not available")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", proxy)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// oeffentlicher Host, wie im Browser: Host und Origin zeigen auf die
	// oeffentliche Domain, die TCP-Verbindung geht an den lokalen Proxy.
	publicHost := "works.example.com"
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/pty/00000000-0000-0000-0000-000000000000/connect?ticket=abc"

	conn, br, status := wsDialWithHost(t, wsURL, publicHost)
	defer conn.Close()
	if status != http.StatusSwitchingProtocols {
		t.Fatalf("terminal websocket rejected with status %d (opencode origin-check; Terminal im UI kaputt)", status)
	}

	if err := writeWSFrame(conn, 1, []byte("ls"), true); err != nil {
		t.Fatalf("send frame: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	op, payload, err := readWSFrame(br)
	if err != nil {
		t.Fatalf("read echo: %v", err)
	}
	if op != 1 || string(payload) != "ls" {
		t.Fatalf("unexpected echo: op=%d payload=%q", op, payload)
	}
}
