package leak

func FirstLeaky(backends ...func() string) string {
	ch := make(chan string)
	for _, b := range backends {
		go func() { ch <- b() }()
	}
	return <-ch
}

func FirstFixed(backends ...func() string) string {
	ch := make(chan string, len(backends))
	for _, b := range backends {
		go func() { ch <- b() }()
	}
	return <-ch
}
