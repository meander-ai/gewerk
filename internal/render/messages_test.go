package render

import (
	"reflect"
	"strings"
	"testing"
)

// TestGoldenMessagesVoll ist das Erfolgskriterium aus §8/M2 für die zweite
// Serialisierung: gleiche Eingabe, byte-identische Message-JSON-Ausgabe.
func TestGoldenMessagesVoll(t *testing.T) { golden(t, "voll.messages", MessagesJSON(Messages(full()))) }

// TestGoldenMessagesMinimal: dieselbe kleine Eingabe wie der
// Markdown-Golden-Test, als Message-Liste.
func TestGoldenMessagesMinimal(t *testing.T) {
	golden(t, "minimal.messages", MessagesJSON(Messages(minimal())))
}

// TestGoldenMessagesOhneRueckweisung: `lastRejection` ohne Rückweisung
// erzeugt weder einen Block noch eine Message.
func TestGoldenMessagesOhneRueckweisung(t *testing.T) {
	in := full()
	for i := range in.Layers {
		if in.Layers[i].Type == "lastRejection" {
			in.Layers[i].Rejection = nil
		}
	}
	golden(t, "ohne-rueckweisung.messages", MessagesJSON(Messages(in)))
}

// TestMessagesBildenDieBlocklisteAb prüft die Abbildung aus ADR 0032: ein
// stabiler System-Kopf für die Rolle, genau eine Message pro Block in
// unveränderter Reihenfolge mit erhaltenen Metadaten, ein flüchtiger
// User-Auftrag am Ende.
func TestMessagesBildenDieBlocklisteAb(t *testing.T) {
	in := full()
	blocks := Blocks(in)
	msgs := Messages(in)
	if len(msgs) != len(blocks)+2 {
		t.Fatalf("%d Messages zu %d Blöcken", len(msgs), len(blocks))
	}

	kopf := msgs[0]
	if kopf.Role != RoleSystem || kopf.Kind != KindRole || !kopf.Stable {
		t.Fatalf("Kopf = %+v", kopf)
	}
	if !strings.Contains(kopf.Content, in.Role) {
		t.Fatalf("Kopf ohne Rolle: %q", kopf.Content)
	}

	for i, blk := range blocks {
		m := msgs[i+1]
		if m.Kind != blk.Kind || m.Title != blk.Title || m.Content != blk.Body {
			t.Fatalf("Message %d verlor Metadaten:\n%+v\nzu Block\n%+v", i+1, m, blk)
		}
		wantRole := RoleUser
		if blk.Stable {
			wantRole = RoleSystem
		}
		if m.Role != wantRole {
			t.Fatalf("Message %d (%s): Rolle %q, erwartet %q", i+1, blk.Kind, m.Role, wantRole)
		}
		if m.Stable != blk.Stable {
			t.Fatalf("Message %d (%s): Stable = %v, Block stable = %v", i+1, blk.Kind, m.Stable, blk.Stable)
		}
	}

	auftrag := msgs[len(msgs)-1]
	if auftrag.Role != RoleUser || auftrag.Kind != KindAuftrag || auftrag.Stable {
		t.Fatalf("Auftrag = %+v", auftrag)
	}
	if !strings.Contains(auftrag.Content, in.Task.ID) || !strings.Contains(auftrag.Content, in.Task.Title) {
		t.Fatalf("Auftrag ohne Kennung: %q", auftrag.Content)
	}
}

// TestMessagesStabilesPraefix: das stabile Präfix der Blöcke muss sich als
// zusammenhängendes führendes System-Präfix abbilden lassen — sonst bräche
// der Cache, laut §4.7 der größte einzelne Kostenhebel im System.
func TestMessagesStabilesPraefix(t *testing.T) {
	in := full()
	blocks := Blocks(in)
	msgs := Messages(in)
	n := StablePrefix(blocks)
	if n == 0 {
		t.Fatal("kein stabiles Präfix")
	}
	// Kopf plus die n stabilen Blöcke bilden den führenden System-Block.
	for i := 0; i <= n; i++ {
		if msgs[i].Role != RoleSystem {
			t.Fatalf("Message %d im Präfix hat Rolle %q", i, msgs[i].Role)
		}
	}
	for i := n + 1; i < len(msgs); i++ {
		if msgs[i].Role == RoleSystem {
			t.Fatalf("Message %d (%s) ist system hinter dem Präfix", i, msgs[i].Kind)
		}
	}
	// Eine andere Aufgabe darf das Präfix nicht verändern.
	other := full()
	other.Task.ID = "999"
	other.Task.Title = "Etwas ganz anderes"
	other.Layers[3].Sections = []string{"Beschreibung"}
	a, b := Messages(full()), Messages(other)
	for i := 0; i <= n; i++ {
		if a[i] != b[i] {
			t.Fatalf("Message %d des Präfixes hängt an der Aufgabe", i)
		}
	}
}

// TestMessagesLeereAbschnitte: ein angeforderter, noch nicht geschriebener
// Abschnitt verschwindet auch in der Message-Liste nicht, sondern wird als
// offen gekennzeichnet (§4.8).
func TestMessagesLeereAbschnitte(t *testing.T) {
	in := Input{
		Role: "dev",
		Task: Task{ID: "1", Title: "T", Sections: []Section{{Name: "Beschreibung", Body: "da"}}},
		Layers: []Layer{
			{Type: "taskSections", Sections: []string{"Beschreibung", "Architektur-Notiz"}},
		},
	}
	msgs := Messages(in)
	// Kopf, zwei Abschnitte, Auftrag.
	if len(msgs) != 4 {
		t.Fatalf("%d Messages, erwartet 4", len(msgs))
	}
	if msgs[2].Content != "(noch nicht geschrieben)" || msgs[2].Role != RoleUser {
		t.Fatalf("leerer Abschnitt = %+v", msgs[2])
	}
}

// TestMessagesInformationserhalt: gegen über Blocks geht nichts verloren und
// nichts kommt doppelt hinzu — die Middle-Messages sind genau die
// Blockliste. Was Markdown in Kopf- und Schlussüberschrift steht (Rolle,
// Task-ID, Titel), steht in den Messages in Kopf und Auftrag.
func TestMessagesInformationserhalt(t *testing.T) {
	in := full()
	blocks := Blocks(in)
	msgs := Messages(in)

	wantBodies := map[string]int{}
	for _, blk := range blocks {
		wantBodies[blk.Body]++
	}
	gotBodies := map[string]int{}
	for _, m := range msgs[1 : len(msgs)-1] {
		gotBodies[m.Content]++
	}
	if !reflect.DeepEqual(wantBodies, gotBodies) {
		t.Fatalf("Block-Inhalte und Message-Inhalte unterscheiden sich:\n%v\n%v", wantBodies, gotBodies)
	}

	md := Markdown(in)
	rahmen := msgs[0].Content + "\n" + msgs[len(msgs)-1].Content
	for _, want := range []string{in.Role, in.Task.ID, in.Task.Title} {
		if !strings.Contains(md, want) {
			t.Fatalf("Markdown ohne %q", want)
		}
		if !strings.Contains(rahmen, want) {
			t.Fatalf("Messages ohne %q", want)
		}
	}
}

// TestMessagesJSONIstDeterministisch: hundert Wiederholungen ändern kein
// Byte, und die Feldreihenfolge ist festgelegt (role, content, kind, title,
// stable) — die Struktur hat keine Maps, die die Reihenfolge verwürfeln
// könnten. Invariante 4.
func TestMessagesJSONIstDeterministisch(t *testing.T) {
	want := MessagesJSON(Messages(full()))
	for i := 0; i < 100; i++ {
		if got := MessagesJSON(Messages(full())); got != want {
			t.Fatalf("Durchlauf %d weicht ab", i)
		}
	}

	// Ein Block mit allen fünf Feldern: der erste Block von full() ist ein
	// stabiles kb-Dokument mit Titel.
	msgs := Messages(full())
	one := MessagesJSON([]Message{msgs[1]})
	pos := -1
	for _, key := range []string{`"role"`, `"content"`, `"kind"`, `"title"`, `"stable"`} {
		idx := strings.Index(one, key)
		if idx < 0 {
			t.Fatalf("Feld %s fehlt in der Ausgabe:\n%s", key, one)
		}
		if idx < pos {
			t.Fatalf("Feld %s steht vor seinem Vorgänger:\n%s", key, one)
		}
		pos = idx
	}

	// Der Kopf hat keinen Titel; der Auftrag weder Titel noch
	// Stable-Markierung. Die omitempty-Felder dürfen nicht auftauchen.
	kopf := MessagesJSON([]Message{msgs[0]})
	if strings.Contains(kopf, `"title"`) {
		t.Fatalf("Kopf ohne Titel trägt ein title-Feld:\n%s", kopf)
	}
	if !strings.Contains(kopf, `"stable": true`) {
		t.Fatalf("Kopf ohne stable-Markierung:\n%s", kopf)
	}
	auftrag := MessagesJSON([]Message{msgs[len(msgs)-1]})
	if strings.Contains(auftrag, `"title"`) || strings.Contains(auftrag, `"stable"`) {
		t.Fatalf("Auftrag trägt ein leeres Metadaten-Feld:\n%s", auftrag)
	}
}
