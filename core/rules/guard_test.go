package rules

import (
	"strings"
	"testing"

	"litagent/core/model"
)

func TestGuardAccept(t *testing.T) {
	long := "Это достаточно длинный текст для проверки защиты от порчи."
	cases := []struct {
		name   string
		before string
		after  string
		want   bool
	}{
		{"identical", long, long, true},
		{"short run ignored", "короткий текст", "", true},
		{"one word fixed", long, strings.Replace(long, "достаточно", "достаточно", 1), true},
		{"whole run wiped", long, "", false},
		{"length shrunk", long, long[:len(long)/2], false},
		{"digits changed", "Глава 12 " + long, "Глава 13 " + long, false},
		{"half the words replaced", "альфа бета гамма дельта эпсилон дзета эта тета йота каппа лямбда мю",
			"раз два три четыре пять шесть семь восемь девять десять одиннадцать двенадцать", false},
	}
	for _, tc := range cases {
		if got := guardAccept(tc.before, tc.after); got != tc.want {
			t.Errorf("%s: guardAccept = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestGuardRejectsDestructiveRule(t *testing.T) {
	e := NewEngineFor(func(string) bool { return true })
	inlines := []model.Inline{&model.Text{Value: "Это достаточно длинный текст, который правило пытается уничтожить целиком."}}
	tr := &textRule{
		id: "dehyph", category: "spelling", level: ConfB,
		transform: func(string) (string, []Finding) { return "", nil },
	}

	e.applyTextStep(tr, inlines, "sec", new([]Finding), true)

	if got := inlines[0].(*model.Text).Value; got == "" {
		t.Fatal("guarded rule wiped the run despite the guard")
	}
	if e.GuardRejected() != 1 {
		t.Errorf("GuardRejected = %d, want 1", e.GuardRejected())
	}
}

func TestGuardAllowsNormalDehyphenation(t *testing.T) {
	e := NewEngineFor(func(string) bool { return true })
	text := "Длинное слово пере-нос здесь и ещё одно сло-во, чтобы фрагмент был достаточно длинным для проверки, и ещё немного слов для запаса."
	inlines := []model.Inline{&model.Text{Value: text}}
	tr := &textRule{
		id: "dehyph", category: "spelling", level: ConfB,
		transform: func(s string) (string, []Finding) {
			return strings.ReplaceAll(s, "-", ""), nil
		},
	}

	e.applyTextStep(tr, inlines, "sec", new([]Finding), true)

	if e.GuardRejected() != 0 {
		t.Errorf("legit dehyphenation was rejected")
	}
	if strings.Contains(inlines[0].(*model.Text).Value, "-") {
		t.Errorf("legit dehyphenation was not applied: %q", inlines[0].(*model.Text).Value)
	}
}
