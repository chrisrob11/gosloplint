package blockcomment

func F() {
	_ = 0
	/*
		narration 0
		narration 1
		narration 2
		narration 3
		narration 4
		narration 5
		narration 6
		narration 7
		// want `body-why: comment in a function body is 10 lines, limit 3` */
	_ = 1
	_ = 2
}
