package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Remote access: `tailscale serve` publishes the daemon to the tailnet on https://<mac>.<tailnet>.ts.net:47777.
// Tailscale adds the caller's login to every request it proxies (and drops any the caller sent), so a
// request carrying the same login as this Mac's own Tailscale account comes from one of the owner's devices.

const remotePort = "47777"

func tailscaleBin() string {
	if p, err := exec.LookPath("tailscale"); err == nil {
		return p
	}
	for _, p := range []string{"/usr/local/bin/tailscale", "/opt/homebrew/bin/tailscale", "/Applications/Tailscale.app/Contents/MacOS/Tailscale"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func tailscale(args ...string) ([]byte, error) {
	bin := tailscaleBin()
	if bin == "" {
		return nil, errors.New("Tailscale is not installed")
	}
	out, err := exec.Command(bin, args...).CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("tailscale %s: %s", strings.Join(args, " "), strings.TrimSpace(string(out)))
	}
	return out, nil
}

// applyRemoteAccess turns the tailnet listener on or off.
func applyRemoteAccess(on bool) error {
	if !on {
		if tailscaleBin() == "" {
			return nil
		}
		_, err := tailscale("serve", "--https="+remotePort, "off")
		if err != nil && strings.Contains(err.Error(), "not found") {
			return nil // nothing was served
		}
		return err
	}
	if _, err := tailscale("serve", "--bg", "--https="+remotePort, "http://"+listenAddr); err != nil {
		return err
	}
	owner.reset()
	return nil
}

// computerName is the Mac's name from System Settings → General → Sharing, shown in the app's header.
var computerName = sync.OnceValue(func() string {
	if out, err := exec.Command("scutil", "--get", "ComputerName").Output(); err == nil && len(strings.TrimSpace(string(out))) > 0 {
		return strings.TrimSpace(string(out))
	}
	h, _ := os.Hostname()
	return strings.TrimSuffix(h, ".local")
})

// tailnetOwner caches this Mac's Tailscale login for a few minutes.
type tailnetOwner struct {
	mu    sync.Mutex
	login string
	at    time.Time
}

var owner tailnetOwner

func (o *tailnetOwner) reset() {
	o.mu.Lock()
	o.at = time.Time{}
	o.mu.Unlock()
}

func (o *tailnetOwner) get() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	if time.Since(o.at) < 5*time.Minute {
		return o.login
	}
	o.login, o.at = "", time.Now()
	out, err := tailscale("status", "--json")
	if err != nil {
		return ""
	}
	var st struct {
		Self struct {
			UserID int64 `json:"UserID"`
		} `json:"Self"`
		User map[string]struct {
			LoginName string `json:"LoginName"`
		} `json:"User"`
	}
	if json.Unmarshal(out, &st) == nil {
		o.login = st.User[fmt.Sprint(st.Self.UserID)].LoginName
	}
	return o.login
}

// fromOwnerDevice reports whether a request was proxied by tailscale serve for the owner's own login.
// tailscale serve connects from loopback; browsers can't add the header without a CORS preflight,
// which the origin check rejects.
func fromOwnerDevice(r *http.Request) bool {
	login := r.Header.Get("Tailscale-User-Login")
	if login == "" {
		return false
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return false
	}
	return strings.EqualFold(login, owner.get())
}
