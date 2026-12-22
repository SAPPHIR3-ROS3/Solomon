package systemlanguage

import "golang.org/x/sys/windows"

func preferredTags() []string {
	tags, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil {
		return FromEnvironment()
	}
	return append(tags, FromEnvironment()...)
}
