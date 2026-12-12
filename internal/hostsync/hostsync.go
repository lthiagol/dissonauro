// Package hostsync copies this server's rex hosts list to every server in it,
// so each server lists the others (docs/distribution.md, "Syncing the hosts
// lists"). It writes the hosts lists of other servers, so it runs only when
// the user runs it.
package hostsync

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/lthiagol/dissonauro/internal/rex"
	"github.com/lthiagol/dissonauro/internal/update"
)

// Entry is one host of a hosts list, as a server stores it.
type Entry struct {
	Label     string   `json:"label"`
	Endpoints []string `json:"endpoints"`
	ID        string   `json:"id"`
	// HostID is the host_id the host's server reported when it was added: it
	// tells whether the host is this server.
	HostID string `json:"host_id"`
	// Fields is the host as the server sent it, so a put keeps the fields
	// this code does not know. Nil for a host read from a hosts file.
	Fields map[string]any `json:"-"`
}

// reached is a host to sync: Reach is the -S value that reaches it (its
// endpoint; "" when it has none), and Entry is its entry in the source list.
type reached struct {
	Reach string
	Entry
}

// Options is what `dissonauro hosts sync` acts on.
type Options struct {
	// Local is the client of this server, whose hosts list is the source.
	Local rex.Client
	// HostsFile, when set, replaces the source: "label endpoint" lines, as
	// update --all reads them. Tests use it, because the hosts lists are the
	// user's own.
	HostsFile string
	// DryRun prints what would change and writes nothing.
	DryRun bool
	// Prune removes the hosts a host has that the source does not name. It is
	// the only way a sync removes an entry.
	Prune bool
	// LocalServer is the -S value this server is reached by (REX_SERVER), ""
	// for the default one. A source entry with that endpoint is this server.
	LocalServer string
	Out         io.Writer
}

// Sync copies the source list to every host in it and prints one line per
// host. It adds and changes hosts; it removes one only with o.Prune. Hosts are
// independent: a host that fails does not stop the others. This server is
// never written: its entry in the source is reported as "this server" and
// stays in the others' lists.
func Sync(o Options) error {
	src, err := sourceHosts(o)
	if err != nil {
		return err
	}
	if len(src) == 0 {
		fmt.Fprintln(o.Out, "no hosts in the list: nothing to sync")
		return nil
	}
	id, err := hostID(o.Local)
	if err != nil {
		return fmt.Errorf("cannot read this server's status: %v", err)
	}
	for _, h := range src {
		fmt.Fprintf(o.Out, "%s: %s\n", h.Label, syncHost(o, src, h, id))
	}
	return nil
}

// sourceHosts is the list to copy and the hosts in it, each reached by its
// endpoint (update.Reach). A hosts file names its hosts by endpoint too.
func sourceHosts(o Options) ([]reached, error) {
	if o.HostsFile != "" {
		hosts, err := update.HostsFromFile(o.HostsFile)
		if err != nil {
			return nil, err
		}
		out := make([]reached, len(hosts))
		for i, h := range hosts {
			out[i] = reached{Reach: h.Server, Entry: Entry{Label: h.Label, Endpoints: []string{h.Server}}}
		}
		return out, nil
	}
	entries, err := readList(o.Local)
	if err != nil {
		return nil, fmt.Errorf("cannot list the hosts: %v", err)
	}
	out := make([]reached, len(entries))
	for i, e := range entries {
		out[i] = reached{Reach: update.Reach(e.Endpoints), Entry: e}
	}
	return out, nil
}

// hostID is the host_id the server c reaches reports in server.status, "" when
// it reports none.
func hostID(c rex.Client) (string, error) {
	raw, err := c.Call("server.status", nil)
	if err != nil {
		return "", err
	}
	var st struct {
		HostID string `json:"host_id"`
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return "", fmt.Errorf("cannot read server status: %v", err)
	}
	return st.HostID, nil
}

// readList is the hosts.list of the server c reaches.
func readList(c rex.Client) ([]Entry, error) {
	raw, err := c.Call("hosts.list", nil)
	if err != nil {
		return nil, err
	}
	var list struct {
		Hosts []json.RawMessage `json:"hosts"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("cannot read rex hosts list: %v", err)
	}
	entries := make([]Entry, 0, len(list.Hosts))
	for _, h := range list.Hosts {
		var e Entry
		if err := json.Unmarshal(h, &e); err != nil {
			return nil, fmt.Errorf("cannot read rex hosts list: %v", err)
		}
		if err := json.Unmarshal(h, &e.Fields); err != nil {
			return nil, fmt.Errorf("cannot read rex hosts list: %v", err)
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// syncHost brings the list of host h in line with the source and returns its
// line. A dry run returns what would change under the line. id is this
// server's host_id ("" when unknown).
func syncHost(o Options, src []reached, h reached, id string) string {
	// Named as this server before anything is reached: the entry's host_id or
	// this server's endpoint. Reaching it would have no answer to give.
	if (id != "" && h.HostID == id) || (o.LocalServer != "" && slices.Contains(h.Endpoints, o.LocalServer)) {
		return "this server"
	}
	if h.Reach == "" {
		return "no endpoint"
	}
	c := o.Local.At(h.Reach, "")
	have, err := readList(c)
	if err != nil {
		if unreachable(err) {
			return "unreachable"
		}
		return "failed: " + err.Error()
	}
	// The host is this server when it reports this server's host_id, for an
	// entry that has none.
	if id != "" {
		if theirs, err := hostID(c); err == nil && theirs == id {
			return "this server"
		}
	}
	p := Diff(target(src, h), have, o.Prune)
	n := fmt.Sprintf("(+%d ~%d -%d)", len(p.Add), len(p.Change), len(p.Remove))
	if len(p.Add)+len(p.Change)+len(p.Remove) == 0 {
		return "already in sync"
	}
	if o.DryRun {
		return "would sync " + n + details(p)
	}
	if err := apply(c, p); err != nil {
		return "failed: " + err.Error()
	}
	return "synced " + n
}

// unreachable tells a host that does not answer from other errors: a host
// with no Rex server, or one whose call gave up after rex.CallTimeout.
func unreachable(err error) bool {
	msg := err.Error()
	return update.Unreachable(msg) || strings.Contains(msg, "no answer within")
}

// target is the source list as host h should hold it: every entry but h's
// own, and every entry with an endpoint (a host needs one to be stored). A
// server never lists itself, and an entry that names h by label or endpoint
// is h's own.
func target(src []reached, h reached) []Entry {
	var t []Entry
	for _, e := range src {
		if len(e.Endpoints) > 0 && !sameServer(e.Entry, h.Entry) {
			t = append(t, e.Entry)
		}
	}
	return t
}

// sameServer tells two entries apart by label (ignoring case, as rex does)
// or by an endpoint they share.
func sameServer(a, b Entry) bool {
	if strings.EqualFold(a.Label, b.Label) {
		return true
	}
	for _, x := range a.Endpoints {
		if slices.Contains(b.Endpoints, x) {
			return true
		}
	}
	return false
}

// Plan is what one host needs to hold the target list.
type Plan struct {
	// Add are missing on the host: put without an id, so the host makes one.
	Add []Entry
	// Change are on the host under the same label with other endpoints: put
	// with the host's id, which replaces the stored host.
	Change []Entry
	// Remove are on the host and not in the target: removed by id.
	Remove []Entry
}

// Diff compares the target list with the list a host has. Labels are
// matched ignoring case. With prune, the host's entries that the target does
// not name are removed; without it they stay.
func Diff(target, have []Entry, prune bool) Plan {
	var p Plan
	stored := map[string]Entry{}
	for _, s := range have {
		stored[strings.ToLower(s.Label)] = s
	}
	named := map[string]bool{}
	for _, t := range target {
		key := strings.ToLower(t.Label)
		named[key] = true
		s, ok := stored[key]
		switch {
		case !ok:
			t.ID = ""
			p.Add = append(p.Add, t)
		case s.Label != t.Label || !slices.Equal(s.Endpoints, t.Endpoints):
			s.Label, s.Endpoints = t.Label, t.Endpoints
			p.Change = append(p.Change, s)
		}
	}
	if prune {
		for _, s := range have {
			if !named[strings.ToLower(s.Label)] {
				p.Remove = append(p.Remove, s)
			}
		}
	}
	return p
}

// body is the host a put sends: its fields as the server sent them, with the
// label and endpoints set and the id the host has (none for a new host). The
// server sets updated_at and drops source, so they are left out.
func body(e Entry) map[string]any {
	b := map[string]any{}
	for k, v := range e.Fields {
		b[k] = v
	}
	delete(b, "source")
	delete(b, "updated_at")
	b["label"] = e.Label
	b["endpoints"] = e.Endpoints
	if e.ID != "" {
		b["id"] = e.ID
	} else {
		delete(b, "id")
	}
	return b
}

// apply makes the host c reaches hold the plan: removes first, so no two
// stored hosts ever share an endpoint, then puts.
func apply(c rex.Client, p Plan) error {
	for _, e := range p.Remove {
		if _, err := c.Call("hosts.remove", map[string]any{"id": e.ID}); err != nil {
			return err
		}
	}
	for _, puts := range [][]Entry{p.Add, p.Change} {
		for _, e := range puts {
			if _, err := c.Call("hosts.put", map[string]any{"host": body(e)}); err != nil {
				return err
			}
		}
	}
	return nil
}

// details lists each change under a dry run's line.
func details(p Plan) string {
	var b strings.Builder
	for _, l := range []struct {
		mark  string
		hosts []Entry
	}{{"+", p.Add}, {"~", p.Change}, {"-", p.Remove}} {
		for _, e := range l.hosts {
			fmt.Fprintf(&b, "\n  %s %s %s", l.mark, e.Label, strings.Join(e.Endpoints, ", "))
		}
	}
	return b.String()
}
