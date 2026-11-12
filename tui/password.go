package main

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/mirror"
	ui "goframework.io/terminal-ui"
	widgets "goframework.io/terminal-ui-widgets"
)

// openFile opens a file by the daemon. An encrypted one (.ppt, .odp)
// asks for its password in a dialog, again while the password is wrong;
// Cancel (Escape) opens nothing. The password goes to the daemon once a
// try and is wiped here after it.
func (thisRef *tuiApp) openFile(in deckapi.OpenInput, prompt *passwordPrompt) {
	go func() {
		s, err := thisRef.api.Open(context.Background(), in)
		clear(in.Password)
		in.Password = nil
		thisRef.app.Do(func() {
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
				thisRef.notify(mirror.ErrorText(err), widgets.Failure)
				thisRef.nothingOpened()
				return
			}
			thisRef.want(s.ID)
		})
	}()
}

// nothingOpened leaves a deck to work in when no file opened and none is
// open: a blank one (Q6).
func (thisRef *tuiApp) nothingOpened() {
	if thisRef.current == nil && len(thisRef.wanted) == 0 {
		thisRef.newDeck("")
	}
}

// passwordPrompt is the dialog asking for an encrypted file's password:
// terminal-ui-widgets' SecretInput (masked, kept in bytes it wipes, no
// history, no copy), Open and Cancel; a wrong password keeps it up with
// a line saying so.
type passwordPrompt struct {
	dialog   *widgets.Dialog
	field    *widgets.SecretInput
	problem  *widgets.Label
	busy     bool // a try is with the daemon
	done     bool
	canceled bool
}

// askPassword shows the dialog; submit gets what was typed (the input's
// bytes handed over: the caller wipes them); cancel runs when the person
// gives up (Escape, Cancel).
func (thisRef *tuiApp) askPassword(name string, submit func(password []byte), cancel func()) *passwordPrompt {
	p := &passwordPrompt{}
	thisRef.asking = p
	p.field = widgets.NewSecretInput("")
	p.problem = widgets.NewLabel("")
	send := func() {
		if p.busy || p.done || p.field.Len() == 0 {
			return
		}
		p.busy = true
		p.problem.SetText("Opening…")
		submit(p.field.Take())
	}
	stop := func() {
		if p.done {
			return
		}
		p.canceled = true
		p.close()
		cancel()
	}
	p.field.OnSubmit(send)
	open := widgets.NewButton("Open", send)
	p.dialog = widgets.ShowDialog(thisRef.app, "Password",
		ui.Column(widgets.NewLabel("“"+name+"” is protected by a password."), widgets.NewLabel("Type it to open the file:"), p.field, p.problem),
		open, widgets.NewButton("Cancel", stop))
	p.dialog.SetWidth(ui.Cells(64))
	p.dialog.OnCancel(stop)
	p.dialog.OnClose(stop) // however it closes: a close not by Open is a cancel
	p.field.Focus()
	return p
}

// again readies the dialog for a try: after a wrong password, saying so.
func (thisRef *passwordPrompt) again(wrong bool) {
	thisRef.busy = false
	thisRef.problem.SetText("")
	if wrong {
		thisRef.problem.SetText("That password doesn't open it. Try again.")
	}
	thisRef.field.Wipe()
	thisRef.field.Focus()
}

// close takes the dialog down, wiping what was typed.
func (thisRef *passwordPrompt) close() {
	if thisRef == nil || thisRef.done {
		return
	}
	thisRef.done = true
	thisRef.field.Wipe()
	thisRef.dialog.Close()
}
