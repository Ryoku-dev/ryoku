package main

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
	provides := journal.PriorReceipt.Shell.Provides
	for _, part := range provides.Dock {
		setting, _ := selectionFor("docks")
		setting.marker = "ryoStoreSubshellDockTransaction_" + part.ID
		selections = append(selections, transactionSelection{setting, part.ID})
	}
	for _, part := range provides.Launcher {
		setting, _ := selectionFor("launchers")
		setting.marker = "ryoStoreSubshellLauncherTransaction_" + part.ID
		selections = append(selections, transactionSelection{setting, part.ID})
	}
	return selections
}
