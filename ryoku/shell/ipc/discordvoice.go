package main

import "encoding/json"

type discordVoiceUser struct {
	ID         string `json:"id"`
	Username   string `json:"username,omitempty"`
	Nick       string `json:"nick,omitempty"`
	Avatar     string `json:"avatar,omitempty"`
	AvatarFile string `json:"avatar_file,omitempty"`
	Mute       bool   `json:"mute"`
	Deaf       bool   `json:"deaf"`
	Speaking   bool   `json:"speaking"`
}

type discordVoiceChannel struct {
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	GuildID string `json:"guild_id,omitempty"`
}

type discordVoiceFrame struct {
	InVoice bool                 `json:"inVoice"`
	Channel *discordVoiceChannel `json:"channel"`
	Users   []discordVoiceUser   `json:"users"`
	Mute    bool                 `json:"mute"`
	Deaf    bool                 `json:"deaf"`
}

func (d *daemon) startDiscordVoice() {
	topic := d.registerTopic("discordvoice")
	publish := func(frame discordVoiceFrame) discordVoiceFrame {
		if !frame.InVoice {
			frame.Channel = nil
			frame.Users = []discordVoiceUser{}
		} else if frame.Users == nil {
			frame.Users = []discordVoiceUser{}
		}
		body, _ := json.Marshal(frame)
		topic.publish(body)
		return frame
	}
	d.registerCall("discordvoice.publish", func(raw json.RawMessage) (any, error) {
		var frame discordVoiceFrame
		if err := json.Unmarshal(raw, &frame); err != nil {
			return nil, err
		}
		return publish(frame), nil
	})
	publish(discordVoiceFrame{})
}
