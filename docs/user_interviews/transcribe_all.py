import os
import sys
import io
import time
import numpy as np
import av
import faster_whisper.audio as fa
import faster_whisper.transcribe as ft
from faster_whisper import WhisperModel

# Patch decode_audio in both modules
def patched_decode_audio(input_file, sampling_rate=16000, split_stereo=False):
    resampler = av.audio.resampler.AudioResampler(
        format="s16",
        layout="mono" if not split_stereo else "stereo",
        rate=sampling_rate,
    )
    raw_buffer = io.BytesIO()
    dtype = None

    try:
        container = av.open(input_file, mode="r", metadata_errors="ignore")
    except TypeError:
        container = av.open(input_file, mode="r")

    with container:
        frames = container.decode(audio=0)
        frames = fa._ignore_invalid_frames(frames)
        frames = fa._group_frames(frames, 500000)
        frames = fa._resample_frames(frames, resampler)

        for frame in frames:
            array = frame.to_ndarray()
            dtype = array.dtype
            raw_buffer.write(array)

    import gc
    gc.collect()

    audio = np.frombuffer(raw_buffer.getbuffer(), dtype=dtype)
    audio = audio.astype(np.float32) / 32768.0

    if split_stereo:
        audio = audio.reshape(-1, 2).T

    return audio

fa.decode_audio = patched_decode_audio
ft.decode_audio = patched_decode_audio

audio_dir = r"C:\Users\im_ad\Desktop\breno\docs\user_interviews\audio"
transcript_dir = r"C:\Users\im_ad\Desktop\breno\docs\user_interviews\transcripts"
os.makedirs(transcript_dir, exist_ok=True)

files = [
    "IMG_4310.mp3",
    "IMG_4297.mp3",
    "Mrs. Dangote.mp3",
    "IMG_4305.mp3",
    "Tedx.mp3",
    "Chuke.mp3",
    "archyclouds.mp3"
]

print("Initializing WhisperModel (base, cpu, int8)...")
model = WhisperModel("base", device="cpu", compute_type="int8")
print("Model loaded.")

def fmt_time(s):
    hrs = int(s // 3600)
    mins = int((s % 3600) // 60)
    secs = int(s % 60)
    mils = int((s - int(s)) * 1000)
    return f"{hrs:02d}:{mins:02d}:{secs:02d},{mils:03d}"

for fname in files:
    base_name = os.path.splitext(fname)[0]
    audio_path = os.path.join(audio_dir, fname)
    out_txt = os.path.join(transcript_dir, f"{base_name}.txt")
    out_srt = os.path.join(transcript_dir, f"{base_name}.srt")
    
    if os.path.exists(out_txt) and os.path.getsize(out_txt) > 200:
        print(f"Skipping {fname}, already transcribed.")
        continue

    print(f"\n=======================================================")
    print(f"Starting transcription: {fname}")
    print(f"=======================================================")
    start = time.time()
    
    segments, info = model.transcribe(audio_path, beam_size=5, vad_filter=True)
    print(f"Detected language: {info.language} ({info.language_probability*100:.1f}%), Duration: {info.duration/60:.2f} mins")
    
    full_text = []
    srt_lines = []
    
    for idx, seg in enumerate(segments, 1):
        txt = seg.text.strip()
        timestamp = f"[{fmt_time(seg.start)} -> {fmt_time(seg.end)}]"
        full_text.append(f"{timestamp} {txt}")
        srt_lines.append(f"{idx}\n{fmt_time(seg.start)} --> {fmt_time(seg.end)}\n{txt}\n")
        if idx % 10 == 0 or seg.end >= info.duration - 2:
            sys.stdout.write(f"\rProgress: {seg.end/60:.2f}m / {info.duration/60:.2f}m ({int(seg.end/info.duration*100)}%)")
            sys.stdout.flush()

    with open(out_txt, "w", encoding="utf-8") as f:
        f.write("\n".join(full_text))

    with open(out_srt, "w", encoding="utf-8") as f:
        f.write("\n".join(srt_lines))

    elapsed = time.time() - start
    print(f"\nDone {base_name}: {len(full_text)} segments extracted in {elapsed:.1f}s")

print("\n\nAll transcriptions finished successfully!")
