package main

import (
	"bufio"
	"fmt"
	"net"
	"strings"
)

func wrapText(content string, width int) []string {
	var lines []string

	content = strings.ReplaceAll(content, "\r\n", "\n")

	for _, paragraph := range strings.Split(content, "\n") {
		words := strings.Fields(paragraph)
		var line string

		for _, word := range words {
			if len(line) == 0 {
				line = word
			} else if len(line)+1+len(word) > width {
				lines = append(lines, line)
				line = word
			} else {
				line += " "
				line += word
			}
		}
		lines = append(lines, line)
	}
	return lines
}

func pager(conn net.Conn, scanner *bufio.Scanner, content string) {
	lines := wrapText(content, 79)
	page := 0
	pageSize := 20
	for {
		start := page * pageSize
		end := start + pageSize
		if end > len(lines) {
			end = len(lines)
		}
		fmt.Fprint(conn, "\033[2J\033[H")

		for _, line := range lines[start:end] {
			fmt.Fprintf(conn, "%s\r\n", line)
		}
		fmt.Fprintf(conn, "\r\n")
		fmt.Fprintf(conn, "[ENTER] NEXT | [B] BACK | [Q] QUIT\r\n")
		fmt.Fprintf(conn, "> ")

		if !scanner.Scan() {
			return
		}

		if scanner.Text() == "" {
			if end < len(lines) {
				page++
			}
		} else if scanner.Text() == "B" || scanner.Text() == "b" {
			if page > 0 {
				page--
			}
		} else if scanner.Text() == "Q" || scanner.Text() == "q" {
			return
		}
	}
}
