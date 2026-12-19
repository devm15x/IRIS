package main

import "fmt"
import (
    "log"
    "net"
    "bufio"
    "strings"
   "database/sql"
   _ "modernc.org/sqlite"
)


type SearchParams struct {
    Keywords []string
    DateFrom string
    DateTo   string
    Author   string
}

func main() {
    fmt.Println("Information Retrieval and Indexing System v1.0.0")
    db, err := sql.Open("sqlite", "database.db")
    if err != nil {
        log.Fatal(err)
    } 
    defer db.Close()

    if err := db.Ping(); err != nil {
        log.Fatal(err)
    }  

    log.Println("Database connected")
    ln, err := net.Listen("tcp", ":9000")
    if err != nil {
        log.Fatal(err)
    }
    defer ln.Close()

    log.Println("Listening on", ln.Addr())
    tty := 0
    for {
        conn, err := ln.Accept()

        if err != nil {
            log.Fatal(err)
        }
        defer conn.Close()
        log.Println("Client connected from", conn.RemoteAddr())
        tty++
        go handleConn(conn, db, tty)
    }   
}
func handleConn(conn net.Conn, db *sql.DB, tty int) {
    defer conn.Close()

    scanner := bufio.NewScanner(conn)
    fmt.Fprintf(conn, "IRIS/1.0 (tty%02d) \n", tty)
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
            fmt.Fprint(conn, "\nlogin incorrect.\n")
                return
    }
    params := SearchParams{}

    fmt.Fprintf(conn, "welcome \n")
    fmt.Fprintf(conn, "$ ")
    for scanner.Scan() {
        name, value, found := strings.Cut(scanner.Text(), "=")
        if scanner.Text() == "help" {
            fmt.Fprintf(conn, "IRIS command listing: \n")
            fmt.Fprintf(conn, "version\n")
            fmt.Fprintf(conn, "whoami\n")
            fmt.Fprintf(conn, "clear\n")
            fmt.Fprintf(conn, "exit\n")
            fmt.Fprintf(conn, "show\n")
            fmt.Fprintf(conn, "go\n")
        } else if scanner.Text() == "version" {
            fmt.Fprintf(conn, "Information Retreival and Indexing System v1.0.0 \n")
        } else if scanner.Text() == "whoami" {
            fmt.Fprintf(conn, "%s \n", username)
        } else if scanner.Text() == "clear" {
            fmt.Fprint(conn, "\033[2J\033[H")
        } else if scanner.Text() == "exit" {
            fmt.Fprint(conn, "session terminated")
            return
        } else if scanner.Text() == "show" {
            fmt.Fprintf(conn, "keywords = %s\n",
                strings.Join(params.Keywords, ", "))
            fmt.Fprintf(conn, "exclude = <exclusions>\n")
            fmt.Fprintf(conn, "datefrom = <date from>\n")
            fmt.Fprintf(conn, "dateto = <date to>\n")
            fmt.Fprintf(conn, "author = <author>\n")
            fmt.Fprintf(conn, "title = <title>\n")
            fmt.Fprintf(conn, "category = <category>\n")
            fmt.Fprintf(conn, "limit = <limit>\n")
            fmt.Fprintf(conn, "sort = <date>\n")
            fmt.Fprintf(conn, "order = <asc, desc>\n")
            fmt.Fprintf(conn, "match = <all, any>\n")
        } else if scanner.Text() == "go" {
            fmt.Fprintf(conn, "retreiving records \n")
            query := strings.Join(params.Keywords, " AND ")
            rows, err := db.Query("SELECT rowid, title FROM records WHERE records MATCH ? ORDER BY rank", query,)
            if err != nil {
                fmt.Fprintf(conn, "Search failed: %s\n", err)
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
                fmt.Fprintf(conn, "%d: %s\n", id, title)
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
        } else {
            fmt.Fprintf(conn, "invalid\n")
        }
        fmt.Fprintf(conn, "$ ")
    }
    if err := scanner.Err(); err != nil {
        log.Println("Read:", err)
    }
}
