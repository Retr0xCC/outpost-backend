package mcstatus_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"

	"github.com/Retr0xCC/outpost-backend/internal/mcstatus"
)

func writeTestVarInt(buf *bytes.Buffer, value int32) {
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

func readTestVarInt(r io.Reader) (int32, error) {
	var numRead uint
	var result uint32
	var b [1]byte
	for {
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, err
		}
		result |= uint32(b[0]&0x7F) << (7 * numRead)
		numRead++
		if (b[0] & 0x80) == 0 {
			break
		}
	}
	return int32(result), nil
}

func writeTestPacket(w io.Writer, payload []byte) {
	var frame bytes.Buffer
	writeTestVarInt(&frame, int32(len(payload)))
	frame.Write(payload)
	_, _ = w.Write(frame.Bytes())
}

func TestQueryOffline(t *testing.T) {
	status := mcstatus.Query("127.0.0.1:54321")
	if status.Online {
		t.Errorf("expected offline status, got online")
	}
	if status.LastChecked.IsZero() {
		t.Errorf("expected LastChecked to be non-zero")
	}
}

func TestQueryRawTCP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer ln.Close()

	go func() {
		conn, err := ln.Accept()
		if err == nil {
			time.Sleep(10 * time.Millisecond)
			conn.Close()
		}
	}()

	status := mcstatus.Query(ln.Addr().String())
	if !status.Online {
		t.Errorf("expected online status for open TCP socket, got offline")
	}
	if status.HasDetails {
		t.Errorf("expected HasDetails to be false for raw TCP")
	}
}

func TestQueryModernSLP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer ln.Close()

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		// 1. Read Handshake packet
		hsLen, err := readTestVarInt(conn)
		if err != nil {
			return
		}
		hsPayload := make([]byte, hsLen)
		if _, err := io.ReadFull(conn, hsPayload); err != nil {
			return
		}

		// 2. Read Status Request packet
		reqLen, err := readTestVarInt(conn)
		if err != nil {
			return
		}
		reqPayload := make([]byte, reqLen)
		if _, err := io.ReadFull(conn, reqPayload); err != nil {
			return
		}

		// 3. Write Status Response packet (ID 0x00 + JSON string)
		respJSON := `{"version":{"name":"Pumpkin 26.4.1","protocol":775},"players":{"max":20,"online":4},"description":{"text":"Outpost Server"}}`
		var respPayload bytes.Buffer
		writeTestVarInt(&respPayload, 0x00)
		writeTestVarInt(&respPayload, int32(len(respJSON)))
		respPayload.WriteString(respJSON)
		writeTestPacket(conn, respPayload.Bytes())

		// 4. Echo Ping -> Pong packet (ID 0x01 + int64 payload)
		pingLen, err := readTestVarInt(conn)
		if err != nil {
			return
		}
		pingPayload := make([]byte, pingLen)
		if _, err := io.ReadFull(conn, pingPayload); err != nil {
			return
		}
		if len(pingPayload) == 9 && pingPayload[0] == 0x01 {
			var pong [9]byte
			pong[0] = 0x01
			copy(pong[1:], pingPayload[1:9])
			_ = binary.BigEndian.Uint64(pong[1:])
			writeTestPacket(conn, pong[:])
		}
	}()

	status := mcstatus.Query(ln.Addr().String())
	if !status.Online {
		t.Fatalf("expected online status, got offline")
	}
	if !status.HasDetails {
		t.Fatalf("expected HasDetails to be true")
	}
	if status.Version != "Pumpkin 26.4.1" {
		t.Errorf("expected version 'Pumpkin 26.4.1', got %q", status.Version)
	}
	if status.PlayersOnline != 4 || status.PlayersMax != 20 {
		t.Errorf("expected 4/20 players, got %d/%d", status.PlayersOnline, status.PlayersMax)
	}
	if status.MOTD != "Outpost Server" {
		t.Errorf("expected MOTD 'Outpost Server', got %q", status.MOTD)
	}
}

func TestStatusMonitor(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer ln.Close()

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			time.Sleep(5 * time.Millisecond)
			conn.Close()
		}
	}()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	monitor := mcstatus.NewMonitor(ln.Addr().String())
	monitor.Start(ctx, 50*time.Millisecond)

	status := monitor.GetStatus()
	if !status.Online {
		t.Fatalf("expected status to be online from initial probe")
	}
	if status.LastChecked.IsZero() {
		t.Fatalf("expected LastChecked to be populated")
	}

	time.Sleep(70 * time.Millisecond)
	status2 := monitor.GetStatus()
	if status2.LastChecked.Before(status.LastChecked) {
		t.Errorf("expected subsequent check to have updated LastChecked")
	}
}
