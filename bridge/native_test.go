package bridge_test

import (
	"context"
	"testing"
	"time"

	"maunium.net/go/mautrix/bridgev2"
	"maunium.net/go/mautrix/bridgev2/database"
	"maunium.net/go/mautrix/bridgev2/networkid"
	"maunium.net/go/mautrix/event"

	"github.com/cloud-in-a-bottle/bottled-bridge-core/bridge"
	"github.com/cloud-in-a-bottle/bottled-bridge-core/bridgetest"
	"github.com/cloud-in-a-bottle/bottled-bridge-core/localmx"
	"github.com/cloud-in-a-bottle/bottled-bridge-core/store"
)

type fakeEnvelope struct {
	Text   string `json:"text"`
	Ranges []int  `json:"ranges"`
}

func nativeText(msgID networkid.MessageID, body string, ts time.Time) bridgev2.RemoteEvent {
	msg := bridgetest.TextMessage(dmKey(), "alice", msgID, body, ts)
	msg.ConvertMessageFunc = func(_ context.Context, _ *bridgev2.Portal, _ bridgev2.MatrixAPI, data string) (*bridgev2.ConvertedMessage, error) {
		return &bridgev2.ConvertedMessage{Parts: []*bridgev2.ConvertedMessagePart{{
			Type:    event.EventMessage,
			Content: &event.MessageEventContent{MsgType: event.MsgText, Body: data},
			Extra:   map[string]any{localmx.NativeKey: localmx.Native{Type: "fake/envelope", Content: fakeEnvelope{Text: data, Ranges: []int{0, 2}}}},
		}}}, nil
	}
	return msg
}

func editOf(target networkid.MessageID, body string, native *localmx.Native, ts time.Time) bridgev2.RemoteEvent {
	edit := bridgetest.TextMessage(dmKey(), "alice", "", "", ts)
	edit.Type = bridgev2.RemoteEventEdit
	edit.TargetMessage = target
	edit.ConvertEditFunc = func(_ context.Context, _ *bridgev2.Portal, _ bridgev2.MatrixAPI, existing []*database.Message, _ string) (*bridgev2.ConvertedEdit, error) {
		part := &bridgev2.ConvertedEditPart{
			Part: existing[0], Type: event.EventMessage, Content: &event.MessageEventContent{MsgType: event.MsgText, Body: body},
		}
		if native != nil {
			part.TopLevelExtra = map[string]any{localmx.NativeKey: *native}
		}
		return &bridgev2.ConvertedEdit{ModifiedParts: []*bridgev2.ConvertedEditPart{part}}, nil
	}
	return edit
}

func exportedNatives(t *testing.T, h *bridgetest.Harness) map[string]*store.Native {
	t.Helper()
	out := map[string]*store.Native{}
	if err := h.Store.ExportMessages(h.Ctx, func(m store.ExportMessage) error {
		out[m.RemoteID] = m.Native
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// The connector's original is kept beside the Matrix event, and export gives the one behind each message's current
// content.
func TestNativeEventsAreKept(t *testing.T) {
	h := bridgetest.New(t)
	at := func(s int64) time.Time { return time.UnixMilli(1_700_000_000_000 + s*1000) }
	h.Queue(nativeText("m1", "hello", at(0)))
	h.Queue(nativeText("m2", "second", at(1)))
	h.Queue(nativeText("m3", "third", at(2)))
	h.Queue(bridgetest.TextMessage(dmKey(), "alice", "m4", "no native", at(3)))
	h.Queue(editOf("m2", "second, edited", &localmx.Native{Type: "fake/envelope", Content: fakeEnvelope{Text: "second, edited"}}, at(4)))
	h.Queue(editOf("m3", "third, edited", nil, at(5)))

	natives := exportedNatives(t, h)
	if n := natives["m1"]; n == nil || n.Type != "fake/envelope" || n.Content != `{"text":"hello","ranges":[0,2]}` {
		t.Fatalf("m1: %+v", n)
	}
	if n := natives["m2"]; n == nil || n.Content != `{"text":"second, edited","ranges":null}` {
		t.Fatalf("edited m2 should have its edit's original: %+v", n)
	}
	if n := natives["m3"]; n != nil {
		t.Fatalf("m3's edit had no original, so its first version's would be stale: %+v", n)
	}
	if n := natives["m4"]; n != nil {
		t.Fatalf("m4: %+v", n)
	}
	if msgs := h.Messages(dmKey()); len(msgs) != 4 || msgs[0].Body != "hello" {
		t.Fatalf("unexpected messages: %+v", msgs)
	}
}

// An imported edited message goes in as its first version plus edits; the network's form describes the current one.
func TestImportedNativeEvents(t *testing.T) {
	h := bridgetest.New(t)
	at := func(s int64) time.Time { return time.UnixMilli(1_700_000_000_000 + s*1000) }
	native := map[string]any{localmx.NativeKey: localmx.Native{Type: "fake/item", Content: fakeEnvelope{Text: "second"}}}
	plain := importedText("alice", "i1", "plain", at(0))
	plain.Parts[0].Extra = native
	edited := importedText("alice", "i2", "second", at(20))
	edited.Revisions = []bridge.ImportedRevision{{Timestamp: at(10), Content: &event.MessageEventContent{MsgType: event.MsgText, Body: "first"}}}
	edited.Parts[0].Extra = native
	if _, err := h.Svc.ImportChat(h.Ctx, dmKey(), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Svc.ImportMessages(h.Ctx, dmKey(), []*bridge.ImportedMessage{plain, edited}); err != nil {
		t.Fatal(err)
	}
	natives := exportedNatives(t, h)
	for _, id := range []string{"i1", "i2"} {
		if n := natives[id]; n == nil || n.Type != "fake/item" {
			t.Fatalf("%s: %+v", id, n)
		}
	}
}
