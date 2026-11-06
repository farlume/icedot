#!/usr/bin/env python3
"""Assemble shots into one video: normalise, join (optionally crossfade),
burn subtitles, mix background music.

    python assemble.py edit.json

edit.json (paths relative to the current directory):
{
  "output": "out/promo.mp4",
  "size": "1080x1920",          # optional; default: first clip's size
  "fps": 24,                    # optional
  "crossfade": 0.4,             # optional seconds between clips; 0 = hard cut
  "clips": [
    {"file": "videos/shot1.mp4", "subtitle": "第一句字幕", "trim": [0, 4.5]},
    {"file": "videos/shot2.mp4", "subtitle": "第二句", "volume": 1.0}
  ],
  "bgm": "music/bgm.mp3",       # optional
  "bgm_volume": 0.25,           # optional
  "keep_audio": true,           # keep the clips' own sound (voices/effects)
  "subtitle_size": 0            # optional (288-line scale); 0 = 10 portrait / 16 landscape
}
"""
import json
import os
import shutil
import subprocess
import sys
import tempfile

FONT = "Noto Sans CJK SC"


def run(cmd):
    p = subprocess.run(cmd, capture_output=True, text=True)
    if p.returncode != 0:
        sys.exit("ffmpeg 失败：\n" + " ".join(cmd) + "\n" + p.stderr[-3000:])
    return p.stdout


def probe(path):
    out = run(["ffprobe", "-v", "error", "-show_entries", "stream=codec_type,width,height,duration:format=duration", "-of", "json", path])
    d = json.loads(out)
    v = next((s for s in d["streams"] if s["codec_type"] == "video"), None)
    if not v:
        sys.exit(f"{path} 里没有视频轨")
    has_audio = any(s["codec_type"] == "audio" for s in d["streams"])
    dur = float(v.get("duration") or d["format"]["duration"])  # the picture decides the length
    return int(v["width"]), int(v["height"]), dur, has_audio


def srt_time(t):
    ms = int(round(t * 1000))
    h, ms = divmod(ms, 3600_000)
    m, ms = divmod(ms, 60_000)
    s, ms = divmod(ms, 1000)
    return f"{h:02}:{m:02}:{s:02},{ms:03}"


def main():
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    spec = json.load(open(sys.argv[1], encoding="utf-8"))
    clips = spec.get("clips") or []
    if not clips:
        sys.exit("clips 不能为空")
    for c in clips:
        if not os.path.exists(c["file"]):
            sys.exit(f"找不到 {c['file']}")
    fps = int(spec.get("fps", 24))
    xf = max(0.0, float(spec.get("crossfade", 0)))
    if spec.get("size"):
        W, H = (int(x) for x in spec["size"].lower().split("x"))
    else:
        W, H, _, _ = probe(clips[0]["file"])
    W, H = W - W % 2, H - H % 2
    keep = spec.get("keep_audio", True)
    out = spec.get("output", "out/video.mp4")
    os.makedirs(os.path.dirname(out) or ".", exist_ok=True)
    tmp = tempfile.mkdtemp(prefix="assemble-", dir=os.path.dirname(out) or ".")

    # 1. Normalise every clip: same size (letterboxed), fps, pixel format, and
    #    a stereo audio track (silent if missing or not kept).
    parts, durs = [], []
    for i, c in enumerate(clips):
        _, _, dur, has_audio = probe(c["file"])
        start, end = (c.get("trim") or [0, dur])[:2]
        end = min(float(end), dur)
        start = max(0.0, float(start))
        length = end - start
        if length <= 0.2:
            sys.exit(f"{c['file']} 的 trim 太短")
        p = os.path.join(tmp, f"{i:03}.mp4")
        vf = f"scale={W}:{H}:force_original_aspect_ratio=decrease,pad={W}:{H}:(ow-iw)/2:(oh-ih)/2:color=black,setsar=1,fps={fps},format=yuv420p"
        cmd = ["ffmpeg", "-y", "-v", "error", "-ss", str(start), "-t", str(length), "-i", c["file"]]
        if has_audio and keep:
            af = f"volume={float(c.get('volume', 1.0))},aresample=44100,aformat=channel_layouts=stereo,apad"
            cmd += ["-filter_complex", f"[0:v]{vf}[v];[0:a]{af}[a]", "-map", "[v]", "-map", "[a]"]
        else:
            cmd += ["-f", "lavfi", "-t", str(length), "-i", "anullsrc=r=44100:cl=stereo",
                    "-filter_complex", f"[0:v]{vf}[v]", "-map", "[v]", "-map", "1:a"]
        cmd += ["-c:v", "libx264", "-preset", "veryfast", "-crf", "18", "-c:a", "aac", "-b:a", "160k", "-t", f"{length:.3f}", p]
        run(cmd)
        parts.append(p)
        durs.append(probe(p)[2])

    # 2. Join.
    joined = os.path.join(tmp, "joined.mp4")
    starts = []
    if xf > 0 and len(parts) > 1:
        xf = min(xf, min(durs) / 2)
        inputs, fc, t = [], [], 0.0
        for p in parts:
            inputs += ["-i", p]
        vprev, aprev = "0:v", "0:a"
        starts.append(0.0)
        t = durs[0]
        for i in range(1, len(parts)):
            off = t - xf
            starts.append(off)
            fc.append(f"[{vprev}][{i}:v]xfade=transition=fade:duration={xf}:offset={off:.3f}[v{i}]")
            fc.append(f"[{aprev}][{i}:a]acrossfade=d={xf}[a{i}]")
            vprev, aprev = f"v{i}", f"a{i}"
            t = off + durs[i]
        run(["ffmpeg", "-y", "-v", "error", *inputs, "-filter_complex", ";".join(fc), "-map", f"[{vprev}]", "-map", f"[{aprev}]",
             "-c:v", "libx264", "-preset", "veryfast", "-crf", "18", "-c:a", "aac", "-b:a", "160k", joined])
        total = t
    else:
        lst = os.path.join(tmp, "list.txt")
        with open(lst, "w") as f:
            for p in parts:
                f.write(f"file '{os.path.abspath(p)}'\n")
        run(["ffmpeg", "-y", "-v", "error", "-f", "concat", "-safe", "0", "-i", lst, "-c", "copy", joined])
        t = 0.0
        for d in durs:
            starts.append(t)
            t += d
        total = t

    # 3. Subtitles, one cue per clip.
    vf = []
    cues = [(starts[i], starts[i] + durs[i] - (xf if i < len(parts) - 1 else 0), c.get("subtitle", "").strip())
            for i, c in enumerate(clips)]
    cues = [q for q in cues if q[2]]
    if cues:
        srt = os.path.join(tmp, "subs.srt")
        with open(srt, "w", encoding="utf-8") as f:
            for n, (a, b, text) in enumerate(cues, 1):
                f.write(f"{n}\n{srt_time(a + 0.05)} --> {srt_time(b - 0.05)}\n{text}\n\n")
        # libass scales SRT styles to a 288-line canvas, not pixels.
        portrait = H > W
        size = int(spec.get("subtitle_size") or 0) or (10 if portrait else 16)
        margin = 26 if portrait else 14  # portrait: clear of app buttons at the bottom
        style = f"FontName={FONT},FontSize={size},PrimaryColour=&H00FFFFFF,OutlineColour=&H80000000,BorderStyle=1,Outline=1,Shadow=0,MarginV={margin}"
        vf.append(f"subtitles={srt}:force_style='{style}'")

    # 4. Music and final encode.
    cmd = ["ffmpeg", "-y", "-v", "error", "-i", joined]
    bgm = spec.get("bgm")
    if bgm:
        if not os.path.exists(bgm):
            sys.exit(f"找不到 {bgm}")
        vol = float(spec.get("bgm_volume", 0.25))
        fade = min(2.0, total / 4)
        cmd += ["-stream_loop", "-1", "-i", bgm]
        af = (f"[1:a]volume={vol},atrim=0:{total:.3f},afade=t=out:st={total - fade:.3f}:d={fade:.3f},aresample=44100[m];"
              f"[0:a][m]amix=inputs=2:duration=first:normalize=0[a]")
        filt = af if not vf else f"[0:v]{','.join(vf)}[v];" + af
        cmd += ["-filter_complex", filt, "-map", "[v]" if vf else "0:v", "-map", "[a]"]
    else:
        if vf:
            cmd += ["-vf", ",".join(vf)]
        cmd += ["-map", "0:v", "-map", "0:a"]
    cmd += ["-c:v", "libx264", "-preset", "medium", "-crf", "21", "-c:a", "aac", "-b:a", "160k", "-movflags", "+faststart", out]
    run(cmd)
    shutil.rmtree(tmp, ignore_errors=True)
    size_mb = os.path.getsize(out) / 1e6
    print(f"已生成 {out}：{W}x{H}，{total:.1f} 秒，{len(clips)} 个镜头，{size_mb:.1f}MB")
    if size_mb > 95:
        print("警告：超过 95MB，交付可能失败；可以把 size 调小或缩短时长后重做")


if __name__ == "__main__":
    main()
