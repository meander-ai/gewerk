package ui

import (
	"testing"

	"github.com/meander-ai/gewerk/internal/registry"
)

func TestStatusToneDesignSystem(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		status string
		tone   string
	}{
		{status: "bereit", tone: "neutral"},
		{status: "läuft", tone: "info"},
		{status: "fertig", tone: "success"},
		{status: "wartet", tone: "warning"},
		{status: "wartet auf Mensch", tone: "warning"},
		{status: "zurückgestellt", tone: "danger"},
	} {
		t.Run(test.status, func(t *testing.T) {
			t.Parallel()
			if got := statusTone(test.status); got != test.tone {
				t.Fatalf("statusTone(%q) = %q, erwartet %q", test.status, got, test.tone)
			}
		})
	}
}

func TestKostenlimitStatusDesignSystem(t *testing.T) {
	t.Parallel()
	status, tone, _ := mobileSprintStatus(&registry.SprintView{
		Finished: "zeit",
		Reason:   "kostenlimit",
	}, 1)
	if status != "Kostenlimit" || tone != "danger" {
		t.Fatalf("Kostenlimit = %q/%q, erwartet Kostenlimit/danger", status, tone)
	}
}
