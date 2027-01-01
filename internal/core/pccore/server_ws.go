package pccore

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"frthink/internal/core/models"
)

const (
	wsGUID           = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	wsSubBufferSize  = 64
	maxWSFrameBytes  = 1 << 20
	wsOpcodeCont     = 0x0
	wsOpcodeText     = 0x1
	wsOpcodeBinary   = 0x2
	wsOpcodeClose    = 0x8
	wsOpcodePing     = 0x9
	wsOpcodePong     = 0xA
	wsCloseNormal    = 1000
	wsCloseGoingAway = 1001
)

func isWebSocketUpgrade(r *http.Request) bool {
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("Upgrade")), "websocket") &&
		strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key")) != ""
}

func computeWebSocketAccept(key string) string {
	sum := sha1.Sum([]byte(strings.TrimSpace(key) + wsGUID))
	return base64.StdEncoding.EncodeToString(sum[:])
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	if !isWebSocketUpgrade(r) {
		s.handleEventsReplay(w, r)
		return
	}
	s.handleEventsWS(w, r)
}

func (s *Server) handleEventsWS(w http.ResponseWriter, r *http.Request) {
	hj, ok := w.(http.Hijacker)
	if !ok {
		writeJSONError(w, http.StatusInternalServerError, "websocket_unsupported", "connection hijacking is not supported")
		return
	}
	if s.serverStopping() {
		writeJSONError(w, http.StatusServiceUnavailable, "server_stopping", "server is shutting down")
		return
	}

	hasAfterSeq := r.URL.Query().Has("after_seq")
	var afterSeq int64
	if hasAfterSeq {
		afterSeq, _ = strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("after_seq")), 10, 64)
	}

	accept := computeWebSocketAccept(r.Header.Get("Sec-WebSocket-Key"))

	conn, rw, err := hj.Hijack()
	if err != nil {
		return
	}

	wc := &wsConn{conn: conn}

	sub, replay, ok := s.subscribeEventsWS(hasAfterSeq, afterSeq)
	if !ok {
		_ = wc.writeClose(wsCloseGoingAway)
		_ = conn.Close()
		return
	}

	if err := writeWSHandshake(rw.Writer, accept); err != nil {
		s.unregisterWSSub(sub)
		_ = conn.Close()
		return
	}

	readerDone := make(chan struct{})
	defer s.endEventsWS(conn, sub, readerDone)

	if err := writeReplayEvents(wc, replay); err != nil {
		close(readerDone)
		return
	}

	s.serveEventsWS(wc, rw, sub, readerDone)
}

func (s *Server) serverStopping() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.stopping
}

func (s *Server) subscribeEventsWS(hasAfterSeq bool, afterSeq int64) (chan models.DistillationEvent, []models.DistillationEvent, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping {
		return nil, nil, false
	}
	var replay []models.DistillationEvent
	if hasAfterSeq {
		for _, ev := range s.events {
			if ev.Seq > afterSeq {
				replay = append(replay, ev)
			}
		}
	}
	sub := make(chan models.DistillationEvent, wsSubBufferSize)
	if s.wsSubs == nil {
		s.wsSubs = make(map[chan models.DistillationEvent]struct{})
	}
	s.wsSubs[sub] = struct{}{}
	return sub, replay, true
}

func writeReplayEvents(wc *wsConn, replay []models.DistillationEvent) error {
	for _, ev := range replay {
		if err := wc.writeJSONEvent(ev); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) endEventsWS(conn net.Conn, sub chan models.DistillationEvent, readerDone chan struct{}) {
	s.unregisterWSSub(sub)
	_ = conn.Close()
	<-readerDone
}

func (s *Server) serveEventsWS(wc *wsConn, rw *bufio.ReadWriter, sub chan models.DistillationEvent, readerDone chan struct{}) {
	go wc.readLoop(rw.Reader, readerDone)
	for {
		select {
		case <-readerDone:
			return
		case ev, ok := <-sub:
			if !ok {
				_ = wc.writeClose(wsCloseGoingAway)
				return
			}
			if err := wc.writeJSONEvent(ev); err != nil {
				return
			}
		}
	}
}

func (s *Server) unregisterWSSub(sub chan models.DistillationEvent) {
	s.mu.Lock()
	if _, ok := s.wsSubs[sub]; ok {
		delete(s.wsSubs, sub)
		close(sub)
	}
	s.mu.Unlock()
}

func (s *Server) closeAllWSSubsLocked() {
	for ch := range s.wsSubs {
		delete(s.wsSubs, ch)
		close(ch)
	}
}

func writeWSHandshake(w *bufio.Writer, accept string) error {
	_, err := w.WriteString(
		"HTTP/1.1 101 Switching Protocols\r\n" +
			"Upgrade: websocket\r\n" +
			"Connection: Upgrade\r\n" +
			"Sec-WebSocket-Accept: " + accept + "\r\n\r\n",
	)
	if err != nil {
		return err
	}
	return w.Flush()
}

type wsConn struct {
	conn    net.Conn
	writeMu sync.Mutex
}

func (c *wsConn) writeJSONEvent(ev models.DistillationEvent) error {
	data, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	return c.writeFrame(wsOpcodeText, data)
}

func (c *wsConn) writeClose(code uint16) error {
	var payload [2]byte
	binary.BigEndian.PutUint16(payload[:], code)
	return c.writeFrame(wsOpcodeClose, payload[:])
}

func (c *wsConn) writeFrame(opcode byte, payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	var header [10]byte
	header[0] = 0x80 | (opcode & 0x0f)
	n := len(payload)
	headerLen := 2
	switch {
	case n < 126:
		header[1] = byte(n)
	case n <= 65535:
		header[1] = 126
		binary.BigEndian.PutUint16(header[2:4], uint16(n))
		headerLen = 4
	default:
		header[1] = 127
		binary.BigEndian.PutUint64(header[2:10], uint64(n))
		headerLen = 10
	}
	if _, err := c.conn.Write(header[:headerLen]); err != nil {
		return err
	}
	if n > 0 {
		if _, err := c.conn.Write(payload); err != nil {
			return err
		}
	}
	return nil
}

func (c *wsConn) readLoop(r *bufio.Reader, done chan struct{}) {
	defer close(done)
	for {
		opcode, payload, err := readWSFrame(r)
		if err != nil {
			return
		}
		switch opcode {
		case wsOpcodePing:
			if err := c.writeFrame(wsOpcodePong, payload); err != nil {
				return
			}
		case wsOpcodeClose:
			var closePayload []byte
			if len(payload) >= 2 {
				closePayload = payload[:2]
			}
			_ = c.writeFrame(wsOpcodeClose, closePayload)
			return
		case wsOpcodePong, wsOpcodeText, wsOpcodeBinary, wsOpcodeCont:
			// Client-to-server data/pong frames are ignored on this push stream.
		default:
			return
		}
	}
}

func readWSFrame(r *bufio.Reader) (byte, []byte, error) {
	opcode, masked, payloadLen, err := readWSHeader(r)
	if err != nil {
		return 0, nil, err
	}
	if payloadLen > maxWSFrameBytes {
		return 0, nil, errors.New("websocket frame too large")
	}
	var maskKey [4]byte
	if masked {
		if _, err := io.ReadFull(r, maskKey[:]); err != nil {
			return 0, nil, err
		}
	}
	payload, err := readWSPayload(r, wsPayloadSpec{length: payloadLen, masked: masked, maskKey: maskKey})
	if err != nil {
		return 0, nil, err
	}
	return opcode, payload, nil
}

func readWSHeader(r *bufio.Reader) (byte, bool, uint64, error) {
	var head [2]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return 0, false, 0, err
	}
	opcode := head[0] & 0x0f
	masked := (head[1] & 0x80) != 0
	payloadLen := uint64(head[1] & 0x7f)
	switch payloadLen {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return 0, false, 0, err
		}
		payloadLen = uint64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return 0, false, 0, err
		}
		payloadLen = binary.BigEndian.Uint64(ext[:])
	}
	return opcode, masked, payloadLen, nil
}

type wsPayloadSpec struct {
	length  uint64
	masked  bool
	maskKey [4]byte
}

func readWSPayload(r *bufio.Reader, spec wsPayloadSpec) ([]byte, error) {
	payload := make([]byte, spec.length)
	if spec.length == 0 {
		return payload, nil
	}
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, err
	}
	if spec.masked {
		for i := range payload {
			payload[i] ^= spec.maskKey[i%4]
		}
	}
	return payload, nil
}
