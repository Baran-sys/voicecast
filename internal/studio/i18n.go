package studio

import "sync/atomic"

// uiLanguage is "en" or "tr"; English is the default.
var uiLanguage atomic.Value

func init() { uiLanguage.Store("en") }

// language is the language of the messages the app shows.
func language() string {
	if v, _ := uiLanguage.Load().(string); v == "tr" {
		return "tr"
	}
	return "en"
}

// msg gives the text in the language chosen in the interface.
func msg(en, tr string) string {
	if language() == "tr" {
		return tr
	}
	return en
}

func setUILanguage(value string) {
	if value == "tr" {
		uiLanguage.Store("tr")
		return
	}
	uiLanguage.Store("en")
}
