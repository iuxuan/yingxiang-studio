package main

import (
	"log"
	"os"
	"os/exec"

	"github.com/iuxuan/yingxiang-studio/backend/internal/devconfig"
)

func main() {
	dsn, err := devconfig.DatabaseURL()
	if err != nil {
		log.Fatal(err)
	}
	command := exec.Command("goose", "-dir", "migrations", "up")
	command.Env = append(os.Environ(), "GOOSE_DRIVER=postgres", "GOOSE_DBSTRING="+dsn)
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	if err := command.Run(); err != nil {
		log.Fatal("migration failed; verify goose, local containers and configuration")
	}
}
