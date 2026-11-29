// Command fakerun writes a synthetic KovaaK's stats file for testing, never into a real KovaaK's folder.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	dir := flag.String("dir", "", "folder to write into")
	scenario := flag.String("scenario", "", "scenario name")
	score := flag.Float64("score", 1000, "score")
	at := flag.String("at", "", "end time as 2006.01.02-15.04.05, local; default now")
	flag.Parse()
	if *dir == "" || *scenario == "" {
		flag.Usage()
		os.Exit(2)
	}
	abs, err := filepath.Abs(*dir)
	if err != nil {
		log.Fatal(err)
	}
	if strings.Contains(strings.ToLower(abs), "fpsaimtrainer") {
		log.Fatal("refusing to write fake runs into a KovaaK's folder")
	}
	stamp := *at
	if stamp == "" {
		stamp = time.Now().Format("2006.01.02-15.04.05")
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		log.Fatal(err)
	}
	path := filepath.Join(abs, fmt.Sprintf("%s - Challenge - %s Stats.csv", *scenario, stamp))
	body := fmt.Sprintf("Kill #,Timestamp,Bot\r\n\r\nKills:,0\r\nScore:,%v\r\nScenario:,%s\r\nHash:,fake\r\n", *score, *scenario)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Println(path)
}
