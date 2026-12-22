package test

import (
	"runtime"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/systemlanguage"
)

func TestSystemLanguageName(t *testing.T) {
	for tag, want := range map[string]string{
		"it_IT.UTF-8": "Italian",
		"de_DE@euro":  "German",
		"en-US":       "English",
		"pt_BR.UTF-8": "Brazilian Portuguese",
		"pt_PT":       "Portuguese",
		"zh-Hant-TW":  "Traditional Chinese",
		"zh_CN.UTF-8": "Simplified Chinese",
		"C.UTF-8":     "",
		"POSIX":       "",
		"":            "",
	} {
		if got := systemlanguage.Name(tag); got != want {
			t.Errorf("Name(%q) = %q, want %q", tag, got, want)
		}
	}
}

func TestDefaultResponseLanguageFollowsEnvironment(t *testing.T) {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		t.Skip("the operating system preference takes precedence over the environment")
	}
	for _, tc := range []struct{ all, messages, lang, language, want string }{
		{lang: "it_IT.UTF-8", want: "Italian"},
		{messages: "fr_FR.UTF-8", lang: "it_IT.UTF-8", want: "French"},
		{all: "es_ES.UTF-8", messages: "fr_FR.UTF-8", lang: "it_IT.UTF-8", want: "Spanish"},
		{lang: "en_US.UTF-8", language: "xx:de:en", want: "German"},
		{all: "C.UTF-8", lang: "it_IT.UTF-8", language: "it", want: "English"},
		{want: "English"},
	} {
		t.Setenv("LC_ALL", tc.all)
		t.Setenv("LC_MESSAGES", tc.messages)
		t.Setenv("LANG", tc.lang)
		t.Setenv("LANGUAGE", tc.language)
		root := config.EmptyRoot()
		if got := root.EffectiveResponseLanguage(); got != tc.want {
			t.Errorf("%+v: default = %q", tc, got)
		}
		root.ResponseLanguage = "Japanese"
		if got := root.EffectiveResponseLanguage(); got != "Japanese" {
			t.Errorf("%+v: saved language ignored: %q", tc, got)
		}
	}
}
