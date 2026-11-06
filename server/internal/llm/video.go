package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// VideoRequest describes one video to generate.
type VideoRequest struct {
	Prompt     string
	FirstFrame string // optional image (data: or https URL) to start from
	Duration   int    // seconds; 0 = model default
	Ratio      string // "16:9", "9:16", "adaptive", …; "" = model default
	Resolution string // "480p" / "720p"; "" = model default
	Audio      bool   // generate a soundtrack
}

// VideoGenerator turns a request into an encoded video (mp4). Generation is
// slow; progress reports the provider's task status while waiting.
type VideoGenerator interface {
	GenerateVideo(ctx context.Context, req VideoRequest, progress func(status string)) ([]byte, error)
}

// ArkVideo uses Volcengine Ark's asynchronous content generation tasks
// (Seedance): create a task, poll it, download the result.
type ArkVideo struct {
	BaseURL, APIKey, Model string
	HTTP                   *http.Client
	Poll                   time.Duration
}

func NewArkVideo(baseURL, apiKey, model string) *ArkVideo {
	return &ArkVideo{BaseURL: strings.TrimRight(baseURL, "/"), APIKey: apiKey, Model: model,
		HTTP: &http.Client{Timeout: 5 * time.Minute}, Poll: 4 * time.Second}
}

type arkTask struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Content struct {
		VideoURL string `json:"video_url"`
	} `json:"content"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (g *ArkVideo) GenerateVideo(ctx context.Context, req VideoRequest, progress func(string)) ([]byte, error) {
	content := []map[string]any{{"type": "text", "text": req.Prompt}}
	if req.FirstFrame != "" {
		content = append(content, map[string]any{"type": "image_url", "image_url": map[string]string{"url": req.FirstFrame}, "role": "first_frame"})
	}
	body := map[string]any{"model": g.Model, "content": content, "generate_audio": req.Audio, "watermark": false}
	if req.Duration > 0 {
		body["duration"] = req.Duration
	}
	if req.Ratio != "" {
		body["ratio"] = req.Ratio
	}
	if req.Resolution != "" {
		body["resolution"] = req.Resolution
	}
	var task arkTask
	if err := g.call(ctx, http.MethodPost, "/contents/generations/tasks", body, &task); err != nil {
		return nil, err
	}
	if task.ID == "" {
		return nil, errors.New("video API returned no task id")
	}
	last := ""
	for {
		switch task.Status {
		case "succeeded":
			if task.Content.VideoURL == "" {
				return nil, errors.New("video task succeeded without a video")
			}
			return g.download(ctx, task.Content.VideoURL)
		case "failed", "expired", "cancelled":
			msg := task.Status
			if task.Error != nil {
				msg = fmt.Sprintf("%s: %s %s", task.Status, task.Error.Code, task.Error.Message)
			}
			return nil, errors.New("视频生成失败（" + msg + "）")
		}
		if task.Status != last && task.Status != "" && progress != nil {
			progress(task.Status)
		}
		last = task.Status
		select {
		case <-ctx.Done():
			// Best effort: drop the task so it stops costing (only queued ones can be).
			c, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			g.call(c, http.MethodDelete, "/contents/generations/tasks/"+task.ID, nil, nil)
			cancel()
			return nil, ctx.Err()
		case <-time.After(g.Poll):
		}
		id := task.ID
		task = arkTask{}
		if err := g.call(ctx, http.MethodGet, "/contents/generations/tasks/"+id, nil, &task); err != nil {
			if ctx.Err() != nil {
				continue // handled above
			}
			return nil, err
		}
		task.ID = id
	}
}

func (g *ArkVideo) call(ctx context.Context, method, path string, in, out any) error {
	var rd io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		rd = bytes.NewReader(b)
	}
	hr, err := http.NewRequestWithContext(ctx, method, g.BaseURL+path, rd)
	if err != nil {
		return err
	}
	hr.Header.Set("Content-Type", "application/json")
	hr.Header.Set("Authorization", "Bearer "+g.APIKey)
	resp, err := g.HTTP.Do(hr)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		return &HTTPError{Status: resp.StatusCode, Body: string(b[:min(len(b), 4096)])}
	}
	if out != nil {
		return json.Unmarshal(b, out)
	}
	return nil
}

func (g *ArkVideo) download(ctx context.Context, url string) ([]byte, error) {
	hr, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := g.HTTP.Do(hr)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("下载视频失败：HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 100<<20))
}
