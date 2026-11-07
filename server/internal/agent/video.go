package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"

	"icedot.local/server/internal/llm"
	"icedot.local/server/internal/store"
)

// videoLimit bounds one generate_video call (Seedance usually takes 1–3 min).
const videoLimit = 8 * time.Minute

func (r *Runner) videoTool() tool {
	desc := "用 AI 生成一段视频（几秒到十几秒，可带配音/音效），生成后直接交付给用户。通常需要 1～3 分钟。" +
		"prompt 写清楚主体、动作、镜头运动、场景、风格和氛围；要说的台词用引号写明。"
	audio := `,"audio":{"type":"boolean","description":"是否生成声音（配音、音效、音乐），默认 true"}`
	if !r.opts.VideoAudio {
		desc = "用 AI 生成一段无声视频（几秒到十几秒），生成后直接交付给用户。通常需要 1～3 分钟。" +
			"prompt 写清楚主体、动作、镜头运动、场景、风格和氛围。当前视频模型不能生成声音，需要配音或音乐时如实告诉用户，可以用字幕代替台词。"
		audio = ""
	}
	return tool{
		name: "generate_video",
		description: desc +
			"想让画面从某张图开始（图生视频），把图片 id（对话里的 [图片 id=…]，或 generate_image 返回的 id）或工作区图片路径填到 image。",
		params: `{"type":"object","properties":{` +
			`"prompt":{"type":"string","description":"视频描述"},` +
			`"image":{"type":"string","description":"可选，首帧图片：图片 id 或工作区路径"},` +
			`"duration":{"type":"integer","minimum":4,"maximum":15,"description":"时长（秒），默认 5"},` +
			`"aspect":{"type":"string","enum":["16:9","9:16","1:1","4:3","3:4","21:9"],"description":"画幅，默认 16:9（有首帧图时默认跟随图片）；手机竖屏用 9:16"},` +
			`"resolution":{"type":"string","enum":["480p","720p"],"description":"清晰度，默认 720p"}` +
			audio + `},"required":["prompt"]}`,
		limit: func(json.RawMessage) time.Duration { return videoLimit },
		run: func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error) {
			var a struct {
				Prompt, Image, Aspect, Resolution string
				Duration                          int
				Audio                             *bool
			}
			if err := json.Unmarshal(args, &a); err != nil || strings.TrimSpace(a.Prompt) == "" {
				return ToolResult{}, errors.New("prompt 不能为空")
			}
			req := llm.VideoRequest{Prompt: a.Prompt, Duration: 5, Ratio: a.Aspect, Resolution: a.Resolution, Audio: r.opts.VideoAudio && (a.Audio == nil || *a.Audio)}
			if a.Duration != 0 {
				req.Duration = min(max(a.Duration, 4), 15)
			}
			if a.Image != "" {
				u, err := r.imageRef(ctx, env, a.Image)
				if err != nil {
					return ToolResult{}, err
				}
				req.FirstFrame = u
				if req.Ratio == "" {
					req.Ratio = "adaptive"
				}
			}
			if req.Ratio == "" {
				req.Ratio = "16:9"
			}
			if req.Resolution == "" {
				req.Resolution = "720p"
			}
			if err := r.checkMedia(ctx, env.userID, true); err != nil {
				return ToolResult{}, err
			}
			ctx, cancel := context.WithTimeout(ctx, videoLimit)
			defer cancel()
			data, err := r.opts.Video.GenerateVideo(ctx, req, nil)
			if err != nil {
				if errors.Is(err, context.DeadlineExceeded) && ctx.Err() != nil {
					return ToolResult{}, fmt.Errorf("视频生成超过 %s 还没完成，已放弃", humanDuration(videoLimit))
				}
				return ToolResult{}, err
			}
			r.addUsage(env.bot, store.Usage{Model: r.opts.Models.Video, Videos: 1})
			name := mediaName(a.Prompt, ".mp4")
			f, err := r.files.SaveDeliverable(ctx, env.userID, name, data)
			if err != nil {
				return ToolResult{}, fmt.Errorf("保存视频失败：%w", err)
			}
			text := fmt.Sprintf("视频已生成：%s（%d 秒，%s），已自动交付给用户，不要再用 deliver_file 重复交付。", f.Name, req.Duration, req.Resolution)
			if sb := r.opts.Sandbox; sb != nil {
				if rel, err := sb.WriteFile(env.bot.ID, "videos/"+name, data); err == nil {
					text += "工作区副本：/workspace/" + rel + "（可以用 ffmpeg 剪辑、拼接、加字幕）。"
				}
			}
			return ToolResult{Text: text, Attachments: []store.Attachment{f.Attachment()}}, nil
		},
	}
}

// imageRef turns an image id from the conversation or a workspace path into
// a data: URL.
func (r *Runner) imageRef(ctx context.Context, env toolEnv, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if strings.HasPrefix(ref, "f_") && !strings.ContainsAny(ref, "/.") {
		f, err := r.store.File(ctx, env.userID, ref)
		if err != nil {
			return "", fmt.Errorf("找不到图片 %s", ref)
		}
		if !strings.HasPrefix(f.Mime, "image/") {
			return "", fmt.Errorf("%s 不是图片", ref)
		}
		return r.files.DataURL(f)
	}
	sb := r.opts.Sandbox
	if sb == nil {
		return "", errors.New("image 需要是对话里的图片 id")
	}
	data, _, err := sb.ReadFile(env.bot.ID, strings.TrimPrefix(ref, "/workspace/"), readFileMax)
	if err != nil {
		return "", fmt.Errorf("读取图片失败：%w", err)
	}
	mt := http.DetectContentType(data)
	if !strings.HasPrefix(mt, "image/") {
		return "", fmt.Errorf("%s 不是图片（%s）", ref, mt)
	}
	if len(data) > 10<<20 {
		return "", errors.New("首帧图片超过 10MB，请先缩小")
	}
	return "data:" + mt + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

// mediaName derives a short file name from a prompt.
func mediaName(prompt, ext string) string {
	var b strings.Builder
	n := 0
	for _, c := range prompt {
		if n >= 16 {
			break
		}
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			b.WriteRune(c)
			n++
		} else if b.Len() > 0 && !strings.HasSuffix(b.String(), "-") {
			b.WriteByte('-')
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		s = "video"
	}
	return s + "-" + time.Now().Format("150405") + ext
}
