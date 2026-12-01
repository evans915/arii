package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"arii/internal/roller"
	"arii/internal/session"
	"arii/internal/slot"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

var version = "dev"

func init() {
	application.RegisterEvent[session.State](session.EventState)
	application.RegisterEvent[session.RollEvent](session.EventRoll)
	application.RegisterEvent[string](session.EventError)
	application.RegisterEvent[session.RollAsk](session.EventAsk)
	application.RegisterEvent[session.BlindRequest](session.EventBlind)
	application.RegisterEvent[string](session.EventRevealed)
	application.RegisterEvent[[]session.RollEvent](session.EventHistory)
	application.RegisterEvent[string](session.EventLink)
}

func main() {
	entropy := roller.NewEntropy()
	hybrid := roller.NewHybridRoller(entropy)

	var app *application.App
	sessions := session.NewManager(func(event string, data any) {
		app.Event.Emit(event, data)
	}, session.RelaySettings{})
	if path, err := session.DefaultSettingsPath(); err == nil {
		if err := session.UseSettingsFile(sessions, path); err != nil {
			log.Printf("relay settings: %v", err)
		}
	}

	// Windows skips OnShutdown when the window closes, and Run may never return on macOS.
	shutdown := sync.OnceFunc(func() {
		session.Shutdown(sessions)
		entropy.Stop()
	})

	var window *application.WebviewWindow
	app = application.New(application.Options{
		SingleInstance: singleInstance(func(args []string) {
			for _, arg := range args {
				if strings.HasPrefix(arg, "arii:") {
					session.OpenLink(sessions, arg)
				}
			}
			if window != nil {
				window.Restore()
				window.Focus()
			}
		}),
		Name:        "arii",
		Description: "Actually, Random Is Impossible.\nOS CSPRNG ⊕ drand dice roller.\nVersion " + version,
		Services: []application.Service{
			application.NewService(hybrid),
			application.NewService(sessions),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		OnShutdown: shutdown,
	})

	// After application.New, so a second launch that only passes on a link has already exited.
	if own, err := claimSlot(); err != nil {
		log.Printf("saved session: %v", err)
	} else {
		defer own.Release()
		if err := session.UseSeatFile(sessions, filepath.Join(own.Dir, "session.json")); err != nil {
			log.Printf("saved session: %v", err)
		}
	}

	app.Event.OnApplicationEvent(events.Common.ApplicationLaunchedWithUrl, func(e *application.ApplicationEvent) {
		session.OpenLink(sessions, e.Context().URL())
	})

	window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "arii — Actually, Random Is Impossible",
		Width:            1200,
		Height:           780,
		MinWidth:         900,
		MinHeight:        620,
		BackgroundColour: application.NewRGB(11, 12, 16),
		URL:              "/",
		Windows:          application.WindowsWindow{Theme: application.Dark},
		Mac:              application.MacWindow{Appearance: application.NSAppearanceNameDarkAqua},
	})

	entropy.Start(app.Context())
	err := app.Run()
	shutdown()
	if err != nil {
		log.Fatal(err)
	}
}

func claimSlot() (*slot.Slot, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	return slot.Claim(filepath.Join(dir, "arii", "sessions"))
}

// Wails won't start with SingleInstance on Linux if there's no D-Bus.
func singleInstance(onSecond func(args []string)) *application.SingleInstanceOptions {
	if slices.Contains(os.Args[1:], "--new-instance") || runtime.GOOS == "darwin" ||
		(runtime.GOOS == "linux" && os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "") {
		return nil
	}
	id := "io.github.arii.dice"
	if exe, err := os.Executable(); err == nil && strings.HasPrefix(filepath.Base(exe), "arii-dev") {
		id += ".dev"
	}
	return &application.SingleInstanceOptions{
		UniqueID:               id,
		OnSecondInstanceLaunch: func(data application.SecondInstanceData) { onSecond(data.Args) },
	}
}
