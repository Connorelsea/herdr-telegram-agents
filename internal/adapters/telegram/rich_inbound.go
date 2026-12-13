package telegram

import (
	"strconv"
	"strings"

	"github.com/go-telegram/bot/models"
)

// An operator's message can itself be a rich message: pasting text copied
// from a rich post (an agent's reply) sends one, and Telegram then delivers
// the content as rich_message blocks with no text field. richMarkdown turns
// those blocks back into the Markdown an agent reads as a prompt. It aims
// for faithful text, not a round trip: media, buttons and anchors, which a
// prompt cannot carry, become a short placeholder or nothing.

// richMarkdown renders an incoming rich message as Markdown; "" when it
// holds no text at all.
func richMarkdown(rm *models.RichMessage) string {
	if rm == nil {
		return ""
	}
	return strings.TrimSpace(richBlocks(rm.Blocks))
}

// richBlocks renders blocks as paragraphs separated by a blank line.
func richBlocks(blocks []models.RichBlock) string {
	parts := make([]string, 0, len(blocks))
	for _, b := range blocks {
		if s := strings.TrimRight(richBlock(b), "\n"); strings.TrimSpace(s) != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n\n")
}

func richBlock(b models.RichBlock) string {
	switch {
	case b.RichBlockParagraph != nil:
		return richInline(b.RichBlockParagraph.Text, false)
	case b.RichBlockSectionHeading != nil:
		size := min(max(b.RichBlockSectionHeading.Size, 1), 6)
		return strings.Repeat("#", size) + " " + richInline(b.RichBlockSectionHeading.Text, false)
	case b.RichBlockPreformatted != nil:
		return "```" + b.RichBlockPreformatted.Language + "\n" + strings.TrimRight(richInline(b.RichBlockPreformatted.Text, true), "\n") + "\n```"
	case b.RichBlockFooter != nil:
		return richInline(b.RichBlockFooter.Text, false)
	case b.RichBlockDivider != nil:
		return "---"
	case b.RichBlockMathematicalExpression != nil:
		return "$$" + b.RichBlockMathematicalExpression.Expression + "$$"
	case b.RichBlockList != nil:
		return richList(b.RichBlockList.Items)
	case b.RichBlockBlockQuotation != nil:
		return richQuote(richBlocks(b.RichBlockBlockQuotation.Blocks), b.RichBlockBlockQuotation.Credit)
	case b.RichBlockExpandableBlockQuotation != nil:
		return richQuote(richInline(b.RichBlockExpandableBlockQuotation.Text, false), b.RichBlockExpandableBlockQuotation.Credit)
	case b.RichBlockPullQuotation != nil:
		return richQuote(richInline(b.RichBlockPullQuotation.Text, false), b.RichBlockPullQuotation.Credit)
	case b.RichBlockTable != nil:
		return richTable(b.RichBlockTable)
	case b.RichBlockDetails != nil:
		return joinBlocks(richInline(b.RichBlockDetails.Summary, false), richBlocks(b.RichBlockDetails.Blocks))
	case b.RichBlockCollage != nil:
		return joinBlocks(richBlocks(b.RichBlockCollage.Blocks), richCaption(b.RichBlockCollage.Caption))
	case b.RichBlockSlideshow != nil:
		return joinBlocks(richBlocks(b.RichBlockSlideshow.Blocks), richCaption(b.RichBlockSlideshow.Caption))
	case b.RichBlockPhoto != nil:
		return richMedia("photo", b.RichBlockPhoto.Caption)
	case b.RichBlockVideo != nil:
		return richMedia("video", b.RichBlockVideo.Caption)
	case b.RichBlockAnimation != nil:
		return richMedia("animation", b.RichBlockAnimation.Caption)
	case b.RichBlockAudio != nil:
		return richMedia("audio", b.RichBlockAudio.Caption)
	case b.RichBlockDocument != nil:
		return richMedia("document", b.RichBlockDocument.Caption)
	case b.RichBlockVoiceNote != nil:
		return richMedia("voice note", b.RichBlockVoiceNote.Caption)
	case b.RichBlockMap != nil:
		return richMedia("map", b.RichBlockMap.Caption)
	default:
		// Anchors, buttons, thinking placeholders and block types newer
		// than this code carry nothing a prompt needs.
		return ""
	}
}

func joinBlocks(parts ...string) string {
	kept := parts[:0]
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, "\n\n")
}

func richCaption(c *models.RichBlockCaption) string {
	if c == nil {
		return ""
	}
	return richInline(c.Text, false)
}

// richMedia stands in for a media block the prompt cannot carry.
func richMedia(kind string, c *models.RichBlockCaption) string {
	if caption := richCaption(c); caption != "" {
		return "[" + kind + ": " + caption + "]"
	}
	return "[" + kind + "]"
}

func richQuote(body string, credit *models.RichText) string {
	if credit != nil {
		if c := richInline(*credit, false); c != "" {
			body = joinBlocks(body, "— "+c)
		}
	}
	return prefixLines(body, "> ", "> ")
}

// richList renders items one per line, each under its own marker with the
// rest of its content (further paragraphs, nested lists) indented to match.
func richList(items []models.RichBlockListItem) string {
	lines := make([]string, 0, len(items))
	for n, it := range items {
		marker := "-"
		switch {
		case it.HasCheckbox && it.IsChecked:
			marker = "- [x]"
		case it.HasCheckbox:
			marker = "- [ ]"
		case isOrderedLabel(it.Label):
			marker = it.Label
		case it.Value != 0:
			marker = strconv.Itoa(it.Value) + "."
		case it.Type != "" && it.Type != "bullet" && it.Label == "":
			marker = strconv.Itoa(n+1) + "."
		}
		body := richBlocks(it.Blocks)
		// Nested content sits tight under its item, not a blank line away.
		body = strings.ReplaceAll(body, "\n\n", "\n")
		lines = append(lines, prefixLines(body, marker+" ", strings.Repeat(" ", len(marker)+1)))
	}
	return strings.Join(lines, "\n")
}

// isOrderedLabel reports whether a list label is a number or letter marker
// ("1.", "12)", "a.") rather than a bullet glyph or nothing.
func isOrderedLabel(label string) bool {
	if len(label) < 2 {
		return false
	}
	end := label[len(label)-1]
	if end != '.' && end != ')' {
		return false
	}
	for _, r := range label[:len(label)-1] {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return false
		}
	}
	return true
}

func prefixLines(s, first, rest string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		p := rest
		if i == 0 {
			p = first
		}
		lines[i] = strings.TrimRight(p+l, " ")
	}
	return strings.Join(lines, "\n")
}

func richTable(t *models.RichBlockTable) string {
	var sb strings.Builder
	for r, row := range t.Cells {
		sb.WriteString("|")
		for _, cell := range row {
			text := ""
			if cell.Text != nil {
				text = strings.ReplaceAll(richInline(*cell.Text, false), "\n", " ")
			}
			sb.WriteString(" " + strings.ReplaceAll(text, "|", `\|`) + " |")
		}
		sb.WriteString("\n")
		if r == 0 {
			sb.WriteString("|" + strings.Repeat(" --- |", len(row)) + "\n")
		}
	}
	out := strings.TrimRight(sb.String(), "\n")
	if t.Caption != nil {
		out = joinBlocks(out, richInline(*t.Caption, false))
	}
	return out
}

// richInline renders rich text as inline Markdown; plain drops the markup
// and keeps the characters (inside a code block or a code span).
func richInline(rt models.RichText, plain bool) string {
	wrap := func(inner models.RichText, mark string) string {
		s := richInline(inner, plain)
		if plain || strings.TrimSpace(s) == "" {
			return s
		}
		return mark + s + mark
	}
	switch {
	case rt.Type == "":
		if rt.Array == nil {
			return rt.PlainText
		}
		var sb strings.Builder
		for _, part := range rt.Array {
			sb.WriteString(richInline(part, plain))
		}
		return sb.String()
	case rt.RichTextBold != nil:
		return wrap(rt.RichTextBold.Text, "**")
	case rt.RichTextItalic != nil:
		return wrap(rt.RichTextItalic.Text, "*")
	case rt.RichTextStrikethrough != nil:
		return wrap(rt.RichTextStrikethrough.Text, "~~")
	case rt.RichTextCode != nil:
		s := richInline(rt.RichTextCode.Text, true)
		if plain || s == "" {
			return s
		}
		return "`" + s + "`"
	case rt.RichTextURL != nil:
		s := richInline(rt.RichTextURL.Text, plain)
		if plain || s == "" || s == rt.RichTextURL.URL {
			return rt.RichTextURL.URL
		}
		return "[" + s + "](" + rt.RichTextURL.URL + ")"
	case rt.RichTextMathematicalExpression != nil:
		return "$" + rt.RichTextMathematicalExpression.Expression + "$"
	case rt.RichTextCustomEmoji != nil:
		return rt.RichTextCustomEmoji.AlternativeText
	case rt.RichTextButton != nil:
		return richInline(rt.RichTextButton.Button.Text, plain)
	case rt.RichTextUnderline != nil:
		return richInline(rt.RichTextUnderline.Text, plain)
	case rt.RichTextSpoiler != nil:
		return richInline(rt.RichTextSpoiler.Text, plain)
	case rt.RichTextDateTime != nil:
		return richInline(rt.RichTextDateTime.Text, plain)
	case rt.RichTextTextMention != nil:
		return richInline(rt.RichTextTextMention.Text, plain)
	case rt.RichTextSubscript != nil:
		return richInline(rt.RichTextSubscript.Text, plain)
	case rt.RichTextSuperscript != nil:
		return richInline(rt.RichTextSuperscript.Text, plain)
	case rt.RichTextMarked != nil:
		return richInline(rt.RichTextMarked.Text, plain)
	case rt.RichTextEmailAddress != nil:
		return richInline(rt.RichTextEmailAddress.Text, plain)
	case rt.RichTextPhoneNumber != nil:
		return richInline(rt.RichTextPhoneNumber.Text, plain)
	case rt.RichTextBankCardNumber != nil:
		return richInline(rt.RichTextBankCardNumber.Text, plain)
	case rt.RichTextMention != nil:
		return richInline(rt.RichTextMention.Text, plain)
	case rt.RichTextHashtag != nil:
		return richInline(rt.RichTextHashtag.Text, plain)
	case rt.RichTextCashtag != nil:
		return richInline(rt.RichTextCashtag.Text, plain)
	case rt.RichTextBotCommand != nil:
		return richInline(rt.RichTextBotCommand.Text, plain)
	case rt.RichTextAnchorLink != nil:
		return richInline(rt.RichTextAnchorLink.Text, plain)
	case rt.RichTextReference != nil:
		return richInline(rt.RichTextReference.Text, plain)
	case rt.RichTextReferenceLink != nil:
		return richInline(rt.RichTextReferenceLink.Text, plain)
	default:
		return ""
	}
}
