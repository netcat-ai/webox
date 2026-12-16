package sender

import (
	"strings"
	"testing"
)

func TestShellQuoteSingle(t *testing.T) {
	if got := shellQuoteSingle("a'b"); got != `'a'"'"'b'` {
		t.Fatalf("unexpected quote: %s", got)
	}
}

func TestOpenChatUsesFirstSearchResultWithoutCoordinateFocus(t *testing.T) {
	script := openChatScript("query")
	if !strings.Contains(script, "key --clearmodifiers ctrl+f") ||
		!strings.Contains(script, "set_clip 'query'; paste_clip; sleep 1.8") ||
		!strings.Contains(script, "key --clearmodifiers Return; sleep 1.5") {
		t.Fatalf("unexpected script: %s", script)
	}
	for _, forbidden := range []string{"Escape", "Down", "getwindowgeometry", "mousemove", "click"} {
		if strings.Contains(script, forbidden) {
			t.Fatalf("script contains %q", forbidden)
		}
	}
}

func TestSendReturnsToContacts(t *testing.T) {
	script := sendItemsScript("target", []preparedItem{{Kind: "text", Text: "message"}})
	if strings.LastIndex(script, "key --clearmodifiers Return") >= strings.LastIndex(script, "key --clearmodifiers ctrl+2") {
		t.Fatal("send does not return to contacts")
	}
}

func TestSendItemsSendsEveryItemSeparately(t *testing.T) {
	script := sendItemsScript("target", []preparedItem{
		{Kind: "text", Text: "message"},
		{Kind: "image", Path: "/tmp/image.png", ContentType: "image/png"},
		{Kind: "file", Path: "/tmp/report.pdf"},
	})
	for _, required := range []string{
		"set_clip 'bWVzc2FnZQ=='",
		"xclip -selection clipboard -target 'image/png' -loops 5 -i '/tmp/image.png'",
		"xclip -selection clipboard -target text/uri-list -loops 5 -i",
		"paste_clip", "key --clearmodifiers Return", "key --clearmodifiers ctrl+2",
	} {
		if !strings.Contains(script, required) {
			t.Fatalf("script does not contain %q: %s", required, script)
		}
	}
	if strings.Count(script, "xdotool key --clearmodifiers Return") != 4 {
		t.Fatalf("expected one search selection and one send per item: %s", script)
	}
	if strings.Count(script, "xdotool key --clearmodifiers Return; sleep 0.7") != 3 {
		t.Fatalf("each item was not submitted separately: %s", script)
	}
	if strings.Count(script, "xdotool key --clearmodifiers ctrl+2") != 1 {
		t.Fatalf("expected one return to contacts: %s", script)
	}
	for _, forbidden := range []string{"ctrl+l", "file_x", "send_x", "getwindowgeometry", "mousemove", "click"} {
		if strings.Contains(script, forbidden) {
			t.Fatalf("script contains media-specific coordinate action %q", forbidden)
		}
	}
}

func TestUIPreludeDoesNotDependOnWindowGeometry(t *testing.T) {
	script := strings.Join(uiScriptPrelude(), "; ")
	for _, forbidden := range []string{"getwindowgeometry", "mousemove", "click"} {
		if strings.Contains(script, forbidden) {
			t.Fatalf("script contains %q", forbidden)
		}
	}
}
