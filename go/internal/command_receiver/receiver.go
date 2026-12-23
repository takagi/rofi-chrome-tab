package command_receiver

import (
	"bufio"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"

	"rofi-chrome-tab/internal/protocol"
)

type CommandWithConn struct {
	Cmd  protocol.Command
	Conn net.Conn
}

// SocketPath is where the host listens: in $XDG_RUNTIME_DIR, which only
// the user can access, falling back to the temp dir. One socket per
// Chrome process, named by the host's pid, except in debug mode.
func SocketPath(pid int, debugMode bool) string {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	if debugMode {
		return filepath.Join(dir, "rofi-chrome-tab.sock")
	}
	return filepath.Join(dir, fmt.Sprintf("rofi-chrome-tab.%d.sock", pid))
}

func Start(pid int, debugMode bool, cmdCh chan<- CommandWithConn) string {
	socketPath := SocketPath(pid, debugMode)

	// Remove existing socket file
	if err := os.RemoveAll(socketPath); err != nil {
		log.Fatal(err)
	}

	// Receive commands from an Unix domain socket
	go func() {
		lis, err := net.Listen("unix", socketPath)
		if err != nil {
			log.Fatal("listen error:", err)
		}
		defer lis.Close()

		log.Printf("Listening on socket: %s", socketPath)

		for {
			conn, err := lis.Accept()
			if err != nil {
				log.Println("Accept error:", err)
				continue
			}

			go func(c net.Conn) {
				scanner := bufio.NewScanner(c)

				scanner.Scan()
				if err := scanner.Err(); err != nil {
					log.Println("Read error:", err)
					c.Close()
					return
				}

				line := strings.TrimSpace(scanner.Text())

				cmd, err := protocol.ParseCommand(line)
				if err != nil {
					log.Println("Parse error:", err, "line:", line)
					c.Close()
					return
				}
				log.Printf("Received command: %T", cmd)

				cmdCh <- CommandWithConn{Cmd: cmd, Conn: c}
			}(conn)
		}
	}()

	return socketPath
}
