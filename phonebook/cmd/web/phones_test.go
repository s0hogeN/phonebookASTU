package main

import (
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
	"phonebook.astu.ru/pkg/models"
)

func TestDepartmentNumbers(t *testing.T) {
	units := []models.Unit{
		{ID: 1, Label: "Деканат", Phone: "+7 (8512) 12-34-56; 12-34-57; 12-34-58; доб. 012", Visible: 1},
		{ID: 2, Label: "Отдел", Phone: "", Visible: 1},
		{ID: 3, Label: "Приёмная", Phone: "8 (8512) 10-00-01, 10-00-02", Visible: 1},
	}
	staff := []models.Employee{
		{Unit: "Деканат", ShortNum: "001", Fio: "Первый"},
		{Unit: "Деканат", ShortNum: "234", Fio: "Второй"},
		{Unit: "Отдел", ShortNum: "555", Fio: "Третий"},
	}
	groups := group(units, staff, "", nil)
	if len(groups[0].Phones) != 3 || groups[0].Phones[0].Dial != "+78512123456" || strings.Contains(groups[0].Unit.Phone, "012") {
		t.Fatal(groups[0])
	}
	if len(groups[1].Phones) != 0 {
		t.Fatal(groups[1])
	}
	if len(groups[2].Phones) != 2 {
		t.Fatal(groups[2])
	}
	for _, q := range []string{"78512123456", "123457"} {
		filtered := group(units, staff, q, nil)
		if len(filtered) != 1 || len(filtered[0].Employees) != 2 {
			t.Fatalf("search %s: %v", q, filtered)
		}
	}
	if got := group(units, staff, "012", nil); len(got) != 0 {
		t.Fatal(got)
	}
	if got := group(units, staff, "001", nil); len(got) != 1 || len(got[0].Employees) != 1 {
		t.Fatal(got)
	}
	if got := group(units, staff, "234", nil); len(got) != 1 || len(got[0].Employees) != 1 {
		t.Fatal(got)
	}
	buf, err := workbook(groups)
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(buf)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for cell, want := range map[string]string{
		"B3": "+7 (8512) 12-34-56\n12-34-57\n12-34-58", "C3": "001", "C4": "234", "D3": "Первый", "B1": "Номер телефона", "C1": "Добавочный номер", "F1": "Кабинет", "G1": "",
		"B7": "—", "C7": "555", "B10": "8 (8512) 10-00-01\n10-00-02",
	} {
		got, err := f.GetCellValue("Справочник", cell)
		if err != nil || got != want {
			t.Errorf("%s: got %q want %q (%v)", cell, got, want, err)
		}
	}
}

func TestLegacyDepartmentPhones(t *testing.T) {
	phones := models.DepartmentPhones("12-34-56\n12-34-57; доб. 001")
	if len(phones) != 2 || phones[1].Dial != "123457" {
		t.Fatal(phones)
	}
	for _, note := range []string{"по запросу", "8(8512)123456 8(8512)123457"} {
		if models.DialNumber(note) != "" {
			t.Errorf("unexpected dial link for %q", note)
		}
	}
}

func TestAdjacentExternalPhones(t *testing.T) {
	units := []models.Unit{{Label: "Отдел", Phone: "+7 (8512) 12-34-56; доб. 012"}, {Label: "Секция", Phone: "+7 (8512) 12-34-56"}, {Label: "Без телефона"}}
	staff := []models.Employee{
		{Unit: "Отдел", ShortNum: "001", Fio: "Первый"},
		{Unit: "Отдел", ShortNum: "002", Fio: "Второй", ExternalPhone: "+7 8512 123456"},
		{Unit: "Отдел", ShortNum: "003", Fio: "Третий", ExternalPhone: "55-44-11"},
		{Unit: "Отдел", ShortNum: "004", Fio: "Четвёртый"},
		{Unit: "Секция", ShortNum: "005"},
		{Unit: "Без телефона", ShortNum: "006"},
		{Unit: "Без телефона", ShortNum: "007"},
	}
	groups := group(units, staff, "", nil)
	runs := groups[0].PhoneRuns
	if len(runs) != 3 || runs[0].Count != 2 || runs[1].Count != 1 || runs[2].Count != 1 || runs[1].Phones[0].Dial != "554411" || runs[2].Phones[0].Dial != runs[0].Phones[0].Dial {
		t.Fatal(runs)
	}
	if len(groups[1].PhoneRuns) != 1 || len(groups[2].PhoneRuns) != 2 {
		t.Fatal(groups)
	}
	byPhone := group(units, staff, "554411", nil)
	if len(byPhone) != 1 || len(byPhone[0].Employees) != 1 || byPhone[0].Employees[0].ShortNum != "003" {
		t.Fatal(byPhone)
	}
	filtered := group(units, staff, "123456", nil)
	if len(filtered) != 2 || len(filtered[0].PhoneRuns) != 1 || filtered[0].PhoneRuns[0].Count != 3 {
		t.Fatal(filtered)
	}
	buf, err := workbook(groups)
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(buf)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	merged, err := f.GetMergeCells("Справочник")
	if err != nil {
		t.Fatal(err)
	}
	spans := map[string]string{}
	for _, m := range merged {
		if strings.HasPrefix(m.GetStartAxis(), "B") || strings.HasPrefix(m.GetStartAxis(), "C") {
			spans[m.GetStartAxis()] = m.GetEndAxis()
		}
	}
	if len(spans) != 1 || spans["B3"] != "B4" {
		t.Fatal(spans)
	}
	for cell, want := range map[string]string{"B3": "+7 (8512) 12-34-56", "B5": "55-44-11", "B6": "+7 (8512) 12-34-56", "C6": "004", "C3": "001", "C4": "002", "B12": "—", "B13": "—"} {
		if got, err := f.GetCellValue("Справочник", cell); err != nil || got != want {
			t.Errorf("%s: got %q want %q (%v)", cell, got, want, err)
		}
	}
}

func TestExternalPhoneValidation(t *testing.T) {
	for _, v := range []string{"12-34-56; доб. 012", "12-34-56 доб. 123", "12-34-56; 12-34-57; 12-34-58; 12-34-59", "доб. 001"} {
		if models.ValidDepartmentPhones(v) {
			t.Fatalf("accepted %q", v)
		}
	}
	for _, v := range []string{"", "+7 (8512) 12-34-56", "12-34-56; 12-34-57; 12-34-58"} {
		if !models.ValidDepartmentPhones(v) {
			t.Fatalf("rejected %q", v)
		}
	}
}
