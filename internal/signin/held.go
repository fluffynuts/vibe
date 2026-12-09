package signin

import "strings"

// What sbx holds for Claude, as HeldBySbx reads it.
const (
	HeldKey    = "apikey"
	HeldSignIn = "oauth"
)

// NeedsRebuild is an agent whose sandbox can't use what sbx holds until it is rebuilt.
const NeedsRebuild State = "needs-rebuild"

// HeldBySbx is what sbx holds for Claude to hand sandbox name, from what `sbx secret ls` printed: HeldKey, HeldSignIn, or ""
// when it holds nothing or vibe can't tell. A secret set for the sandbox itself is the one it is handed, over a global one.
func HeldBySbx(out, name string) string {
	global, own := "", ""
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 4 || f[2] != "anthropic" {
			continue
		}
		held := ""
		switch secret := strings.Join(f[3:], " "); {
		case strings.Contains(secret, "oauth"):
			held = HeldSignIn
		case secret == "(stored)":
			held = HeldKey
		}
		switch f[0] {
		case "(global)":
			global = held
		case name:
			own = held
		}
	}
	if own != "" {
		return own
	}
	return global
}

// WithHeld is part, with what sbx holds (held) set against what the sandbox was made for (its SBX_CRED_ANTHROPIC_MODE): sbx
// fixes the mode when it makes the sandbox, and one made while sbx held an API key is handed that key until it is rebuilt.
// Once sbx holds a sign-in instead, the agent fails however claude says it is signed in, and not always with a 401 (Claude
// Code said it "couldn't verify your sign-in"), so the card said "Signed in" over every prompt failing. A prompt answered
// since (t) knows better, and is left be.
func WithHeld(part Part, mode, held string, t Trial) Part {
	if mode != "apikey" || held != HeldSignIn || t.State == TrialWorks {
		return part
	}
	part.State = NeedsRebuild
	part.Detail = "this sandbox was made while sbx held an API key, and sbx hands it that key until it is rebuilt; sbx holds a sign-in now, which the agent gets once the sandbox is rebuilt (a minute or two; the agent's memories are kept)"
	return part
}
