package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" { port = "8787" }
	log.Printf("aveu Go Hi-Res addon listening on :%s",port)
	log.Fatal(http.ListenAndServe(":"+port,newAPIHandler()))
}
