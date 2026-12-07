package localmx

import (
	"encoding/json"
	"fmt"
	"maps"

	"maunium.net/go/mautrix/event"

	"github.com/cloud-in-a-bottle/bottled-bridge-core/store"
)

// NativeKey is the key under which an app's connector attaches what the network sent to the event it converts that
// into, eg in ConvertedMessagePart.Extra, ConvertedEditPart.TopLevelExtra or a reaction's ExtraContent. The store
// keeps it beside the event (see raw_events), so the original is never lost to the conversion.
const NativeKey = "io.github.cloud-in-a-bottle.native"

// Native is what the network sent, in a form the app names with Type (eg "signal-cli/envelope"). Content must
// marshal to JSON; a binary payload goes in as a base64 string.
type Native struct {
	Type    string `json:"type"`
	Content any    `json:"content"`
}

// takeNative removes the connector's Native from an event's content, so the raw copy holds only the Matrix event, and
// returns it for the store.
func takeNative(content *event.Content) (*store.Native, error) {
	value, ok := content.Raw[NativeKey]
	if !ok {
		return nil, nil
	}
	content.Raw = maps.Clone(content.Raw)
	delete(content.Raw, NativeKey)
	// In process it's the connector's Native; it may also have been through JSON already.
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("failed to encode native event: %w", err)
	}
	var n struct {
		Type    string          `json:"type"`
		Content json.RawMessage `json:"content"`
	}
	if err = json.Unmarshal(encoded, &n); err != nil {
		return nil, fmt.Errorf("invalid native event: %w", err)
	}
	if n.Type == "" || len(n.Content) == 0 {
		return nil, fmt.Errorf("native event without a type or content: %s", encoded)
	}
	return &store.Native{Type: n.Type, Content: string(n.Content)}, nil
}
