package main

import "testing"

func TestToastShows(t *testing.T) {
	a := newTestApp(t, 900, 700)
	a.openScreen.openDemo()
	a.toast("Copied")
	t.Logf("card visible=%v pos=%v size=%v bg=%v label=%v min=%v", a.toastCard.Visible(), a.toastCard.Position(), a.toastCard.Size(), a.toastBg.Size(), a.toastLabel.Size(), a.toastCard.MinSize())
	if a.toastCard.Size().Width < 60 || a.toastCard.Size().Height < 10 {
		t.Fatalf("toast is too small: %v", a.toastCard.Size())
	}
}
