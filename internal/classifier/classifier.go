// internal/classifier/classifier.go
package classifier

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

type Message struct {
	Text  string `json:"text"`
	Label int    `json:"label"`
}

type Classifier struct {
	cmd        *exec.Cmd
	stdin      *bufio.Writer
	stdout     *bufio.Scanner
	outputChan chan string
	mu         sync.Mutex
	started    bool
}

var instance *Classifier
var once sync.Once

func GetClassifier() *Classifier {
	once.Do(func() {
		instance = &Classifier{}
		if err := instance.Start(); err != nil {
			log.Fatal("Не удалось запустить predictor.py:", err)
		}
	})
	return instance
}

func getProjectRoot() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}

	for {
		if _, err := os.Stat(filepath.Join(dir, "predictor.py")); err == nil {
			return dir
		}
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

func (c *Classifier) Start() error {
	root := getProjectRoot()
	if root == "" {
		return fmt.Errorf("project root not found")
	}

	pythonPath := "python3"
	scriptPath := filepath.Join(root, "predictor.py")

	c.cmd = exec.Command(pythonPath, scriptPath)

	stdin, err := c.cmd.StdinPipe()
	if err != nil {
		return err
	}
	c.stdin = bufio.NewWriter(stdin)

	stdout, err := c.cmd.StdoutPipe()
	if err != nil {
		return err
	}

	stderr, err := c.cmd.StderrPipe()
	if err != nil {
		return err
	}

	// Канал для ответов модели
	outputChan := make(chan string, 100)
	c.stdout = bufio.NewScanner(stdout)

	// === Читаем stdout модели ===
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			line := scanner.Text()
			log.Printf("PREDICTOR STDOUT: %s", line)
			outputChan <- line
		}
		close(outputChan)
	}()

	// === Логируем stderr (ошибки Python) ===
	go func() {
		scanner := bufio.NewScanner(stderr)
		for scanner.Scan() {
			log.Printf("PREDICTOR STDERR: %s", scanner.Text())
		}
	}()

	if err := c.cmd.Start(); err != nil {
		return err
	}

	// Сохраняем канал для чтения результатов
	c.outputChan = outputChan
	c.started = true

	go c.cmd.Wait()
	return nil
}

func (c *Classifier) Predict(text string) (*Message, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.started {
		return nil, fmt.Errorf("classifier not started")
	}

	input := map[string]string{"text": text}
	jsonInput, _ := json.Marshal(input)
	fmt.Fprintln(c.stdin, string(jsonInput))
	c.stdin.Flush()

	select {
	case line, ok := <-c.outputChan:
		if !ok {
			return nil, fmt.Errorf("predictor closed")
		}
		var msg Message
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			return nil, err
		}
		return &msg, nil
	case <-time.After(3 * time.Second):
		return nil, fmt.Errorf("timeout waiting for response")
	}
}

func (c *Classifier) Stop() {
	if c.cmd != nil && c.cmd.Process != nil {
		c.cmd.Process.Kill()
	}
}
