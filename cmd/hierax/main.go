package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"hierax/internal/panel"
	"hierax/internal/saved"
)

func main() {
	limitMemory(os.Getenv("GOMEMLIMIT"))
	port := flag.Int("port", 0, "TCP port for the panel; 0 lets the system pick a free one")
	noOpen := flag.Bool("no-open", false, "do not open the browser")
	byChat := flag.Bool("chat", false, "opened from a chat: its model reads what is left, and none of this computer starts by itself")
	offline := flag.Bool("offline", false, "do not ask by itself osv.dev for known CVEs, nor the DNS who is behind each name, nor look for the subdomains and the open ports of a web")
	stealth := flag.Bool("stealth", false, "look at a web with few requests: its page and its scripts, as a browser does. No guesses, subdomains nor ports")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: hierax [options] [folder | https://github.com/owner/name | http://localhost:8000]")
		flag.PrintDefaults()
		fmt.Fprint(os.Stderr, commandHelp)
	}
	flag.Parse()
	if *stealth && flag.NArg() > 1 {
		fmt.Fprintln(os.Stderr, "-stealth is for opening a web: hierax -stealth https://example.com")
		os.Exit(2)
	}
	if text, ok, err := command(flag.Args()); ok {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Print(text)
		return
	}
	if flag.Arg(0) == "help" || flag.NArg() > 1 || *port < 0 || *port > 65535 {
		flag.Usage()
		os.Exit(2)
	}
	destination := flag.Arg(0)
	if destination == "" && *byChat {
		destination = projectHere()
	}
	if destination != "" {
		var err error
		if destination, err = panel.Where(destination); err != nil {
			fmt.Fprintln(os.Stderr, err.Error()+`. "hierax help" lists what can be asked for`)
			os.Exit(2)
		}
	}
	l, changed, err := panel.Listen(*port)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Cannot open a port:", err)
		os.Exit(2)
	}
	if changed {
		fmt.Printf("Port %d cannot be used; using another free one.\n", *port)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	p := panel.New(l, saved.Folder())
	if *byChat {
		p.ReadByChat()
	}
	if !*offline {
		p.AskOutside()
	}
	if *stealth {
		p.GoLightly()
	}
	if destination != "" {
		p.Analyze(destination)
	}
	srv := &http.Server{Handler: p, ReadHeaderTimeout: 5 * time.Second}
	go srv.Serve(l)
	shown := p.Address()
	if *byChat {
		if name, forget, err := hideAddress(shown); err == nil {
			defer forget()
			shown = name
		}
	}
	fmt.Println("Hierax is at", shown)
	fmt.Println("It can only be opened from this computer. Ctrl+C closes it; only the map stays, without code, in the \"maps\" folder.")
	if !*noOpen {
		openBrowser(p.Address())
	}
	<-ctx.Done()
	p.Erase()
	end, stopRun := context.WithTimeout(context.Background(), 2*time.Second)
	defer stopRun()
	srv.Shutdown(end)
}

func projectHere() string {
	here, err := os.Getwd()
	home, _ := os.UserHomeDir()
	if err != nil || here == home || here == filepath.Dir(here) {
		return ""
	}
	return here
}

func openBrowser(dir string) {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", dir)
	case "darwin":
		c = exec.Command("open", dir)
	default:
		c = exec.Command("xdg-open", dir)
	}
	if c.Start() == nil {
		go c.Wait()
	}
}
