package main

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"github.com/gin-gonic/gin"
)

const (
	UploadFolder = "uploads"
	HlsFolder    = "hls"
)

func main() {
	// Ensure folders exist
	os.MkdirAll(UploadFolder, os.ModePerm)
	os.MkdirAll(HlsFolder, os.ModePerm)

	r := gin.Default()
	r.LoadHTMLGlob("templates/*")

	// index page
	r.GET("/", func(c *gin.Context) {
		c.HTML(http.StatusOK, "index.html", nil)
	})

	// upload video
	r.POST("/upload", func(c *gin.Context) {
		file, err := c.FormFile("video")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "No video file"})
			return
		}

		filename := filepath.Base(file.Filename)
		flPath := filepath.Join(UploadFolder, filename)

		if err := c.SaveUploadedFile(file, flPath); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save file"})
			return
		}

		videoID := filename[:len(filename)-len(filepath.Ext(filename))]
		hlsOutput := filepath.Join(HlsFolder, videoID)
		os.MkdirAll(hlsOutput, os.ModePerm)

		// Run ffmpeg command
		cmd := exec.Command("ffmpeg", "-i", flPath,
			"-filter_complex",
			"[0:v]split=3[v1][v2][v3];"+
				"[v1]scale=-2:360[v1out];"+
				"[v2]scale=-2:720[v2out];"+
				"[v3]scale=-2:1080[v3out]",
			"-map", "[v1out]", "-map", "0:a?", "-c:v:0", "h264", "-b:v:0", "800k", "-c:a:0", "aac", "-f", "hls",
			"-hls_time", "6", "-hls_playlist_type", "vod", filepath.Join(hlsOutput, "360p.m3u8"),
			"-map", "[v2out]", "-map", "0:a?", "-c:v:1", "h264", "-b:v:1", "2500k", "-c:a:1", "aac", "-f", "hls",
			"-hls_time", "6", "-hls_playlist_type", "vod", filepath.Join(hlsOutput, "720p.m3u8"),
			"-map", "[v3out]", "-map", "0:a?", "-c:v:2", "h264", "-b:v:2", "5000k", "-c:a:2", "aac", "-f", "hls",
			"-hls_time", "6", "-hls_playlist_type", "vod", filepath.Join(hlsOutput, "1080p.m3u8"),
		)

		if err := cmd.Run(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "FFmpeg failed", "detail": err.Error()})
			return
		}

		// Create master playlist
		masterPlaylist := filepath.Join(hlsOutput, "master.m3u8")
		masterContent := `#EXTM3U
			#EXT-X-STREAM-INF:BANDWIDTH=800000,RESOLUTION=640x360
			360p.m3u8
			#EXT-X-STREAM-INF:BANDWIDTH=2500000,RESOLUTION=1280x720
			720p.m3u8
			#EXT-X-STREAM-INF:BANDWIDTH=5000000,RESOLUTION=1920x1080
			1080p.m3u8
			`
		if err := os.WriteFile(masterPlaylist, []byte(masterContent), 0644); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create master playlist"})
			return
		}

		// redirect to player
		c.Redirect(http.StatusFound, fmt.Sprintf("/player/%s", videoID))
	})

	r.POST("/upload_chunk", func(c *gin.Context) {
		videoID := c.PostForm("video_id")
		chunkIndexStr := c.PostForm("chunk_index")
		totalChunksStr := c.PostForm("total_chunks")

		chunkIndex, err := strconv.Atoi(chunkIndexStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid chunk_index"})
			return
		}
		totalChunks, err := strconv.Atoi(totalChunksStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid total_chunks"})
			return
		}

		file, err := c.FormFile("chunk")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "No chunk file"})
			return
		}

		chunksDir := filepath.Join("chunks", videoID)
		os.MkdirAll(chunksDir, os.ModePerm)

		chunkPath := filepath.Join(chunksDir, fmt.Sprintf("%s.part%d", videoID, chunkIndex))
		if err := c.SaveUploadedFile(file, chunkPath); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save chunk"})
			return
		}

		if chunkIndex < totalChunks-1 {
			c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("Chunk %d uploaded", chunkIndex)})
			return
		}

		// Last chunk received, merge all chunks
		finalFilePath := filepath.Join(UploadFolder, fmt.Sprintf("%s.mp4", videoID))
		outFile, err := os.Create(finalFilePath)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create final file"})
			return
		}
		defer outFile.Close()

		for i := 0; i < totalChunks; i++ {
			partPath := filepath.Join(chunksDir, fmt.Sprintf("%s.part%d", videoID, i))
			partData, err := os.ReadFile(partPath)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to read chunk %d", i)})
				return
			}
			_, err = outFile.Write(partData)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to write to final file"})
				return
			}
		}

		// Remove chunks after merging
		os.RemoveAll(chunksDir)

		hlsOutput := filepath.Join(HlsFolder, videoID)
		os.MkdirAll(hlsOutput, os.ModePerm)

		// Run ffmpeg command
		cmd := exec.Command("ffmpeg", "-i", finalFilePath,
			"-filter_complex",
			"[0:v]split=3[v1][v2][v3];"+
				"[v1]scale=-2:360[v1out];"+
				"[v2]scale=-2:720[v2out];"+
				"[v3]scale=-2:1080[v3out]",
			"-map", "[v1out]", "-map", "0:a?", "-c:v:0", "h264", "-b:v:0", "800k", "-c:a:0", "aac", "-f", "hls",
			"-hls_time", "6", "-hls_playlist_type", "vod", filepath.Join(hlsOutput, "360p.m3u8"),
			"-map", "[v2out]", "-map", "0:a?", "-c:v:1", "h264", "-b:v:1", "2500k", "-c:a:1", "aac", "-f", "hls",
			"-hls_time", "6", "-hls_playlist_type", "vod", filepath.Join(hlsOutput, "720p.m3u8"),
			"-map", "[v3out]", "-map", "0:a?", "-c:v:2", "h264", "-b:v:2", "5000k", "-c:a:2", "aac", "-f", "hls",
			"-hls_time", "6", "-hls_playlist_type", "vod", filepath.Join(hlsOutput, "1080p.m3u8"),
		)

		// try to limit threads running
		// cmd.Args = append([]string{"ffmpeg", "-threads", "2"}, cmd.Args[1:]...)

		if err := cmd.Run(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "FFmpeg failed", "detail": err.Error()})
			return
		}

		// Create master playlist
		masterPlaylist := filepath.Join(hlsOutput, "master.m3u8")
		masterContent := `#EXTM3U
			#EXT-X-STREAM-INF:BANDWIDTH=800000,RESOLUTION=640x360
			360p.m3u8
			#EXT-X-STREAM-INF:BANDWIDTH=2500000,RESOLUTION=1280x720
			720p.m3u8
			#EXT-X-STREAM-INF:BANDWIDTH=5000000,RESOLUTION=1920x1080
			1080p.m3u8
			`
		if err := os.WriteFile(masterPlaylist, []byte(masterContent), 0644); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create master playlist"})
			return
		}

		// redirect to player
		c.Redirect(http.StatusFound, fmt.Sprintf("/player/%s", videoID))
	})

	// list videos
	r.GET("/videos", func(c *gin.Context) {
		videos := []gin.H{}
		entries, err := os.ReadDir(HlsFolder)
		if err == nil {
			for _, entry := range entries {
				if entry.IsDir() {
					videoID := entry.Name()
					videos = append(videos, gin.H{
						"video_id":        videoID,
						"master_playlist": fmt.Sprintf("%s/hls/%s/master.m3u8", c.Request.Host, videoID),
					})
				}
			}
		}
		c.JSON(http.StatusOK, videos)
	})

	// player
	r.GET("/player/:video_id", func(c *gin.Context) {
		c.HTML(http.StatusOK, "player.html", gin.H{"video_id": c.Param("video_id")})
	})

	// stream hls
	r.Static("/hls", HlsFolder)

	// serve assets
	r.Static("/assets", "assets")

	r.Run(":5000")
}
