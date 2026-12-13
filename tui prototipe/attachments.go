package main

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"solomon-tui-prototypes/attachments"
	"solomon-tui-prototypes/daemon"
)

type attachmentResult struct {
	request uint64
	images  []daemon.Image
	err     error
}

func pasteAttachment(request uint64) tea.Cmd {
	return func() tea.Msg {
		image, err := attachments.Clipboard()
		image.Tag = "clipboard"
		return attachmentResult{request: request, images: []daemon.Image{image}, err: err}
	}
}

func (m model) attachImages(images []daemon.Image) model {
	total := 0
	for _, image := range append(append([]daemon.Image{}, m.images...), images...) {
		total += len(image.Data)
	}
	if total > (attachments.MaxTotalBytes*4/3)+1024 {
		m.status = "Images exceed the 20 MiB total limit"
		return m
	}
	for _, image := range images {
		m.nextImage++
		name := strings.NewReplacer("[", "_", "]", "_", "\r", "_", "\n", "_").Replace(image.Name)
		kind := "img"
		if image.Kind == "file" {
			kind = "file"
		}
		if image.Tag == "clipboard" {
			image.Tag = fmt.Sprintf("[img-%d]", m.nextImage)
		} else {
			image.Tag = fmt.Sprintf("[%s-%d: %s]", kind, m.nextImage, name)
		}
		m.draft = append(m.draft, []rune(" "+image.Tag+" ")...)
		m.images = append(m.images, image)
	}
	m.status = "File attached"
	return m
}

func (m model) promptImages(prompt string) []daemon.Image {
	var images []daemon.Image
	for _, image := range m.images {
		if strings.Contains(prompt, image.Tag) {
			images = append(images, image)
		}
	}
	return images
}

func (m model) backspaceDraft() model {
	draft := string(m.draft)
	trimmed := strings.TrimRight(draft, " ")
	for index, image := range m.images {
		if strings.HasSuffix(trimmed, image.Tag) {
			m.draft = []rune(strings.TrimSuffix(trimmed, image.Tag))
			m.images = append(append([]daemon.Image{}, m.images[:index]...), m.images[index+1:]...)
			return m
		}
	}
	if len(m.draft) > 0 {
		m.draft = m.draft[:len(m.draft)-1]
	}
	return m
}
