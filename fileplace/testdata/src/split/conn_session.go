package split

type session int

func (s session) open() bool { return s > 0 }

func (*Conn) namespace() int { return 0 } // want `receiver: method Conn.namespace is outside conn.go, the file that declares Conn, in conn_session.go beside session, which neither its name nor its signature names`
