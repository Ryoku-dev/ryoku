package prompt

import (
	"net"

	"ryoku-i18n"
)

// demoPassphrase is the passphrase the scripted keeper accepts.
const demoPassphrase = "demo-passphrase"

// scripted plays the keeper's end for --demo: it asks to approve a use
// outside its binding, takes the demo passphrase and refuses any other,
// three times at most.
func scripted() *Link {
	window, keeper := net.Pipe()
	go func() {
		defer keeper.Close()
		link := NewLink(keeper)
		err := link.WriteRequest(Request{
			Kind:      KindApprove,
			Title:     i18n.T("Allow a use outside its binding"),
			Lines:     []string{i18n.T("Nothing binds this variable to this program, so Kura asks for the passphrase.")},
			Requester: "omp, shielded", Item: "STRIPE_SECRET_KEY", Target: "/usr/bin/node",
			Choices: []string{ChoiceOnce, ChoiceBind, ChoiceDeny}, Attempt: 1,
		})
		for left := 2; err == nil; left-- {
			var answer Answer
			if answer, err = link.ReadAnswer(); err != nil || answer.Cancel {
				return
			}
			if answer.Choice == ChoiceDeny || answer.Passphrase == demoPassphrase {
				_ = link.WriteVerdict(Verdict{OK: true})
				return
			}
			err = link.WriteVerdict(Verdict{Message: i18n.T("That passphrase is not right."), Left: left})
			if left <= 0 {
				return
			}
		}
	}()
	return NewLink(window)
}
