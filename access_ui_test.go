package main

import (
	"strings"
	"testing"
)

func TestDefaultAccessPasswordHash(t *testing.T) {
	got := hashAccessPassword("GConnect@2026")
	want := "b301629b8ba648025b7cb59612c4b8df7838a81c526e8d9d8f00fe0e5d0faf0b"
	if got != want {
		t.Fatalf("hash=%s want=%s", got, want)
	}
}

func TestNormalizeAccessConfigDefaultsTo60Minutes(t *testing.T) {
	c := normalizeAccessUIConfig(accessUIConfig{})
	if c.SessionMinutes != 60 {
		t.Fatalf("SessionMinutes=%d want=60", c.SessionMinutes)
	}
	if c.BankName != "MBBank" || c.AccountNo != "67777777778" || c.AccountName != "TRAN HUU TAI" {
		t.Fatalf("bank defaults sai: %+v", c)
	}
	if c.PasswordHash == "" {
		t.Fatal("passwordHash trống")
	}
}

func TestPatchIndexMovesWarningToBottomAndAddsScripts(t *testing.T) {
	in := `<html><body><main>
    <!-- SAFETY WARNING -->
    <section id="safetyWarning">warning</section>

    <!-- DONATION -->
    <section>donate</section>
  </main></body></html>`
	out := patchIndexForAccess(in)
	if strings.Count(out, `id="safetyWarning"`) != 1 {
		t.Fatalf("warning count=%d", strings.Count(out, `id="safetyWarning"`))
	}
	warning := strings.Index(out, `id="safetyWarning"`)
	donation := strings.Index(out, `<!-- DONATION -->`)
	mainEnd := strings.Index(out, `</main>`)
	if !(donation >= 0 && warning > donation && warning < mainEnd) {
		t.Fatalf("warning không nằm cuối main: donation=%d warning=%d mainEnd=%d", donation, warning, mainEnd)
	}
	if !strings.Contains(out, `src="/access-config.js"`) || !strings.Contains(out, `src="/access-lock.js"`) {
		t.Fatal("thiếu script access")
	}
}
