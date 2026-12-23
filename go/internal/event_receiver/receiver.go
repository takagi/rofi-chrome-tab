package event_receiver

import (
	"encoding/binary"
	"io"
	"log"

	"rofi-chrome-tab/internal/protocol"
)

// Start reads events from r until it fails or reaches EOF, then closes evCh:
// Chrome closes stdin when it disconnects, and the app exits on that.
func Start(r io.Reader, evCh chan<- protocol.Event) {
	// Receive events from stdin
	go func() {
		defer close(evCh)
		const maxMessageSize = 10 * 1024 * 1024 // 10MB limit
		for {
			// Read 4-byte length header
			lenBuf := make([]byte, 4)
			if _, err := io.ReadFull(r, lenBuf); err != nil {
				if err == io.EOF {
					log.Println("stdin closed")
				} else {
					log.Println("Error reading length header:", err)
				}
				return
			}
			length := binary.LittleEndian.Uint32(lenBuf)

			// Validate message length to prevent excessive memory allocation
			if length > maxMessageSize {
				log.Printf("Message too large: %d bytes (max %d bytes), closing stdin receiver", length, maxMessageSize)
				return
			}

			// Read message body
			buf := make([]byte, length)
			if _, err := io.ReadFull(r, buf); err != nil {
				if err == io.EOF {
					log.Println("stdin closed")
				} else {
					log.Println("Error reading message body:", err)
				}
				return
			}

			// Parse event from bytes
			ev, err := protocol.ParseEvent(buf)
			if err != nil {
				log.Println("Error parsing event:", err)
				continue
			}
			log.Printf("Received event: %T", ev)
			evCh <- ev
		}
	}()
}
