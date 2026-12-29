package models

import (
	"regexp"
	"strings"
)

// Сохраняем исходную запись для вывода и очищаем номер для набора и поиска.
type ExternalPhone struct {
	Label string `json:"label"`
	Dial  string `json:"dial"`
}

var extensionSuffix = regexp.MustCompile(`(?i)(^|[[:space:];,]+)доб\.?[[:space:]]*([0-9]+)$`)
var phoneFormat = regexp.MustCompile(`^[+]?[0-9() .\t\x{00a0}–—-]+$`)
var separators = regexp.MustCompile(`[^0-9+]`)

func DialNumber(raw string) string {
	raw = strings.TrimSpace(raw)
	if !phoneFormat.MatchString(raw) {
		return ""
	}
	n := separators.ReplaceAllString(raw, "")
	if n == "+" || len(strings.TrimPrefix(n, "+")) > 15 {
		return ""
	}
	return n
}

// Старые версии сохраняли общий добавочный в конце units.phone.
// Не показываем его и не переносим в номера сотрудников.
func ExternalNumbers(value string) string {
	return strings.TrimSpace(extensionSuffix.ReplaceAllString(strings.TrimSpace(value), ""))
}

func DepartmentPhones(value string) []ExternalPhone {
	value = ExternalNumbers(value)
	result := []ExternalPhone{}
	for _, line := range strings.FieldsFunc(value, func(r rune) bool { return strings.ContainsRune(",;\n\r", r) }) {
		label := strings.TrimSpace(line)
		if label != "" {
			result = append(result, ExternalPhone{Label: label, Dial: DialNumber(label)})
		}
	}
	return result
}

func ValidDepartmentPhones(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return true
	}
	if ExternalNumbers(value) != value {
		return false
	}
	phones := DepartmentPhones(value)
	if len(phones) == 0 || len(phones) > 3 {
		return false
	}
	for _, p := range phones {
		if p.Dial == "" {
			return false
		}
	}
	return true
}

func MatchesPhone(phones []ExternalPhone, query string) bool {
	digits := strings.TrimPrefix(DialNumber(query), "+")
	if len(digits) < 4 {
		return false
	}
	for _, phone := range phones {
		if strings.Contains(phone.Dial, digits) {
			return true
		}
	}
	return false
}

// PhoneRun описывает одну ячейку внешних номеров и число строк под ней.
type PhoneRun struct {
	Phones []ExternalPhone `json:"phones"`
	Count  int             `json:"count"`
}

func (g Group) EmployeePhones(e Employee) []ExternalPhone {
	value := strings.TrimSpace(e.ExternalPhone)
	if value == "" {
		return g.Phones
	}
	return []ExternalPhone{{Label: value, Dial: DialNumber(value)}}
}

func sameNumbers(a, b []ExternalPhone) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	for i, phone := range a {
		// Не объединяем прочерки и текстовые примечания из старых записей.
		if phone.Dial == "" || strings.TrimPrefix(phone.Dial, "+") != strings.TrimPrefix(b[i].Dial, "+") {
			return false
		}
	}
	return true
}

// Строим серии после фильтрации, сохраняя порядок сотрудников и границы отделов.
func (g Group) Runs() []PhoneRun {
	if len(g.Employees) == 0 {
		return []PhoneRun{{Phones: g.Phones, Count: 1}}
	}
	var runs []PhoneRun
	for _, e := range g.Employees {
		phones := g.EmployeePhones(e)
		if n := len(runs); n > 0 && sameNumbers(runs[n-1].Phones, phones) {
			runs[n-1].Count++
		} else {
			runs = append(runs, PhoneRun{Phones: phones, Count: 1})
		}
	}
	return runs
}
