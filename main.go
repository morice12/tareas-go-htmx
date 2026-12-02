package main

import (
	"database/sql"
	"embed" // 1. Importar embed
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"strconv"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"
)

// 2. Empaquetar index.html y toda la carpeta static dentro del binario
//
//go:embed index.html static/*
var archivosEmbed embed.FS

type Tarea struct {
	ID    int
	Texto string
}

var (
	db *sql.DB
	// 3. Cambiar ParseFiles por ParseFS usando la variable embebida
	tmpl = template.Must(template.ParseFS(archivosEmbed, "index.html"))
)

func initDB() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("Falta la variable de entorno DATABASE_URL")
	}

	var err error
	db, err = sql.Open("pgx", dsn)
	if err != nil {
		log.Fatal("Error al configurar la base de datos:", err)
	}

	if err = db.Ping(); err != nil {
		log.Fatal("No se pudo conectar a Supabase:", err)
	}

	query := `
	CREATE TABLE IF NOT EXISTS tareas (
		id SERIAL PRIMARY KEY,
		texto TEXT NOT NULL
	);`
	if _, err = db.Exec(query); err != nil {
		log.Fatal("Error al crear la tabla:", err)
	}
	fmt.Println("Conectado exitosamente a Supabase!")
}

func indexHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	rows, err := db.Query("SELECT id, texto FROM tareas ORDER BY id ASC")
	if err != nil {
		http.Error(w, "Error al consultar tareas", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var datos []Tarea
	for rows.Next() {
		var t Tarea
		if err := rows.Scan(&t.ID, &t.Texto); err != nil {
			http.Error(w, "Error al leer datos", http.StatusInternalServerError)
			return
		}
		datos = append(datos, t)
	}

	tmpl.Execute(w, datos)
}

func agregarHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Método no permitido", http.StatusMethodNotAllowed)
		return
	}

	texto := r.FormValue("tarea")
	if texto == "" {
		http.Error(w, "La tarea no puede estar vacía", http.StatusBadRequest)
		return
	}

	var nueva Tarea
	nueva.Texto = texto
	err := db.QueryRow("INSERT INTO tareas (texto) VALUES ($1) RETURNING id", texto).Scan(&nueva.ID)
	if err != nil {
		http.Error(w, "Error al guardar la tarea", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.ExecuteTemplate(w, "tarea-item", nueva); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func eliminarHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "Método no permitido", http.StatusMethodNotAllowed)
		return
	}

	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil {
		http.Error(w, "ID inválido", http.StatusBadRequest)
		return
	}

	if _, err := db.Exec("DELETE FROM tareas WHERE id = $1", id); err != nil {
		http.Error(w, "Error al eliminar la tarea", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func main() {
	_ = godotenv.Load()

	initDB()
	defer db.Close()

	// 4. Servir los archivos estáticos desde el sistema embebido (sin StripPrefix)
	http.Handle("/static/", http.FileServer(http.FS(archivosEmbed)))

	http.HandleFunc("/", indexHandler)
	http.HandleFunc("/agregar", agregarHandler)
	http.HandleFunc("/eliminar", eliminarHandler)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	fmt.Println("Servidor corriendo en el puerto:" + port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}
