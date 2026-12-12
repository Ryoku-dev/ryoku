package agentdesktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

type musicTrack struct {
	VideoID string `json:"video_id"`
	Title   string `json:"title"`
	Artists string `json:"artists"`
}

type musicPlayback struct {
	Now *struct {
		VideoID string `json:"videoId"`
		Title   string `json:"title"`
		Artists string `json:"artists"`
	} `json:"now"`
	Paused   bool    `json:"paused"`
	Position float64 `json:"position"`
}

func musicCommand(ctx context.Context, method string, args any) (string, error) {
	argv := []string{method}
	if args != nil {
		body, err := json.Marshal(args)
		if err != nil {
			return "", err
		}
		argv = append(argv, string(body))
	}
	output, err := executeCommand(ctx, "ryotunes-cli", argv, "Ryotunes "+method)
	if err != nil {
		var failure struct{ Message string }
		if json.Unmarshal([]byte(output), &failure) == nil && failure.Message != "" {
			return "", fmt.Errorf("Ryotunes %s: %s", method, failure.Message)
		}
	}
	return output, err
}

func playback(ctx context.Context) (musicPlayback, error) {
	var playing musicPlayback
	out, err := musicCommand(ctx, "get_playback", nil)
	if err != nil {
		return playing, err
	}
	if err := json.Unmarshal([]byte(out), &playing); err != nil {
		return playing, errors.New("Ryotunes returned an unreadable playback state")
	}
	return playing, nil
}

func playMusic(ctx context.Context, args []string) (string, error) {
	if _, err := musicCommand(ctx, "show", nil); err != nil {
		return "", err
	}
	query := args[0]
	tracks, local, err := findMusicTracks(ctx, query)
	if err != nil {
		return "", err
	}
	track, wire, err := chooseTrack(tracks, query, local)
	if err != nil {
		return "", err
	}
	if _, err := musicCommand(ctx, "play", struct {
		Item json.RawMessage `json:"item"`
	}{Item: wire}); err != nil {
		return "", err
	}
	progress, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	previous := -1.0
	for {
		playing, err := playback(progress)
		if err != nil {
			if progress.Err() != nil {
				break
			}
			return "", err
		}
		if playing.Now != nil && playing.Now.VideoID == track.VideoID && !playing.Paused {
			if previous >= 0 && playing.Position > previous {
				body, err := json.Marshal(playing)
				return string(body), err
			}
			previous = playing.Position
		}
		select {
		case <-ticker.C:
		case <-progress.Done():
			return "", fmt.Errorf("Ryotunes did not confirm advancing playback for %q", track.Title)
		}
	}
	return "", fmt.Errorf("Ryotunes did not confirm advancing playback for %q", track.Title)
}

func findMusicTracks(ctx context.Context, query string) ([]json.RawMessage, bool, error) {
	var tracks []json.RawMessage
	output, searchErr := musicCommand(ctx, "search", map[string]string{"query": query})
	if searchErr == nil {
		if err := json.Unmarshal([]byte(output), &tracks); err != nil {
			return nil, false, errors.New("Ryotunes returned an unreadable track list")
		}
		return tracks, false, nil
	}
	var active struct{ Provider string }
	provider, err := musicCommand(ctx, "get_provider", nil)
	if err != nil || json.Unmarshal([]byte(provider), &active) != nil || active.Provider != "local" {
		return nil, false, searchErr
	}
	output, err = musicCommand(ctx, "get_local_library", nil)
	if err != nil {
		return nil, true, err
	}
	var library struct{ Songs []json.RawMessage }
	if err := json.Unmarshal([]byte(output), &library); err != nil {
		return nil, true, errors.New("Ryotunes returned an unreadable local library")
	}
	return library.Songs, true, nil
}

func chooseTrack(tracks []json.RawMessage, query string, local bool) (musicTrack, json.RawMessage, error) {
	words := searchWords(query)
	var best musicTrack
	var wire json.RawMessage
	score := -1
	for _, row := range tracks {
		var track musicTrack
		if json.Unmarshal(row, &track) != nil || track.VideoID == "" || track.Title == "" {
			continue
		}
		names := searchWords(track.Title + " " + track.Artists)
		rank := 0
		for _, word := range words {
			if slices.Contains(names, word) {
				rank++
			}
		}
		if rank > score {
			best, wire, score = track, row, rank
		}
	}
	if wire == nil || local && score == 0 {
		return best, nil, fmt.Errorf("Ryotunes found no tracks for %q", query)
	}
	return best, wire, nil
}
