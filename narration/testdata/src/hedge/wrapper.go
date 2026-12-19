package hedge

type downloadOptions struct{ prefix string }

func downloadFile(url string, o downloadOptions) string { return url + o.prefix }

// DownloadFileSimple is a simplified version of downloadFile without
// options. From picoclaw: a wrapper filling in options cuts no corner.
func DownloadFileSimple(url string) string {
	return downloadFile(url, downloadOptions{prefix: "media"})
}
