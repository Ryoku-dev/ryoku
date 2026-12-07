package responses

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// maxImageBytes caps one decoded picture; no provider takes larger.
const maxImageBytes = 32 << 20

// decoder builds the neutral form of one request.
type decoder struct {
	msgs         []llm.Message
	neutralTools []llm.Tool
	custom       map[string]bool
	spaces       map[string]spaced
	// calls maps a call id to the neutral name of the tool it called, so a
	// tool output can say which tool answered.
	calls  map[string]string
	extras map[string]json.RawMessage
	native []string
	lossy  []string
}

func newDecoder() *decoder {
	return &decoder{custom: map[string]bool{}, spaces: map[string]spaced{}, calls: map[string]string{}}
}

// need records something only a Responses provider can honour.
func (d *decoder) need(why string) {
	d.native = appendOnce(d.native, why)
}

// lose records something a translated request leaves out.
func (d *decoder) lose(what string) {
	d.lossy = appendOnce(d.lossy, what)
}

func appendOnce(list []string, s string) []string {
	for _, have := range list {
		if have == s {
			return list
		}
	}
	return append(list, s)
}

// extra keeps a small Responses setting for a Responses provider.
func (d *decoder) extra(name string, raw json.RawMessage) {
	if isNullOrAbsent(raw) {
		return
	}
	if d.extras == nil {
		d.extras = map[string]json.RawMessage{}
	}
	d.extras[extraPrefix+name] = raw
}

type itemHead struct {
	Type string `json:"type"`
	Role string `json:"role"`
}

type messageItem struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

type part struct {
	Type     string `json:"type"`
	Text     string `json:"text"`
	Refusal  string `json:"refusal"`
	ImageURL string `json:"image_url"`
	FileID   string `json:"file_id"`
	FileData string `json:"file_data"`
	FileURL  string `json:"file_url"`
	Filename string `json:"filename"`
}

type functionCallItem struct {
	CallID    string `json:"call_id"`
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	Arguments string `json:"arguments"`
}

type customCallItem struct {
	CallID string `json:"call_id"`
	Name   string `json:"name"`
	Input  string `json:"input"`
}

type callOutputItem struct {
	ID     string          `json:"id"`
	CallID string          `json:"call_id"`
	Output json.RawMessage `json:"output"`
}

type reasoningItem struct {
	ID               string `json:"id"`
	Summary          []part `json:"summary"`
	Content          []part `json:"content"`
	EncryptedContent string `json:"encrypted_content"`
}

type localShellCallItem struct {
	CallID string          `json:"call_id"`
	Action json.RawMessage `json:"action"`
}

// input reads input: a string (one user message) or a list of items.
func (d *decoder) input(raw json.RawMessage) *proto.Problem {
	if isNullOrAbsent(raw) {
		return nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		d.msgs = append(d.msgs, llm.Message{Role: llm.RoleUser, Content: text})
		return nil
	}
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return invalid("The field input must be a string or a list of items.")
	}
	for i, item := range items {
		if p := d.item(item); p != nil {
			if p.Message == "" {
				p.Message = fmt.Sprintf("Input item %d could not be read.", i)
			}
			return p
		}
	}
	return nil
}

func (d *decoder) item(raw json.RawMessage) *proto.Problem {
	var head itemHead
	if json.Unmarshal(raw, &head) != nil {
		return invalid("")
	}
	kind := head.Type
	if kind == "" && head.Role != "" {
		kind = "message"
	}
	switch kind {
	case "message":
		var m messageItem
		if json.Unmarshal(raw, &m) != nil {
			return invalid("")
		}
		return d.message(m)
	case "function_call":
		var c functionCallItem
		if json.Unmarshal(raw, &c) != nil || c.CallID == "" || c.Name == "" {
			return invalid("A function_call item needs a call_id and a name.")
		}
		name := d.toolName(c.Namespace, c.Name)
		d.call(llm.ToolCall{ID: c.CallID, Name: name, Arguments: c.Arguments})
	case "custom_tool_call":
		var c customCallItem
		if json.Unmarshal(raw, &c) != nil || c.CallID == "" || c.Name == "" {
			return invalid("A custom_tool_call item needs a call_id and a name.")
		}
		d.call(llm.ToolCall{ID: c.CallID, Name: c.Name, Arguments: c.Input})
	case "function_call_output", "custom_tool_call_output", "local_shell_call_output":
		var o callOutputItem
		if json.Unmarshal(raw, &o) != nil {
			return invalid(fmt.Sprintf("A %s item could not be read.", kind))
		}
		id := o.CallID
		if id == "" {
			id = o.ID
		}
		if id == "" {
			return invalid(fmt.Sprintf("A %s item needs a call_id.", kind))
		}
		return d.output(id, o.Output)
	case "local_shell_call":
		var c localShellCallItem
		if json.Unmarshal(raw, &c) != nil || c.CallID == "" {
			return invalid("A local_shell_call item needs a call_id.")
		}
		d.call(llm.ToolCall{ID: c.CallID, Name: "local_shell", Arguments: string(c.Action)})
	case "reasoning":
		var r reasoningItem
		if json.Unmarshal(raw, &r) != nil {
			return invalid("A reasoning item could not be read.")
		}
		d.reasoning(r)
	case "item_reference":
		d.need("item_reference: an item stored with the provider")
	case "compaction", "compaction_summary":
		d.need("compaction: earlier turns the provider compacted and sealed")
		d.placeholder(llm.RoleUser, "[earlier conversation left out: the provider compacted and sealed it]")
	case "":
		return invalid("An input item has no type.")
	default:
		// A built-in tool's call or result, or an item type newer than this
		// codec: the provider ran it, so a translated model sees a note.
		label := strings.ReplaceAll(kind, "_", " ")
		d.lose(kind + " items")
		role := llm.RoleAssistant
		if strings.HasSuffix(kind, "_output") || strings.HasSuffix(kind, "_response") {
			role = llm.RoleUser
		}
		d.placeholder(role, "["+label+" left out: the answering model cannot read it]")
	}
	return nil
}

// assistant is the assistant message the next assistant item joins: the last
// message when it is an assistant's that has not yet called tools, a new one
// otherwise. Responses splits one assistant turn into reasoning, message and
// call items; the neutral form keeps a turn in one message.
func (d *decoder) assistant() *llm.Message {
	if n := len(d.msgs); n > 0 && d.msgs[n-1].Role == llm.RoleAssistant && len(d.msgs[n-1].ToolCalls) == 0 {
		return &d.msgs[n-1]
	}
	d.msgs = append(d.msgs, llm.Message{Role: llm.RoleAssistant})
	return &d.msgs[len(d.msgs)-1]
}

func (d *decoder) call(c llm.ToolCall) {
	d.calls[c.ID] = c.Name
	if n := len(d.msgs); n > 0 && d.msgs[n-1].Role == llm.RoleAssistant {
		d.msgs[n-1].ToolCalls = append(d.msgs[n-1].ToolCalls, c)
		return
	}
	d.msgs = append(d.msgs, llm.Message{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{c}})
}

func (d *decoder) reasoning(r reasoningItem) {
	var texts []string
	for _, s := range r.Summary {
		if s.Text != "" {
			texts = append(texts, s.Text)
		}
	}
	if len(texts) == 0 {
		for _, c := range r.Content {
			if c.Text != "" {
				texts = append(texts, c.Text)
			}
		}
	}
	block := llm.Thinking{Text: strings.Join(texts, "\n\n"), Signature: sealReasoning(r.ID, r.EncryptedContent)}
	if block.Text == "" && block.Signature == "" {
		return
	}
	m := d.assistant()
	m.Thinking = append(m.Thinking, block)
}

func (d *decoder) placeholder(role llm.Role, text string) {
	if role == llm.RoleAssistant {
		joinText(d.assistant(), text)
		return
	}
	d.msgs = append(d.msgs, llm.Message{Role: role, Content: text})
}

func joinText(m *llm.Message, text string) {
	if m.Content == "" {
		m.Content = text
		return
	}
	m.Content += "\n\n" + text
}

func (d *decoder) message(m messageItem) *proto.Problem {
	var role llm.Role
	switch m.Role {
	case "user":
		role = llm.RoleUser
	case "assistant":
		role = llm.RoleAssistant
	case "system", "developer":
		role = llm.RoleSystem
	default:
		return invalid(fmt.Sprintf("An input message has the role %q, which is not one of user, assistant, system or developer.", m.Role))
	}
	text, images, p := d.content(m.Content)
	if p != nil {
		return p
	}
	if role == llm.RoleAssistant {
		a := d.assistant()
		if text != "" {
			joinText(a, text)
		}
		return nil
	}
	d.msgs = append(d.msgs, llm.Message{Role: role, Content: text, Images: images})
	return nil
}

// output reads a tool's output: a string, or a list of text, image and file
// parts.
func (d *decoder) output(callID string, raw json.RawMessage) *proto.Problem {
	msg := llm.Message{Role: llm.RoleTool, ToolCallID: callID, Name: d.calls[callID]}
	text, images, p := d.content(raw)
	if p != nil {
		return p
	}
	msg.Content, msg.Images = text, images
	d.msgs = append(d.msgs, msg)
	return nil
}

// content reads message or output content: a string or a list of parts.
func (d *decoder) content(raw json.RawMessage) (string, []llm.Image, *proto.Problem) {
	if isNullOrAbsent(raw) {
		return "", nil, nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text, nil, nil
	}
	var parts []part
	if json.Unmarshal(raw, &parts) != nil {
		return "", nil, invalid("Message content must be a string or a list of parts.")
	}
	var b strings.Builder
	var images []llm.Image
	add := func(s string) {
		if s == "" {
			return
		}
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(s)
	}
	for _, pt := range parts {
		switch pt.Type {
		case "input_text", "output_text", "text", "summary_text", "reasoning_text":
			add(pt.Text)
		case "refusal":
			add(pt.Refusal)
		case "input_image":
			img, note, p := d.image(pt)
			if p != nil {
				return "", nil, p
			}
			if note != "" {
				add(note)
			} else {
				images = append(images, img)
			}
		case "input_file":
			add(d.file(pt))
		default:
			d.lose(pt.Type + " content")
			add("[" + strings.ReplaceAll(pt.Type, "_", " ") + " left out: the answering model cannot read it]")
		}
	}
	return b.String(), images, nil
}

// image reads an input_image. A data URL becomes a neutral image; a picture
// the neutral form cannot carry becomes a note.
func (d *decoder) image(pt part) (llm.Image, string, *proto.Problem) {
	switch {
	case strings.HasPrefix(pt.ImageURL, "data:"):
		img, p := dataImage(pt.ImageURL)
		return img, "", p
	case pt.ImageURL != "":
		d.lose("images given by URL")
		return llm.Image{}, "[image at " + pt.ImageURL + " left out: the answering model cannot fetch it]", nil
	case pt.FileID != "":
		d.need("input_image file_id: an image stored with the provider")
		return llm.Image{}, "[stored image " + pt.FileID + " left out]", nil
	}
	return llm.Image{}, "", invalid("An input_image has neither an image_url nor a file_id.")
}

func dataImage(url string) (llm.Image, *proto.Problem) {
	meta, data, ok := strings.Cut(strings.TrimPrefix(url, "data:"), ",")
	mime, enc, _ := strings.Cut(meta, ";")
	if !ok || enc != "base64" || !strings.HasPrefix(mime, "image/") {
		return llm.Image{}, invalid("An input_image data URL must be a base64 image.")
	}
	if base64.StdEncoding.DecodedLen(len(data)) > maxImageBytes {
		return llm.Image{}, &proto.Problem{Status: 413, Code: proto.CodeTooLarge, Message: "An input image is larger than 32 MiB."}
	}
	bytes, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return llm.Image{}, invalid("An input_image data URL is not valid base64.")
	}
	return llm.Image{Mime: mime, Data: bytes}, nil
}

// file notes an input_file: the neutral form carries no documents.
func (d *decoder) file(pt part) string {
	name := pt.Filename
	if name == "" {
		name = "a file"
	}
	switch {
	case pt.FileID != "":
		d.need("input_file file_id: a file stored with the provider")
		return "[stored file " + pt.FileID + " left out]"
	case pt.FileURL != "":
		d.lose("attached files")
		return "[file at " + pt.FileURL + " left out: the answering model cannot read it]"
	}
	d.lose("attached files")
	return "[attached file " + name + " left out: the answering model cannot read it]"
}
