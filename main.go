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
	"time"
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
	Title    string
	Match    string
	Exclude  []string
	Limiter int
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
	enablepass := false
	scanner := bufio.NewScanner(conn)
	fmt.Fprintf(conn, "IRIS/1.0 (tty%02d) \r\n", tty)
	username := "user"
	if enablepass {
		fmt.Fprintf(conn, "username: ")
		if !scanner.Scan() {
			return
		}
		username = scanner.Text()

		fmt.Fprintf(conn, "password for %s: ", username)
		if !scanner.Scan() {
			return
		}
		password := scanner.Text()

		if username != "operator" || password != "pdp11" {
			fmt.Fprint(conn, "\r\nlogin incorrect.\r\n")
			return
		}
	}
	params := SearchParams{Match: "all", Limiter: -1}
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
			fmt.Fprintf(conn, "surpriseme\r\n")
		} else if scanner.Text() == "version" {
			fmt.Fprintf(conn, "Information Retrieval and Indexing System v1.0.0 \r\n")
		} else if scanner.Text() == "whoami" {
			if enablepass {
				fmt.Fprintf(conn, "%s \r\n", username)
			} else {
				fmt.Fprintf(conn, "user \r\n")
			}
		} else if scanner.Text() == "clear" {
			fmt.Fprint(conn, "\033[2J\033[H")
		} else if scanner.Text() == "exit" {
			fmt.Fprint(conn, "session terminated")
			return
		} else if scanner.Text() == "show" {
			fmt.Fprintf(conn, "keywords = %s\r\n",
				strings.Join(params.Keywords, ", "))
			fmt.Fprintf(conn, "exclusions = %s\r\n",
				strings.Join(params.Exclude, ", "))
			fmt.Fprintf(conn, "datefrom = %s\r\n", params.DateFrom)
			fmt.Fprintf(conn, "dateto = %s\r\n", params.DateTo)
			fmt.Fprintf(conn, "author = %s\r\n", params.Author)
			fmt.Fprintf(conn, "title = %s\r\n", params.Title)
			fmt.Fprintf(conn, "category = <category>\r\n")
			fmt.Fprintf(conn, "limit = %d\r\n", params.Limiter)
			fmt.Fprintf(conn, "sort = <date>\r\n")
			fmt.Fprintf(conn, "order = <asc, desc>\r\n")
			fmt.Fprintf(conn, "match = %s\r\n", params.Match)
		} else if scanner.Text() == "go" {
			fmt.Fprintf(conn, "retreiving records \r\n")
			results = nil
			queryAndOrOr := " AND "
			if params.Match == "any" {
				queryAndOrOr = " OR "
			}
			query := strings.Join(params.Keywords, queryAndOrOr)
			excludeQuery := strings.Join(params.Exclude, " OR ")
			authorQuery := "%" + params.Author + "%"
			titleQuery := "%" + params.Title + "%"

			var rows *sql.Rows
			var err error

			if strings.TrimSpace(query) != "" && strings.TrimSpace(excludeQuery) != "" {
				query = "(" + query + ")"
				query += " NOT "
				excludeQuery = "(" + excludeQuery + ")"
				query += excludeQuery
			}

			if strings.TrimSpace(query) == "" && strings.TrimSpace(excludeQuery) != "" {
				rows, err = db.Query(
					"SELECT rowid, title FROM records WHERE rowid NOT IN (SELECT rowid FROM records WHERE records MATCH ?) AND author LIKE ? AND title LIKE ? AND (? = '' OR date >= ?) AND (? = '' OR date <= ?) ORDER BY title LIMIT ?",
					excludeQuery, authorQuery, titleQuery, params.DateFrom, params.DateFrom, params.DateTo, params.DateTo, params.Limiter,
				)
			} else if strings.TrimSpace(query) == "" {
				rows, err = db.Query(
					"SELECT rowid, title FROM records WHERE author LIKE ? AND title LIKE ? AND (? = '' OR date >= ?) AND (? = '' OR date <= ?) ORDER BY title LIMIT ?",
					authorQuery, titleQuery, params.DateFrom, params.DateFrom, params.DateTo, params.DateTo, params.Limiter,
				)
			} else {
				rows, err = db.Query(
					"SELECT rowid, title FROM records WHERE records MATCH ? AND author LIKE ? AND title LIKE ? AND (? = '' OR date >= ?) AND (? = '' OR date <= ?) ORDER BY rank LIMIT ?",
					query, authorQuery, titleQuery, params.DateFrom, params.DateFrom, params.DateTo, params.DateTo, params.Limiter,
				)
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
		} else if found && strings.TrimSpace(name) == "exclude" {
			params.Exclude = nil
			parts := strings.Split(value, ",")
			for _, part := range parts {
				word := strings.TrimSpace(part)
				word = strings.Trim(word, "\"")
				if word != "" {
					params.Exclude = append(params.Exclude, word)
				}
			}
		} else if found && strings.TrimSpace(name) == "author" {
			AuthorName := strings.TrimSpace(value)
			AuthorName = strings.Trim(AuthorName, "\"")
			params.Author = AuthorName
		} else if found && strings.TrimSpace(name) == "title" {
			TitleName := strings.TrimSpace(value)
			TitleName = strings.Trim(TitleName, "\"")
			params.Title = TitleName
		} else if found && strings.TrimSpace(name) == "match" {
			MatchType := strings.TrimSpace(value)
			MatchType = strings.Trim(MatchType, "\"")
			MatchType = strings.ToLower(MatchType)
			if MatchType == "all" || MatchType == "any" {
				params.Match = MatchType
			} else {
				fmt.Fprintf(conn, "invalid match type\r\n")
			}
		} else if found && strings.TrimSpace(name) == "datefrom" {
			Date := strings.TrimSpace(value)
			Date = strings.Trim(Date, "\"")
			const layout = "2006-01-02"
			_, err := time.Parse(layout, Date)
			if err != nil {
				if Date == "" {
					params.DateFrom = Date
				} else {
					fmt.Fprintf(conn, "not a valid date \r\n")
					fmt.Fprintf(conn, "$ ")
					continue
				}
			}
			params.DateFrom = Date
		} else if found && strings.TrimSpace(name) == "dateto" {
			Date := strings.TrimSpace(value)
			Date = strings.Trim(Date, "\"")
			const layout = "2006-01-02"
			_, err := time.Parse(layout, Date)
			if err != nil {
				if Date == "" {
					params.DateTo = Date
				} else {
					fmt.Fprintf(conn, "not a valid date \r\n")
					fmt.Fprintf(conn, "$ ")
					continue
				}
			}
			params.DateTo = Date
		} else if found && strings.TrimSpace(name) == "limit" {
			Limit := strings.TrimSpace(value)
			Limit = strings.Trim(Limit, "\"")
			LimitInt, err := strconv.Atoi(Limit)
			if err != nil {
				fmt.Fprintf(conn, "not a valid number")
				continue
			}
			if LimitInt == 0 {
				LimitInt = -1
			}
			params.Limiter = LimitInt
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
		} else if scanner.Text() == "surpriseme" {
			var title, author, content string
			err := db.QueryRow(
				"SELECT title, author, content FROM records ORDER BY RANDOM() LIMIT 1",
			).Scan(&title, &author, &content)
			if err != nil {
				fmt.Fprintf(conn, "nuke searching failed: %s\r\n", err)
				fmt.Fprint(conn, "$ ")
				continue
			}
			content = title + "\nAuthor: " + author + "\n\n" + content
			pager(conn, scanner, content)
		} else {
			fmt.Fprintf(conn, "invalid\r\n")
		}
		fmt.Fprintf(conn, "$ ")
	}
	if err := scanner.Err(); err != nil {
		log.Println("Read:", err)
	}
}
