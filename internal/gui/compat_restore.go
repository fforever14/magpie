package gui

func copyHeld(read int, held, text string) bool {
	return read == 1 && held == text
}
