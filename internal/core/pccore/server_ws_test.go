package pccore

import (
	"bufio"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"frthink/internal/core/models"
)

func dialTestWS(t *testing.T, baseURL, path, token string) (net.Conn, *bufio.Reader) {
	t.Helper()
	addr := strings.TrimPrefix(baseURL, "http://")
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatalf("dial %s: %v", addr, err)
	}
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		_ = conn.Close()
		t.Fatalf("set deadline: %v", err)
	}

	var keyBytes [16]byte
	if _, err := rand.Read(keyBytes[:]); err != nil {
		_ = conn.Close()
		t.Fatalf("rand key: %v", err)
	}
	wsKey := base64.StdEncoding.EncodeToString(keyBytes[:])

	var req strings.Builder
	fmt.Fprintf(&req, "GET %s HTTP/1.1\r\n", path)
	fmt.Fprintf(&req, "Host: %s\r\n", addr)
	req.WriteString("Upgrade: websocket\r\n")
	req.WriteString("Connection: Upgrade\r\n")
	fmt.Fprintf(&req, "Sec-WebSocket-Key: %s\r\n", wsKey)
	req.WriteString("Sec-WebSocket-Version: 13\r\n")
	if token != "" {
		fmt.Fprintf(&req, "Authorization: Bearer %s\r\n", token)
	}
	req.WriteString("\r\n")

	if _, err := conn.Write([]byte(req.String())); err != nil {
		_ = conn.Close()
		t.Fatalf("write handshake: %v", err)
	}

	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		_ = conn.Close()
		t.Fatalf("read handshake response: %v", err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		_ = conn.Close()
		t.Fatalf("status = %d, want 101", resp.StatusCode)
	}
	if !strings.EqualFold(resp.Header.Get("Upgrade"), "websocket") {
		_ = conn.Close()
		t.Fatalf("Upgrade header = %q, want websocket", resp.Header.Get("Upgrade"))
	}
	wantAccept := computeWebSocketAccept(wsKey)
	if got := resp.Header.Get("Sec-WebSocket-Accept"); got != wantAccept {
		_ = conn.Close()
		t.Fatalf("Sec-WebSocket-Accept = %q, want %q", got, wantAccept)
	}
	return conn, br
}

func writeMaskedClientFrame(t *testing.T, conn net.Conn, opcode byte, payload []byte) {
	t.Helper()
	var mask [4]byte
	if _, err := rand.Read(mask[:]); err != nil {
		t.Fatalf("rand mask: %v", err)
	}
	var head [14]byte
	head[0] = 0x80 | (opcode & 0x0f)
	n := len(payload)
	hl := 2
	switch {
	case n < 126:
		head[1] = 0x80 | byte(n)
	case n <= 65535:
		head[1] = 0x80 | 126
		binary.BigEndian.PutUint16(head[2:4], uint16(n))
		hl = 4
	default:
		head[1] = 0x80 | 127
		binary.BigEndian.PutUint64(head[2:10], uint64(n))
		hl = 10
	}
	copy(head[hl:hl+4], mask[:])
	hl += 4

	masked := make([]byte, n)
	for i := range payload {
		masked[i] = payload[i] ^ mask[i%4]
	}
	if _, err := conn.Write(head[:hl]); err != nil {
		t.Fatalf("write client frame header: %v", err)
	}
	if n > 0 {
		if _, err := conn.Write(masked); err != nil {
			t.Fatalf("write client frame payload: %v", err)
		}
	}
}

func readServerEvent(t *testing.T, br *bufio.Reader) models.DistillationEvent {
	t.Helper()
	opcode, payload, err := readWSFrame(br)
	if err != nil {
		t.Fatalf("readWSFrame: %v", err)
	}
	if opcode != wsOpcodeText {
		t.Fatalf("opcode = %#x, want text (%#x)", opcode, wsOpcodeText)
	}
	var ev models.DistillationEvent
	if err := json.Unmarshal(payload, &ev); err != nil {
		t.Fatalf("unmarshal event %q: %v", string(payload), err)
	}
	return ev
}

func TestEventsWebSocketReplayLivePingClose(t *testing.T) {
	srv := NewServer(nil, nil, "test", nil)
	srv.emitEvent("job.created", "job-1", "src-1", "queued", "first")
	srv.emitEvent("job.progress", "job-1", "src-1", "extracting", "second")

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Plain HTTP fallback on GET /v1/events still returns replay JSON.
	httpResp, err := http.Get(ts.URL + "/v1/events?after_seq=1")
	if err != nil {
		t.Fatalf("GET /v1/events fallback: %v", err)
	}
	defer func() { _ = httpResp.Body.Close() }()
	if httpResp.StatusCode != http.StatusOK {
		t.Fatalf("fallback status = %d, want 200", httpResp.StatusCode)
	}
	var replayBody struct {
		Events  []models.DistillationEvent `json:"events"`
		LastSeq int64                      `json:"lastSeq"`
	}
	if err := json.NewDecoder(httpResp.Body).Decode(&replayBody); err != nil {
		t.Fatalf("decode fallback body: %v", err)
	}
	if len(replayBody.Events) != 1 || replayBody.Events[0].Seq != 2 || replayBody.LastSeq != 2 {
		t.Fatalf("unexpected fallback body: %+v", replayBody)
	}

	// 2. Client.ReplayEvents calls GET /v1/events/replay?after_seq=N.
	client := NewClient(ts.URL, "", nil)
	replayed, err := client.ReplayEvents(t.Context(), 1)
	if err != nil {
		t.Fatalf("Client.ReplayEvents: %v", err)
	}
	if len(replayed) != 1 || replayed[0].Message != "second" {
		t.Fatalf("Client.ReplayEvents = %+v", replayed)
	}

	// 3. RFC 6455 WebSocket upgrade with after_seq replay.
	conn, br := dialTestWS(t, ts.URL, "/v1/events?after_seq=1", "")
	defer func() { _ = conn.Close() }()

	ev2 := readServerEvent(t, br)
	if ev2.Seq != 2 || ev2.Message != "second" {
		t.Fatalf("replayed ws event = %+v, want seq=2", ev2)
	}

	// 4. Live event fan-out after upgrade.
	srv.emitEvent("job.completed", "job-1", "src-1", "done", "third")
	ev3 := readServerEvent(t, br)
	if ev3.Seq != 3 || ev3.Type != "job.completed" || ev3.Message != "third" {
		t.Fatalf("live ws event = %+v, want seq=3", ev3)
	}

	// 5. Ping -> Pong echo.
	pingPayload := []byte("ping-check")
	writeMaskedClientFrame(t, conn, wsOpcodePing, pingPayload)
	op, pongPayload, err := readWSFrame(br)
	if err != nil {
		t.Fatalf("read pong: %v", err)
	}
	if op != wsOpcodePong || string(pongPayload) != string(pingPayload) {
		t.Fatalf("pong = (op=%#x, %q), want (%#x, %q)", op, pongPayload, wsOpcodePong, pingPayload)
	}

	// 6. Close -> Close echo and subscriber cleanup.
	var closeCode [2]byte
	binary.BigEndian.PutUint16(closeCode[:], wsCloseNormal)
	writeMaskedClientFrame(t, conn, wsOpcodeClose, closeCode[:])
	op, respClose, err := readWSFrame(br)
	if err != nil && err != io.EOF {
		t.Fatalf("read close: %v", err)
	}
	if op != wsOpcodeClose || len(respClose) < 2 || binary.BigEndian.Uint16(respClose[:2]) != wsCloseNormal {
		t.Fatalf("close frame = (op=%#x, %v), want normal close 1000", op, respClose)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		srv.mu.RLock()
		subs := len(srv.wsSubs)
		srv.mu.RUnlock()
		if subs == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("expected websocket subscriber to unregister after Close")
}

func TestEventsWebSocketAuthAndStop(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	srv := NewServer(nil, nil, "test", nil)
	srv.token = token

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// Unauthenticated upgrade is rejected with 401 before hijack.
	addr := strings.TrimPrefix(ts.URL, "http://")
	rawConn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	_, _ = fmt.Fprintf(rawConn, "GET /v1/events HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n", addr)
	resp, err := http.ReadResponse(bufio.NewReader(rawConn), nil)
	_ = rawConn.Close()
	if err != nil {
		t.Fatalf("read unauth response: %v", err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauth status = %d, want 401", resp.StatusCode)
	}

	// Authenticated upgrade succeeds and Stop() closes subscriber cleanly.
	conn, br := dialTestWS(t, ts.URL, "/v1/events", token)
	defer func() { _ = conn.Close() }()

	srv.emitEvent("job.started", "job-2", "src-2", "running", "live")
	ev := readServerEvent(t, br)
	if ev.JobID != "job-2" {
		t.Fatalf("event = %+v, want job-2", ev)
	}

	srv.Stop()
	op, _, err := readWSFrame(br)
	if err == nil && op != wsOpcodeClose {
		t.Fatalf("after Stop expected Close frame or EOF, got op=%#x", op)
	}
}
