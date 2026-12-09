package main

import "testing"

func TestPasswordStrength(t *testing.T) {
	cases := []struct {
		password string
		level    int
		digits   bool
	}{
		{"", strengthNone, false},
		{"12345", strengthNone, true},
		{"aaaaaaaa", strengthNone, false},
		{"abcdefg", strengthLow, false},
		{"abcdefgh", strengthLow, false},        // 8 * log2(26) is about 37 bits
		{"1234567890", strengthLow, true},       // 10 * log2(10) is about 33 bits
		{"Tr0ub4dor&3xyz", strengthGood, false}, // 14 * log2(95 + 10 + 26 + 26) is over 60 bits
	}
	for _, c := range cases {
		got := passwordStrength(c.password)
		if got.Level != c.level || got.OnlyDigits != c.digits {
			t.Errorf("%q has level %d and digits %v, want %d and %v", c.password, got.Level, got.OnlyDigits, c.level, c.digits)
		}
	}
}

func TestAuditIssue(t *testing.T) {
	v := NewVault("Audit")
	e := v.AddEntry(v.Root, "")
	o := auditOptions{Warnings: true, Entropy: true, ExcludePin: true}
	check := func(password, want string) {
		t.Helper()
		e.Password = password
		if got := auditIssue(e, o, nil); got != want {
			t.Errorf("%q is %q, want %q", password, got, want)
		}
	}
	check("", "")
	check("abc", "poor")
	check("abcdefg", "weak")
	check("123456", "") // a short PIN is not checked
	check("1234567", "weak")
	check("Tr0ub4dor&3xyz", "")

	e.IgnoreIssues = true
	check("abc", "")
	e.IgnoreIssues = false
	o.Warnings = false
	check("abc", "")
	o.Warnings = true
	o.Entropy = false
	check("abc", "")

	o.AgeYears = 1
	e.Password = "Tr0ub4dor&3xyz"
	if got := auditIssue(e, o, nil); got != "" {
		t.Errorf("a new password is %q", got)
	}
	e.Updated = e.Updated.AddDate(-2, 0, 0)
	if got := auditIssue(e, o, nil); got != "old" {
		t.Errorf("an old password is %q", got)
	}

	o.AgeYears = 0
	o.Online = true
	e.Updated = e.Updated.AddDate(2, 0, 0)
	if got := auditIssue(e, o, func(string) string { return "pwned" }); got != "pwned" {
		t.Errorf("an exposed password is %q", got)
	}
}

func TestIgnoreIssuesIsSaved(t *testing.T) {
	v := NewVault("Audit")
	v.Password = "pw"
	e := v.AddEntry(v.Root, "")
	e.Title, e.Password = "x", "abc"
	e.IgnoreIssues = true
	data, err := v.Encode()
	if err != nil {
		t.Fatal(err)
	}
	back, err := OpenVault("Audit", "", data, "pw", nil)
	if err != nil {
		t.Fatal(err)
	}
	got := entryByTitle(back, "x")
	if got == nil || !got.IgnoreIssues {
		t.Fatal("the setting to hide the issues of the entry did not survive saving")
	}
}
