package localmx

import (
	"encoding/json"
	"testing"

	"maunium.net/go/mautrix/event"
)

func TestTakeNative(t *testing.T) {
	extra := map[string]any{"other": 1, NativeKey: Native{Type: "fake/envelope", Content: map[string]string{"text": "hi"}}}
	content := &event.Content{Raw: extra, Parsed: &event.MessageEventContent{MsgType: event.MsgText, Body: "hi"}}
	n, err := takeNative(content)
	if err != nil || n == nil || n.Type != "fake/envelope" || n.Content != `{"text":"hi"}` {
		t.Fatalf("got %+v, %v", n, err)
	}
	raw, err := json.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"body":"hi","msgtype":"m.text","other":1}` {
		t.Fatalf("raw copy: %s", raw)
	}
	if _, ok := extra[NativeKey]; !ok {
		t.Fatal("the connector's map was changed")
	}

	if n, err = takeNative(&event.Content{Raw: map[string]any{"other": 1}}); n != nil || err != nil {
		t.Fatalf("without one: %+v, %v", n, err)
	}
	if _, err = takeNative(&event.Content{Raw: map[string]any{NativeKey: Native{Content: "x"}}}); err == nil {
		t.Fatal("a native form without a type should fail")
	}
}
