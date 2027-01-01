package prompt

import "testing"

func TestFormate(t *testing.T) {
	for _, format := range []string{"", FormatMarkdown, FormatMessages} {
		if !ValidFormat(format) {
			t.Errorf("Format %q abgelehnt", format)
		}
	}
	if ValidFormat("yaml") {
		t.Fatal("unbekanntes Format angenommen")
	}
}

func TestJSONIstDeterministischUndOhneHTMLEscaping(t *testing.T) {
	messages := []Message{{
		Role: RoleSystem, Content: "Rolle: dev -> review", Kind: KindRole, Stable: true,
	}, {
		Role: RoleUser, Content: "Aufgabe 1 — Probe", Kind: KindAuftrag,
	}}
	want := "[\n" +
		"  {\n" +
		"    \"role\": \"system\",\n" +
		"    \"content\": \"Rolle: dev -> review\",\n" +
		"    \"kind\": \"role\",\n" +
		"    \"stable\": true\n" +
		"  },\n" +
		"  {\n" +
		"    \"role\": \"user\",\n" +
		"    \"content\": \"Aufgabe 1 — Probe\",\n" +
		"    \"kind\": \"auftrag\"\n" +
		"  }\n" +
		"]\n"
	for i := 0; i < 100; i++ {
		if got := JSON(messages); got != want {
			t.Fatalf("JSON =\n%s\nerwartet:\n%s", got, want)
		}
	}
}
