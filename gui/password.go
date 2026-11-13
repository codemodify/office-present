package main

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/codemodify/office-present/deckapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/widget"
)

// openFile opens a file by the daemon. An encrypted one (.ppt, .odp)
// asks for its password in a dialog, again while the password is wrong;
// Cancel opens nothing. The password goes to the daemon once a try and
// is wiped here after it.
func (thisRef *guiApp) openFile(in deckapi.OpenInput, prompt *passwordPrompt) {
	go func() {
		s, err := thisRef.api.Open(context.Background(), in)
		clear(in.Password)
		in.Password = nil
		thisRef.application.Post(func() {
			wrong := errors.Is(err, deckapi.ErrWrongPassword)
			if wrong || errors.Is(err, deckapi.ErrNeedsPassword) {
				if prompt == nil {
					name := in.Name
					if in.Path != "" {
						name = filepath.Base(in.Path)
					}
					prompt = thisRef.askPassword(name, func(password []byte) {
						in.Password = password
						thisRef.openFile(in, prompt)
					}, thisRef.nothingOpened)
				}
				prompt.again(wrong)
				return
			}
			if prompt != nil && prompt.canceled {
				// canceled while the daemon opened it: nothing stays open
				if err == nil {
					go thisRef.api.Close(context.Background(), deckapi.CloseInput{Session: s.ID, Discard: true})
				}
				return
			}
			prompt.close()
			if err != nil {
				thisRef.toast(err.Error())
				thisRef.nothingOpened()
				return
			}
			thisRef.want(s.ID)
		})
	}()
}

// nothingOpened leaves the window the person expects when no file
// opened and no deck is open: a blank deck (Q6).
func (thisRef *guiApp) nothingOpened() {
	if len(thisRef.order) == 0 && len(thisRef.wanted) == 0 {
		thisRef.newDeck("")
	}
}

// passwordPrompt is the dialog asking for an encrypted file's password:
// desktop-ui's SecretField (masked, its bytes wiped, no history, no copy,
// no input method), Open and Cancel; a wrong password keeps it up with a
// line saying so.
type passwordPrompt struct {
	overlay  *widgets.Overlay
	field    *widgets.SecretField
	problem  *widgets.Label
	open     *widgets.Button
	busy     bool // a try is with the daemon
	done     bool
	canceled bool
}

// askPassword shows the dialog over the newest deck's window (else the
// window made at start); submit gets a copy of what was typed, the
// caller wipes it; cancel runs when the person gives up.
func (thisRef *guiApp) askPassword(name string, submit func(password []byte), cancel func()) *passwordPrompt {
	p := &passwordPrompt{}
	thisRef.prompt = p
	p.field = widgets.NewSecretField("")
	p.field.SetAccessibleName("Password")
	message := widgets.NewLabel("“" + name + "” is protected by a password. Type it to open the file.")
	message.Wrap = true
	p.problem = widgets.NewLabel("")
	p.problem.Wrap = true
	p.problem.SetVisible(false)
	send := func() {
		if p.busy || p.done || p.field.Empty() {
			return
		}
		p.busy = true
		p.open.SetEnabled(false)
		password := p.field.Bytes()
		p.field.Wipe()
		submit(password)
	}
	stop := func() {
		if p.done {
			return
		}
		p.canceled = true
		p.close()
		cancel()
	}
	p.open = widgets.NewButton("Open", send)
	p.open.Primary = true
	p.field.OnSubmit = func(*widgets.SecretField) { send() }
	p.field.OnEscape = stop
	card := widgets.NewPanel("Password", widgets.DialogContent(widgets.NewColumn(message, p.field, p.problem).WithGap(8),
		p.open, widgets.NewButton("Cancel", stop)))
	card.Window = true
	card.Raised = true
	card.OnClose = stop
	p.overlay = widgets.NewOverlay(card)
	p.overlay.Modal = true
	p.overlay.MinCardW = 420
	p.overlay.InitialFocus = p.field
	p.overlay.OnClose = stop
	widget.ShowOverlay(thisRef.promptHost(), p.overlay)
	return p
}

// again readies the dialog for a try: after a wrong password, saying so.
func (thisRef *passwordPrompt) again(wrong bool) {
	thisRef.busy = false
	thisRef.open.SetEnabled(true)
	if wrong {
		thisRef.problem.SetText("That password doesn't open it. Try again.")
		thisRef.problem.SetVisible(true)
	}
	thisRef.field.RequestFocus()
}

// close takes the dialog down, wiping what was typed.
func (thisRef *passwordPrompt) close() {
	if thisRef == nil || thisRef.done {
		return
	}
	thisRef.done = true
	thisRef.field.Wipe()
	widget.DismissOverlay(thisRef.overlay)
}

// promptHost is what the dialog shows over: the newest deck's window,
// else the window made at start (still empty: the deck takes it after).
func (thisRef *guiApp) promptHost() widget.Component {
	if thisRef.current != nil {
		return thisRef.current.shell
	}
	if n := len(thisRef.order); n > 0 {
		return thisRef.order[n-1].shell
	}
	if thisRef.firstWindow == nil {
		window, err := thisRef.application.NewWindow(thisRef.windowOptions())
		if err != nil {
			return nil
		}
		thisRef.firstWindow = window
	}
	if thisRef.waiting == nil {
		thisRef.waiting = widgets.NewColumn()
		thisRef.firstWindow.SetContent(thisRef.waiting)
		thisRef.firstWindow.SetTitle("Present")
	}
	return thisRef.waiting
}
