// Doomsday is a chat for people on the same network when the internet is off.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/AntipasBen23/Doomsday/internal/chat"
	"github.com/AntipasBen23/Doomsday/internal/server"
	"github.com/AntipasBen23/Doomsday/internal/store"
)

func main() {
	port := flag.Int("port", 4141, "port to listen on")
	host := flag.String("host", "", "address to listen on (default: every network)")
	data := flag.String("data", "", "message file (default: doomsday.log beside the program)")
	flag.Parse()

	if err := run(*host, *port, *data); err != nil {
		fmt.Fprintln(os.Stderr, "Doomsday stopped:", err)
		// A double clicked window on Windows closes on exit and takes the error with it.
		if runtime.GOOS == "windows" {
			fmt.Fprintln(os.Stderr, "Press Enter to close.")
			bufio.NewReader(os.Stdin).ReadString('\n')
		}
		os.Exit(1)
	}
}

func run(host string, port int, data string) error {
	if data == "" {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		data = filepath.Join(filepath.Dir(exe), "doomsday.log")
	}

	// Listen before opening the log so a second copy never touches it.
	listener, err := net.Listen("tcp4", fmt.Sprintf("%s:%d", host, port))
	if err != nil {
		return fmt.Errorf("port %d is not available. Doomsday may already be running, or try -port %d (%w)", port, port+1, err)
	}
	defer listener.Close()

	log, err := store.Open(data)
	if err != nil {
		return err
	}
	defer log.Close()

	announce(listener.Addr().(*net.TCPAddr))
	srv := &http.Server{
		Handler:           server.New(chat.New(log)),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       time.Minute,
		MaxHeaderBytes:    16 << 10,
	}
	return srv.Serve(listener)
}

func announce(bound *net.TCPAddr) {
	port := bound.Port
	var urls []string
	var addrs []net.Addr
	switch {
	case bound.IP.IsUnspecified():
		addrs, _ = net.InterfaceAddrs()
	case !bound.IP.IsLoopback():
		urls = append(urls, "http://"+bound.String())
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			urls = append(urls, fmt.Sprintf("http://%s:%d", n.IP, port))
		}
	}
	fmt.Println("Doomsday is running. Keep this window open.")
	if len(urls) == 0 {
		fmt.Println("No network found. Connect to a Wi-Fi router or hotspot, then restart Doomsday.")
		fmt.Printf("On this laptop only: http://localhost:%d\n", port)
		return
	}
	fmt.Println("Join the same Wi-Fi on a phone and open one of these addresses:")
	for _, u := range urls {
		fmt.Println("  " + u)
	}
}
