// nightshiftd runs kanban cards with the Claude, Codex and Grok CLIs on spare subscription quota.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	listenAddr   = "127.0.0.1:47777"
	launchdLabel = "de.skillbyte.nightshift"
)

func dataDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "Nightshift")
}

func main() {
	// Called as "nightshift" (the symlink install makes): the CLI for adding cards.
	if filepath.Base(os.Args[0]) == "nightshift" {
		cmd := "help"
		if len(os.Args) > 1 {
			cmd = os.Args[1]
		}
		must(runCLI(cmd, os.Args[min(2, len(os.Args)):]))
		return
	}
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "projects", "add", "cards", "move", "delete":
		must(runCLI(cmd, os.Args[2:]))
	case "serve":
		serve()
	case "install":
		must(install())
	case "uninstall":
		must(uninstall())
	default:
		fmt.Fprintln(os.Stderr, "usage: nightshiftd [serve|install|uninstall|projects|add|cards|move]")
		os.Exit(2)
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func serve() {
	dir := dataDir()
	for _, d := range []string{dir, filepath.Join(dir, "runs"), filepath.Join(dir, "worktrees")} {
		must(os.MkdirAll(d, 0o700))
	}
	token, err := loadOrCreateToken(filepath.Join(dir, "token"))
	must(err)

	store, err := OpenStore(filepath.Join(dir, "nightshift.db"))
	must(err)
	must(store.RecoverInterrupted())
	must(store.RequeueLimitFailures())

	usage := NewUsageServiceAt(dataDir())
	runner := NewRunner(store, usage, dir)
	sched := &Scheduler{store: store, runner: runner, usage: usage}
	go sched.Loop()

	if store.Settings().RemoteAccess {
		if err := applyRemoteAccess(true); err != nil {
			log.Printf("remote access: %v", err)
		}
	}

	api := &API{store: store, runner: runner, usage: usage, token: token, dataDir: dir}
	log.Printf("nightshiftd listening on http://%s (data: %s)", listenAddr, dir)
	must(http.ListenAndServe(listenAddr, api.Handler()))
}

func loadOrCreateToken(path string) (string, error) {
	if b, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(b))) > 0 {
		return strings.TrimSpace(string(b)), nil
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := hex.EncodeToString(buf)
	return token, os.WriteFile(path, []byte(token), 0o600)
}

func plistPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", launchdLabel+".plist")
}

// install registers nightshiftd as a launchd agent that starts at login and restarts on crash.
// PATH is copied from the current shell so the agent finds claude, codex, grok, node, etc.
func install() error {
	bin, err := os.Executable()
	if err != nil {
		return err
	}
	bin, _ = filepath.EvalSymlinks(bin)
	logFile := filepath.Join(dataDir(), "nightshiftd.log")
	if err := os.MkdirAll(dataDir(), 0o700); err != nil {
		return err
	}
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>%s</string>
  <key>ProgramArguments</key><array><string>%s</string><string>serve</string></array>
  <key>EnvironmentVariables</key><dict><key>PATH</key><string>%s</string></dict>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>ProcessType</key><string>Background</string>
  <key>StandardOutPath</key><string>%s</string>
  <key>StandardErrorPath</key><string>%s</string>
</dict>
</plist>
`, launchdLabel, xmlEscape(bin), xmlEscape(os.Getenv("PATH")), xmlEscape(logFile), xmlEscape(logFile))
	if err := os.WriteFile(plistPath(), []byte(plist), 0o644); err != nil {
		return err
	}
	_ = exec.Command("launchctl", "unload", plistPath()).Run()
	if out, err := exec.Command("launchctl", "load", "-w", plistPath()).CombinedOutput(); err != nil {
		return fmt.Errorf("launchctl load: %v: %s", err, out)
	}
	fmt.Println("installed and started:", plistPath())
	if link, err := linkCLI(bin); err != nil {
		fmt.Println("couldn't link the nightshift CLI:", err)
	} else {
		fmt.Println("CLI:", link)
	}
	fmt.Println("log:", logFile)
	return nil
}

// linkCLI makes ~/.local/bin/nightshift point at this binary, so agents can add cards.
func linkCLI(bin string) (string, error) {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	link := filepath.Join(dir, "nightshift")
	_ = os.Remove(link)
	return link, os.Symlink(bin, link)
}

func uninstall() error {
	_ = exec.Command("launchctl", "unload", "-w", plistPath()).Run()
	if err := os.Remove(plistPath()); err != nil && !os.IsNotExist(err) {
		return err
	}
	fmt.Println("uninstalled")
	return nil
}

func xmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	return r.Replace(s)
}
