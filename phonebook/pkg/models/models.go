package models

import "strings"

type Employee struct {
	ID            int    `json:"id"`
	Fio           string `json:"fio"`
	Unit          string `json:"unit"`
	JobTitle      string `json:"job_title"`
	Email         string `json:"email"`
	Cabinet       string `json:"cabinet"`
	ExternalPhone string `json:"external_phone"`
	ShortNum      string `json:"short_num"`
	UnitGen       string `json:"unit_general"`
	SerialNum     int    `json:"serialnum"`
	Parent        string `json:"parent"`
	Version       string `json:"version,omitempty"`
}

type Unit struct {
	ID        int    `json:"id"`
	Label     string `json:"label"`
	SerialNum int    `json:"serialnum"`
	Visible   int    `json:"visible"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
	Version   string `json:"version,omitempty"`
}

type Group struct {
	PhoneRuns []PhoneRun      `json:"phone_runs"`
	Phones    []ExternalPhone `json:"phones"`
	Unit      Unit            `json:"unit"`
	Employees []Employee      `json:"employees"`
}

func Key(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
