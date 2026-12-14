package custom

type Codec struct{}

func (Codec) Unpack(b []byte) ([]any, error) { return nil, nil }
func (Codec) Split(b []byte) ([]any, error)  { return nil, nil }

type Other struct{}

func (Other) Split(b []byte) ([]any, error) { return nil, nil }

func Decode(b []byte) ([]any, error) { return nil, nil }

// With -decoders=custom.Codec.Split,Decode, Unpack is no longer a decoder,
// and Split is one only on Codec.
func f(c Codec, o Other, b []byte) {
	t1, err := c.Unpack(b)
	if err != nil {
		return
	}
	_ = t1[0]
	t2, err := c.Split(b)
	if err != nil {
		return
	}
	_ = t2[0] // want `t2\[0\] indexes what Split decoded`
	t3, err := o.Split(b)
	if err != nil {
		return
	}
	_ = t3[0]
	t4, err := Decode(b)
	if err != nil {
		return
	}
	_ = t4[0] // want `t4\[0\] indexes what Decode decoded`
}

var _ = f
