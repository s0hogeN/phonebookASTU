package main

import (
	"bytes"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
	"phonebook.astu.ru/pkg/models"
)

func workbook(groups []models.Group) (*bytes.Buffer, error) {
	const sheet = "Справочник"
	f := excelize.NewFile()
	defer f.Close()
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, err
	}
	department, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 14, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"0C2B59"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
	})
	if err != nil {
		return nil, err
	}
	heading, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Color: []string{"C9DEF9"}, Pattern: 1},
	})
	if err != nil {
		return nil, err
	}
	for i, width := range []float64{50, 30, 25, 46, 34, 17} {
		col := string(rune('A' + i))
		if err := f.SetColWidth(sheet, col, col, width); err != nil {
			return nil, err
		}
	}
	if err := f.SetSheetRow(sheet, "A1", &[]string{"Должность", "Номер телефона", "Добавочный номер", "ФИО", "Email", "Кабинет"}); err != nil {
		return nil, err
	}
	if err := f.SetCellStyle(sheet, "A1", "F1", heading); err != nil {
		return nil, err
	}
	phoneStyle, err := f.NewStyle(&excelize.Style{
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Font:      &excelize.Font{Color: "0F3670", Bold: true},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"F1F6FC"}, Pattern: 1},
	})
	if err != nil {
		return nil, err
	}
	row := 2
	for _, g := range groups {
		line := strconv.Itoa(row)
		if err := f.MergeCell(sheet, "A"+line, "F"+line); err != nil {
			return nil, err
		}
		parts := []string{g.Unit.Label}
		if g.Unit.Email != "" {
			parts = append(parts, g.Unit.Email)
		}
		if err := f.SetCellStr(sheet, "A"+line, strings.Join(parts, " — ")); err != nil {
			return nil, err
		}
		if err := f.SetCellStyle(sheet, "A"+line, "F"+line, department); err != nil {
			return nil, err
		}
		if err := f.SetRowHeight(sheet, row, 34); err != nil {
			return nil, err
		}
		row++
		start := row
		for _, e := range g.Employees {
			if err := f.SetSheetRow(sheet, "A"+strconv.Itoa(row), &[]string{e.JobTitle, "", e.ShortNum, e.Fio, e.Email, e.Cabinet}); err != nil {
				return nil, err
			}
			row++
		}
		// Оставляем телефон доступным даже для отдела без персональных записей.
		if row == start {
			row++
		}
		writeMerged := func(col, value string, from, to int) error {
			first, last := col+strconv.Itoa(from), col+strconv.Itoa(to)
			if first != last {
				if err := f.MergeCell(sheet, first, last); err != nil {
					return err
				}
			}
			if err := f.SetCellStr(sheet, first, value); err != nil {
				return err
			}
			return f.SetCellStyle(sheet, first, last, phoneStyle)
		}
		if err := f.SetCellStyle(sheet, "C"+strconv.Itoa(start), "C"+strconv.Itoa(row-1), phoneStyle); err != nil {
			return nil, err
		}
		for _, run := range g.PhoneRuns {
			var numbers []string
			for _, phone := range run.Phones {
				numbers = append(numbers, phone.Label)
			}
			if len(numbers) == 0 {
				numbers = []string{"—"}
			}
			end := start + run.Count
			if err := writeMerged("B", strings.Join(numbers, "\n"), start, end-1); err != nil {
				return nil, err
			}
			height := max(21, 20*float64(len(numbers))/float64(run.Count))
			for i := start; i < end; i++ {
				if err := f.SetRowHeight(sheet, i, height); err != nil {
					return nil, err
				}
			}
			start = end
		}
		row++
	}
	return f.WriteToBuffer()
}

func (app *application) excelDownload(w http.ResponseWriter, r *http.Request) {
	units, staff, err := app.store.Snapshot(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	file, err := workbook(group(units, staff, "", nil))
	if err != nil {
		log.Printf("Ошибка выгрузки: %T", err)
		http.Error(w, "Не удалось создать файл", 500)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=Phonebook.xlsx")
	if _, err := file.WriteTo(w); err != nil {
		log.Printf("Выгрузка прервана: %T", err)
	}
}
