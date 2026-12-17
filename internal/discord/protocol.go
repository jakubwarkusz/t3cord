package discord

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
)

const (
	headerBytes   = 8
	maxFrameBytes = 10 * 1024 * 1024
)

func isValidOpcode(op Opcode) bool {
	switch op {
	case OpcodeHandshake, OpcodeFrame, OpcodeClose, OpcodePing, OpcodePong:
		return true
	default:
		return false
	}
}

// EncodeFrame serializes an IPC opcode and JSON object payload into Discord's binary wire format.
func EncodeFrame(opcode Opcode, payload map[string]any) ([]byte, error) {
	if !isValidOpcode(opcode) {
		return nil, fmt.Errorf("unknown Discord IPC opcode: %d", opcode)
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal Discord IPC payload: %w", err)
	}
	if len(body) > maxFrameBytes {
		return nil, fmt.Errorf("discord IPC frame too large: %d bytes", len(body))
	}

	buf := make([]byte, headerBytes+len(body))
	binary.LittleEndian.PutUint32(buf[0:4], uint32(opcode))
	binary.LittleEndian.PutUint32(buf[4:8], uint32(len(body))) //nolint:gosec // length bounded by maxFrameBytes
	copy(buf[headerBytes:], body)
	return buf, nil
}

// ReadFrame reads and decodes a single Discord IPC frame from r.
func ReadFrame(r io.Reader) (Frame, error) {
	var header [headerBytes]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return Frame{}, err
	}

	opcode := Opcode(binary.LittleEndian.Uint32(header[0:4]))
	bodyLen := binary.LittleEndian.Uint32(header[4:8])

	if !isValidOpcode(opcode) {
		return Frame{}, fmt.Errorf("unknown Discord IPC opcode: %d", opcode)
	}
	if bodyLen > maxFrameBytes {
		return Frame{}, fmt.Errorf("invalid Discord IPC frame length: %d", bodyLen)
	}

	body := make([]byte, bodyLen)
	if _, err := io.ReadFull(r, body); err != nil {
		return Frame{}, err
	}

	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return Frame{}, fmt.Errorf("decode Discord IPC JSON object: %w", err)
	}
	if payload == nil {
		return Frame{}, fmt.Errorf("discord IPC payload must be a JSON object")
	}

	return Frame{
		Opcode:  opcode,
		Payload: payload,
	}, nil
}
