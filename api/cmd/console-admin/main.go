// console-admin adds a platform admin (someone who runs Trazo and uses the
// console), or sets a new password for one that exists. It runs on the
// server, with the same DATABASE_URL as the API; the password is read from
// the terminal (or a pipe), never from the command line, so it does not stay
// in the shell's history.
//
//	go run ./cmd/console-admin -name "Kevin" -email kevin@example.com
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/kev289/trazo/api/internal/console"
	"github.com/kev289/trazo/api/internal/platform/db"
)

func main() {
	name := flag.String("name", "", "the admin's name")
	email := flag.String("email", "", "the admin's email")
	flag.Parse()
	url := os.Getenv("DATABASE_URL")
	if url == "" || *email == "" || *name == "" {
		fmt.Fprintln(os.Stderr, "usage: DATABASE_URL=... console-admin -name NAME -email EMAIL (the password is read from stdin)")
		os.Exit(2)
	}
	fmt.Fprint(os.Stderr, "Password (at least 8 characters): ")
	password, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && password == "" {
		log.Fatal("no password was given")
	}
	password = strings.TrimRight(password, "\r\n")

	ctx := context.Background()
	pool, err := db.Connect(ctx, url)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	if err := console.NewService(console.NewRepo(pool), "").CreatePlatformAdmin(ctx, *name, *email, password); err != nil {
		log.Fatal(err)
	}
	fmt.Fprintln(os.Stderr, "\nDone: that email can sign in to the console at /console.")
}
