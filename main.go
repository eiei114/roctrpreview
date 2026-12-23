// Command roctrpreview shows your Roblox icon and thumbnail among real, current games.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
)

// version is set by the release build.
var version = "dev"

const usage = `roctrpreview - see your Roblox icon and thumbnail among real, current games

Usage: roctrpreview <command> [flags]

  open      start if needed and open the preview in your browser
  start     start in the background
  status    show whether it is running, and its URL
  stop      stop the background server
  serve     run in the foreground
  doctor    check the data folder, the server and the Roblox connection
  version   print the version

Flags:
  --port N   port to use (default 8765, or ROCTRPREVIEW_PORT).
             If the default is taken, start and open try the next 20.
  --host H   address to listen on (default 127.0.0.1, or ROCTRPREVIEW_HOST)
  --json     machine-readable output
`

type options struct {
	host    string
	port    int
	portSet bool
	json    bool
	dir     string
}

// state is what start leaves behind so that status and stop can find the server.
type state struct {
	PID       int       `json:"pid"`
	Host      string    `json:"host"`
	Port      int       `json:"port"`
	URL       string    `json:"url"`
	Version   string    `json:"version"`
	StartedAt time.Time `json:"startedAt"`
	Log       string    `json:"log"`
}

type result struct {
	OK      bool   `json:"ok"`
	Running bool   `json:"running"`
	Message string `json:"message"`
	*state
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		if !errors.Is(err, errReported) {
			fmt.Fprintln(os.Stderr, "roctrpreview:", err)
		}
		os.Exit(1)
	}
}

// errReported means the failure is already in the command's own output.
var errReported = errors.New("failed")

func run(args []string, out io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(out, usage)
		return nil
	}
	command := args[0]
	switch command {
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return nil
	case "version", "--version":
		fmt.Fprintln(out, "roctrpreview", version)
		return nil
	}

	opts, err := parseOptions(args[1:])
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(out, usage)
		return nil
	}
	if err != nil {
		return err
	}

	var res result
	switch command {
	case "serve":
		return serve(opts.host, opts.port, opts.dir)
	case "doctor":
		return doctor(opts, out)
	case "start":
		res, err = start(opts)
	case "open":
		if res, err = start(opts); err == nil {
			if openErr := openBrowser(res.URL); openErr != nil {
				res.Message = "Open this URL: " + res.URL
			} else {
				res.Message = "Opened " + res.URL
			}
		}
	case "status":
		res = status(opts)
	case "stop":
		res, err = stop(opts)
	default:
		return fmt.Errorf("unknown command %q (try roctrpreview help)", command)
	}
	if err != nil {
		if opts.json {
			printJSON(out, map[string]any{"ok": false, "error": err.Error()})
			return errReported
		}
		return err
	}
	if opts.json {
		printJSON(out, res)
	} else {
		fmt.Fprintln(out, res.Message)
	}
	return nil
}

func parseOptions(args []string) (options, error) {
	opts := options{host: "127.0.0.1", port: 8765}
	if v := os.Getenv("ROCTRPREVIEW_HOST"); v != "" {
		opts.host = v
	}
	if v := os.Getenv("ROCTRPREVIEW_PORT"); v != "" {
		port, err := strconv.Atoi(v)
		if err != nil {
			return opts, fmt.Errorf("ROCTRPREVIEW_PORT is not a number: %q", v)
		}
		opts.port = port
	}
	flags := flag.NewFlagSet("roctrpreview", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&opts.host, "host", opts.host, "")
	flags.IntVar(&opts.port, "port", opts.port, "")
	flags.BoolVar(&opts.json, "json", false, "")
	if err := flags.Parse(args); err != nil {
		return opts, err
	}
	if flags.NArg() > 0 {
		return opts, fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	flags.Visit(func(f *flag.Flag) { opts.portSet = opts.portSet || f.Name == "port" })

	base, err := os.UserCacheDir()
	if err != nil {
		return opts, err
	}
	opts.dir = filepath.Join(base, "roctrpreview")
	return opts, os.MkdirAll(opts.dir, 0o755)
}

func (o options) statePath() string { return filepath.Join(o.dir, "server.json") }

func pageURL(host string, port int) string {
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(port)) + "/"
}

// probe returns nil unless a roctrpreview server answers at pageURL.
func probe(url string) *health {
	client := http.Client{Timeout: time.Second}
	res, err := client.Get(url + "api/health")
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	var h health
	if json.NewDecoder(res.Body).Decode(&h) != nil || h.App != appID {
		return nil
	}
	return &h
}

// running returns the background server, or nil. The process ID has to match
// the one the server reports, so stop never kills an unrelated process.
func running(opts options) *state {
	raw, err := os.ReadFile(opts.statePath())
	if err != nil {
		return nil
	}
	var s state
	if json.Unmarshal(raw, &s) != nil {
		return nil
	}
	if h := probe(s.URL); h == nil || h.PID != s.PID {
		return nil
	}
	return &s
}

func status(opts options) result {
	if s := running(opts); s != nil {
		return result{OK: true, Running: true, Message: "Running at " + s.URL, state: s}
	}
	return result{OK: true, Message: "Not running"}
}

func stop(opts options) (result, error) {
	s := running(opts)
	if s != nil {
		process, err := os.FindProcess(s.PID)
		if err == nil {
			err = process.Kill()
		}
		if err != nil {
			return result{}, fmt.Errorf("could not stop process %d: %w", s.PID, err)
		}
		for i := 0; i < 50 && probe(s.URL) != nil; i++ {
			time.Sleep(50 * time.Millisecond)
		}
	}
	if err := os.Remove(opts.statePath()); err != nil && !os.IsNotExist(err) {
		return result{}, err
	}
	if s == nil {
		return result{OK: true, Message: "Not running"}, nil
	}
	return result{OK: true, Message: "Stopped"}, nil
}

func start(opts options) (result, error) {
	if s := running(opts); s != nil {
		moved := opts.portSet && s.Port != opts.port
		if s.Version == version && !moved {
			return result{OK: true, Running: true, Message: "Already running at " + s.URL, state: s}, nil
		}
		// Another version, or another port was asked for: replace it.
		if _, err := stop(opts); err != nil {
			return result{}, err
		}
	}

	port, err := freePort(opts)
	if err != nil {
		return result{}, err
	}
	executable, err := os.Executable()
	if err != nil {
		return result{}, err
	}
	logPath := filepath.Join(opts.dir, "server.log")
	log, err := os.Create(logPath)
	if err != nil {
		return result{}, err
	}
	defer log.Close()

	cmd := exec.Command(executable, "serve", "--host", opts.host, "--port", strconv.Itoa(port))
	cmd.Stdout, cmd.Stderr = log, log
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return result{}, err
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()

	s := &state{
		PID: cmd.Process.Pid, Host: opts.host, Port: port, URL: pageURL(opts.host, port),
		Version: version, StartedAt: time.Now(), Log: logPath,
	}
	deadline := time.After(10 * time.Second)
	for {
		if h := probe(s.URL); h != nil && h.PID == s.PID {
			break
		}
		select {
		case <-exited:
			tail, _ := os.ReadFile(logPath)
			return result{}, fmt.Errorf("server exited: %s", tail)
		case <-deadline:
			_ = cmd.Process.Kill()
			return result{}, fmt.Errorf("server did not answer at %s (log: %s)", s.URL, logPath)
		case <-time.After(50 * time.Millisecond):
		}
	}
	if err := writeJSONFile(opts.statePath(), s); err != nil {
		_ = cmd.Process.Kill()
		return result{}, err
	}
	return result{OK: true, Running: true, Message: "Running at " + s.URL, state: s}, nil
}

func freePort(opts options) (int, error) {
	last := opts.port
	if !opts.portSet {
		last += 20
	}
	for port := opts.port; port <= last; port++ {
		listener, err := net.Listen("tcp", net.JoinHostPort(opts.host, strconv.Itoa(port)))
		if err == nil {
			return port, listener.Close()
		}
		if opts.portSet {
			return 0, err
		}
	}
	return 0, fmt.Errorf("no free port between %d and %d", opts.port, last)
}

func openBrowser(url string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", url).Run()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Run()
	default:
		return exec.Command("xdg-open", url).Run()
	}
}

func doctor(opts options, out io.Writer) error {
	type check struct {
		Name   string `json:"name"`
		OK     bool   `json:"ok"`
		Detail string `json:"detail"`
	}
	checks := []check{{"data folder", true, opts.dir}, {"server", true, status(opts).Message}}
	probeFile := filepath.Join(opts.dir, ".write-test")
	if err := os.WriteFile(probeFile, nil, 0o644); err != nil {
		checks[0].OK, checks[0].Detail = false, err.Error()
	}
	_ = os.Remove(probeFile)

	client := newClient(opts.dir)
	ok := checks[0].OK
	for _, sort := range sorts {
		c := check{Name: sort, OK: true}
		games, err := client.fetchSort(sort)
		if err != nil {
			c.OK, c.Detail, ok = false, err.Error(), false
		} else {
			c.Detail = fmt.Sprintf("%d games", len(games))
		}
		checks = append(checks, c)
	}

	if opts.json {
		printJSON(out, map[string]any{"ok": ok, "checks": checks})
	} else {
		for _, c := range checks {
			mark := "ok  "
			if !c.OK {
				mark = "FAIL"
			}
			fmt.Fprintf(out, "%s  %-17s %s\n", mark, c.Name, c.Detail)
		}
	}
	if !ok {
		return errReported
	}
	return nil
}

func printJSON(out io.Writer, value any) {
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(value)
}

// writeJSONFile replaces path in one step, so readers never see half a file.
func writeJSONFile(path string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
