package main

import (
	"encoding/json"
	"os"
)

// lidPolicyFrame mirrors the saved closed-lid policy for shell clients.
type lidPolicyFrame struct {
	KeepRunningOnAC   bool   `json:"keepRunningOnAc"`
	OnlyWhenPluggedIn bool   `json:"onlyWhenPluggedIn"`
	Error             string `json:"error,omitempty"`
}

// readLidPolicy applies the same fail-closed defaults as ryoku-power. A missing
// file is the unconfigured policy; a malformed or unreadable one is an error.
func readLidPolicy(path string) lidPolicyFrame {
	frame := lidPolicyFrame{OnlyWhenPluggedIn: true}
	contents, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return frame
	}
	if err != nil {
		frame.Error = "Could not read lid settings"
		return frame
	}
	var cfg struct {
		Lid struct {
			KeepRunningOnAC   bool  `json:"keepRunningOnAc"`
			OnlyWhenPluggedIn *bool `json:"onlyWhenPluggedIn"`
		} `json:"lid"`
	}
	if json.Unmarshal(contents, &cfg) != nil {
		frame.Error = "Could not read lid settings"
		return frame
	}
	frame.KeepRunningOnAC = cfg.Lid.KeepRunningOnAC
	if cfg.Lid.OnlyWhenPluggedIn != nil {
		frame.OnlyWhenPluggedIn = *cfg.Lid.OnlyWhenPluggedIn
	}
	return frame
}

// startLidPolicy publishes the saved policy through the daemon bus. A refresh
// on card reveal or after a Hub write reads the current file, not a QML probe.
func (d *daemon) startLidPolicy() {
	topic := d.registerTopic("lidpolicy")
	publish := func() lidPolicyFrame {
		frame := readLidPolicy(powerConfigPath())
		body, _ := json.Marshal(frame)
		topic.publish(body)
		return frame
	}
	d.registerCall("lidpolicy.refresh", func(json.RawMessage) (any, error) {
		return publish(), nil
	})
	publish()
}
