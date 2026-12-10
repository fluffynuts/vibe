package prompt

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

// Arrow keys as a terminal sends them, whole, so readEscape never waits.
const (
	up        = "\x1b[A"
	down      = "\x1b[B"
	shiftUp   = "\x1b[1;2A"
	shiftDown = "\x1b[1;2B"
	right     = "\x1b[C"
	esc       = "\x1b"
)

// keyed is a Terminal that reads keys and draws to a file, with raw mode a
// no-op: what a menu leaves behind is read back with shown. When the keys
// run out, reading fails, as on a terminal that has gone.
type keyed struct {
	*Terminal
	t              *testing.T
	entered, freed int
}

func keyedTerminal(t *testing.T, keys string) *keyed {
	t.Helper()
	out, err := os.CreateTemp(t.TempDir(), "screen")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { out.Close() })
	k := &keyed{t: t}
	k.Terminal = &Terminal{buf: []byte(keys), in: emptyFile(t), out: out}
	k.enterRaw = func() (func(), error) {
		k.entered++
		return func() { k.freed++ }, nil
	}
	return k
}

// shown is everything drawn, line endings normalised.
func (k *keyed) shown() string {
	k.t.Helper()
	data, err := os.ReadFile(k.out.Name())
	if err != nil {
		k.t.Fatal(err)
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

// left is what stays on the screen once the menu has cleared itself away:
// what came after the last erase.
func (k *keyed) left() string {
	s := k.shown()
	if i := strings.LastIndex(s, "\x1b[J"); i >= 0 {
		return s[i+len("\x1b[J"):]
	}
	return s
}

// leftRaw checks the terminal was put back as often as it was put in raw mode.
func (k *keyed) leftRaw() {
	k.t.Helper()
	if k.entered != 1 || k.freed != 1 {
		k.t.Errorf("raw mode entered %d times, left %d times; want once each", k.entered, k.freed)
	}
}

var fruit = []string{"apple", "banana", "cherry"}

func TestSelectPicksTheHighlightedLabel(t *testing.T) {
	for _, tt := range []struct {
		name, keys string
		def        int
		want       int
		ok         bool
	}{
		{"enter takes the default", "\r", 1, 1, true},
		{"a default out of range starts at the top", "\r", 7, 0, true},
		{"j and k move", "jjk\n", 0, 1, true},
		{"arrows move", down + down + up + "\r", 0, 1, true},
		{"moving stops at the ends", up + "k" + "jjjj" + down + "\r", 0, 2, true},
		{"other keys and escapes are ignored", "x" + right + "\r", 2, 2, true},
		{"q cancels", "jq", 0, 0, false},
		{"Q cancels", "Q", 0, 0, false},
		{"esc cancels", "j" + esc, 0, 0, false},
		{"ctrl-c cancels without a handler", "\x03", 0, 0, false},
		{"keys running out cancels", "j", 0, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			k := keyedTerminal(t, tt.keys)
			got, ok := Select(k.Terminal, fruit, tt.def)
			if got != tt.want || ok != tt.ok {
				t.Errorf("Select = %d, %v; want %d, %v", got, ok, tt.want, tt.ok)
			}
			k.leftRaw()
			if tt.ok && !strings.Contains(k.left(), "✔\x1b[0m "+fruit[tt.want]+"\n") {
				t.Errorf("the answer isn't left on the screen: %q", k.left())
			}
			if !tt.ok && strings.Contains(k.left(), "✔") {
				t.Errorf("a cancelled menu left an answer: %q", k.left())
			}
		})
	}
}

func TestSelectHighlightsWhereTheCursorIs(t *testing.T) {
	k := keyedTerminal(t, "j\r")
	Select(k.Terminal, fruit, 0)
	if !strings.Contains(k.shown(), "❯ banana") {
		t.Errorf("moving down never highlighted banana: %q", k.shown())
	}
}

func TestSelectScrollsALongMenu(t *testing.T) {
	labels := numbered(30)
	k := keyedTerminal(t, strings.Repeat("j", 20)+"\r")
	got, ok := Select(k.Terminal, labels, 0)
	if got != 20 || !ok {
		t.Fatalf("Select = %d, %v; want 20, true", got, ok)
	}
	if !strings.Contains(k.shown(), "↑ 15 more") {
		t.Errorf("the long menu never scrolled: %q", k.shown())
	}
}

func TestNoLabelsIsNoAnswerAndDrawsNothing(t *testing.T) {
	k := keyedTerminal(t, "\r")
	if _, ok := Select(k.Terminal, nil, 0); ok {
		t.Error("Select answered with nothing to choose")
	}
	if _, ok := MultiSelect(k.Terminal, nil, nil); ok {
		t.Error("MultiSelect answered with nothing to choose")
	}
	if _, ok := Reorder(k.Terminal, nil); ok {
		t.Error("Reorder answered with nothing to order")
	}
	if _, ok := Filter(k.Terminal, nil, 0); ok {
		t.Error("Filter answered with nothing to choose")
	}
	if _, ok := MultiFilter(k.Terminal, nil); ok {
		t.Error("MultiFilter answered with nothing to choose")
	}
	if k.entered != 0 || k.shown() != "" {
		t.Errorf("raw mode entered %d times, drew %q", k.entered, k.shown())
	}
}

func TestAMenuThatCannotHaveRawModeIsNoAnswer(t *testing.T) {
	k := keyedTerminal(t, "\r")
	k.enterRaw = func() (func(), error) { return nil, os.ErrInvalid }
	if _, ok := Select(k.Terminal, fruit, 0); ok {
		t.Error("Select answered on a terminal it couldn't use")
	}
	if _, ok := MultiSelect(k.Terminal, fruit, nil); ok {
		t.Error("MultiSelect answered on a terminal it couldn't use")
	}
	if _, ok := Reorder(k.Terminal, fruit); ok {
		t.Error("Reorder answered on a terminal it couldn't use")
	}
	if _, ok := Filter(k.Terminal, fruit, 0); ok {
		t.Error("Filter answered on a terminal it couldn't use")
	}
	if _, ok := MultiFilter(k.Terminal, fruit); ok {
		t.Error("MultiFilter answered on a terminal it couldn't use")
	}
	if _, ok := k.ReadMasked(); ok {
		t.Error("ReadMasked answered on a terminal it couldn't use")
	}
	if _, ok := Countdown(k.Terminal, func(int) string { return "" }, 1); ok {
		t.Error("Countdown said it was shown on a terminal it couldn't use")
	}
	if k.shown() != "" {
		t.Errorf("drew %q", k.shown())
	}
}

func TestMultiSelectAnswersWithWhatIsCheckedOnceConfirmed(t *testing.T) {
	for _, tt := range []struct {
		name, keys string
		checked    []bool
		want       []int
		ok         bool
	}{
		{"enter twice keeps what was checked", "\r\r", []bool{true, false, true}, []int{0, 2}, true},
		{"space toggles under the cursor", " j j \r\r", []bool{false, true}, []int{0, 2}, true},
		{"arrows move", down + down + " " + up + up + down + " \r\r", nil, []int{1, 2}, true},
		{"moving stops at the ends", "k" + up + " jjjj" + down + " \r\r", nil, []int{0, 2}, true},
		{"y confirms", " \ry\r", nil, []int{0}, true},
		{"yes confirms, whatever its case", " \r YeS \r", nil, []int{0}, true},
		{"nothing checked is an answer", "\r\r", nil, nil, true},
		{"n goes back with the cursor and checks kept", "j \rn\rj \r\r", nil, []int{1, 2}, true},
		{"no goes back too", " \rno\r\r\r", nil, []int{0}, true},
		{"anything else is asked again", " \rmaybe\r\r", nil, []int{0}, true},
		{"backspace takes back what was typed", " \rn\x7f\x7f\r", nil, []int{0}, true},
		{"an arrow at the question is ignored", " \r" + up + "\r", nil, []int{0}, true},
		{"control keys at the question are ignored", " \r\t\r", nil, []int{0}, true},
		{"esc at the question cancels", " \r" + esc, nil, nil, false},
		{"ctrl-c at the question cancels", " \r\x03", nil, nil, false},
		{"keys running out at the question cancels", " \r", nil, nil, false},
		{"q cancels", " q", nil, nil, false},
		{"esc cancels", " " + esc, nil, nil, false},
		{"ctrl-c cancels", "\x03", nil, nil, false},
		{"other keys are ignored", "x" + right + " \r\r", nil, []int{0}, true},
		{"keys running out cancels", " ", nil, nil, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			k := keyedTerminal(t, tt.keys)
			got, ok := MultiSelect(k.Terminal, fruit, tt.checked)
			if !reflect.DeepEqual(got, tt.want) || ok != tt.ok {
				t.Errorf("MultiSelect = %v, %v; want %v, %v", got, ok, tt.want, tt.ok)
			}
			k.leftRaw()
		})
	}
}

func TestMultiSelectConfirmsWhatIsCheckedOneLineEach(t *testing.T) {
	k := keyedTerminal(t, "\r\r")
	MultiSelect(k.Terminal, fruit, []bool{true, false, true})
	if !strings.Contains(k.shown(), "Confirm selection:\n  - apple\n  - cherry\n\n"+questionLine) {
		t.Errorf("the confirmation didn't list what was checked: %q", k.shown())
	}
	if want := "selected:\n    - apple\n    - cherry\n"; !strings.HasSuffix(k.left(), want) {
		t.Errorf("left %q on the screen, want it to end %q", k.left(), want)
	}
}

func TestMultiSelectKeepsNoMoreOfAnAnswerThanItCouldAccept(t *testing.T) {
	k := keyedTerminal(t, " \r"+strings.Repeat("x", 40)+esc)
	MultiSelect(k.Terminal, fruit, nil)
	capped := questionLine + strings.Repeat("x", typedAnswerLimit)
	if !strings.Contains(k.shown(), capped) || strings.Contains(k.shown(), capped+"x") {
		t.Errorf("want the answer echoed up to %d characters: %q", typedAnswerLimit, k.shown())
	}
}

func TestMultiSelectWithNothingCheckedSaysSo(t *testing.T) {
	k := keyedTerminal(t, "\r\r")
	MultiSelect(k.Terminal, fruit, nil)
	if !strings.Contains(k.left(), noneSelected) {
		t.Errorf("an empty answer wasn't recorded: %q", k.left())
	}
}

func TestMultiSelectNoConfirmAnswersOnTheFirstEnter(t *testing.T) {
	k := keyedTerminal(t, "j \r")
	got, ok := MultiSelectNoConfirm(k.Terminal, fruit, []bool{true})
	if !reflect.DeepEqual(got, []int{0, 1}) || !ok {
		t.Errorf("MultiSelectNoConfirm = %v, %v; want [0 1], true", got, ok)
	}
	if strings.Contains(k.shown(), "Confirm selection") {
		t.Error("it asked for confirmation")
	}
	if !strings.Contains(k.left(), "    - apple\n    - banana\n") {
		t.Errorf("the answer isn't left on the screen: %q", k.left())
	}
	k.leftRaw()
}

func TestReorderMovesTheSelectedLabel(t *testing.T) {
	for _, tt := range []struct {
		name, keys string
		want       []string
		ok         bool
	}{
		{"enter keeps the order", "\r", fruit, true},
		{"J moves down", "J\r", []string{"banana", "apple", "cherry"}, true},
		{"the moved label stays selected", "JJ\r", []string{"banana", "cherry", "apple"}, true},
		{"K moves up", "jjK\r", []string{"apple", "cherry", "banana"}, true},
		{"shift+arrows move", shiftDown + shiftDown + shiftUp + "\r", []string{"banana", "apple", "cherry"}, true},
		{"arrows only select", down + down + up + "K\r", []string{"banana", "apple", "cherry"}, true},
		{"nothing moves past the ends", "K" + shiftUp + "k" + up + "jjj" + "J" + shiftDown + down + "\r", fruit, true},
		{"other keys and escapes are ignored", "x" + right + "\r", fruit, true},
		{"q cancels", "Jq", nil, false},
		{"esc cancels", "J" + esc, nil, false},
		{"ctrl-c cancels", "\x03", nil, false},
		{"keys running out cancels", "J", nil, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			k := keyedTerminal(t, tt.keys)
			got, ok := Reorder(k.Terminal, fruit)
			if !reflect.DeepEqual(got, tt.want) || ok != tt.ok {
				t.Errorf("Reorder = %v, %v; want %v, %v", got, ok, tt.want, tt.ok)
			}
			k.leftRaw()
			if tt.ok && !strings.HasSuffix(k.left(), strings.Join(tt.want, ", ")+"\n") {
				t.Errorf("the order isn't left on the screen: %q", k.left())
			}
		})
	}
	if fruit[0] != "apple" || fruit[2] != "cherry" {
		t.Errorf("Reorder changed the caller's labels: %v", fruit)
	}
}

func TestFilterNarrowsToWhatIsTyped(t *testing.T) {
	labels := []string{"Africa/Johannesburg", "Europe/London", "America/New_York", "Europe/Lisbon"}
	for _, tt := range []struct {
		name, keys string
		def        int
		want       int
		ok         bool
	}{
		{"enter takes the default", "\r", 2, 2, true},
		{"a default out of range starts at the top", "\r", -1, 0, true},
		{"typing narrows, ignoring case", "LON\r", 0, 1, true},
		{"the highlight stays on a label that still matches", "ope\r", 3, 3, true},
		{"arrows move through the matches", "europe" + down + "\r", 0, 3, true},
		{"moving stops at the ends", "europe" + up + down + down + "\r", 0, 3, true},
		{"backspace widens, keeping the highlight", "lonx\x7f\x7f\x7f\x7f\r", 0, 1, true},
		{"backspace with nothing typed is ignored", "\x7f\r", 1, 1, true},
		{"ctrl-u clears", "zzz\x15\r", 0, 0, true},
		{"enter with no matches is ignored", "zzz\r\x15\r", 0, 0, true},
		{"letters are typed, not commands", "jq\r", 0, 0, false},
		{"other keys and escapes are ignored", "\t" + right + "\r", 1, 1, true},
		{"esc cancels", "lon" + esc, 0, 0, false},
		{"ctrl-c cancels", "\x03", 0, 0, false},
		{"keys running out cancels", "lon", 0, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			k := keyedTerminal(t, tt.keys)
			got, ok := Filter(k.Terminal, labels, tt.def)
			if got != tt.want || ok != tt.ok {
				t.Errorf("Filter = %d, %v; want %d, %v", got, ok, tt.want, tt.ok)
			}
			k.leftRaw()
			if tt.ok && !strings.HasSuffix(k.left(), labels[tt.want]+"\n") {
				t.Errorf("the answer isn't left on the screen: %q", k.left())
			}
		})
	}
}

func TestFilterSaysWhenNothingMatches(t *testing.T) {
	k := keyedTerminal(t, "zzz"+esc)
	Filter(k.Terminal, fruit, 0)
	if !strings.Contains(k.shown(), "filter: zzz") || !strings.Contains(k.shown(), "(no matches)") {
		t.Errorf("no matches wasn't shown: %q", k.shown())
	}
}

func TestMultiFilterAnswersWithWhatIsTicked(t *testing.T) {
	k := keyedTerminal(t, "an "+esc+"ch \r")
	got, ok := MultiFilter(k.Terminal, fruit)
	if !reflect.DeepEqual(got, []int{1, 2}) || !ok {
		t.Errorf("MultiFilter = %v, %v; want [1 2], true", got, ok)
	}
	if !strings.HasSuffix(k.left(), "✔\x1b[0m banana\n  \x1b[32m✔\x1b[0m cherry\n") {
		t.Errorf("the answer isn't left on the screen: %q", k.left())
	}
	k.leftRaw()
	for _, keys := range []string{esc, "\x03", "an"} {
		k = keyedTerminal(t, keys)
		if _, ok := MultiFilter(k.Terminal, fruit); ok {
			t.Errorf("%q answered", keys)
		}
		k.leftRaw()
	}
}

func TestReadMaskedPutsTheTerminalBack(t *testing.T) {
	k := keyedTerminal(t, "tok\r")
	if line, ok := k.ReadMasked(); line != "tok" || !ok {
		t.Errorf("ReadMasked = %q, %v", line, ok)
	}
	if k.shown() != "***\n" {
		t.Errorf("echoed %q", k.shown())
	}
	k.leftRaw()
	if k.restoreRaw != nil {
		t.Error("the terminal still says it is in raw mode")
	}
}

func TestCountdownTakesAKeyAndClearsItself(t *testing.T) {
	k := keyedTerminal(t, "s")
	answer, ok := Countdown(k.Terminal, func(left int) string { return "going in " + string(rune('0'+left)) }, 3)
	if answer != CountdownSkip || !ok {
		t.Errorf("Countdown = %v, %v; want skip, true", answer, ok)
	}
	if !strings.Contains(k.shown(), "going in 3") || k.left() != "" {
		t.Errorf("drew %q, left %q", k.shown(), k.left())
	}
	k.leftRaw()
}
