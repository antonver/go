package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"my-project/internal/database"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

type apiConfig struct {
	fileserverHits atomic.Int32
	DB             *database.Queries
}

func main() {
	godotenv.Load()
	dbURL := os.Getenv("DB_URL")
	dbConn, err := sql.Open("postgres", dbURL)

	if err != nil {
		log.Fatal(err)
	}
	dbQueries := database.New(dbConn)

	// 1. Создаем новый ServeMux (маршрутизатор, который распределяет запросы)
	var apiCfg apiConfig = apiConfig{}
	apiCfg.DB = dbQueries
	mux := http.NewServeMux()

	// 2. Настраиваем файловый сервер.
	// http.Dir(".") говорит серверу искать файлы в текущей директории (корень проекта).
	// http.FileServer автоматически отдаст index.html, если обратиться к папке.
	fs := http.FileServer(http.Dir("."))

	mux.HandleFunc("POST /api/validate_chirp", handlerValidateChirp)

	// 4. Добавляем "Readiness Endpoint" (проверка готовности сервера).
	// Связываем путь /healthz с нашей функцией handlerReadiness.
	mux.HandleFunc("GET /api/healthz", handlerReadiness)

	// 5. Создаем HTTP-сервер на порту 8080 и передаем ему наш маршрутизатор (mux).
	server := &http.Server{
		Addr:    ":8080",
		Handler: mux,
	}

	mux.Handle("/app/", apiCfg.middlewareMetricsInc(http.StripPrefix("/app", fs)))
	// 6. Запускаем сервер.
	// log.Fatal остановит программу, если ListenAndServe вернет ошибку
	// (например, если порт 8080 уже занят другой программой).

	mux.HandleFunc("GET /admin/metrics", apiCfg.visitHandler)
	mux.HandleFunc("POST /admin/reset", apiCfg.resetHandler)

	log.Printf("Сервер запущен на http://localhost:8080\n")
	log.Fatal(server.ListenAndServe())

}

func (apiCfg *apiConfig) resetHandler(w http.ResponseWriter, r *http.Request) {
	apiCfg.fileserverHits.Store(0)
}

func (apiCfg *apiConfig) visitHandler(w http.ResponseWriter, r *http.Request) {
	hits := strconv.Itoa(int(apiCfg.fileserverHits.Load()))
	w.Header().Set("Content-Type", "text/html")
	w.Write(
		[]byte(fmt.Sprintf(`
		<html>
		<head></head>
		<body>%s</body>
		</html>
		`, hits)))
}

func handlerValidateChirp(w http.ResponseWriter, r *http.Request) {
	type chirpBody struct {
		Body string `json: "body"`
	}
	type validBody struct {
		ValidBody string `json ""valid_body`
	}
	body := chirpBody{}
	decoder := json.NewDecoder(r.Body)
	err := decoder.Decode(&body)
	if err != nil {
		respondWithError(w, 500, "Didnt managed to desereilise this json")
		return
	}
	if len(body.Body) > 140 {
		respondWithError(w, 400, "This chirp is too long")
	} else {
		respondWithJSON(w, 200, true)
	}
	validD := validBody{
		ValidBody: replaceWords(body.Body),
	}
	data, err := json.Marshal(validD)
	if err != nil {
		log.Printf("Error marshalling JSON: %s", err)
		w.WriteHeader(500)
		return
	}
	w.Write([]byte(data))
}

func respondWithError(w http.ResponseWriter, code int, msg string) {
	type jsonStruct struct {
		Error string `json:"error"`
	}

	respBody := jsonStruct{
		Error: msg,
	}
	jsonAnswer, err := json.Marshal(respBody)
	if err != nil {
		log.Printf("Error marshalling JSON: %s", err)
		w.WriteHeader(500)
		return
	}

	w.WriteHeader(code)
	w.Write([]byte(jsonAnswer))
}

func respondWithJSON(w http.ResponseWriter, code int, payload interface{}) {
	type jsonStruct struct {
		Valid interface{} `json:"valid"`
	}
	respBody := jsonStruct{
		Valid: payload,
	}
	resp, err := json.Marshal(respBody)
	if err != nil {
		log.Printf("Error marshalling JSON: %s", err)
		w.WriteHeader(500)
		return
	}
	w.WriteHeader(code)
	w.Write([]byte(resp))
}

// handlerReadiness - это кастомный обработчик для пути /healthz.
// Он должен иметь строго определенную сигнатуру (принимать ResponseWriter и указатель на Request).
func handlerReadiness(w http.ResponseWriter, r *http.Request) {
	// Устанавливаем заголовок Content-Type, как сказано в задании
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")

	// Отправляем HTTP статус 200 (OK)
	w.WriteHeader(http.StatusOK)

	// Пишем тело ответа. Метод Write принимает срез байтов,
	// поэтому мы конвертируем строку "OK" в []byte.
	w.Write([]byte("OK"))
}

func (cfg *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, r)
	})
}

func replaceWords(x string) string {
	x = strings.ToLower(x)
	xList := strings.Split(x, " ")
	for i, v := range xList {
		if v == "kerfuffle" || v == "sharbert" || v == "fornax" {
			xList[i] = "****"
		}
	}
	return strings.Join(xList, " ")
}
