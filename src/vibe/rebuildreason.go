package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	pathpkg "path"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"vibe/internal/kitspec"
	"vibe/internal/layout"
	"vibe/internal/settings"
	"vibe/internal/state"
)

// A sandbox's record keeps the parts its fingerprint was made of (kitParts), so a sandbox found out of date can say what
// changed: a library step added, one changed or removed, the environment, a port, a folder. The fingerprint itself is left
// exactly as it was made before, or every sandbox would be taken as out of date again. The decisions: docs/adr/2026-11-30-rebuild-reason.md.

// recordBuild records in inst what its sandbox is being built from: its fingerprint and the parts it's made of. asRead is its
// kit as read from the profile for the build, and merged its settings, which aren't read again: the profile may have
// changed since, and the sandbox hasn't the change.
func recordBuild(lay layout.Layout, inst *state.Instance, asRead kitspec.Doc, merged settings.Settings) error {
	doc := asFingerprinted(kitspec.Clone(asRead), inst.Agent)
	hash, err := fingerprintOf(lay, *inst, inst.Agent, doc, merged)
	if err != nil {
		return err
	}
	parts, err := partsOf(lay, *inst, inst.Agent, doc, merged)
	if err != nil {
		return err
	}
	inst.KitHash, inst.KitParts = hash, parts
	return nil
}

// recordPartsOfCurrent records the parts of a sandbox that is up to date but was recorded without them (by an older vibe): it was
// built from what it would be built from now, so those are its parts, and its next change can be named without a rebuild first.
// A failure is said and changes nothing: the sandbox is as up to date as it was.
func recordPartsOfCurrent(lay layout.Layout, inst state.Instance) {
	if len(inst.KitParts) > 0 {
		return
	}
	parts, err := kitParts(lay, inst)
	if err == nil {
		inst.KitParts = parts
		err = state.Save(lay.Home, inst)
	}
	if err != nil {
		note("WARNING: couldn't record what sandbox '%s' is made of, so its next change can't be named: %s", inst.Name, err)
	}
}

// kitParts are the parts of what kitFingerprint fingerprints, a line each: "<what>: <which>|<digest>". Two lines with the same
// what and which are the same part; a differing digest is a change to it.
func kitParts(lay layout.Layout, inst state.Instance) ([]string, error) {
	agent, doc, merged, err := kitAsBuilt(lay, inst)
	if err != nil {
		return nil, err
	}
	return partsOf(lay, inst, agent, doc, merged)
}

// partsOf are the parts of fingerprintOf's fingerprint: what's fingerprinted is what's named.
func partsOf(lay layout.Layout, inst state.Instance, agent string, doc kitspec.Doc, merged settings.Settings) ([]string, error) {
	spec, err := marshalKit(doc, agent)
	if err != nil {
		return nil, err
	}
	parts := []string{"agent: " + agent + "|"}
	keys := make([]string, 0, len(merged.Env))
	for k := range merged.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts = append(parts, "environment variable: "+k+"|"+digest(merged.Env[k]))
	}
	for _, p := range merged.Publish {
		parts = append(parts, "published port: "+p.Name+"|"+digest(fmt.Sprint(p.Ports, p.UrlEnv)))
	}
	for _, f := range sandboxFolders(lay.Home, inst.Name, inst.Target, merged, agent, inst.MemoryStore) {
		parts = append(parts, "folder given: "+f.mount()+"|"+digest(fmt.Sprint(f.env)))
	}
	steps, err := specParts(spec)
	if err != nil {
		return nil, err
	}
	return append(parts, steps...), nil
}

// stepKinds name the lists of a kit's steps, as a sentence says them.
var stepKinds = map[string]string{"install": "install step", "startup": "startup step", "files": "file"}

// specParts are the kit's steps, each by its description (or else its path, or its command's first line), and the rest of the
// kit as one part, so any change to the kit is a change to some part.
func specParts(spec []byte) ([]string, error) {
	var doc interface{}
	if err := yaml.Unmarshal(spec, &doc); err != nil {
		return nil, err
	}
	var parts []string
	seen := map[string]int{}
	var walk func(v interface{}) interface{}
	walk = func(v interface{}) interface{} {
		switch t := v.(type) {
		case map[string]interface{}:
			rest := map[string]interface{}{}
			for k, x := range t {
				kind, isSteps := stepKinds[k]
				list, isList := x.([]interface{})
				if !isSteps || !isList {
					rest[k] = walk(x)
					continue
				}
				for _, item := range list {
					name := stepName(item)
					// A file is known by where it goes, which stays put while what it says of itself changes (the startup
					// runner's description lists the startup scripts); it is still named by its description.
					key, label := name, ""
					if path := filePath(kind, item); path != "" {
						key, label = path, fileLabel(path, name)
					}
					id := kind + ": " + key
					seen[id]++
					if seen[id] > 1 {
						id += fmt.Sprintf(" (%d)", seen[id])
					}
					part := id + "|" + digestOf(item)
					if label != "" {
						part += "|" + label
					}
					parts = append(parts, part)
				}
			}
			return rest
		case []interface{}:
			out := make([]interface{}, len(t))
			for i, x := range t {
				out[i] = walk(x)
			}
			return out
		default:
			return v
		}
	}
	rest := walk(doc)
	return append(parts, "the kit's other settings: |"+digestOf(rest)), nil
}

func stepName(item interface{}) string {
	m, _ := item.(map[string]interface{})
	for _, k := range []string{"description", "path", "command"} {
		if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
			line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
			return line
		}
	}
	return "(unnamed)"
}

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])[:12]
}

func digestOf(v interface{}) string {
	data, _ := json.Marshal(v)
	return digest(string(data))
}

// filePath is the path a kit's file goes to, or "" for a step of another kind.
func filePath(kind string, item interface{}) string {
	if kind != stepKinds["files"] {
		return ""
	}
	m, _ := item.(map[string]interface{})
	path, _ := m["path"].(string)
	return strings.TrimSpace(path)
}

// fileLabel is what a kit's file at path, described as description, is named by: its description, unless that is only the
// file's name (what a file with no description line is given), which two plugins' plugin.json share; then where it goes, the
// agent's home as ~.
func fileLabel(path, description string) string {
	if description != "" && description != pathpkg.Base(path) {
		return description
	}
	if rest, ok := strings.CutPrefix(path, kitspec.AgentHome+"/"); ok {
		return "~/" + rest
	}
	return path
}

// maxNamed bounds the parts a reason names on one line: past it, it says how many more.
const maxNamed = 4

// kitPart is one part of what a sandbox is built from, as a sentence names it: its kind ("install step") and which it is.
type kitPart struct{ what, which string }

// kitChanges are the parts added, changed and removed between what a sandbox was built from and what it would be built from now.
type kitChanges struct{ added, changed, removed []kitPart }

func (c kitChanges) none() bool { return len(c.added)+len(c.changed)+len(c.removed) == 0 }

// recordedPart is a part as recorded: "<what>: <key>|<digest>", and "|<label>" when it is named other than by its key (a file,
// known by its path and named by its description).
type recordedPart struct {
	what, key, digest, label string
}

func parsePart(p string) recordedPart {
	id, rest, _ := strings.Cut(p, "|")
	digest, label, _ := strings.Cut(rest, "|")
	what, key, _ := strings.Cut(id, ": ")
	return recordedPart{what: what, key: strings.TrimSpace(key), digest: digest, label: label}
}

func (r recordedPart) id() string { return r.what + ": " + r.key }

func (r recordedPart) named() kitPart {
	if r.label != "" {
		return kitPart{r.what, r.label}
	}
	return kitPart{r.what, r.key}
}

// changesBetween is what differs between the parts a sandbox was built from (was) and those it would be built from now. A part
// recorded before files were known by their paths (by its description alone) is the file now described so.
func changesBetween(was, now []string) kitChanges {
	before := map[string]recordedPart{}
	var beforeOrder []string
	for _, p := range was {
		r := parsePart(p)
		before[r.id()] = r
		beforeOrder = append(beforeOrder, r.id())
	}
	after := map[string]recordedPart{}
	var afterOrder []recordedPart
	for _, p := range now {
		r := parsePart(p)
		after[r.id()] = r
		afterOrder = append(afterOrder, r)
	}
	matched := map[string]bool{}
	var c kitChanges
	for _, r := range afterOrder {
		old, ok := before[r.id()]
		if !ok && r.label != "" {
			old, ok = before[r.what+": "+r.label]
			if ok && old.label != "" {
				ok = false
			}
		}
		switch {
		case !ok:
			c.added = append(c.added, r.named())
		case old.digest != r.digest:
			c.changed = append(c.changed, r.named())
		}
		if ok {
			matched[old.id()] = true
		}
	}
	for _, id := range beforeOrder {
		if !matched[id] {
			c.removed = append(c.removed, before[id].named())
		}
	}
	return c
}

// whatChanged says on one line what differs between was and now (see changesBetween), naming a few of each: "" when nothing it
// can name differs.
func whatChanged(was, now []string) string {
	return changesBetween(was, now).inline()
}

// inline is what changed on one line, naming a few of each: "" when nothing did.
func (c kitChanges) inline() string {
	var says []string
	for _, group := range c.groups() {
		says = append(says, group.heading+" "+named(group.parts))
	}
	return strings.Join(says, "; ")
}

type changeGroup struct {
	heading string
	parts   []kitPart
}

func (c kitChanges) groups() []changeGroup {
	var groups []changeGroup
	for _, g := range []changeGroup{{"added", c.added}, {"changed", c.changed}, {"removed", c.removed}} {
		if len(g.parts) > 0 {
			groups = append(groups, g)
		}
	}
	return groups
}

func named(parts []kitPart) string {
	shown := parts
	more := ""
	if len(parts) > maxNamed {
		shown, more = parts[:maxNamed], fmt.Sprintf(", and %d more", len(parts)-maxNamed)
	}
	quoted := make([]string, len(shown))
	for i, p := range shown {
		if p.which == "" {
			quoted[i] = p.what
			continue
		}
		quoted[i] = p.what + " “" + p.which + "”"
	}
	return strings.Join(quoted, ", ") + more
}

// The colours of what changed, on a terminal: its headings bright and bold, and each kind of step in a colour of its own, so the
// kinds can be told apart at a glance.
const colorChangeHeading = "1;97"

var partColours = map[string]string{"startup step": "92", "file": "96", "install step": "93"}

// listed is what changed as lines for the terminal: a heading for each of added, changed and removed, and a line under it for
// each part, all of them. paint styles a piece of text in a colour (see paint), or leaves it plain.
func (c kitChanges) listed(paint func(colour, s string) string) []string {
	var lines []string
	for _, g := range c.groups() {
		lines = append(lines, paint(colorChangeHeading, g.heading+":"))
		for _, p := range g.parts {
			what := p.what
			if colour := partColours[p.what]; colour != "" {
				what = paint(colour, what)
			}
			if p.which == "" {
				lines = append(lines, "  - "+what)
				continue
			}
			lines = append(lines, "  - "+what+": "+p.which)
		}
	}
	return lines
}
