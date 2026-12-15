package mobile

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	portalName = "org.freedesktop.portal.Desktop"
	castAPI    = "org.freedesktop.portal.ScreenCast."
	requestAPI = "org.freedesktop.portal.Request."
	sessionAPI = "org.freedesktop.portal.Session."
)

type options = map[string]dbus.Variant
type portal struct {
	conn    *dbus.Conn
	desk    dbus.BusObject
	signals chan *dbus.Signal
	session dbus.ObjectPath
}

type displayStream struct {
	Node       uint32
	Properties options
}

func (p *portal) close() {
	if p.session != "" {
		p.conn.Object(portalName, p.session).Call(sessionAPI+"Close", dbus.FlagNoReplyExpected)
	}
	p.conn.Close()
}

func (p *portal) request(ctx context.Context, name string, properties options, args ...any) (options, error) {
	properties["handle_token"] = dbus.MakeVariant("hub" + newID())
	var path dbus.ObjectPath
	if err := p.desk.CallWithContext(ctx, castAPI+name, 0, append(args, properties)...).Store(&path); err != nil {
		return nil, err
	}
	for {
		select {
		case <-ctx.Done():
			p.conn.Object(portalName, path).Call(requestAPI+"Close", dbus.FlagNoReplyExpected)
			return nil, ctx.Err()
		case signal := <-p.signals:
			if signal == nil || signal.Name == sessionAPI+"Closed" {
				return nil, errors.New("screen selection ended")
			}
			if signal.Path != path || signal.Name != requestAPI+"Response" {
				continue
			}
			var result options
			var code uint32
			if dbus.Store(signal.Body, &code, &result) != nil || code != 0 {
				return nil, errors.New("screen selection cancelled")
			}
			return result, nil
		}
	}
}

func (p *portal) choose(ctx context.Context) (uint32, *os.File, error) {
	for _, iface := range []string{"org.freedesktop.portal.Request", "org.freedesktop.portal.Session"} {
		if err := p.conn.AddMatchSignalContext(ctx, dbus.WithMatchSender(portalName), dbus.WithMatchInterface(iface)); err != nil {
			return 0, nil, err
		}
	}
	result, err := p.request(ctx, "CreateSession", options{"session_handle_token": dbus.MakeVariant("hub" + newID())})
	if err != nil {
		return 0, nil, err
	}
	handle, _ := result["session_handle"].Value().(string)
	if !dbus.ObjectPath(handle).IsValid() {
		return 0, nil, errors.New("invalid screen session")
	}
	p.session = dbus.ObjectPath(handle)
	// One monitor with the compositor cursor embedded. Consent lasts for this connection only.
	_, err = p.request(ctx, "SelectSources", options{"types": dbus.MakeVariant(uint32(1)), "multiple": dbus.MakeVariant(false), "cursor_mode": dbus.MakeVariant(uint32(2))}, p.session)
	if err != nil {
		return 0, nil, err
	}
	result, err = p.request(ctx, "Start", options{}, p.session, "")
	if err != nil {
		return 0, nil, err
	}
	var streams []displayStream
	if result["streams"].Store(&streams) != nil || len(streams) != 1 || streams[0].Node == 0 {
		return 0, nil, errors.New("choose one display")
	}
	var fd dbus.UnixFD
	if err := p.desk.CallWithContext(ctx, castAPI+"OpenPipeWireRemote", 0, p.session, options{}).Store(&fd); err != nil {
		return 0, nil, err
	}
	return streams[0].Node, os.NewFile(uintptr(fd), "portal-pipewire"), nil
}

func openScreen(ctx context.Context, cancel context.CancelFunc) (uint32, *os.File, func(), error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return 0, nil, nil, err
	}
	p := portal{conn: conn, desk: conn.Object(portalName, "/org/freedesktop/portal/desktop"), signals: make(chan *dbus.Signal, 12)}
	conn.Signal(p.signals)
	choose, end := context.WithTimeout(ctx, 80*time.Second)
	defer end()
	node, file, err := p.choose(choose)
	if err != nil {
		p.close()
		return 0, nil, nil, err
	}
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case sig := <-p.signals:
				if sig == nil || (sig.Path == p.session && sig.Name == sessionAPI+"Closed") {
					cancel()
					return
				}
			}
		}
	}()
	return node, file, p.close, nil
}
