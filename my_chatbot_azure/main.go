package main

import (
    "log"
    "net/http"
)

func main() {
    fs := http.FileServer(http.Dir("./out"))
    http.Handle("/", fs)

    log.Println("Servidor escuchando en http://localhost:8081")
    err := http.ListenAndServe(":8081", nil)
    if err != nil {
        log.Fatal(err)
    }
}
