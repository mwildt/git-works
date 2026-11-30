package vscode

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

	"gtihub.com/mwildt/git-works/pkg/workspace/domain"
)

type fakeWorkloadLookup struct {
	workload domain.Workload
}

func (f fakeWorkloadLookup) WorkloadById(_ context.Context, _, _ uuid.UUID) (*domain.Workspace, domain.Workload, error) {
	return &domain.Workspace{}, f.workload, nil
}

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

// originAllowed ahmt den Origin-Check von code-server nach
// (src/node/http.ts: authenticateOrigin): bei vorhandenem Origin-Header muss
// der Host (X-Forwarded-Host, sonst Host) zum Origin passen.
func originAllowed(req *http.Request) bool {
	origin := req.Header.Get("Origin")
	if origin == "" {
		return true
	}
	originURL, err := url.Parse(origin)
	if err != nil {
		return false
	}
	host := req.Header.Get("X-Forwarded-Host")
	if host == "" {
		host = req.Host
	}
	return strings.EqualFold(strings.ToLower(host), strings.ToLower(originURL.Host))
}

func startWSEchoUpstream(t *testing.T) string {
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
				if !originAllowed(req) {
					// code-server lehnt den WS-Upgrade mit 403 ab und
					// schliesst den Socket -> Browser meldet close 1006.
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

func wsDialThroughProxy(t *testing.T, wsURL string) (net.Conn, *bufio.Reader, int) {
	t.Helper()
	u, err := url.Parse(wsURL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	conn, err := net.Dial("tcp", u.Host)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))
	req := fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s\r\nOrigin: http://%s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n",
		u.RequestURI(), u.Host, u.Host, key)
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

func TestProxyWebSocketEchoThroughPrefix(t *testing.T) {
	upstreamAddr := startWSEchoUpstream(t)
	host, portStr, err := net.SplitHostPort(upstreamAddr)
	if err != nil {
		t.Fatalf("split host port: %v", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}

	workspaceId := uuid.New()
	workloadId := uuid.New()

	store := NewStore()
	store.Put(&VsCodeRuntimeConfig{
		Command: StartVscodeCommand{WorkloadId: workloadId, WorkspaceId: workspaceId},
		Name:    workloadName(workloadId),
		Host:    host,
		Port:    port,
	})

	proxyManager := NewProxyManager(store)
	mux := http.NewServeMux()
	proxyManager.SetUp(mux, fakeWorkloadLookup{workload: domain.Workload{Id: workloadId, WorkspaceId: workspaceId, Type: "VSCode"}})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	prefix := fmt.Sprintf("/-/workspace/%s/workload/%s/vscode", workspaceId, workloadId)
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + prefix + "/"

	conn, br, status := wsDialThroughProxy(t, wsURL)
	defer conn.Close()
	if status != http.StatusSwitchingProtocols {
		t.Fatalf("websocket upgrade rejected with status %d (browser would report close 1006)", status)
	}

	if err := writeWSFrame(conn, 1, []byte("hello"), true); err != nil {
		t.Fatalf("send frame: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	op, payload, err := readWSFrame(br)
	if err != nil {
		t.Fatalf("read echo: %v", err)
	}
	if op != 1 || string(payload) != "hello" {
		t.Fatalf("unexpected echo: op=%d payload=%q", op, payload)
	}

	// Verbindung muss danach offen bleiben (kein 1006/abnormal close)
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if err := writeWSFrame(conn, 1, []byte("world"), true); err != nil {
		t.Fatalf("send second frame: %v", err)
	}
	op, payload, err = readWSFrame(br)
	if err != nil {
		t.Fatalf("read second echo (connection dropped = 1006): %v", err)
	}
	if op != 1 || string(payload) != "world" {
		t.Fatalf("unexpected second echo: op=%d payload=%q", op, payload)
	}
}
