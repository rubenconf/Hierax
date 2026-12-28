package panel

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

const (
	longestQuestion  = 500
	questionsWaiting = 8
	patience         = 45 * time.Second
)

var aPath = regexp.MustCompile(`^([A-Za-z]:|[\\/~.]|\w+://)`)

type chatLine struct {
	news      chan string
	listening int
	known     bool
	opening   string
}

func isQuestion(s string) bool {
	return !aPath.MatchString(s) && (strings.Contains(s, " ") || strings.HasSuffix(s, "?"))
}

func (p *Panel) askChat(question string) (string, error) {
	p.mu.Lock()
	known, listening := p.chat.known, p.chat.listening > 0
	p.mu.Unlock()
	switch {
	case !known:
		return "", errors.New("No chat is listening to this page: ask it there")
	case len(question) > longestQuestion:
		return "", fmt.Errorf("The question is too long: %d characters at most", longestQuestion)
	case !p.tellChat("ASKED in the bar of the page: " + strings.Join(strings.Fields(question), " ")):
		return "", errors.New("The chat has too many questions waiting")
	case !listening:
		return "The chat is busy: it will see it when it finishes", nil
	}
	return "Asked in the chat", nil
}

func (p *Panel) tellChat(news string) bool {
	select {
	case p.chat.news <- news:
		return true
	default:
		return false
	}
}

func (p *Panel) tellOpened(destination string) {
	p.mu.Lock()
	tell := p.chat.known && p.chat.opening == destination
	p.chat.opening = ""
	p.mu.Unlock()
	if tell {
		p.tellChat("OPENED in the bar of the page: " + destination)
	}
}

func (p *Panel) Wait(ctx context.Context) string {
	p.listen(1)
	defer p.listen(-1)
	select {
	case news := <-p.chat.news:
		return news + "\n"
	case <-ctx.Done():
	case <-time.After(patience):
	}
	return ""
}

func (p *Panel) listen(more int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.chat.known = true
	p.chat.listening += more
}
