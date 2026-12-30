package installprogress

import (
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/muesli/termenv"
	"golang.org/x/term"
)

const frameInterval = 90 * time.Millisecond

type Group struct {
	Name  string
	Steps []string
}

type Fact struct {
	Name  string
	Value string
	Note  string
}

type Options struct {
	Title   string
	Version string
	Info    string
	Groups  []Group
	Started time.Time
}

type step struct {
	name  string
	group string
}

type activeStep struct {
	step
	title    string
	detail   string
	started  time.Time
	skipped  string
	warnings []string
	tail     []string
	download download
}

type download struct {
	started     time.Time
	done, total int64
}

type View struct {
	mu        sync.Mutex
	out       io.Writer
	now       func() time.Time
	size      func() (int, int)
	style     style
	options   Options
	pending   []step
	active    *activeStep
	group     string
	partial   []byte
	drawn     bool
	suspended bool
	closed    bool
	frame     int
	stop      chan struct{}
	restore   func() error
}

func Supported(file *os.File) bool {
	return term.IsTerminal(int(file.Fd())) && os.Getenv("TERM") != "dumb" && os.Getenv("CI") == ""
}

func Start(file *os.File, options Options) *View {
	restore, err := termenv.EnableVirtualTerminalProcessing(termenv.NewOutput(file))
	if err != nil {
		restore = nil
	}
	size := func() (int, int) {
		columns, rows, err := term.GetSize(int(file.Fd()))
		if err != nil || columns <= 0 || rows <= 0 {
			return 80, 24
		}
		return columns, rows
	}
	view := newView(file, options, newStyle(file, termenv.EnvColorProfile()), size, time.Now)
	view.restore = restore
	view.stop = make(chan struct{})
	go view.animate(view.stop)
	return view
}

func newView(out io.Writer, options Options, style style, size func() (int, int), now func() time.Time) *View {
	view := &View{out: out, now: now, size: size, style: style, options: options}
	if view.options.Started.IsZero() {
		view.options.Started = now()
	}
	for _, group := range options.Groups {
		for _, name := range group.Steps {
			view.pending = append(view.pending, step{name: name, group: group.Name})
		}
	}
	view.print(hideCursor)
	view.printLines(view.header()...)
	view.draw()
	return view
}

func (v *View) animate(stop <-chan struct{}) {
	ticker := time.NewTicker(frameInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			v.mu.Lock()
			v.frame++
			v.draw()
			v.mu.Unlock()
		}
	}
}

func (v *View) DownloadProgress(done, total int64) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.active == nil {
		return
	}
	current := &v.active.download
	if current.started.IsZero() || done < current.done || total != current.total {
		current.started = v.now()
	}
	current.done, current.total = done, total
	if total > 0 && done >= total {
		*current = download{}
	}
}

func (v *View) Note(text string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.commit()
	v.printLines(v.style.warn.Render("  " + text))
	v.draw()
}

func (v *View) Finish(message string, facts ...Fact) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.commit()
	v.pending = nil
	elapsed := v.now().Sub(v.options.Started)
	v.printLines("", v.style.ok.Render(v.style.glyphs.done)+" "+v.style.strong.Render(message)+v.style.muted.Render(", "+coarse(elapsed)))
	v.printLines(v.facts(facts)...)
	v.close()
}

func (v *View) Fail(message string, facts ...Fact) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.partial) > 0 {
		v.line(string(v.partial))
		v.partial = nil
	}
	v.erase()
	v.pending = nil
	if active := v.active; active != nil {
		v.active = nil
		elapsed := v.now().Sub(active.started)
		v.printLines(v.row(v.style.bad.Render(v.style.glyphs.failed), v.style.strong.Render(active.name), v.style.bad.Render("failed after "+precise(elapsed))))
		if len(active.tail) > 0 {
			v.printLines("")
		}
		for _, line := range active.tail {
			v.printLines(v.style.bad.Render("  " + line))
		}
	}
	v.printLines("")
	for _, line := range strings.Split(strings.TrimSpace(message), "\n") {
		v.printLines("  " + line)
	}
	v.printLines(v.facts(facts)...)
	v.close()
}

func (v *View) Detach(message string, facts ...Fact) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.erase()
	v.pending, v.active = nil, nil
	v.printLines("", "  "+message)
	v.printLines(v.facts(facts)...)
	v.close()
}

func (v *View) begin(name string) {
	if v.active != nil && v.active.name == name {
		v.resume()
		return
	}
	v.commit()
	next := step{name: name, group: v.group}
	for index, candidate := range v.pending {
		if candidate.name == name {
			next = candidate
			v.pending = append(v.pending[:index:index], v.pending[index+1:]...)
			break
		}
	}
	if next.group != v.group {
		v.erase()
		v.group = next.group
		v.printLines("", v.style.strong.Render("  "+next.group))
	}
	v.active = &activeStep{step: next, started: v.now()}
	v.draw()
}

func (v *View) commit() {
	v.resume()
	active := v.active
	if active == nil {
		return
	}
	v.erase()
	v.active = nil
	if active.skipped != "" {
		v.printLines(v.row(v.style.muted.Render(v.style.glyphs.skipped), v.style.muted.Render(active.name), v.style.muted.Render(active.skipped)))
	} else {
		elapsed := precise(v.now().Sub(active.started))
		if active.title != "" {
			elapsed = "waited " + elapsed
		}
		v.printLines(v.row(v.style.ok.Render(v.style.glyphs.done), active.name, v.style.muted.Render(elapsed)))
	}
	for _, warning := range active.warnings {
		v.printLines(v.style.warn.Render("    " + warning))
	}
}

func (v *View) suspend() {
	if v.suspended || v.active == nil {
		return
	}
	v.erase()
	v.printLines(v.row(v.style.warn.Render(v.style.glyphs.attention), v.style.strong.Render(v.active.name), v.style.warn.Render("administrator password")))
	v.print(showCursor)
	v.suspended = true
}

func (v *View) resume() {
	if v.suspended {
		v.suspended = false
		v.print(hideCursor)
	}
}

func (v *View) close() {
	if v.closed {
		return
	}
	v.closed = true
	v.print(showCursor)
	if v.stop != nil {
		close(v.stop)
	}
	if v.restore != nil {
		_ = v.restore()
	}
}
