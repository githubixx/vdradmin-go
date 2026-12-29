# Recordings

Playback and archiving require access to the recording files and `ffmpeg`
on the vdradmin-go host. The Docker image includes `ffmpeg` and `ffprobe`;
see [installation requirements](INSTALLATION.md#requirements) for other setups.

## Sort recordings by episodes

On the **Recordings** page, choose an **Episodes** order under **Sort by**.
Only folders with at least two sibling `.rec` directories appear. Order them by
episode count (most first), name (A–Z or Z–A), or the date of the first episode
(newest or oldest first). Search shows matching episodes without changing the
folder's total count or first-episode date.

## Play recordings in the browser

Admins can select **Play** on an individual recording, including in an episode
group. The app reads the recording's `.ts` files from `vdr.video_dir` and
prepares a temporary HLS stream with FFmpeg (H.264 video and AAC audio when
present). The originals are not modified, and no archive is created. The
feature supports completed TV and radio recordings, not recordings still in
progress. Radio playback uses `ffprobe` to identify audio-only recordings and
FFmpeg to stream temporary AAC HLS segments through the browser's audio
controls, without waiting to convert the whole recording.

When `ffprobe` finds compatible progressive H.264 and suitable keyframes
in the sampled portion of each source file, playback copies the video rather
than re-encoding it, preserving the original quality and bitrate. It also
copies compatible AAC audio, otherwise it converts just the audio.
If probing is unavailable or the video cannot be
copied safely, FFmpeg encodes video and audio, deinterlacing only when needed.
This fallback reads at up to 1.5× real time and limits video and filter
threads to reduce CPU load. For video and radio recordings, **Recording position**
shows the full timeline when the source durations can be determined.
Jumping outside the prepared range starts a new stream near the selected
time. H.264 stream copy may start slightly before or after the selected time
at a nearby keyframe. Expect a short buffer wait, not a wait for the skipped
portion to be processed.

Playback can start before all segments are ready. The video controls can seek
within the current stream as it grows. If autoplay is blocked, use the video
controls. The player uses hls.js where supported and falls back to native HLS. **Back to
recordings** stops an unfinished encode immediately if no other viewer is
using it. Browser navigation also attempts to release the viewer; if that
request is lost, an unfinished encode with no active viewers stops after
two minutes without playback requests.

The server allows two simultaneous encodes and retains up to eight jobs.
It checks the combined temporary output against an 8 GiB budget each second
(not a filesystem quota), evicting old output or stopping an encode if needed.
Completed output expires after 15 minutes without requests; all jobs expire
after six hours from creation.
Use a temporary filesystem with sufficient free space. On graceful shutdown,
the server stops encodes and removes their temporary files.

## Archive recordings

On **Recordings** (`/recordings`), administrators can select **Archive** to
combine a recording's `*.ts` segments into a single MKV or MP4 file. The
destination profile determines where it goes. Check the proposed path
(`video.mkv` or `video.mp4` by default) before starting the job.

Requirements:

- `ffmpeg` installed on the `vdradmin-go` host
- A writable archive destination. In Docker, mount it separately from the
  recordings directory so the output survives container replacement.
- Optional: `ffprobe` measures recording duration for percentage progress and
  an estimated time remaining. The job page refreshes every two seconds and
  shows a themed sweep while progress cannot yet be measured.

Configuration:

- `archive.base_dir`: absolute output directory root
- `archive.profiles`: optional list of destination profiles (movie/series) so you can add more archive directories or customize defaults
- `archive.ffmpeg_profiles`: named FFmpeg argument profiles. If configured,
  exactly one must be the default. You can select another for an individual job.

### Choose an FFmpeg profile

**Remuxing** copies the existing video and audio into a new container without
re-encoding. **Transcoding** changes the encoding. The selected FFmpeg profile,
not the MKV or MP4 extension, determines which happens.

The [example configuration](../configs/config.example.yaml) and the built-in
profile used when no configuration file exists transcode video to HEVC using
VAAPI and copy the audio. This requires a compatible GPU, driver, FFmpeg
with `hevc_vaapi` support and access to `/dev/dri/renderD128`. For Docker,
pass the device with `--device=/dev/dri/renderD128` and grant the container
user access to its device group. The image also needs a compatible driver.

For TV recordings without GPU acceleration, replace the `ffmpeg_profiles`
list under `archive` with the following example. Use MKV for stream copying
unless the input codecs are compatible with MP4. The software profile needs
an FFmpeg build with `libx264` and uses more CPU.

```yaml
archive:
  ffmpeg_profiles:
    - name: Copy streams
      default: true
      args: "-map 0:v:0 -map 0:a? -c copy"
    - name: Software H.264
      default: false
      args: "-map 0:v:0 -map 0:a? -c:v libx264 -preset medium -c:a aac"
```

Keep your existing destination settings. Do not include `-i` or an output
filename in `args`; vdradmin-go supplies both. Restart after editing YAML.

### Safety defaults

- keeps originals
- runs in background
- refuses to overwrite an existing output file

See [Open archived recordings in VLC or mpv](RECORDINGS_OPEN_IN_VLC.md)
for desktop playback with Firefox and KDE.
