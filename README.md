# Go Video Streaming Server

A Go + Gin server that allows uploading videos (whole or chunked), converts them to HLS with FFmpeg, and serves them via a simple player.

## Requirements
- [Go](https://go.dev/dl/)
- [FFmpeg](https://ffmpeg.org/download.html) installed and available in `$PATH`.

## Setup

1. Clone the repository:
   ```bash
   git clone <repository_url>
   cd <repository_directory>
   ```

2. Install dependencies:
   ```bash
   go mod tidy
   ```

3. Run the server:
   ```bash
   go run main.go
   ```

## Usage

- Visit [http://localhost:5000](http://localhost:5000) in your browser.
- Upload videos directly or use chunked upload.
- Access the player page to watch processed videos.

## API Endpoints

- `POST /upload` — Upload a whole video file.
- `POST /upload_chunk` — Upload video chunks (chunked upload).
- `GET /videos` — List available videos with master playlists.
- `GET /player/:id` — Player page for a specific video.
- `GET /hls/*` — Serve HLS video segments.
- `GET /assets/*` — Serve static assets.