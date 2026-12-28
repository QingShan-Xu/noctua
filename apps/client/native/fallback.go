package noctuaNative

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

// Audio prefers the generated framework bridge. A bare desktop Go build
// can still narrate using the local speech tool, with book text on stdin.
func Audio() (NativeAudioPlayer, error) {
	if player, e := NewNativeAudioPlayer(); e == nil {
		return player, nil
	}
	var program string
	switch runtime.GOOS {
	case "darwin":
		program = "say"
	case "windows":
		program = "powershell.exe"
	case "linux":
		program = "espeak-ng"
	default:
		return nil, errors.ErrUnsupported
	}
	path, e := exec.LookPath(program)
	if e != nil && runtime.GOOS == "linux" {
		path, e = exec.LookPath("espeak")
	}
	if e != nil {
		return nil, errors.ErrUnsupported
	}
	return &systemVoice{path: path}, nil
}

type systemVoice struct {
	path   string
	cancel context.CancelFunc
}

func (s *systemVoice) Stop() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}
func (s *systemVoice) Speak(text string, rate float64, done func(bool)) error {
	s.Stop()
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	args := []string{"-r", strconv.Itoa(int(180 * rate))}
	switch runtime.GOOS {
	case "windows":
		args = []string{"-NoProfile", "-NonInteractive", "-Command", "Add-Type -AssemblyName System.Speech; $voice=New-Object System.Speech.Synthesis.SpeechSynthesizer; $voice.Speak([Console]::In.ReadToEnd())"}
	case "linux":
		args = []string{"--stdin", "-s", strconv.Itoa(int(rate * 175))}
	}
	cmd := exec.CommandContext(ctx, s.path, args...)
	cmd.Stdin = strings.NewReader(text)
	if e := cmd.Start(); e != nil {
		cancel()
		return e
	}
	go func() { defer cancel(); done(cmd.Wait() == nil) }()
	return nil
}
