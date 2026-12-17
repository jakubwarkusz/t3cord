// Package discord implements Discord's local Rich Presence IPC protocol and socket client.
package discord

// ActivityAssets defines the large and small art assets on a Discord Rich Presence card.
type ActivityAssets struct {
	LargeImage string `json:"large_image,omitempty"`
	LargeText  string `json:"large_text,omitempty"`
	SmallImage string `json:"small_image,omitempty"`
	SmallText  string `json:"small_text,omitempty"`
}

// ActivityTimestamps defines start and end Unix timestamps (in seconds) for an activity timer.
type ActivityTimestamps struct {
	Start int64 `json:"start,omitempty"`
	End   int64 `json:"end,omitempty"`
}

// ActivityButton defines a clickable link button on a Discord Rich Presence card.
type ActivityButton struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// Activity is the payload sent inside a Discord SET_ACTIVITY IPC command.
type Activity struct {
	Details    string              `json:"details,omitempty"`
	State      string              `json:"state,omitempty"`
	Timestamps *ActivityTimestamps `json:"timestamps,omitempty"`
	Assets     *ActivityAssets     `json:"assets,omitempty"`
	Buttons    []ActivityButton    `json:"buttons,omitempty"`
	Instance   bool                `json:"instance,omitempty"`
}

// Opcode identifies a Discord IPC binary frame type.
type Opcode uint32

const (
	// OpcodeHandshake initiates the v1 IPC session with a client_id.
	OpcodeHandshake Opcode = 0
	// OpcodeFrame carries a JSON RPC command or event payload.
	OpcodeFrame Opcode = 1
	// OpcodeClose signals that the IPC peer is closing the session.
	OpcodeClose Opcode = 2
	// OpcodePing is a keep-alive request from Discord.
	OpcodePing Opcode = 3
	// OpcodePong is the keep-alive response to OpcodePing.
	OpcodePong Opcode = 4
)

// Frame is a decoded Discord IPC packet.
type Frame struct {
	Opcode  Opcode
	Payload map[string]any
}
