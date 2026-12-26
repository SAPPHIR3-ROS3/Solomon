package video

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/gen2brain/demux/mkv"
	"github.com/gen2brain/demux/mp4"
)

var ErrUnsupported = errors.New("unsupported video")

type Info struct {
	Duration time.Duration `json:"duration"`
	Width    int           `json:"width"`
	Height   int           `json:"height"`
	Codec    string        `json:"codec"`
	Audio    string        `json:"audio,omitempty"`
}

type samples interface {
	Len() int
	SampleTime(i int) (time.Duration, bool)
	SampleData(i int, buf []byte) (data, config []byte, err error)
}

type source struct {
	file     *os.File
	info     Info
	video    samples
	audio    samples
	rotation int

	audioConfig []byte
}

func (s *source) Close() error { return s.file.Close() }

func Probe(path string) (info Info, err error) {
	defer recoverDecoder(&err)
	src, err := open(path)
	if err != nil {
		return Info{}, err
	}
	defer src.Close()
	reader, err := newFrameReader(src)
	if err != nil {
		return Info{}, err
	}
	if _, _, err := reader.next(); err != nil {
		return Info{}, fmt.Errorf("decode the first video frame: %w", err)
	}
	return src.info, nil
}

func open(path string) (*source, error) {
	file, err := openShared(path)
	if err != nil {
		return nil, err
	}
	src := &source{file: file}
	if err := src.load(); err != nil {
		file.Close()
		return nil, err
	}
	return src, nil
}

func (s *source) load() error {
	stat, err := s.file.Stat()
	if err != nil {
		return err
	}
	header := make([]byte, headerBytes)
	n, _ := s.file.ReadAt(header, 0)
	mime, ok := MIME(header[:n])
	if !ok {
		return fmt.Errorf("%w: use MP4, MOV, WebM or MKV", ErrUnsupported)
	}
	if mime == MIMEWebM || mime == MIMEMatroska {
		err = s.loadMatroska(stat.Size())
	} else {
		err = s.loadMP4(stat.Size())
	}
	if err != nil {
		return err
	}
	if s.info.Codec == "" {
		return fmt.Errorf("%w codec: use H.264, HEVC, VP8, VP9 or AV1", ErrUnsupported)
	}
	if s.info.Duration <= 0 {
		s.info.Duration = lastTime(s.video)
	}
	return nil
}

func (s *source) loadMP4(size int64) error {
	file, err := mp4.Open(s.file, size)
	if err != nil {
		return fmt.Errorf("read video: %w", err)
	}
	track := file.Video()
	if track == nil || track.Len() == 0 {
		return fmt.Errorf("%w: the file has no video track", ErrUnsupported)
	}
	s.video = track
	s.info.Codec = mp4Codecs[track.Codec]
	s.info.Width, s.info.Height = track.Width, track.Height
	last := track.Info(track.Len() - 1)
	s.info.Duration = track.Time(last.PTS + int64(last.Duration))
	movie := movieHeader(s.file, size)
	s.rotation = movieRotation(movie, track.ID)
	if s.rotation%180 != 0 {
		s.info.Width, s.info.Height = s.info.Height, s.info.Width
	}
	if audio := file.Audio(); audio != nil && audio.Len() > 0 {
		s.audio = audio
		s.info.Audio = mp4Codecs[audio.Codec]
		s.audioConfig = quickTimeAudioConfig(movie)
	}
	return nil
}

func (s *source) loadMatroska(size int64) error {
	file, err := mkv.Open(s.file, size)
	if err != nil {
		return fmt.Errorf("read video: %w", err)
	}
	track := file.Video()
	if track == nil || track.Len() == 0 {
		return fmt.Errorf("%w: the file has no video track", ErrUnsupported)
	}
	s.video = track
	s.info.Codec = matroskaCodecs[track.Codec]
	s.info.Width, s.info.Height = track.Width, track.Height
	s.info.Duration = file.Duration
	if audio := file.Audio(); audio != nil && audio.Len() > 0 {
		s.audio = audio
		s.info.Audio = matroskaCodecs[audio.Codec]
	}
	return nil
}

func lastTime(track samples) time.Duration {
	var last time.Duration
	for i := range track.Len() {
		at, _ := track.SampleTime(i)
		last = max(last, at)
	}
	return last
}

const (
	codecH264 = "H.264"
	codecHEVC = "HEVC"
	codecVP8  = "VP8"
	codecVP9  = "VP9"
	codecAV1  = "AV1"
	codecAAC  = "AAC"
	codecOpus = "Opus"
)

var mp4Codecs = map[string]string{
	"avc1": codecH264, "avc3": codecH264, "hvc1": codecHEVC, "hev1": codecHEVC,
	"vp08": codecVP8, "vp09": codecVP9, "av01": codecAV1, "mp4a": codecAAC, "Opus": codecOpus,
}

var matroskaCodecs = map[string]string{
	"V_MPEG4/ISO/AVC": codecH264, "V_MPEGH/ISO/HEVC": codecHEVC, "V_VP8": codecVP8, "V_VP9": codecVP9,
	"V_AV1": codecAV1, "A_AAC": codecAAC, "A_OPUS": codecOpus,
}

func recoverDecoder(err *error) {
	if value := recover(); value != nil {
		*err = fmt.Errorf("video decoder failed: %s", strings.TrimSpace(fmt.Sprint(value)))
	}
}
