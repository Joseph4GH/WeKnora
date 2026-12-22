package atlassian

import (
	"encoding/json"
	"fmt"
	"strings"
)

// adfToMarkdown converts a Jira Cloud rich-text description into Markdown.
// Jira REST API v3 returns descriptions as Atlassian Document Format (ADF)
// JSON objects; older deployments return plain strings, which pass through.
func adfToMarkdown(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	var plain string
	if err := json.Unmarshal(raw, &plain); err == nil {
		return strings.TrimSpace(plain)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return ""
	}
	return strings.TrimSpace(renderADFNode(doc, 0))
}

func adfChildren(node map[string]any) []map[string]any {
	raw, ok := node["content"].([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if child, ok := item.(map[string]any); ok {
			out = append(out, child)
		}
	}
	return out
}

func adfAttr(node map[string]any, name string) any {
	attrs, ok := node["attrs"].(map[string]any)
	if !ok {
		return nil
	}
	return attrs[name]
}

func adfAttrString(node map[string]any, name string) string {
	if value, ok := adfAttr(node, name).(string); ok {
		return value
	}
	return ""
}

func renderADFNode(node map[string]any, depth int) string {
	nodeType, _ := node["type"].(string)
	switch nodeType {
	case "doc":
		return renderADFBlocks(adfChildren(node), depth)
	case "paragraph":
		return renderADFInline(adfChildren(node)) + "\n\n"
	case "heading":
		level := 1
		if n, ok := adfAttr(node, "level").(float64); ok && n >= 1 && n <= 6 {
			level = int(n)
		}
		return strings.Repeat("#", level) + " " + renderADFInline(adfChildren(node)) + "\n\n"
	case "bulletList":
		return renderADFList(adfChildren(node), false, depth)
	case "orderedList":
		return renderADFList(adfChildren(node), true, depth)
	case "listItem":
		return renderADFBlocks(adfChildren(node), depth+1)
	case "codeBlock":
		language := adfAttrString(node, "language")
		var body strings.Builder
		for _, child := range adfChildren(node) {
			if text, ok := child["text"].(string); ok {
				body.WriteString(text)
			}
		}
		return "```" + language + "\n" + strings.TrimRight(body.String(), "\n") + "\n```\n\n"
	case "blockquote":
		inner := strings.TrimSpace(renderADFBlocks(adfChildren(node), depth))
		lines := strings.Split(inner, "\n")
		for i, line := range lines {
			lines[i] = "> " + line
		}
		return strings.Join(lines, "\n") + "\n\n"
	case "rule":
		return "---\n\n"
	case "panel", "expand":
		title := adfAttrString(node, "title")
		inner := renderADFBlocks(adfChildren(node), depth)
		if title != "" {
			return "**" + title + "**\n\n" + inner
		}
		return inner
	case "table":
		return renderADFTable(adfChildren(node)) + "\n"
	case "mediaSingle", "mediaGroup":
		return renderADFMedia(adfChildren(node)) + "\n\n"
	case "hardBreak":
		return "\n"
	case "text":
		text, _ := node["text"].(string)
		return strings.TrimSpace(text)
	case "mention":
		if text := adfAttrString(node, "text"); text != "" {
			return "@" + strings.TrimPrefix(text, "@")
		}
		return "@" + adfAttrString(node, "id")
	case "emoji":
		if text := adfAttrString(node, "text"); text != "" {
			return text
		}
		return adfAttrString(node, "shortName")
	case "inlineCard":
		if target := adfAttrString(node, "url"); target != "" {
			return target
		}
		return ""
	case "status":
		if text := adfAttrString(node, "text"); text != "" {
			return "`" + text + "`"
		}
		return ""
	default:
		return renderADFBlocks(adfChildren(node), depth)
	}
}

func renderADFBlocks(nodes []map[string]any, depth int) string {
	var out strings.Builder
	for _, node := range nodes {
		out.WriteString(renderADFNode(node, depth))
	}
	return out.String()
}

func renderADFList(items []map[string]any, ordered bool, depth int) string {
	var out strings.Builder
	index := 1
	indent := strings.Repeat("  ", depth)
	for _, item := range items {
		if itemType, _ := item["type"].(string); itemType != "listItem" {
			out.WriteString(renderADFNode(item, depth))
			continue
		}
		prefix := "- "
		if ordered {
			prefix = fmt.Sprintf("%d. ", index)
			index++
		}
		body := strings.TrimSpace(renderADFBlocks(adfChildren(item), depth+1))
		lines := strings.Split(body, "\n")
		out.WriteString(indent + prefix + strings.TrimSpace(lines[0]) + "\n")
		for _, line := range lines[1:] {
			if strings.TrimSpace(line) == "" {
				continue
			}
			out.WriteString(indent + "  " + strings.TrimSpace(line) + "\n")
		}
	}
	out.WriteString("\n")
	return out.String()
}

func renderADFInline(nodes []map[string]any) string {
	var out strings.Builder
	for _, node := range nodes {
		nodeType, _ := node["type"].(string)
		switch nodeType {
		case "text":
			text, _ := node["text"].(string)
			out.WriteString(applyADFMarks(text, node["marks"]))
		case "hardBreak":
			out.WriteString("\n")
		case "mention", "emoji", "inlineCard", "status", "date":
			out.WriteString(renderADFNode(node, 0))
		default:
			out.WriteString(renderADFInline(adfChildren(node)))
		}
	}
	return strings.TrimSpace(out.String())
}

func applyADFMarks(text string, marksRaw any) string {
	marks, ok := marksRaw.([]any)
	if !ok {
		return text
	}
	for _, markRaw := range marks {
		mark, ok := markRaw.(map[string]any)
		if !ok {
			continue
		}
		markType, _ := mark["type"].(string)
		switch markType {
		case "strong":
			text = "**" + text + "**"
		case "em":
			text = "*" + text + "*"
		case "code":
			text = "`" + text + "`"
		case "strike":
			text = "~~" + text + "~~"
		case "link":
			if href := adfAttrString(mark, "href"); href != "" {
				text = "[" + text + "](" + href + ")"
			}
		}
	}
	return text
}

func renderADFTable(rows []map[string]any) string {
	var lines []string
	headerDone := false
	for _, row := range rows {
		if rowType, _ := row["type"].(string); rowType != "tableRow" {
			continue
		}
		cells := adfChildren(row)
		values := make([]string, 0, len(cells))
		for _, cell := range cells {
			cellText := strings.TrimSpace(renderADFBlocks(adfChildren(cell), 0))
			cellText = strings.ReplaceAll(cellText, "\n", "<br>")
			cellText = strings.ReplaceAll(cellText, "|", "\\|")
			values = append(values, cellText)
		}
		if len(values) == 0 {
			continue
		}
		lines = append(lines, "| "+strings.Join(values, " | ")+" |")
		if !headerDone {
			separators := make([]string, len(values))
			for i := range separators {
				separators[i] = "---"
			}
			lines = append(lines, "| "+strings.Join(separators, " | ")+" |")
			headerDone = true
		}
	}
	return strings.Join(lines, "\n")
}

func renderADFMedia(nodes []map[string]any) string {
	var out strings.Builder
	for _, node := range nodes {
		if nodeType, _ := node["type"].(string); nodeType != "media" {
			continue
		}
		if target := adfAttrString(node, "url"); target != "" {
			filename := adfAttrString(node, "alt")
			out.WriteString("![" + filename + "](" + target + ")\n")
			continue
		}
		if id := adfAttrString(node, "id"); id != "" {
			out.WriteString("[media " + id + "]\n")
		}
	}
	return out.String()
}
