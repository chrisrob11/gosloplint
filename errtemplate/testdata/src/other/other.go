package other

import "errcode"

const Shared = 1

var Codes = errcode.Table[int]{Shared: {Message: "{x}"}}
