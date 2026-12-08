package main

import "encoding/json"

// runLocks prints the keyboards from the compositor's device list. The shell
// asks on a lock-key press and publishes the keyboard whose flag changed.
// Mice and other devices stay out of the answer.
func runLocks() error {
	raw, err := query("devices")
	if err != nil {
		return err
	}
	out, err := lockKeyboards(raw)
	if err != nil {
		return err
	}
	_, err = stdout.Write(append(out, '\n'))
	return err
}

func lockKeyboards(raw []byte) ([]byte, error) {
	var devs struct {
		Keyboards json.RawMessage `json:"keyboards"`
	}
	if err := json.Unmarshal(raw, &devs); err != nil {
		return nil, err
	}
	if len(devs.Keyboards) == 0 || string(devs.Keyboards) == "null" {
		devs.Keyboards = []byte("[]")
	}
	return json.Marshal(struct {
		Keyboards json.RawMessage `json:"keyboards"`
	}{devs.Keyboards})
}
