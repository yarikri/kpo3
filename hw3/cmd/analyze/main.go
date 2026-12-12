package main

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"vyshbuild/internal/api"
)

var root = api.Env("DATA_DIR", "reports")
var store = api.Env("STORE_URL", "http://localhost:8081")

func main() {
	if err := os.MkdirAll(root, 0700); err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /reports", analyze)
	mux.HandleFunc("GET /reports/{id}", report)
	mux.HandleFunc("GET /assignments/{assignment}/reports", summary)
	log.Fatal(api.Serve(":8082", mux))
}

func analyze(w http.ResponseWriter, r *http.Request) {
	var sub api.Submission
	if json.NewDecoder(r.Body).Decode(&sub) != nil || !api.ValidID.MatchString(sub.ID) {
		api.Error(w, 400, "Неверные данные сдачи")
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), "GET", store+"/files/"+sub.ID, nil)
	if err != nil {
		api.Error(w, 500, "Неверный адрес Store")
		return
	}
	var buf bytes.Buffer
	if _, err := api.Fetch(req, &buf); err != nil {
		api.Error(w, 503, "Не удалось получить архив из Store")
		return
	}
	result := api.Report{Submission: sub, Status: "FAILED"}
	result.Success, result.Details = check(buf.Bytes())
	if result.Success {
		result.Status = "PASSED"
	}
	temp, err := os.CreateTemp(root, "report-")
	if err != nil {
		api.Error(w, 500, "Нет доступа к каталогу отчётов")
		return
	}
	defer os.Remove(temp.Name())
	err = json.NewEncoder(temp).Encode(result)
	closeErr := temp.Close()
	if err != nil || closeErr != nil || os.Rename(temp.Name(), filepath.Join(root, sub.ID+".json")) != nil {
		api.Error(w, 500, "Ошибка сохранения отчёта")
		return
	}
	api.JSON(w, 201, result)
}

func report(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !api.ValidID.MatchString(id) {
		api.Error(w, 400, "Неверный ID")
		return
	}
	var result api.Report
	if err := api.ReadJSON(filepath.Join(root, id+".json"), &result); err != nil {
		api.FileError(w, err)
		return
	}
	api.JSON(w, 200, result)
}

func summary(w http.ResponseWriter, r *http.Request) {
	files, err := os.ReadDir(root)
	if err != nil {
		api.FileError(w, err)
		return
	}
	result := api.Summary{Assignment: r.PathValue("assignment"), Reports: []api.Report{}}
	for _, file := range files {
		if !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		var row api.Report
		if err := api.ReadJSON(filepath.Join(root, file.Name()), &row); err != nil {
			api.FileError(w, err)
			return
		}
		if row.Assignment != result.Assignment {
			continue
		}
		result.Reports = append(result.Reports, row)
		if row.Success {
			result.Passed++
		}
	}
	result.Total = len(result.Reports)
	slices.SortFunc(result.Reports, func(a, b api.Report) int { return b.Submitted.Compare(a.Submitted) })
	api.JSON(w, 200, result)
}
