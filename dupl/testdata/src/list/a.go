package fixture

import "encoding/json"

type counters struct {
	observed, advised, prunedNoop, prunedBlock, surprises, suppressed int
	compared, noopHit, noopMiss, noopFalse, blockHit, blockMiss       int
	blockFalse, uncertainty, surprise                                 int
}

type delta struct{ c counters }

// plus is one list of statements of one shape: its later half is not a
// copy of its earlier half.
func (d delta) plus(o delta) delta {
	d.c.observed += o.c.observed
	d.c.advised += o.c.advised
	d.c.prunedNoop += o.c.prunedNoop
	d.c.prunedBlock += o.c.prunedBlock
	d.c.surprises += o.c.surprises
	d.c.suppressed += o.c.suppressed
	d.c.compared += o.c.compared
	d.c.noopHit += o.c.noopHit
	d.c.noopMiss += o.c.noopMiss
	d.c.noopFalse += o.c.noopFalse
	d.c.blockHit += o.c.blockHit
	d.c.blockMiss += o.c.blockMiss
	d.c.blockFalse += o.c.blockFalse
	d.c.uncertainty += o.c.uncertainty
	d.c.surprise += o.c.surprise
	return d
}

type asset struct {
	taskIDs, domains, ports, record, techs, auth, params, extra []string
}

// decode is a list too: each entry is three lines, but one shape.
func decode(taskIDs, domains, ports, record, techs, auth, params, extra []byte) asset {
	var a asset
	if len(taskIDs) > 0 {
		_ = json.Unmarshal(taskIDs, &a.taskIDs)
	}
	if len(domains) > 0 {
		_ = json.Unmarshal(domains, &a.domains)
	}
	if len(ports) > 0 {
		_ = json.Unmarshal(ports, &a.ports)
	}
	if len(record) > 0 {
		_ = json.Unmarshal(record, &a.record)
	}
	if len(techs) > 0 {
		_ = json.Unmarshal(techs, &a.techs)
	}
	if len(auth) > 0 {
		_ = json.Unmarshal(auth, &a.auth)
	}
	if len(params) > 0 {
		_ = json.Unmarshal(params, &a.params)
	}
	if len(extra) > 0 {
		_ = json.Unmarshal(extra, &a.extra)
	}
	return a
}

type flagSet struct{}

func (flagSet) StringVar(p *string, name, value, usage string)                    {}
func (flagSet) StringArrayVar(p *[]string, name string, v []string, usage string) {}

type part struct {
	merge, replace, patch string
	set, unset, expect    []string
}

const valueHelp = "values are JSON, else strings"

// register sets up two groups of flags of one pattern: help text that
// ends in a shared constant is still plain data, compared by its words.
func register(u flagSet, props, meta *part) {
	u.StringVar(&props.merge, "properties", "", "set each key of this JSON object in the body")
	u.StringVar(&props.replace, "replace-properties", "", "replace the whole body with this JSON object")
	u.StringArrayVar(&props.set, "set-property", nil, "set one body key, K=V (repeatable); "+valueHelp)
	u.StringArrayVar(&props.unset, "unset-property", nil, "remove one body key (repeatable)")
	u.StringVar(&props.patch, "patch-properties", "", "an RFC 6902 patch whose paths are under /body")
	u.StringArrayVar(&props.expect, "expect-property", nil, "refuse the write unless body key K is V, K=V (repeatable)")
	u.StringVar(&meta.merge, "metadata", "", "set each key of this JSON object in the metadata")
	u.StringVar(&meta.replace, "replace-metadata", "", "replace the whole metadata with this JSON object")
	u.StringArrayVar(&meta.set, "set-metadata", nil, "set one metadata key, K=V (repeatable); "+valueHelp)
	u.StringArrayVar(&meta.unset, "unset-metadata", nil, "remove one metadata key (repeatable)")
	u.StringVar(&meta.patch, "patch-metadata", "", "an RFC 6902 patch whose paths are under /metadata")
	u.StringArrayVar(&meta.expect, "expect-metadata", nil, "refuse the write unless metadata key K is V, K=V (repeatable)")
}

type form struct{}

func (form) region(string) string    { return "" }
func (form) auth(string) string      { return "" }
func (form) token(string) string     { return "" }
func (form) accessKey(string) string { return "" }
func (form) secretKey(string) string { return "" }
func (form) session(string) string   { return "" }
func (form) baseURL(string) string   { return "" }
func (form) path(string) string      { return "" }
func (form) model(string) string     { return "" }
func (form) timeout(string) string   { return "" }
func (form) pull(string) string      { return "" }
func (form) load(string) string      { return "" }

// fields lists each provider's fields in its own case: two lists of one
// function, not a copy.
func fields(m form, provider, cfg string) []string {
	var out []string
	switch provider {
	case "bedrock":
		out = append(out, m.region(cfg))
		out = append(out, m.auth(cfg))
		out = append(out, m.token(cfg))
		out = append(out, m.accessKey(cfg))
		out = append(out, m.secretKey(cfg))
		out = append(out, m.session(cfg))
		out = append(out, m.baseURL(cfg))
		out = append(out, m.path(cfg))
	case "ollama":
		out = append(out, m.baseURL(cfg))
		out = append(out, m.model(cfg))
		out = append(out, m.path(cfg))
		out = append(out, m.timeout(cfg))
		out = append(out, m.pull(cfg))
		out = append(out, m.load(cfg))
		out = append(out, m.auth(cfg))
	}
	return out
}
