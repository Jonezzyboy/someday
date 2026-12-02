package main

import (
	"embed"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var icon []byte

//go:embed build/trayicon.png
var trayIcon []byte

func main() {
	configDir, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	settings, err := loadSettings(configDir)
	if err != nil {
		log.Fatal(err)
	}
	store, err := OpenStore(filepath.Join(settings.DataDir, "ideas.json"))
	if err != nil {
		log.Fatal(err)
	}
	if len(os.Args) > 1 {
		if cmd, ok := commands[os.Args[1]]; ok {
			if err := cmd(store, os.Args[2:], os.Stdout, os.Stderr); err != nil {
				fmt.Fprintln(os.Stderr, "someday:", err)
				os.Exit(1)
			}
			return
		}
	}
	app := &App{store: store, configDir: configDir, trayIcon: trayIcon, settings: settings}

	emit := func(name string) func(*menu.CallbackData) {
		return func(*menu.CallbackData) { runtime.EventsEmit(app.ctx, "menu", name) }
	}
	fileMenu := menu.NewMenu()
	fileMenu.AddText("New Idea", keys.CmdOrCtrl("n"), emit("new"))
	fileMenu.AddText("Command Palette…", keys.CmdOrCtrl("k"), emit("palette"))
	fileMenu.AddSeparator()
	fileMenu.AddText("Import…", nil, emit("import"))
	fileMenu.AddText("Export…", keys.Combo("e", keys.CmdOrCtrlKey, keys.ShiftKey), emit("export"))
	fileMenu.AddSeparator()
	fileMenu.AddText("Settings…", keys.CmdOrCtrl(","), emit("settings"))

	appMenu := menu.NewMenu()
	appMenu.Append(menu.AppMenu())
	appMenu.Append(menu.SubMenu("File", fileMenu))
	// Without an Edit menu macOS routes no ⌘C/⌘V/⌘Z to the webview's inputs.
	appMenu.Append(menu.EditMenu())
	appMenu.Append(menu.WindowMenu())

	err = wails.Run(&options.App{
		Title:     "Someday",
		Width:     1040,
		Height:    720,
		MinWidth:  720,
		MinHeight: 460,
		AssetServer: &assetserver.Options{
			Assets:  assets,
			Handler: attachmentHandler(store.AttachmentsDir),
		},
		BackgroundColour:  &options.RGBA{A: 0},
		HideWindowOnClose: true,
		Menu:              appMenu,
		OnStartup:         app.startup,
		Mac: &mac.Options{
			TitleBar:             mac.TitleBarHiddenInset(),
			WebviewIsTransparent: true,
			WindowIsTranslucent:  true,
			About: &mac.AboutInfo{
				Title:   "Someday",
				Message: "Inbox for future app ideas, code snippets and bugs.",
				Icon:    icon,
			},
		},
		Bind: []interface{}{app},
	})
	if err != nil {
		log.Fatal(err)
	}
}
