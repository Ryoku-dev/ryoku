package logos

import (
	"embed"
	"strings"
	"sync"
)

// list.txt names a mask in masks/ for each provider or harness id
//
//go:embed list.txt masks/*.png
var files embed.FS

// a provider or harness id to its mark's file name, "" for an id listed without one
var table = sync.OnceValue(func() map[string]string {
	data, err := files.ReadFile("list.txt")
	if err != nil {
		return nil
	}
	result := make(map[string]string)
	for line := range strings.Lines(string(data)) {
		fields := strings.Fields(line)
		if len(fields) != 2 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		if fields[1] == "-" {
			fields[1] = ""
		}
		result[fields[0]] = fields[1]
	}
	return result
})

// the mark drawn for a provider or harness id, "" when there is none. An
// id the Gate made unique with a number ("openrouter-2", a llama.cpp
// server's "llamacpp-9931") takes the mark of the id before it.
func markFor(id string) string {
	for {
		if mark, ok := table()[id]; ok {
			return mark
		}
		at := strings.LastIndexByte(id, '-')
		if at <= 0 || strings.Trim(id[at+1:], "0123456789") != "" || at == len(id)-1 {
			return ""
		}
		id = id[:at]
	}
}
