package main

import "strings"

// A subshell removal can affect the full bundle and several selected parts.
// Each setting has its own recovery marker, so rollback restores only the
// choice that transaction changed and preserves subsequent user choices.
type transactionSelection struct {
	setting productSelection
	id      string
}

func transactionSelections(journal productTransactionJournal) []transactionSelection {
	selection, ok := selectionFor(journal.Category)
	if !ok {
		return nil
	}
	selections := []transactionSelection{{selection, journal.ID}}
	if journal.Category != "subshells" && journal.Category != "barstyles" {
		return selections
	}
	if journal.Category == "subshells" {
		selections = append(selections, transactionSelection{productSelection{
			path: defaultShellConfigPath, key: "subshell", fallback: "",
			marker: "ryoStoreSubshellTransaction",
		}, journal.ID})
	}
	if journal.PriorReceipt == nil || journal.PriorReceipt.Shell == nil {
		return selections
	}
	// An unreadable kinds table leaves the parts selected; shells-require
	// falls them back once it can read the table.
	kinds, _ := loadComponentKinds()
	provides := journal.PriorReceipt.Shell.Provides
	for _, kind := range kinds {
		setting, ok := kind.selection()
		if !ok || kind.Family == "bar" {
			continue
		}
		for _, part := range provides[kind.ID] {
			setting.marker = "ryoStoreSubshell" + upperFirst(kind.ID) + "Transaction_" + part.ID
			selections = append(selections, transactionSelection{setting, part.ID})
		}
	}
	return selections
}

// upperFirst capitalises a kind id, which always starts with an ASCII letter.
func upperFirst(value string) string {
	if value == "" {
		return value
	}
	return strings.ToUpper(value[:1]) + value[1:]
}
