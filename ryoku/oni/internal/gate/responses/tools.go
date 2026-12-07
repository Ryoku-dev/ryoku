package responses

import (
	"encoding/json"
	"fmt"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// namespaceSeparator joins a namespace and a tool's own name into one neutral
// name. Every provider accepts letters, digits, underscores and hyphens in a
// tool name, and no other separator is safe everywhere.
const namespaceSeparator = "__"

type toolSpec struct {
	Type        string            `json:"type"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Parameters  json.RawMessage   `json:"parameters"`
	Format      json.RawMessage   `json:"format"`
	Tools       []json.RawMessage `json:"tools"`
}

// builtinTools are the tools the provider runs or defines itself. Another
// provider cannot honour them, so a translated request leaves them out.
var builtinTools = map[string]string{
	"web_search":            "the web search tool",
	"web_search_preview":    "the web search tool",
	"web_search_2025_08_26": "the web search tool",
	"tool_search":           "the tool search tool",
	"file_search":           "the file search tool",
	"code_interpreter":      "the code interpreter tool",
	"image_generation":      "the image generation tool",
	"local_shell":           "the local shell tool",
	"shell":                 "the shell tool",
	"apply_patch":           "the built-in apply_patch tool",
	"mcp":                   "a remote MCP server",
	"computer_use_preview":  "the computer use tool",
	"computer_use":          "the computer use tool",
}

// tools reads the tool list into neutral tools.
func (d *decoder) tools(raws []json.RawMessage) *proto.Problem {
	for _, raw := range raws {
		var t toolSpec
		if json.Unmarshal(raw, &t) != nil {
			return invalid("A tool in tools could not be read.")
		}
		switch t.Type {
		case "function", "custom":
			if p := d.tool(t, ""); p != nil {
				return p
			}
		case "namespace":
			if t.Name == "" {
				return invalid("A namespace in tools has no name.")
			}
			for _, inner := range t.Tools {
				var it toolSpec
				if json.Unmarshal(inner, &it) != nil {
					return invalid(fmt.Sprintf("A tool in the namespace %s could not be read.", t.Name))
				}
				switch it.Type {
				case "function", "custom":
					if p := d.tool(it, t.Name); p != nil {
						return p
					}
				default:
					d.lose(toolLabel(it.Type))
				}
			}
		case "":
			return invalid("A tool in tools has no type.")
		default:
			d.lose(toolLabel(t.Type))
		}
	}
	return nil
}

func toolLabel(kind string) string {
	if label, ok := builtinTools[kind]; ok {
		return label
	}
	return "the " + kind + " tool"
}

func (d *decoder) tool(t toolSpec, namespace string) *proto.Problem {
	if t.Name == "" {
		return invalid("A tool in tools has no name.")
	}
	name := d.toolName(namespace, t.Name)
	tool := llm.Tool{Kind: llm.ToolFunction, Name: name, Description: t.Description}
	if t.Type == "custom" {
		tool.Kind = llm.ToolCustom
		if !isNullOrAbsent(t.Format) {
			tool.Format = t.Format
		}
		d.custom[name] = true
	} else if !isNullOrAbsent(t.Parameters) {
		tool.Parameters = t.Parameters
	}
	d.neutralTools = append(d.neutralTools, tool)
	return nil
}

// toolName is the neutral name of a tool, recording a namespaced one so the
// Responder can name its calls the client's way.
func (d *decoder) toolName(namespace, name string) string {
	if namespace == "" {
		return name
	}
	full := namespace + namespaceSeparator + name
	d.spaces[full] = spaced{namespace: namespace, name: name}
	return full
}

type choiceSpec struct {
	Type      string `json:"type"`
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	Mode      string `json:"mode"`
}

// toolChoice reads tool_choice: a mode, a named function or custom tool, an
// allowed-tools list (kept as its mode), or a built-in tool.
func (d *decoder) toolChoice(raw json.RawMessage) (string, *proto.Problem) {
	if isNullOrAbsent(raw) {
		return "", nil
	}
	var mode string
	if json.Unmarshal(raw, &mode) == nil {
		switch mode {
		case "auto", "none", "required":
			return mode, nil
		}
		return "", invalid(fmt.Sprintf("The tool_choice %q is not one of auto, none or required.", mode))
	}
	var c choiceSpec
	if json.Unmarshal(raw, &c) != nil {
		return "", invalid("The field tool_choice could not be read.")
	}
	switch c.Type {
	case "function", "custom":
		if c.Name == "" {
			return "", invalid("The tool_choice names no tool.")
		}
		return d.toolName(c.Namespace, c.Name), nil
	case "allowed_tools":
		d.lose("the allowed_tools limit in tool_choice")
		if c.Mode == "required" {
			return llm.ToolChoiceRequired, nil
		}
		return llm.ToolChoiceAuto, nil
	case "":
		return "", invalid("The tool_choice has no type.")
	}
	d.lose("a tool_choice forcing " + toolLabel(c.Type))
	return llm.ToolChoiceAuto, nil
}
