package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework Carbon
#include <stdlib.h>
#include "tray_darwin.h"
*/
import "C"

import "strings"

var onTrayAction func(action int, ideaID string)

//export goTrayAction
func goTrayAction(action C.int, ideaID *C.char) {
	id := C.GoString(ideaID)
	// Called on the main thread; anything touching Wails must not block it.
	go onTrayAction(int(action), id)
}

const (
	trayShow     = C.TrayShow
	trayOpenIdea = C.TrayOpenIdea
	trayQuit     = C.TrayQuit
)

func startTray(icon []byte, handle func(action int, ideaID string), capture func(title, notes, kind string) error) {
	onTrayAction = handle
	onCapture = capture
	C.trayInit(C.CBytes(icon), C.int(len(icon)))
}

func setTrayIdeas(ideas []Idea) {
	var b strings.Builder
	for _, i := range ideas {
		title := strings.NewReplacer("\t", " ", "\n", " ").Replace(i.Title)
		if r := []rune(title); len(r) > 60 {
			title = string(r[:57]) + "…"
		}
		b.WriteString(i.ID + "\t" + title + "\n")
	}
	C.traySetIdeas(C.CString(b.String()))
}
