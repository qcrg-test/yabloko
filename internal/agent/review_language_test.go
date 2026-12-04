package agent

import "testing"

func TestRussianReviewText(t *testing.T) {
	for text, want := range map[string]bool{
		"Отчёт подтверждает выполнение.":     true,
		"Приложен файл JPEG.":                true,
		"The report meets the criteria.":     false,
		"The report meets the criteria. Да.": false,
		"10":                                 false,
		"":                                   false,
	} {
		if got := russianReviewText(text); got != want {
			t.Errorf("russianReviewText(%q) = %t, want %t", text, got, want)
		}
	}
}
