package drawing

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

type knownThing struct {
	device
	direction, via, carries string
	lookup                  *regexp.Regexp
	back                    *regexp.Regexp
}

var knownThings = []knownThing{
	{device{"camera", "camera", "Computer camera", "A camera connected to this computer, from which the program takes images.", nil}, "enters", "this computer's camera system", "images",
		regexp.MustCompile(`av_find_input_format\("(dshow|v4l2|avfoundation)|VIDIOC_|cv::VideoCapture|cv2\.VideoCapture|AVCaptureDevice`), nil},
	{device{"sound", "sound", "Sound device", "The sound card or audio interface through which audio comes in and goes out.", nil}, "exits", "this computer's sound system", "sound",
		regexp.MustCompile(`AudioDeviceManager|Pa_OpenStream|RtAudio|snd_pcm_open|IAudioClient|sounddevice`), regexp.MustCompile(`(?i)\binput(s|Params|Parameters|Buffer|ChannelData)\b\s*[,.)[=]|InputStream|SND_PCM_STREAM_CAPTURE|IAudioCaptureClient`)},
	{device{"process", "program", "Another program", "A separate program that this one launches.", nil}, "exits", "launching another process", "orders",
		regexp.MustCompile(`CreateProcess\w*\(|posix_spawnp?\(|execvp?\(|\bpopen\(|subprocess\.|exec\.Command|child_process`), nil},
}

var (
	foreignPage = regexp.MustCompile(`(?i)\.(html?|js|mjs|ts|jsx|tsx|vue|svelte)$`)
	usesPhone   = regexp.MustCompile(`(?i)(^|[^a-z])(phone|mobile|movil|móvil|android|iphone|ios)([^a-z]|$)|Phone|Mobile`)
	outsideDone = regexp.MustCompile(`getUserMedia\(|\bfetch\(|await ask\(|new WebSocket|sendBeacon`)
)

func (h *Facts) recognize(d *Drawing, onlyNetwork bool) *outside {
	x := &outside{}
	for i, s := range h.network {
		if slices.ContainsFunc(d.Flows, func(f Flow) bool { return f.Network != nil && f.Network.File == s.File }) {
			continue
		}
		a := device{fmt.Sprint("net-", i), "computer", "Another device on the network", "A device that connects to this computer over the network.", nil}
		if usesPhone.MatchString(s.File) {
			a.Shape, a.Name, a.What = "phone", "Phone on the network", "A phone that connects to this computer over the network."
		}
		e := link{Device: a.ID, Direction: "enters", Via: map[bool]string{true: "network, encrypted with TLS", false: "network, unencrypted"}[s.Encrypted], Port: s.Port, Carries: fmt.Sprintf("%d kinds of request", len(s.Requests))}
		e.What = "The other device opens this computer's address, and the program answers its requests."
		e.Code = append(h.quotes(foreignPage, outsideDone, "outside", 3), h.quotes(regexp.MustCompile("^"+regexp.QuoteMeta(s.File)+"$"), regexp.MustCompile(`\.(Post|Get|Put|listen|bind\w*)\(|https?://`), "inside", 3)...)
		x.Devices, x.Links = append(x.Devices, a), append(x.Links, e)
	}
	for _, c := range knownThings {
		if cs := h.quotes(regexp.MustCompile(`(?i)\.(c|cc|cpp|h|hpp|py|go|rs|java|kt|cs|swift)$`), c.lookup, "inside", 3); !onlyNetwork && len(cs) > 0 {
			x.Devices = append(x.Devices, c.device)
			e := link{Device: c.ID, Direction: c.direction, Via: c.via, Carries: c.carries, Code: cs}
			if c.back != nil {
				stem := strings.TrimSuffix(cs[0].File, path.Ext(cs[0].File))
				in := h.quotes(regexp.MustCompile("^"+regexp.QuoteMeta(stem)+`\.\w+$`), c.back, "inside", 1)
				e.Both, e.Code = len(in) > 0, append(e.Code, in...)
			}
			x.Links = append(x.Links, e)
		}
	}
	return x
}

func (h *Facts) quotes(file, line *regexp.Regexp, side string, n int) (r []Chunk) {
	for _, f := range h.edges {
		for i, l := range f.Lines {
			if file.MatchString(f.File) && line.MatchString(l) && len(r) < n {
				r = append(r, Chunk{Side: side, File: f.File, Line: f.FirstLine + i, Text: strings.TrimSpace(l)})
			}
		}
	}
	return r
}
