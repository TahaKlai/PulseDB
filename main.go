package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func address(port int) string { return "127.0.0.1:" + strconv.Itoa(port) }
func reply(r *bufio.Reader, depth int) (string, error) {
	if depth > 2 {
		return "", malformed
	}
	line, e := r.ReadString('\n')
	if e != nil || len(line) < 3 {
		return "", malformed
	}
	line = line[:len(line)-2]
	switch line[0] {
	case '-':
		return "", fmt.Errorf("%s", line[1:])
	case '+', ':':
		return line[1:], nil
	}
	n, e := strconv.Atoi(line[1:])
	if e != nil || n > frame || n < -1 {
		return "", malformed
	}
	if n == -1 {
		return "(nil)", nil
	}
	if line[0] == '$' {
		b := make([]byte, n+2)
		_, e = io.ReadFull(r, b)
		return string(b[:n]), e
	}
	if line[0] != '*' || n > 128 {
		return "", malformed
	}
	out := ""
	for i := 0; i < n; i++ {
		v, e := reply(r, depth+1)
		if e != nil {
			return "", e
		}
		if i > 0 {
			out += "\n"
		}
		out += v
	}
	return out, nil
}
func main() {
	log.SetFlags(0)
	if e := run(); e != nil {
		log.Fatal(e)
	}
}
func run() error {
	if len(os.Args) < 2 {
		return fmt.Errorf("usage: pulsedb server | cli COMMAND [args] | bench")
	}
	if os.Args[1] == "bench" {
		return bench(os.Args[2:])
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ContinueOnError)
	port := fs.Int("port", 16379, "TCP port")
	web := fs.Int("web", 50922, "console port (0 disables)")
	budget := fs.Int("bytes", 64<<20, "logical byte budget")
	policy := fs.String("policy", "noeviction", "lru, lfu or noeviction")
	stream := fs.Int("snapshot-port", 0, "serve replication snapshots on loopback")
	source := fs.Int("follow", 0, "follow a loopback snapshot port (read only)")
	watch := fs.String("watch", "", "stop when local marker disappears")
	path := fs.String("aof", "", "exclusive local log path")
	sync := fs.String("fsync", "always", "always or os")
	compact := fs.Bool("compact", false, "rewrite log at startup")
	if e := fs.Parse(os.Args[2:]); e != nil {
		return e
	}
	if os.Args[1] == "cli" && fs.NArg() > 0 {
		c, e := net.DialTimeout("tcp", address(*port), time.Second)
		if e != nil {
			return e
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(5 * time.Second))
		if e = send(c, request(fs.Args()...)); e != nil {
			return e
		}
		r := bufio.NewReader(c)
		for {
			v, e := reply(r, 0)
			if e != nil {
				return e
			}
			fmt.Println(v)
			if !strings.EqualFold(fs.Arg(0), "SUBSCRIBE") {
				return nil
			}
			c.SetDeadline(time.Now().Add(time.Minute))
		}
	}
	if (*stream != 0 || *source != 0) && (*budget > maxReplica || *stream < 0 || *source < 0 || *source > 65535 || *source != 0 && (*stream != 0 || *path != "" || *source == *port || *source == *web)) {
		return fmt.Errorf("replication needs distinct ports, up to 64 MiB and no follower AOF or chaining")
	}
	if os.Args[1] != "server" || fs.NArg() != 0 || *budget < 1 || *budget > 1<<40 || (*policy != "noeviction" && *policy != "lru" && *policy != "lfu") || (*sync != "always" && *sync != "os") || *compact && *path == "" {
		return fmt.Errorf("invalid arguments, try server -h")
	}
	l, e := net.Listen("tcp4", address(*port))
	if e != nil {
		return e
	}
	defer l.Close()
	var w net.Listener
	if *web != 0 {
		w, e = net.Listen("tcp4", address(*web))
		if e != nil {
			return e
		}
		defer w.Close()
	}
	s := newStore(*budget, *policy)
	if *path != "" {
		lock, err := lockLog(*path)
		if err != nil {
			return fmt.Errorf("lock log: %w", err)
		}
		defer lock.Close()
		f, e := openLog(s, *path, *sync, *compact)
		if e != nil {
			return e
		}
		defer f.Close()
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	var marker os.FileInfo
	if *watch != "" {
		marker, e = os.Stat(*watch)
		if e != nil {
			return e
		}
	}
	demo := newStore(240, "lru")
	var replicationDone chan struct{}
	if *stream != 0 {
		link, err := net.Listen("tcp4", address(*stream))
		if err != nil {
			return err
		}
		defer link.Close()
		replicationDone = make(chan struct{})
		go func() { defer close(replicationDone); lead(ctx, link, s) }()
	}
	if *source != 0 {
		s.follower = true
		replicationDone = make(chan struct{})
		go func() { defer close(replicationDone); follow(ctx, address(*source), s) }()
	}
	var srv *http.Server
	if w != nil {
		srv = console(w.Addr().String(), s, demo)
		go func() {
			if e := srv.Serve(limited{w, make(chan struct{}, 32)}); e != nil && e != http.ErrServerClosed {
				log.Print(e)
				cancel()
			}
		}()
		log.Print("Console http://", w.Addr())
	}
	log.Print("TCP ", l.Addr())
	go func() {
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if marker != nil {
					current, err := os.Stat(*watch)
					if err != nil || !os.SameFile(marker, current) {
						cancel()
						return
					}
				}
				s.active()
				demo.active()
			}
		}
	}()
	e = tcp(ctx, l, s)
	cancel()
	if replicationDone != nil {
		<-replicationDone
	}
	if srv != nil {
		timeout, end := context.WithTimeout(context.Background(), 4*time.Second)
		defer end()
		srv.Shutdown(timeout)
	}
	return e
}
