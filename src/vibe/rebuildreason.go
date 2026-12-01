package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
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
// exactly as it was made before, or every sandbox would be taken as out of date again.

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
					id := kind + ": " + name
					seen[id]++
					if seen[id] > 1 {
						id += fmt.Sprintf(" (%d)", seen[id])
					}
					parts = append(parts, id+"|"+digestOf(item))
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

// maxNamed bounds the parts a reason names: past it, it says how many more.
const maxNamed = 4

// whatChanged says what differs between the parts a sandbox was built from (was) and those it would be built from now: what
// was added, changed and removed, naming a few of each. "" when nothing it can name differs.
func whatChanged(was, now []string) string {
	split := func(parts []string) (map[string]string, []string) {
		out := map[string]string{}
		var order []string
		for _, p := range parts {
			id, d, _ := strings.Cut(p, "|")
			out[id] = d
			order = append(order, id)
		}
		return out, order
	}
	before, beforeOrder := split(was)
	after, afterOrder := split(now)
	var added, changed, removed []string
	for _, id := range afterOrder {
		d, ok := before[id]
		switch {
		case !ok:
			added = append(added, id)
		case d != after[id]:
			changed = append(changed, id)
		}
	}
	for _, id := range beforeOrder {
		if _, ok := after[id]; !ok {
			removed = append(removed, id)
		}
	}
	var says []string
	for _, group := range []struct {
		what string
		ids  []string
	}{{"added", added}, {"changed", changed}, {"removed", removed}} {
		if len(group.ids) > 0 {
			says = append(says, group.what+" "+named(group.ids))
		}
	}
	return strings.Join(says, "; ")
}

func named(ids []string) string {
	shown := ids
	more := ""
	if len(ids) > maxNamed {
		shown, more = ids[:maxNamed], fmt.Sprintf(", and %d more", len(ids)-maxNamed)
	}
	quoted := make([]string, len(shown))
	for i, id := range shown {
		what, which, _ := strings.Cut(id, ": ")
		if which = strings.TrimSpace(which); which == "" {
			quoted[i] = what
			continue
		}
		quoted[i] = what + " “" + which + "”"
	}
	return strings.Join(quoted, ", ") + more
}
