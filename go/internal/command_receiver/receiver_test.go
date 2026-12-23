package command_receiver

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"rofi-chrome-tab/internal/protocol"
)

func TestStartCommandReceiver(t *testing.T) {
	// Set up test environment
	pid := 12345
	debugMode := false
	testCmdCh := make(chan CommandWithConn, 1)

	// Start the command receiver
	socketPath := Start(pid, debugMode, testCmdCh)
	defer os.RemoveAll(socketPath)

	// Wait for socket to be ready with retry logic
	if err := waitForSocket(socketPath, 2*time.Second); err != nil {
		t.Fatalf("Socket not ready: %v", err)
	}

	// Test 1: Connect to the socket and send a list command
	t.Run("list command", func(t *testing.T) {
		conn, err := net.Dial("unix", socketPath)
		if err != nil {
			t.Fatalf("Failed to connect to socket: %v", err)
		}
		defer conn.Close()

		// Send a list command
		if _, err := conn.Write([]byte("list\n")); err != nil {
			t.Fatalf("Failed to write command: %v", err)
		}

		// Wait for command to be received on channel
		select {
		case cmdWithConn := <-testCmdCh:
			if _, ok := cmdWithConn.Cmd.(protocol.ListCommand); !ok {
				t.Errorf("Expected ListCommand, got %T", cmdWithConn.Cmd)
			}
			if cmdWithConn.Conn == nil {
				t.Error("Expected non-nil connection")
			}
			cmdWithConn.Conn.Close()
		case <-time.After(1 * time.Second):
			t.Fatal("Timeout waiting for command on channel")
		}
	})

	// Test 2: Send a select command
	t.Run("select command", func(t *testing.T) {
		conn, err := net.Dial("unix", socketPath)
		if err != nil {
			t.Fatalf("Failed to connect to socket: %v", err)
		}
		defer conn.Close()

		// Send a select command
		if _, err := conn.Write([]byte("select 123\n")); err != nil {
			t.Fatalf("Failed to write command: %v", err)
		}

		// Wait for command to be received on channel
		select {
		case cmdWithConn := <-testCmdCh:
			selectCmd, ok := cmdWithConn.Cmd.(protocol.SelectCommand)
			if !ok {
				t.Errorf("Expected SelectCommand, got %T", cmdWithConn.Cmd)
			}
			if selectCmd.TabID != 123 {
				t.Errorf("Expected TabID 123, got %d", selectCmd.TabID)
			}
			if cmdWithConn.Conn == nil {
				t.Error("Expected non-nil connection")
			}
			cmdWithConn.Conn.Close()
		case <-time.After(1 * time.Second):
			t.Fatal("Timeout waiting for command on channel")
		}
	})

	// Test 3: Multiple concurrent connections
	t.Run("concurrent connections", func(t *testing.T) {
		numConnections := 3
		done := make(chan struct{}, numConnections)

		for i := 0; i < numConnections; i++ {
			go func(id int) {
				conn, err := net.Dial("unix", socketPath)
				if err != nil {
					t.Errorf("Connection %d failed: %v", id, err)
					done <- struct{}{}
					return
				}
				defer conn.Close()

				if _, err := conn.Write([]byte("list\n")); err != nil {
					t.Errorf("Connection %d write failed: %v", id, err)
					done <- struct{}{}
					return
				}
				done <- struct{}{}
			}(i)
		}

		// Collect all commands
		for i := 0; i < numConnections; i++ {
			select {
			case <-done:
				// Connection completed
			case <-time.After(2 * time.Second):
				t.Fatal("Timeout waiting for concurrent connection")
			}

			select {
			case cmdWithConn := <-testCmdCh:
				if _, ok := cmdWithConn.Cmd.(protocol.ListCommand); !ok {
					t.Errorf("Expected ListCommand, got %T", cmdWithConn.Cmd)
				}
				cmdWithConn.Conn.Close()
			case <-time.After(1 * time.Second):
				t.Fatal("Timeout waiting for command on channel")
			}
		}
	})
}

func waitForSocket(socketPath string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(socketPath); err == nil {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return fmt.Errorf("timeout waiting for socket %s", socketPath)
}

func TestStartCommandReceiverDebugMode(t *testing.T) {
	// Set up test environment in debug mode
	pid := 12345
	debugMode := true
	testCmdCh := make(chan CommandWithConn, 1)

	// Start the command receiver
	socketPath := Start(pid, debugMode, testCmdCh)
	defer os.RemoveAll(socketPath)

	// Wait for socket to be ready with retry logic
	if err := waitForSocket(socketPath, 2*time.Second); err != nil {
		t.Fatalf("Socket not ready: %v", err)
	}

	// Connect and test
	conn, err := net.Dial("unix", socketPath)
	if err != nil {
		t.Fatalf("Failed to connect to socket: %v", err)
	}
	defer conn.Close()

	// Send a list command
	if _, err := conn.Write([]byte("list\n")); err != nil {
		t.Fatalf("Failed to write command: %v", err)
	}

	// Wait for command to be received on channel
	select {
	case cmdWithConn := <-testCmdCh:
		if _, ok := cmdWithConn.Cmd.(protocol.ListCommand); !ok {
			t.Errorf("Expected ListCommand, got %T", cmdWithConn.Cmd)
		}
		cmdWithConn.Conn.Close()
	case <-time.After(1 * time.Second):
		t.Fatal("Timeout waiting for command on channel")
	}
}

func TestStartCommandReceiverInvalidCommand(t *testing.T) {
	// Set up test environment
	pid := 12346
	debugMode := false
	testCmdCh := make(chan CommandWithConn, 1)

	socketPath := Start(pid, debugMode, testCmdCh)
	defer os.RemoveAll(socketPath)

	// Wait for socket to be ready with retry logic
	if err := waitForSocket(socketPath, 2*time.Second); err != nil {
		t.Fatalf("Socket not ready: %v", err)
	}

	// Connect and send invalid command
	conn, err := net.Dial("unix", socketPath)
	if err != nil {
		t.Fatalf("Failed to connect to socket: %v", err)
	}
	defer conn.Close()

	// Send an invalid command
	if _, err := conn.Write([]byte("invalid\n")); err != nil {
		t.Fatalf("Failed to write command: %v", err)
	}

	// The receiver should NOT send invalid commands on the channel
	// Instead, it should close the connection and log the error
	select {
	case cmdWithConn := <-testCmdCh:
		t.Errorf("Expected no command on channel for invalid input, got %T", cmdWithConn.Cmd)
		cmdWithConn.Conn.Close()
	case <-time.After(500 * time.Millisecond):
		// This is expected - no command should be sent
	}
}

func TestSocketPath(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")
	if got, want := SocketPath(42, false), "/run/user/1000/rofi-chrome-tab.42.sock"; got != want {
		t.Errorf("SocketPath() = %q, want %q", got, want)
	}
	if got, want := SocketPath(42, true), "/run/user/1000/rofi-chrome-tab.sock"; got != want {
		t.Errorf("SocketPath(debug) = %q, want %q", got, want)
	}

	t.Setenv("XDG_RUNTIME_DIR", "")
	if got, want := SocketPath(42, false), filepath.Join(os.TempDir(), "rofi-chrome-tab.42.sock"); got != want {
		t.Errorf("SocketPath() without XDG_RUNTIME_DIR = %q, want %q", got, want)
	}
}
