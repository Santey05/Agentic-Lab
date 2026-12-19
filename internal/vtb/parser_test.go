package vtb

import (
	"os"
	"testing"
)

func TestMoney(t *testing.T) {
	for s, w := range map[string]int64{"−1 200,50 ₽": -120050, "0 RUB": 0, "-1.09 RUB": -109, "123,45 RUB": 12345} {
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
	if os.Getenv("VTB_EXPECT_FEE_DIFFERENCE") == "1" {
		if s.DiffKopecks != 0 || s.Fees <= 0 || s.IncomeKopecks-s.DeclaredIncome != s.Fees || s.ExpenseKopecks-s.DeclaredExpense != s.Fees || s.Reconciled {
			t.Fatal("unexpected reconciliation")
		}
		return
	}
	if !s.Reconciled {
		t.Fatal("mismatch")
	}
}

func TestIndependentColumns(t *testing.T) {
	centers := []int{100, 75, 50}
	got, ok := align(centers, []fragment{{109, "А"}, {100, "Б"}, {92, "В"}, {84, "Г"}, {75, "Д"}, {67, "Е"}}, false)
	if !ok || got[0] != "А Б В" || got[1] != "Г Д Е" || got[2] != "" {
		t.Fatal(got)
	}
	if _, ok = align(centers, []fragment{{100, "А"}, {50, "Б"}}, true); ok {
		t.Fatal("missing row")
	}
	if _, ok = align(centers, []fragment{{115, "А"}, {75, "Б"}, {50, "В"}}, true); ok {
		t.Fatal("ambiguous row")
	}
}
