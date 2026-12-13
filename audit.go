package main

import (
	"crypto/sha1"
	"encoding/hex"
	"image/color"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Password strength, estimated like KeeWeb does it, by the OWASP recommendations and the entropy.
const (
	strengthNone = iota
	strengthLow
	strengthGood
)

type strength struct {
	Level, Length int
	OnlyDigits    bool
}

func passwordStrength(p string) strength {
	runes := []rune(p)
	n := len(runes)
	if n == 0 {
		return strength{}
	}
	var counts [4]int // other, digits, lowercase letters, uppercase letters
	single := true
	prev := rune(-1)
	for _, r := range runes {
		class := 0
		switch {
		case r >= '0' && r <= '9':
			class = 1
		case r >= 'a' && r <= 'z':
			class = 2
		case r >= 'A' && r <= 'Z':
			class = 3
		}
		counts[class]++
		if single && r != prev {
			if prev == -1 {
				prev = r
			} else {
				single = false
			}
		}
	}
	onlyDigits := counts[1] == n
	switch {
	case n < 6 || single:
		return strength{strengthNone, n, onlyDigits}
	case n < 8:
		return strength{strengthLow, n, onlyDigits}
	}
	alphabet := 0
	for i, size := range [4]int{95, 10, 26, 26} {
		if counts[i] > 0 {
			alphabet += size
		}
	}
	level := strengthGood
	if float64(n)*math.Log2(float64(alphabet)) < 60 {
		level = strengthLow
	}
	return strength{level, n, onlyDigits}
}

// auditOptions are the Audit settings.
type auditOptions struct {
	Warnings   bool // show warnings about password strength
	Entropy    bool // check the length and randomness
	ExcludePin bool // never check short numeric PIN codes
	Online     bool // check the passwords on Have I Been Pwned
	AgeYears   int  // warn about passwords older than this, 0 for never
}

var auditAges = []int{0, 1, 2, 3, 5, 10}

func (a *App) auditOptions() auditOptions {
	p := a.fa.Preferences()
	return auditOptions{
		Warnings:   p.BoolWithFallback("auditPasswords", true),
		Entropy:    p.BoolWithFallback("auditPasswordEntropy", true),
		ExcludePin: p.BoolWithFallback("excludePinsFromAudit", true),
		Online:     p.Bool("checkPasswordsOnHIBP"),
		AgeYears:   p.Int("auditPasswordAge"),
	}
}

// auditIssue names the problem of the password of an entry: poor, weak, old, pwned or error, or says "" for none.
// pwned is looked up through exposed, which answers from what it knows and fetches the rest.
func auditIssue(e *Entry, o auditOptions, exposed func(password string) string) string {
	if !o.Warnings || e.IgnoreIssues || e.Password == "" {
		return ""
	}
	st := passwordStrength(e.Password)
	switch {
	case o.ExcludePin && st.OnlyDigits && st.Length <= 6:
		return ""
	case o.Entropy && st.Level < strengthLow:
		return "poor"
	case o.Entropy && st.Level < strengthGood:
		return "weak"
	case o.AgeYears > 0 && !e.Updated.IsZero() && e.Updated.AddDate(o.AgeYears, 0, 0).Before(time.Now()):
		return "old"
	}
	if o.Online && exposed != nil {
		return exposed(e.Password)
	}
	return ""
}

var issueText = map[string]string{
	"poor":  "The password is very weak, it's strongly recommended to change it.",
	"weak":  "The password is weak, it's recommended to change it.",
	"old":   "The password is old.",
	"pwned": "This password has been exposed in a data breach according to Have I Been Pwned, it's recommended to change it.",
	"error": "There was an error checking password strength online.",
}

// breaches remembers what the online check said about each password, by the SHA-1 of it.
var breaches = struct {
	sync.Mutex
	known map[string]string // "" is safe
	asked map[string]bool
}{known: map[string]string{}, asked: map[string]bool{}}

// exposed answers from the cache, and starts the online check of a password it has not seen. done runs on the UI
// thread when the answer arrives.
func exposedOnline(password string, done func()) string {
	sum := sha1.Sum([]byte(password))
	hash := strings.ToUpper(hex.EncodeToString(sum[:]))
	breaches.Lock()
	defer breaches.Unlock()
	if v, ok := breaches.known[hash]; ok {
		return v
	}
	if !breaches.asked[hash] {
		breaches.asked[hash] = true
		go func() {
			result := "error"
			res, err := http.Get("https://api.pwnedpasswords.com/range/" + hash[:5])
			if err == nil {
				body, rerr := io.ReadAll(res.Body)
				res.Body.Close()
				if rerr == nil && res.StatusCode == 200 {
					result = ""
					for _, line := range strings.Split(string(body), "\n") {
						if strings.HasPrefix(strings.TrimSpace(line), hash[5:]) {
							result = "pwned"
						}
					}
				}
			}
			breaches.Lock()
			if result != "error" {
				breaches.known[hash] = result
			}
			delete(breaches.asked, hash)
			breaches.Unlock()
			fyne.Do(done)
		}()
	}
	return ""
}

// issueBanner is the warning above the fields of an entry, with the button that hides it.
func (d *detailsView) issueBanner(e *Entry, issue string) fyne.CanvasObject {
	a := d.a
	// Like in KeeWeb the banner is filled with the error color and its text and icons are light.
	bg := canvas.NewRectangle(theme.Color(theme.ColorNameError))
	bg.CornerRadius = 3
	icon := container.NewThemeOverride(widget.NewIcon(theme.WarningIcon()), onErrorTheme{})
	text := container.NewThemeOverride(wrapLabel(issueText[issue]), onErrorTheme{})
	hide := newIconButton(theme.CancelIcon(), func() {
		var dlg dialog.Dialog
		forEntry := widget.NewButton("Don't show for this entry", func() {
			dlg.Hide()
			e.IgnoreIssues = true
			d.touch(e)
			d.show(e)
		})
		global := widget.NewButton("Adjust global settings", func() {
			dlg.Hide()
			a.openSettings("General")
			a.settings.scrollTo("audit")
		})
		dlg = dialog.NewCustom("Hide password issues", "Cancel",
			container.NewVBox(wrapLabel("There are different ways you can hide this warning:"), forEntry, global), a.win)
		dlg.Show()
	})
	hide.Pad = 4
	return container.NewStack(bg, container.NewThemeOverride(container.NewBorder(nil, nil, container.NewPadded(icon), hide, text), onErrorTheme{}))
}

// refresh draws the entry again, for a setting that changes what it shows.
func (d *detailsView) refresh() {
	if d.entry != nil {
		d.show(d.entry)
	}
}

// issueFor is the password issue of an entry under the current settings, which starts the online check when it is on.
func (d *detailsView) issueFor(e *Entry) string {
	return auditIssue(e, d.a.auditOptions(), func(p string) string {
		return exposedOnline(p, func() {
			if d.entry == e {
				d.refresh()
			}
		})
	})
}

// onErrorTheme gives the text on the error color the light color of KeeWeb.
type onErrorTheme struct{}

func (onErrorTheme) cur() fyne.Theme { return fyne.CurrentApp().Settings().Theme() }

func (t onErrorTheme) Color(name fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	if name == theme.ColorNameForeground {
		return color.White
	}
	return t.cur().Color(name, v)
}
func (t onErrorTheme) Font(s fyne.TextStyle) fyne.Resource     { return t.cur().Font(s) }
func (t onErrorTheme) Icon(i fyne.ThemeIconName) fyne.Resource { return t.cur().Icon(i) }
func (t onErrorTheme) Size(s fyne.ThemeSizeName) float32       { return t.cur().Size(s) }
