package whisper

import "strings"

const multilingualVocab = 51865

var languages = strings.Fields(`en zh de es ru ko fr ja pt tr pl ca nl ar sv it id hi fi vi he uk el ms cs ro da hu ta no
th ur hr bg lt la mi ml cy sk te fa lv bn sr az sl kn et mk br eu is hy ne mn bs kk sq sw gl mr pa si km sn yo so af oc
ka be tg sd gu am yi lo uz fo ht ps tk nn mt sa lb my bo tl mg as tt haw ln ha ba jw su yue`)

type tokenSet struct {
	end, start, translate, transcribe, speaker, previous, noSpeech, noTimes, time int
	languages, space                                                              int
}

func newTokenSet(vocab int, words []string) tokenSet {
	extra := vocab - multilingualVocab
	t := tokenSet{end: 50257, start: 50258, languages: 99 + extra}
	t.translate = t.start + t.languages + 1
	t.transcribe, t.speaker, t.previous = t.translate+1, t.translate+2, t.translate+3
	t.noSpeech, t.noTimes, t.time = t.translate+4, t.translate+5, t.translate+6
	for i, word := range words {
		if word == " " {
			t.space = i
		}
	}
	return t
}
