package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"time"
)

const MaxZip = 10 << 20

var ValidID = regexp.MustCompile("^[a-f0-9]{32}$")

type Submission struct {
	ID         string    `json:"id"`
	Student    string    `json:"student"`
	Assignment string    `json:"assignment"`
	Submitted  time.Time `json:"submitted_at"`
}

type Report struct {
	Submission
	Success bool   `json:"success"`
	Status  string `json:"status"`
	Details string `json:"details"`
}

type Summary struct {
	Assignment string   `json:"assignment"`
	Total      int      `json:"total"`
	Passed     int      `json:"passed"`
	Reports    []Report `json:"reports"`
}

func JSON(w http.ResponseWriter, code int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(data)
}

func Error(w http.ResponseWriter, code int, message string) {
	JSON(w, code, map[string]string{"error": message})
}

func Env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func Serve(addr string, handler http.Handler) error {
	server := http.Server{Addr: addr, Handler: handler, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second}
	return server.ListenAndServe()
}

var client = http.Client{Timeout: 10 * time.Second}

func Fetch(req *http.Request, dest any) (int, error) {
	res, err := client.Do(req)
	if err != nil {
		return 503, err
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 {
		return res.StatusCode, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	if writer, ok := dest.(io.Writer); ok {
		_, err = io.Copy(writer, io.LimitReader(res.Body, MaxZip+1))
	} else {
		err = json.NewDecoder(res.Body).Decode(dest)
	}
	if err != nil {
		return 502, err
	}
	return res.StatusCode, nil
}

func ReadJSON(path string, dest any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dest)
}

func SaveJSON(path string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

func FileError(w http.ResponseWriter, err error) {
	if errors.Is(err, os.ErrNotExist) {
		Error(w, 404, "Запись не найдена")
		return
	}
	Error(w, 500, "Ошибка чтения данных")
}
