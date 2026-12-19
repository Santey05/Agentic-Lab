package vtb

import (
	"os"
	"testing"
)

func TestMoney(t *testing.T) {
	for s, w := range map[string]int64{"0 RUB": 0, "-1.09 RUB": -109, "123,45 RUB": 12345} {
		if v, e := money(s); e != nil || v != w {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"1.2 RUB", "1.000 RUB", "1 USD"} {
		if _, e := money(s); e == nil {
			t.Fatal(s)
		}
	}
}
func TestLocal(t *testing.T) {
	path := os.Getenv("VTB_SAMPLE")
	if path == "" {
		t.Skip()
	}
	s, e := Parse(path)
	if e != nil {
		t.Fatal(e)
	}
	if !s.Reconciled {
		t.Fatal("mismatch")
	}
}
