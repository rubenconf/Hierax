package calls

import (
	"regexp"
	"slices"
	"strings"
)

type Queue struct {
	Name     string
	From, To *Function
	Puts     string
	Takes    string
	Unsure   bool
}

type queueUse struct {
	kind, field string
	puts        bool
	f           *Function
	site        string
}

var (
	queueType = regexp.MustCompile(`(?i)(queue|fifo|ring_?buffer|mailbox)$`)
	putsIn    = regexp.MustCompile(`(?i)^((try|wait|blocking|bulk)_?)*(push|emplace|put|enqueue|write|send)|finishedWrite`)
	takesFrom = regexp.MustCompile(`(?i)^((try|wait|blocking|bulk)_?)*(front|pop|take|dequeue|read|receive)|finishedRead`)
)

func queueOf(f []token, i int) string {
	if !queueType.MatchString(f[i].t) {
		return ""
	}
	s := f[i].t
	if is(f, i+1, "<") {
		for _, t := range chunk(f, i+1, angles(f, i+1)+1) {
			s += t.t
		}
	}
	return s
}

func (b *walker) useQueue(t kind, call string, line int) {
	puts := putsIn.MatchString(call)
	if t.queue == "" || !puts && !takesFrom.MatchString(call) {
		return
	}
	u := queueUse{t.queue, t.field, puts, b.fn, site(b.fn.file, line)}
	if !slices.ContainsFunc(b.l.queues, func(x queueUse) bool { return x.f == u.f && x.puts == u.puts && x.kind == u.kind && x.field == u.field }) {
		b.l.queues = append(b.l.queues, u)
	}
}

func (l *reader) liftHelpers() (r []queueUse) {
	for _, u := range l.queues {
		callers := 0
		for _, f := range l.allOf {
			i := slices.IndexFunc(f.CallsTo, func(c Call) bool { return c.To == u.f })
			if u.f.cls == nil && u.field == "" && i >= 0 {
				callers++
				r = append(r, queueUse{u.kind, "", u.puts, f, f.CallsTo[i].Site})
			}
		}
		if callers == 0 {
			r = append(r, u)
		}
	}
	return r
}

func (l *reader) joinQueues() (r []Queue) {
	l.queues = l.liftHelpers()
	partner := func(u queueUse) bool {
		return u.field != "" && slices.ContainsFunc(l.queues, func(x queueUse) bool { return x.field == u.field && x.puts != u.puts })
	}
	for _, a := range l.queues {
		for _, b := range l.queues {
			if !a.puts || b.puts || a.f.Owner == b.f.Owner {
				continue
			}
			same := a.field != "" && a.field == b.field
			if maybe := a.kind == b.kind && strings.Contains(a.kind, "<") && !partner(a) && !partner(b) && (a.field == "" || b.field == ""); !same && !maybe {
				continue
			}
			name := a.field
			if !same {
				name = a.kind
			}
			r = append(r, Queue{name, a.f, b.f, a.site, b.site, !same})
		}
	}
	return r
}
