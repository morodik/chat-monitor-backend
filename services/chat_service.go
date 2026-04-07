// services/chat_service.go
package services

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sync"

	"github.com/morodik/chat-monitor-backend/drivers"
	"github.com/morodik/chat-monitor-backend/internal/classifier"
)

type ChatService struct {
	Driver   drivers.ChatDriver
	Out      chan *drivers.ChatMessage
	Stop     chan struct{}
	wg       sync.WaitGroup
	file     *os.File
	messages []ChatMessageWithLabel
	mu       sync.RWMutex
}
type ChatMessageWithLabel struct {
	ID       int    `json:"id"`
	Text     string `json:"text"`
	Username string `json:"username"`
	Label    int    `json:"label"`
}

var instance *ChatService
var once sync.Once

func GetChatService() *ChatService {
	once.Do(func() {
		f, err := os.OpenFile("chat_messages_logs.json", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			log.Fatal(err)
		}
		instance = &ChatService{
			Out:  make(chan *drivers.ChatMessage, 100),
			Stop: make(chan struct{}),
			file: f,
		}
	})
	return instance
}

func (s *ChatService) Start(platform, identifier string) error {
	s.mu.Lock()
	if s.Driver != nil {
		s.mu.Unlock()
		return nil // уже запущен
	}
	s.mu.Unlock()

	s.mu.Lock()
	s.Out = make(chan *drivers.ChatMessage, 100)
	s.Stop = make(chan struct{})
	s.mu.Unlock()

	var drv drivers.ChatDriver
	switch platform {
	case "twitch":
		drv = drivers.NewTwitchDriver(identifier)
	case "youtube":
		drv = drivers.NewYouTubeDriver(identifier)
	default:
		return fmt.Errorf("неподдерживаемая платформа: %s", platform)
	}

	if err := drv.Connect(); err != nil {
		return err
	}

	s.mu.Lock()
	s.Driver = drv
	s.mu.Unlock()

	s.wg.Add(2)
	go s.listen()
	go s.process()

	log.Printf("Chat %s (%s) started", platform, identifier)
	return nil
}

func (s *ChatService) listen() {
	defer s.wg.Done()
	_ = s.Driver.ListenMessage(s.Out, s.Stop)
}

func (s *ChatService) process() {
	defer s.wg.Done()
	clf := classifier.GetClassifier()
	id := 1

	for {
		select {
		case raw, ok := <-s.Out:
			if !ok {
				return
			}
			username := raw.Username
			if username == "" {
				username = "user"
			}
			pred, err := clf.Predict(raw.Text)
			label := 0
			if err == nil {
				label = pred.Label
			}

			msg := ChatMessageWithLabel{
				ID:       id,
				Text:     raw.Text,
				Username: username,
				Label:    label,
			}
			s.mu.Lock()
			s.messages = append(s.messages, msg)
			if len(s.messages) > 200 {
				s.messages = s.messages[len(s.messages)-200:]
			}
			s.mu.Unlock()
			id++

			// файл
			data, _ := json.Marshal(struct {
				ID       int    `json:"id"`
				Text     string `json:"text"`
				Username string `json:"username"`
				Label    int    `json:"label"`
			}{id, raw.Text, username, label})
			s.file.WriteString(string(data) + "\n")
			id++

			if label == 1 {
				log.Printf("PROBLEM: %s — %s", username, raw.Text)
			}
		case <-s.Stop:
			return
		}
	}
}

// services/chat_service.go
func (s *ChatService) StopService() {
	s.mu.Lock()
	if s.Driver != nil {
		s.Driver.Close()
		s.Driver = nil
	}
	s.mu.Unlock()

	select {
	case <-s.Stop:
	default:
		close(s.Stop)
	}

	s.wg.Wait()

	select {
	case <-s.Out:
	default:
		close(s.Out)
	}

	if s.file != nil {
		s.file.Close()
		s.file = nil
	}

	s.mu.Lock()
	s.messages = s.messages[:0]
	s.mu.Unlock()
}

func (s *ChatService) GetProblematicMessages() []ChatMessageWithLabel {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var res []ChatMessageWithLabel
	for _, m := range s.messages {
		if m.Label == 1 {
			res = append(res, m)
		}
	}
	return res
}
