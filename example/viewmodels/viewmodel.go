package viewmodels

type Part struct {
	Text string
	Arg  string
}

type Page struct {
	Before    string
	LinkLabel string
	After     string
	LinkParts []Part
}
