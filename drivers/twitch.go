// drivers/twitch.go
package drivers

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"time"
)

type TwitchDriver struct {
	channel  string
	conn     net.Conn
	stopChan chan struct{}
}

func NewTwitchDriver(channel string) *TwitchDriver {
	return &TwitchDriver{
		channel:  channel,
		stopChan: make(chan struct{}),
	}
}

func (d *TwitchDriver) Connect() error {
	var err error
	d.conn, err = net.Dial("tcp", "irc.chat.twitch.tv:6667")
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(d.conn, "PASS oauth:anonymous\r\n")
	_, _ = fmt.Fprintf(d.conn, "NICK justinfan123\r\n")
	_, _ = fmt.Fprintf(d.conn, "JOIN #%s\r\n", d.channel)
	return nil
}

func (d *TwitchDriver) ListenMessage(out chan *ChatMessage, stop chan struct{}) error {
	if stop == nil {
		stop = d.stopChan
	}
	reader := bufio.NewReader(d.conn)

	for {
		select {
		case <-stop:
			return nil
		default:
			d.conn.SetReadDeadline(time.Now().Add(1 * time.Second))
			line, err := reader.ReadString('\n')
			if err != nil {
				if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
					continue
				}
				return err
			}

			if !strings.Contains(line, "PRIVMSG") {
				continue
			}

			// :nick!nick@nick.tmi.twitch.tv PRIVMSG #channel :text
			username := ""
			if bang := strings.Index(line, "!"); bang > 0 {
				username = line[1:bang] // от : до !
			}

			parts := strings.SplitN(line, ":", 3)
			if len(parts) < 3 {
				continue
			}
			text := strings.TrimSpace(parts[2])

			msg := &ChatMessage{
				Text:     text,
				Username: username,
			}
			select {
			case out <- msg:
			case <-stop:
				return nil
			}
		}
	}
}

func (d *TwitchDriver) Close() {
	if d.conn != nil {
		_ = d.conn.Close()
		d.conn = nil
	}
}
