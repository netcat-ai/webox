package wechatdb

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image/gif"
	"os/exec"
	"strconv"
	"time"
)

const maxWXGFAnimationPixels = 96 << 20

func decodeEmoticonWXGF(data []byte) ([]byte, error) {
	if len(data) < 17 || int(data[4]) < 17 || int(data[4]) >= len(data) {
		return nil, errors.New("invalid WXGF header")
	}
	frameCount := int(binary.BigEndian.Uint16(data[11:13])) + 1
	if frameCount == 1 {
		return convertWXGFToJPEG(data)
	}
	width, height := int(binary.BigEndian.Uint16(data[7:9])), int(binary.BigEndian.Uint16(data[9:11]))
	if width < 1 || height < 1 || int64(width)*int64(height)*int64(frameCount) > maxWXGFAnimationPixels {
		return nil, errors.New("WXGF animation exceeds the pixel limit")
	}

	video, delays := wxgfVideo(data, []byte{0, 0, 0, 1})
	if len(video) == 0 {
		video, delays = wxgfVideo(data, []byte{0, 0, 1})
	}
	if len(video) == 0 {
		return nil, errors.New("WXGF animation has no video partitions")
	}
	if len(delays) != 0 && len(delays) != frameCount {
		return nil, errors.New("WXGF frame timing count does not match the animation")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error", "-xerror",
		"-threads", "2", "-max_pixels", strconv.Itoa(width*height+max(width, height)*64+4096),
		"-f", "hevc", "-i", "pipe:0", "-filter_complex_threads", "1",
		"-filter_complex", fmt.Sprintf("crop=%d:%d:0:0:exact=1,split[frames][palette];[palette]palettegen[p];[frames][p]paletteuse", width, height),
		"-fps_mode", "passthrough", "-frames:v", strconv.Itoa(frameCount+1), "-loop", "0", "-f", "gif", "pipe:1")
	cmd.Stdin = bytes.NewReader(video)
	var output gifBuffer
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("decode WXGF video: %w", err)
	}
	config, err := gif.DecodeConfig(bytes.NewReader(output.Bytes()))
	if err != nil || config.Width != width || config.Height != height {
		return nil, errors.New("WXGF decoded dimensions do not match the header")
	}
	animation, err := gif.DecodeAll(bytes.NewReader(output.Bytes()))
	if err != nil || len(animation.Image) != frameCount {
		return nil, errors.New("WXGF decoded frame count does not match the header")
	}
	defaultDelay := wxgfDefaultDelay(data)
	elapsedMS, elapsedCS := 0, 0
	for i := range animation.Delay {
		delay := defaultDelay
		if len(delays) != 0 && delays[i] != 0 {
			delay = delays[i]
		}
		elapsedMS += delay
		nextCS := (elapsedMS + 5) / 10
		animation.Delay[i] = nextCS - elapsedCS
		elapsedCS = nextCS
	}
	output.Reset()
	if err := gif.EncodeAll(&output, animation); err != nil {
		return nil, fmt.Errorf("write WXGF animation: %w", err)
	}
	return output.Bytes(), nil
}

type gifBuffer struct{ bytes.Buffer }

func (b *gifBuffer) Write(data []byte) (int, error) {
	if len(data) > maxEmoticonBytes-b.Len() {
		return 0, errors.New("WXGF animation exceeds the attachment limit")
	}
	return b.Buffer.Write(data)
}

func wxgfVideo(data, startCode []byte) ([]byte, []int) {
	var video []byte
	var delays []int
	end := int(data[4])
	for offset := end + 4; offset < len(data); {
		start := bytes.Index(data[offset:], startCode)
		if start < 0 {
			break
		}
		start += offset
		offset = start + len(startCode)
		size := int(binary.BigEndian.Uint32(data[start-4 : start]))
		if size < len(startCode)+3 || size > len(data)-start {
			continue
		}
		delays = append(delays, wxgfDelays(data[end:start-4])...)
		end = start + size
		video = append(video, data[start:end]...)
		offset = end + 4
	}
	return video, append(delays, wxgfDelays(data[end:])...)
}

func wxgfDelays(data []byte) []int {
	var delays []int
	for offset := 0; offset+20 <= len(data); {
		if size := wxgfTimingBlockSize(data[offset+2:]); size != 0 {
			delay := int(binary.BigEndian.Uint16(data[offset : offset+2]))
			if delay == 0 || delay >= 10 && delay <= 1000 {
				delays = append(delays, delay)
				offset += 2 + size
				continue
			}
		}
		if size := wxgfTimingBlockSize(data[offset:]); size != 0 {
			delays = append(delays, 0)
			offset += size
			continue
		}
		offset++
	}
	return delays
}

func wxgfTimingBlockSize(data []byte) int {
	if len(data) < 20 || !bytes.Equal(data[4:8], []byte{0, 0, 1, 0}) {
		return 0
	}
	size := int(binary.BigEndian.Uint32(data[:4]))
	if size < 16 || size > len(data)-4 {
		return 0
	}
	return size + 4
}

func wxgfDefaultDelay(data []byte) int {
	switch {
	case data[4] >= 21 && data[18] > 0:
		return max(10, 1000/int(data[18]))
	case data[4] == 19 || data[4] == 20:
		if delay := int(data[17]) * 2; delay >= 10 {
			return delay
		}
	}
	return 50
}
