package main

import (
	"embed"
	"flag"
	"fmt"
	"log"
	"net/http"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	previewAddr := flag.String("preview-http", "", "Serve desktop UI + HTTP RPC preview on address (e.g. 127.0.0.1:19420)")
	flag.Parse()

	svc, err := NewDesktopService()
	if err != nil {
		log.Fatalf("初始化桌面服务失败: %v", err)
	}
	defer svc.Close()

	if *previewAddr != "" {
		handler := newDesktopHTTPHandler(svc, newStaticFSHandler(assets), true)
		fmt.Printf("Noctua HTTP preview listening on http://%s\n", *previewAddr)
		if err := http.ListenAndServe(*previewAddr, handler); err != nil {
			log.Fatal(err)
		}
		return
	}

	staticHandler := application.AssetFileServerFS(assets)
	muxHandler := newDesktopHTTPHandler(svc, staticHandler, false)

	app := application.New(application.Options{
		Name:        "Noctua",
		Description: "Z-Library desktop resource aggregator & transfer workbench for search, mirror probing, WeRead/Kindle sync, and e-book metadata management",
		Services: []application.Service{
			application.NewService(svc),
		},
		Assets: application.AssetOptions{
			Handler: muxHandler,
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})
	svc.SetApp(app)

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:          "Noctua",
		Width:          1320,
		Height:         840,
		MinWidth:       1020,
		MinHeight:      680,
		EnableFileDrop: true,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 52,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(243, 241, 236),
		URL:              "/",
	})
	win.OnWindowEvent(events.Mac.WindowFileDraggingEntered, func(_ *application.WindowEvent) {
		svc.emit("filedrop:dragging", true)
	})
	win.OnWindowEvent(events.Mac.WindowFileDraggingExited, func(_ *application.WindowEvent) {
		svc.emit("filedrop:dragging", false)
	})
	win.OnWindowEvent(events.Mac.WindowFileDraggingPerformed, func(_ *application.WindowEvent) {
		svc.emit("filedrop:dragging", false)
	})
	win.OnWindowEvent(events.Common.WindowFilesDropped, func(ev *application.WindowEvent) {
		svc.emit("filedrop:dragging", false)
		go svc.HandleDroppedFiles(ev.Context().DroppedFiles())
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
