// Package localapi speaks HTTP to the local tailscaled instance only.
package localapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

type endpoint struct {
	network, address, token string
	readOnly                bool
}

type Client struct {
	http     *http.Client
	endpoint endpoint
}

func New(ctx context.Context) *Client {
	ep := discover(ctx)
	dialer := net.Dialer{Timeout: 3 * time.Second}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, ep.network, ep.address)
		},
		ResponseHeaderTimeout: 15 * time.Second,
		IdleConnTimeout:       30 * time.Second,
	}
	return &Client{
		endpoint: ep,
		http: &http.Client{
			Transport: tr,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (c *Client) Close() {
	c.http.CloseIdleConnections()
}

func (c *Client) request(ctx context.Context, method, path string, r io.Reader, size int64) (*http.Response, error) {
	if c.endpoint.readOnly && method != http.MethodGet {
		return nil, ErrPermission
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://local-tailscaled.sock/localapi/v0/"+path, r)
	if err != nil {
		return nil, err
	}
	if r != nil {
		req.ContentLength = size
	}
	if c.endpoint.token != "" {
		req.SetBasicAuth("", c.endpoint.token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode/100 != 2 {
		defer res.Body.Close()
		if res.StatusCode == 401 || res.StatusCode == 403 {
			return nil, ErrPermission
		}
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return nil, fmt.Errorf("%s: %s", res.Status, strings.TrimSpace(string(msg)))
	}
	return res, nil
}

var ErrPermission = errors.New("tailscaled: permission denied")

func (c *Client) call(ctx context.Context, method, path string, in, out any) error {
	var r io.Reader
	var size int64
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
		size = int64(len(b))
	}
	res, err := c.request(ctx, method, path, r, size)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if out == nil {
		_, err = io.Copy(io.Discard, res.Body)
		return err
	}
	return json.NewDecoder(res.Body).Decode(out)
}

func (c *Client) Get(ctx context.Context, path string, out any) error {
	return c.call(ctx, "GET", path, nil, out)
}

func (c *Client) post(ctx context.Context, path string, in any) error {
	return c.call(ctx, "POST", path, in, nil)
}

type Profile struct {
	ID, Name       string
	UserProfile    struct{ LoginName, DisplayName string }
	NetworkProfile struct{ MagicDNSName string }
}

func (p Profile) Label() string {
	for _, v := range []string{p.Name, p.UserProfile.LoginName, p.UserProfile.DisplayName, p.ID} {
		if v != "" {
			return v
		}
	}
	return ""
}

type Location struct{ Country, CountryCode, City, CityCode string }

type Peer struct {
	ShareeNode                       bool
	ID, HostName, DNSName, OS        string
	TailscaleIPs, Tags, Capabilities []string
	SSHHostKeys                      []string `json:"sshHostKeys,omitempty"`
	Location                         *Location
	Online, ExitNode, ExitNodeOption bool
	TxBytes, RxBytes                 int64
	Created, LastSeen, LastHandshake time.Time
}

func (p Peer) Name() string {
	n, _, _ := strings.Cut(p.DNSName, ".")
	if n != "" {
		return n
	}
	return p.HostName
}

func (p Peer) Mullvad() bool {
	return slices.Contains(p.Tags, "tag:mullvad-exit-node")
}

func (p Peer) SSHEnabled() bool {
	return len(p.SSHHostKeys) > 0
}

type Prefs struct {
	ControlURL, ExitNodeID, ExitNodeIP, AutoExitNode, OperatorUser    string
	AdvertiseRoutes                                                   []string
	WantRunning, CorpDNS, RouteAll, ExitNodeAllowLANAccess, LoggedOut bool
}

type File struct {
	Name string
	Size int64
}

type Snapshot struct {
	BackendState, AuthURL string
	ExitNodeStatus        *struct{ ID string }
	Self                  *Peer
	Peer                  map[string]*Peer
	Prefs                 Prefs
	Current               Profile
	Profiles              []Profile
	Files                 []File
	Targets               map[string]bool
	ReadOnly              bool
	FileErr               error
}

func (s *Snapshot) Running() bool { return s.BackendState == "Running" }

func (s *Snapshot) Find(id string) *Peer {
	for _, p := range s.Peer {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func (c *Client) Current(ctx context.Context) (Profile, error) {
	var p Profile
	err := c.Get(ctx, "profiles/current", &p)
	return p, err
}

func (c *Client) Read(ctx context.Context) (*Snapshot, error) {
	s := &Snapshot{ReadOnly: c.endpoint.readOnly, Targets: map[string]bool{}}
	var err error
	s.Current, err = c.Current(ctx)
	if errors.Is(err, ErrPermission) {
		s.ReadOnly = true
	} else if err != nil {
		return nil, err
	}
	if err := c.Get(ctx, "status", s); err != nil {
		return nil, err
	}
	if err := c.Get(ctx, "prefs", &s.Prefs); err != nil {
		if !errors.Is(err, ErrPermission) {
			return nil, err
		}
		s.ReadOnly = true
	}
	for key, peer := range s.Peer {
		if peer == nil || peer.ShareeNode {
			delete(s.Peer, key)
		}
	}
	if !s.ReadOnly {
		if err := c.Get(ctx, "profiles/", &s.Profiles); errors.Is(err, ErrPermission) {
			s.ReadOnly = true
		}
	}
	if s.Running() && s.Current.ID != "" {
		var targets []struct{ Node struct{ StableID string } }
		if err := c.Get(ctx, "file-targets", &targets); err == nil {
			for _, t := range targets {
				s.Targets[t.Node.StableID] = true
			}
		}
		s.FileErr = c.Get(ctx, "files/?waitsec=0", &s.Files)
	}
	if s.Current.ID != "" {
		if err := c.Check(ctx, s.Current.ID); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Watch treats notifications as invalidations. Refresh the whole snapshot so
// missed deltas and daemon restarts never require replaying an old peer map.
func (c *Client) Watch(ctx context.Context, changed func(string)) error {
	// Initial state, preferences, status, engine updates and peer deltas.
	const mask = 1<<1 | 1<<2 | 1<<14 | 1<<0 | 1<<12
	res, err := c.request(ctx, "GET", fmt.Sprintf("watch-ipn-bus?mask=%d", mask), nil, 0)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	dec := json.NewDecoder(res.Body)
	for {
		var n struct{ BrowseToURL string }
		if err := dec.Decode(&n); err != nil {
			return err
		}
		changed(n.BrowseToURL)
	}
}

func (c *Client) Edit(ctx context.Context, changes map[string]any) error {
	body := map[string]any{}
	for k, v := range changes {
		body[k] = v
		body[k+"Set"] = true
	}
	return c.call(ctx, "PATCH", "prefs", body, nil)
}

func (c *Client) Switch(ctx context.Context, id string) error {
	return c.post(ctx, "profiles/"+url.PathEscape(id), nil)
}

func (c *Client) Login(ctx context.Context) error {
	if err := c.post(ctx, "start", struct{}{}); err != nil {
		return err
	}
	return c.post(ctx, "login-interactive", nil)
}

func (c *Client) Control(ctx context.Context, server string) error {
	u, err := url.Parse(server)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("invalid control URL")
	}
	var prefs map[string]json.RawMessage
	if err := c.Get(ctx, "prefs", &prefs); err != nil {
		return err
	}
	prefs["ControlURL"], _ = json.Marshal(server)
	return c.post(ctx, "start", map[string]any{"UpdatePrefs": prefs})
}

func (c *Client) Exit(ctx context.Context, id string) error {
	return c.Edit(ctx, map[string]any{"ExitNodeID": id, "ExitNodeIP": "", "AutoExitNode": ""})
}

func (c *Client) ToggleExit(ctx context.Context, on, auto bool, prev string) error {
	const toggle = "set-use-exit-node-enabled?enabled="
	if !on {
		_ = c.Edit(ctx, map[string]any{"AutoExitNode": ""})
		return c.post(ctx, toggle+"false", nil)
	}
	if auto {
		if err := c.Edit(ctx, map[string]any{"AutoExitNode": "any"}); err == nil {
			return nil
		}
	} else {
		if err := c.post(ctx, toggle+"true", nil); err == nil {
			var p Prefs
			if err := c.Get(ctx, "prefs", &p); err != nil {
				return err
			}
			if p.AutoExitNode == "" {
				return nil
			}
			if prev == "" {
				prev = p.ExitNodeID
			}
		}
		if prev != "" && prev != "auto:any" && c.Exit(ctx, prev) == nil {
			return nil
		}
	}
	var node struct{ ID string }
	err := c.Get(ctx, "suggest-exit-node", &node)
	if err == nil && node.ID != "" {
		return c.Exit(ctx, node.ID)
	}
	if !auto {
		_ = c.post(ctx, toggle+"false", nil)
	}
	if err != nil {
		return err
	}
	return errors.New("no exit node recommended")
}

func (c *Client) Check(ctx context.Context, id string) error {
	p, err := c.Current(ctx)
	if err != nil {
		return err
	}
	if id == "" || p.ID != id {
		return errors.New("account changed")
	}
	return nil
}

func (c *Client) Open(ctx context.Context, name string) (io.ReadCloser, error) {
	r, err := c.request(ctx, "GET", "files/"+url.PathEscape(name), nil, 0)
	if err != nil {
		return nil, err
	}
	return r.Body, nil
}

func (c *Client) Delete(ctx context.Context, name string) error {
	return c.call(ctx, "DELETE", "files/"+url.PathEscape(name), nil, nil)
}

func (c *Client) Push(ctx context.Context, id, name string, r io.Reader, size int64) error {
	res, err := c.request(ctx, "PUT", "file-put/"+url.PathEscape(id)+"/"+url.PathEscape(name), r, size)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, err = io.Copy(io.Discard, res.Body)
	return err
}
