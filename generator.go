package main

import (
	"crypto/rand"
	"math/big"
	"strings"
)

// The character ranges of the generator of KeeWeb. The upper, lower and digit ranges leave out the characters that
// look alike, and the ambiguous option adds them back.
const (
	rangeUpper     = "ABCDEFGHJKLMNPQRSTUVWXYZ"
	rangeLower     = "abcdefghijkmnpqrstuvwxyz"
	rangeDigits    = "123456789"
	rangeSpecial   = "!@#$%^&*_+-=,./?;:`\"~'\\"
	rangeBrackets  = "(){}[]<>"
	rangeHigh      = "¡¢£¤¥¦§©ª«¬®¯°±²³´µ¶¹º»¼½¾¿ÀÁÂÃÄÅÆÇÈÉÊËÌÍÎÏÐÑÒÓÔÕÖ×ØÙÚÛÜÝÞßàáâãäåæçèéêëìíîïðñòóôõö÷øùúûüýþ"
	rangeAmbiguous = "O0oIl"
)

// genOptions is a preset of the generator.
type genOptions struct {
	Name                                                     string
	Length                                                   int
	Upper, Lower, Digits, Special, Brackets, High, Ambiguous bool
	// Include are more characters to draw from, and Pattern says which range each position uses: X is any of the
	// selected ranges, any other character stands for itself.
	Include, Pattern string
	Pronounceable    bool
}

func defaultGen() genOptions {
	return genOptions{Name: "default preset", Length: 16, Upper: true, Lower: true, Digits: true}
}

// genLengths are the values of the length slider, like KeeWeb has them.
var genLengths = []int{3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 22, 24, 26, 28, 30, 32, 48, 64}

// lengthIndex is the position on the slider of a length, or of the next larger one.
func lengthIndex(n int) int {
	for i, l := range genLengths {
		if l >= n {
			return i
		}
	}
	return len(genLengths) - 1
}

// genPresets are the built in presets of KeeWeb.
var genPresets = []genOptions{
	defaultGen(),
	{Name: "pronounceable", Length: 10, Lower: true, Upper: true, Pronounceable: true},
	{Name: "medium length", Length: 16, Upper: true, Lower: true, Digits: true, Special: true, Brackets: true, Ambiguous: true},
	{Name: "long", Length: 32, Upper: true, Lower: true, Digits: true},
	{Name: "4-digit PIN", Length: 4, Digits: true},
	{Name: "MAC address", Length: 17, Include: "0123456789ABCDEF", Pattern: "XX-"},
	{Name: "128-bit hash", Length: 32, Include: "0123456789abcdef"},
	{Name: "256-bit hash", Length: 64, Include: "0123456789abcdef"},
}

// derivedGen is the preset "like old password": the sets of characters that a password uses.
func derivedGen(password string) genOptions {
	o := genOptions{Name: "like old password"}
	for _, r := range password {
		o.Length++
		for _, x := range []struct {
			set string
			on  *bool
		}{{rangeUpper, &o.Upper}, {rangeLower, &o.Lower}, {rangeDigits, &o.Digits}, {rangeSpecial, &o.Special}, {rangeBrackets, &o.Brackets}, {rangeHigh, &o.High}, {rangeAmbiguous, &o.Ambiguous}} {
			if strings.ContainsRune(x.set, r) {
				*x.on = true
			}
		}
	}
	return o
}

func (o genOptions) ranges() []string {
	var out []string
	for _, x := range []struct {
		on  bool
		set string
	}{{o.Upper, rangeUpper}, {o.Lower, rangeLower}, {o.Digits, rangeDigits}, {o.Special, rangeSpecial}, {o.Brackets, rangeBrackets}, {o.High, rangeHigh}, {o.Ambiguous, rangeAmbiguous}} {
		if x.on {
			out = append(out, x.set)
		}
	}
	if o.Include != "" {
		out = append(out, o.Include)
	}
	return out
}

func randInt(n int) int {
	if n <= 1 {
		return 0
	}
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(v.Int64())
}

func shuffle(r []rune) {
	for i := len(r) - 1; i > 0; i-- {
		j := randInt(i + 1)
		r[i], r[j] = r[j], r[i]
	}
}

// generate makes a password the way KeeWeb does: every selected range is used at least once, then the positions are
// shuffled.
func (o genOptions) generate() string {
	if o.Length <= 0 {
		return ""
	}
	if o.Pronounceable {
		return o.pronounceable()
	}
	ranges := o.ranges()
	if len(ranges) == 0 {
		return ""
	}
	pattern := []rune(o.Pattern)
	if len(pattern) == 0 {
		pattern = []rune{'X'}
	}
	count := 0
	for i := 0; i < o.Length; i++ {
		if pattern[i%len(pattern)] == 'X' {
			count++
		}
	}
	generated := make([]rune, 0, count)
	for i := 0; i < count; i++ {
		ix := i
		if i >= len(ranges) {
			ix = randInt(len(ranges))
		}
		set := []rune(ranges[ix])
		generated = append(generated, set[randInt(len(set))])
	}
	shuffle(generated)
	out := make([]rune, 0, o.Length)
	for i := 0; i < o.Length; i++ {
		if c := pattern[i%len(pattern)]; c == 'X' {
			out = append(out, generated[len(generated)-1])
			generated = generated[:len(generated)-1]
		} else {
			out = append(out, c)
		}
	}
	return string(out)
}

var (
	phoneticPre  = []string{"b", "c", "d", "f", "g", "h", "j", "k", "l", "m", "n", "p", "qu", "r", "s", "t", "bl", "ch", "cl", "cr", "dr", "fl", "fr", "gl", "gr", "kl", "kr", "ph", "pr", "pl", "sc", "sh", "sl", "sn", "sr", "st", "str", "sw", "th", "tr", "br", "v", "w", "y", "z"}
	phoneticMid  = []string{"a", "e", "i", "o", "u", "ee", "ie", "oo", "ou", "ue"}
	phoneticPost = []string{"b", "d", "f", "g", "k", "l", "m", "n", "p", "r", "s", "t", "y", "ch", "ck", "ln", "nk", "ng", "rn", "sh", "sk", "st", "th", "x", "z"}
)

// pronounceable builds a word from syllables, and capitalizes a letter in each run of eight when upper case is on.
func (o genOptions) pronounceable() string {
	var b strings.Builder
	for len([]rune(b.String())) < o.Length {
		b.WriteString(phoneticPre[randInt(len(phoneticPre))])
		b.WriteString(phoneticMid[randInt(len(phoneticMid))])
		if randInt(2) == 0 {
			b.WriteString(phoneticPost[randInt(len(phoneticPost))])
		}
	}
	word := []rune(b.String())[:o.Length]
	if o.Upper {
		for i := 0; i < len(word); i += 8 {
			j := i + randInt(min(8, len(word)-i))
			word[j] = []rune(strings.ToUpper(string(word[j])))[0]
		}
	}
	return string(word)
}
