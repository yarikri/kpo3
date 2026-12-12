package main

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"vyshbuild/internal/api"
)

var root = api.Env("DATA_DIR", "store-data")

func main() {
	if err := os.MkdirAll(root, 0700); err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /files", save)
	mux.HandleFunc("GET /files/{id}", download)
	log.Fatal(api.Serve(":8081", mux))
}

func save(w http.ResponseWriter, r *http.Request) {
	var key [16]byte
	rand.Read(key[:])
	sub := api.Submission{ID: hex.EncodeToString(key[:]), Student: r.URL.Query().Get("student"), Assignment: r.URL.Query().Get("assignment"), Submitted: time.Now().UTC()}
	if sub.Student == "" || sub.Assignment == "" {
		api.Error(w, 400, "Нужны студент и задание")
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, api.MaxZip))
	if err != nil {
		api.Error(w, 413, "Ошибка чтения файла или превышен лимит 10 МиБ")
		return
	}
	dir, err := os.MkdirTemp(root, "upload-")
	if err != nil {
		api.Error(w, 500, "Не удалось создать каталог")
		return
	}
	defer os.RemoveAll(dir)
	if err = os.WriteFile(filepath.Join(dir, "source.zip"), data, 0600); err == nil {
		err = api.SaveJSON(filepath.Join(dir, "submission.json"), sub)
	}
	if err == nil {
		err = os.Rename(dir, filepath.Join(root, sub.ID))
	}
	if err != nil {
		api.Error(w, 500, "Ошибка сохранения сдачи")
		return
	}
	api.JSON(w, 201, sub)
}

func download(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !api.ValidID.MatchString(id) {
		api.Error(w, 400, "Неверный ID")
		return
	}
	file, err := os.Open(filepath.Join(root, id, "source.zip"))
	if err != nil {
		api.FileError(w, err)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", "attachment; filename="+id+".zip")
	io.Copy(w, file)
}
