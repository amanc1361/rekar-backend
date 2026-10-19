package mail

import (
	"bufio"
	"context"
	"encoding/base64"
	"net"
	"strings"
	"testing"
)

// سرور SMTP جعلی حداقلی (بدون TLS و احراز هویت) برای آزمون گفت‌وگو و پیام
func fakeSMTP(t *testing.T) (port int, got chan string) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	got = make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		w := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
		w("220 fake")
		var data strings.Builder
		inData := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if inData {
				if line == ".\r\n" {
					inData = false
					w("250 ok")
					got <- data.String()
					continue
				}
				data.WriteString(line)
				continue
			}
			switch cmd := strings.ToUpper(strings.TrimSpace(line)); {
			case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
				w("250 fake")
			case cmd == "DATA":
				inData = true
				w("354 go")
			case cmd == "QUIT":
				w("221 bye")
				return
			default:
				w("250 ok")
			}
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, got
}

func TestSendMessage(t *testing.T) {
	port, got := fakeSMTP(t)
	allowedPorts[port] = true
	defer delete(allowedPorts, port)
	c := Config{Host: "localhost", Port: port, Security: SecurityNone, FromEmail: "info@example.com", FromName: "شرکت آرمان", AllowPrivate: true}
	if err := Send(context.Background(), c, "customer@example.com", "گردش حساب", "مانده‌ی حساب شما"); err != nil {
		t.Fatal(err)
	}
	msg := <-got
	parts := strings.SplitN(msg, "\r\n\r\n", 2)
	body, _ := base64.StdEncoding.DecodeString(strings.ReplaceAll(strings.TrimSpace(parts[1]), "\r\n", ""))
	if !strings.Contains(parts[0], "To: customer@example.com") || !strings.Contains(parts[0], "=?UTF-8?b?") || string(body) != "مانده‌ی حساب شما" {
		t.Errorf("پیام: %q / %q", parts[0], body)
	}
}

func TestGuards(t *testing.T) {
	base := Config{Host: "localhost", Port: 587, Security: SecurityStartTLS, FromEmail: "a@example.com"}
	cases := map[string]func(c *Config) (string, string){
		"نشانی داخلی (SSRF)": func(c *Config) (string, string) { return "b@example.com", "x" },
		"پورت غیرمجاز":       func(c *Config) (string, string) { c.Port = 6379; return "b@example.com", "x" },
		"رمز بدون رمزنگاری": func(c *Config) (string, string) {
			c.Security, c.Username, c.Password = SecurityNone, "u", "p"
			return "b@example.com", "x"
		},
		"تزریق سرآیند در موضوع": func(c *Config) (string, string) {
			c.AllowPrivate = true
			return "b@example.com", "x\r\nBcc: evil@example.com"
		},
		"تزریق در گیرنده": func(c *Config) (string, string) { c.AllowPrivate = true; return "b@example.com\r\nBcc: e@x.com", "x" },
	}
	for name, mut := range cases {
		c := base
		to, subj := mut(&c)
		if err := Send(context.Background(), c, to, subj, "body"); err == nil {
			t.Errorf("%s باید رد شود", name)
		}
	}
}
