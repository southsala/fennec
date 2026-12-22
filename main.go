package main

import (
	"log"

	"fennec/internal/cache"
	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	_ "github.com/egoist/mygo/locales/zh-Hant"
)

func main() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	store, err := cache.OpenUser()
	if err != nil {
		log.Print("本地缓存不可用: ", err)
	} else {
		defer store.Close()
	}
	// English is the fallback. Fennec uses Simplified Chinese for both Chinese scripts.
	mygo.App.SetLanguages("en", "zh-Hans", "zh-Hant")
	scanner := &Scanner{cache: store}
	desktop := &Desktop{scanner: scanner}
	mygo.Bind(scanner)
	mygo.Bind(&Packages{scanner: scanner})
	mygo.Bind(desktop)
	mygo.App.WhenReady(desktop.start)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
