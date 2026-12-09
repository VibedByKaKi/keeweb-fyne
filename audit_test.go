package main

import "testing"

func TestAudit(t *testing.T) {
	v := NewVault("Audit")
	weak := v.AddEntry(v.Root, "")
	weak.Password = "abc"
	a := v.AddEntry(v.Root, "")
	a.Password = "long enough password"
	b := v.AddEntry(v.Root, "")
	b.Password = "long enough password"
	gone := v.AddEntry(v.Root, "")
	gone.Password = "long enough password"
	v.Delete(gone)
	o := auditOptions{Weak: true, MinLength: 8, Duplicates: true}
	if got := auditIssues(weak, o); len(got) != 1 {
		t.Errorf("the short password has %v", got)
	}
	if got := auditIssues(a, o); len(got) != 1 {
		t.Errorf("the duplicate has %v", got)
	}
	if got := auditIssues(gone, o); len(got) != 0 {
		t.Errorf("an entry in the trash has %v", got)
	}
	o.Duplicates = false
	if got := auditIssues(a, o); len(got) != 0 {
		t.Errorf("a good password has %v with duplicates off", got)
	}
}
