package main

// auditOptions are the Audit settings.
type auditOptions struct {
	Weak       bool
	MinLength  int
	Duplicates bool
}

var auditLengths = []int{6, 8, 10, 12, 16}

func (a *App) auditOptions() auditOptions {
	p := a.fa.Preferences()
	return auditOptions{
		Weak:       p.BoolWithFallback("auditWeak", true),
		MinLength:  p.IntWithFallback("auditMinLength", 8),
		Duplicates: p.BoolWithFallback("auditDuplicates", true),
	}
}

// auditIssues lists what is wrong with the password of an entry. Entries in the trash and empty passwords are not checked.
func auditIssues(e *Entry, o auditOptions) []string {
	if e.Password == "" || e.Group == nil || e.Group.Trash {
		return nil
	}
	var out []string
	if o.Weak && len([]rune(e.Password)) < o.MinLength {
		out = append(out, "The password is weak")
	}
	if o.Duplicates && e.Vault != nil {
		for _, x := range e.Vault.AllEntries() {
			if x != e && x.Password == e.Password && x.Group != nil && !x.Group.Trash {
				out = append(out, "The same password is used by another entry")
				break
			}
		}
	}
	return out
}

// refresh draws the entry again, for a setting that changes what it shows.
func (d *detailsView) refresh() {
	if d.entry != nil {
		d.show(d.entry)
	}
}
