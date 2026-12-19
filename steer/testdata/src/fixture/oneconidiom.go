package fixture

import (
	"io"
	"net/http"

	"example.com/tea"
	"example.com/uv"
)

// menu is a Bubble Tea model.
type menu struct{ at int }

func (m menu) Init() tea.Cmd { return nil }

func (m menu) Update(msg tea.Msg) (tea.Model, tea.Cmd) { return m.selectNext() }

func (m menu) View() string { return "" }

// selectNext returns what Update returns, so Update returns its call: the
// interface's own method fixes the pair. Not reported.
func (m menu) selectNext() (tea.Model, tea.Cmd) {
	m.at++
	return m, nil
}

// initialMenu hands back the one model it builds: reported.
func initialMenu() tea.Model { return menu{} } // want `returns-one-concrete: initialMenu returns the interface tea.Model, but every return statement returns menu: return menu\.`

type graphemeWidth struct{}

func (graphemeWidth) StringWidth(s string) int { return len(s) }

// cellLayer is drawn through a wrapper that is the uv.Screen: its
// WidthMethod has the name and signature Screen declares, so Screen fixes
// it. Not reported.
type cellLayer struct{}

func (cellLayer) WidthMethod() uv.WidthMethod { return graphemeWidth{} }

type limitedBody struct {
	io.Reader
	io.Closer
}

// openMedia's caller closes what it reads: io.ReadCloser is the standard
// library's currency. Not reported.
func openMedia(r io.ReadCloser) io.ReadCloser {
	return limitedBody{Reader: io.LimitReader(r, 1<<20), Closer: r}
}

// newHandler returns the mux as the http.Handler a test server takes.
// Not reported.
func newHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	return mux
}

type viaProxy struct{ next http.RoundTripper }

func (t viaProxy) RoundTrip(r *http.Request) (*http.Response, error) { return t.next.RoundTrip(r) }

// proxyTransport fills a Transport field. Not reported.
func proxyTransport() http.RoundTripper { return viaProxy{next: http.DefaultTransport} }

var checkClient = &http.Client{Transport: proxyTransport()}

// newReleaseCommand is one of a family of constructors put into a
// []Shape: the slice needs the interface. Not reported.
func newReleaseCommand() Shape { return &Circle{} }

var commands = []Shape{newReleaseCommand(), Square{}}
