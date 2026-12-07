package state

import (
	"maps"

	"ryoku/oni/app/internal/protocol"
)

// Chats are the Ask and Agent conversations onid hosts. The transport that
// follows onid (conn.Chats) hands them to the store with the calls below;
// the pages read them as sessions like any other, and SessionInfo.Harness
// tells them apart.

// previewKept reports whether a preview session still shows while onid
// answers for chats: the ones bound to a project, a worktree or a team,
// which a harness chat cannot stand in for.
func previewKept(info protocol.SessionInfo) bool {
	return info.Project != "" || info.Worktree != "" || info.Team != "" || info.TeamTask != ""
}

// isChatLocked reports whether id names one of onid's chats.
func (s *Store) isChatLocked(id string) bool {
	_, ok := s.chats[id]
	return ok
}

// putLocked files one session's info where it came from and refreshes the
// merged view: a chat names its harness, a preview session never does.
func (s *Store) putLocked(info protocol.SessionInfo) {
	if info.Harness != "" {
		s.chats[info.ID] = info
	} else {
		s.preview[info.ID] = info
	}
	if model := s.attached[info.ID]; model != nil {
		model.SetInfo(info)
	}
	s.mergeLocked()
}

// mergeLocked rebuilds what the pages see from the two sources.
func (s *Store) mergeLocked() {
	merged := make(map[string]protocol.SessionInfo, len(s.preview)+len(s.chats))
	for id, info := range s.preview {
		if !s.chatsLive || previewKept(info) {
			merged[id] = info
		}
	}
	if s.chatsLive {
		maps.Copy(merged, s.chats)
	}
	s.sessions = merged
	s.rebuildOrderLocked()
}

// SetChats replaces every chat with list and says whether onid answers.
// When it stops answering the chats leave the pages, and the preview
// daemon's sessions come back.
func (s *Store) SetChats(live bool, list []protocol.SessionInfo) {
	s.mu.Lock()
	s.chatsLive = live
	s.chats = make(map[string]protocol.SessionInfo, len(list))
	for _, info := range list {
		s.chats[info.ID] = info
		if model := s.attached[info.ID]; model != nil {
			model.SetInfo(info)
		}
	}
	s.mergeLocked()
	invalidate := s.changedLocked()
	s.mu.Unlock()
	if invalidate != nil {
		invalidate()
	}
}

// ChatsLive reports whether onid answers for chats.
func (s *Store) ChatsLive() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.chatsLive
}

// IsChat reports whether id names one of onid's chats.
func (s *Store) IsChat(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.isChatLocked(id)
}

// Chat returns one chat's info.
func (s *Store) Chat(id string) (protocol.SessionInfo, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	info, ok := s.chats[id]
	return info, ok
}

// ApplyChatInfo takes a chat's changed summary.
func (s *Store) ApplyChatInfo(info protocol.SessionInfo) {
	s.mu.Lock()
	s.chats[info.ID] = info
	if model := s.attached[info.ID]; model != nil {
		model.SetInfo(info)
	}
	s.mergeLocked()
	invalidate := s.changedLocked()
	s.mu.Unlock()
	if invalidate != nil {
		invalidate()
	}
}

// RemoveChat drops a deleted chat and its open transcript.
func (s *Store) RemoveChat(id string) {
	s.mu.Lock()
	delete(s.chats, id)
	delete(s.attached, id)
	delete(s.arriving, id)
	s.mergeLocked()
	invalidate := s.changedLocked()
	s.mu.Unlock()
	if invalidate != nil {
		invalidate()
	}
}

// ApplyChatEvent folds one event of a chat's feed. A chat that is not open
// needs none; one whose replay is still on its way holds it. It reports a
// gap when the event is not the one after the last the transcript holds:
// the event is not applied, and the caller attaches again from LastSeq.
func (s *Store) ApplyChatEvent(session string, event protocol.SessionEvent) (gap bool) {
	s.mu.Lock()
	if arriving := s.arriving[session]; arriving != nil {
		arriving.held = append(arriving.held, event)
		s.mu.Unlock()
		return false
	}
	model := s.attached[session]
	if model == nil {
		s.mu.Unlock()
		return false
	}
	if last := model.LastSeq(); event.Seq > last+1 {
		s.mu.Unlock()
		return true
	}
	model.Apply(event)
	invalidate := s.changedLocked()
	s.mu.Unlock()
	if invalidate != nil {
		invalidate()
	}
	return false
}

// LastSeq is the last event an open transcript holds, and whether it is
// open.
func (s *Store) LastSeq(id string) (int64, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	model := s.attached[id]
	if model == nil {
		return 0, false
	}
	return model.LastSeq(), true
}
