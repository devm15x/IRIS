package main

import "fmt"
import (
	"bufio"
	"database/sql"
	"log"
	_ "modernc.org/sqlite"
	"net"
	"strconv"
	"strings"
)

type SearchResult struct {
	ID    int64
	Title string
}

type SearchParams struct {
	Keywords []string
	DateFrom string
	DateTo   string
	Author   string
}

func main() {
	fmt.Println("Information Retrieval and Indexing System v1.0.0")
	db, err := sql.Open("sqlite", "file:database.db?mode=ro")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatal(err)
	}

	log.Println("database connected")
	ln, err := net.Listen("tcp", ":9000")
	if err != nil {
		log.Fatal(err)
	}
	defer ln.Close()

	log.Println("listening on", ln.Addr())
	tty := 0
	for {
		conn, err := ln.Accept()

		if err != nil {
			log.Fatal(err)
		}
		log.Println("client connected from", conn.RemoteAddr())
		tty++
		go handleConn(conn, db, tty)
	}
}
func handleConn(conn net.Conn, db *sql.DB, tty int) {
	defer conn.Close()

	scanner := bufio.NewScanner(conn)
	fmt.Fprintf(conn, "IRIS/1.0 (tty%02d) \r\n", tty)
	fmt.Fprintf(conn, "username: ")
	if !scanner.Scan() {
		return
	}
	username := scanner.Text()

	fmt.Fprintf(conn, "password for %s: ", username)
	if !scanner.Scan() {
		return
	}
	password := scanner.Text()

	if username != "operator" || password != "pdp11" {
		fmt.Fprint(conn, "\r\nlogin incorrect.\r\n")
		return
	}
	params := SearchParams{}
	var results []SearchResult

	fmt.Fprintf(conn, "welcome \r\n")
	fmt.Fprintf(conn, "$ ")
	for scanner.Scan() {
		name, value, found := strings.Cut(scanner.Text(), "=")
		number, numErr := strconv.Atoi(strings.TrimSpace(scanner.Text()))
		if scanner.Text() == "help" {
			fmt.Fprintf(conn, "IRIS command listing: \r\n")
			fmt.Fprintf(conn, "version\r\n")
			fmt.Fprintf(conn, "whoami\r\n")
			fmt.Fprintf(conn, "clear\r\n")
			fmt.Fprintf(conn, "exit\r\n")
			fmt.Fprintf(conn, "show\r\n")
			fmt.Fprintf(conn, "go\r\n")
		} else if scanner.Text() == "version" {
			fmt.Fprintf(conn, "Information Retrieval and Indexing System v1.0.0 \r\n")
		} else if scanner.Text() == "whoami" {
			fmt.Fprintf(conn, "%s \r\n", username)
		} else if scanner.Text() == "clear" {
			fmt.Fprint(conn, "\033[2J\033[H")
		} else if scanner.Text() == "exit" {
			fmt.Fprint(conn, "session terminated")
			return
		} else if scanner.Text() == "show" {
			fmt.Fprintf(conn, "keywords = %s\r\n",
				strings.Join(params.Keywords, ", "))
			fmt.Fprintf(conn, "exclude = <exclusions>\r\n")
			fmt.Fprintf(conn, "datefrom = <date from>\r\n")
			fmt.Fprintf(conn, "dateto = <date to>\r\n")
			fmt.Fprintf(conn, "author = %s\r\n", params.Author)
			fmt.Fprintf(conn, "title = <title>\r\n")
			fmt.Fprintf(conn, "category = <category>\r\n")
			fmt.Fprintf(conn, "limit = <limit>\r\n")
			fmt.Fprintf(conn, "sort = <date>\r\n")
			fmt.Fprintf(conn, "order = <asc, desc>\r\n")
			fmt.Fprintf(conn, "match = <all, any>\r\n")
		} else if scanner.Text() == "go" {
			fmt.Fprintf(conn, "retreiving records \r\n")
			results = nil
			query := strings.Join(params.Keywords, " AND ")
			authorQuery := "%" + params.Author + "%"

			var rows *sql.Rows
			var err error

			if strings.TrimSpace(query) == "" {
				rows, err = db.Query("SELECT rowid, title FROM records WHERE author LIKE ? ORDER BY title", authorQuery)
			} else {
				rows, err = db.Query("SELECT rowid, title FROM records WHERE records MATCH ? AND author LIKE ? ORDER BY rank", query, authorQuery)
			}
			if err != nil {
				fmt.Fprintf(conn, "Search failed: %s\r\n", err)
				fmt.Fprint(conn, "$ ")
				continue
			}
			for rows.Next() {
				var id int64
				var title string

				err := rows.Scan(&id, &title)
				if err != nil {
					log.Println(err)
					break
				}
				results = append(results, SearchResult{
					ID:    id,
					Title: title,
				})
				fmt.Fprintf(conn, "%d: %s\r\n", len(results), title)
			}

			if err := rows.Err(); err != nil {
				log.Println(err)
			}

			rows.Close()
		} else if found && strings.TrimSpace(name) == "keywords" {
			params.Keywords = nil
			parts := strings.Split(value, ",")
			for _, part := range parts {
				word := strings.TrimSpace(part)
				word = strings.Trim(word, "\"")
				params.Keywords = append(params.Keywords, word)
			}
		} else if found && strings.TrimSpace(name) == "author" {
			AuthorName := strings.TrimSpace(value)
			AuthorName = strings.Trim(AuthorName, "\"")
			params.Author = AuthorName
		} else if numErr == nil {
			if number >= 1 && number <= len(results) {
				id := results[number-1].ID
				var content string

				err := db.QueryRow(
					"SELECT content FROM records WHERE rowid = ?", id,
				).Scan(&content)

				if err != nil {
					fmt.Fprintf(conn, "retrieval failed: %s\r\n", err)
				} else {
					content = strings.ReplaceAll(content, "\r\n", "\n")
					content = strings.ReplaceAll(content, "\n", "\r\n")
					pager(conn, scanner, content)
					fmt.Fprint(conn, "\033[2J\033[H")
					for i, result := range results {
						fmt.Fprintf(conn, "%d: %s\r\n", i+1, result.Title)
					}
				}
			} else {
				fmt.Fprint(conn, "invalid record number\r\n")
			}
		} else {
			fmt.Fprintf(conn, "invalid\r\n")
		}
		fmt.Fprintf(conn, "$ ")
	}
	if err := scanner.Err(); err != nil {
		log.Println("Read:", err)
	}
}
