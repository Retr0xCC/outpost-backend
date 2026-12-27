package mcstatus

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxSLPPacketBytes = 64 * 1024
	slpProtocolAny    = 0
)

// ServerStatus represents the health and latency state of a Minecraft server.
type ServerStatus struct {
	Address       string
	Online        bool
	LatencyMs     int64
	HasDetails    bool
	PlayersOnline int
	PlayersMax    int
	MOTD          string
	Version       string
	LastChecked   time.Time
}

// Status is an alias for ServerStatus for backwards compatibility.
type Status = ServerStatus

// StatusMonitor maintains an in-memory cached state of the server status,
// continuously polled by a background worker.
type StatusMonitor struct {
	address string
	mu      sync.RWMutex
	status  ServerStatus
}

// NewMonitor initializes a StatusMonitor for the given address.
func NewMonitor(address string) *StatusMonitor {
	return &StatusMonitor{
		address: address,
		status: ServerStatus{
			Address:     address,
			Online:      false,
			LastChecked: time.Now(),
		},
	}
}

// Start initiates the background polling loop. It performs an immediate initial probe,
// then continues probing every interval until the provided context is canceled.
func (m *StatusMonitor) Start(ctx context.Context, interval time.Duration) {
	m.probe()

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.probe()
			}
		}
	}()
}

// probe queries the server and safely updates the in-memory cache under a write lock.
func (m *StatusMonitor) probe() {
	latest := Query(m.address)
	m.mu.Lock()
	m.status = *latest
	m.mu.Unlock()
}

// GetStatus returns the latest cached ServerStatus under a read lock with <1ms latency.
func (m *StatusMonitor) GetStatus() ServerStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.status
}

type slpResponse struct {
	Version struct {
		Name     string `json:"name"`
		Protocol int    `json:"protocol"`
	} `json:"version"`
	Players struct {
		Max    int `json:"max"`
		Online int `json:"online"`
	} `json:"players"`
	Description json.RawMessage `json:"description"`
}

// Query performs a TCP connection and Modern Minecraft Server List Ping (SLP) handshake.
// Compatible with Pumpkin MC and modern Java Edition servers (1.7+ / 1.21+ / 26.x).
func Query(address string) *ServerStatus {
	dialer := net.Dialer{Timeout: 2500 * time.Millisecond}
	start := time.Now()

	conn, err := dialer.Dial("tcp", address)
	if err != nil {
		return &ServerStatus{
			Address:     address,
			Online:      false,
			LastChecked: time.Now(),
		}
	}
	defer conn.Close()

	tcpLatency := time.Since(start).Milliseconds()
	status := &ServerStatus{
		Address:     address,
		Online:      true,
		LatencyMs:   tcpLatency,
		LastChecked: time.Now(),
	}

	host, port := splitHostPort(address)
	_ = conn.SetDeadline(time.Now().Add(2000 * time.Millisecond))

	// 1. Send Handshake packet (ID 0x00, NextState = 1 for Status)
	if err := writePacket(conn, buildHandshakePayload(slpProtocolAny, host, port, 1)); err != nil {
		return status
	}

	// 2. Send Status Request packet (ID 0x00, empty payload)
	if err := writePacket(conn, []byte{0x00}); err != nil {
		return status
	}

	// 3. Read Status Response packet (ID 0x00 + JSON string)
	packetData, err := readPacket(conn)
	if err != nil {
		return status
	}

	r := bytes.NewReader(packetData)
	packetID, err := readVarInt(r)
	if err != nil || packetID != 0x00 {
		return status
	}

	jsonStr, err := readVarString(r)
	if err != nil {
		return status
	}

	var parsed slpResponse
	if err := json.Unmarshal([]byte(jsonStr), &parsed); err != nil {
		return status
	}

	status.HasDetails = true
	status.Version = strings.TrimSpace(parsed.Version.Name)
	status.PlayersOnline = parsed.Players.Online
	status.PlayersMax = parsed.Players.Max
	status.MOTD = extractDescription(parsed.Description)

	// 4. Optional Ping/Pong packet (ID 0x01) for accurate application-level RTT
	pingStart := time.Now()
	var pingPayload [9]byte
	pingPayload[0] = 0x01
	binary.BigEndian.PutUint64(pingPayload[1:], uint64(pingStart.UnixMilli()))
	if err := writePacket(conn, pingPayload[:]); err == nil {
		if pongData, err := readPacket(conn); err == nil && len(pongData) >= 9 && pongData[0] == 0x01 {
			status.LatencyMs = time.Since(pingStart).Milliseconds()
		}
	}

	return status
}

func splitHostPort(address string) (string, uint16) {
	host, portStr, err := net.SplitHostPort(address)
	if err != nil {
		return address, 25565
	}
	portNum, err := strconv.Atoi(portStr)
	if err != nil || portNum <= 0 || portNum > 65535 {
		return host, 25565
	}
	return host, uint16(portNum)
}

func buildHandshakePayload(protocolVersion int32, host string, port uint16, nextState int32) []byte {
	var buf bytes.Buffer
	writeVarInt(&buf, 0x00) // Handshake packet ID
	writeVarInt(&buf, protocolVersion)
	writeVarString(&buf, host)
	_ = binary.Write(&buf, binary.BigEndian, port)
	writeVarInt(&buf, nextState)
	return buf.Bytes()
}

func writePacket(w io.Writer, payload []byte) error {
	var frame bytes.Buffer
	writeVarInt(&frame, int32(len(payload)))
	frame.Write(payload)
	_, err := w.Write(frame.Bytes())
	return err
}

func readPacket(r io.Reader) ([]byte, error) {
	length, err := readVarInt(r)
	if err != nil {
		return nil, err
	}
	if length <= 0 || length > maxSLPPacketBytes {
		return nil, errors.New("invalid slp packet length")
	}
	buf := make([]byte, length)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

func writeVarInt(buf *bytes.Buffer, value int32) {
	u := uint32(value)
	for {
		if (u & ^uint32(0x7F)) == 0 {
			buf.WriteByte(byte(u))
			return
		}
		buf.WriteByte(byte((u & 0x7F) | 0x80))
		u >>= 7
	}
}

func readVarInt(r io.Reader) (int32, error) {
	var numRead uint
	var result uint32
	var b [1]byte
	for {
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, err
		}
		val := uint32(b[0] & 0x7F)
		result |= val << (7 * numRead)
		numRead++
		if numRead > 5 {
			return 0, errors.New("varint too big")
		}
		if (b[0] & 0x80) == 0 {
			break
		}
	}
	return int32(result), nil
}

func writeVarString(buf *bytes.Buffer, s string) {
	writeVarInt(buf, int32(len(s)))
	buf.WriteString(s)
}

func readVarString(r io.Reader) (string, error) {
	length, err := readVarInt(r)
	if err != nil {
		return "", err
	}
	if length < 0 || length > maxSLPPacketBytes {
		return "", errors.New("invalid varstring length")
	}
	buf := make([]byte, length)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", err
	}
	return string(buf), nil
}

func extractDescription(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var plain string
	if err := json.Unmarshal(raw, &plain); err == nil {
		return strings.TrimSpace(plain)
	}
	var obj struct {
		Text  string            `json:"text"`
		Extra []json.RawMessage `json:"extra"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil {
		var sb strings.Builder
		sb.WriteString(obj.Text)
		for _, item := range obj.Extra {
			sb.WriteString(extractDescription(item))
		}
		return strings.TrimSpace(sb.String())
	}
	return ""
}
