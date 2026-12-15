package agentdesktop

import (
	"context"
	"encoding/json"
	"fmt"
)

// Ryostore and Ryoport draw with Gio, which has no accessibility tree, so an
// agent reaches them through their own command-line tools instead of the
// screen. Lists keep only what an agent needs to pick a target: no host
// addresses, key files or mount paths leave the machine in a prompt.

func appOperation(id, label, access, program string, prefix []string, hint string, params ...parameter) operation {
	op := commandOperation(id, label, access, program, prefix, params...)
	op.Hint = hint
	op.slow = access == confirm
	return op
}

func compactOperation(id, label, program, hint string, prefix []string, keep func([]byte) (any, error), params ...parameter) operation {
	op := appOperation(id, label, read, program, prefix, hint, params...)
	op.execute = func(ctx context.Context, argv []string) (string, error) {
		out, err := executeCommand(ctx, program, append(append([]string{}, prefix...), argv...), label)
		if err != nil {
			return "", err
		}
		value, err := keep([]byte(out))
		if err != nil {
			return "", fmt.Errorf("%s returned unreadable output", program)
		}
		body, err := json.Marshal(value)
		return string(body), err
	}
	return op
}

func storeCategories(out []byte) (any, error) {
	var catalog struct {
		Categories []struct {
			ID             string `json:"id"`
			Name           string `json:"name"`
			Count          int    `json:"count"`
			InstalledCount int    `json:"installedCount"`
		} `json:"categories"`
	}
	err := json.Unmarshal(out, &catalog)
	return catalog.Categories, err
}

func storeItems(out []byte) (any, error) {
	var catalog struct {
		Items []struct {
			ID              string `json:"id"`
			Name            string `json:"name"`
			Summary         string `json:"summary"`
			Author          string `json:"author,omitempty"`
			Installed       bool   `json:"installed"`
			Active          bool   `json:"active"`
			UpdateAvailable bool   `json:"updateAvailable"`
		} `json:"items"`
	}
	err := json.Unmarshal(out, &catalog)
	return catalog.Items, err
}

func sshServers(out []byte) (any, error) {
	var servers []struct {
		Alias  string   `json:"alias"`
		Group  string   `json:"group"`
		Tags   []string `json:"tags"`
		Pinned bool     `json:"pinned"`
	}
	err := json.Unmarshal(out, &servers)
	return servers, err
}

func containers(out []byte) (any, error) {
	var list []struct {
		Name   string `json:"name"`
		Image  string `json:"image"`
		State  string `json:"state"`
		Health string `json:"health,omitempty"`
		Ports  []struct {
			ContainerPort int    `json:"containerPort"`
			HostPort      int    `json:"hostPort,omitempty"`
			Protocol      string `json:"protocol"`
		} `json:"ports"`
	}
	err := json.Unmarshal(out, &list)
	return list, err
}

var appOperations = []operation{
	compactOperation("store.categories", "List Ryostore categories", "ryostore",
		"Ryostore. Each category's id, name, and how many items it has and are installed.",
		[]string{"catalog"}, storeCategories),
	compactOperation("store.items", "List what Ryostore offers in a category", "ryostore",
		"Ryostore. Ids, names, summaries and whether each is installed, active or has an update. Take a category id from store.categories.",
		[]string{"catalog", "--category"}, storeItems, arg("category", "identifier")),
	appOperation("store.install", "Install an item from Ryostore", confirm, "ryostore", []string{"install"},
		"Ryostore. Downloads and installs one item; a subshell or bar style still has to be chosen in Settings.",
		arg("category", "identifier"), arg("item", "identifier")),
	appOperation("store.remove", "Remove an item installed from Ryostore", confirm, "ryostore", []string{"remove"},
		"Ryostore. Removes one installed item.", arg("category", "identifier"), arg("item", "identifier")),
	appOperation("vm.list", "List Ryoport virtual machines", read, "ryovm", []string{"list"},
		"Ryoport. Each machine's name, system, memory, disk and whether it is installed and running."),
	appOperation("vm.start", "Start a Ryoport virtual machine", confirm, "ryovm", []string{"start"},
		"Ryoport. Starts the machine in its own window. Take the name from vm.list.", arg("machine", "identifier")),
	appOperation("vm.stop", "Shut down a Ryoport virtual machine", confirm, "ryovm", []string{"stop"},
		"Ryoport. Asks the guest to shut down.", arg("machine", "identifier")),
	compactOperation("ssh.list", "List Ryoport SSH servers", "ryossh",
		"Ryoport. Aliases, groups and tags only; addresses and key files stay out.",
		[]string{"list"}, sshServers),
	appOperation("ssh.connect", "Open an SSH session in a terminal", confirm, "ryossh", []string{"connect"},
		"Ryoport. Opens a terminal signed in to the server. Take the alias from ssh.list.", arg("alias", "identifier")),
	compactOperation("containers.list", "List containers", "ryoport",
		"Ryoport. Each container's name, image, state, health and published ports.",
		[]string{"containers"}, containers),
	{ID: "terminal.list", Label: "List kitty windows", Access: read, Source: "desktop", program: "kitty", execute: listTerminals,
		Hint: "kitty. Ids, titles, focus and the running program of every window, once terminals is on."},
	{ID: "terminal.read", Label: "Read the text on a kitty window", Access: read, Source: "desktop", program: "kitty", execute: readTerminal,
		Hint: "kitty. The visible screen as plain text. Take the id from terminal.list.", Arguments: []parameter{arg("terminal", "identifier")}},
	{ID: "terminal.type", Label: "Type text into a kitty window", Access: confirm, Source: "desktop", program: "kitty", execute: typeInTerminal,
		Hint: "kitty. Sends the text exactly, then presses Enter when the last argument is enter.", Arguments: []parameter{arg("terminal", "identifier"), arg("text", "text"), choices("then", "enter", "nothing")}},
}

func init() { catalog = append(catalog, appOperations...) }
