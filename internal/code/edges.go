package code

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"sync"

	"hierax/internal/secret"
)

type Snippet struct {
	File      string
	FirstLine int
	Lines     []string
}

const (
	around   = 3
	byFile   = 4500
	amongAll = 30000
	maxLine  = 180
)

var touches = []*regexp.Regexp{
	regexp.MustCompile(`\b(bind|listen|accept)(_\w+|AndServe\w*)?\s*\(|SSLServer|createServer|(?i:server)\.(Get|Post|Put|Delete)\(|\bport\b\s*[{=:]+\s*\d|https?://\{`),
	regexp.MustCompile(`\bfetch\(|XMLHttpRequest|new WebSocket|getUserMedia\(|MediaRecorder\(|VideoEncoder\(|await ask\(|sendBeacon`),
	regexp.MustCompile(`avformat_open_input|av_find_input_format|/dev/video|VIDIOC_|AudioDeviceManager|initialise\w*Device|CreateProcess\w*\(|posix_spawnp?\(|execvp?\(|\bpopen\(|ChildProcess\b.*\(`),
	regexp.MustCompile(`https?://[\w.-]+\.\w{2,}|curl_easy_|SQLConnect|sqlite3_open|serialport|libusb_|bluetooth|audioDeviceIOCallback\w*\(|Pa_OpenStream|RtAudio|snd_pcm_open|IAudioC\w+Client`),
}

func edges(files []generalFile) (r []Snippet) {
	type finding struct {
		file, line, cls int
	}
	ofEach, lines := make([][]finding, len(files)), make([][]string, len(files))
	var wait sync.WaitGroup
	for i, a := range files {
		wait.Add(1)
		go func() {
			defer wait.Done()
			lines[i] = strings.Split(strings.ReplaceAll(a.text, "\r", ""), "\n")
			for n, l := range lines[i] {
				if t := strings.TrimSpace(l); strings.HasPrefix(t, "//") || strings.HasPrefix(t, "*") || strings.HasPrefix(t, "#include") {
					continue
				}
				if c := slices.IndexFunc(touches, func(x *regexp.Regexp) bool { return x.MatchString(l) }); c >= 0 {
					ofEach[i] = append(ofEach[i], finding{i, n, c})
				}
			}
		}()
	}
	wait.Wait()
	found := slices.Concat(ofEach...)
	slices.SortStableFunc(found, func(a, b finding) int { return cmp.Compare(a.cls, b.cls) })
	picked, spent, total := make([]map[int]bool, len(files)), make([]int, len(files)), 0
	for _, h := range found {
		if picked[h.file] == nil {
			picked[h.file] = map[int]bool{}
		}
		for n := max(0, h.line-around); n <= min(len(lines[h.file])-1, h.line+around); n++ {
			l := min(maxLine, len(lines[h.file][n])) + 6
			if !picked[h.file][n] && spent[h.file]+l < byFile && total+l < amongAll {
				picked[h.file][n] = true
				spent[h.file] += l
				total += l
			}
		}
	}
	for i, a := range files {
		for n, l := range lines[i] {
			if !picked[i][n] {
				continue
			}
			if t := []rune(l); len(t) > maxLine {
				l = string(t[:maxLine]) + "…"
			}
			l = secret.Mask(l)
			if k := len(r) - 1; k >= 0 && r[k].File == a.route && r[k].FirstLine+len(r[k].Lines) == n+1 {
				r[k].Lines = append(r[k].Lines, l)
			} else {
				r = append(r, Snippet{a.route, n + 1, []string{l}})
			}
		}
	}
	return r
}
