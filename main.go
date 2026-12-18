package main

import "fmt"
import (
    "log"
    "net"
    "bufio"
)

func main() {
    fmt.Println("Information Retrieval and Indexing System v1.0.0")
    ln, err := net.Listen("tcp", ":9000")
    if err != nil {
        log.Fatal(err)
    }
    defer ln.Close()

    log.Println("Listening on", ln.Addr())
    for {
        conn, err := ln.Accept()

        if err != nil {
            log.Fatal(err)
        }
        defer conn.Close()
    
        log.Println("Client connected from", conn.RemoteAddr())
        handleConn(conn)
    }   
}
func handleConn(conn net.Conn) {
    defer conn.Close()

    scanner := bufio.NewScanner(conn)
    fmt.Fprintf(conn, "IRIS/1.0 (tty01) \n")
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
    fmt.Fprintf(conn, "welcome \n")
    fmt.Fprintf(conn, "$ ")
    for scanner.Scan() {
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
            fmt.Fprint(conn, "logout")
            return
        } else if scanner.Text() == "show" {
            fmt.Fprintf(conn, "keywords = <keywords>\n")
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
        } else {
            fmt.Fprintf(conn, "invalid\n")
        }
        fmt.Fprintf(conn, "$ ")
    }
    if err := scanner.Err(); err != nil {
        log.Println("Read:", err)
    }
}
