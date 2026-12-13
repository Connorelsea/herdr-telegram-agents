package telegram

import (
	"encoding/json"
	"testing"

	"github.com/go-telegram/bot/models"
)

// richPaste is a rich message as Telegram delivers it: blocks, no text.
const richPaste = `{"blocks":[
 {"type":"heading","size":2,"text":"Status"},
 {"type":"paragraph","text":["Pick up the ",{"type":"bold","text":"design review"}," plan with ",{"type":"code","text":"npm run dev"},"."]},
 {"type":"list","items":[
  {"label":"1.","blocks":[{"type":"paragraph","text":"First"}]},
  {"label":"2.","blocks":[{"type":"paragraph","text":["Second ",{"type":"url","text":"docs","url":"https://example.com"}]},
    {"type":"list","items":[{"label":"•","blocks":[{"type":"paragraph","text":"nested"}]}]}]}
 ]},
 {"type":"pre","language":"go","text":"x := 1\n"},
 {"type":"table","cells":[[{"text":"a","is_header":true,"align":"left","valign":"top"},{"text":"b","is_header":true,"align":"left","valign":"top"}],[{"text":"1","align":"left","valign":"top"},{"text":"2","align":"left","valign":"top"}]]},
 {"type":"blockquote","blocks":[{"type":"paragraph","text":"quoted"}]}
]}`

const richPasteMarkdown = "## Status\n\n" +
	"Pick up the **design review** plan with `npm run dev`.\n\n" +
	"1. First\n2. Second [docs](https://example.com)\n   - nested\n\n" +
	"```go\nx := 1\n```\n\n" +
	"| a | b |\n| --- | --- |\n| 1 | 2 |\n\n" +
	"> quoted"

func parseRich(t *testing.T, src string) *models.RichMessage {
	t.Helper()
	var rm models.RichMessage
	if err := json.Unmarshal([]byte(src), &rm); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return &rm
}

func TestRichMarkdown(t *testing.T) {
	if got := richMarkdown(parseRich(t, richPaste)); got != richPasteMarkdown {
		t.Fatalf("markdown =\n%s\nwant\n%s", got, richPasteMarkdown)
	}
	if got := richMarkdown(nil); got != "" {
		t.Fatalf("nil rich message = %q", got)
	}
}
