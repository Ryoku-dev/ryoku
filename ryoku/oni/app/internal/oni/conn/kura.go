package conn

import (
	"context"
	"sync"

	"ryoku/oni/client"
	"ryoku/oni/wire"
)

// kuraLink is the app's own connection to the keeper. What it proved (the
// passphrase) belongs to this connection and dies with it.
type kuraLink struct {
	mu   sync.Mutex
	conn *client.Conn
}

func (k *kuraLink) drop() {
	k.mu.Lock()
	conn := k.conn
	k.conn = nil
	k.mu.Unlock()
	if conn != nil {
		conn.Close()
	}
}

// get returns the connection, dialling it on first use.
func (k *kuraLink) get(ctx context.Context) (*client.Conn, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.conn != nil {
		return k.conn, nil
	}
	conn, err := client.Dial(ctx, wire.SideKuraAdmin)
	if err != nil {
		return nil, err
	}
	k.conn = conn
	return conn, nil
}

func (k *kuraLink) forget(conn *client.Conn) {
	k.mu.Lock()
	if k.conn == conn {
		k.conn = nil
	}
	k.mu.Unlock()
	conn.Close()
}

// kuraCall runs op on the Kura connection. A fault that is not the keeper's
// own answer means the connection is gone, and with it what it had proved.
func (s *Store) kuraCall(ctx context.Context, op string, args, result any) error {
	// the keeper is reached through the daemon, so without the link there is nothing to dial
	if !s.linked() {
		return notConnected()
	}
	conn, err := s.kura.get(ctx)
	if err != nil {
		return say(err)
	}
	err = conn.Call(ctx, op, args, result)
	if err != nil && wire.CodeOf(err) == "" {
		s.kura.forget(conn)
		s.change(func(snap *Snapshot) { snap.KuraOpen = false })
	}
	return say(err)
}

// KuraCall runs a Kura admin op off the window's goroutine and hands its
// result to done on it.
func KuraCall[R any](s *Store, op string, args any, done func(R, error)) {
	go func() {
		ctx, cancel := context.WithTimeout(s.ctx, callTimeout)
		defer cancel()
		var result R
		err := s.kuraCall(ctx, op, args, &result)
		s.post(func() {
			if done != nil {
				done(result, err)
			}
		})
	}()
}

func (s *Store) kuraDo(op string, args any, done func(error)) {
	go func() {
		ctx, cancel := context.WithTimeout(s.ctx, callTimeout)
		defer cancel()
		err := s.kuraCall(ctx, op, args, nil)
		s.post(func() {
			if done != nil {
				done(err)
			}
		})
	}()
}

// proved records that this connection now holds the passphrase's proof.
func (s *Store) proved(done func(error)) func(error) {
	return func(err error) {
		if err == nil {
			s.change(func(snap *Snapshot) { snap.KuraOpen = true })
		}
		if done != nil {
			done(err)
		}
	}
}

// KuraInit creates the store; the recovery code it returns is shown once.
func (s *Store) KuraInit(passphrase string, done func(wire.RecoveryResult, error)) {
	KuraCall(s, wire.OpKuraInit, wire.PassphraseArgs{Passphrase: passphrase}, func(result wire.RecoveryResult, err error) {
		s.proved(nil)(err)
		if done != nil {
			done(result, err)
		}
	})
}

// KuraUnlock unlocks with the passphrase or, when that is empty, the recovery code.
func (s *Store) KuraUnlock(passphrase, recovery string, done func(error)) {
	s.kuraDo(wire.OpKuraUnlock, wire.KuraUnlockArgs{Passphrase: passphrase, Recovery: recovery}, s.proved(done))
}

// KuraAuth proves the passphrase on this connection without changing the lock.
func (s *Store) KuraAuth(passphrase string, done func(error)) {
	s.kuraDo(wire.OpKuraAuth, wire.PassphraseArgs{Passphrase: passphrase}, s.proved(done))
}

// KuraLock locks Kura through the daemon, which needs no proof, and closes
// the connection that held one.
func (s *Store) KuraLock(done func(error)) {
	s.do(wire.OpKuraLock, wire.Empty{}, func(err error) {
		if err == nil {
			s.kura.drop()
			s.change(func(snap *Snapshot) { snap.KuraOpen = false })
		}
		if done != nil {
			done(err)
		}
	})
}

func (s *Store) KuraState(done func(wire.KuraState, error)) {
	KuraCall(s, wire.OpKuraState, wire.Empty{}, done)
}

func (s *Store) KuraPassphrase(current, next string, done func(error)) {
	s.kuraDo(wire.OpKuraPassphrase, wire.KuraPassphraseArgs{Current: current, Next: next}, done)
}

func (s *Store) KuraRecovery(passphrase string, done func(wire.RecoveryResult, error)) {
	KuraCall(s, wire.OpKuraRecovery, wire.PassphraseArgs{Passphrase: passphrase}, done)
}

func (s *Store) KuraAutoUnlock(on bool, passphrase string, done func(error)) {
	s.kuraDo(wire.OpKuraAutoUnlock, wire.KuraAutoUnlockArgs{On: on, Passphrase: passphrase}, done)
}

func (s *Store) KuraOptions(done func(wire.KuraOptions, error)) {
	KuraCall(s, wire.OpKuraOptions, wire.Empty{}, done)
}

func (s *Store) KuraOptionsSet(options wire.KuraOptions, done func(error)) {
	s.kuraDo(wire.OpKuraOptionsSet, wire.KuraOptionsSetArgs{Options: options}, done)
}

func (s *Store) KuraItems(args wire.KuraItemsArgs, done func(wire.KuraItemsResult, error)) {
	KuraCall(s, wire.OpKuraItems, args, done)
}

func (s *Store) KuraItemPut(item wire.ItemInput, done func(wire.Item, error)) {
	KuraCall(s, wire.OpKuraItemPut, wire.KuraItemPutArgs{Item: item}, done)
}

func (s *Store) KuraItemRemove(id string, done func(error)) {
	s.kuraDo(wire.OpKuraItemRemove, wire.IDArgs{ID: id}, done)
}

// KuraItemReveal returns one value; the passphrase travels with the request.
func (s *Store) KuraItemReveal(id, field, passphrase string, done func(wire.KuraItemRevealResult, error)) {
	KuraCall(s, wire.OpKuraItemReveal, wire.KuraItemRevealArgs{ID: id, Field: field, Passphrase: passphrase}, done)
}

func (s *Store) KuraSets(done func(wire.KuraSetsResult, error)) {
	KuraCall(s, wire.OpKuraSets, wire.Empty{}, done)
}

func (s *Store) KuraSetPut(set wire.Set, done func(wire.Set, error)) {
	KuraCall(s, wire.OpKuraSetPut, wire.KuraSetPutArgs{Set: set}, done)
}

func (s *Store) KuraSetRemove(id string, done func(error)) {
	s.kuraDo(wire.OpKuraSetRemove, wire.IDArgs{ID: id}, done)
}

func (s *Store) KuraImportEnv(args wire.KuraImportEnvArgs, done func(wire.KuraImportEnvResult, error)) {
	KuraCall(s, wire.OpKuraImportEnv, args, done)
}

func (s *Store) KuraExportRefs(set string, done func(wire.Text, error)) {
	KuraCall(s, wire.OpKuraExportRefs, wire.KuraExportRefsArgs{Set: set}, done)
}

func (s *Store) KuraGrants(done func(wire.KuraGrantsResult, error)) {
	KuraCall(s, wire.OpKuraGrants, wire.Empty{}, done)
}

func (s *Store) KuraGrantRevoke(id string, done func(error)) {
	s.kuraDo(wire.OpKuraGrantRevoke, wire.IDArgs{ID: id}, done)
}

// KuraGrantAdd gives a bot, ahead of its runs, the use of an item for its
// bindings of one kind.
func (s *Store) KuraGrantAdd(args wire.KuraGrantAddArgs, done func(wire.KuraGrantsResult, error)) {
	KuraCall(s, wire.OpKuraGrantAdd, args, done)
}

func (s *Store) KuraEvents(args wire.EventsArgs, done func(wire.KuraEventsResult, error)) {
	KuraCall(s, wire.OpKuraEvents, args, done)
}
