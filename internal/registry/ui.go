package registry

import (
	"fmt"
	"time"
)

// UIView ist die Antwort von `ui`. Sie kommt erst, wenn der Server endet.
type UIView struct {
	Addr string `json:"addr"`
}

// UIServer startet das Board und kehrt erst zurück, wenn es endet.
//
// Ein Haken statt eines direkten Aufrufs: das Board ist ein *Client* der
// Registry (§2, Invariante 3) und muss sie deshalb kennen — die Registry darf
// umgekehrt nichts vom Board wissen, sonst hinge sie an einer ihrer
// Oberflächen. Eingehängt wird beim Start, wie bei SetCommandCheck.
type UIServer func(root, addr string, now func() time.Time) (string, error)

var serveUI UIServer

// SetUIServer hinterlegt die Umsetzung.
func SetUIServer(f UIServer) {
	if f != nil {
		serveUI = f
	}
}

func startUI(c *Ctx, a Args) (*UIView, error) {
	if serveUI == nil {
		return nil, fmt.Errorf("dieses Programm hat kein Board eingebaut")
	}
	addr, err := serveUI(c.Root, a.Str("addr"), c.Now)
	if err != nil {
		return nil, err
	}
	return &UIView{Addr: addr}, nil
}

func uiHuman(val any) string {
	return fmt.Sprintf("Board auf %s beendet.\n", val.(*UIView).Addr)
}
