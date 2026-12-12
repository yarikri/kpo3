package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"html/template"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"

	"vyshbuild/internal/api"
)

var store = api.Env("STORE_URL", "http://localhost:8081")
var analyze = api.Env("ANALYZE_URL", "http://localhost:8082")

//go:embed report.html
var page string
var view = template.Must(template.New("report").Parse(page))

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /submissions", submit)
	mux.HandleFunc("GET /reports/{id}", getReport)
	mux.HandleFunc("GET /reports/{id}/view", getReport)
	mux.HandleFunc("GET /assignments/{assignment}/reports", getSummary)
	log.Fatal(api.Serve(":8080", mux))
}

func submit(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, api.MaxZip+(64<<10))
	if err := r.ParseMultipartForm(api.MaxZip); err != nil {
		api.Error(w, 400, "Ожидается multipart/form-data с ZIP до 10 МиБ")
		return
	}
	student := strings.TrimSpace(r.PostForm.Get("student"))
	assignment := strings.TrimSpace(r.PostForm.Get("assignment"))
	file, header, err := r.FormFile("file")
	if err != nil {
		api.Error(w, 400, "Приложите файл в поле file")
		return
	}
	defer file.Close()
	if student == "" || assignment == "" || len(student) > 256 || len(assignment) > 128 || strings.Contains(assignment, "/") || assignment == "." || assignment == ".." {
		api.Error(w, 400, "Проверьте поля student и assignment")
		return
	}
	if header.Size > api.MaxZip {
		api.Error(w, 413, "Архив больше 10 МиБ")
		return
	}
	query := url.Values{"student": {student}, "assignment": {assignment}}
	var sub api.Submission
	if !call(w, r, "Store", "POST", store+"/files?"+query.Encode(), file, &sub, "") {
		return
	}
	payload, err := json.Marshal(sub)
	if err != nil {
		api.Error(w, 500, "Ошибка подготовки анализа")
		return
	}
	var report api.Report
	if call(w, r, "Analyze", "POST", analyze+"/reports", bytes.NewReader(payload), &report, sub.ID) {
		api.JSON(w, 201, report)
	}
}

func call(w http.ResponseWriter, r *http.Request, service, method, address string, body io.Reader, dest any, id string) bool {
	req, err := http.NewRequestWithContext(r.Context(), method, address, body)
	if err != nil {
		api.Error(w, 500, "Неверный адрес "+service)
		return false
	}
	if body != nil && service == "Analyze" {
		req.Header.Set("Content-Type", "application/json")
	}
	code, err := api.Fetch(req, dest)
	if err == nil {
		return true
	}
	if code == 404 {
		api.Error(w, 404, "Отчёт не найден")
		return false
	}
	message := service + " недоступен или не смог выполнить запрос"
	if id != "" {
		message += ". Файл сохранён, ID сдачи: " + id
	}
	api.Error(w, 503, message)
	return false
}

func getReport(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !api.ValidID.MatchString(id) {
		api.Error(w, 400, "Неверный ID")
		return
	}
	var report api.Report
	if !call(w, r, "Analyze", "GET", analyze+"/reports/"+id, nil, &report, "") {
		return
	}
	if strings.HasSuffix(r.URL.Path, "/view") {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := view.Execute(w, report); err != nil {
			log.Print(err)
		}
		return
	}
	api.JSON(w, 200, report)
}

func getSummary(w http.ResponseWriter, r *http.Request) {
	var summary api.Summary
	address := analyze + "/assignments/" + url.PathEscape(r.PathValue("assignment")) + "/reports"
	if call(w, r, "Analyze", "GET", address, nil, &summary, "") {
		api.JSON(w, 200, summary)
	}
}
