// Package apidocs is an API package whose documentation is its product:
// every method and field documented, far past 20% of its lines. Doc
// comments are in no density count, so it is not reported; its bodies
// hold few comments.
package apidocs

// Client is the API.
type Client interface {
	// Get0 returns row 0, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get0(id string) (int, error)
	// Get1 returns row 1, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get1(id string) (int, error)
	// Get2 returns row 2, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get2(id string) (int, error)
	// Get3 returns row 3, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get3(id string) (int, error)
	// Get4 returns row 4, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get4(id string) (int, error)
	// Get5 returns row 5, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get5(id string) (int, error)
	// Get6 returns row 6, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get6(id string) (int, error)
	// Get7 returns row 7, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get7(id string) (int, error)
	// Get8 returns row 8, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get8(id string) (int, error)
	// Get9 returns row 9, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get9(id string) (int, error)
	// Get10 returns row 10, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get10(id string) (int, error)
	// Get11 returns row 11, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get11(id string) (int, error)
	// Get12 returns row 12, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get12(id string) (int, error)
	// Get13 returns row 13, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get13(id string) (int, error)
	// Get14 returns row 14, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get14(id string) (int, error)
	// Get15 returns row 15, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get15(id string) (int, error)
	// Get16 returns row 16, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get16(id string) (int, error)
	// Get17 returns row 17, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get17(id string) (int, error)
	// Get18 returns row 18, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get18(id string) (int, error)
	// Get19 returns row 19, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get19(id string) (int, error)
	// Get20 returns row 20, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get20(id string) (int, error)
	// Get21 returns row 21, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get21(id string) (int, error)
	// Get22 returns row 22, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get22(id string) (int, error)
	// Get23 returns row 23, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get23(id string) (int, error)
	// Get24 returns row 24, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get24(id string) (int, error)
	// Get25 returns row 25, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get25(id string) (int, error)
	// Get26 returns row 26, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get26(id string) (int, error)
	// Get27 returns row 27, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get27(id string) (int, error)
	// Get28 returns row 28, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get28(id string) (int, error)
	// Get29 returns row 29, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get29(id string) (int, error)
	// Get30 returns row 30, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get30(id string) (int, error)
	// Get31 returns row 31, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get31(id string) (int, error)
	// Get32 returns row 32, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get32(id string) (int, error)
	// Get33 returns row 33, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get33(id string) (int, error)
	// Get34 returns row 34, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get34(id string) (int, error)
	// Get35 returns row 35, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get35(id string) (int, error)
	// Get36 returns row 36, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get36(id string) (int, error)
	// Get37 returns row 37, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get37(id string) (int, error)
	// Get38 returns row 38, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get38(id string) (int, error)
	// Get39 returns row 39, or ErrNotFound when there is none. It is safe
	// for concurrent use.
	Get39(id string) (int, error)
}

// Options configures a Client.
type Options struct {
	// Limit0 caps requests, per second; zero means no cap.
	Limit0 int
	// Limit1 caps requests, per second; zero means no cap.
	Limit1 int
	// Limit2 caps requests, per second; zero means no cap.
	Limit2 int
	// Limit3 caps requests, per second; zero means no cap.
	Limit3 int
	// Limit4 caps requests, per second; zero means no cap.
	Limit4 int
	// Limit5 caps requests, per second; zero means no cap.
	Limit5 int
	// Limit6 caps requests, per second; zero means no cap.
	Limit6 int
	// Limit7 caps requests, per second; zero means no cap.
	Limit7 int
	// Limit8 caps requests, per second; zero means no cap.
	Limit8 int
	// Limit9 caps requests, per second; zero means no cap.
	Limit9 int
}

func f0(n int) int {
	// the why of one step
	n++
	n *= 2
	return n
}

func f1(n int) int {
	// the why of one step
	n++
	n *= 2
	return n
}

func f2(n int) int {
	n++
	n *= 2
	return n
}

func f3(n int) int {
	n++
	n *= 2
	return n
}

func f4(n int) int {
	n++
	n *= 2
	return n
}

func f5(n int) int {
	n++
	n *= 2
	return n
}

func f6(n int) int {
	n++
	n *= 2
	return n
}

func f7(n int) int {
	n++
	n *= 2
	return n
}

func f8(n int) int {
	n++
	n *= 2
	return n
}

func f9(n int) int {
	n++
	n *= 2
	return n
}
