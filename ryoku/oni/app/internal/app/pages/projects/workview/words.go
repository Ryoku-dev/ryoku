package workview

import (
	"ryoku-i18n"

	"ryoku/oni/app/internal/protocol"
)

// BranchWords is what a checkout is on: its branch, or the commit it is
// detached at.
func BranchWords(checkout protocol.WorktreeInfo) string {
	if checkout.Detached || checkout.Branch == "" {
		head := checkout.Head
		if len(head) > 8 {
			head = head[:8]
		}
		return i18n.Tf("detached at %s", head)
	}
	return checkout.Branch
}

// ChangedCount is how many files changed in a checkout.
func ChangedCount(status *protocol.WorktreeStatus) int {
	if status == nil {
		return 0
	}
	if status.Changed > 0 {
		return status.Changed
	}
	return status.Staged + status.Modified + status.Untracked + status.Conflicted
}

func changedWords(status *protocol.WorktreeStatus) string {
	if n := ChangedCount(status); n > 0 {
		return i18n.Tf("%d changed", n)
	}
	return i18n.T("clean")
}

// checkoutWords is a checkout's state in one or two words.
func checkoutWords(checkout protocol.WorktreeInfo) string {
	switch {
	case checkout.Missing:
		return i18n.T("folder missing")
	case checkout.Status == nil:
		return ""
	case checkout.Status.Conflicted > 0:
		return i18n.Tf("%d in conflict", checkout.Status.Conflicted)
	}
	return changedWords(checkout.Status)
}

func aheadBehind(ahead, behind int) string {
	switch {
	case ahead > 0 && behind > 0:
		return i18n.Tf("%d ahead, %d behind", ahead, behind)
	case ahead > 0:
		return i18n.Tf("%d ahead", ahead)
	case behind > 0:
		return i18n.Tf("%d behind", behind)
	}
	return ""
}

func chatsWords(n int) string {
	if n == 1 {
		return i18n.T("1 chat")
	}
	return i18n.Tf("%d chats", n)
}
