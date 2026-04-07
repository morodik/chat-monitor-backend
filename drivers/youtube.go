// drivers/youtube.go
package drivers

import (
	"context"
	"fmt"
	"log"
	"os"
	"regexp"
	"time"

	"google.golang.org/api/option"
	"google.golang.org/api/youtube/v3"
)

type YouTubeDriver struct {
	videoID       string
	apiKey        string
	service       *youtube.Service
	chatID        string
	nextPageToken string
	stopChan      chan struct{}
}

func NewYouTubeDriver(url string) *YouTubeDriver {
	apiKey := os.Getenv("APIKEY")
	if apiKey == "" {
		log.Println("APIKEY не найден")
	}
	videoID, _ := extractVideoID(url)
	return &YouTubeDriver{
		videoID:  videoID,
		apiKey:   apiKey,
		stopChan: make(chan struct{}),
	}
}

func (d *YouTubeDriver) Connect() error {
	if d.apiKey == "" {
		return fmt.Errorf("API key не указан")
	}
	if d.videoID == "" {
		return fmt.Errorf("videoID не указан")
	}

	ctx := context.Background()
	srv, err := youtube.NewService(ctx, option.WithAPIKey(d.apiKey))
	if err != nil {
		return err
	}
	d.service = srv

	chatID, err := d.getLiveChatID()
	if err != nil {
		return err
	}
	d.chatID = chatID
	d.nextPageToken = ""
	return nil
}

func (d *YouTubeDriver) getLiveChatID() (string, error) {
	call := d.service.Videos.List([]string{"liveStreamingDetails"}).Id(d.videoID)
	resp, err := call.Do()
	if err != nil {
		return "", err
	}
	if len(resp.Items) == 0 || resp.Items[0].LiveStreamingDetails == nil {
		return "", fmt.Errorf("live chat not found")
	}
	return resp.Items[0].LiveStreamingDetails.ActiveLiveChatId, nil
}

func (d *YouTubeDriver) ListenMessage(out chan *ChatMessage, stop chan struct{}) error {
	if stop == nil {
		stop = d.stopChan
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() { <-stop; cancel() }()

	for {
		select {
		case <-ctx.Done():
			return nil
		default:
			call := d.service.LiveChatMessages.List(d.chatID, []string{"snippet", "authorDetails"}).
				PageToken(d.nextPageToken)

			reqCtx, reqCancel := context.WithTimeout(ctx, 5*time.Second)
			resp, err := call.Context(reqCtx).Do()
			reqCancel()
			if err != nil {
				log.Printf("YouTube poll error: %v – retry in 5s", err)
				time.Sleep(5 * time.Second)
				continue
			}

			for _, item := range resp.Items {
				msg := &ChatMessage{
					Text:     item.Snippet.DisplayMessage,
					Username: item.AuthorDetails.DisplayName,
				}
				select {
				case out <- msg:
				case <-ctx.Done():
					return nil
				}
			}

			d.nextPageToken = resp.NextPageToken
			sleep := time.Duration(resp.PollingIntervalMillis) * time.Millisecond
			if sleep < 5*time.Second {
				sleep = 5 * time.Second
			}
			time.Sleep(sleep)
		}
	}
}

func (d *YouTubeDriver) Close() {
	close(d.stopChan)
}

func extractVideoID(url string) (string, error) {
	re := regexp.MustCompile(`v=([a-zA-Z0-9_-]{11})`)
	m := re.FindStringSubmatch(url)
	if len(m) < 2 {
		return "", fmt.Errorf("cannot extract video id")
	}
	return m[1], nil
}
