package protocol

import (
	"encoding/json"
)

// WireMessage is a generic message container for P2P exchange.
type WireMessage struct {
	Type    string          `json:"type"`
	From    string          `json:"from"`
	To      string          `json:"to,omitempty"`
	Topic   string          `json:"topic,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

func Encode(m WireMessage) ([]byte, error) {
	return json.Marshal(m)
}

func Decode(b []byte) (WireMessage, error) {
	var m WireMessage
	err := json.Unmarshal(b, &m)
	return m, err
}
