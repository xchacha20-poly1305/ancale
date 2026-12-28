package main

import (
	"github.com/egoist/mygo"

	"github.com/xchacha20-poly1305/ancale/internal/icon"
	api "github.com/xchacha20-poly1305/ancale/internal/localapi"
)

func notify(title, body string) {
	_ = mygo.NewNotification(mygo.NotificationOptions{Title: title, Body: body}).Show()
}

func (a *app) confirm(message, action string) bool {
	messageResult, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: a.window, Title: "Ancale", Message: message, Type: mygo.MessageQuestion, Buttons: []string{translate("Cancel"), action}, CancelButton: 0})
	return err == nil && messageResult.Button == 1
}

func needsLogin(s *api.Snapshot) bool {
	return s.BackendState == "NeedsLogin" || s.BackendState == "NoState" || s.Prefs.LoggedOut
}

func connected(s *api.Snapshot) bool {
	return s.Running() || s.BackendState == "Starting" || s.BackendState == "NeedsMachineAuth"
}

func usingExit(s *api.Snapshot) bool {
	return s.Prefs.ExitNodeID != "" || s.Prefs.ExitNodeIP != "" || s.Prefs.AutoExitNode != ""
}

func status(s *api.Snapshot) string {
	if s == nil {
		return translate("Not connected")
	}
	if s.Running() {
		return translate("Connected")
	}
	if needsLogin(s) {
		return translate("Login Required")
	}
	if s.BackendState == "Stopped" {
		return translate("Not connected")
	}
	return s.BackendState
}

func action(s *api.Snapshot) string {
	if needsLogin(s) {
		return translate("Open Browser to Login")
	}
	if connected(s) {
		return translate("Disconnect")
	}
	return translate("Connect")
}

func exitAction(s *api.Snapshot) string {
	if usingExit(s) {
		return translate("Disable exit node")
	}
	return translate("Enable exit node")
}

func (a *app) menu() {
	if !a.config.Tray {
		if a.tray != nil {
			a.tray.Destroy()
			a.tray = nil
		}
		return
	}
	snapshot := a.state.Peek()
	online := snapshot != nil && snapshot.Running()
	if a.tray == nil {
		tray, err := mygo.NewTray(mygo.TrayOptions{
			Icon:    icon.PNG(online, 32),
			ToolTip: "Ancale",
		})
		if err != nil {
			a.message.Set(err.Error())
			return
		}
		a.tray = tray
		tray.OnClick(a.show)
	} else {
		_ = a.tray.SetIcon(icon.PNG(online, 32), false)
	}
	var items []*mygo.MenuItem
	add := func(label string, f func()) {
		items = append(items, &mygo.MenuItem{
			Label: label,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				f()
			},
		})
	}
	add(translate("Show"), a.show)
	if snapshot != nil {
		add(action(snapshot), a.connect)
		if online {
			add(exitAction(snapshot), a.toggleExit)
		}
		if snapshot.Self != nil && len(snapshot.Self.TailscaleIPs) > 0 {
			addr := snapshot.Self.TailscaleIPs[0]
			add(translate("This machine")+" · "+snapshot.Self.Name()+" ("+addr+")", func() { a.copy(addr) })
		}
		if len(snapshot.Profiles) > 1 {
			items = append(items, mygo.Separator())
			for _, profile := range snapshot.Profiles {
				if profile.ID != snapshot.Current.ID {
					add(translate("Switch account")+" · "+profile.Label(), func() { a.switchTo(profile.ID) })
				}
			}
		}
	}
	items = append(items, mygo.Separator())
	add(translate("Quit"), mygo.App.Quit)
	a.tray.SetMenu(mygo.NewMenu(items))
}
