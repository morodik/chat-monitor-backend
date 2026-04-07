package drivers

type ChatMessage struct {
	Text     string
	Username string
}

type ChatDriver interface {
	Connect() error
	ListenMessage(out chan *ChatMessage, stop chan struct{}) error
	Close()
}
