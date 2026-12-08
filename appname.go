package main

import (
	"strings"

	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo"
)

// The app's name in the languages it ships: 喵译 in Simplified Chinese,
// 喵譯 in Traditional Chinese, Myaoi everywhere else. The bundles, the
// installers and the desktop entries name it from the catalogs of
// locales/ (mygo.appName); the windows and menus of the app itself read
// appName.
const (
	nameHans = "喵译"
	nameHant = "喵譯"
	nameEn   = "Myaoi"
)

// preferredLanguages is the system's list of preferred languages, which
// tests replace: reading it needs the app's main thread, which tests run
// without.
var preferredLanguages = mygo.App.PreferredLanguages

// appName is the app's name in the active UI language: Simplified Chinese
// users see 喵译, Traditional Chinese users 喵譯, everyone else Myaoi.
func appName() string {
	return locales.AppName()
}

// nameForLanguages resolves the name for a list of preferred language
// tags. The first of them is the language the system shows, as macOS
// picks it for the app's own texts: a Chinese one names the app in
// Chinese, any other in English.
func nameForLanguages(langs []string) string {
	if len(langs) == 0 {
		return nameEn
	}
	l := strings.ToLower(strings.ReplaceAll(langs[0], "_", "-"))
	if !strings.HasPrefix(l, "zh") {
		return nameEn
	}
	// Traditional Chinese: the Hant script, or the regions that write it
	// where the tag names no script.
	if strings.Contains(l, "hant") {
		return nameHant
	}
	if strings.Contains(l, "hans") {
		return nameHans
	}
	for _, region := range []string{"-tw", "-hk", "-mo"} {
		if strings.Contains(l, region) {
			return nameHant
		}
	}
	return nameHans
}
