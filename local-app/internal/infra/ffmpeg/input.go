package ffmpeg

func input(source string) []string {
	return inputWithOptions(source)
}

func inputWithOptions(source string, options ...string) []string {
	args := []string{"-hide_banner", "-loglevel", "error", "-rtsp_transport", "tcp", "-timeout", "10000000"}
	return append(append(args, options...), "-i", source)
}
