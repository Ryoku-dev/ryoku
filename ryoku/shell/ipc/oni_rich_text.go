package main

import (
	"context"
	"strings"
)

func oniExpandText(ctx context.Context, node oniDBusNode, start, end int32, selected bool) (string, error) {
	remaining := 256
	return oniExpandTextRange(ctx, node, start, end, selected, 0, &remaining)
}

func oniExpandTextRange(ctx context.Context, node oniDBusNode, start, end int32, selected bool, depth int, remaining *int) (string, error) {
	if depth > 32 || *remaining <= 0 {
		return "", errOniContextUnavailable
	}
	*remaining--
	role, err := node.roleID(ctx)
	if err != nil {
		return "", errOniContextUnavailable
	}
	if role == 40 {
		return "", errOniProtectedField
	}
	text, err := node.textRange(ctx, start, end)
	if err != nil || !strings.ContainsRune(text, '\ufffc') {
		return text, err
	}
	var result strings.Builder
	var previousParagraph bool
	offset := start
	for _, char := range text {
		if char != '\ufffc' {
			result.WriteRune(char)
			previousParagraph = false
		} else {
			child, err := node.embeddedText(ctx, offset)
			if err != nil {
				return "", errOniContextUnavailable
			}
			childRole, err := child.roleID(ctx)
			if err != nil {
				return "", errOniContextUnavailable
			}
			if childRole == 40 {
				return "", errOniProtectedField
			}
			var from, to int32
			if selected {
				from, to, err = child.selectedRange(ctx)
			} else {
				to, err = child.textLength(ctx)
			}
			if err != nil {
				return "", errOniContextUnavailable
			}
			part, err := oniExpandTextRange(ctx, child, from, to, selected, depth+1, remaining)
			if err != nil {
				return "", err
			}
			paragraph := childRole == 73
			if previousParagraph && paragraph {
				result.WriteByte('\n')
			}
			result.WriteString(part)
			previousParagraph = paragraph
		}
		if result.Len() > 65536 {
			return "", errOniContextUnavailable
		}
		offset++
	}
	return result.String(), nil
}

func (n oniDBusNode) embeddedText(ctx context.Context, offset int32) (oniDBusNode, error) {
	var index int32
	if err := n.call(ctx, "org.a11y.atspi.Hypertext.GetLinkIndex", offset).Store(&index); err != nil || index < 0 {
		return oniDBusNode{}, errOniContextUnavailable
	}
	var link oniRef
	if err := n.call(ctx, "org.a11y.atspi.Hypertext.GetLink", index).Store(&link); err != nil || link.Bus == "" || !link.Path.IsValid() {
		return oniDBusNode{}, errOniContextUnavailable
	}
	var ref oniRef
	if err := (oniDBusNode{n.conn, link}).call(ctx, "org.a11y.atspi.Hyperlink.GetObject", int32(0)).Store(&ref); err != nil || ref.Bus == "" || !ref.Path.IsValid() {
		return oniDBusNode{}, errOniContextUnavailable
	}
	child := oniDBusNode{n.conn, ref}
	parent, err := child.parent(ctx)
	if err != nil || parent != n {
		return oniDBusNode{}, errOniContextUnavailable
	}
	return child, nil
}
